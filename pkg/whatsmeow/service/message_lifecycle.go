package whatsmeow_service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waHistorySync"
	"github.com/polymorfa/hypermeow/proto/waWeb"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"

	applog "github.com/wamux-dev/wamux/pkg/applog"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
	message_content "github.com/wamux-dev/wamux/pkg/message/content"
	message_model "github.com/wamux-dev/wamux/pkg/message/model"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
	"github.com/wamux-dev/wamux/pkg/utils"
)

// seenMessageTTL is how long a message id is remembered. The Signal ratchet already
// refuses a replayed ciphertext, so this only guards what reaches us as a new
// delivery of a message handled moments ago.
const seenMessageTTL = time.Hour

// firstDelivery reports whether this is the first time the message was seen, so a
// repeat fires no webhook or chatbot. The key uses the canonical chat, because the
// same message can be addressed by LID or by phone number.
func (mycli *MyClient) firstDelivery(evt *events.Message) bool {
	if mycli.processedMessages == nil {
		return true
	}
	// Sender-key-distribution-only previews must not consume the dedupe
	// slot: on hypermeow a group stanza first dispatches the SKDM as a
	// Message (key not yet installed for the skmsg sibling), then retries
	// and dispatches the real content under the same id. Recording the
	// preview would drop the real message as a "repeat" — this lost every
	// inbound group message peer-to-peer (found live; phones received
	// them, history did not). The ignore-type return in processEvent
	// drops previews before webhook/persist regardless.
	if utils.GetMessageType(evt.Message) == "ignore" {
		return true
	}
	chat := CanonicalChatJID(context.Background(), mycli.WAClient, evt.Info.Chat)
	key := fmt.Sprintf("%s_%s_%t_%s", mycli.userID, evt.Info.ID, evt.Info.IsFromMe, chat)
	return mycli.processedMessages.Add(key, true, seenMessageTTL) == nil
}

// mediaAuthor names who wrote a message, for its object-store key: the same
// message always gives the same value, whichever address form it arrived with,
// and another sender reusing the id gives a different one. The account's own
// messages are keyed by chat alone: a peer cannot send one as from-me.
func (mycli *MyClient) mediaAuthor(evt *events.Message) string {
	ctx := context.Background()
	chat := CanonicalChatJID(ctx, mycli.WAClient, evt.Info.Chat).String()
	if evt.Info.IsFromMe {
		return chat + "|me"
	}
	return chat + "|" + CanonicalChatJID(ctx, mycli.WAClient, evt.Info.Sender).String()
}

// tombstoneRevoked applies a revoke to the stored original. revoke is the row of the
// revoke itself, which supplies the fields when the original was never stored.
func (mycli *MyClient) tombstoneRevoked(revoke message_model.Message, targetID string, evt *events.Message) {
	chats := []string{revoke.ChatJid}
	if raw := evt.Info.Chat.ToNonAD().String(); raw != revoke.ChatJid {
		chats = append(chats, raw)
	}
	if chat, err := types.ParseJID(revoke.ChatJid); err == nil {
		if alt, ok := AlternateChatJID(context.Background(), mycli.WAClient, chat); ok {
			chats = append(chats, alt.String())
		}
	}

	row := revoke
	row.MessageID = targetID
	row.TextContent, row.QuotedMessageID = "", ""
	applied, err := mycli.messageRepository.MarkMessageDeleted(row, chats, !evt.Info.IsGroup)
	if err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogError("[%s] Failed to mark %s as deleted: %v", mycli.userID, targetID, err)
		return
	}
	if !applied {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Ignored a revoke of %s from outside its chat", mycli.userID, targetID)
		return
	}
	if err := localmedia.Remove(mycli.userID, targetID); err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to remove the media of %s: %v", mycli.userID, targetID, err)
	}
}

// setChatState writes one partial WhatsApp app-state update for a chat.
func (mycli *MyClient) setChatState(jid types.JID, patch message_model.ChatStatePatch) {
	if mycli.messageRepository == nil || jid.IsEmpty() || patch.Empty() {
		return
	}
	chat := CanonicalChatJID(context.Background(), mycli.WAClient, jid).ToNonAD().String()
	if err := mycli.messageRepository.SetChatState(mycli.userID, chat, patch); err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to store chat state for %s: %v", mycli.userID, chat, err)
	}
}

// rejectInboundEdit returns a non-empty reason when an inbound MESSAGE_EDIT
// must not change the stored target. The lookup is by the outer chat and the
// edit's fromMe, matching how WhatsApp resolves the protocol key.
func (mycli *MyClient) rejectInboundEdit(evt *events.Message, targetID string, chat, sender types.JID) string {
	if mycli.messageRepository == nil {
		return ""
	}
	original, err := mycli.messageRepository.GetMessageByIDForInstance(mycli.userID, targetID)
	if err != nil {
		return "lookup_failed"
	}
	if original == nil {
		return "original_not_found"
	}
	if original.MessageType == message_model.TypeDeleted {
		return "original_deleted"
	}
	if original.IsFromMe != evt.Info.IsFromMe {
		return "author_mismatch"
	}
	if !evt.Info.IsFromMe && original.SenderJid != sender.ToNonAD().String() {
		return "author_mismatch"
	}
	if original.ChatJid != chat.String() && original.ChatJid != evt.Info.Chat.ToNonAD().String() {
		return "chat_mismatch"
	}
	return ""
}

const (
	defaultEditOriginalWait = 30 * time.Second
	defaultEditOriginalPoll = 250 * time.Millisecond
)

// editOriginalDelays resolves the deferred edit re-check bounds: the
// per-client overrides when set (tests), else the defaults. Resolved once
// at schedule time, so the timer chain captures plain values.
func (mycli *MyClient) editOriginalDelays() (wait, poll time.Duration) {
	wait, poll = mycli.editOriginalWait, mycli.editOriginalPoll
	if wait <= 0 {
		wait = defaultEditOriginalWait
	}
	if poll <= 0 {
		poll = defaultEditOriginalPoll
	}
	return wait, poll
}

// persistEditWhenOriginalLands re-checks an edit whose original is not stored
// yet — the original may still be downloading its media on another event
// goroutine, which is exactly the window a sender who edits right after
// sending hits. The edit row is persisted only once the original verifies
// under the same rules as an immediate edit; if it never lands, or lands as
// someone else's message, the edit is dropped, as before.
func (mycli *MyClient) persistEditWhenOriginalLands(row message_model.Message, evt *events.Message, targetID string, chat, sender types.JID) {
	if mycli.messageRepository == nil {
		return
	}
	evtCopy := *evt // the dispatched event may be mutated by later steps
	wait, poll := mycli.editOriginalDelays()
	deadline := time.Now().Add(wait)
	// A timer chain, not a pool job: sleeping between checks must not hold a
	// bounded-pool worker for the whole wait.
	var check func()
	check = func() {
		switch reason := mycli.rejectInboundEdit(&evtCopy, targetID, chat, sender); reason {
		case "":
			mycli.persistMessageAsync(row)
		case "original_not_found":
			if time.Now().After(deadline) {
				mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn(
					"[%s] Dropped edit of %s: original never stored", mycli.userID, targetID)
				return
			}
			time.AfterFunc(poll, check)
		}
	}
	time.AfterFunc(poll, check)
}

// presenceSubscribeForms returns the addressing forms to subscribe for a
// peer: the canonical chat JID, its alternate (LID/phone) form when known,
// and the peer JID as addressed on the wire, deduplicated.
func presenceSubscribeForms(client *whatsmeow.Client, peer types.JID) []types.JID {
	ctx := context.Background()
	canonical := CanonicalChatJID(ctx, client, peer)
	forms := []types.JID{canonical}
	if alt, ok := AlternateChatJID(ctx, client, canonical); ok {
		forms = append(forms, alt)
	}
	if raw := peer.ToNonAD(); raw != canonical {
		forms = append(forms, raw)
	}
	seen := make(map[string]bool, len(forms))
	out := forms[:0]
	for _, f := range forms {
		if s := f.String(); !seen[s] {
			seen[s] = true
			out = append(out, f)
		}
	}
	return out
}

// subscribePresenceToPeer subscribes this client to a peer's presence (or,
// for a group JID, to the group's member chatstate) so the server
// delivers their Presence/ChatPresence updates to us. WhatsApp
// only routes presence/chatstate between mutually subscribed devices
// (verified live: without the receiver-side subscription, a peer's
// composing never arrived even with LID addressing and an available
// receiver). Once per peer per session; failures clear the marker so the
// next message from the peer retries.
func (mycli *MyClient) subscribePresenceToPeer(peer types.JID) {
	// Broadcasts and newsletters have no presence surface to subscribe to;
	// groups do (the group JID itself — see subscribePresenceToPeer).
	if mycli.WAClient == nil || peer.IsEmpty() ||
		peer.Server == types.BroadcastServer || peer.Server == types.NewsletterServer {
		return
	}
	key := CanonicalChatJID(context.Background(), mycli.WAClient, peer).String()
	// Fire-and-forget on a pool goroutine: never let a provider panic on a
	// half-initialized client take the process down, and retry next message.
	defer func() {
		if r := recover(); r != nil {
			mycli.presenceSubscribed.Delete(key)
			mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Auto-subscribe presence to %s panicked (non-fatal): %v", mycli.userID, peer, r)
		}
	}()
	if !mycli.WAClient.IsConnected() {
		return
	}
	if _, loaded := mycli.presenceSubscribed.LoadOrStore(key, struct{}{}); loaded {
		return
	}
	// Mirror SubscribePresence: the server only registers the subscription
	// while we are marked available, so announce availability first and
	// restore the configured presence afterwards (verified live: without
	// the available stanza the subscribe silently did not take effect).
	if err := mycli.WAClient.SendPresence(context.Background(), types.PresenceAvailable); err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] SendPresence(available) before auto-subscribe failed (non-fatal): %v", mycli.userID, err)
	}
	defer func() {
		state := types.PresenceUnavailable
		if mycli.Instance != nil && mycli.Instance.AlwaysOnline {
			state = types.PresenceAvailable
		}
		if err := mycli.WAClient.SendPresence(context.Background(), state); err != nil {
			mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to restore presence after auto-subscribe (non-fatal): %v", mycli.userID, err)
		}
	}()
	ok := false
	for _, form := range presenceSubscribeForms(mycli.WAClient, peer) {
		if err := mycli.WAClient.SubscribePresence(context.Background(), form); err != nil {
			mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Auto-subscribe presence to %s failed (non-fatal): %v", mycli.userID, form, err)
			continue
		}
		ok = true
	}
	if !ok {
		mycli.presenceSubscribed.Delete(key)
		return
	}
	mycli.loggerWrapper.GetLogger(mycli.userID).LogInfo("[%s] Auto-subscribed to presence of %s", mycli.userID, key)
}

// ForgetSentMessage drops a revoked message from whatsmeow's retry cache. Otherwise a
// recipient's retry receipt would be answered by sending the deleted content again.
// With nothing cached the receipt is not answered, which is what a revoke wants.
func ForgetSentMessage(client *whatsmeow.Client, id types.MessageID, chats ...types.JID) {
	if client == nil {
		return
	}
	ctx := context.Background()
	for _, chat := range chats {
		// An entry with no message reads as a cache miss.
		_ = client.DangerousInternals().AddRecentMessage(ctx, chat, id, nil, nil)
		if alt, ok := AlternateChatJID(ctx, client, chat); ok {
			_ = client.DangerousInternals().AddRecentMessage(ctx, alt, id, nil, nil)
		}
	}
}

// storeHistorySync writes the messages of a history batch to the history. Media is
// not fetched: the row keeps the name, size and preview, as WhatsApp sent them.
// It returns the insert report and skip stats so the caller can surface
// progress fields on the HistorySync event (additive alongside the raw data).
func (mycli *MyClient) storeHistorySync(data *waHistorySync.HistorySync) (message_repository.HistoryInsertReport, historySkipStats) {
	mycli.storeHistoryChatStates(data)
	rows, skipped := mycli.historyRows(data)
	if len(rows) == 0 {
		report := message_repository.HistoryInsertReport{}
		mycli.logHistoryBatch(data, skipped, report)
		return report, skipped
	}
	report, err := mycli.messageRepository.InsertHistoryMessages(rows)
	if err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogError("[%s] Failed to store history sync: %v", mycli.userID, err)
		mycli.logHistoryBatch(data, skipped, report)
		return report, skipped
	}
	if attached, aerr := mycli.messageRepository.AttachHistoryMediaRefs(rows); aerr != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to attach history media references: %v", mycli.userID, aerr)
	} else if attached > 0 {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogInfo("[%s] Attached media reference to %d existing history row(s)", mycli.userID, attached)
	}
	mycli.logHistoryBatch(data, skipped, report)
	mycli.markHistoryRead(rows)
	return report, skipped
}

// logHistoryBatch emits counts only: never message content or JIDs. It is the one
// line an operator needs to see how far an import got and why rows were skipped.
func (mycli *MyClient) logHistoryBatch(data *waHistorySync.HistorySync, skipped historySkipStats, report message_repository.HistoryInsertReport) {
	progress := data.GetProgress()
	mycli.loggerWrapper.GetLogger(mycli.userID).LogInfo(
		"[%s] history batch: type=%s chunk=%d progress=%d is_latest=%t conversations=%d msgs=%d inserted=%d skipped_existing=%d duplicates=%d failed=%d skipped_no_content=%d skipped_parse=%d skipped_old=%d skipped_album=%d skipped_invalid_chat=%d",
		mycli.userID,
		data.GetSyncType().String(),
		data.GetChunkOrder(),
		progress,
		progress >= 100,
		len(data.GetConversations()),
		report.Total,
		report.Inserted,
		report.SkippedExisting,
		report.Duplicates,
		report.Failed,
		skipped.NoContent,
		skipped.Parse,
		skipped.Old,
		skipped.Album,
		skipped.InvalidChat,
	)
}

// storeHistoryChatStates imports archived/pinned/muted/marked-unread state that
// arrives with a history batch. Each conversation is a partial update: only the
// fields WhatsApp included are written.
func (mycli *MyClient) storeHistoryChatStates(data *waHistorySync.HistorySync) {
	if mycli.messageRepository == nil {
		return
	}
	ctx := context.Background()
	for _, conv := range data.GetConversations() {
		raw, err := types.ParseJID(conv.GetID())
		if err != nil || raw == types.StatusBroadcastJID {
			continue
		}
		patch := message_model.ChatStatePatch{}
		if conv.Archived != nil {
			patch.Archived = proto.Bool(conv.GetArchived())
		}
		if conv.Pinned != nil {
			patch.Pinned = proto.Bool(conv.GetPinned() != 0)
		}
		if conv.MuteEndTime != nil {
			until := int64(conv.GetMuteEndTime())
			if conv.GetMuteEndTime() == 0 {
				until = 0
			} else if until < 0 {
				until = -1
			}
			patch.MutedUntil = proto.Int64(until)
		}
		if conv.MarkedAsUnread != nil {
			patch.MarkedUnread = proto.Bool(conv.GetMarkedAsUnread())
		}
		if patch.Empty() {
			continue
		}
		chat := CanonicalChatJID(ctx, mycli.WAClient, raw).ToNonAD().String()
		if err := mycli.messageRepository.SetChatState(mycli.userID, chat, patch); err != nil {
			mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to store history chat state for %s: %v", mycli.userID, chat, err)
		}
	}
}

// markHistoryRead keeps recovered messages from showing as unread: the phone already
// had them, and a new install would otherwise start with every old message unread.
func (mycli *MyClient) markHistoryRead(rows []message_model.Message) {
	newest := make(map[string]string)
	for _, row := range rows {
		if row.Timestamp > newest[row.ChatJid] {
			newest[row.ChatJid] = row.Timestamp
		}
	}
	for chat, at := range newest {
		if err := mycli.messageRepository.MarkChatsRead(mycli.userID, []string{chat}, at); err != nil {
			mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to mark recovered history as read: %v", mycli.userID, err)
		}
	}
}

// chatReadElsewhere follows a chat read on the phone, so the manager's badge clears.
func (mycli *MyClient) chatReadElsewhere(evt *events.MarkChatAsRead) {
	if !evt.Action.GetRead() || evt.FromFullSync || !mycli.config.DatabaseSaveMessages {
		return
	}
	ctx := context.Background()
	chat := CanonicalChatJID(ctx, mycli.WAClient, evt.JID)
	chats := []string{chat.String()}
	if alt, ok := AlternateChatJID(ctx, mycli.WAClient, chat); ok {
		chats = append(chats, alt.String())
	}
	at := evt.Timestamp.Format("2006-01-02 15:04:05")
	if err := mycli.messageRepository.MarkChatsRead(mycli.userID, chats, at); err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to mark a chat as read: %v", mycli.userID, err)
	}
}

// receiptFromSelf reports whether a receipt was generated by this account on
// another device. WhatsApp mirrors a phone read to companions as a plain
// "read" receipt — "read-self" is only sent when the reader has read receipts
// off — with the sender set to our own JID. Grouped group receipts do not
// recompute IsFromMe per participant, so the sender is also compared against
// our own ids.
func (mycli *MyClient) receiptFromSelf(evt *events.Receipt) bool {
	if evt.IsFromMe {
		return true
	}
	if mycli.WAClient == nil || mycli.WAClient.Store == nil {
		return false
	}
	sender := evt.Sender.ToNonAD().User
	if sender == "" {
		return false
	}
	if id := mycli.WAClient.Store.ID; id != nil && id.User == sender {
		return true
	}
	lid := mycli.WAClient.Store.LID
	return !lid.IsEmpty() && lid.User == sender
}

// chatReadBySelf follows a chat read on another linked device (the phone), so
// the manager's badge clears without opening the chat here. The app-state
// MarkChatAsRead path covers the same action when it arrives, but in practice
// companions get the receipt, not the patch. MarkChatsRead only moves the
// position forward, so a repeated receipt is a no-op write.
func (mycli *MyClient) chatReadBySelf(evt *events.Receipt) {
	if !mycli.config.DatabaseSaveMessages || mycli.messageRepository == nil || evt.Chat.IsEmpty() {
		return
	}
	ctx := context.Background()
	chat := CanonicalChatJID(ctx, mycli.WAClient, evt.Chat)
	chats := []string{chat.String()}
	if alt, ok := AlternateChatJID(ctx, mycli.WAClient, chat); ok {
		chats = append(chats, alt.String())
	}
	at := evt.Timestamp.Format("2006-01-02 15:04:05")
	if err := mycli.messageRepository.MarkChatsRead(mycli.userID, chats, at); err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to mark a chat as read on another device: %v", mycli.userID, err)
	}
	mycli.setChatState(evt.Chat, message_model.ChatStatePatch{MarkedUnread: proto.Bool(false)})
}

type historySkipStats struct {
	NoContent   int
	Parse       int
	Old         int
	Album       int
	InvalidChat int
}

func (mycli *MyClient) historyRows(data *waHistorySync.HistorySync) ([]message_model.Message, historySkipStats) {
	ctx := context.Background()
	oldest := mycli.historyCutoff()
	var rows []message_model.Message
	var skipped historySkipStats
	for _, conversation := range data.GetConversations() {
		rawChat, err := types.ParseJID(conversation.GetID())
		if err != nil || rawChat == types.StatusBroadcastJID {
			// Status posts expire in a day, so they are not history. A JID that
			// cannot be parsed is malformed input; count both as invalid chats.
			skipped.InvalidChat++
			continue
		}
		chat := CanonicalChatJID(ctx, mycli.WAClient, rawChat)
		for _, item := range conversation.GetMessages() {
			web := item.GetMessage()
			if web.GetMessage() == nil {
				skipped.NoContent++ // System notices and already revoked messages have no content.
				continue
			}
			evt, err := mycli.WAClient.ParseWebMessage(rawChat, web)
			if err != nil {
				skipped.Parse++
				continue
			}
			kind := utils.GetMessageType(evt.Message)
			// Album containers are metadata; their items are separate rows.
			switch {
			case kind == "album":
				skipped.Album++
				continue
			case kind == "ignore" || kind == "revoke" || kind == "edit" || kind == "unknown":
				skipped.NoContent++
				continue
			case evt.Info.Timestamp.Before(oldest):
				skipped.Old++
				continue
			}
			rows = append(rows, historyRow(ctx, mycli, chat, evt, web))
		}
	}
	return rows, skipped
}

// historyCutoff is the oldest message worth storing: the retention job would delete
// anything older on its next run. Zero means messages are kept forever.
func (mycli *MyClient) recordHistorySyncResults(data *waHistorySync.HistorySync) {
	if data == nil {
		return
	}
	ctx := context.Background()
	now := time.Now()
	mycli.historySyncMu.Lock()
	defer mycli.historySyncMu.Unlock()
	if mycli.historySyncSeen == nil {
		mycli.historySyncSeen = make(map[string]historySyncResult)
	}
	for _, conv := range data.GetConversations() {
		raw, err := types.ParseJID(conv.GetID())
		if err != nil {
			continue
		}
		chat := CanonicalChatJID(ctx, mycli.WAClient, raw).ToNonAD().String()
		mycli.historySyncSeen[chat] = historySyncResult{
			at:       now,
			messages: len(conv.GetMessages()),
		}
	}
}

func (mycli *MyClient) lastHistorySyncForChat(chatJids ...string) (time.Time, int) {
	mycli.historySyncMu.Lock()
	defer mycli.historySyncMu.Unlock()
	var latest time.Time
	messages := 0
	for _, chat := range chatJids {
		if result, ok := mycli.historySyncSeen[chat]; ok && result.at.After(latest) {
			latest = result.at
			messages = result.messages
		}
	}
	return latest, messages
}

func (mycli *MyClient) historyCutoff() time.Time {
	if mycli.config.MessageRetentionDays <= 0 {
		return time.Time{}
	}
	return time.Now().AddDate(0, 0, -mycli.config.MessageRetentionDays)
}

func historyMediaType(kind string) bool {
	switch kind {
	case "image", "video", "audio", "document", "sticker":
		return true
	}
	return false
}

func historyRow(ctx context.Context, mycli *MyClient, chat types.JID, evt *events.Message, web *waWeb.WebMessageInfo) message_model.Message {
	preview := message_content.Thumbnail(evt.Message)
	summary := message_content.Summarize(evt.Message)
	ref := message_content.MediaRefJSON(evt.Message)
	if ref == nil && historyMediaType(summary.Type) {
		// WhatsApp sometimes omits directPath/mediaKey from history-synced
		// media (notably own images). Store an explicit marker so recovery can
		// report it as unavailable instead of waiting forever.
		ref = message_content.MediaRefUnavailableJSON()
	}
	sender := CanonicalChatJID(ctx, mycli.WAClient, evt.Info.Sender)
	return message_model.Message{
		MessageID:       evt.Info.ID,
		InstanceId:      mycli.userID,
		Timestamp:       evt.Info.Timestamp.Format("2006-01-02 15:04:05"),
		Status:          historyStatus(web),
		Source:          chat.User,
		ChatJid:         chat.String(),
		SenderJid:       sender.String(),
		MessageType:     summary.Type,
		TextContent:     summary.Text,
		QuotedMessageID: summary.QuotedID,
		IsFromMe:        evt.Info.IsFromMe,
		MediaRef:        ref,
		FileName:        summary.FileName,
		FileSize:        summary.FileSize,
		IsForwarded:     summary.Forwarded,
		PageCount:       summary.PageCount,
		FileThumbnail:   preview,
		AlbumID:         summary.AlbumID,
		AlbumIndex:      summary.AlbumIndex,
	}
}

func historyStatus(web *waWeb.WebMessageInfo) string {
	if !web.GetKey().GetFromMe() {
		return "Received"
	}
	switch web.GetStatus() {
	case waWeb.WebMessageInfo_PLAYED:
		return "Played"
	case waWeb.WebMessageInfo_READ:
		return "Read"
	case waWeb.WebMessageInfo_DELIVERY_ACK:
		return "Delivered"
	}
	return "Sent"
}

// appStateName is the kind of an app-state change. The rest of the index names the
// chat or contact it applies to, which does not belong in a log.
func appStateName(evt *events.AppState) string {
	if len(evt.Index) == 0 {
		return "unknown"
	}
	return evt.Index[0]
}

// addInstanceIdentity attaches the instance identity to an event payload. The
// token is optional: WEBHOOK_INCLUDE_TOKEN=false omits it from every sink
// (webhook, RabbitMQ, NATS, WebSocket), while the non-secret id and name stay so
// consumers can still route the event.
func (mycli *MyClient) addInstanceIdentity(postMap map[string]interface{}) {
	if mycli.config == nil || mycli.config.WebhookIncludeToken {
		postMap["instanceToken"] = mycli.token
	}
	postMap["instanceId"] = mycli.userID
	postMap["instanceName"] = mycli.Instance.Name
}

// attachReceiptDirections adds data.MessageFromMe (keyed by message ID) to a
// Receipt payload when the stored original message tells us its direction.
// Consumers can then route delivered/read updates without an extra lookup;
// ids with no known direction are omitted so they can still fall back.
func (mycli *MyClient) attachReceiptDirections(postMap map[string]interface{}, ids []string) {
	directions := mycli.receiptMessageDirections(ids)
	if len(directions) == 0 {
		return
	}
	if !mycli.normalizeEventData(postMap) {
		return
	}
	data, ok := postMap["data"].(map[string]interface{})
	if !ok {
		return
	}
	data["MessageFromMe"] = directions
	postMap["data"] = data
}

func (mycli *MyClient) receiptMessageDirections(ids []string) map[string]bool {
	if mycli.config == nil || !mycli.config.DatabaseSaveMessages || mycli.messageRepository == nil {
		return nil
	}
	directions := make(map[string]bool)
	for _, id := range ids {
		if id == "" {
			continue
		}
		row, err := mycli.messageRepository.GetMessageByIDForInstance(mycli.userID, id)
		if err != nil {
			mycli.loggerWrapper.GetLogger(mycli.userID).LogWarn("[%s] Failed to look up message direction for receipt: %v", mycli.userID, err)
			continue
		}
		if row == nil {
			continue
		}
		// A receipt-only placeholder row can land before its original message.
		// It has no direction yet; omit it instead of reporting inbound.
		if !row.IsFromMe && row.MessageType == "" && row.ChatJid == "" {
			continue
		}
		directions[id] = row.IsFromMe
	}
	if len(directions) == 0 {
		return nil
	}
	return directions
}

// normalizeEventData turns postMap["data"], a typed whatsmeow event, into the plain map
// handlers add fields to. It reports whether the event can still be delivered.
func (mycli *MyClient) normalizeEventData(postMap map[string]interface{}) bool {
	if postMap["data"] == nil {
		postMap["data"] = make(map[string]interface{})
		return true
	}
	encoded, err := json.Marshal(postMap["data"])
	if err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogError("[%s] Failed to marshal postMap['data']: %v", mycli.userID, err)
		return false
	}
	var data map[string]interface{}
	if err := json.Unmarshal(encoded, &data); err != nil {
		mycli.loggerWrapper.GetLogger(mycli.userID).LogError("[%s] Failed to unmarshal postMap['data'] to map[string]interface{}: %v", mycli.userID, err)
		return false
	}
	postMap["data"] = data
	return true
}

// persistRetryDelays are the waits between attempts. The message was already acked, so
// WhatsApp will not deliver it again: this write is the only chance to store it, and
// a database restart or failover should not cost messages.
var persistRetryDelays = []time.Duration{200 * time.Millisecond, time.Second}

func insertWithRetry(insert func() error) error {
	return retryInsert(insert, persistRetryDelays)
}

func retryInsert(insert func() error, delays []time.Duration) error {
	err := insert()
	for _, delay := range delays {
		if err == nil {
			return nil
		}
		time.Sleep(delay)
		err = insert()
	}
	return err
}

// SharedAlternateChatJID is AlternateChatJID without a client. The LID map is shared by
// every instance, so an offline instance's history can still be read as one chat.
func (w *whatsmeowService) SharedAlternateChatJID(ctx context.Context, jid types.JID) (types.JID, bool) {
	container, err := w.getSharedSQLStoreContainer()
	if err != nil || container == nil || container.LIDMap == nil {
		return types.JID{}, false
	}
	var alt types.JID
	switch jid.Server {
	case types.HiddenUserServer:
		alt, err = container.LIDMap.GetPNForLID(ctx, jid)
	case types.DefaultUserServer:
		alt, err = container.LIDMap.GetLIDForPN(ctx, jid)
	default:
		return types.JID{}, false
	}
	if err != nil || alt.IsEmpty() {
		return types.JID{}, false
	}
	return alt.ToNonAD(), true
}

// BackfillLIDMessages rewrites rows stored under a LID whose phone number was unknown
// then and is known now, so the conversation is one chat for good. Runs at boot.
func (w *whatsmeowService) BackfillLIDMessages() {
	if w.messageRepository == nil {
		return
	}
	ctx := context.Background()
	rewritten, err := backfillLIDMessages(w.messageRepository, func(lid types.JID) (types.JID, bool) {
		return w.SharedAlternateChatJID(ctx, lid)
	})
	if err != nil {
		applog.Logger.LogWarn("[LID backfill] stopped: %v", err)
	}
	if rewritten > 0 {
		applog.Logger.LogInfo("[LID backfill] moved %d rows to their phone number", rewritten)
	}
}

func backfillLIDMessages(repo message_repository.MessageRepository, phoneOf func(types.JID) (types.JID, bool)) (int64, error) {
	jids, err := repo.LIDJids()
	if err != nil {
		return 0, err
	}
	var rewritten int64
	for _, raw := range jids {
		lid, err := types.ParseJID(raw)
		if err != nil {
			continue
		}
		phone, ok := phoneOf(lid.ToNonAD())
		if !ok {
			continue
		}
		count, err := repo.RewriteJid(raw, phone.String(), phone.User)
		if err != nil {
			return rewritten, err
		}
		rewritten += count
	}
	return rewritten, nil
}

// qrCodeLifetime is how long the code at index stays on screen.
func (mycli *MyClient) qrCodeLifetime(index int) time.Duration {
	switch {
	case mycli.qrLifetime > 0:
		return mycli.qrLifetime
	case index == 0:
		return qrFirstCodeLifetime
	}
	return qrNextCodeLifetime
}
