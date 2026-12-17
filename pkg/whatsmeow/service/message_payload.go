package whatsmeow_service

import (
	"encoding/json"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// The Message webhook's "data" used to be built by encoding the whatsmeow event to
// JSON, decoding it into a map[string]any, adding fields and encoding it again.
// That round trip was most of the CPU and allocations an inbound message costs,
// and it rounded every integer above 2^53 through float64.
//
// messagePayload produces the same JSON object in one encoding pass. It embeds
// the event, so its fields are promoted as they were, and declares the fields
// processEvent adds or rewrites beside it: a field at depth 0 hides the promoted
// one with the same JSON name. Webhook payloads are a contract, so
// message_payload_test.go checks this against the map path field by field.

type messageEvent = events.Message

type messagePayload struct {
	messageEvent

	Info    messageInfoPayload `json:"Info"`
	Message *messageBody       `json:"Message"`
	// IsEdit is true for an unwrapped EditedMessage and for a protocol edit.
	IsEdit bool `json:"IsEdit"`
	// RawMessage hides the event's own field. A "-" tag would not: an ignored
	// field does not shadow a promoted one, a nil omitempty field does.
	RawMessage *struct{} `json:"RawMessage,omitempty"`

	IsRevoke    bool   `json:"IsRevoke,omitempty"`
	MessageType string `json:"messageType,omitempty"`
	// ViewOnce is true when the message was unwrapped from ViewOnceMessage /
	// ViewOnceMessageV2 / ViewOnceMessageV2Extension and is readable.
	ViewOnce bool `json:"viewOnce,omitempty"`
	// IsGroupStatus is true for a status posted to a group (delivered as a
	// normal group message).
	IsGroupStatus bool `json:"isGroupStatus,omitempty"`
	// The destination of a message sent from another of the account's devices,
	// in both spellings integrations already read.
	RecipientLower string `json:"recipient,omitempty"`
	RecipientUpper string `json:"Recipient,omitempty"`
	ChatLower      string `json:"chat,omitempty"`
	ChatUpper      string `json:"Chat,omitempty"`

	Quoted    *quotedPayload   `json:"quoted,omitempty"`
	IsQuoted  bool             `json:"isQuoted,omitempty"`
	Referral  json.RawMessage  `json:"referral,omitempty"`
	GroupData *types.GroupInfo `json:"groupData,omitempty"`
}

// messageInfoPayload adds IsNewsletterStatus back to the message info. whatsmeow
// replaced it with StanzaTag ("status" for a newsletter or status broadcast), and
// integrations already read the old field.
type messageInfoPayload struct {
	types.MessageInfo
	IsNewsletterStatus bool `json:"IsNewsletterStatus"`
}

// messageBody is the proto message with the media keys processEvent puts next to
// its fields.
type messageBody struct {
	*waE2E.Message
	Base64        string `json:"base64,omitempty"`
	Base64Omitted bool   `json:"base64Omitted,omitempty"`
	MediaURL      string `json:"mediaUrl,omitempty"`
	// A pointer, because the map path wrote "mimetype": "" for a document with
	// no declared type, and omitempty on a string would drop the key.
	Mimetype   *string `json:"mimetype,omitempty"`
	MediaError string  `json:"mediaError,omitempty"`
}

func (b *messageBody) setMimetype(mimetype string) { b.Mimetype = &mimetype }

type quotedPayload struct {
	StanzaID      string         `json:"stanzaID"`
	QuotedMessage *waE2E.Message `json:"quotedMessage"`
}

// newMessagePayload snapshots the event as the webhook sends it. The event is
// copied, but its proto message is shared, so later changes to the message show
// in the payload; processEvent makes none after this point.
func newMessagePayload(evt *events.Message) *messagePayload {
	p := &messagePayload{
		messageEvent: *evt,
		Info:         messageInfoPayload{MessageInfo: evt.Info, IsNewsletterStatus: evt.Info.IsNewsletterStatus},
		IsEdit:       evt.IsEdit,
		ViewOnce:     evt.IsViewOnce,
	}
	if evt.Message != nil {
		p.Message = &messageBody{Message: evt.Message}
	}
	return p
}

// viewOnceUnavailablePayload is sent when WhatsApp withholds a view-once
// message from this device. It is explicitly typed so consumers can show a
// placeholder without treating it as an empty/unknown message.
type viewOnceUnavailablePayload struct {
	Info                messageInfoPayload `json:"Info"`
	IsUnavailable       bool               `json:"IsUnavailable"`
	UnavailableType     string             `json:"UnavailableType"`
	MessageType         string             `json:"messageType"`
	ViewOnce            bool               `json:"viewOnce"`
	ViewOnceUnavailable bool               `json:"viewOnceUnavailable"`
}

func newViewOnceUnavailablePayload(evt *events.UndecryptableMessage) viewOnceUnavailablePayload {
	return viewOnceUnavailablePayload{
		Info:                messageInfoPayload{MessageInfo: evt.Info, IsNewsletterStatus: evt.Info.IsNewsletterStatus},
		IsUnavailable:       evt.IsUnavailable,
		UnavailableType:     string(evt.UnavailableType),
		MessageType:         "view_once_unavailable",
		ViewOnce:            true,
		ViewOnceUnavailable: true,
	}
}

// unwrapViewOnceMessage extracts the inner message from a view-once wrapper
// when the event has not already been unwrapped by whatsmeow.
func unwrapViewOnceMessage(msg *waE2E.Message) (inner *waE2E.Message, isV2, isV2Extension bool) {
	if msg == nil {
		return nil, false, false
	}
	if inner = msg.GetViewOnceMessage().GetMessage(); inner != nil {
		return inner, false, false
	}
	if inner = msg.GetViewOnceMessageV2().GetMessage(); inner != nil {
		return inner, true, false
	}
	if inner = msg.GetViewOnceMessageV2Extension().GetMessage(); inner != nil {
		return inner, true, true
	}
	return nil, false, false
}

// groupMemberTagChange reports whether msg is a group member tag change
// protocol message and returns its MemberLabel payload.
func groupMemberTagChange(msg *waE2E.Message) (*waE2E.MemberLabel, bool) {
	if msg == nil {
		return nil, false
	}
	pm := msg.GetProtocolMessage()
	if pm == nil || pm.GetType() != waE2E.ProtocolMessage_GROUP_MEMBER_LABEL_CHANGE {
		return nil, false
	}
	label := pm.GetMemberLabel()
	if label == nil {
		return nil, false
	}
	return label, true
}

// unwrapGroupStatusMessage detects statuses posted to a group. WhatsApp wraps
// them in GroupStatusMessage/GroupStatusMessageV2 (FutureProofMessage) and/or
// marks the content's ContextInfo.isGroupStatus. We unwrap the wrapper so the
// group message event carries normal content, and flag isGroupStatus.
func unwrapGroupStatusMessage(msg *waE2E.Message) (inner *waE2E.Message, isGroupStatus bool) {
	if msg == nil {
		return nil, false
	}
	if inner = msg.GetGroupStatusMessageV2().GetMessage(); inner != nil {
		return inner, true
	}
	if inner = msg.GetGroupStatusMessage().GetMessage(); inner != nil {
		return inner, true
	}
	return msg, messageContextIsGroupStatus(msg)
}

func messageContextIsGroupStatus(msg *waE2E.Message) bool {
	for _, ctx := range []*waE2E.ContextInfo{
		msg.GetExtendedTextMessage().GetContextInfo(),
		msg.GetImageMessage().GetContextInfo(),
		msg.GetVideoMessage().GetContextInfo(),
		msg.GetPtvMessage().GetContextInfo(),
		msg.GetAudioMessage().GetContextInfo(),
		msg.GetDocumentMessage().GetContextInfo(),
		msg.GetStickerMessage().GetContextInfo(),
		msg.GetLocationMessage().GetContextInfo(),
		msg.GetContactMessage().GetContextInfo(),
		msg.GetContactsArrayMessage().GetContextInfo(),
		msg.GetPollCreationMessage().GetContextInfo(),
		msg.GetEventMessage().GetContextInfo(),
	} {
		if ctx != nil && ctx.GetIsGroupStatus() {
			return true
		}
	}
	return false
}

// setDestination records where a message from another own device went. A 1:1
// chat also reports it as the chat.
func (p *messagePayload) setDestination(dest string, isGroup bool) {
	p.RecipientLower, p.RecipientUpper = dest, dest
	if !isGroup {
		p.ChatLower, p.ChatUpper = dest, dest
	}
}

// media returns the message body to add media fields to, creating one when the
// event carried no message.
func (p *messagePayload) media() *messageBody {
	if p.Message == nil {
		p.Message = &messageBody{}
	}
	return p.Message
}
