package message_service

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
	"github.com/wamux-dev/wamux/pkg/safego"
)

const (
	MediaRecoveryJobPending     = "pending"
	MediaRecoveryJobRecovered   = "recovered"
	MediaRecoveryJobPartial     = "partial"
	MediaRecoveryJobFailed      = "failed"
	MediaAuditIdle              = "idle"
	MediaAuditRunning           = "running"
	MediaAuditCompleted         = "completed"
	MediaAuditCancelled         = "cancelled"
	MediaAuditFailed            = "failed"
	mediaAuditDefaultLimit      = 20
	mediaAuditMaxLimit          = 100
	mediaAuditMaxChats          = 10
	mediaAuditHistoryBatchCount = 50
	mediaRecoveryMaxJobs        = 50
)

// MediaRecoveryJob exposes the progress of one per-chat batch recovery.
type MediaRecoveryJob struct {
	JobID       string     `json:"job_id"`
	ChatJid     string     `json:"chat_jid"`
	Status      string     `json:"status"`
	Total       int        `json:"total"`
	Recovered   int        `json:"recovered"`
	Pending     int        `json:"pending"`
	Unavailable int        `json:"unavailable"`
	Errors      int        `json:"errors"`
	Error       string     `json:"error,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

func newRecoveryJobID() string { return uuid.NewString() }

// MediaAuditRequestStruct is the body of POST /chat/media-recovery/audit.
type MediaAuditRequestStruct struct {
	Chat    string `json:"chat,omitempty" example:"5511999999999@s.whatsapp.net"`
	Limit   int    `json:"limit,omitempty" example:"20"`
	Recover *bool  `json:"recover,omitempty" example:"true"`
}

// MediaAuditTotals summarizes missing attachments across all chats.
type MediaAuditTotals struct {
	Chats            int   `json:"chats"`
	Total            int64 `json:"total"`
	Recoverable      int64 `json:"recoverable"`
	NeedsHistorySync int64 `json:"needs_history_sync"`
	Unavailable      int64 `json:"unavailable"`
}

// MediaAuditChatState is one chat's classification and recovery outcome.
type MediaAuditChatState struct {
	ChatJid           string `json:"chat_jid"`
	Total             int64  `json:"total"`
	Recoverable       int64  `json:"recoverable"`
	NeedsHistorySync  int64  `json:"needs_history_sync"`
	Unavailable       int64  `json:"unavailable"`
	Processed         int    `json:"processed"`
	Recovered         int    `json:"recovered"`
	Pending           int    `json:"pending"`
	UnavailableResult int    `json:"unavailable_result"`
	Errors            int    `json:"errors"`
	JobID             string `json:"job_id,omitempty"`
	Status            string `json:"status"`
	Error             string `json:"error,omitempty"`
}

// MediaAuditState is the report returned by the audit endpoints.
type MediaAuditState struct {
	JobID       string                `json:"job_id,omitempty"`
	Status      string                `json:"status"`
	StartedAt   *time.Time            `json:"started_at,omitempty"`
	FinishedAt  *time.Time            `json:"finished_at,omitempty"`
	UpdatedAt   time.Time             `json:"updated_at"`
	Totals      MediaAuditTotals      `json:"totals"`
	Chats       []MediaAuditChatState `json:"chats"`
	Recover     bool                  `json:"recover"`
	Limit       int                   `json:"limit"`
	CurrentChat string                `json:"current_chat,omitempty"`
	Processed   int                   `json:"processed"`
	Recovered   int                   `json:"recovered"`
	Pending     int                   `json:"pending"`
	Unavailable int                   `json:"unavailable"`
	Errors      int                   `json:"errors"`
	Error       string                `json:"error,omitempty"`
	Truncated   bool                  `json:"truncated,omitempty"`
}

type mediaAuditRun struct {
	cancel context.CancelFunc
	state  MediaAuditState
}

func mediaStateOf(row *message_model.Message) string {
	if row == nil {
		return ""
	}
	if row.MediaUrl != "" {
		return "stored"
	}
	switch row.MessageType {
	case "image", "video", "audio", "document", "sticker":
	default:
		return ""
	}
	if message_content.IsMediaRefUnavailable(row.MediaRef) {
		return "unavailable"
	}
	if message_content.ParseMediaRef(row.MediaRef) != nil {
		return "recoverable"
	}
	return "needs_history_sync"
}

func annotateMediaStates(rows []message_model.Message) {
	for i := range rows {
		rows[i].MediaState = mediaStateOf(&rows[i])
	}
}

func (m *messageService) putRecoveryJob(job *MediaRecoveryJob) {
	if job == nil {
		return
	}
	m.jobsMu.Lock()
	defer m.jobsMu.Unlock()
	if m.recoveryJobs == nil {
		m.recoveryJobs = make(map[string]*MediaRecoveryJob)
	}
	m.recoveryJobs[job.JobID] = job
	if len(m.recoveryJobs) > mediaRecoveryMaxJobs {
		type pair struct {
			id string
			at time.Time
		}
		pairs := make([]pair, 0, len(m.recoveryJobs))
		for id, j := range m.recoveryJobs {
			pairs = append(pairs, pair{id: id, at: j.UpdatedAt})
		}
		sort.Slice(pairs, func(i, j int) bool { return pairs[i].at.Before(pairs[j].at) })
		for len(m.recoveryJobs) > mediaRecoveryMaxJobs && len(pairs) > 0 {
			delete(m.recoveryJobs, pairs[0].id)
			pairs = pairs[1:]
		}
	}
}

func finishRecoveryJobLocked(job *MediaRecoveryJob) {
	if job == nil || job.Pending > 0 {
		return
	}
	if job.FinishedAt != nil {
		return
	}
	now := time.Now()
	job.FinishedAt = &now
	job.UpdatedAt = now
	switch {
	case job.Recovered > 0 && job.Unavailable == 0 && job.Errors == 0:
		job.Status = MediaRecoveryJobRecovered
	case job.Recovered > 0 || job.Unavailable > 0 || job.Errors > 0:
		job.Status = MediaRecoveryJobPartial
	default:
		job.Status = MediaRecoveryJobFailed
	}
}

func (m *messageService) updateRecoveryJobDelta(jobID string, pending, recovered, unavailable, failed int) {
	if jobID == "" {
		return
	}
	var finished *MediaRecoveryJob
	m.jobsMu.Lock()
	job := m.recoveryJobs[jobID]
	if job != nil {
		wasFinished := job.FinishedAt != nil
		job.Pending = pending
		job.Recovered += recovered
		job.Unavailable += unavailable
		job.Errors += failed
		job.UpdatedAt = time.Now()
		finishRecoveryJobLocked(job)
		if !wasFinished && job.FinishedAt != nil {
			copyJob := *job
			finished = &copyJob
		}
	}
	m.jobsMu.Unlock()
	if m.recoveryObserver != nil && (recovered > 0 || unavailable > 0 || failed > 0) {
		m.recoveryObserver.ObserveMediaRecovery("batch", "recovered", recovered)
		m.recoveryObserver.ObserveMediaRecovery("batch", "unavailable", unavailable)
		m.recoveryObserver.ObserveMediaRecovery("batch", "error", failed)
	}
	if finished != nil && m.loggerWrapper != nil {
		m.loggerWrapper.GetLogger(finished.ChatJid).LogInfo(
			"[%s] media recovery job %s %s: total=%d recovered=%d unavailable=%d errors=%d pending=%d",
			finished.ChatJid, finished.JobID, finished.Status, finished.Total, finished.Recovered,
			finished.Unavailable, finished.Errors, finished.Pending,
		)
	}
}

func (m *messageService) closeRecoveryJob(jobID, status string) {
	if jobID == "" {
		return
	}
	m.jobsMu.Lock()
	job := m.recoveryJobs[jobID]
	if job != nil {
		now := time.Now()
		job.Status = status
		job.FinishedAt = &now
		job.UpdatedAt = now
	}
	m.jobsMu.Unlock()
}

func (m *messageService) failRecoveryJob(jobID, errText string) {
	if jobID == "" {
		return
	}
	m.jobsMu.Lock()
	job := m.recoveryJobs[jobID]
	if job != nil {
		now := time.Now()
		job.Status = MediaRecoveryJobFailed
		job.Errors++
		job.Error = errText
		job.FinishedAt = &now
		job.UpdatedAt = now
	}
	m.jobsMu.Unlock()
}

// ListMediaRecoveryJobs returns recent jobs for the instance for progress UI.
func (m *messageService) ListMediaRecoveryJobs(instance *instance_model.Instance) []MediaRecoveryJob {
	if instance == nil {
		return []MediaRecoveryJob{}
	}
	if m.jobStore != nil {
		return m.listMediaRecoveryJobsDurable(instance)
	}
	m.jobsMu.Lock()
	defer m.jobsMu.Unlock()
	out := make([]MediaRecoveryJob, 0, len(m.recoveryJobs))
	for _, job := range m.recoveryJobs {
		out = append(out, *job)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if len(out) > mediaRecoveryMaxJobs {
		out = out[:mediaRecoveryMaxJobs]
	}
	return out
}

func cloneAuditState(state MediaAuditState) *MediaAuditState {
	copyState := state
	copyState.Chats = append([]MediaAuditChatState(nil), state.Chats...)
	if state.StartedAt != nil {
		t := *state.StartedAt
		copyState.StartedAt = &t
	}
	if state.FinishedAt != nil {
		t := *state.FinishedAt
		copyState.FinishedAt = &t
	}
	return &copyState
}

// GetMediaAudit returns the running or most recent audit for an instance.
func (m *messageService) GetMediaAudit(instance *instance_model.Instance) (*MediaAuditState, error) {
	if instance == nil {
		return nil, errors.New("invalid instance")
	}
	if m.jobStore != nil {
		return m.getMediaAuditDurable(instance)
	}
	m.auditMu.Lock()
	defer m.auditMu.Unlock()
	if run, ok := m.auditRuns[instance.Id]; ok && run != nil {
		return cloneAuditState(run.state), nil
	}
	return &MediaAuditState{Status: MediaAuditIdle, UpdatedAt: time.Now(), Chats: []MediaAuditChatState{}}, nil
}

// StartMediaAudit classifies missing media and starts bounded recovery in the
// background. A concurrent run for the same instance is returned as-is.
func (m *messageService) StartMediaAudit(data *MediaAuditRequestStruct, instance *instance_model.Instance) (*MediaAuditState, error) {
	if instance == nil || m.messageRepository == nil {
		return nil, errors.New("invalid instance")
	}
	if data == nil {
		data = &MediaAuditRequestStruct{}
	}
	limit := data.Limit
	if limit <= 0 {
		limit = mediaAuditDefaultLimit
	}
	if limit > mediaAuditMaxLimit {
		limit = mediaAuditMaxLimit
	}
	recover := data.Recover == nil || *data.Recover

	m.auditMu.Lock()
	if existing, ok := m.auditRuns[instance.Id]; ok && existing != nil && existing.state.Status == MediaAuditRunning {
		out := cloneAuditState(existing.state)
		m.auditMu.Unlock()
		return out, nil
	}
	m.auditMu.Unlock()

	chatFilter := strings.TrimSpace(data.Chat)
	canonicalFilter := ""
	if chatFilter != "" {
		var ok bool
		canonicalFilter, ok = m.canonicalChat(instance.Id, chatFilter)
		if !ok {
			return nil, errors.New("invalid chat")
		}
	}
	if m.jobStore != nil {
		if active := m.activeDurableAudit(instance); active != nil {
			return cloneAuditState(*active), nil
		}
	}
	statsByChat := make(map[string]message_repository.MediaRecoveryChatStats)
	if canonicalFilter != "" {
		for _, variant := range m.chatJidVariants(instance.Id, canonicalFilter) {
			rows, err := m.messageRepository.MediaRecoveryChatStats(instance.Id, variant, 500)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				mergeStats := statsByChat[canonicalFilter]
				mergeStats.ChatJid = canonicalFilter
				mergeStats.Total += row.Total
				mergeStats.Recoverable += row.Recoverable
				mergeStats.NeedsHistorySync += row.NeedsHistorySync
				mergeStats.Unavailable += row.Unavailable
				statsByChat[canonicalFilter] = mergeStats
			}
		}
	} else {
		rows, err := m.messageRepository.MediaRecoveryChatStats(instance.Id, "", 100)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			statsByChat[row.ChatJid] = row
		}
	}

	stats := make([]message_repository.MediaRecoveryChatStats, 0, len(statsByChat))
	for _, row := range statsByChat {
		if row.Total > 0 {
			stats = append(stats, row)
		}
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Total != stats[j].Total {
			return stats[i].Total > stats[j].Total
		}
		return stats[i].ChatJid < stats[j].ChatJid
	})
	now := time.Now()
	state := MediaAuditState{
		JobID:     uuid.NewString(),
		Status:    MediaAuditRunning,
		StartedAt: &now,
		UpdatedAt: now,
		Recover:   recover,
		Limit:     limit,
		Chats:     make([]MediaAuditChatState, 0, len(stats)),
	}
	for _, row := range stats {
		state.Totals.Chats++
		state.Totals.Total += row.Total
		state.Totals.Recoverable += row.Recoverable
		state.Totals.NeedsHistorySync += row.NeedsHistorySync
		state.Totals.Unavailable += row.Unavailable
		state.Chats = append(state.Chats, MediaAuditChatState{
			ChatJid:          row.ChatJid,
			Total:            row.Total,
			Recoverable:      row.Recoverable,
			NeedsHistorySync: row.NeedsHistorySync,
			Unavailable:      row.Unavailable,
			Status:           "pending",
		})
	}
	if len(state.Chats) > mediaAuditMaxChats && canonicalFilter == "" {
		state.Truncated = true
	}
	if m.jobStore != nil {
		return m.startDurableMediaAuditJob(instance, state, mediaAuditPayload{
			Limit: limit, Recover: recover, SingleChat: canonicalFilter != "", CanonicalChat: canonicalFilter,
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	run := &mediaAuditRun{cancel: cancel, state: state}
	m.auditMu.Lock()
	if m.auditRuns == nil {
		m.auditRuns = make(map[string]*mediaAuditRun)
	}
	m.auditRuns[instance.Id] = run
	out := cloneAuditState(run.state)
	m.auditMu.Unlock()

	safego.Go("media-audit", func() {
		m.runMediaAudit(ctx, instance, run, canonicalFilter != "", limit, recover)
	})
	return out, nil
}

func (m *messageService) runMediaAudit(ctx context.Context, instance *instance_model.Instance, run *mediaAuditRun, singleChat bool, limit int, recover bool) {
	finish := func(status, errText string) {
		now := time.Now()
		m.auditMu.Lock()
		run.state.Status = status
		run.state.Error = errText
		run.state.UpdatedAt = now
		run.state.FinishedAt = &now
		run.state.CurrentChat = ""
		m.auditMu.Unlock()
		if m.recoveryObserver != nil {
			m.recoveryObserver.ObserveMediaAudit(status)
		}
		if m.loggerWrapper != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] media audit %s: chats=%d total=%d recoverable=%d needs_sync=%d unavailable=%d recovered=%d pending=%d errors=%d",
				instance.Id, status, run.state.Totals.Chats, run.state.Totals.Total, run.state.Totals.Recoverable,
				run.state.Totals.NeedsHistorySync, run.state.Totals.Unavailable, run.state.Recovered, run.state.Pending, run.state.Errors)
		}
	}

	for i := range run.state.Chats {
		if ctx.Err() != nil {
			finish(MediaAuditCancelled, "")
			return
		}
		if !singleChat && i >= mediaAuditMaxChats {
			break
		}
		chat := run.state.Chats[i]
		m.auditMu.Lock()
		run.state.CurrentChat = chat.ChatJid
		run.state.Chats[i].Status = "running"
		run.state.UpdatedAt = time.Now()
		m.auditMu.Unlock()

		if !recover {
			m.auditMu.Lock()
			processed := int(chat.Total)
			if processed > limit {
				processed = limit
			}
			run.state.Chats[i].Processed = processed
			run.state.Chats[i].Status = "classified"
			run.state.Processed += processed
			run.state.UpdatedAt = time.Now()
			m.auditMu.Unlock()
			continue
		}

		res, err := m.RecoverChatMedia(&RecoverChatMediaStruct{Chat: chat.ChatJid, Limit: limit}, instance)
		if ctx.Err() != nil {
			finish(MediaAuditCancelled, "")
			return
		}
		m.auditMu.Lock()
		if err != nil {
			run.state.Chats[i].Errors++
			run.state.Chats[i].Error = err.Error()
			run.state.Chats[i].Status = "failed"
			run.state.Errors++
		} else if res != nil {
			run.state.Chats[i].Processed = res.Total
			run.state.Chats[i].Recovered = res.Recovered
			run.state.Chats[i].Pending = res.Pending
			run.state.Chats[i].UnavailableResult = res.Unavailable
			run.state.Chats[i].JobID = res.JobID
			if res.Pending > 0 {
				run.state.Chats[i].Status = "pending"
			} else {
				run.state.Chats[i].Status = "completed"
			}
			run.state.Processed += res.Total
			run.state.Recovered += res.Recovered
			run.state.Pending += res.Pending
			run.state.Unavailable += res.Unavailable
		}
		run.state.UpdatedAt = time.Now()
		m.auditMu.Unlock()

		select {
		case <-ctx.Done():
			finish(MediaAuditCancelled, "")
			return
		case <-time.After(150 * time.Millisecond):
		}
	}
	finish(MediaAuditCompleted, "")
}

// CancelMediaAudit cancels a running audit and returns its current state.
func (m *messageService) CancelMediaAudit(instance *instance_model.Instance) (*MediaAuditState, error) {
	if instance == nil {
		return nil, errors.New("invalid instance")
	}
	if m.jobStore != nil {
		return m.cancelMediaAuditDurable(instance)
	}
	m.auditMu.Lock()
	defer m.auditMu.Unlock()
	run, ok := m.auditRuns[instance.Id]
	if !ok || run == nil {
		return &MediaAuditState{Status: MediaAuditIdle, UpdatedAt: time.Now(), Chats: []MediaAuditChatState{}}, nil
	}
	if run.cancel != nil && run.state.Status == MediaAuditRunning {
		run.cancel()
		run.state.UpdatedAt = time.Now()
	}
	return cloneAuditState(run.state), nil
}

// requestNewestHistoryFallback tries WhatsApp's newer on-demand sync request
// types when the classic reverse-history request yields no messages.
func (m *messageService) requestNewestHistoryFallback(instance *instance_model.Instance, chatJid string) error {
	if m.clientPointer == nil || m.loggerWrapper == nil {
		return errors.New("no active client for history fallback")
	}
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}
	_ = chatJid // the recent-conversations request is account-scoped
	requests := []*waE2E.Message{
		buildRecentConversationsRequest(25, 20),
		buildFullHistorySyncOnDemandRequest(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var firstErr error
	sent := 0
	for _, req := range requests {
		if _, err := client.SendPeerMessage(ctx, req); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		sent++
	}
	if sent == 0 {
		if firstErr == nil {
			firstErr = errors.New("history fallback request rejected")
		}
		return firstErr
	}
	if m.loggerWrapper != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Requested newest-history fallback sync for %s (%d request(s) accepted)", instance.Id, chatJid, sent)
	}
	return nil
}

// buildRecentConversationsRequest constructs PeerDataOperationRequestType 15
// with the newer recentConversationsOnDemandRequest field (wire 13) that the
// pinned generated binding does not expose yet.
func buildRecentConversationsRequest(conversationCount, messagesPerConversation int) *waE2E.Message {
	inner := protowire.AppendTag(nil, 1, protowire.VarintType)
	inner = protowire.AppendVarint(inner, uint64(maxInt(conversationCount, 0)))
	inner = protowire.AppendTag(inner, 2, protowire.VarintType)
	inner = protowire.AppendVarint(inner, uint64(maxInt(messagesPerConversation, 0)))
	typ := waE2E.PeerDataOperationRequestType(15)
	base := &waE2E.PeerDataOperationRequestMessage{PeerDataOperationRequestType: &typ}
	raw, err := proto.Marshal(base)
	if err == nil {
		raw = protowire.AppendTag(raw, 13, protowire.BytesType)
		raw = protowire.AppendBytes(raw, inner)
		var parsed waE2E.PeerDataOperationRequestMessage
		if proto.Unmarshal(raw, &parsed) == nil {
			base = &parsed
		}
	}
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type:                            waE2E.ProtocolMessage_PEER_DATA_OPERATION_REQUEST_MESSAGE.Enum(),
		PeerDataOperationRequestMessage: base,
	}}
}

func buildFullHistorySyncOnDemandRequest() *waE2E.Message {
	from := uint64(time.Now().AddDate(0, 0, -365).Unix())
	req := &waE2E.PeerDataOperationRequestMessage_FullHistorySyncOnDemandRequest{
		RequestMetadata: &waE2E.FullHistorySyncOnDemandRequestMetadata{
			RequestID: proto.String(uuid.NewString()),
		},
		FullHistorySyncOnDemandConfig: &waE2E.FullHistorySyncOnDemandConfig{
			HistoryFromTimestamp: proto.Uint64(from),
			HistoryDurationDays:  proto.Uint32(365),
		},
	}
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_PEER_DATA_OPERATION_REQUEST_MESSAGE.Enum(),
		PeerDataOperationRequestMessage: &waE2E.PeerDataOperationRequestMessage{
			PeerDataOperationRequestType:   waE2E.PeerDataOperationRequestType_FULL_HISTORY_SYNC_ON_DEMAND.Enum(),
			FullHistorySyncOnDemandRequest: req,
		},
	}}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// HistoryContextQuery asks for a small window of messages centered around one
// message id (GET /chat/history/context).
type HistoryContextQuery struct {
	Chat      string `json:"chat"`
	MessageID string `json:"message_id"`
	Limit     int    `json:"limit,omitempty"`
	// Direction is empty for a centered window, or "older"/"newer" to load a
	// page adjacent to message_id while inspecting a jump context.
	Direction string `json:"direction,omitempty"`
}

// HistoryContextResult is a window around a target message, newest first.
type HistoryContextResult struct {
	Messages        []message_model.Message `json:"messages"`
	HasOlder        bool                    `json:"has_older"`
	HasNewer        bool                    `json:"has_newer"`
	TargetMessageID string                  `json:"target_message_id"`
}

// ErrMessageContextNotFound means the target message does not belong to the
// requested conversation/instance.
var ErrMessageContextNotFound = errors.New("message not found in chat")

// GetHistoryContext returns the loaded-window alternative for jumping to a
// search hit: a page of context around the target instead of fetching every
// page between it and the newest message.
func (m *messageService) GetHistoryContext(data *HistoryContextQuery, instance *instance_model.Instance) (*HistoryContextResult, error) {
	if data == nil || instance == nil || strings.TrimSpace(data.Chat) == "" || strings.TrimSpace(data.MessageID) == "" {
		return nil, errors.New("invalid request")
	}
	chatJid, ok := m.canonicalChat(instance.Id, data.Chat)
	if !ok {
		return nil, errors.New("invalid chat")
	}
	target, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, data.MessageID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, ErrMessageContextNotFound
	}
	variants := m.chatJidVariants(instance.Id, chatJid)
	inChat := false
	for _, variant := range variants {
		if target.ChatJid == variant || target.ChatJid == chatJid {
			inChat = true
			break
		}
	}
	if !inChat {
		return nil, ErrMessageContextNotFound
	}
	limit := data.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	direction := strings.ToLower(strings.TrimSpace(data.Direction))
	if direction != "" && direction != "older" && direction != "newer" {
		return nil, errors.New("invalid direction")
	}
	if direction == "older" {
		var rows []message_model.Message
		for _, variant := range variants {
			part, ferr := m.messageRepository.ListMessagesFiltered(instance.Id, variant, message_repository.MessageFilter{
				Before: target.Timestamp, BeforeID: target.Id, Limit: limit + 1, Exact: true,
			})
			if ferr != nil {
				return nil, ferr
			}
			rows = append(rows, part...)
		}
		rows = mergeMessagesByID(rows)
		hasMore := len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		annotateMediaStates(rows)
		return &HistoryContextResult{
			Messages: rows, HasOlder: hasMore, HasNewer: false, TargetMessageID: target.MessageID,
		}, nil
	}
	if direction == "newer" {
		var rows []message_model.Message
		for _, variant := range variants {
			part, ferr := m.messageRepository.ListMessagesNewer(instance.Id, variant, target.Timestamp, target.Id, limit+1)
			if ferr != nil {
				return nil, ferr
			}
			rows = append(rows, part...)
		}
		rows = mergeMessagesByID(rows)
		// Keep the nearest newer rows to the cursor, not the far newest tail.
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Timestamp != rows[j].Timestamp {
				return rows[i].Timestamp < rows[j].Timestamp
			}
			return rows[i].Id < rows[j].Id
		})
		hasMore := len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		rows = mergeMessagesByID(rows)
		annotateMediaStates(rows)
		return &HistoryContextResult{
			Messages: rows, HasOlder: false, HasNewer: hasMore, TargetMessageID: target.MessageID,
		}, nil
	}
	var olderRows, newerRows []message_model.Message
	for _, variant := range variants {
		older, oerr := m.messageRepository.ListMessagesFiltered(instance.Id, variant, message_repository.MessageFilter{
			Before: target.Timestamp, BeforeID: target.Id, Limit: limit, Exact: true,
		})
		if oerr != nil {
			return nil, oerr
		}
		olderRows = append(olderRows, older...)
		newer, nerr := m.messageRepository.ListMessagesNewer(instance.Id, variant, target.Timestamp, target.Id, limit)
		if nerr != nil {
			return nil, nerr
		}
		newerRows = append(newerRows, newer...)
	}
	olderRows = mergeMessagesByID(olderRows)
	newerRows = mergeMessagesByID(newerRows)
	sort.Slice(newerRows, func(i, j int) bool {
		if newerRows[i].Timestamp != newerRows[j].Timestamp {
			return newerRows[i].Timestamp > newerRows[j].Timestamp
		}
		return newerRows[i].Id > newerRows[j].Id
	})
	all := make([]message_model.Message, 0, len(olderRows)+len(newerRows)+1)
	all = append(all, newerRows...)
	all = append(all, *target)
	all = append(all, olderRows...)
	// Dedupe (target might also be in one of the lists for a variant) and sort
	// newest first.
	all = mergeMessagesByID(all)
	targetIndex := -1
	for i := range all {
		if all[i].MessageID == target.MessageID {
			targetIndex = i
			break
		}
	}
	if targetIndex < 0 {
		return nil, ErrMessageContextNotFound
	}
	olderCount := limit / 2
	newerCount := limit - olderCount - 1
	start := targetIndex - newerCount
	if start < 0 {
		start = 0
	}
	end := targetIndex + olderCount + 1
	if end > len(all) {
		end = len(all)
	}
	// Near an edge (for example the newest message has no newer rows), use
	// the unused half of the requested window on the available side.
	if missing := limit - (end - start); missing > 0 {
		if start == 0 {
			end = min(len(all), end+missing)
		} else if end == len(all) {
			start = max(0, start-missing)
		}
	}
	window := all[start:end]
	annotateMediaStates(window)
	return &HistoryContextResult{
		Messages:        window,
		HasOlder:        start > 0 || len(olderRows) > olderCount,
		HasNewer:        end < len(all) || len(newerRows) > newerCount,
		TargetMessageID: target.MessageID,
	}, nil
}

// ArchiveChatMedia writes a ZIP with stored local attachments and a manifest
// describing every stored and missing media row for the conversation.
func (m *messageService) ArchiveChatMedia(chat string, instance *instance_model.Instance, w io.Writer) (int, error) {
	if instance == nil || m.messageRepository == nil || strings.TrimSpace(chat) == "" {
		return 0, errors.New("invalid request")
	}
	chatJid, ok := m.canonicalChat(instance.Id, chat)
	if !ok {
		return 0, errors.New("invalid chat")
	}
	var rows []message_model.Message
	for _, variant := range m.chatJidVariants(instance.Id, chatJid) {
		part, err := m.messageRepository.ListStoredMediaMessages(instance.Id, variant, 1000)
		if err != nil {
			return 0, err
		}
		rows = append(rows, part...)
	}
	rows = mergeMessagesByID(rows)
	stats, _ := m.listMissingMediaRows(instance, chatJid, 1000)
	annotateMediaStates(rows)
	annotateMediaStates(stats)
	zw := zip.NewWriter(w)
	type manifestStored struct {
		MessageID   string `json:"message_id"`
		Timestamp   string `json:"timestamp"`
		MessageType string `json:"message_type"`
		FileName    string `json:"file_name,omitempty"`
		FileSize    int64  `json:"file_size,omitempty"`
		MimeType    string `json:"mimetype,omitempty"`
		MediaURL    string `json:"media_url"`
		MediaState  string `json:"media_state,omitempty"`
	}
	type manifestMissing struct {
		MessageID   string `json:"message_id"`
		Timestamp   string `json:"timestamp"`
		MessageType string `json:"message_type"`
		FileName    string `json:"file_name,omitempty"`
		MediaState  string `json:"media_state,omitempty"`
	}
	manifest := struct {
		Chat       string            `json:"chat"`
		InstanceID string            `json:"instance_id"`
		Generated  string            `json:"generated_at"`
		Stored     []manifestStored  `json:"stored"`
		Missing    []manifestMissing `json:"missing"`
	}{
		Chat:       chatJid,
		InstanceID: instance.Id,
		Generated:  time.Now().UTC().Format(time.RFC3339),
		Stored:     make([]manifestStored, 0, len(rows)),
		Missing:    make([]manifestMissing, 0, len(stats)),
	}
	for _, row := range rows {
		manifest.Stored = append(manifest.Stored, manifestStored{
			MessageID: row.MessageID, Timestamp: row.Timestamp, MessageType: row.MessageType,
			FileName: row.FileName, FileSize: row.FileSize, MimeType: row.MediaMimetype,
			MediaURL: row.MediaUrl, MediaState: row.MediaState,
		})
	}
	for _, row := range stats {
		manifest.Missing = append(manifest.Missing, manifestMissing{
			MessageID: row.MessageID, Timestamp: row.Timestamp, MessageType: row.MessageType,
			FileName: row.FileName, MediaState: row.MediaState,
		})
	}
	manifestHeader := &zip.FileHeader{Name: "manifest.json", Method: zip.Deflate}
	manifestHeader.Modified = time.Now()
	mw, err := zw.CreateHeader(manifestHeader)
	if err != nil {
		return 0, err
	}
	enc := json.NewEncoder(mw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(manifest); err != nil {
		return 0, err
	}
	written := 0
	for _, row := range rows {
		if !strings.HasPrefix(row.MediaUrl, "/") {
			continue
		}
		file, _, mime, err := m.GetStoredMedia(row.MessageID, instance)
		if err != nil || file == nil {
			continue
		}
		name := sanitizeArchiveName(row.FileName)
		if name == "" {
			name = "media-" + row.MessageID + extensionForMime(mime)
		}
		entryName := fmt.Sprintf("%s_%s_%s", strings.ReplaceAll(strings.ReplaceAll(row.Timestamp, ":", ""), " ", "_"), row.MessageID, name)
		header := &zip.FileHeader{Name: entryName, Method: zip.Deflate}
		header.Modified = time.Now()
		entry, err := zw.CreateHeader(header)
		if err != nil {
			file.Close()
			return written, err
		}
		_, copyErr := io.Copy(entry, file)
		file.Close()
		if copyErr != nil {
			return written, copyErr
		}
		written++
	}
	if err := zw.Close(); err != nil {
		return written, err
	}
	return written, nil
}

func sanitizeArchiveName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "..", "_")
	return strings.TrimLeft(name, ".")
}

func extensionForMime(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0])) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "video/mp4":
		return ".mp4"
	case "audio/ogg", "audio/ogg; codecs=opus":
		return ".ogg"
	case "audio/mpeg":
		return ".mp3"
	case "application/pdf":
		return ".pdf"
	default:
		return ".bin"
	}
}
