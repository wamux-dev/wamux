package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	"github.com/wamux-dev/wamux/pkg/ownership"
	"github.com/wamux-dev/wamux/pkg/safego"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
)

// Sender is the send-service surface the worker replays jobs through. The
// multiplexed send facade used by the HTTP handlers satisfies it.
type Sender interface {
	SendText(data *send_service.TextStruct, instance *instance_model.Instance) (*send_service.MessageSendStruct, error)
	SendMediaUrl(data *send_service.MediaStruct, instance *instance_model.Instance) (*send_service.MessageSendStruct, error)
}

// InstanceGetter loads the instance a job belongs to.
type InstanceGetter interface {
	GetInstanceByID(instanceId string) (*instance_model.Instance, error)
}

// OwnershipChecker reports whether another node owns the instance lease.
type OwnershipChecker interface {
	WhoOwns(ctx context.Context, instanceID string) (*ownership.Owner, bool, error)
}

// stuckAfter bounds how long a claimed job may sit in "sending" before a
// later poll requeues it (its worker died mid-send).
const stuckAfter = 5 * time.Minute

// stuckSweepInterval throttles ResetStuck across all workers. Running an UPDATE
// on every 1s poll from every worker is pure idle write load; stuck recovery
// only needs to happen periodically.
const stuckSweepInterval = 30 * time.Second

// Service enqueues async sends and runs the delivery workers.
type Service struct {
	store     Store
	sender    Sender
	instances InstanceGetter
	ownership OwnershipChecker
	serverID  string
	workers   int
	poll      time.Duration
	logger    *logger_wrapper.LoggerManager

	lastStuckSweep atomic.Int64

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewService builds the outbox service. ownership may be nil (no lease
// checks — single-node deployments).
func NewService(store Store, sender Sender, instances InstanceGetter, ownership OwnershipChecker, serverID string, workers int, poll time.Duration, logger *logger_wrapper.LoggerManager) *Service {
	if workers <= 0 {
		workers = 2
	}
	if poll <= 0 {
		poll = time.Second
	}
	return &Service{
		store:     store,
		sender:    sender,
		instances: instances,
		ownership: ownership,
		serverID:  serverID,
		workers:   workers,
		poll:      poll,
		logger:    logger,
	}
}

// Start launches the worker pool. Drain stops it gracefully.
func (s *Service) Start() {
	s.ctx, s.cancel = context.WithCancel(context.Background())
	for i := 0; i < s.workers; i++ {
		s.wg.Add(1)
		go s.workerLoop()
	}
}

func (s *Service) workerLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(s.poll)
	defer ticker.Stop()
	for {
		safego.Run("outbox-worker", func() { s.processAvailable(s.ctx) })
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Drain stops the workers and waits for in-flight jobs, bounded by ctx.
func (s *Service) Drain(ctx context.Context) error {
	if s.cancel != nil {
		s.cancel()
	}
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Enqueue persists a new job, or returns the existing one when idemKey was
// already used for this instance (duplicate=true).
func (s *Service) Enqueue(ctx context.Context, instanceID, kind string, payload []byte, idemKey string) (*Job, bool, error) {
	if kind != KindText && kind != KindMedia {
		return nil, false, fmt.Errorf("unsupported outbox kind %q", kind)
	}
	if len(payload) == 0 {
		return nil, false, errors.New("empty outbox payload")
	}
	if idemKey != "" {
		existing, err := s.store.GetByIdempotencyKey(ctx, instanceID, idemKey)
		if err == nil {
			return existing, true, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, false, err
		}
	}
	job := &Job{
		ID:         uuid.NewString(),
		InstanceID: instanceID,
		Kind:       kind,
		Payload:    string(payload),
		Status:     StatusQueued,
	}
	if idemKey != "" {
		job.IdempotencyKey = &idemKey
	}
	if err := s.store.Insert(ctx, job); err != nil {
		if idemKey != "" {
			// Lost a race with a concurrent enqueue of the same key.
			if existing, gerr := s.store.GetByIdempotencyKey(ctx, instanceID, idemKey); gerr == nil {
				return existing, true, nil
			}
		}
		return nil, false, err
	}
	return job, false, nil
}

// GetJob returns one job belonging to the instance.
func (s *Service) GetJob(ctx context.Context, instanceID, jobID string) (*Job, error) {
	return s.store.GetByID(ctx, instanceID, jobID)
}

// processAvailable requeues stuck jobs, then claims and delivers due jobs
// until none are left. It reports whether any job was claimed.
func (s *Service) sweepStuck(ctx context.Context, now time.Time) {
	last := s.lastStuckSweep.Load()
	if last != 0 && now.UnixNano()-last < int64(stuckSweepInterval) {
		return
	}
	if !s.lastStuckSweep.CompareAndSwap(last, now.UnixNano()) {
		return
	}
	if _, err := s.store.ResetStuck(ctx, now.Add(-stuckAfter)); err != nil && s.logger != nil {
		s.logger.GetLogger("outbox").LogError("reset stuck jobs: %v", err)
	}
}

func (s *Service) processAvailable(ctx context.Context) bool {
	s.sweepStuck(ctx, time.Now())
	claimed := false
	for {
		job, err := s.store.ClaimDue(ctx, s.serverID, time.Now())
		if err != nil {
			if s.logger != nil {
				s.logger.GetLogger("outbox").LogError("claim job: %v", err)
			}
			return claimed
		}
		if job == nil {
			return claimed
		}
		claimed = true
		s.processJob(ctx, job)
	}
}

func (s *Service) processJob(ctx context.Context, job *Job) {
	if s.ownership != nil {
		owner, found, err := s.ownership.WhoOwns(ctx, job.InstanceID)
		if err == nil && found && owner.NodeID != s.serverID {
			// Another node owns this instance's WhatsApp session; leave
			// the job queued for that node's worker.
			_ = s.store.ReleaseClaim(ctx, job.ID)
			return
		}
	}

	instance, err := s.instances.GetInstanceByID(job.InstanceID)
	if err != nil {
		s.fail(ctx, job, fmt.Sprintf("instance load: %v", err), true)
		return
	}

	result, err := s.dispatch(job, instance)
	if err != nil {
		s.fail(ctx, job, err.Error(), false)
		return
	}
	messageID := ""
	if result != nil {
		messageID = result.Info.ID
	}
	if err := s.store.MarkSent(ctx, job.ID, messageID); err != nil && s.logger != nil {
		s.logger.GetLogger(job.InstanceID).LogError("mark job %s sent: %v", job.ID, err)
	}
}

func (s *Service) dispatch(job *Job, instance *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	switch job.Kind {
	case KindText:
		var data send_service.TextStruct
		if err := json.Unmarshal([]byte(job.Payload), &data); err != nil {
			return nil, fmt.Errorf("invalid stored payload: %w", err)
		}
		return s.sender.SendText(&data, instance)
	case KindMedia:
		var data send_service.MediaStruct
		if err := json.Unmarshal([]byte(job.Payload), &data); err != nil {
			return nil, fmt.Errorf("invalid stored payload: %w", err)
		}
		return s.sender.SendMediaUrl(&data, instance)
	default:
		return nil, fmt.Errorf("unsupported outbox kind %q", job.Kind)
	}
}

// fail records a delivery error: permanent failures (and exhausted attempts)
// mark the job failed, transient ones requeue with exponential backoff.
func (s *Service) fail(ctx context.Context, job *Job, errText string, permanent bool) {
	if permanent || job.Attempts >= MaxAttempts {
		if err := s.store.MarkFailed(ctx, job.ID, errText); err != nil && s.logger != nil {
			s.logger.GetLogger(job.InstanceID).LogError("mark job %s failed: %v", job.ID, err)
		}
		return
	}
	backoff := time.Second << min(job.Attempts, 6)
	if backoff > time.Minute {
		backoff = time.Minute
	}
	next := time.Now().Add(backoff)
	if err := s.store.MarkRetry(ctx, job.ID, errText, next); err != nil && s.logger != nil {
		s.logger.GetLogger(job.InstanceID).LogError("retry job %s: %v", job.ID, err)
	}
}
