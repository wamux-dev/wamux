package chat_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/polymorfa/hypermeow/types"

	backgroundjobs "github.com/wamux-dev/wamux/pkg/backgroundjobs"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

const (
	backgroundjobsKindHistorySync = "history_sync"
	historySyncJobMaxActive       = 25
)

// ErrHistorySyncQueueFull is returned when an instance already has the maximum
// number of active background history-sync jobs.
var ErrHistorySyncQueueFull = errors.New("history sync job queue is full")

type historyJobPayload struct {
	Request *HistorySyncRequestStruct `json:"request"`
	ChatKey string                    `json:"chatKey"`
}

// SetJobRuntime wires the durable background job queue. Without a store the
// service keeps using its in-memory queue (useful for unit tests).
func (c *chatService) SetJobRuntime(store *backgroundjobs.Store, ownerID string, ownership backgroundjobs.OwnershipChecker) {
	if c == nil {
		return
	}
	c.runnerMu.Lock()
	c.jobStore = store
	c.jobOwnerID = ownerID
	c.jobOwnership = ownership
	c.runnerMu.Unlock()
}

// StartBackgroundJobs starts the durable workers and resumes queued jobs left
// by a previous process.
func (c *chatService) StartBackgroundJobs() {
	if c == nil {
		return
	}
	c.runnerMu.Lock()
	if c.jobStore == nil || c.runnerStarted {
		c.runnerMu.Unlock()
		return
	}
	c.runnerStarted = true
	runner := &backgroundjobs.Runner{
		Store:        c.jobStore,
		Kinds:        []string{backgroundjobsKindHistorySync},
		Handler:      c.handleDurableHistorySyncJob,
		OwnerID:      c.jobOwnerID,
		Ownership:    c.jobOwnership,
		Logger:       c.loggerWrapper,
		Workers:      4,
		RetryBackoff: historySyncJobRetryBackoff,
	}
	c.jobRunner = runner
	c.runnerMu.Unlock()
	runner.Start()
}

func historyJobStateJSON(job *HistorySyncJob) (string, error) {
	if job == nil {
		return "", errors.New("nil history job")
	}
	clone := *job
	clone.request = nil
	clone.instance = nil
	raw, err := json.Marshal(&clone)
	return string(raw), err
}

func decodeHistoryJobState(raw string) HistorySyncJob {
	var job HistorySyncJob
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &job)
	}
	return job
}

func (c *chatService) historyJobFromDurableRow(row *backgroundjobs.Job) HistorySyncJob {
	if row == nil {
		return HistorySyncJob{}
	}
	var payload historyJobPayload
	_ = json.Unmarshal([]byte(row.Payload), &payload)
	job := decodeHistoryJobState(row.State)
	job.ID = row.ID
	job.InstanceID = row.InstanceID
	job.ChatKey = payload.ChatKey
	if payload.Request != nil {
		job.Count = historySyncCount(payload.Request.Count)
		if job.Chat == "" && payload.Request.MessageInfo != nil {
			job.Chat = payload.Request.MessageInfo.Chat.String()
		}
		if job.Chat == "" {
			job.Chat = payload.Request.Chat
		}
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = row.CreatedAt
	}
	job.Attempts = row.Attempts
	now := time.Now()
	switch row.Status {
	case backgroundjobs.StatusQueued:
		job.Status = HistorySyncJobQueued
		job.CompletedAt = nil
	case backgroundjobs.StatusRunning:
		// Only the runner's row transition makes a job terminal. The handler
		// may persist a terminal state just before returning, while the row is
		// still running until the runner finalizes it; reporting completed
		// there would let API polls observe a state the durable row has not
		// committed yet (and a crash in that window would see running).
		switch job.Status {
		case "", HistorySyncJobQueued, HistorySyncJobCompleted, HistorySyncJobTimeout,
			HistorySyncJobFailed, HistorySyncJobCancelled:
			job.Status = HistorySyncJobRunning
		}
		if row.StartedAt != nil {
			job.StartedAt = row.StartedAt
		}
	case backgroundjobs.StatusCancelled:
		job.Status = HistorySyncJobCancelled
		job.Error = "cancelled"
		completed := row.FinishedAt
		if completed == nil {
			completed = &now
		}
		job.CompletedAt = completed
	case backgroundjobs.StatusCompleted:
		job.Status = HistorySyncJobCompleted
		if row.FinishedAt != nil {
			job.CompletedAt = row.FinishedAt
		}
		job.Error = ""
	case backgroundjobs.StatusFailed:
		if job.Status != HistorySyncJobTimeout && job.Status != HistorySyncJobFailed {
			job.Status = HistorySyncJobFailed
		}
		if job.Error == "" {
			job.Error = row.Error
		}
		if row.FinishedAt != nil {
			job.CompletedAt = row.FinishedAt
		}
	}
	if job.UpdatedAt.IsZero() {
		job.UpdatedAt = row.UpdatedAt
	}
	return job
}

func (c *chatService) createHistorySyncJobDurable(data *HistorySyncRequestStruct, instance *instance_model.Instance) (*HistorySyncJob, error) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	active, err := c.jobStore.CountActive(ctx, instance.Id, backgroundjobsKindHistorySync)
	if err != nil {
		return nil, err
	}
	if active >= historySyncJobMaxActive {
		return nil, ErrHistorySyncQueueFull
	}
	now := time.Now()
	job := &HistorySyncJob{
		ID:         uuid.NewString(),
		InstanceID: instance.Id,
		Chat:       chat,
		ChatKey:    chatKey,
		Status:     HistorySyncJobQueued,
		Count:      request.Count,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	payloadRaw, err := json.Marshal(historyJobPayload{Request: request, ChatKey: chatKey})
	if err != nil {
		return nil, err
	}
	stateRaw, err := historyJobStateJSON(job)
	if err != nil {
		return nil, err
	}
	row := &backgroundjobs.Job{
		ID:          job.ID,
		InstanceID:  instance.Id,
		Kind:        backgroundjobsKindHistorySync,
		Status:      backgroundjobs.StatusQueued,
		Payload:     string(payloadRaw),
		State:       stateRaw,
		MaxAttempts: historySyncJobMaxAttempts,
		CreatedAt:   now.UTC(),
		UpdatedAt:   now.UTC(),
	}
	if err := c.jobStore.Create(ctx, row); err != nil {
		return nil, err
	}
	c.StartBackgroundJobs()
	out := cloneHistorySyncJob(job)
	return &out, nil
}

func (c *chatService) listHistorySyncJobsDurable(instance *instance_model.Instance) []HistorySyncJob {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := c.jobStore.ListForInstance(ctx, instance.Id, backgroundjobsKindHistorySync, historyJobHistoryLimit)
	if err != nil {
		if c.loggerWrapper != nil {
			c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to list durable history jobs: %v", instance.Id, err)
		}
		return []HistorySyncJob{}
	}
	out := make([]HistorySyncJob, 0, len(rows))
	for i := range rows {
		out = append(out, c.historyJobFromDurableRow(&rows[i]))
	}
	sortHistoryJobs(out)
	return out
}

func sortHistoryJobs(out []HistorySyncJob) {
	// Same ordering as the in-memory implementation: newest created first.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].CreatedAt.After(out[j-1].CreatedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
}

func (c *chatService) getHistorySyncJobDurable(jobID string, instance *instance_model.Instance) (*HistorySyncJob, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	row, err := c.jobStore.GetForInstance(ctx, jobID, instance.Id)
	if errors.Is(err, backgroundjobs.ErrNotFound) {
		return nil, ErrHistorySyncJobNotFound
	}
	if err != nil {
		return nil, err
	}
	out := c.historyJobFromDurableRow(row)
	return &out, nil
}

func (c *chatService) cancelHistorySyncJobDurable(jobID string, instance *instance_model.Instance) (*HistorySyncJob, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	row, err := c.jobStore.GetForInstance(ctx, jobID, instance.Id)
	if errors.Is(err, backgroundjobs.ErrNotFound) {
		return nil, ErrHistorySyncJobNotFound
	}
	if err != nil {
		return nil, err
	}
	switch row.Status {
	case backgroundjobs.StatusQueued, backgroundjobs.StatusRunning, backgroundjobs.StatusWaiting:
		updated, cerr := c.jobStore.Cancel(ctx, jobID, instance.Id)
		if cerr != nil {
			return nil, cerr
		}
		job := c.historyJobFromDurableRow(updated)
		job.Status = HistorySyncJobCancelled
		job.Error = "cancelled"
		now := time.Now()
		if updated.FinishedAt != nil {
			job.CompletedAt = updated.FinishedAt
		} else {
			job.CompletedAt = &now
		}
		job.UpdatedAt = now
		stateRaw, _ := historyJobStateJSON(&job)
		_, _ = c.jobStore.UpdateForInstance(ctx, jobID, instance.Id, map[string]any{
			"state":      stateRaw,
			"updated_at": now.UTC(),
		})
		return &job, nil
	}
	out := c.historyJobFromDurableRow(row)
	return &out, nil
}

func (c *chatService) resumeHistorySyncJobDurable(jobID string, instance *instance_model.Instance) (*HistorySyncJob, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	row, err := c.jobStore.GetForInstance(ctx, jobID, instance.Id)
	if errors.Is(err, backgroundjobs.ErrNotFound) {
		return nil, ErrHistorySyncJobNotFound
	}
	if err != nil {
		return nil, err
	}
	switch row.Status {
	case backgroundjobs.StatusQueued, backgroundjobs.StatusRunning, backgroundjobs.StatusWaiting:
		out := c.historyJobFromDurableRow(row)
		return &out, nil
	}
	updated, err := c.jobStore.Resume(ctx, jobID, instance.Id)
	if err != nil {
		return nil, err
	}
	job := c.historyJobFromDurableRow(updated)
	job.Status = HistorySyncJobQueued
	job.Error = ""
	job.Messages = 0
	job.CompletedAt = nil
	job.NextAttemptAt = nil
	job.StartedAt = nil
	job.SentAt = nil
	job.Attempts = 0
	job.UpdatedAt = time.Now()
	stateRaw, _ := historyJobStateJSON(&job)
	_, _ = c.jobStore.UpdateForInstance(ctx, jobID, instance.Id, map[string]any{
		"state":      stateRaw,
		"updated_at": job.UpdatedAt.UTC(),
	})
	c.StartBackgroundJobs()
	return &job, nil
}

func (c *chatService) saveDurableHistoryState(ctx context.Context, rowID, ownerID string, job *HistorySyncJob) bool {
	raw, err := historyJobStateJSON(job)
	if err != nil {
		return false
	}
	ok, err := c.jobStore.UpdateOwned(ctx, rowID, ownerID, map[string]any{
		"state":      raw,
		"updated_at": time.Now().UTC(),
	})
	return err == nil && ok
}

func (c *chatService) handleDurableHistorySyncJob(ctx context.Context, row *backgroundjobs.Job) error {
	var payload historyJobPayload
	if err := json.Unmarshal([]byte(row.Payload), &payload); err != nil || payload.Request == nil {
		return fmt.Errorf("invalid history job payload: %w", err)
	}
	job := decodeHistoryJobState(row.State)
	now := time.Now()
	job.ID = row.ID
	job.InstanceID = row.InstanceID
	job.ChatKey = payload.ChatKey
	job.Count = historySyncCount(payload.Request.Count)
	job.Attempts = row.Attempts
	job.Status = HistorySyncJobRunning
	job.Error = ""
	job.NextAttemptAt = nil
	job.CompletedAt = nil
	if row.StartedAt != nil {
		started := *row.StartedAt
		job.StartedAt = &started
	} else {
		job.StartedAt = &now
	}
	job.UpdatedAt = now
	if !c.saveDurableHistoryState(ctx, row.ID, c.jobOwnerID, &job) {
		return context.Canceled
	}

	// Per-instance rate limit across jobs and restarts.
	if last, err := c.jobStore.LastStartedAt(ctx, row.InstanceID, backgroundjobsKindHistorySync, row.ID); err == nil && !last.IsZero() {
		if wait := time.Until(last.Add(historySyncJobMinInterval)); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	sendStarted := time.Now()
	if ok, err := c.jobStore.UpdateOwned(ctx, row.ID, c.jobOwnerID, map[string]any{"started_at": sendStarted.UTC()}); err != nil || !ok {
		return context.Canceled
	}
	job.StartedAt = &sendStarted
	job.UpdatedAt = sendStarted
	if !c.saveDurableHistoryState(ctx, row.ID, c.jobOwnerID, &job) {
		return context.Canceled
	}

	instance := &instance_model.Instance{Id: row.InstanceID}
	sentAt := time.Now()
	var err error
	if c.historyJobSender != nil {
		_, err = c.historyJobSender(ctx, payload.Request, instance)
	} else {
		_, err = c.HistorySyncRequest(ctx, payload.Request, instance)
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		job.Error = err.Error()
		job.UpdatedAt = time.Now()
		if row.Attempts < row.MaxAttempts {
			job.Status = HistorySyncJobQueued
			next := job.UpdatedAt.Add(historySyncJobRetryBackoff * time.Duration(row.Attempts))
			job.NextAttemptAt = &next
		} else {
			job.Status = HistorySyncJobFailed
			completed := time.Now()
			job.CompletedAt = &completed
		}
		_ = c.saveDurableHistoryState(context.Background(), row.ID, c.jobOwnerID, &job)
		return err
	}

	job.Status = HistorySyncJobWaiting
	job.SentAt = &sentAt
	job.Error = ""
	job.NextAttemptAt = nil
	job.UpdatedAt = time.Now()
	if !c.saveDurableHistoryState(ctx, row.ID, c.jobOwnerID, &job) {
		return context.Canceled
	}

	timeout := time.NewTimer(historySyncJobResponseTimeout)
	defer timeout.Stop()
	ticker := time.NewTicker(historySyncJobPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			job.Status = HistorySyncJobTimeout
			job.Error = "history sync response timed out"
			completed := time.Now()
			job.CompletedAt = &completed
			job.UpdatedAt = completed
			_ = c.saveDurableHistoryState(context.Background(), row.ID, c.jobOwnerID, &job)
			return fmt.Errorf("%w: history sync response timed out", backgroundjobs.ErrTimeout)
		case <-ticker.C:
			at, messages := c.lastHistorySyncForChat(row.InstanceID, &HistorySyncJob{Chat: job.Chat, ChatKey: payload.ChatKey})
			if at.After(sentAt) {
				job.Status = HistorySyncJobCompleted
				job.Messages = messages
				job.Error = ""
				completed := time.Now()
				job.CompletedAt = &completed
				job.UpdatedAt = completed
				if !c.saveDurableHistoryState(ctx, row.ID, c.jobOwnerID, &job) {
					return context.Canceled
				}
				return nil
			}
		}
	}
}
