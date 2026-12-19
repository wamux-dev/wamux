package message_service

import (
	"context"
	"errors"
	"fmt"
	"github.com/wamux-dev/wamux/pkg/safego"
	"github.com/wamux-dev/wamux/pkg/safemap"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/vincent-petithory/dataurl"
	backgroundjobs "github.com/wamux-dev/wamux/pkg/backgroundjobs"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
	storage_interfaces "github.com/wamux-dev/wamux/pkg/storage/interfaces"
	"github.com/wamux-dev/wamux/pkg/utils"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

type MessageService interface {
	React(data *ReactStruct, instance *instance_model.Instance) (*MessageSendStruct, error)
	ChatPresence(data *ChatPresenceStruct, instance *instance_model.Instance) (string, error)
	SubscribePresence(data *SubscribePresenceStruct, instance *instance_model.Instance) error
	MarkRead(data *MarkReadStruct, instance *instance_model.Instance) (string, error)
	MarkPlayed(data *MarkPlayedStruct, instance *instance_model.Instance) (string, error)
	DownloadMedia(data *DownloadMediaStruct, instance *instance_model.Instance, request *http.Request) (*dataurl.DataURL, string, error)
	GetMessageStatus(data *MessageStatusStruct, instance *instance_model.Instance) (*message_model.Message, string, error)
	DeleteMessageEveryone(data *MessageStruct, instance *instance_model.Instance) (string, string, error)
	EditMessage(data *EditMessageStruct, instance *instance_model.Instance) (string, string, error)

	// History readback.
	GetHistory(data *HistoryQuery, instance *instance_model.Instance) (*HistoryPage, error)
	SearchHistory(data *HistorySearchQuery, instance *instance_model.Instance) (*HistoryPage, error)
	GetHistoryContext(data *HistoryContextQuery, instance *instance_model.Instance) (*HistoryContextResult, error)
	GetMediaGallery(data *MediaGalleryQuery, instance *instance_model.Instance) (*HistoryPage, error)
	ListChats(instance *instance_model.Instance, limit int) ([]message_repository.ChatSummary, error)
	MarkChatRead(data *ChatReadStruct, instance *instance_model.Instance) error
	// Contacts lists the known contacts/groups for the instance's picker, with
	// their resolved display names.
	Contacts(instance *instance_model.Instance) ([]ContactSummary, error)
	// SenderNames maps the authors of one conversation (by JID user part) to a
	// display name, so a group thread can label who wrote each message.
	SenderNames(instance *instance_model.Instance, chat string) (map[string]string, error)
	ContactInfo(instance *instance_model.Instance, jid string) (*ContactInfoResult, error)

	// GetStoredMedia opens a locally stored attachment for a message, scoped to
	// the given instance. It also returns the stored content type.
	GetStoredMedia(messageID string, instance *instance_model.Instance) (*os.File, fs.FileInfo, string, error)
	// GetStoredAudioMedia opens the audio clip embedded in a
	// sticker-with-sound message, scoped the same way.
	GetStoredAudioMedia(messageID string, instance *instance_model.Instance) (*os.File, fs.FileInfo, string, error)
	StoredMediaName(messageID string, instance *instance_model.Instance) string
	GetMediaPreview(messageID string, instance *instance_model.Instance) (*os.File, fs.FileInfo, error)
	// SetRecoveryObserver wires optional metrics for recovery/audit outcomes.
	SetRecoveryObserver(observer MediaRecoveryObserver)
	// RecoverMedia downloads a missing attachment using its stored WhatsApp
	// media reference, or requests history sync when no reference exists yet.
	RecoverMedia(messageID string, instance *instance_model.Instance) (*MediaRecoveryResult, error)
	// RecoverChatMedia asks once for a history batch covering the chat's
	// missing media rows and downloads the attachments that become available.
	RecoverChatMedia(data *RecoverChatMediaStruct, instance *instance_model.Instance) (*MediaBatchRecoveryResult, error)
	// ListMediaRecoveryJobs returns recent per-chat recovery jobs for progress UI.
	ListMediaRecoveryJobs(instance *instance_model.Instance) []MediaRecoveryJob
	// StartMediaAudit launches a bounded background audit/recovery pass for an
	// instance (or one chat), classifying missing media and recovering it.
	StartMediaAudit(data *MediaAuditRequestStruct, instance *instance_model.Instance) (*MediaAuditState, error)
	// GetMediaAudit returns the current or last audit state for an instance.
	GetMediaAudit(instance *instance_model.Instance) (*MediaAuditState, error)
	// CancelMediaAudit asks a running audit to stop after the current item.
	CancelMediaAudit(instance *instance_model.Instance) (*MediaAuditState, error)
	// ArchiveChatMedia streams a ZIP archive of stored media in a chat plus a
	// manifest describing stored and missing attachments.
	ArchiveChatMedia(chat string, instance *instance_model.Instance, w io.Writer) (int, error)
	SetJobRuntime(store *backgroundjobs.Store, ownerID string, ownership backgroundjobs.OwnershipChecker)
	StartBackgroundJobs()
}

var (
	ErrMediaNotFound             = errors.New("media not found")
	ErrMediaNotRecoverable       = errors.New("message has no recoverable media")
	ErrMediaStorageNotConfigured = errors.New("media storage is not configured")
	ErrMediaTooLarge             = errors.New("media exceeds the upload limit")
)

const (
	MediaRecoveryRecovered = "recovered"
	MediaRecoveryPending   = "pending"
)

// MediaRecoveryResult is the outcome of POST /chat/media/:messageId/retry.
// Pending means the request was sent to WhatsApp or history sync was asked
// for and the caller can retry shortly.
type MediaRecoveryResult struct {
	Status        string `json:"status" example:"recovered"`
	MediaUrl      string `json:"media_url,omitempty" example:"/chat/media/3EB0..."`
	MediaMimetype string `json:"media_mimetype,omitempty" example:"image/jpeg"`
}

// RecoverChatMediaStruct is the body of POST /chat/media/recover.
type RecoverChatMediaStruct struct {
	Chat  string `json:"chat" example:"5511999999999@s.whatsapp.net"`
	Limit int    `json:"limit,omitempty" example:"50"`
}

// MediaBatchRecoveryResult reports how many missing attachments were found in
// the chat and how many still need work (the watcher completes pending ones).
type MediaBatchRecoveryResult struct {
	Status      string `json:"status" example:"pending"`
	JobID       string `json:"job_id,omitempty" example:"8b1e..."`
	Total       int    `json:"total" example:"12"`
	Recovered   int    `json:"recovered" example:"2"`
	Pending     int    `json:"pending" example:"9"`
	Unavailable int    `json:"unavailable,omitempty" example:"1"`
}

type messageService struct {
	clientPointer     *safemap.Map[*whatsmeow.Client]
	messageRepository message_repository.MessageRepository
	whatsmeowService  whatsmeow_service.WhatsmeowService
	loggerWrapper     *logger_wrapper.LoggerManager
	config            *config.Config

	recoveryMu    sync.Mutex
	recoveryAt    map[string]time.Time
	recoveryWatch map[string]struct{}

	jobsMu       sync.Mutex
	recoveryJobs map[string]*MediaRecoveryJob

	auditMu   sync.Mutex
	auditRuns map[string]*mediaAuditRun

	recoveryObserver MediaRecoveryObserver

	runnerMu      sync.Mutex
	jobStore      *backgroundjobs.Store
	jobRunner     *backgroundjobs.Runner
	jobOwnerID    string
	jobOwnership  backgroundjobs.OwnershipChecker
	runnerStarted bool
}

// MediaRecoveryObserver receives lightweight outcome counters for /metrics.
// It is optional and all methods must be cheap; nil is safe.
type MediaRecoveryObserver interface {
	ObserveMediaRecovery(kind, result string, n int)
	ObserveMediaAudit(result string)
}

// SetRecoveryObserver wires recovery/audit outcome metrics.
func (m *messageService) SetRecoveryObserver(observer MediaRecoveryObserver) {
	m.recoveryObserver = observer
}

type ReactStruct struct {
	Number      string `json:"number" example:"5511999999999"`
	Reaction    string `json:"reaction" example:"👍"`
	Id          string `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	FromMe      bool   `json:"fromMe" example:"false"`
	Participant string `json:"participant,omitempty" example:"5511999999999@s.whatsapp.net"`
}

type ChatPresenceStruct struct {
	Number  string `json:"number" example:"5511999999999"`
	State   string `json:"state" example:"composing"`
	IsAudio bool   `json:"isAudio" example:"false"`
	// Delay, in milliseconds, keeps the "composing"/"recording" indicator alive
	// for the given duration (re-sending it periodically) and then sends "paused".
	// Only applies when State is "composing". 0 = single fire (legacy behaviour).
	Delay int `json:"delay" example:"5000"`
}

type SubscribePresenceStruct struct {
	Number string `json:"number" example:"5511999999999"`
}

type MarkReadStruct struct {
	Id     []string `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Number string   `json:"number" example:"5511999999999"`
}

type MarkPlayedStruct struct {
	Id     []string `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Number string   `json:"number" example:"5511999999999"`
}

type DownloadMediaStruct struct {
	Message *waE2E.Message `json:"message"`
	// Audio, on a sticker-with-sound message, downloads the embedded clip
	// instead of the sticker image.
	Audio bool `json:"audio,omitempty" example:"false"`
	// Optional message context. When the media is gone (403/404/410) and this is
	// provided, the server asks the sender's phone to re-upload it (media retry)
	// and the next request with the same `id` returns the refreshed bytes.
	Id          string `json:"id,omitempty" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Chat        string `json:"chat,omitempty" example:"5511999999999@s.whatsapp.net"`
	FromMe      bool   `json:"fromMe,omitempty" example:"true"`
	IsGroup     bool   `json:"isGroup,omitempty" example:"false"`
	Participant string `json:"participant,omitempty" example:"5511999999999@s.whatsapp.net"`
}

type MessageStatusStruct struct {
	Id string `json:"id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

type MessageStruct struct {
	Chat      string `json:"chat" example:"5511999999999@s.whatsapp.net"`
	MessageID string `json:"messageId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

// ChatReadStruct is the body of POST /chat/read. Timestamp is the newest message seen,
// in the history's format; empty means now.
type ChatReadStruct struct {
	Chat      string `json:"chat" example:"5511999999999@s.whatsapp.net"`
	Timestamp string `json:"timestamp" example:"2026-01-02 15:04:05"`
}

type EditMessageStruct struct {
	Chat      string `json:"chat" example:"5511999999999@s.whatsapp.net"`
	Message   string `json:"message" example:"Mensagem editada"`
	MessageID string `json:"messageId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

type MessageSendStruct struct {
	Info               types.MessageInfo
	Message            *waE2E.Message
	MessageContextInfo *waE2E.ContextInfo
}

// HistoryQuery is the input for GET /chat/history. Chat accepts a phone number
// or a full JID (including a group JID); Before pages backwards and is the
// timestamp of the oldest message already seen.
type HistoryQuery struct {
	Chat     string `form:"chat" json:"chat" example:"5511999999999"`
	Limit    int    `form:"limit" json:"limit" example:"50"`
	Before   string `form:"before" json:"before" example:"2026-05-09 10:00:00"`
	BeforeID string `form:"before_id" json:"before_id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	// Keyset opts into exact (timestamp, id) pages from the first request.
	// Without it the legacy timestamp-only cursor pads pages to whole seconds.
	Keyset bool `form:"keyset" json:"keyset" example:"true"`
	// Filters. after/until are inclusive timestamps in the stored format.
	After  string `form:"after" json:"after" example:"2026-05-01 00:00:00"`
	Until  string `form:"until" json:"until" example:"2026-05-31 23:59:59"`
	Type   string `form:"type" json:"type" example:"image"`
	FromMe *bool  `form:"from_me" json:"from_me" example:"false"`
}

// HistorySearchQuery finds text in one conversation. Before/BeforeID are the
// cursor of the last row of the previous page.
type HistorySearchQuery struct {
	Chat     string `form:"chat" json:"chat" example:"5511999999999"`
	Q        string `form:"q" json:"q" example:"invoice"`
	Limit    int    `form:"limit" json:"limit" example:"50"`
	Before   string `form:"before" json:"before" example:"2026-05-09 10:00:00"`
	BeforeID string `form:"before_id" json:"before_id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
	Keyset   bool   `form:"keyset" json:"keyset" example:"true"`
	After    string `form:"after" json:"after" example:"2026-05-01 00:00:00"`
	Until    string `form:"until" json:"until" example:"2026-05-31 23:59:59"`
	Type     string `form:"type" json:"type" example:"image"`
	FromMe   *bool  `form:"from_me" json:"from_me" example:"false"`
}

// HistoryCursorContractVersion is returned by the capabilities endpoint. Bump
// it only when the cursor shape changes incompatibly.
const HistoryCursorContractVersion = "2026-11-14"

// HistoryCursor is the keyset cursor for the next (older) page.
type HistoryCursor struct {
	Before   string `json:"before" example:"2026-05-09 10:00:00"`
	BeforeID string `json:"before_id" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

// HistoryPage is one page of stored messages plus the cursor for the next one.
type HistoryPage struct {
	ContractVersion string                  `json:"contract_version"`
	Messages        []message_model.Message `json:"messages"`
	NextCursor      *HistoryCursor          `json:"next_cursor,omitempty"`
	HasMore         bool                    `json:"has_more"`
}

// HistoryCapabilities describes the history pagination contract.
type HistoryCapabilities struct {
	ContractVersion string   `json:"contractVersion" example:"2026-11-14"`
	Pagination      string   `json:"pagination" example:"keyset"`
	Ordering        []string `json:"ordering" example:"timestamp:desc,id:desc"`
	MaxPageSize     int      `json:"maxPageSize" example:"500"`
}

const (
	minHistorySearchLength = 2
	maxHistorySearchLength = 200
)

// ErrInvalidHistorySearch means the search text is empty, too short or too long.
var ErrInvalidHistorySearch = errors.New("q must have 2 to 200 characters")

func (m *messageService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(context.Background(), m.clientPointer, m.whatsmeowService, m.loggerWrapper, instanceId, nil)
}

// reactionAuthor derives the author JID that whatsmeow's BuildMessageKey needs
// for a reaction: empty for our own messages (so FromMe=true), the participant
// for a group message from someone else, the chat for a 1:1 from someone else.
// authorKnown is false for a group message with no participant, where the caller
// keeps the explicit FromMe=false it was given.
func reactionAuthor(fromMe, isGroup bool, participant string, chat types.JID) (types.JID, bool) {
	switch {
	case fromMe:
		return types.EmptyJID, true
	case isGroup && participant != "":
		if participantJID, ok := utils.ParseJID(participant); ok {
			return utils.CanonicalJID(participantJID), true
		}
		return types.EmptyJID, false
	case !isGroup:
		return chat, true
	default:
		return types.EmptyJID, false
	}
}

func (m *messageService) React(data *ReactStruct, instance *instance_model.Instance) (*MessageSendStruct, error) {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	msgId := ""

	recipient, ok := utils.ParseJID(data.Number)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return nil, errors.New("invalid phone number")
	}

	// Strip the "+" that ParseJID/CreateJID adds. The recipient is used both as
	// the SendMessage target (usync/device resolution) AND as the MessageKey
	// RemoteJID that references the reacted message's chat. A malformed "+JID"
	// breaks device resolution (usync) and prevents the reaction from matching
	// the original message's chat. See utils.CanonicalJID.
	recipient = utils.CanonicalJID(recipient)

	if data.Id == "" {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Missing Id in Payload", instance.Id)
		return nil, errors.New("missing id in payload")
	} else {
		msgId = data.Id
	}

	fromMe := data.FromMe
	reaction := data.Reaction
	if reaction == "remove" {
		reaction = ""
	}

	isGroup := strings.Contains(data.Number, "@g.us")

	// Build the reaction with whatsmeow's BuildReaction/BuildMessageKey: it
	// derives the key's FromMe from the author (comparing against both our phone
	// number and our LID) and sets the group participant only when the author is
	// someone else — instead of trusting the API's fromMe flag and participant
	// verbatim. msgId is the ID of the message being reacted to, not the reaction
	// envelope (so it must not be reused as the envelope ID).
	author, authorKnown := reactionAuthor(fromMe, isGroup, data.Participant, recipient)
	if !authorKnown {
		m.loggerWrapper.GetLogger(instance.Id).LogWarn(
			"[%s] Reaction to a group message without `participant`; the reaction may be dropped", instance.Id)
	}

	msg := client.BuildReaction(recipient, author, msgId, reaction)

	// A group message with no participant leaves the author unknown, so
	// BuildMessageKey would mark the key FromMe; keep the explicit FromMe=false
	// the API asked for (and no participant), as before.
	if !fromMe {
		if key := msg.GetReactionMessage().GetKey(); key != nil && key.GetFromMe() {
			key.FromMe = proto.Bool(false)
		}
	}

	// Do NOT pass ID: msgId in SendRequestExtra. Doing so would reuse the
	// original message ID as the reaction envelope ID; WhatsApp silently
	// deduplicates it and drops the reaction. Let whatsmeow generate a
	// fresh, unique ID for the envelope.
	response, err := client.SendMessage(context.Background(), recipient, msg)
	if err != nil {
		return nil, err
	}

	// Persist the reaction like outbound sends do, or history (and the
	// manager's reaction chips) never see our own reactions: messages sent
	// through this connection are not echoed back through processEvent.
	own := types.EmptyJID
	if client.Store != nil && client.Store.ID != nil {
		own = *client.Store.ID
	}
	m.storeReactionRow(reactionHistoryRow(instance.Id, own, recipient, response.ID, msgId, reaction, time.Now()))

	messageType := "ReactionMessage"

	messageInfo := types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     recipient,
			Sender:   *client.Store.ID,
			IsFromMe: true,
			IsGroup:  isGroup,
		},
		ID:        response.ID,
		Timestamp: time.Now(),
		ServerID:  response.ServerID,
		Type:      messageType,
	}

	messageSent := &MessageSendStruct{
		Info:    messageInfo,
		Message: msg,
	}

	return messageSent, nil
}

// reactionHistoryRow builds the history row for an outbound reaction:
// type "reaction", emoji (or "" for a removal) as text, target in
// QuotedMessageID — the shape the inbound path stores and readers aggregate.
func reactionHistoryRow(instanceID string, own, recipient types.JID, envelopeID, targetID, emoji string, at time.Time) message_model.Message {
	return message_model.Message{
		MessageID:       envelopeID,
		InstanceId:      instanceID,
		Timestamp:       at.Format("2006-01-02 15:04:05"),
		Status:          "Sent",
		Source:          recipient.User,
		ChatJid:         recipient.String(),
		SenderJid:       own.String(),
		MessageType:     "reaction",
		TextContent:     emoji,
		QuotedMessageID: targetID,
		IsFromMe:        true,
	}
}

// storeReactionRow persists an outbound reaction best-effort: the reaction
// already reached WhatsApp, so a history failure must not fail the send.
func (m *messageService) storeReactionRow(row message_model.Message) {
	if m.messageRepository == nil || m.config == nil || !m.config.DatabaseSaveMessages {
		return
	}
	if err := m.messageRepository.InsertMessage(row); err != nil && m.loggerWrapper != nil {
		m.loggerWrapper.GetLogger(row.InstanceId).LogWarn("[%s] Failed to persist reaction %s: %v", row.InstanceId, row.MessageID, err)
	}
}

// presenceAfterTransientOnline is the presence an instance must return to after
// an operation that briefly marked it available (typing indicators, presence
// subscription). WhatsApp suppresses push notifications on the operator's phone
// while a linked device is "available", so an instance with alwaysOnline=false
// must not be left available afterwards. Issues #70 / #54 / #55.
func presenceAfterTransientOnline(alwaysOnline bool) types.Presence {
	if alwaysOnline {
		return types.PresenceAvailable
	}
	return types.PresenceUnavailable
}

func (m *messageService) ChatPresence(data *ChatPresenceStruct, instance *instance_model.Instance) (string, error) {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Number)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	// chatstate (typing) is a RAW node sent without usync normalization, so it
	// needs a canonical digits-only JID or WhatsApp silently drops it. See
	// utils.CanonicalJID for the full rationale.
	recipient = utils.CanonicalJID(recipient)

	// WhatsApp routes chatstate in the conversation's addressing mode: in
	// LID-addressed chats a chatstate addressed to the phone-number JID is
	// silently dropped (verified live both directions: PN addressing never
	// arrived at phone or companion, LID addressing did). Address the raw
	// node at the recipient's LID when the local mapping knows it.
	target := chatstateTarget(client, recipient)

	state := types.ChatPresence(data.State)

	// The server only relays chatstate from a sender subscribed to the
	// recipient's presence, and subscriptions reset on reconnect (verified
	// live). Subscribe in both addressing forms before composing; failures
	// are non-fatal, matching the presence handling below.
	if state == types.ChatPresenceComposing {
		subs := []types.JID{recipient}
		if target != recipient {
			subs = append(subs, target)
		}
		for _, sub := range subs {
			if err := client.SubscribePresence(context.Background(), sub); err != nil {
				m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SubscribePresence before chatstate failed (non-fatal): %v", instance.Id, err)
			}
		}
	}

	media := ""

	if data.IsAudio {
		media = "audio"
	}

	// WhatsApp only forwards chatstate (typing / recording) events to the
	// recipient while the sender is marked online. SendChatPresence merely
	// sends the chatstate node — it does NOT mark us available. Background
	// presence handling (events.AppStateSyncComplete) may have set us to
	// Unavailable, in which case the server silently drops the typing
	// indicator. Mark ourselves available first to guarantee delivery.
	if presErr := client.SendPresence(context.Background(), types.PresenceAvailable); presErr != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendPresence(available) before chatstate failed (non-fatal): %v", instance.Id, presErr)
	}
	// Return to the instance's configured presence once the chatstate is done.
	// With alwaysOnline=false this sends Unavailable so the linked device stops
	// looking "online" and the operator's phone keeps receiving notifications
	// (issues #70/#54/#55). Runs after the optional keep-alive loop below.
	defer func() {
		state := presenceAfterTransientOnline(instance.AlwaysOnline)
		if rerr := client.SendPresence(context.Background(), state); rerr != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to restore presence %s after chatstate (non-fatal): %v", instance.Id, state, rerr)
		} else {
			m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Restored presence to %s after chatstate", instance.Id, state)
		}
	}()

	mediaType := types.ChatPresenceMedia(media)

	err = client.SendChatPresence(context.Background(), target, state, mediaType)
	if err != nil {
		return "", err
	}

	// A single "composing" indicator is ephemeral: WhatsApp expires it after a
	// few seconds unless refreshed. When a Delay is provided (and we're typing),
	// keep the indicator alive for the requested duration by re-sending it, then
	// send "paused" so the indicator clears cleanly instead of timing out.
	if data.Delay > 0 && state == types.ChatPresenceComposing {
		const keepAliveInterval = 5 * time.Second
		const maxDelay = 60 * time.Second

		remaining := time.Duration(data.Delay) * time.Millisecond
		if remaining > maxDelay {
			remaining = maxDelay
		}

		for remaining > 0 {
			sleep := keepAliveInterval
			if remaining < sleep {
				sleep = remaining
			}
			time.Sleep(sleep)
			remaining -= sleep

			if remaining > 0 {
				// Refresh the indicator so it doesn't expire mid-delay.
				if refreshErr := client.SendChatPresence(context.Background(), target, state, mediaType); refreshErr != nil {
					m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Refresh chatstate failed (non-fatal): %v", instance.Id, refreshErr)
				}
			}
		}

		if pausedErr := client.SendChatPresence(context.Background(), target, types.ChatPresencePaused, mediaType); pausedErr != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendChatPresence(paused) failed (non-fatal): %v", instance.Id, pausedErr)
		}
	}

	m.loggerWrapper.GetLogger(instance.Id).LogInfo("Presence (%s) sent to %s", data.State, data.Number)

	return ts.String(), nil
}

// chatstateTarget picks the addressing form for a raw chatstate node: the
// recipient's LID when the local mapping knows it, else the recipient as-is.
func chatstateTarget(client *whatsmeow.Client, recipient types.JID) types.JID {
	if client == nil || client.Store == nil || client.Store.LIDs == nil {
		return recipient
	}
	if lid, err := client.Store.LIDs.GetLIDForPN(context.Background(), recipient); err == nil && !lid.IsEmpty() {
		return lid.ToNonAD()
	}
	return recipient
}

// SubscribePresence subscribes to a contact's presence (online / last-seen).
// WhatsApp only delivers events.Presence for JIDs we've explicitly subscribed to,
// and only while we're marked available — so we send available first (idempotent;
// ChatPresence and the background presence loop already do this). Subscriptions are
// ephemeral (reset on reconnect), so the caller re-subscribes when a chat is opened.
func (m *messageService) SubscribePresence(data *SubscribePresenceStruct, instance *instance_model.Instance) error {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	recipient, ok := utils.ParseJID(data.Number)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] SubscribePresence: invalid number %s", instance.Id, data.Number)
		return errors.New("invalid phone number")
	}
	recipient = utils.CanonicalJID(recipient)

	// Must be available to receive others' presence updates (non-fatal if it fails).
	if presErr := client.SendPresence(context.Background(), types.PresenceAvailable); presErr != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] SendPresence(available) before subscribe failed (non-fatal): %v", instance.Id, presErr)
	}
	// Presence updates only flow while the device is available, but leaving it
	// available silences the operator's phone. With alwaysOnline=false we honor
	// the notification setting: restore Unavailable after subscribing, and warn
	// that live Presence events will therefore be limited. Issues #70/#54/#55.
	if !instance.AlwaysOnline {
		m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] alwaysOnline=false: restoring unavailable after subscribe; live Presence updates require alwaysOnline=true", instance.Id)
	}
	defer func() {
		state := presenceAfterTransientOnline(instance.AlwaysOnline)
		if rerr := client.SendPresence(context.Background(), state); rerr != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to restore presence %s after subscribe (non-fatal): %v", instance.Id, state, rerr)
		} else {
			m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Restored presence to %s after subscribe", instance.Id, state)
		}
	}()

	if err := client.SubscribePresence(context.Background(), recipient); err != nil {
		return err
	}

	m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Subscribed to presence of %s", instance.Id, data.Number)
	return nil
}

func (m *messageService) MarkRead(data *MarkReadStruct, instance *instance_model.Instance) (string, error) {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	jid, ok := utils.ParseJID(data.Number)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	// Read receipts are RAW nodes (no usync) — strip the "+" so the receipt
	// reaches the recipient. Same root cause as the typing fix above.
	jid = utils.CanonicalJID(jid)

	err = client.MarkRead(context.Background(), data.Id, time.Now(), jid, jid)
	if err != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error marking message as read: %v", instance.Id, err)
		return "", errors.New("error marking message as read")
	}

	return ts.String(), nil
}

func (m *messageService) MarkPlayed(data *MarkPlayedStruct, instance *instance_model.Instance) (string, error) {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	jid, ok := utils.ParseJID(data.Number)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	// Played receipts are RAW nodes (no usync) — strip the "+" so the receipt
	// reaches the recipient. Same root cause as the MarkRead fix.
	jid = utils.CanonicalJID(jid)

	err = client.MarkRead(context.Background(), data.Id, time.Now(), jid, jid, types.ReceiptTypePlayed)
	if err != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error marking message as played: %v", instance.Id, err)
		return "", errors.New("error marking message as played")
	}

	return ts.String(), nil
}

// DownloadMediaDataURLMaxBytes is the largest media returned inline as a
// base64 data URL by POST /message/downloadmedia. Larger files are streamed
// directly from the stored/spooled file instead (constant memory).
const DownloadMediaDataURLMaxBytes = 1 << 20

// DownloadedMedia is the result of a media download: either an inline data URL
// (small media) or an open file the HTTP handler streams with ServeContent.
type DownloadedMedia struct {
	DataURL   *dataurl.DataURL
	Timestamp string
	File      *os.File
	Info      fs.FileInfo
	MimeType  string

	removeOnClose bool
}

// Close closes an open streaming file (and removes the spool file when it is a
// temporary download). It is safe on a data-URL result.
func (d *DownloadedMedia) Close() error {
	if d == nil || d.File == nil {
		return nil
	}
	name := d.File.Name()
	err := d.File.Close()
	if d.removeOnClose {
		_ = os.Remove(name)
	}
	d.File = nil
	return err
}

// DownloadMedia keeps the historical data-URL-only contract for callers that
// still expect it. The HTTP handler uses DownloadMediaStream so large media is
// served without a giant read-back.
func (m *messageService) DownloadMedia(data *DownloadMediaStruct, instance *instance_model.Instance, request *http.Request) (*dataurl.DataURL, string, error) {
	res, err := m.DownloadMediaStream(data, instance)
	if err != nil {
		return nil, "", err
	}
	defer res.Close()
	if res.DataURL != nil {
		return res.DataURL, res.Timestamp, nil
	}
	size := int64(2 << 30)
	if res.Info != nil && res.Info.Size() >= 0 {
		size = res.Info.Size()
	}
	dataBytes, rerr := io.ReadAll(io.LimitReader(res.File, size+1))
	if rerr != nil {
		return nil, "", rerr
	}
	if int64(len(dataBytes)) > size {
		return nil, "", errors.New("media exceeds the download limit")
	}
	mimeType := res.MimeType
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return dataurl.New(dataBytes, mimeType), res.Timestamp, nil
}

// DownloadMediaStream resolves and downloads a message's media. Media above
// DownloadMediaDataURLMaxBytes is returned as an open file (spool temp or
// stored local copy) instead of being read back into a data URL.
func (m *messageService) DownloadMediaStream(data *DownloadMediaStruct, instance *instance_model.Instance) (*DownloadedMedia, error) {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	var ts time.Time

	// Stored-audio shortcut: {id, audio:true} is how API/manager clients
	// actually call this (they hold a history id, not the proto). Serve
	// the locally stored clip instead of failing "invalid media type" —
	// the sticker-with-sound fields do not survive JSON round-trips on
	// engines without the generated proto fields.
	if data.Audio && data.Id != "" {
		if f, info, mime, ferr := m.GetStoredAudioMedia(data.Id, instance); ferr == nil && f != nil {
			if mime == "" {
				mime = "audio/ogg"
			}
			if info != nil && info.Size() > DownloadMediaDataURLMaxBytes {
				return &DownloadedMedia{Timestamp: ts.String(), File: f, Info: info, MimeType: mime}, nil
			}
			stored, rerr := io.ReadAll(io.LimitReader(f, 64<<20))
			f.Close()
			if rerr == nil && info != nil && info.Size() == int64(len(stored)) {
				return &DownloadedMedia{DataURL: dataurl.New(stored, mime), Timestamp: ts.String()}, nil
			}
		}
	}

	msg := data.Message

	img := msg.GetImageMessage()
	audio := msg.GetAudioMessage()
	document := msg.GetDocumentMessage()
	video := msg.GetVideoMessage()
	sticker := msg.GetStickerMessage()
	if sticker == nil {
		if inner := message_content.AudioStickerInner(msg); inner != nil {
			sticker = inner.GetStickerMessage()
		}
	}

	if img == nil && audio == nil && document == nil && video == nil && sticker == nil {
		return nil, errors.New("invalid media type")
	}

	userDirectory := fmt.Sprintf(`files/user_%s`, instance.Id)
	_, err = os.Stat(userDirectory)
	if os.IsNotExist(err) {
		errDir := os.MkdirAll(userDirectory, 0751)
		if errDir != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Could not create user directory (%s)", instance.Id, userDirectory)
			return nil, errDir
		}
	}

	// Resolve which media this message carries.
	type mediaJob struct {
		label string
		media whatsmeow.DownloadableMessage
		mime  string
	}
	var job *mediaJob
	switch {
	case img != nil:
		job = &mediaJob{"image", img, img.GetMimetype()}
	case audio != nil:
		job = &mediaJob{"audio", audio, audio.GetMimetype()}
	case document != nil:
		job = &mediaJob{"document", document, document.GetMimetype()}
	case video != nil:
		job = &mediaJob{"video", video, video.GetMimetype()}
	case sticker != nil:
		if data.Audio {
			if clip := message_content.StickerAudioClip(sticker); clip != nil {
				job = &mediaJob{"sticker audio", clip, clip.GetMimetype()}
				break
			}
			return nil, errors.New("sticker has no embedded audio")
		}
		job = &mediaJob{"sticker", sticker, sticker.GetMimetype()}
	}

	// A previously requested media retry may already have refreshed the bytes.
	if data.Id != "" {
		if refreshed, ok := m.whatsmeowService.GetRetriedMedia(instance.Id, data.Id); ok {
			m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Serving %s from the media-retry cache", instance.Id, job.label)
			return &DownloadedMedia{DataURL: dataurl.New(refreshed, job.mime), Timestamp: ts.String()}, nil
		}
	}

	maxBytes := int64(config.DefaultMaxUploadBytes)
	if m.config != nil && m.config.MaxUploadBytes > 0 {
		maxBytes = m.config.MaxUploadBytes
	}

	// Stored copy first: when the instance already keeps this message's
	// file, serve it (bounded by the same cap) instead of re-downloading
	// from WhatsApp — whose direct path may also have expired.
	if data.Id != "" {
		if f, info, ferr := localmedia.Open(instance.Id, data.Id); ferr == nil && f != nil {
			if info != nil && info.Size() <= maxBytes {
				if info.Size() > DownloadMediaDataURLMaxBytes {
					m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Streaming %s from the local media store", instance.Id, job.label)
					return &DownloadedMedia{Timestamp: ts.String(), File: f, Info: info, MimeType: job.mime}, nil
				}
				stored, rerr := io.ReadAll(io.LimitReader(f, maxBytes+1))
				f.Close()
				if rerr == nil && int64(len(stored)) == info.Size() {
					m.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Serving %s from the local media store", instance.Id, job.label)
					return &DownloadedMedia{DataURL: dataurl.New(stored, job.mime), Timestamp: ts.String()}, nil
				}
			} else {
				f.Close()
			}
		}
	}

	// Refuse oversize before fetching, then stream to a spool file. Small files
	// are read back once into a data URL; large files stay on disk and are
	// streamed by the handler (constant memory).
	declared := declaredMediaLength(job.media)
	if declared > maxBytes {
		return nil, fmt.Errorf("failed to download %s: media exceeds the %d byte limit", job.label, maxBytes)
	}
	if err := localmedia.EnsureFreeSpace("", declared); err != nil {
		return nil, fmt.Errorf("failed to download %s: %w", job.label, err)
	}
	tmpFile, err := localmedia.CreateTemp()
	if err != nil {
		return nil, fmt.Errorf("failed to download %s: %v", job.label, err)
	}
	cleanup := func() {
		name := tmpFile.Name()
		tmpFile.Close()
		os.Remove(name)
	}

	if err = client.DownloadToFile(context.Background(), job.media, tmpFile); err != nil {
		cleanup()
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to download %s", instance.Id, job.label)
		// An expired direct path (403/404/410) can be refreshed by asking the
		// sender's phone to re-upload the media. This needs the message context
		// (id/chat/fromMe), which is optional in the request; without it we can
		// only report the failure.
		if data.Id != "" && isMediaGoneError(err) {
			if info := data.messageInfo(); info != nil {
				if rerr := m.whatsmeowService.RequestMediaRetry(instance.Id, info, mediaKeyOf(msg, data.Audio), job.media); rerr == nil {
					return nil, fmt.Errorf("%s is no longer available; a media retry was requested, try again in a few seconds", job.label)
				}
			}
		}
		return nil, fmt.Errorf("failed to download %s: %v", job.label, err)
	}
	info, err := tmpFile.Stat()
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("failed to download %s: %v", job.label, err)
	}
	if info.Size() > maxBytes {
		cleanup()
		return nil, fmt.Errorf("failed to download %s: media exceeds the %d byte limit", job.label, maxBytes)
	}
	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, fmt.Errorf("failed to download %s: %v", job.label, err)
	}
	if info.Size() > DownloadMediaDataURLMaxBytes {
		return &DownloadedMedia{Timestamp: ts.String(), File: tmpFile, Info: info, MimeType: job.mime, removeOnClose: true}, nil
	}
	mediaData, err := io.ReadAll(io.LimitReader(tmpFile, maxBytes+1))
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("failed to download %s: %v", job.label, err)
	}
	cleanup()
	if int64(len(mediaData)) > maxBytes {
		return nil, fmt.Errorf("failed to download %s: media exceeds the %d byte limit", job.label, maxBytes)
	}

	return &DownloadedMedia{DataURL: dataurl.New(mediaData, job.mime), Timestamp: ts.String()}, nil
}

// declaredMediaLength reads the sender-declared length off the media
// proto (0 when undeclared). It only bounds work up front; the spool
// size after download is authoritative.
func declaredMediaLength(media whatsmeow.DownloadableMessage) int64 {
	switch m := media.(type) {
	case *waE2E.ImageMessage:
		return int64(m.GetFileLength())
	case *waE2E.AudioMessage:
		return int64(m.GetFileLength())
	case *waE2E.DocumentMessage:
		return int64(m.GetFileLength())
	case *waE2E.VideoMessage:
		return int64(m.GetFileLength())
	case *waE2E.StickerMessage:
		return int64(m.GetFileLength())
	}
	return 0
}

// isMediaGoneError reports whether a download failed because the media expired.
func isMediaGoneError(err error) bool {
	return errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) ||
		errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) ||
		errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410)
}

// stickerOf resolves the sticker proto for plain and field-134-wrapped
// (sticker-with-sound) messages.
func stickerOf(msg *waE2E.Message) *waE2E.StickerMessage {
	if s := msg.GetStickerMessage(); s != nil {
		return s
	}
	if inner := message_content.AudioStickerInner(msg); inner != nil {
		return inner.GetStickerMessage()
	}
	return nil
}

// mediaKeyOf returns the media key of whichever media the message carries.
// With audio set on a sticker-with-sound, it is the embedded clip's key.
func mediaKeyOf(msg *waE2E.Message, audio bool) []byte {
	switch {
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetMediaKey()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetMediaKey()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetMediaKey()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetMediaKey()
	case msg.GetStickerMessage() != nil || stickerOf(msg) != nil:
		sticker := stickerOf(msg)
		if audio {
			if clip := message_content.StickerAudioClip(sticker); clip != nil {
				return clip.GetMediaKey()
			}
		}
		return sticker.GetMediaKey()
	}
	return nil
}

// messageInfo rebuilds the message source a media retry needs from the optional
// request context. Returns nil when the caller did not provide it.
func (d *DownloadMediaStruct) messageInfo() *types.MessageInfo {
	if d == nil || d.Id == "" || d.Chat == "" {
		return nil
	}
	chat, ok := utils.ParseJID(d.Chat)
	if !ok {
		return nil
	}
	info := &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     utils.CanonicalJID(chat),
			IsFromMe: d.FromMe,
			IsGroup:  d.IsGroup,
		},
		ID: d.Id,
	}
	if d.Participant != "" {
		if p, ok := utils.ParseJID(d.Participant); ok {
			info.Sender = utils.CanonicalJID(p)
		}
	}
	return info
}

func (m *messageService) GetMessageStatus(data *MessageStatusStruct, instance *instance_model.Instance) (*message_model.Message, string, error) {
	_, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, "", err
	}

	var ts time.Time

	// Tenant-scoped: an instance may only read its own messages, even though it
	// knows the (globally unique) message id.
	result, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, data.Id)
	if err != nil {
		return nil, "", err
	}
	if result == nil {
		return nil, "", errors.New("message not found")
	}

	return result, ts.String(), nil
}

func (m *messageService) DeleteMessageEveryone(data *MessageStruct, instance *instance_model.Instance) (string, string, error) {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return "", "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", "", errors.New("invalid phone number")
	}
	// The chat JID lands inside the revoke's protocolMessage Key: with the "+"
	// prefix CreateJID adds, receiving devices look up a chat that doesn't
	// exist and silently ignore the revoke. See utils.CanonicalJID.
	recipient = utils.CanonicalJID(recipient)

	// Same pre-checks as edit (own message, matching chat, WhatsApp's
	// two-day window): without them an out-of-window or foreign revoke is
	// silently ignored by recipients while we tombstone our copy anyway.
	// A missing row is allowed (just-sent race), as in EditMessage.
	if m.messageRepository != nil {
		original, lookupErr := m.messageRepository.GetMessageByIDForInstance(instance.Id, data.MessageID)
		if lookupErr == nil && original != nil {
			allowed := m.chatJidVariants(instance.Id, recipient.ToNonAD().String())
			if err := validateDeleteTarget(original, allowed, time.Now()); err != nil {
				return "", "", err
			}
		}
	}

	m.loggerWrapper.GetLogger(instance.Id).LogInfo("Revoking message %s from %s", data.MessageID, recipient)

	resp, err := client.SendMessage(
		context.Background(),
		recipient,
		client.BuildRevoke(recipient, types.EmptyJID, data.MessageID))
	if err != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error revoking message: %v", instance.Id, err)
		return "", "", err
	}

	response := resp.ID

	whatsmeow_service.ForgetSentMessage(client, data.MessageID, recipient)
	m.tombstoneRevoked(instance.Id, data.MessageID, recipient)

	return response, ts.String(), nil
}

// tombstoneRevoked empties the stored copy of a message revoked through the API. The
// revoke does not come back as an event, so nothing else would.
func (m *messageService) tombstoneRevoked(instanceId, targetID string, chat types.JID) {
	if m.messageRepository == nil {
		return
	}
	logger := m.loggerWrapper.GetLogger(instanceId)
	original, err := m.messageRepository.GetMessageByIDForInstance(instanceId, targetID)
	if err != nil {
		return
	}

	// The outbound row is written asynchronously after a send. A delete that
	// arrives first must still leave a tombstone; otherwise the later content
	// row would make a message that WhatsApp already deleted visible again.
	row := message_model.Message{
		MessageID:   targetID,
		InstanceId:  instanceId,
		Timestamp:   time.Now().Format("2006-01-02 15:04:05"),
		Status:      "Sent",
		Source:      chat.User,
		ChatJid:     chat.ToNonAD().String(),
		SenderJid:   chat.ToNonAD().String(),
		MessageType: "delete",
		IsFromMe:    true,
	}
	chats := m.chatJidVariants(instanceId, chat.ToNonAD().String())
	if original != nil {
		row = *original
		chats = m.chatJidVariants(instanceId, original.ChatJid)
	}
	applied, err := m.messageRepository.MarkMessageDeleted(row, chats, chat.Server != types.GroupServer)
	if err != nil {
		logger.LogError("[%s] Failed to mark %s as deleted: %v", instanceId, targetID, err)
		return
	}
	if !applied {
		return
	}
	if err := localmedia.Remove(instanceId, targetID); err != nil {
		logger.LogWarn("[%s] Failed to remove the media of %s: %v", instanceId, targetID, err)
	}
}

func (m *messageService) EditMessage(data *EditMessageStruct, instance *instance_model.Instance) (string, string, error) {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return "", "", err
	}

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", "", errors.New("invalid phone number")
	}
	// Same as DeleteMessageEveryone: the JID lands inside the edit's
	// protocolMessage Key, so the "+" prefix makes recipients ignore it.
	recipient = utils.CanonicalJID(recipient)

	// Reject an edit we already know cannot succeed before spending an IQ.
	// A missing row is allowed: it is the just-sent race and recordEdit will
	// create the edit row against the target id.
	var original *message_model.Message
	if m.messageRepository != nil {
		var lookupErr error
		original, lookupErr = m.messageRepository.GetMessageByIDForInstance(instance.Id, data.MessageID)
		if lookupErr == nil && original != nil {
			allowed := m.chatJidVariants(instance.Id, recipient.ToNonAD().String())
			if err := validateEditTarget(original, allowed, time.Now()); err != nil {
				return "", "", err
			}
		}
	}

	// The edit payload must match the original's kind: new text for text
	// messages, the same media type carrying the new caption for media.
	originalType := ""
	if original != nil {
		originalType = original.MessageType
	}
	edited, ok := buildEditedContent(originalType, data.Message)
	if !ok {
		m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Edit rejected for message type %q", instance.Id, originalType)
		return "", "", ErrEditRestricted
	}

	resp, err := client.SendMessage(
		context.Background(),
		recipient,
		client.BuildEdit(recipient, data.MessageID, edited))
	if err != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error editing message: %v", instance.Id, err)
		return "", "", err
	}

	sender := types.EmptyJID
	if client.Store.ID != nil {
		sender = *client.Store.ID
	}
	m.recordEdit(instance.Id, data.MessageID, resp.ID, data.Message, resp.Timestamp, recipient, sender)

	return resp.ID, resp.Timestamp.String(), nil
}

// buildEditedContent builds the EditedMessage payload for an edit. Text
// messages carry the new text; image/video/document messages carry their own
// type with only the caption changed, which is the only part of a media
// message WhatsApp lets the sender edit. ok=false for types the owner cannot
// edit (audio, stickers, polls, ...). An empty original type means the
// original row is not stored yet (the just-sent race) or is a status-only
// row, where text is the only shape that can be built without knowing the
// original, as before.
func buildEditedContent(originalType, text string) (*waE2E.Message, bool) {
	switch originalType {
	case "", "text":
		return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &text}}, true
	case "image":
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: &text}}, true
	case "video":
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Caption: &text}}, true
	case "document":
		return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Caption: &text}}, true
	}
	return nil, false
}

const whatsappEditWindow = 15 * time.Minute

// whatsappDeleteWindow is WhatsApp's documented "delete for everyone"
// limit: two days after sending (Help Center). The server remains the
// backstop — this pre-check turns silent no-ops into a clear error.
const whatsappDeleteWindow = 48 * time.Hour

var (
	// ErrEditExpired is returned when WhatsApp's edit window has closed.
	ErrEditExpired = errors.New("whatsapp_edit_time_expired")
	// ErrEditRestricted covers editing someone else's message, a deleted
	// message, or a chat that does not match the stored target.
	ErrEditRestricted = errors.New("whatsapp_edit_restricted")
	// ErrDeleteExpired is returned when WhatsApp's delete-for-everyone
	// window (two days) has closed.
	ErrDeleteExpired = errors.New("whatsapp_delete_time_expired")
	// ErrDeleteRestricted covers deleting someone else's message (group
	// admin deletes are not supported by the revoke we build), a deleted
	// message, or a chat that does not match the stored target.
	ErrDeleteRestricted = errors.New("whatsapp_delete_restricted")
)

// validateOwnTarget applies the rules WhatsApp enforces for acting on one
// of our own stored messages. It only runs when the original row is
// already stored; a just-sent message has no row yet and is allowed
// through so the action can be recorded against its target id.
func validateOwnTarget(original *message_model.Message, allowedChats []string, now time.Time, window time.Duration, expiredErr, restrictedErr error) error {
	if original == nil {
		return nil
	}
	if !original.IsFromMe || original.MessageType == message_model.TypeDeleted {
		return restrictedErr
	}
	chatOK := false
	for _, chat := range allowedChats {
		if chat == original.ChatJid {
			chatOK = true
			break
		}
	}
	if !chatOK {
		return restrictedErr
	}
	at, err := time.ParseInLocation("2006-01-02 15:04:05", original.Timestamp, time.Local)
	if err == nil && now.Sub(at) >= window {
		return expiredErr
	}
	return nil
}

func validateEditTarget(original *message_model.Message, allowedChats []string, now time.Time) error {
	return validateOwnTarget(original, allowedChats, now, whatsappEditWindow, ErrEditExpired, ErrEditRestricted)
}

func validateDeleteTarget(original *message_model.Message, allowedChats []string, now time.Time) error {
	return validateOwnTarget(original, allowedChats, now, whatsappDeleteWindow, ErrDeleteExpired, ErrDeleteRestricted)
}

// recordEdit stores an edit made through the API, in the same shape as one received
// from WhatsApp, so history shows the new text. If the original row has not been
// persisted yet (the just-sent race) the edit is still recorded against the target
// id; the later original row is matched by quoted_message_id.
func (m *messageService) recordEdit(instanceId, targetID, editID, text string, at time.Time, chat, sender types.JID) {
	if m.messageRepository == nil {
		return
	}
	original, err := m.messageRepository.GetMessageByIDForInstance(instanceId, targetID)
	if err != nil {
		return
	}
	row := message_model.Message{
		MessageID:       editID,
		InstanceId:      instanceId,
		Timestamp:       at.Format("2006-01-02 15:04:05"),
		Status:          "Sent",
		Source:          chat.User,
		ChatJid:         chat.ToNonAD().String(),
		SenderJid:       sender.ToNonAD().String(),
		MessageType:     "edit",
		TextContent:     text,
		QuotedMessageID: targetID,
		IsFromMe:        true,
	}
	if original != nil {
		row.Source = original.Source
		row.ChatJid = original.ChatJid
		row.SenderJid = original.SenderJid
	}
	if err := m.messageRepository.InsertMessage(row); err != nil {
		m.loggerWrapper.GetLogger(instanceId).LogError("[%s] Failed to record edit of %s: %v", instanceId, targetID, err)
	}
}

// canonicalChat turns a phone number or JID into the canonical JID stored in
// messages.chat_jid. When the chat is LID-addressed and the running instance
// knows the LID->phone mapping, the phone-number JID is returned, so a 1:1
// conversation is not split across a LID row and a PN row.
func (m *messageService) canonicalChat(instanceId, raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return "", false
	}
	jid, ok := utils.ParseJID(raw)
	if !ok {
		return "", false
	}
	return m.phoneChat(instanceId, utils.CanonicalJID(jid)).ToNonAD().String(), true
}

// chatJidVariants returns the canonical JID plus, when known, its counterpart
// (the LID for a phone number, or vice versa), so a conversation already split
// across both forms is read back together.
func (m *messageService) chatJidVariants(instanceId, canonical string) []string {
	variants := []string{canonical}
	if jid, ok := utils.ParseJID(canonical); ok {
		if alt, ok := m.alternateChat(instanceId, jid.ToNonAD()); ok {
			if altJid := alt.ToNonAD().String(); altJid != canonical {
				variants = append(variants, altJid)
			}
		}
	}
	return variants
}

// alternateChat finds the other form of a chat, through the shared LID map when the
// instance has no client. An offline instance's history stays readable that way.
func (m *messageService) alternateChat(instanceId string, jid types.JID) (types.JID, bool) {
	if m.clientPointer != nil {
		if client := m.clientPointer.Get(instanceId); client != nil {
			return whatsmeow_service.AlternateChatJID(context.Background(), client, jid)
		}
	}
	if m.whatsmeowService == nil {
		return types.JID{}, false
	}
	return m.whatsmeowService.SharedAlternateChatJID(context.Background(), jid)
}

// phoneChat is the phone-number form of a chat, when it is known.
func (m *messageService) phoneChat(instanceId string, jid types.JID) types.JID {
	if jid.Server == types.HiddenUserServer {
		if phone, ok := m.alternateChat(instanceId, jid); ok {
			return phone
		}
	}
	return jid
}

// historyLimit clamps a requested page size (same bounds as the repository).
func historyLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 500 {
		return 500
	}
	return limit
}

// mergeMessagesByID de-duplicates by message id (last write wins) and sorts
// newest-first. It is used when a conversation's rows come from more than one
// JID variant.
func mergeMessagesByID(messages []message_model.Message) []message_model.Message {
	byID := make(map[string]message_model.Message, len(messages))
	for _, msg := range messages {
		byID[msg.MessageID] = msg
	}
	out := make([]message_model.Message, 0, len(byID))
	for _, msg := range byID {
		out = append(out, msg)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Timestamp != out[j].Timestamp {
			return out[i].Timestamp > out[j].Timestamp
		}
		return out[i].Id > out[j].Id
	})
	return out
}

// GetHistory returns one conversation's stored messages, newest first,
// including rows stored under the other JID form (LID vs phone number).
func (m *messageService) GetHistory(data *HistoryQuery, instance *instance_model.Instance) (*HistoryPage, error) {
	if data == nil || instance == nil {
		return nil, errors.New("invalid request")
	}
	chatJid, ok := m.canonicalChat(instance.Id, data.Chat)
	if !ok {
		return nil, errors.New("invalid chat")
	}

	limit := historyLimit(data.Limit)
	before := strings.TrimSpace(data.Before)
	beforeID := strings.TrimSpace(data.BeforeID)

	keyset := data.Keyset || beforeID != ""
	fetchLimit := limit
	if keyset {
		// One extra row is how we know whether another page exists without a
		// second request. It is trimmed before returning.
		fetchLimit++
	}
	filter := message_repository.MessageFilter{
		Before: before, BeforeID: beforeID, After: strings.TrimSpace(data.After),
		Until: strings.TrimSpace(data.Until), MessageType: strings.TrimSpace(data.Type),
		FromMe: data.FromMe, Limit: fetchLimit, Exact: keyset,
	}
	var all []message_model.Message
	for _, variant := range m.chatJidVariants(instance.Id, chatJid) {
		msgs, err := m.messageRepository.ListMessagesFiltered(instance.Id, variant, filter)
		if err != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to read message history for %s: %v", instance.Id, variant, err)
			return nil, err
		}
		all = append(all, msgs...)
	}

	merged := mergeMessagesByID(all)
	hasMore := false
	if keyset {
		hasMore = len(merged) > limit
		merged = limitPage(merged, limit)
	} else {
		merged = wholeSecondPage(merged, limit)
		hasMore = len(merged) >= limit
	}
	annotateMediaStates(merged)
	return historyPage(merged, limit, hasMore, keyset), nil
}

// SearchHistory finds text in one conversation, newest first, including rows
// stored under the other JID form (LID vs phone number).
func (m *messageService) SearchHistory(data *HistorySearchQuery, instance *instance_model.Instance) (*HistoryPage, error) {
	if data == nil || instance == nil {
		return nil, errors.New("invalid request")
	}
	text := strings.TrimSpace(data.Q)
	if n := utf8.RuneCountInString(text); n < minHistorySearchLength || n > maxHistorySearchLength {
		return nil, ErrInvalidHistorySearch
	}
	rawChat := strings.TrimSpace(data.Chat)
	var chatJid string
	if rawChat != "" {
		var ok bool
		chatJid, ok = m.canonicalChat(instance.Id, rawChat)
		if !ok {
			return nil, errors.New("invalid chat")
		}
	}

	limit := historyLimit(data.Limit)
	before := strings.TrimSpace(data.Before)
	beforeID := strings.TrimSpace(data.BeforeID)

	keyset := data.Keyset || beforeID != ""
	fetchLimit := limit
	if keyset {
		fetchLimit++
	}
	filter := message_repository.MessageFilter{
		Before: before, BeforeID: beforeID, After: strings.TrimSpace(data.After),
		Until: strings.TrimSpace(data.Until), MessageType: strings.TrimSpace(data.Type),
		FromMe: data.FromMe, Limit: fetchLimit, Exact: keyset,
	}
	var all []message_model.Message
	if chatJid == "" {
		// No chat: search every conversation of this instance.
		msgs, err := m.messageRepository.SearchMessagesInstance(instance.Id, text, filter)
		if err != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to search message history: %v", instance.Id, err)
			return nil, err
		}
		all = msgs
	} else {
		for _, variant := range m.chatJidVariants(instance.Id, chatJid) {
			msgs, err := m.messageRepository.SearchMessagesFiltered(instance.Id, variant, text, filter)
			if err != nil {
				m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to search message history: %v", instance.Id, err)
				return nil, err
			}
			all = append(all, msgs...)
		}
	}

	merged := mergeMessagesByID(all)
	hasMore := false
	if keyset {
		hasMore = len(merged) > limit
		merged = limitPage(merged, limit)
	} else {
		merged = wholeSecondPage(merged, limit)
		hasMore = len(merged) >= limit
	}
	annotateMediaStates(merged)
	return historyPage(merged, limit, hasMore, keyset), nil
}

// wholeSecondPage cuts merged rows to limit without splitting a second: the
// `before` cursor is exclusive, so rows cut from the last second would never be
// returned by the next page.
func wholeSecondPage(rows []message_model.Message, limit int) []message_model.Message {
	if len(rows) <= limit {
		return rows
	}
	end := limit
	for end < len(rows) && rows[end].Timestamp == rows[limit-1].Timestamp {
		end++
	}
	return rows[:end]
}

// limitPage cuts a merged keyset page to exactly limit rows.
func limitPage(rows []message_model.Message, limit int) []message_model.Message {
	if len(rows) <= limit {
		return rows
	}
	return rows[:limit]
}

// historyPage wraps rows with the cursor that reads the next older page.
func historyPage(rows []message_model.Message, limit int, hasMore, keyset bool) *HistoryPage {
	page := &HistoryPage{
		ContractVersion: HistoryCursorContractVersion,
		Messages:        rows,
		HasMore:         hasMore,
	}
	if len(rows) == 0 {
		return page
	}
	// A keyset cursor is only returned when another page really exists. The
	// legacy timestamp-only path keeps its old "full page may have more"
	// behaviour so existing clients do not stop early.
	if hasMore || (!keyset && len(rows) >= limit) {
		last := rows[len(rows)-1]
		// The repository compares the UUID primary key, not the WhatsApp id.
		page.NextCursor = &HistoryCursor{Before: last.Timestamp, BeforeID: last.Id}
	}
	return page
}

// MarkChatRead moves the manager's read position for a chat. It sends nothing to
// WhatsApp: looking at a chat here does not show the sender blue ticks.
func (m *messageService) MarkChatRead(data *ChatReadStruct, instance *instance_model.Instance) error {
	if instance == nil || data.Chat == "" {
		return errors.New("invalid request")
	}
	if m.messageRepository == nil {
		return nil
	}
	at := data.Timestamp
	if at == "" {
		at = time.Now().Format("2006-01-02 15:04:05")
	}
	return m.messageRepository.MarkChatsRead(instance.Id, m.chatJidVariants(instance.Id, data.Chat), at)
}

// ListChats returns each conversation's newest message plus its message count,
// merging rows that belong to the same 1:1 conversation (LID + phone number).
func (m *messageService) ListChats(instance *instance_model.Instance, limit int) ([]message_repository.ChatSummary, error) {
	if instance == nil {
		return nil, errors.New("invalid instance")
	}

	effective := historyLimit(limit)
	// Overfetch so merging LID+PN rows still fills the requested page.
	chats, err := m.messageRepository.ListChats(instance.Id, effective*4)
	if err != nil {
		m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to list chats: %v", instance.Id, err)
		return nil, err
	}

	merged := m.mergeChatSummaries(instance.Id, chats)
	if len(merged) > effective {
		merged = merged[:effective]
	}
	m.enrichChatNames(instance, merged)
	return merged, nil
}

// enrichChatNames fills each conversation's display name (group subject or
// contact name). Best-effort: an unresolved or offline instance leaves Name
// empty and the manager falls back to the JID. One batched resolution pass, not
// one lookup per row.
func (m *messageService) enrichChatNames(instance *instance_model.Instance, chats []message_repository.ChatSummary) {
	if m.whatsmeowService == nil || len(chats) == 0 {
		return
	}
	jids := make([]string, 0, len(chats))
	for _, c := range chats {
		if c.ChatJid != "" {
			jids = append(jids, c.ChatJid)
		}
	}
	if len(jids) == 0 {
		return
	}
	ids := m.whatsmeowService.ResolveContacts(instance.Id, jids)
	for i := range chats {
		if id, ok := ids[chats[i].ChatJid]; ok {
			chats[i].Name = id.Name
		}
	}
}

// GetStoredMedia opens a message's locally stored attachment. The message must
// belong to the given instance so one tenant cannot read another's media.
func (m *messageService) GetStoredMedia(messageID string, instance *instance_model.Instance) (*os.File, fs.FileInfo, string, error) {
	if instance == nil || messageID == "" {
		return nil, nil, "", errors.New("invalid request")
	}
	if m.messageRepository == nil {
		return nil, nil, "", errors.New("media not found")
	}
	// Tenant-scoped lookup: the repository enforces the instance filter, so a
	// message id from another tenant can never be opened here.
	msg, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, messageID)
	if err != nil {
		return nil, nil, "", err
	}
	if msg == nil {
		return nil, nil, "", errors.New("media not found")
	}
	file, info, err := localmedia.Open(instance.Id, messageID)
	if err != nil {
		return nil, nil, "", err
	}
	return file, info, msg.MediaMimetype, nil
}

// GetStoredAudioMedia opens the audio clip embedded in a sticker-with-sound
// message. Tenant-scoped exactly like GetStoredMedia.
func (m *messageService) GetStoredAudioMedia(messageID string, instance *instance_model.Instance) (*os.File, fs.FileInfo, string, error) {
	if instance == nil || messageID == "" || m.messageRepository == nil {
		return nil, nil, "", errors.New("media not found")
	}
	msg, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, messageID)
	if err != nil {
		return nil, nil, "", err
	}
	if msg == nil {
		return nil, nil, "", errors.New("media not found")
	}
	file, info, err := localmedia.OpenAudio(instance.Id, messageID)
	if err != nil {
		return nil, nil, "", err
	}
	return file, info, msg.AudioMimetype, nil
}

// RecoverMedia attempts to fetch and store a message's missing attachment.
// When the row keeps a WhatsApp media descriptor, the file is downloaded
// directly with the connected client (asking the phone for a media retry when
// the direct path expired). When the descriptor is missing (a history-synced
// row stored before descriptors were persisted), it asks the phone for a small
// on-demand history batch; the history handler backfills the descriptor and a
// later call downloads the bytes.
func (m *messageService) RecoverMedia(messageID string, instance *instance_model.Instance) (*MediaRecoveryResult, error) {
	if instance == nil || messageID == "" || m.messageRepository == nil {
		return nil, ErrMediaNotFound
	}
	msg, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, messageID)
	if err != nil {
		return nil, err
	}
	if msg == nil || msg.MessageType == message_model.TypeDeleted {
		return nil, ErrMediaNotFound
	}
	switch msg.MessageType {
	case "image", "video", "audio", "document", "sticker":
	default:
		return nil, ErrMediaNotRecoverable
	}

	// A stored object-store URL is already reachable. A local path may have
	// been stored before a crash touched the database, so check the file too.
	if msg.MediaUrl != "" && !strings.HasPrefix(msg.MediaUrl, "/") {
		return &MediaRecoveryResult{Status: MediaRecoveryRecovered, MediaUrl: msg.MediaUrl, MediaMimetype: msg.MediaMimetype}, nil
	}
	if strings.HasPrefix(msg.MediaUrl, "/") {
		if f, _, mime, ferr := m.GetStoredMedia(messageID, instance); ferr == nil && f != nil {
			f.Close()
			return &MediaRecoveryResult{Status: MediaRecoveryRecovered, MediaUrl: msg.MediaUrl, MediaMimetype: mime}, nil
		}
	}
	if msg.MediaUrl == "" {
		if f, _, mime, ferr := m.GetStoredMedia(messageID, instance); ferr == nil && f != nil {
			f.Close()
			if mime == "" {
				mime = fallbackMediaMime(msg.MessageType, msg.MediaMimetype)
			}
			ok, uerr := m.messageRepository.UpdateMessageMedia(instance.Id, messageID, localmedia.URLPath(messageID), mime)
			if uerr != nil {
				return nil, uerr
			}
			if ok {
				return &MediaRecoveryResult{Status: MediaRecoveryRecovered, MediaUrl: localmedia.URLPath(messageID), MediaMimetype: mime}, nil
			}
			return nil, ErrMediaNotFound
		}
	}

	// The retry receipt response is cached in memory by the whatsmeow service;
	// prefer it before issuing another download with an expired direct path.
	if m.whatsmeowService != nil {
		if data, ok := m.whatsmeowService.GetRetriedMedia(instance.Id, messageID); ok && len(data) > 0 {
			mime := msg.MediaMimetype
			if ref := message_content.ParseMediaRef(msg.MediaRef); ref != nil && ref.Mimetype != "" {
				mime = ref.Mimetype
			}
			if mime == "" {
				mime = fallbackMediaMime(msg.MessageType, "")
			}
			url, serr := m.storeRecoveredMediaBytes(instance, msg, data, mime)
			if serr != nil {
				return nil, serr
			}
			ok, uerr := m.messageRepository.UpdateMessageMedia(instance.Id, messageID, url, mime)
			if uerr != nil {
				return nil, uerr
			}
			if !ok {
				return nil, ErrMediaNotFound
			}
			return &MediaRecoveryResult{Status: MediaRecoveryRecovered, MediaUrl: url, MediaMimetype: mime}, nil
		}
	}

	if message_content.IsMediaRefUnavailable(msg.MediaRef) {
		return nil, ErrMediaNotRecoverable
	}
	ref := message_content.ParseMediaRef(msg.MediaRef)
	if ref == nil {
		syncKey := "sync:" + instance.Id + "|" + messageID
		if !m.tryRecoverySlot(syncKey, 10*time.Second) {
			return &MediaRecoveryResult{Status: MediaRecoveryPending}, nil
		}
		syncStarted := time.Now()
		if err := m.requestMediaHistorySync(instance, msg); err != nil {
			m.clearRecoverySlot(syncKey)
			return nil, err
		}
		m.startRecoveryWatcher(instance, messageID, msg.ChatJid, syncStarted)
		return &MediaRecoveryResult{Status: MediaRecoveryPending}, nil
	}

	if !m.mediaRecoveryStorageReady(instance) {
		return nil, ErrMediaStorageNotConfigured
	}
	retryKey := "retry:" + instance.Id + "|" + messageID
	if m.recoverySlotActive(retryKey, 10*time.Second) {
		return &MediaRecoveryResult{Status: MediaRecoveryPending}, nil
	}
	media, err := ref.Downloadable()
	if err != nil {
		return nil, err
	}
	maxBytes := m.mediaRecoveryMaxBytes()
	if ref.FileLength > 0 && ref.FileLength > uint64(maxBytes) {
		return nil, ErrMediaTooLarge
	}
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}
	if err := localmedia.EnsureFreeSpace("", int64(ref.FileLength)); err != nil {
		return nil, fmt.Errorf("failed to prepare media download: %w", err)
	}
	tmp, err := localmedia.CreateTemp()
	if err != nil {
		return nil, fmt.Errorf("failed to prepare media download: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	defer tmp.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	release, err := localmedia.AcquireMedia(ctx)
	if err != nil {
		return nil, fmt.Errorf("media download gate: %w", err)
	}
	defer release()

	limited := localmedia.NewLimitedFile(tmp, maxBytes)
	if err := client.DownloadToFile(ctx, media, limited); err != nil {
		if limited.Exceeded() || errors.Is(err, localmedia.ErrFileTooLarge) {
			return nil, ErrMediaTooLarge
		}
		if isMediaGoneError(err) && m.whatsmeowService != nil {
			if !m.tryRecoverySlot(retryKey, 10*time.Second) {
				return &MediaRecoveryResult{Status: MediaRecoveryPending}, nil
			}
			info := mediaMessageInfo(msg)
			if info != nil {
				if rerr := m.whatsmeowService.RequestMediaRetry(instance.Id, info, ref.MediaKey, media); rerr == nil {
					return &MediaRecoveryResult{Status: MediaRecoveryPending}, nil
				}
			}
			m.clearRecoverySlot(retryKey)
		}
		return nil, fmt.Errorf("failed to download media: %w", err)
	}
	if limited.Exceeded() {
		return nil, ErrMediaTooLarge
	}
	info, err := tmp.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to stat downloaded media: %w", err)
	}
	if info.Size() > maxBytes {
		return nil, ErrMediaTooLarge
	}
	mime := ref.Mimetype
	if mime == "" {
		mime = fallbackMediaMime(msg.MessageType, msg.MediaMimetype)
	}
	url, err := m.persistRecoveredMediaTemp(ctx, instance, msg, tmp, info.Size(), mime)
	if err != nil {
		return nil, err
	}
	ok, err := m.messageRepository.UpdateMessageMedia(instance.Id, messageID, url, mime)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrMediaNotFound
	}
	m.clearRecoverySlot(retryKey)
	return &MediaRecoveryResult{Status: MediaRecoveryRecovered, MediaUrl: url, MediaMimetype: mime}, nil
}

func (m *messageService) mediaRecoveryMaxBytes() int64 {
	if m.config != nil && m.config.MaxUploadBytes > 0 {
		return m.config.MaxUploadBytes
	}
	return int64(config.DefaultMaxUploadBytes)
}

func (m *messageService) mediaRecoveryStorageReady(instance *instance_model.Instance) bool {
	if localmedia.Configured() && (m.config == nil || m.config.MediaLocalStore) {
		return true
	}
	if m.whatsmeowService != nil {
		if storage, delivery := m.whatsmeowService.MediaStorageFor(instance); storage != nil && (delivery == "s3" || delivery == "both") {
			return true
		}
	}
	return false
}

func fallbackMediaMime(messageType, current string) string {
	if current != "" {
		return current
	}
	switch messageType {
	case "image":
		return "image/jpeg"
	case "video":
		return "video/mp4"
	case "audio":
		return "audio/ogg"
	case "sticker":
		return "image/webp"
	case "document":
		return "application/octet-stream"
	}
	return "application/octet-stream"
}

func (m *messageService) recoverySlotActive(key string, ttl time.Duration) bool {
	m.recoveryMu.Lock()
	defer m.recoveryMu.Unlock()
	if last, ok := m.recoveryAt[key]; ok && time.Since(last) < ttl {
		return true
	}
	return false
}

func (m *messageService) tryRecoverySlot(key string, ttl time.Duration) bool {
	m.recoveryMu.Lock()
	defer m.recoveryMu.Unlock()
	now := time.Now()
	if last, ok := m.recoveryAt[key]; ok && now.Sub(last) < ttl {
		return false
	}
	if m.recoveryAt == nil {
		m.recoveryAt = make(map[string]time.Time)
	}
	m.recoveryAt[key] = now
	return true
}

func (m *messageService) clearRecoverySlot(key string) {
	m.recoveryMu.Lock()
	delete(m.recoveryAt, key)
	m.recoveryMu.Unlock()
}

func (m *messageService) storeRecoveredMediaBytes(instance *instance_model.Instance, row *message_model.Message, data []byte, mimeType string) (string, error) {
	tmp, err := localmedia.CreateTemp()
	if err != nil {
		return "", fmt.Errorf("failed to prepare media storage: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	defer tmp.Close()
	if _, err := tmp.Write(data); err != nil {
		return "", err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return m.persistRecoveredMediaTemp(context.Background(), instance, row, tmp, int64(len(data)), mimeType)
}

func (m *messageService) persistRecoveredMediaTemp(ctx context.Context, instance *instance_model.Instance, row *message_model.Message, file *os.File, size int64, mimeType string) (string, error) {
	var storage storage_interfaces.MediaStorage
	var delivery string
	if m.whatsmeowService != nil {
		storage, delivery = m.whatsmeowService.MediaStorageFor(instance)
	}
	toObjectStore := storage != nil && (delivery == "s3" || delivery == "both")
	toLocal := localmedia.Configured() && (m.config == nil || m.config.MediaLocalStore)
	if !toObjectStore && !toLocal {
		return "", ErrMediaStorageNotConfigured
	}

	mediaURL := ""
	extension := extensionFor(mimeType)
	if extension == "" {
		extension = ".bin"
	}
	if toObjectStore {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return "", err
		}
		author := row.ChatJid + "|" + row.SenderJid
		fileName := localmedia.ObjectName(instance.Id, author, row.MessageID, extension)
		url, err := storage.StoreReader(ctx, file, size, fileName, mimeType)
		if err != nil {
			if m.loggerWrapper != nil {
				m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to store recovered media in S3/Minio: %v", instance.Id, err)
			}
			if !toLocal {
				return "", fmt.Errorf("failed to store media in S3/Minio: %w", err)
			}
		} else {
			mediaURL = url
		}
	}
	if toLocal {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return "", err
		}
		if err := localmedia.SaveFrom(instance.Id, row.MessageID, file); err != nil {
			if mediaURL == "" {
				return "", fmt.Errorf("failed to store media locally: %w", err)
			}
			if m.loggerWrapper != nil {
				m.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] Failed to store recovered media locally: %v", instance.Id, err)
			}
		} else if mediaURL == "" {
			mediaURL = localmedia.URLPath(row.MessageID)
		}
	}
	if mediaURL == "" {
		return "", ErrMediaStorageNotConfigured
	}
	return mediaURL, nil
}

func (m *messageService) requestMediaHistorySync(instance *instance_model.Instance, row *message_model.Message) error {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}
	next, err := m.messageRepository.GetNextMessageInChat(instance.Id, row.ChatJid, row.Timestamp, row.Id)
	if err != nil {
		return err
	}
	var req *waE2E.Message
	if next != nil {
		req, err = buildForwardHistorySyncRequest(client, next, 5)
		if err != nil {
			return err
		}
	} else {
		// No newer message can anchor a forward history request, so ask for
		// the newest messages first (reverse history) instead.
		req = buildReverseHistoryRequest(row.ChatJid, row.IsFromMe, 5)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err = client.SendPeerMessage(ctx, req)
	return err
}

func buildForwardHistorySyncRequest(client *whatsmeow.Client, cursor *message_model.Message, count int) (*waE2E.Message, error) {
	chat, ok := utils.ParseJID(cursor.ChatJid)
	if !ok {
		return nil, fmt.Errorf("invalid chat for media recovery")
	}
	sender, _ := utils.ParseJID(cursor.SenderJid)
	info := &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     utils.CanonicalJID(chat),
			Sender:   utils.CanonicalJID(sender),
			IsFromMe: cursor.IsFromMe,
			IsGroup:  strings.HasSuffix(cursor.ChatJid, "@g.us"),
		},
		ID:        cursor.MessageID,
		Timestamp: parseHistoryTimestamp(cursor.Timestamp),
	}
	return client.BuildHistorySyncRequest(info, count), nil
}

// buildReverseHistoryRequest asks the phone for the newest messages of a chat
// (HistorySyncOnDemandRequest.Mode = INITIAL_REVERSE_HISTORY). The generated
// protobuf in the pinned engine does not expose the mode field yet, so field
// 8/varint is appended on the wire and unmarshalled into the generated message;
// unknown fields are preserved when the peer message is marshalled again.
func buildReverseHistoryRequest(chatJID string, fromMe bool, count int) *waE2E.Message {
	req := &waE2E.PeerDataOperationRequestMessage_HistorySyncOnDemandRequest{
		ChatJID:              proto.String(chatJID),
		OldestMsgFromMe:      proto.Bool(fromMe),
		OnDemandMsgCount:     proto.Int32(int32(count)),
		OldestMsgTimestampMS: proto.Int64(time.Now().Unix()),
	}
	if raw, err := proto.Marshal(req); err == nil {
		raw = protowire.AppendTag(raw, 8, protowire.VarintType)
		raw = protowire.AppendVarint(raw, 1)
		var parsed waE2E.PeerDataOperationRequestMessage_HistorySyncOnDemandRequest
		if uerr := proto.Unmarshal(raw, &parsed); uerr == nil {
			req = &parsed
		}
	}
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_PEER_DATA_OPERATION_REQUEST_MESSAGE.Enum(),
		PeerDataOperationRequestMessage: &waE2E.PeerDataOperationRequestMessage{
			PeerDataOperationRequestType: waE2E.PeerDataOperationRequestType_HISTORY_SYNC_ON_DEMAND.Enum(),
			HistorySyncOnDemandRequest:   req,
		},
	}}
}

func (m *messageService) startRecoveryWatcher(instance *instance_model.Instance, messageID, chatJid string, syncStarted time.Time) {
	key := "watch:msg:" + instance.Id + "|" + messageID
	m.recoveryMu.Lock()
	if m.recoveryWatch == nil {
		m.recoveryWatch = make(map[string]struct{})
	}
	if _, exists := m.recoveryWatch[key]; exists {
		m.recoveryMu.Unlock()
		return
	}
	m.recoveryWatch[key] = struct{}{}
	m.recoveryMu.Unlock()

	safego.Go("media-recovery-watcher", func() {
		defer func() {
			m.recoveryMu.Lock()
			delete(m.recoveryWatch, key)
			m.recoveryMu.Unlock()
		}()
		deadline := time.Now().Add(90 * time.Second)
		fallbackTried := false
		var fallbackAt time.Time
		for time.Now().Before(deadline) {
			time.Sleep(1500 * time.Millisecond)
			row, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, messageID)
			if err != nil || row == nil {
				return
			}
			if row.MediaUrl != "" || message_content.IsMediaRefUnavailable(row.MediaRef) {
				return
			}
			if message_content.ParseMediaRef(row.MediaRef) != nil {
				_, _ = m.RecoverMedia(messageID, instance)
				return
			}
			if fallbackTried && time.Since(fallbackAt) > 15*time.Second {
				_, _ = m.messageRepository.MarkMediaRefUnavailable(instance.Id, messageID)
				m.clearRecoverySlot("sync:" + instance.Id + "|" + messageID)
				return
			}
			if m.whatsmeowService != nil && !syncStarted.IsZero() {
				at, _ := m.whatsmeowService.LastHistorySyncForChat(instance.Id, chatJid)
				if at.After(syncStarted) {
					if !fallbackTried {
						fallbackTried = true
						fallbackAt = time.Now()
						if ferr := m.requestNewestHistoryFallback(instance, chatJid); ferr == nil {
							syncStarted = fallbackAt
							continue
						}
					}
					_, _ = m.messageRepository.MarkMediaRefUnavailable(instance.Id, messageID)
					m.clearRecoverySlot("sync:" + instance.Id + "|" + messageID)
					return
				}
			}
		}
	})
}

func (m *messageService) listMissingMediaRows(instance *instance_model.Instance, chatJid string, limit int) ([]message_model.Message, error) {
	var all []message_model.Message
	for _, variant := range m.chatJidVariants(instance.Id, chatJid) {
		rows, err := m.messageRepository.ListMissingMediaMessages(instance.Id, variant, limit)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
	}
	merged := mergeMessagesByID(all)
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged, nil
}

// RecoverChatMedia handles the per-conversation "recover missing media" action:
// it finds the newest missing attachments in the chat, requests one history
// batch that covers them, and a background watcher downloads every attachment
// whose reference arrives in that batch.
func (m *messageService) RecoverChatMedia(data *RecoverChatMediaStruct, instance *instance_model.Instance) (*MediaBatchRecoveryResult, error) {
	if data == nil || instance == nil || m.messageRepository == nil || strings.TrimSpace(data.Chat) == "" {
		return nil, errors.New("invalid request")
	}
	chatJid, ok := m.canonicalChat(instance.Id, data.Chat)
	if !ok {
		return nil, errors.New("invalid chat")
	}
	limit := data.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := m.listMissingMediaRows(instance, chatJid, limit)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &MediaBatchRecoveryResult{Status: MediaRecoveryRecovered}, nil
	}

	var needRef []message_model.Message
	unresolvedIDs := make(map[string]struct{}, len(rows))
	recovered := 0
	unavailable := 0
	for _, row := range rows {
		if row.MediaUrl != "" {
			recovered++
			continue
		}
		if message_content.IsMediaRefUnavailable(row.MediaRef) {
			unavailable++
			continue
		}
		unresolvedIDs[row.MessageID] = struct{}{}
		if message_content.ParseMediaRef(row.MediaRef) == nil {
			needRef = append(needRef, row)
		}
	}
	if m.jobStore != nil {
		return m.startDurableRecoveryJob(instance, chatJid, limit, len(rows), recovered, unavailable, unresolvedIDs)
	}
	pending := len(unresolvedIDs)
	started := time.Now()
	jobID := newRecoveryJobID()
	job := &MediaRecoveryJob{
		JobID:       jobID,
		ChatJid:     chatJid,
		Status:      MediaRecoveryJobPending,
		Total:       len(rows),
		Recovered:   recovered,
		Pending:     pending,
		Unavailable: unavailable,
		StartedAt:   started,
		UpdatedAt:   started,
	}
	if pending == 0 {
		finishRecoveryJobLocked(job)
	}
	m.putRecoveryJob(job)
	var syncStarted time.Time
	if len(needRef) > 0 {
		syncKey := "batchsync:" + instance.Id + "|" + chatJid
		if m.tryRecoverySlot(syncKey, 10*time.Second) {
			syncStarted = time.Now()
			if err := m.requestChatMediaHistorySync(instance, chatJid, needRef); err != nil {
				m.clearRecoverySlot(syncKey)
				m.failRecoveryJob(jobID, err.Error())
				return nil, err
			}
		}
	}
	if pending > 0 {
		m.startChatRecoveryWatcher(instance, rows, syncStarted, jobID, unresolvedIDs)
	}
	status := MediaRecoveryRecovered
	if pending > 0 {
		status = MediaRecoveryPending
	}
	return &MediaBatchRecoveryResult{
		Status: status, JobID: jobID, Total: len(rows), Recovered: recovered, Pending: pending, Unavailable: unavailable,
	}, nil
}

func (m *messageService) requestChatMediaHistorySync(instance *instance_model.Instance, canonicalChat string, rows []message_model.Message) error {
	client, err := m.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}
	newest := rows[0]
	next, err := m.messageRepository.GetNextMessageInChat(instance.Id, newest.ChatJid, newest.Timestamp, newest.Id)
	if err != nil {
		return err
	}
	var req *waE2E.Message
	if next != nil {
		req, err = buildForwardHistorySyncRequest(client, next, 50)
		if err != nil {
			return err
		}
	} else {
		req = buildReverseHistoryRequest(canonicalChat, newest.IsFromMe, 50)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err = client.SendPeerMessage(ctx, req)
	return err
}

func (m *messageService) startChatRecoveryWatcher(instance *instance_model.Instance, targets []message_model.Message, syncStarted time.Time, jobID string, pending map[string]struct{}) {
	if len(targets) == 0 || len(pending) == 0 {
		return
	}
	key := "watch:chat:" + instance.Id + "|" + targets[0].ChatJid + "|" + jobID
	m.recoveryMu.Lock()
	if m.recoveryWatch == nil {
		m.recoveryWatch = make(map[string]struct{})
	}
	if _, exists := m.recoveryWatch[key]; exists {
		m.recoveryMu.Unlock()
		return
	}
	m.recoveryWatch[key] = struct{}{}
	m.recoveryMu.Unlock()

	safego.Go("media-recovery-batch-watcher", func() {
		defer func() {
			m.recoveryMu.Lock()
			delete(m.recoveryWatch, key)
			m.recoveryMu.Unlock()
		}()
		// Only the rows selected when the action was clicked are processed; new
		// missing rows that appear while the watcher runs must not extend the
		// batch indefinitely.
		pendingIDs := make(map[string]struct{}, len(pending))
		for id := range pending {
			pendingIDs[id] = struct{}{}
		}
		deadline := time.Now().Add(90 * time.Second)
		fallbackTried := false
		var fallbackAt time.Time
		for time.Now().Before(deadline) && len(pendingIDs) > 0 {
			recoveredDelta, unavailableDelta, errorDelta := 0, 0, 0
			for id := range pendingIDs {
				row, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, id)
				if err != nil || row == nil {
					delete(pendingIDs, id)
					errorDelta++
					continue
				}
				if row.MediaUrl != "" {
					delete(pendingIDs, id)
					recoveredDelta++
					continue
				}
				if message_content.IsMediaRefUnavailable(row.MediaRef) {
					delete(pendingIDs, id)
					unavailableDelta++
					continue
				}
				if message_content.ParseMediaRef(row.MediaRef) == nil {
					continue
				}
				res, rerr := m.RecoverMedia(row.MessageID, instance)
				if rerr != nil {
					if errors.Is(rerr, ErrMediaNotRecoverable) || errors.Is(rerr, ErrMediaNotFound) ||
						errors.Is(rerr, ErrMediaTooLarge) || errors.Is(rerr, ErrMediaStorageNotConfigured) {
						delete(pendingIDs, id)
						if errors.Is(rerr, ErrMediaNotRecoverable) {
							unavailableDelta++
						} else {
							errorDelta++
						}
					}
					continue
				}
				if res != nil && res.Status == MediaRecoveryRecovered {
					delete(pendingIDs, id)
					recoveredDelta++
				}
			}
			if len(pendingIDs) > 0 && m.whatsmeowService != nil && !syncStarted.IsZero() {
				at, _ := m.whatsmeowService.LastHistorySyncForChat(instance.Id, targets[0].ChatJid)
				if fallbackTried && time.Since(fallbackAt) > 15*time.Second {
					at = time.Now()
				}
				if at.After(syncStarted) {
					if !fallbackTried {
						fallbackTried = true
						fallbackAt = time.Now()
						if ferr := m.requestNewestHistoryFallback(instance, targets[0].ChatJid); ferr == nil {
							syncStarted = fallbackAt
						} else {
							syncStarted = fallbackAt
						}
					} else {
						for id := range pendingIDs {
							row, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, id)
							if err == nil && row != nil && row.MediaUrl == "" && message_content.ParseMediaRef(row.MediaRef) == nil {
								if _, merr := m.messageRepository.MarkMediaRefUnavailable(instance.Id, id); merr == nil {
									delete(pendingIDs, id)
									unavailableDelta++
								}
							}
						}
					}
				}
			}
			if recoveredDelta+unavailableDelta+errorDelta > 0 || len(pendingIDs) == 0 || jobID != "" {
				m.updateRecoveryJobDelta(jobID, len(pendingIDs), recoveredDelta, unavailableDelta, errorDelta)
			}
			if len(pendingIDs) > 0 {
				time.Sleep(2 * time.Second)
			}
		}
		if len(pendingIDs) > 0 || jobID != "" {
			m.updateRecoveryJobDelta(jobID, len(pendingIDs), 0, 0, 0)
			if len(pendingIDs) > 0 {
				m.closeRecoveryJob(jobID, MediaRecoveryJobPartial)
			}
		}
	})
}

func parseHistoryTimestamp(value string) time.Time {
	if ts, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local); err == nil {
		return ts
	}
	return time.Now()
}

func mediaMessageInfo(row *message_model.Message) *types.MessageInfo {
	if row == nil {
		return nil
	}
	chat, ok := utils.ParseJID(row.ChatJid)
	if !ok {
		return nil
	}
	sender, _ := utils.ParseJID(row.SenderJid)
	return &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     utils.CanonicalJID(chat),
			Sender:   utils.CanonicalJID(sender),
			IsFromMe: row.IsFromMe,
			IsGroup:  strings.HasSuffix(row.ChatJid, "@g.us"),
		},
		ID: row.MessageID,
	}
}

// GetMediaPreview returns a JPEG of a stored PDF's first page.
func (m *messageService) GetMediaPreview(messageID string, instance *instance_model.Instance) (*os.File, fs.FileInfo, error) {
	if instance == nil || messageID == "" || m.messageRepository == nil {
		return nil, nil, localmedia.ErrPreviewUnavailable
	}
	// Tenant-scoped, like GetStoredMedia.
	msg, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, messageID)
	if err != nil {
		return nil, nil, err
	}
	if msg == nil || msg.MediaMimetype != "application/pdf" {
		return nil, nil, localmedia.ErrPreviewUnavailable
	}
	return localmedia.OpenPDFPreview(instance.Id, messageID)
}

// StoredMediaName is the name to save a stored file under, when it has one.
func (m *messageService) StoredMediaName(messageID string, instance *instance_model.Instance) string {
	if instance == nil || m.messageRepository == nil {
		return ""
	}
	msg, err := m.messageRepository.GetMessageByIDForInstance(instance.Id, messageID)
	if err != nil || msg == nil {
		return ""
	}
	return downloadName(msg)
}

// mediaExtensions covers what WhatsApp carries, because the system's own table varies
// by machine and can answer .jfif for a JPEG.
var mediaExtensions = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"image/gif":       ".gif",
	"video/mp4":       ".mp4",
	"video/3gpp":      ".3gp",
	"video/quicktime": ".mov",
	"audio/ogg":       ".ogg",
	"audio/mpeg":      ".mp3",
	"audio/mp4":       ".m4a",
	"audio/aac":       ".aac",
	"application/pdf": ".pdf",
}

func extensionFor(mimetype string) string {
	base, _, _ := strings.Cut(mimetype, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	if extension, ok := mediaExtensions[base]; ok {
		return extension
	}
	if extensions, err := mime.ExtensionsByType(base); err == nil && len(extensions) > 0 {
		return extensions[0]
	}
	return ""
}

// downloadName names a saved file. Photos, videos and voice notes have no name in
// WhatsApp, and a file with no extension cannot be opened, so they are named the way
// WhatsApp names them. A document keeps its own name.
func downloadName(msg *message_model.Message) string {
	extension := extensionFor(msg.MediaMimetype)
	if msg.FileName != "" {
		if filepath.Ext(msg.FileName) == "" {
			return msg.FileName + extension
		}
		return msg.FileName
	}

	kind := "File"
	if msg.MessageType != "" {
		kind = strings.ToUpper(msg.MessageType[:1]) + msg.MessageType[1:]
	}
	// A colon is not allowed in a Windows file name.
	when := strings.ReplaceAll(strings.Replace(msg.Timestamp, " ", " at ", 1), ":", ".")
	return strings.TrimSpace("WaMux "+kind+" "+when) + extension
}

// ContactSummary is one picker row: the chat identifier the UI sends back and a
// best-effort display name resolved from the WhatsApp store.
type ContactSummary struct {
	Jid     string `json:"jid"`
	Name    string `json:"name,omitempty"`
	IsGroup bool   `json:"is_group"`
}

// Contacts lists the instance's known contacts and groups, named where the
// WhatsApp store can resolve them, for the picker. It is a union of the
// conversation list (so suggestions match what the thread list shows) and the
// stored message sources, resolved in one pass.
func (m *messageService) Contacts(instance *instance_model.Instance) ([]ContactSummary, error) {
	if instance == nil {
		return nil, errors.New("invalid instance")
	}

	chats, err := m.ListChats(instance, historyLimit(500))
	if err != nil {
		return nil, err
	}

	out := make([]ContactSummary, 0, len(chats))
	seen := make(map[string]struct{}, len(chats))
	for _, c := range chats {
		if _, ok := seen[c.ChatJid]; ok {
			continue
		}
		seen[c.ChatJid] = struct{}{}
		// ListChats already resolved the display name.
		name := c.Name
		if name == "" {
			name = c.ChatJid
		}
		out = append(out, ContactSummary{
			Jid:     c.ChatJid,
			Name:    name,
			IsGroup: strings.HasSuffix(c.ChatJid, "@g.us"),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// SenderNames resolves the distinct authors of one stored conversation to
// display names, keyed by the sender JID's user part (which is what the manager
// shows under a group message). A blank chat resolves to an empty map.
func (m *messageService) SenderNames(instance *instance_model.Instance, chat string) (map[string]string, error) {
	if instance == nil || chat == "" {
		return map[string]string{}, nil
	}
	if m.messageRepository == nil || m.whatsmeowService == nil {
		return map[string]string{}, nil
	}

	chatJid, ok := m.canonicalChat(instance.Id, chat)
	if !ok {
		return map[string]string{}, nil
	}

	// Union the senders across the same variants GetHistory reads, so a chat
	// split between a LID and a phone number resolves every author.
	senders := make([]string, 0, 16)
	seen := make(map[string]struct{}, 16)
	for _, variant := range m.chatJidVariants(instance.Id, chatJid) {
		rows, err := m.messageRepository.DistinctSenders(instance.Id, variant)
		if err != nil {
			m.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Failed to list senders for %s: %v", instance.Id, variant, err)
			continue
		}
		for _, s := range rows {
			if _, ok := seen[s]; ok {
				continue
			}
			seen[s] = struct{}{}
			senders = append(senders, s)
		}
	}
	if len(senders) == 0 {
		return map[string]string{}, nil
	}

	ids := m.whatsmeowService.ResolveSenders(instance.Id, chatJid, senders)
	names := make(map[string]string, len(ids))
	for _, source := range senders {
		id := ids[source]
		name := id.Name
		if name == "" {
			name = id.Phone
		}
		if name == "" {
			continue
		}
		// Key by the sender's user part (possibly still a LID) and by the phone
		// number the service may have mapped it to, so the manager matches a
		// message whether it was persisted under the LID or the number.
		if user, _ := splitSource(source); user != "" {
			names[user] = name
		}
		if id.Phone != "" {
			names[id.Phone] = name
		}
	}
	return names, nil
}

// splitSource splits a stored source/JID into its user part and server, dropping
// any device suffix (":12"). A bare source (no "@") yields an empty server.
func splitSource(s string) (user, server string) {
	user = s
	if i := strings.IndexByte(s, '@'); i >= 0 {
		user, server = s[:i], s[i+1:]
	}
	if i := strings.IndexByte(user, ':'); i >= 0 {
		user = user[:i]
	}
	return user, server
}

// mergeChatSummaries canonicalizes each conversation's JID and merges entries
// that collapse to the same one, summing counts and keeping the newest message.
func (m *messageService) mergeChatSummaries(instanceId string, chats []message_repository.ChatSummary) []message_repository.ChatSummary {
	byJid := make(map[string]message_repository.ChatSummary, len(chats))
	order := make([]string, 0, len(chats))
	for _, c := range chats {
		if jid, ok := utils.ParseJID(c.ChatJid); ok {
			c.ChatJid = m.phoneChat(instanceId, jid.ToNonAD()).String()
		}
		if existing, ok := byJid[c.ChatJid]; ok {
			total := existing.MessageCount + c.MessageCount
			unread := existing.UnreadCount + c.UnreadCount
			readAt := max(existing.LastReadAt, c.LastReadAt)
			if c.Timestamp > existing.Timestamp {
				existing = c
			}
			existing.MessageCount, existing.UnreadCount, existing.LastReadAt = total, unread, readAt
			byJid[c.ChatJid] = existing
		} else {
			byJid[c.ChatJid] = c
			order = append(order, c.ChatJid)
		}
	}

	out := make([]message_repository.ChatSummary, 0, len(order))
	for _, jid := range order {
		out = append(out, byJid[jid])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Timestamp > out[j].Timestamp })
	return out
}

func NewMessageService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	messageRepository message_repository.MessageRepository,
	whatsmeowService whatsmeow_service.WhatsmeowService,
	loggerWrapper *logger_wrapper.LoggerManager,
	cfg *config.Config,
) MessageService {
	return &messageService{
		clientPointer:     clientPointer,
		messageRepository: messageRepository,
		whatsmeowService:  whatsmeowService,
		loggerWrapper:     loggerWrapper,
		config:            cfg,
	}
}
