package chat_service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/polymorfa/hypermeow/types"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	"github.com/wamux-dev/wamux/pkg/safego"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

const (
	HistorySyncJobQueued    = "queued"
	HistorySyncJobRunning   = "running"
	HistorySyncJobWaiting   = "waiting"
	HistorySyncJobCompleted = "completed"
	HistorySyncJobTimeout   = "timeout"
	HistorySyncJobFailed    = "failed"
	HistorySyncJobCancelled = "cancelled"
)

const historyJobHistoryLimit = 200

var (
	historySyncJobMinInterval     = 2 * time.Second
	historySyncJobResponseTimeout = 30 * time.Second
	historySyncJobPollInterval    = 250 * time.Millisecond
	historySyncJobRetryBackoff    = 3 * time.Second
	historySyncJobMaxAttempts     = 3
)

// HistorySyncObserver receives one outcome per finished background sync job.
type HistorySyncObserver interface {
	ObserveHistorySyncJob(result string, messages int)
}

// HistorySyncJob is one queued or finished history-sync request. Jobs are
// processed one at a time per instance with a minimum interval between sends,
// so a caller cannot flood the phone.
type HistorySyncJob struct {
	ID            string     `json:"job_id"`
	InstanceID    string     `json:"instance_id"`
	Chat          string     `json:"chat"`
	ChatKey       string     `json:"-"`
	Status        string     `json:"status"`
	Count         int        `json:"count"`
	Messages      int        `json:"messages,omitempty"`
	Attempts      int        `json:"attempts"`
	Error         string     `json:"error,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	SentAt        *time.Time `json:"sent_at,omitempty"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	UpdatedAt     time.Time  `json:"updated_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`

	request  *HistorySyncRequestStruct
	instance *instance_model.Instance
}

// ErrHistorySyncJobNotFound means the job does not exist for this instance.
var ErrHistorySyncJobNotFound = errors.New("history sync job not found")

func cloneHistorySyncJob(job *HistorySyncJob) HistorySyncJob {
	if job == nil {
		return HistorySyncJob{}
	}
	out := *job
	out.request = nil
	out.instance = nil
	return out
}

func (c *chatService) SetHistorySyncObserver(observer HistorySyncObserver) {
	if c != nil {
		c.historyObserver = observer
	}
}

func (c *chatService) initHistoryJobsLocked() {
	if c.historyJobs == nil {
		c.historyJobs = make(map[string]*HistorySyncJob)
	}
	if c.historyJobCancels == nil {
		c.historyJobCancels = make(map[string]context.CancelFunc)
	}
	if c.historyWorkers == nil {
		c.historyWorkers = make(map[string]bool)
	}
	if c.historyLastRequest == nil {
		c.historyLastRequest = make(map[string]time.Time)
	}
}

func copyHistorySyncRequest(data *HistorySyncRequestStruct) *HistorySyncRequestStruct {
	if data == nil {
		return nil
	}
	out := *data
	if data.MessageInfo != nil {
		info := *data.MessageInfo
		out.MessageInfo = &info
	}
	return &out
}

// CreateHistorySyncJob validates the request, persists a queued job in memory
// and starts the per-instance worker if needed.
func (c *chatService) CreateHistorySyncJob(data *HistorySyncRequestStruct, instance *instance_model.Instance) (*HistorySyncJob, error) {
	if c == nil || data == nil || instance == nil {
		return nil, ErrInvalidHistorySync
	}
	if data.MessageInfo == nil && strings.TrimSpace(data.Chat) == "" {
		return nil, ErrInvalidHistorySync
	}
	if c.jobStore != nil {
		return c.createHistorySyncJobDurable(data, instance)
	}
	request := copyHistorySyncRequest(data)
	request.Count = historySyncCount(request.Count)
	chat := strings.TrimSpace(data.Chat)
	if data.MessageInfo != nil {
		chat = data.MessageInfo.Chat.String()
	}
	if chat == "" {
		return nil, ErrInvalidHistorySync
	}
	chatKey := chat
	if parsed, err := types.ParseJID(chat); err == nil && c.clientPointer != nil {
		if client, ok := c.clientPointer.Lookup(instance.Id); ok && client != nil {
			chatKey = whatsmeow_service.CanonicalChatJID(context.Background(), client, parsed).ToNonAD().String()
		}
	}
	now := time.Now()
	instCopy := *instance
	job := &HistorySyncJob{
		ID:         uuid.NewString(),
		InstanceID: instance.Id,
		Chat:       chat,
		ChatKey:    chatKey,
		Status:     HistorySyncJobQueued,
		Count:      request.Count,
		CreatedAt:  now,
		UpdatedAt:  now,
		request:    request,
		instance:   &instCopy,
	}
	c.jobsMu.Lock()
	c.initHistoryJobsLocked()
	c.historyJobs[job.ID] = job
	c.pruneHistoryJobsLocked(instance.Id)
	c.ensureHistoryWorkerLocked(instance.Id)
	out := cloneHistorySyncJob(job)
	c.jobsMu.Unlock()
	return &out, nil
}

func (c *chatService) pruneHistoryJobsLocked(instanceID string) {
	if len(c.historyJobs) <= historyJobHistoryLimit {
		return
	}
	type pair struct {
		id string
		at time.Time
	}
	finished := make([]pair, 0)
	for id, job := range c.historyJobs {
		if job.InstanceID != instanceID {
			continue
		}
		switch job.Status {
		case HistorySyncJobCompleted, HistorySyncJobTimeout, HistorySyncJobFailed, HistorySyncJobCancelled:
			finished = append(finished, pair{id: id, at: job.UpdatedAt})
		}
	}
	sort.Slice(finished, func(i, j int) bool { return finished[i].at.Before(finished[j].at) })
	for len(c.historyJobs) > historyJobHistoryLimit && len(finished) > 0 {
		delete(c.historyJobs, finished[0].id)
		finished = finished[1:]
	}
}

func (c *chatService) ListHistorySyncJobs(instance *instance_model.Instance) []HistorySyncJob {
	if c == nil || instance == nil {
		return []HistorySyncJob{}
	}
	if c.jobStore != nil {
		return c.listHistorySyncJobsDurable(instance)
	}
	c.jobsMu.Lock()
	defer c.jobsMu.Unlock()
	out := make([]HistorySyncJob, 0)
	for _, job := range c.historyJobs {
		if job.InstanceID == instance.Id {
			out = append(out, cloneHistorySyncJob(job))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (c *chatService) GetHistorySyncJob(jobID string, instance *instance_model.Instance) (*HistorySyncJob, error) {
	if c == nil || instance == nil || jobID == "" {
		return nil, ErrHistorySyncJobNotFound
	}
	if c.jobStore != nil {
		return c.getHistorySyncJobDurable(jobID, instance)
	}
	c.jobsMu.Lock()
	defer c.jobsMu.Unlock()
	job := c.historyJobs[jobID]
	if job == nil || job.InstanceID != instance.Id {
		return nil, ErrHistorySyncJobNotFound
	}
	out := cloneHistorySyncJob(job)
	return &out, nil
}

func (c *chatService) CancelHistorySyncJob(jobID string, instance *instance_model.Instance) (*HistorySyncJob, error) {
	if c == nil || instance == nil || jobID == "" {
		return nil, ErrHistorySyncJobNotFound
	}
	if c.jobStore != nil {
		return c.cancelHistorySyncJobDurable(jobID, instance)
	}
	c.jobsMu.Lock()
	defer c.jobsMu.Unlock()
	job := c.historyJobs[jobID]
	if job == nil || job.InstanceID != instance.Id {
		return nil, ErrHistorySyncJobNotFound
	}
	switch job.Status {
	case HistorySyncJobQueued, HistorySyncJobRunning, HistorySyncJobWaiting:
		now := time.Now()
		job.Status = HistorySyncJobCancelled
		job.CompletedAt = &now
		job.UpdatedAt = now
		job.Error = "cancelled"
		if cancel := c.historyJobCancels[jobID]; cancel != nil {
			cancel()
		}
	}
	out := cloneHistorySyncJob(job)
	return &out, nil
}

func (c *chatService) ResumeHistorySyncJob(jobID string, instance *instance_model.Instance) (*HistorySyncJob, error) {
	if c == nil || instance == nil || jobID == "" {
		return nil, ErrHistorySyncJobNotFound
	}
	if c.jobStore != nil {
		return c.resumeHistorySyncJobDurable(jobID, instance)
	}
	c.jobsMu.Lock()
	defer c.jobsMu.Unlock()
	job := c.historyJobs[jobID]
	if job == nil || job.InstanceID != instance.Id {
		return nil, ErrHistorySyncJobNotFound
	}
	switch job.Status {
	case HistorySyncJobQueued, HistorySyncJobRunning, HistorySyncJobWaiting:
		out := cloneHistorySyncJob(job)
		return &out, nil
	}
	now := time.Now()
	job.Status = HistorySyncJobQueued
	job.Error = ""
	job.Messages = 0
	job.CompletedAt = nil
	job.NextAttemptAt = nil
	job.UpdatedAt = now
	job.instance = instance
	c.ensureHistoryWorkerLocked(instance.Id)
	out := cloneHistorySyncJob(job)
	return &out, nil
}

func (c *chatService) ensureHistoryWorkerLocked(instanceID string) {
	c.initHistoryJobsLocked()
	if c.historyWorkers[instanceID] {
		return
	}
	c.historyWorkers[instanceID] = true
	safego.Go("in-memory-history-worker", func() { c.historyJobWorker(instanceID) })
}

func (c *chatService) nextQueuedHistoryJob(instanceID string) *HistorySyncJob {
	c.jobsMu.Lock()
	defer c.jobsMu.Unlock()
	c.initHistoryJobsLocked()
	var next *HistorySyncJob
	for _, job := range c.historyJobs {
		if job.InstanceID != instanceID || job.Status != HistorySyncJobQueued {
			continue
		}
		if next == nil || job.CreatedAt.Before(next.CreatedAt) {
			next = job
		}
	}
	if next == nil {
		delete(c.historyWorkers, instanceID)
		return nil
	}
	return next
}

func (c *chatService) historyJobWorker(instanceID string) {
	for {
		job := c.nextQueuedHistoryJob(instanceID)
		if job == nil {
			return
		}
		safego.Run("history-sync-job", func() { c.processHistorySyncJob(instanceID, job.ID) })
	}
}

func (c *chatService) processHistorySyncJob(instanceID, jobID string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c.jobsMu.Lock()
	job := c.historyJobs[jobID]
	if job == nil || job.InstanceID != instanceID || job.Status != HistorySyncJobQueued {
		c.jobsMu.Unlock()
		return
	}
	c.initHistoryJobsLocked()
	c.historyJobCancels[jobID] = cancel
	waitUntil := time.Time{}
	if job.NextAttemptAt != nil {
		waitUntil = *job.NextAttemptAt
	}
	if last := c.historyLastRequest[instanceID]; !last.IsZero() {
		rateUntil := last.Add(historySyncJobMinInterval)
		if rateUntil.After(waitUntil) {
			waitUntil = rateUntil
		}
	}
	request := job.request
	instance := job.instance
	c.jobsMu.Unlock()

	if wait := time.Until(waitUntil); wait > 0 {
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			c.finishHistoryJob(jobID, HistorySyncJobCancelled, 0, "cancelled")
			c.clearHistoryJobCancel(jobID)
			return
		case <-timer.C:
		}
	}

	now := time.Now()
	c.jobsMu.Lock()
	job = c.historyJobs[jobID]
	if job == nil || job.Status != HistorySyncJobQueued {
		c.jobsMu.Unlock()
		c.clearHistoryJobCancel(jobID)
		return
	}
	job.Status = HistorySyncJobRunning
	job.StartedAt = &now
	job.UpdatedAt = now
	job.Attempts++
	c.historyLastRequest[instanceID] = now
	c.jobsMu.Unlock()

	sentAt := time.Now()
	var err error
	if c.historyJobSender != nil {
		_, err = c.historyJobSender(ctx, request, instance)
	} else {
		_, err = c.HistorySyncRequest(ctx, request, instance)
	}
	if err != nil {
		if ctx.Err() != nil {
			c.finishHistoryJob(jobID, HistorySyncJobCancelled, 0, "cancelled")
			c.clearHistoryJobCancel(jobID)
			return
		}
		c.jobsMu.Lock()
		job = c.historyJobs[jobID]
		attempts := 0
		failed := false
		queued := false
		if job != nil {
			attempts = job.Attempts
			if job.Status != HistorySyncJobCancelled {
				job.UpdatedAt = time.Now()
				job.Error = err.Error()
				if attempts >= historySyncJobMaxAttempts {
					job.Status = HistorySyncJobFailed
					failed = true
					now := time.Now()
					job.CompletedAt = &now
				} else {
					job.Status = HistorySyncJobQueued
					queued = true
					next := time.Now().Add(historySyncJobRetryBackoff * time.Duration(attempts))
					job.NextAttemptAt = &next
				}
			}
		}
		c.jobsMu.Unlock()
		if failed {
			c.observeHistoryJob(HistorySyncJobFailed, 0)
			c.logHistoryJob(instanceID, jobID, "failed", 0, err.Error())
		} else if queued {
			c.logHistoryJob(instanceID, jobID, "retry", 0, err.Error())
		}
		c.clearHistoryJobCancel(jobID)
		return
	}

	waitingAt := time.Now()
	c.jobsMu.Lock()
	job = c.historyJobs[jobID]
	if job != nil && job.Status == HistorySyncJobQueued {
		job.Status = HistorySyncJobWaiting
		job.SentAt = &sentAt
		job.Error = ""
		job.NextAttemptAt = nil
		job.UpdatedAt = waitingAt
	}
	c.jobsMu.Unlock()

	timeout := time.NewTimer(historySyncJobResponseTimeout)
	defer timeout.Stop()
	ticker := time.NewTicker(historySyncJobPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			c.finishHistoryJob(jobID, HistorySyncJobCancelled, 0, "cancelled")
			c.clearHistoryJobCancel(jobID)
			return
		case <-timeout.C:
			c.finishHistoryJobIfActive(jobID, HistorySyncJobTimeout, 0, "history sync response timed out")
			c.observeHistoryJob(HistorySyncJobTimeout, 0)
			c.logHistoryJob(instanceID, jobID, "timeout", 0, "")
			c.clearHistoryJobCancel(jobID)
			return
		case <-ticker.C:
			at, messages := c.lastHistorySyncForChat(instanceID, job)
			if at.After(sentAt) {
				c.finishHistoryJobIfActive(jobID, HistorySyncJobCompleted, messages, "")
				c.observeHistoryJob(HistorySyncJobCompleted, messages)
				c.logHistoryJob(instanceID, jobID, "completed", messages, "")
				c.clearHistoryJobCancel(jobID)
				return
			}
		}
	}
}

func (c *chatService) lastHistorySyncForChat(instanceID string, job *HistorySyncJob) (time.Time, int) {
	if c.historyJobResponse != nil {
		return c.historyJobResponse(instanceID, job.ChatKey)
	}
	if c.whatsmeowService == nil || job == nil {
		return time.Time{}, 0
	}
	chats := []string{job.ChatKey}
	if job.Chat != "" && job.Chat != job.ChatKey {
		chats = append(chats, job.Chat)
	}
	return c.whatsmeowService.LastHistorySyncForChat(instanceID, chats...)
}

func (c *chatService) finishHistoryJobIfActive(jobID, status string, messages int, errText string) {
	c.jobsMu.Lock()
	defer c.jobsMu.Unlock()
	job := c.historyJobs[jobID]
	if job == nil || job.Status == HistorySyncJobCancelled {
		return
	}
	now := time.Now()
	job.Status = status
	job.Messages = messages
	job.Error = errText
	job.CompletedAt = &now
	job.UpdatedAt = now
}

func (c *chatService) finishHistoryJob(jobID, status string, messages int, errText string) {
	c.jobsMu.Lock()
	defer c.jobsMu.Unlock()
	job := c.historyJobs[jobID]
	if job == nil {
		return
	}
	now := time.Now()
	job.Status = status
	if status != HistorySyncJobCancelled {
		job.Messages = messages
		job.Error = errText
	}
	job.CompletedAt = &now
	job.UpdatedAt = now
}

func (c *chatService) clearHistoryJobCancel(jobID string) {
	c.jobsMu.Lock()
	delete(c.historyJobCancels, jobID)
	c.jobsMu.Unlock()
}

func (c *chatService) observeHistoryJob(result string, messages int) {
	if c != nil && c.historyObserver != nil {
		c.historyObserver.ObserveHistorySyncJob(result, messages)
	}
}

func (c *chatService) logHistoryJob(instanceID, jobID, status string, messages int, errText string) {
	if c.loggerWrapper == nil {
		return
	}
	logger := c.loggerWrapper.GetLogger(instanceID)
	switch {
	case errText != "":
		logger.LogWarn("[%s] history sync job %s %s: messages=%d error=%s", instanceID, jobID, status, messages, errText)
	default:
		logger.LogInfo("[%s] history sync job %s %s: messages=%d", instanceID, jobID, status, messages)
	}
}
