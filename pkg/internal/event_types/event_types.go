package event_types

const (
	ALL = "ALL"
	// NONE is the explicit "no events" marker stored when an operator unchecks
	// every event for a channel. An empty string keeps its legacy meaning
	// (inherit/default), so "none" needs its own value.
	NONE          = "NONE"
	MESSAGE       = "MESSAGE"
	SEND_MESSAGE  = "SEND_MESSAGE"
	READ_RECEIPT  = "READ_RECEIPT"
	PRESENCE      = "PRESENCE"
	HISTORY_SYNC  = "HISTORY_SYNC"
	CHAT_PRESENCE = "CHAT_PRESENCE"
	CALL          = "CALL"
	CONNECTION    = "CONNECTION"
	LABEL         = "LABEL"
	CONTACT       = "CONTACT"
	GROUP         = "GROUP"
	NEWSLETTER    = "NEWSLETTER"
	QRCODE        = "QRCODE"
	BUTTON_CLICK  = "BUTTON_CLICK"
	PICTURE       = "PICTURE"
	USER_ABOUT    = "USER_ABOUT"
	PASSKEY       = "PASSKEY"
	TEMPLATE      = "TEMPLATE"
	CLOUD_ACCOUNT = "CLOUD_ACCOUNT"
	IDENTITY      = "IDENTITY"
)

var AllEventTypes = []string{
	MESSAGE,
	SEND_MESSAGE,
	READ_RECEIPT,
	PRESENCE,
	HISTORY_SYNC,
	CHAT_PRESENCE,
	CALL,
	CONNECTION,
	LABEL,
	CONTACT,
	GROUP,
	NEWSLETTER,
	QRCODE,
	BUTTON_CLICK,
	PICTURE,
	USER_ABOUT,
	PASSKEY,
	TEMPLATE,
	CLOUD_ACCOUNT,
	IDENTITY,
}

var validEventTypes = map[string]bool{
	ALL:           true,
	NONE:          true,
	MESSAGE:       true,
	SEND_MESSAGE:  true,
	READ_RECEIPT:  true,
	PRESENCE:      true,
	HISTORY_SYNC:  true,
	CHAT_PRESENCE: true,
	CALL:          true,
	CONNECTION:    true,
	LABEL:         true,
	CONTACT:       true,
	GROUP:         true,
	NEWSLETTER:    true,
	QRCODE:        true,
	BUTTON_CLICK:  true,
	PICTURE:       true,
	USER_ABOUT:    true,
	PASSKEY:       true,
	TEMPLATE:      true,
	CLOUD_ACCOUNT: true,
	IDENTITY:      true,
}

func IsEventType(eventType string) bool {
	return validEventTypes[eventType]
}
