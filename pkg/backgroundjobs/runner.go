package backgroundjobs

import (
	"context"
	"fmt"
	"sync"
	"time"

	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	"github.com/wamux-dev/wamux/pkg/ownership"
	"github.com/wamux-dev/wamux/pkg/safego"
)

// Handler executes one claimed job. Returning nil completes the job; returning
// an error triggers automatic retry with backoff until MaxAttempts is reached.
type Handler func(ctx context.Context, job *Job) error

// OwnershipChecker reports the live instance owner, so only the node serving
// an instance processes that instance's jobs.
type OwnershipChecker interface {
	WhoOwns(ctx context.Context, instanceID string) (*ownership.Owner, bool, error)
}

const (
	defaultWorkers              = 4
	defaultPoll                 = 750 * time.Millisecond
	defaultLease                = 30 * time.Second
	defaultRetryBackoff         = 3 * time.Second
	defaultRetention            = 7 * 24 * time.Hour
	defaultCleanupEvery         = 10 * time.Minute
	defaultMaintenanceEvery     = 15 * time.Second
	defaultOwnershipRecheckWait = 20 * time.Second
)

// Runner claims and executes jobs for one set of kinds.
type Runner struct {
	Store          *Store
	Kinds          []string
	Handler        Handler
	OwnerID        string
	Ownership      OwnershipChecker
	Logger         *logger_wrapper.LoggerManager
	Workers        int
	Poll           time.Duration
	Lease          time.Duration
	RetryBackoff   time.Duration
	Retention      time.Duration
	CleanupEvery   time.Duration
	Maintenance    time.Duration
	OwnershipDelay time.Duration

	mu      sync.Mutex
	started bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func (r *Runner) applyDefaults() {
	if r.Workers <= 0 {
		r.Workers = defaultWorkers
	}
	if r.Poll <= 0 {
		r.Poll = defaultPoll
	}
	if r.Lease <= 0 {
		r.Lease = defaultLease
	}
	if r.RetryBackoff <= 0 {
		r.RetryBackoff = defaultRetryBackoff
	}
	if r.Retention <= 0 {
		r.Retention = defaultRetention
	}
	if r.CleanupEvery <= 0 {
		r.CleanupEvery = defaultCleanupEvery
	}
	if r.Maintenance <= 0 {
		r.Maintenance = defaultMaintenanceEvery
	}
	if r.OwnershipDelay <= 0 {
		r.OwnershipDelay = defaultOwnershipRecheckWait
	}
	if r.OwnerID == "" {
		r.OwnerID = "local"
	}
}

// Start launches the worker pool and resumes durable work. Safe to call once.
func (r *Runner) Start() {
	if r == nil || r.Store == nil || r.Handler == nil || len(r.Kinds) == 0 {
		return
	}
	r.applyDefaults()
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return
	}
	r.started = true
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.mu.Unlock()

	ctx := r.ctx
	if n, err := r.Store.RequeueOwnedByNode(ctx, r.OwnerID, time.Now().UTC()); err != nil {
		r.logWarn(fmt.Sprintf("requeue jobs after restart: %v", err), "", "")
	} else if n > 0 {
		r.logInfo(fmt.Sprintf("requeued %d job(s) from previous run", n), "", "")
	}
	if _, err := r.Store.RequeueExpired(ctx, time.Now().UTC()); err != nil {
		r.logWarn(fmt.Sprintf("requeue expired jobs: %v", err), "", "")
	}

	r.wg.Add(1)
	go r.maintenanceLoop()
	for range r.Workers {
		r.wg.Add(1)
		go r.workerLoop()
	}
}

// Drain stops claiming new work, cancels running handlers and waits for the
// workers to exit or ctx to expire. Running handlers release their claim back
// to the queue when interrupted by shutdown.
func (r *Runner) Drain(ctx context.Context) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) maintenanceLoop() {
	defer r.wg.Done()
	maintenance := time.NewTicker(r.Maintenance)
	defer maintenance.Stop()
	cleanup := time.NewTicker(r.CleanupEvery)
	defer cleanup.Stop()
	r.runExpiredSweep()
	r.runCleanup()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-maintenance.C:
			r.runExpiredSweep()
		case <-cleanup.C:
			r.runCleanup()
		}
	}
}

func (r *Runner) runExpiredSweep() {
	n, err := r.Store.RequeueExpired(r.ctx, time.Now().UTC())
	if err != nil {
		r.logWarn(fmt.Sprintf("requeue expired jobs: %v", err), "", "")
	} else if n > 0 {
		r.logInfo(fmt.Sprintf("requeued %d expired job(s)", n), "", "")
	}
}

func (r *Runner) runCleanup() {
	cutoff := time.Now().UTC().Add(-r.Retention)
	n, err := r.Store.PruneFinishedBefore(r.ctx, cutoff)
	if err != nil {
		r.logWarn(fmt.Sprintf("prune finished jobs: %v", err), "", "")
	} else if n > 0 {
		r.logInfo(fmt.Sprintf("pruned %d old job(s)", n), "", "")
	}
}

func (r *Runner) workerLoop() {
	defer r.wg.Done()
	ticker := time.NewTicker(r.Poll)
	defer ticker.Stop()
	for {
		safego.Run("backgroundjobs-worker", r.runAvailable)
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *Runner) runAvailable() {
	for {
		if r.ctx.Err() != nil {
			return
		}
		job, err := r.Store.ClaimNext(r.ctx, r.Kinds, r.OwnerID, time.Now().UTC(), r.Lease)
		if err != nil {
			if r.ctx.Err() == nil {
				r.logWarn(fmt.Sprintf("claim job: %v", err), "", "")
			}
			return
		}
		if job == nil {
			return
		}
		if r.ownedByAnotherNode(job) {
			bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = r.Store.ReleaseClaim(bg, job.ID, r.OwnerID, time.Now().UTC().Add(r.OwnershipDelay))
			cancel()
			continue
		}
		r.runJob(job)
	}
}

func (r *Runner) ownedByAnotherNode(job *Job) bool {
	if job == nil || r.Ownership == nil {
		return false
	}
	owner, found, err := r.Ownership.WhoOwns(r.ctx, job.InstanceID)
	if err != nil || !found || owner == nil {
		return false
	}
	if owner.NodeID == r.OwnerID {
		return false
	}
	return owner.LeaseExpires.After(time.Now())
}

func (r *Runner) runJob(job *Job) {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	leaseStop := make(chan struct{})
	leaseDone := make(chan struct{})
	go func() {
		defer close(leaseDone)
		defer safego.Recover("backgroundjobs-lease")
		interval := r.Lease / 3
		if interval < 50*time.Millisecond {
			interval = 50 * time.Millisecond
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-leaseStop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				ok, err := r.Store.RenewLease(ctx, job.ID, r.OwnerID, time.Now().UTC().Add(r.Lease))
				if err != nil {
					if ctx.Err() == nil {
						r.logWarn(fmt.Sprintf("renew job lease: %v", err), job.InstanceID, job.ID)
					}
					continue
				}
				if !ok {
					// Cancelled or lost ownership; stop the handler promptly.
					cancel()
					return
				}
			}
		}
	}()

	err := safego.RunErr("backgroundjobs:"+job.Kind, func() error { return r.Handler(ctx, job) })
	close(leaseStop)
	<-leaseDone
	cancel()

	bg, bgCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer bgCancel()

	current, getErr := r.Store.Get(bg, job.ID)
	if r.ctx.Err() != nil {
		if getErr == nil && isActive(current.Status) {
			if rerr := r.Store.ReleaseClaim(bg, job.ID, r.OwnerID, time.Now().UTC()); rerr != nil {
				r.logWarn(fmt.Sprintf("release job on shutdown: %v", rerr), job.InstanceID, job.ID)
			}
		}
		return
	}
	if getErr == nil && current.Status == StatusCancelled {
		return
	}
	if err == nil {
		if getErr == nil && isActive(current.Status) {
			if _, ferr := r.Store.Finish(bg, job.ID, r.OwnerID, StatusCompleted, ""); ferr != nil {
				r.logWarn(fmt.Sprintf("finish job: %v", ferr), job.InstanceID, job.ID)
			}
		}
		return
	}
	if getErr == nil && current.Status != "" && !isActive(current.Status) {
		return
	}
	if getErr == nil && current.OwnerID != "" && current.OwnerID != r.OwnerID {
		return
	}
	errText := err.Error()
	if job.Attempts < job.MaxAttempts {
		backoff := r.RetryBackoff * time.Duration(job.Attempts)
		if backoff <= 0 {
			backoff = r.RetryBackoff
		}
		ok, rerr := r.Store.Retry(bg, job.ID, r.OwnerID, errText, time.Now().UTC().Add(backoff))
		if rerr != nil {
			r.logWarn(fmt.Sprintf("schedule job retry: %v", rerr), job.InstanceID, job.ID)
		} else if ok {
			r.logWarn(fmt.Sprintf("job failed, scheduled retry attempt=%d error=%s", job.Attempts+1, errText), job.InstanceID, job.ID)
		}
		return
	}
	if _, ferr := r.Store.Finish(bg, job.ID, r.OwnerID, StatusFailed, errText); ferr != nil {
		r.logWarn(fmt.Sprintf("mark job failed: %v", ferr), job.InstanceID, job.ID)
	} else {
		r.logWarn(fmt.Sprintf("job failed permanently error=%s", errText), job.InstanceID, job.ID)
	}
}

func isActive(status string) bool {
	return status == StatusQueued || status == StatusRunning || status == StatusWaiting
}

func (r *Runner) logInfo(msg, instanceID, jobID string) {
	if r.Logger == nil {
		return
	}
	prefix := ""
	if instanceID != "" {
		prefix += "[" + instanceID + "] "
	}
	if jobID != "" {
		prefix += "job " + jobID + ": "
	}
	r.Logger.GetLogger(instanceID).LogInfo("%s", prefix+msg)
}

func (r *Runner) logWarn(msg, instanceID, jobID string) {
	if r.Logger == nil {
		return
	}
	prefix := ""
	if instanceID != "" {
		prefix += "[" + instanceID + "] "
	}
	if jobID != "" {
		prefix += "job " + jobID + ": "
	}
	r.Logger.GetLogger(instanceID).LogWarn("%s", prefix+msg)
}
