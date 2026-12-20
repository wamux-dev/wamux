package message_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	backgroundjobs "github.com/wamux-dev/wamux/pkg/backgroundjobs"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
)

const (
	backgroundjobsKindMediaRecovery = "media_recovery"
	backgroundjobsKindMediaAudit    = "media_audit"
	mediaRecoveryMaxActive          = 50
)

// ErrMediaRecoveryQueueFull is returned when an instance already has the
// maximum number of active media-recovery jobs.
var ErrMediaRecoveryQueueFull = errors.New("media recovery job queue is full")

type mediaRecoveryPayload struct {
	ChatJid string `json:"chat_jid"`
	Limit   int    `json:"limit"`
}

type mediaAuditPayload struct {
	Limit         int    `json:"limit"`
	Recover       bool   `json:"recover"`
	SingleChat    bool   `json:"single_chat"`
	CanonicalChat string `json:"canonical_chat,omitempty"`
}

// SetJobRuntime wires the durable background job queue. Without a store the
// service keeps using its in-memory maps and goroutines.
func (m *messageService) SetJobRuntime(store *backgroundjobs.Store, ownerID string, ownership backgroundjobs.OwnershipChecker) {
	if m == nil {
		return
	}
	m.runnerMu.Lock()
	m.jobStore = store
	m.jobOwnerID = ownerID
	m.jobOwnership = ownership
	m.runnerMu.Unlock()
}

// StartBackgroundJobs starts durable media recovery/audit workers and resumes
// pending jobs after a restart.
func (m *messageService) StartBackgroundJobs() {
	if m == nil {
		return
	}
	m.runnerMu.Lock()
	if m.jobStore == nil || m.runnerStarted {
		m.runnerMu.Unlock()
		return
	}
	m.runnerStarted = true
	runner := &backgroundjobs.Runner{
		Store:     m.jobStore,
		Kinds:     []string{backgroundjobsKindMediaRecovery, backgroundjobsKindMediaAudit},
		Handler:   m.handleDurableMediaJob,
		OwnerID:   m.jobOwnerID,
		Ownership: m.jobOwnership,
		Logger:    m.loggerWrapper,
		Workers:   2,
	}
	m.jobRunner = runner
	m.runnerMu.Unlock()
	runner.Start()
}

func (m *messageService) handleDurableMediaJob(ctx context.Context, row *backgroundjobs.Job) error {
	switch row.Kind {
	case backgroundjobsKindMediaRecovery:
		return m.handleDurableMediaRecoveryJob(ctx, row)
	case backgroundjobsKindMediaAudit:
		return m.handleDurableMediaAuditJob(ctx, row)
	default:
		return fmt.Errorf("unknown media background job kind %q", row.Kind)
	}
}

func marshalJobPayload(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func (m *messageService) saveDurableMediaState(ctx context.Context, rowID, ownerID, stateJSON string) bool {
	ok, err := m.jobStore.UpdateOwned(ctx, rowID, ownerID, map[string]any{
		"state":      stateJSON,
		"updated_at": time.Now().UTC(),
	})
	return err == nil && ok
}

func recoveryStateJSON(job *MediaRecoveryJob) string {
	raw, _ := json.Marshal(job)
	return string(raw)
}

func auditStateJSON(state *MediaAuditState) string {
	raw, _ := json.Marshal(state)
	return string(raw)
}

func (m *messageService) startDurableRecoveryJob(
	instance *instance_model.Instance,
	chatJid string,
	limit int,
	total, recovered, unavailable int,
	pending map[string]struct{},
) (*MediaBatchRecoveryResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if len(pending) > 0 {
		count, err := m.jobStore.CountActive(ctx, instance.Id, backgroundjobsKindMediaRecovery)
		if err != nil {
			return nil, err
		}
		if count >= mediaRecoveryMaxActive {
			return nil, ErrMediaRecoveryQueueFull
		}
	}
	now := time.Now()
	jobID := newRecoveryJobID()
	job := &MediaRecoveryJob{
		JobID:       jobID,
		ChatJid:     chatJid,
		Status:      MediaRecoveryJobPending,
		Total:       total,
		Recovered:   recovered,
		Pending:     len(pending),
		Unavailable: unavailable,
		StartedAt:   now,
		UpdatedAt:   now,
	}
	if len(pending) == 0 {
		finishRecoveryJobLocked(job)
	}
	row := &backgroundjobs.Job{
		ID:          jobID,
		InstanceID:  instance.Id,
		Kind:        backgroundjobsKindMediaRecovery,
		Status:      backgroundjobs.StatusQueued,
		Payload:     marshalJobPayload(mediaRecoveryPayload{ChatJid: chatJid, Limit: limit}),
		State:       recoveryStateJSON(job),
		MaxAttempts: 3,
		CreatedAt:   now.UTC(),
		UpdatedAt:   now.UTC(),
	}
	if len(pending) == 0 {
		row.Status = backgroundjobs.StatusCompleted
		row.FinishedAt = &now
	}
	if err := m.jobStore.Create(ctx, row); err != nil {
		return nil, err
	}
	if len(pending) > 0 {
		m.StartBackgroundJobs()
	}
	status := MediaRecoveryRecovered
	if len(pending) > 0 {
		status = MediaRecoveryPending
	}
	return &MediaBatchRecoveryResult{
		Status: status, JobID: jobID, Total: total, Recovered: recovered, Pending: len(pending), Unavailable: unavailable,
	}, nil
}

func (m *messageService) handleDurableMediaRecoveryJob(ctx context.Context, row *backgroundjobs.Job) error {
	var payload mediaRecoveryPayload
	if err := json.Unmarshal([]byte(row.Payload), &payload); err != nil || payload.ChatJid == "" {
		return fmt.Errorf("invalid media recovery payload: %w", err)
	}
	if payload.Limit <= 0 || payload.Limit > 100 {
		payload.Limit = 50
	}
	var state MediaRecoveryJob
	_ = json.Unmarshal([]byte(row.State), &state)
	state.JobID = row.ID
	state.ChatJid = payload.ChatJid
	state.Status = MediaRecoveryJobPending
	state.Error = ""
	state.UpdatedAt = time.Now()
	if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, recoveryStateJSON(&state)) {
		return context.Canceled
	}
	instance := &instance_model.Instance{Id: row.InstanceID}
	rows, err := m.listMissingMediaRows(instance, payload.ChatJid, payload.Limit)
	if err != nil {
		return err
	}
	var needRef []message_model.Message
	pending := make(map[string]struct{}, len(rows))
	recovered, unavailable, failed := 0, 0, 0
	for _, r := range rows {
		if r.MediaUrl != "" {
			recovered++
			continue
		}
		if message_content.IsMediaRefUnavailable(r.MediaRef) {
			unavailable++
			continue
		}
		pending[r.MessageID] = struct{}{}
		if message_content.ParseMediaRef(r.MediaRef) == nil {
			needRef = append(needRef, r)
		}
	}
	now := time.Now()
	state.Total = len(rows)
	state.Recovered = recovered
	state.Unavailable = unavailable
	state.Pending = len(pending)
	state.Errors = 0
	state.StartedAt = now
	state.UpdatedAt = now
	if len(pending) == 0 {
		finishDurableRecoveryState(&state)
		if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, recoveryStateJSON(&state)) {
			return context.Canceled
		}
		return nil
	}
	if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, recoveryStateJSON(&state)) {
		return context.Canceled
	}

	var syncStarted time.Time
	if len(needRef) > 0 {
		syncKey := "batchsync:" + instance.Id + "|" + payload.ChatJid
		for !m.tryRecoverySlot(syncKey, 10*time.Second) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		syncStarted = time.Now()
		if err := m.requestChatMediaHistorySync(instance, payload.ChatJid, needRef); err != nil {
			m.clearRecoverySlot(syncKey)
			state.Error = err.Error()
			state.UpdatedAt = time.Now()
			_ = m.saveDurableMediaState(context.Background(), row.ID, row.OwnerID, recoveryStateJSON(&state))
			return err
		}
	}

	deadline := time.Now().Add(90 * time.Second)
	fallbackTried := false
	var fallbackAt time.Time
	for time.Now().Before(deadline) && len(pending) > 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		deltaRecovered, deltaUnavailable, deltaErrors := 0, 0, 0
		for id := range pending {
			r, gerr := m.messageRepository.GetMessageByIDForInstance(instance.Id, id)
			if gerr != nil || r == nil {
				delete(pending, id)
				deltaErrors++
				continue
			}
			if r.MediaUrl != "" {
				delete(pending, id)
				deltaRecovered++
				continue
			}
			if message_content.IsMediaRefUnavailable(r.MediaRef) {
				delete(pending, id)
				deltaUnavailable++
				continue
			}
			if message_content.ParseMediaRef(r.MediaRef) == nil {
				continue
			}
			res, rerr := m.RecoverMedia(r.MessageID, instance)
			if rerr != nil {
				if errors.Is(rerr, ErrMediaNotRecoverable) || errors.Is(rerr, ErrMediaNotFound) ||
					errors.Is(rerr, ErrMediaTooLarge) || errors.Is(rerr, ErrMediaStorageNotConfigured) {
					delete(pending, id)
					if errors.Is(rerr, ErrMediaNotRecoverable) {
						deltaUnavailable++
					} else {
						deltaErrors++
					}
				}
				continue
			}
			if res != nil && res.Status == MediaRecoveryRecovered {
				delete(pending, id)
				deltaRecovered++
			}
		}
		if len(pending) > 0 && m.whatsmeowService != nil && !syncStarted.IsZero() {
			at, _ := m.whatsmeowService.LastHistorySyncForChat(instance.Id, payload.ChatJid)
			if fallbackTried && time.Since(fallbackAt) > 15*time.Second {
				at = time.Now()
			}
			if at.After(syncStarted) {
				if !fallbackTried {
					fallbackTried = true
					fallbackAt = time.Now()
					_ = m.requestNewestHistoryFallback(instance, payload.ChatJid)
					syncStarted = fallbackAt
				} else {
					for id := range pending {
						r, gerr := m.messageRepository.GetMessageByIDForInstance(instance.Id, id)
						if gerr == nil && r != nil && r.MediaUrl == "" && message_content.ParseMediaRef(r.MediaRef) == nil {
							if _, merr := m.messageRepository.MarkMediaRefUnavailable(instance.Id, id); merr == nil {
								delete(pending, id)
								deltaUnavailable++
							}
						}
					}
				}
			}
		}
		recovered += deltaRecovered
		unavailable += deltaUnavailable
		failed += deltaErrors
		state.Recovered = recovered
		state.Unavailable = unavailable
		state.Errors = failed
		state.Pending = len(pending)
		state.UpdatedAt = time.Now()
		if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, recoveryStateJSON(&state)) {
			return context.Canceled
		}
		if len(pending) > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}
	if len(pending) > 0 {
		finish := time.Now()
		state.Status = MediaRecoveryJobPartial
		state.Pending = len(pending)
		state.FinishedAt = &finish
		state.UpdatedAt = finish
	} else {
		finishDurableRecoveryState(&state)
	}
	if !m.saveDurableMediaState(context.Background(), row.ID, row.OwnerID, recoveryStateJSON(&state)) {
		return context.Canceled
	}
	if m.recoveryObserver != nil {
		m.recoveryObserver.ObserveMediaRecovery("batch", "recovered", recovered)
		m.recoveryObserver.ObserveMediaRecovery("batch", "unavailable", unavailable)
		m.recoveryObserver.ObserveMediaRecovery("batch", "error", failed)
	}
	return nil
}

func finishDurableRecoveryState(job *MediaRecoveryJob) {
	finish := time.Now()
	job.Pending = 0
	job.FinishedAt = &finish
	job.UpdatedAt = finish
	switch {
	case job.Recovered > 0 && job.Unavailable == 0 && job.Errors == 0:
		job.Status = MediaRecoveryJobRecovered
	case job.Recovered > 0 || job.Unavailable > 0 || job.Errors > 0:
		job.Status = MediaRecoveryJobPartial
	default:
		job.Status = MediaRecoveryJobFailed
	}
}

func (m *messageService) durableRecoveryJobFromRow(row *backgroundjobs.Job) MediaRecoveryJob {
	var payload mediaRecoveryPayload
	_ = json.Unmarshal([]byte(row.Payload), &payload)
	var job MediaRecoveryJob
	_ = json.Unmarshal([]byte(row.State), &job)
	job.JobID = row.ID
	if job.ChatJid == "" {
		job.ChatJid = payload.ChatJid
	}
	if job.StartedAt.IsZero() {
		job.StartedAt = row.CreatedAt
	}
	if job.UpdatedAt.IsZero() {
		job.UpdatedAt = row.UpdatedAt
	}
	if job.Status == "" {
		job.Status = MediaRecoveryJobPending
	}
	switch row.Status {
	case backgroundjobs.StatusQueued, backgroundjobs.StatusRunning:
		if job.Status == "" {
			job.Status = MediaRecoveryJobPending
		}
	case backgroundjobs.StatusFailed:
		job.Status = MediaRecoveryJobFailed
		if row.Error != "" {
			job.Error = row.Error
		}
		if row.FinishedAt != nil {
			job.FinishedAt = row.FinishedAt
		}
	case backgroundjobs.StatusCancelled:
		job.Status = "cancelled"
		if row.FinishedAt != nil {
			job.FinishedAt = row.FinishedAt
		}
	case backgroundjobs.StatusCompleted:
		if job.FinishedAt == nil {
			job.FinishedAt = row.FinishedAt
		}
	}
	return job
}

func (m *messageService) listMediaRecoveryJobsDurable(instance *instance_model.Instance) []MediaRecoveryJob {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := m.jobStore.ListForInstance(ctx, instance.Id, backgroundjobsKindMediaRecovery, mediaRecoveryMaxJobs)
	if err != nil {
		if m.loggerWrapper != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to list durable media recovery jobs: %v", instance.Id, err)
		}
		return []MediaRecoveryJob{}
	}
	out := make([]MediaRecoveryJob, 0, len(rows))
	for i := range rows {
		out = append(out, m.durableRecoveryJobFromRow(&rows[i]))
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].UpdatedAt.After(out[j-1].UpdatedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	if len(out) > mediaRecoveryMaxJobs {
		out = out[:mediaRecoveryMaxJobs]
	}
	return out
}

func (m *messageService) durableAuditStateFromRow(row *backgroundjobs.Job) *MediaAuditState {
	state := &MediaAuditState{Chats: []MediaAuditChatState{}}
	if row == nil {
		return state
	}
	if strings.TrimSpace(row.State) != "" {
		_ = json.Unmarshal([]byte(row.State), state)
	}
	if state.Chats == nil {
		state.Chats = []MediaAuditChatState{}
	}
	if state.JobID == "" {
		state.JobID = row.ID
	}
	if state.UpdatedAt.IsZero() {
		state.UpdatedAt = row.UpdatedAt
	}
	if state.StartedAt == nil && row.StartedAt != nil {
		state.StartedAt = row.StartedAt
	}
	switch row.Status {
	case backgroundjobs.StatusCancelled:
		if state.Status != MediaAuditCancelled {
			state.Status = MediaAuditCancelled
			if row.FinishedAt != nil {
				state.FinishedAt = row.FinishedAt
			}
		}
	case backgroundjobs.StatusFailed:
		if state.Status != MediaAuditCancelled && state.Status != MediaAuditFailed {
			state.Status = MediaAuditFailed
		}
		if state.Error == "" {
			state.Error = row.Error
		}
		if row.FinishedAt != nil {
			state.FinishedAt = row.FinishedAt
		}
	}
	return state
}

func (m *messageService) activeDurableAudit(instance *instance_model.Instance) *MediaAuditState {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := m.jobStore.ListForInstance(ctx, instance.Id, backgroundjobsKindMediaAudit, 10)
	if err != nil {
		return nil
	}
	for i := range rows {
		switch rows[i].Status {
		case backgroundjobs.StatusQueued, backgroundjobs.StatusRunning, backgroundjobs.StatusWaiting:
			return m.durableAuditStateFromRow(&rows[i])
		}
	}
	return nil
}

func (m *messageService) startDurableMediaAuditJob(instance *instance_model.Instance, state MediaAuditState, payload mediaAuditPayload) (*MediaAuditState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state.Status = MediaAuditRunning
	row := &backgroundjobs.Job{
		ID:          state.JobID,
		InstanceID:  instance.Id,
		Kind:        backgroundjobsKindMediaAudit,
		Status:      backgroundjobs.StatusQueued,
		Payload:     marshalJobPayload(payload),
		State:       auditStateJSON(&state),
		MaxAttempts: 3,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := m.jobStore.Create(ctx, row); err != nil {
		return nil, err
	}
	m.StartBackgroundJobs()
	out := cloneAuditState(state)
	return out, nil
}

func (m *messageService) getMediaAuditDurable(instance *instance_model.Instance) (*MediaAuditState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := m.jobStore.ListForInstance(ctx, instance.Id, backgroundjobsKindMediaAudit, 1)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &MediaAuditState{Status: MediaAuditIdle, UpdatedAt: time.Now(), Chats: []MediaAuditChatState{}}, nil
	}
	return m.durableAuditStateFromRow(&rows[0]), nil
}

func (m *messageService) cancelMediaAuditDurable(instance *instance_model.Instance) (*MediaAuditState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := m.jobStore.ListForInstance(ctx, instance.Id, backgroundjobsKindMediaAudit, 5)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &MediaAuditState{Status: MediaAuditIdle, UpdatedAt: time.Now(), Chats: []MediaAuditChatState{}}, nil
	}
	for i := range rows {
		row := &rows[i]
		if row.Status != backgroundjobs.StatusQueued && row.Status != backgroundjobs.StatusRunning && row.Status != backgroundjobs.StatusWaiting {
			continue
		}
		updated, cerr := m.jobStore.Cancel(ctx, row.ID, instance.Id)
		if cerr != nil {
			return nil, cerr
		}
		state := m.durableAuditStateFromRow(updated)
		now := time.Now()
		state.Status = MediaAuditCancelled
		state.FinishedAt = &now
		state.UpdatedAt = now
		state.CurrentChat = ""
		raw := auditStateJSON(state)
		_, _ = m.jobStore.UpdateForInstance(ctx, row.ID, instance.Id, map[string]any{
			"state":      raw,
			"updated_at": now.UTC(),
		})
		return state, nil
	}
	return m.durableAuditStateFromRow(&rows[0]), nil
}

func (m *messageService) handleDurableMediaAuditJob(ctx context.Context, row *backgroundjobs.Job) error {
	var payload mediaAuditPayload
	if err := json.Unmarshal([]byte(row.Payload), &payload); err != nil {
		return fmt.Errorf("invalid media audit payload: %w", err)
	}
	state := m.durableAuditStateFromRow(row)
	state.JobID = row.ID
	state.Status = MediaAuditRunning
	state.Error = ""
	state.FinishedAt = nil
	state.UpdatedAt = time.Now()
	if state.StartedAt == nil {
		started := time.Now()
		state.StartedAt = &started
	}
	if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, auditStateJSON(state)) {
		return context.Canceled
	}
	instance := &instance_model.Instance{Id: row.InstanceID}
	finish := func(status, errText string) error {
		now := time.Now()
		state.Status = status
		state.Error = errText
		state.FinishedAt = &now
		state.CurrentChat = ""
		state.UpdatedAt = now
		if ok := m.saveDurableMediaState(context.Background(), row.ID, row.OwnerID, auditStateJSON(state)); !ok {
			return context.Canceled
		}
		if m.recoveryObserver != nil {
			m.recoveryObserver.ObserveMediaAudit(status)
		}
		if m.loggerWrapper != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] media audit %s: chats=%d total=%d recoverable=%d needs_sync=%d unavailable=%d recovered=%d pending=%d errors=%d",
				instance.Id, status, state.Totals.Chats, state.Totals.Total, state.Totals.Recoverable,
				state.Totals.NeedsHistorySync, state.Totals.Unavailable, state.Recovered, state.Pending, state.Errors)
		}
		return nil
	}
	for i := range state.Chats {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if state.Chats[i].Status == "completed" || state.Chats[i].Status == "failed" || state.Chats[i].Status == "classified" {
			continue
		}
		if !payload.SingleChat && i >= mediaAuditMaxChats {
			break
		}
		chat := state.Chats[i]
		state.CurrentChat = chat.ChatJid
		state.Chats[i].Status = "running"
		state.UpdatedAt = time.Now()
		if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, auditStateJSON(state)) {
			return context.Canceled
		}
		if !payload.Recover {
			processed := int(chat.Total)
			if processed > payload.Limit {
				processed = payload.Limit
			}
			state.Chats[i].Processed = processed
			state.Chats[i].Status = "classified"
			state.Processed += processed
			state.UpdatedAt = time.Now()
			if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, auditStateJSON(state)) {
				return context.Canceled
			}
			continue
		}
		res, err := m.RecoverChatMedia(&RecoverChatMediaStruct{Chat: chat.ChatJid, Limit: payload.Limit}, instance)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			state.Chats[i].Errors++
			state.Chats[i].Error = err.Error()
			state.Chats[i].Status = "failed"
			state.Errors++
		} else if res != nil {
			state.Chats[i].Processed = res.Total
			state.Chats[i].Recovered = res.Recovered
			state.Chats[i].Pending = res.Pending
			state.Chats[i].UnavailableResult = res.Unavailable
			state.Chats[i].JobID = res.JobID
			if res.Pending > 0 {
				state.Chats[i].Status = "pending"
			} else {
				state.Chats[i].Status = "completed"
			}
			state.Processed += res.Total
			state.Recovered += res.Recovered
			state.Pending += res.Pending
			state.Unavailable += res.Unavailable
		}
		state.UpdatedAt = time.Now()
		if !m.saveDurableMediaState(ctx, row.ID, row.OwnerID, auditStateJSON(state)) {
			return context.Canceled
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return finish(MediaAuditCompleted, "")
}
