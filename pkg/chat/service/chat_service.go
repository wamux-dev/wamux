package chat_service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/wamux-dev/wamux/pkg/safemap"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/appstate"
	"github.com/polymorfa/hypermeow/proto/waCommon"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
	"github.com/wamux-dev/wamux/pkg/utils"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

type ChatService interface {
	ChatPin(data *BodyStruct, instance *instance_model.Instance) (string, error)
	ChatUnpin(data *BodyStruct, instance *instance_model.Instance) (string, error)
	ChatArchive(data *BodyStruct, instance *instance_model.Instance) (string, error)
	ChatUnarchive(data *BodyStruct, instance *instance_model.Instance) (string, error)
	ChatMarkUnread(data *BodyStruct, instance *instance_model.Instance) (string, error)
	ChatMute(data *BodyStruct, instance *instance_model.Instance) (string, error)
	ChatUnmute(data *BodyStruct, instance *instance_model.Instance) (string, error)
	SetEphemeralExpiration(data *EphemeralStruct, instance *instance_model.Instance) error
	HistorySyncRequest(ctx context.Context, data *HistorySyncRequestStruct, instance *instance_model.Instance) (*whatsmeow.SendResponse, error)
	LidMapping(ctx context.Context, data *LidMappingStruct, instance *instance_model.Instance) (*LidMappingResult, error)
}

type chatService struct {
	clientPointer     *safemap.Map[*whatsmeow.Client]
	whatsmeowService  whatsmeow_service.WhatsmeowService
	messageRepository message_repository.MessageRepository
	loggerWrapper     *logger_wrapper.LoggerManager
}

type BodyStruct struct {
	Chat string `json:"chat" example:"5511999999999@s.whatsapp.net"`
}

// EphemeralStruct is the body of POST /chat/ephemeral.
type EphemeralStruct struct {
	Chat string `json:"chat" example:"5511999999999@s.whatsapp.net"`
	// Expiration is the disappearing-messages timer in SECONDS (0 disables it).
	// Official clients use 0, 86400 (24h), 604800 (7d) or 7776000 (90d).
	Expiration int64 `json:"expiration" example:"86400"`
}

// SetEphemeralExpiration sets the disappearing-messages timer for a chat and
// remembers it, so subsequent outgoing messages carry ContextInfo.Expiration
// and the recipient does not warn that the message will not disappear.
func (c *chatService) SetEphemeralExpiration(data *EphemeralStruct, instance *instance_model.Instance) error {
	if data.Expiration < 0 {
		return errors.New("expiration must be >= 0 seconds")
	}

	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	chat, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Invalid chat for ephemeral setting: %s", instance.Id, data.Chat)
		return errors.New("invalid chat")
	}
	chat = utils.CanonicalJID(chat)

	if err := client.SetDisappearingTimer(context.Background(), chat, time.Duration(data.Expiration)*time.Second, time.Now()); err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error setting disappearing timer: %v", instance.Id, err)
		return err
	}

	// Remember it locally too: the timer-change notification is not echoed back
	// to the sending device, so the cache would otherwise stay empty.
	whatsmeow_service.SetCachedChatEphemeral(instance.Id, chat, uint32(data.Expiration))
	c.loggerWrapper.GetLogger(instance.Id).LogInfo("[%s] Disappearing timer set to %ds for %s", instance.Id, data.Expiration, chat.String())
	return nil
}

// HistorySyncRequestStruct asks the phone to resend history around a message.
// `messageInfo` is the original shape. `chat` + `timestamp` (Unix milliseconds)
// is the simpler timestamp-only form for a group or direct chat.
type HistorySyncRequestStruct struct {
	MessageInfo *types.MessageInfo `json:"messageInfo,omitempty"`
	Chat        string             `json:"chat,omitempty" example:"123456789@g.us"`
	Timestamp   int64              `json:"timestamp,omitempty" example:"1763000000000"`
	Count       int                `json:"count" example:"50"`
	// Temporary probe knobs for reverse-history semantics.
	Reverse             bool    `json:"reverse,omitempty"`
	ReverseFromMe       bool    `json:"reverseFromMe,omitempty"`
	ReverseTimestampSec *int64  `json:"reverseTimestampSec,omitempty"`
	ReverseOldestMsgID  *string `json:"reverseOldestMsgID,omitempty"`
}

type LidMappingStruct struct {
	Lids []string `json:"lids,omitempty" example:"1234567890@lid"`
	Pns  []string `json:"pns,omitempty" example:"5511999999999"`
}

type LidMappingResult struct {
	// Keys are the exact values the caller sent; null means no mapping.
	Lids map[string]*string `json:"lids"`
	Pns  map[string]*string `json:"pns"`
}

const (
	defaultHistorySyncCount = 50
	maxHistorySyncCount     = 100
	lidMappingMaxEntries    = 200
)

var (
	// ErrInvalidHistorySync is a malformed request (missing chat or count).
	ErrInvalidHistorySync = errors.New("invalid history sync request")
	// ErrHistorySyncNotMember means the instance cannot ask for that group's
	// history because its account is not a participant.
	ErrHistorySyncNotMember = errors.New("the authenticated instance is not a participant of this group")
)

func historySyncCount(count int) int {
	if count <= 0 {
		return defaultHistorySyncCount
	}
	if count > maxHistorySyncCount {
		return maxHistorySyncCount
	}
	return count
}

func (c *chatService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(context.Background(), c.clientPointer, c.whatsmeowService, c.loggerWrapper, instanceId, nil)
}

func (c *chatService) ChatPin(data *BodyStruct, instance *instance_model.Instance) (string, error) {
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	err = client.SendAppState(context.Background(), appstate.BuildPin(recipient, true))
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error pin chat: %v", instance.Id, err)
		return "", err
	}
	c.setChatState(instance.Id, recipient, message_model.ChatStatePatch{Pinned: proto.Bool(true)})

	return ts.String(), nil
}

func (c *chatService) ChatUnpin(data *BodyStruct, instance *instance_model.Instance) (string, error) {
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	err = client.SendAppState(context.Background(), appstate.BuildPin(recipient, false))
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error unpin chat: %v", instance.Id, err)
		return "", err
	}
	c.setChatState(instance.Id, recipient, message_model.ChatStatePatch{Pinned: proto.Bool(false)})

	return ts.String(), nil
}

func (c *chatService) ChatArchive(data *BodyStruct, instance *instance_model.Instance) (string, error) {
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	err = client.SendAppState(context.Background(), appstate.BuildArchive(recipient, true, time.Time{}, nil))
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error archive chat: %v", instance.Id, err)
		return "", err
	}
	c.setChatState(instance.Id, recipient, message_model.ChatStatePatch{Archived: proto.Bool(true)})

	return ts.String(), nil
}

func (c *chatService) ChatUnarchive(data *BodyStruct, instance *instance_model.Instance) (string, error) {
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	err = client.SendAppState(context.Background(), appstate.BuildArchive(recipient, false, time.Time{}, nil))
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error unarchive chat: %v", instance.Id, err)
		return "", err
	}
	c.setChatState(instance.Id, recipient, message_model.ChatStatePatch{Archived: proto.Bool(false)})

	return ts.String(), nil
}

// ChatMarkUnread shows the chat as unread on the account's devices. WhatsApp applies
// the change up to a message, so the newest stored one is sent when there is one.
func (c *chatService) ChatMarkUnread(data *BodyStruct, instance *instance_model.Instance) (string, error) {
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}
	// The JID is the app-state index, which has no "+". See utils.CanonicalJID.
	recipient = utils.CanonicalJID(recipient)

	lastTimestamp, lastKey := c.lastMessageOf(instance.Id, recipient)
	err = client.SendAppState(context.Background(), appstate.BuildMarkChatAsRead(recipient, false, lastTimestamp, lastKey))
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error marking chat unread: %v", instance.Id, err)
		return "", err
	}
	c.setChatState(instance.Id, recipient, message_model.ChatStatePatch{MarkedUnread: proto.Bool(true)})

	return time.Now().String(), nil
}

// lastMessageOf is the newest stored message of a chat, in app-state form. Without
// stored history it is empty, which WhatsApp accepts.
func (c *chatService) lastMessageOf(instanceId string, chat types.JID) (time.Time, *waCommon.MessageKey) {
	if c.messageRepository == nil {
		return time.Time{}, nil
	}
	rows, err := c.messageRepository.ListMessages(instanceId, chat.String(), "", 1)
	if err != nil || len(rows) == 0 {
		return time.Time{}, nil
	}
	at, err := time.Parse("2006-01-02 15:04:05", rows[0].Timestamp)
	if err != nil {
		return time.Time{}, nil
	}
	key := &waCommon.MessageKey{
		RemoteJID: proto.String(chat.String()),
		FromMe:    proto.Bool(rows[0].IsFromMe),
		ID:        proto.String(rows[0].MessageID),
	}
	if chat.Server == types.GroupServer && !rows[0].IsFromMe {
		key.Participant = proto.String(rows[0].SenderJid)
	}
	return at, key
}

func (c *chatService) ChatMute(data *BodyStruct, instance *instance_model.Instance) (string, error) {
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	err = client.SendAppState(context.Background(), appstate.BuildMute(recipient, true, 1*time.Hour))
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error mute chat: %v", instance.Id, err)
		return "", err
	}
	c.setChatState(instance.Id, recipient, message_model.ChatStatePatch{MutedUntil: proto.Int64(time.Now().Add(time.Hour).Unix())})

	return ts.String(), nil
}

func (c *chatService) ChatUnmute(data *BodyStruct, instance *instance_model.Instance) (string, error) {
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return "", err
	}

	var ts time.Time

	recipient, ok := utils.ParseJID(data.Chat)
	if !ok {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] Error validating message fields", instance.Id)
		return "", errors.New("invalid phone number")
	}

	err = client.SendAppState(context.Background(), appstate.BuildMute(recipient, false, 0*time.Hour))
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error unmute chat: %v", instance.Id, err)
		return "", err
	}
	c.setChatState(instance.Id, recipient, message_model.ChatStatePatch{MutedUntil: proto.Int64(0)})

	return ts.String(), nil
}

func (c *chatService) HistorySyncRequest(ctx context.Context, data *HistorySyncRequestStruct, instance *instance_model.Instance) (*whatsmeow.SendResponse, error) {
	if data == nil {
		return nil, ErrInvalidHistorySync
	}

	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	var messageInfo types.MessageInfo
	if data.MessageInfo != nil {
		messageInfo = *data.MessageInfo
		if messageInfo.Chat.IsEmpty() {
			return nil, ErrInvalidHistorySync
		}
	} else {
		if strings.TrimSpace(data.Chat) == "" {
			return nil, ErrInvalidHistorySync
		}
		chat, ok := utils.ParseJID(data.Chat)
		if !ok {
			return nil, ErrInvalidHistorySync
		}
		messageInfo.Chat = chat
	}

	messageInfo.IsGroup = messageInfo.Chat.Server == types.GroupServer
	if messageInfo.Timestamp.IsZero() {
		if data.Timestamp > 0 {
			messageInfo.Timestamp = time.UnixMilli(data.Timestamp)
		} else {
			messageInfo.Timestamp = time.Now()
		}
	}

	// Asking for history from a group the account is not in gets an empty
	// response at best and abuses the phone's history endpoint at worst.
	if messageInfo.IsGroup {
		info, err := client.GetGroupInfo(ctx, messageInfo.Chat.ToNonAD())
		if err != nil {
			c.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] history sync group lookup failed: %v", instance.Id, err)
			return nil, err
		}
		if !historySyncMember(client, info) {
			return nil, ErrHistorySyncNotMember
		}
	}

	histRequest := client.BuildHistorySyncRequest(&messageInfo, historySyncCount(data.Count))
	if data.Reverse {
		probe := &waE2E.PeerDataOperationRequestMessage_HistorySyncOnDemandRequest{
			ChatJID:          proto.String(messageInfo.Chat.String()),
			OldestMsgFromMe:  proto.Bool(data.ReverseFromMe),
			OnDemandMsgCount: proto.Int32(int32(historySyncCount(data.Count))),
		}
		if data.ReverseOldestMsgID != nil {
			probe.OldestMsgID = proto.String(*data.ReverseOldestMsgID)
		}
		if data.ReverseTimestampSec != nil {
			probe.OldestMsgTimestampMS = proto.Int64(*data.ReverseTimestampSec)
		}
		if raw, merr := proto.Marshal(probe); merr == nil {
			raw = protowire.AppendTag(raw, 8, protowire.VarintType)
			raw = protowire.AppendVarint(raw, 1)
			var parsed waE2E.PeerDataOperationRequestMessage_HistorySyncOnDemandRequest
			if uerr := proto.Unmarshal(raw, &parsed); uerr == nil {
				probe = &parsed
			}
		}
		histRequest = &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
			Type: waE2E.ProtocolMessage_PEER_DATA_OPERATION_REQUEST_MESSAGE.Enum(),
			PeerDataOperationRequestMessage: &waE2E.PeerDataOperationRequestMessage{
				PeerDataOperationRequestType: waE2E.PeerDataOperationRequestType_HISTORY_SYNC_ON_DEMAND.Enum(),
				HistorySyncOnDemandRequest:   probe,
			},
		}}
	}

	// On-demand history-sync requests must be sent to our OWN JID as a peer message, not to the
	// contact. SendPeerMessage does exactly that (getOwnID().ToNonAD() + Peer:true). Sending it to
	// messageInfo.Chat (the contact) fails with "no signal session established" and never returns
	// history. whatsmeow's BuildHistorySyncRequest doc: "The built message can be sent using
	// Client.SendPeerMessage." The target chat/cursor is already encoded inside histRequest.
	// Uses the caller's context so the request can be cancelled / time-bounded.
	res, err := client.SendPeerMessage(ctx, histRequest)
	if err != nil {
		c.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error history sync request: %v", instance.Id, err)
		return nil, err
	}

	return &res, nil
}

// LidMapping resolves LIDs to phone numbers and phone numbers to LIDs from the
// instance's own Signal mapping. Unknown or invalid entries are null.
func (c *chatService) LidMapping(ctx context.Context, data *LidMappingStruct, instance *instance_model.Instance) (*LidMappingResult, error) {
	if data == nil || len(data.Lids)+len(data.Pns) == 0 {
		return nil, ErrInvalidLidMapping
	}
	if len(data.Lids)+len(data.Pns) > lidMappingMaxEntries {
		return nil, fmt.Errorf("%w: at most %d entries", ErrInvalidLidMapping, lidMappingMaxEntries)
	}
	client, err := c.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}
	if client.Store.LIDs == nil {
		return nil, errors.New("lid store unavailable")
	}
	return resolveLidMapping(ctx, client.Store.LIDs, data)
}

// ErrInvalidLidMapping is a malformed or oversized mapping request.
var ErrInvalidLidMapping = errors.New("invalid lid mapping request")

func normalizeMappingJID(value, kind string) (types.JID, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return types.EmptyJID, false
	}
	if !strings.Contains(value, "@") {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, value)
		if digits == "" {
			return types.EmptyJID, false
		}
		server := types.DefaultUserServer
		if kind == "lid" {
			server = types.HiddenUserServer
		}
		value = digits + "@" + server
	}
	jid, ok := utils.ParseJID(value)
	if !ok {
		return types.EmptyJID, false
	}
	jid = jid.ToNonAD()
	if kind == "lid" && jid.Server != types.HiddenUserServer {
		return types.EmptyJID, false
	}
	if kind == "pn" && jid.Server != types.DefaultUserServer {
		return types.EmptyJID, false
	}
	return jid, true
}

func resolveLidMapping(ctx context.Context, lids interface {
	GetPNForLID(context.Context, types.JID) (types.JID, error)
	GetManyLIDsForPNs(context.Context, []types.JID) (map[types.JID]types.JID, error)
}, data *LidMappingStruct) (*LidMappingResult, error) {
	result := &LidMappingResult{Lids: map[string]*string{}, Pns: map[string]*string{}}

	uniqueLIDs := map[types.JID]struct{}{}
	for _, input := range data.Lids {
		jid, ok := normalizeMappingJID(input, "lid")
		value := (*string)(nil)
		if ok {
			uniqueLIDs[jid] = struct{}{}
			if pn, err := lids.GetPNForLID(ctx, jid); err == nil && !pn.IsEmpty() {
				s := pn.ToNonAD().String()
				value = &s
			}
		}
		result.Lids[input] = value
	}

	pnInputs := map[types.JID][]string{}
	for _, input := range data.Pns {
		jid, ok := normalizeMappingJID(input, "pn")
		if !ok {
			result.Pns[input] = nil
			continue
		}
		pnInputs[jid] = append(pnInputs[jid], input)
		result.Pns[input] = nil
	}
	if len(pnInputs) > 0 {
		pns := make([]types.JID, 0, len(pnInputs))
		for pn := range pnInputs {
			pns = append(pns, pn)
		}
		if mappings, err := lids.GetManyLIDsForPNs(ctx, pns); err == nil {
			for pn, lid := range mappings {
				s := lid.ToNonAD().String()
				for _, input := range pnInputs[pn] {
					result.Pns[input] = &s
				}
			}
		}
	}
	return result, nil
}

// historySyncMember reports whether our account appears in the group roster.
// The roster may carry the phone JID, the LID, or both for the same person.
func historySyncMember(client *whatsmeow.Client, info *types.GroupInfo) bool {
	if client == nil || info == nil || client.Store.ID == nil {
		return false
	}
	own := client.Store.ID
	for _, participant := range info.Participants {
		for _, jid := range []types.JID{participant.JID, participant.PhoneNumber, participant.LID} {
			if !jid.IsEmpty() && jid.User == own.User {
				return true
			}
		}
	}
	return false
}

func (c *chatService) setChatState(instanceId string, chat types.JID, patch message_model.ChatStatePatch) {
	if c.messageRepository == nil || patch.Empty() {
		return
	}
	canonical := utils.CanonicalJID(chat).ToNonAD().String()
	if err := c.messageRepository.SetChatState(instanceId, canonical, patch); err != nil {
		c.loggerWrapper.GetLogger(instanceId).LogWarn("[%s] Failed to store chat state for %s: %v", instanceId, canonical, err)
	}
}

func NewChatService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	messageRepository message_repository.MessageRepository,
	loggerWrapper *logger_wrapper.LoggerManager,
) ChatService {
	return &chatService{
		clientPointer:     clientPointer,
		whatsmeowService:  whatsmeowService,
		messageRepository: messageRepository,
		loggerWrapper:     loggerWrapper,
	}
}
