package chatwoot_model

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ChatwootConfig is the per-instance Chatwoot integration configuration.
// Like Typebot it lives in its own table (stateful integration, multiple
// rows allowed, first enabled wins). Token and WebhookSecret are stored
// AES-GCM encrypted and never serialized.
type ChatwootConfig struct {
	Id         string `json:"id" gorm:"type:uuid;primaryKey" example:"11111111-2222-3333-4444-555555555555"`
	InstanceID string `json:"instanceId" gorm:"index;not null" example:"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"`

	Enabled bool   `json:"enabled" gorm:"default:true" example:"true"`
	BaseURL string `json:"baseUrl" gorm:"not null" example:"https://app.chatwoot.com"`
	// AccountID / InboxID are the Chatwoot account and inbox the
	// conversations are created in.
	AccountID int64 `json:"accountId" gorm:"not null" example:"1"`
	InboxID   int64 `json:"inboxId" gorm:"default:0" example:"5"`
	// MarkAsReadOnPhoneReply marks the Chatwoot conversation as seen by the
	// agent when a reply is sent from the WhatsApp phone/linked device.
	MarkAsReadOnPhoneReply bool `json:"markAsReadOnPhoneReply" gorm:"not null;default:true" example:"true"`

	// Token is the Chatwoot user API token (encrypted at rest).
	Token string `json:"-" gorm:"column:token;type:text"`
	// WebhookSecret signs inbound Chatwoot webhooks (encrypted at rest).
	WebhookSecret string `json:"-" gorm:"column:webhook_secret;type:text"`

	// Evolution-compatible extra options.
	SignMessages        bool   `json:"signMessages" gorm:"column:sign_messages;not null;default:false"`
	SignDelimiter       string `json:"signDelimiter" gorm:"column:sign_delimiter;type:text;not null;default:''"`
	ConversationPending bool   `json:"conversationPending" gorm:"column:conversation_pending;not null;default:false"`
	ReopenConversation  bool   `json:"reopenConversation" gorm:"column:reopen_conversation;not null;default:false"`
	IgnoreJids          string `json:"ignoreJids" gorm:"column:ignore_jids;type:text;not null;default:''"`

	CreatedAt time.Time `json:"createdAt" gorm:"autoCreateTime" example:"2026-01-15T10:30:00Z"`
	UpdatedAt time.Time `json:"updatedAt" gorm:"autoUpdateTime" example:"2026-01-15T10:30:00Z"`
}

// IgnoresJID reports whether remoteJid is listed in IgnoreJids (comma, semicolon,
// whitespace or newline separated). Both the full JID and its user part (phone
// digits or LID) are matched, with an optional leading '+' ignored.
func (c *ChatwootConfig) IgnoresJID(remoteJid string) bool {
	if c == nil || strings.TrimSpace(c.IgnoreJids) == "" || remoteJid == "" {
		return false
	}
	user, _, _ := strings.Cut(remoteJid, "@")
	user, _, _ = strings.Cut(user, ":")
	user = strings.TrimPrefix(user, "+")
	for _, raw := range strings.FieldsFunc(c.IgnoreJids, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		entry := strings.TrimSpace(raw)
		entry = strings.TrimPrefix(entry, "+")
		if entry == "" {
			continue
		}
		if entry == remoteJid || entry == user {
			return true
		}
		if entryUser, _, ok := strings.Cut(entry, "@"); ok {
			entryUser, _, _ = strings.Cut(entryUser, ":")
			if entryUser == user {
				return true
			}
		}
	}
	return false
}

func (m *ChatwootConfig) BeforeCreate(tx *gorm.DB) (err error) {
	if m.Id == "" {
		m.Id = uuid.New().String()
	}
	return
}

// ChatwootSession maps one WhatsApp chat to one Chatwoot contact +
// conversation, so replies can be routed back and conversations reused.
type ChatwootSession struct {
	Id         string `json:"id" gorm:"type:uuid;primaryKey" example:"11111111-2222-3333-4444-555555555555"`
	InstanceID string `json:"instanceId" gorm:"index;not null;uniqueIndex:idx_chatwoot_session,priority:1" example:"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"`
	ConfigID   string `json:"configId" gorm:"index;not null" example:"11111111-2222-3333-4444-555555555555"`

	RemoteJid      string `json:"remoteJid" gorm:"index;not null;uniqueIndex:idx_chatwoot_session,priority:2" example:"5511999999999@s.whatsapp.net"`
	PushName       string `json:"pushName" example:"Maria"`
	ContactID      int64  `json:"contactId" gorm:"default:0" example:"42"`
	ConversationID int64  `json:"conversationId" gorm:"index;default:0" example:"99"`

	CreatedAt time.Time `json:"createdAt" gorm:"autoCreateTime" example:"2026-01-15T10:30:00Z"`
	UpdatedAt time.Time `json:"updatedAt" gorm:"autoUpdateTime" example:"2026-01-15T10:30:00Z"`
}

func (m *ChatwootSession) BeforeCreate(tx *gorm.DB) (err error) {
	if m.Id == "" {
		m.Id = uuid.New().String()
	}
	return
}

// ConfigRequest is the create/update body. Pointer fields on update mean
// "leave unchanged"; Token/WebhookSecret empty on update keep the stored
// secret (rotation = send a new value).
type ConfigRequest struct {
	Enabled                *bool   `json:"enabled"`
	BaseURL                string  `json:"baseUrl" example:"https://app.chatwoot.com"`
	AccountID              int64   `json:"accountId" example:"1"`
	InboxID                int64   `json:"inboxId" example:"5"`
	Token                  string  `json:"token"`
	WebhookSecret          string  `json:"webhookSecret"`
	MarkAsReadOnPhoneReply *bool   `json:"markAsReadOnPhoneReply,omitempty" example:"true"`
	SignMessages           *bool   `json:"signMessages"`
	SignDelimiter          *string `json:"signDelimiter"`
	ConversationPending    *bool   `json:"conversationPending"`
	ReopenConversation     *bool   `json:"reopenConversation"`
	IgnoreJids             *string `json:"ignoreJids"`
}

// ConfigResponse is what the API returns: secrets are reported as
// configured booleans only.
type ConfigResponse struct {
	Id                      string    `json:"id"`
	InstanceID              string    `json:"instanceId"`
	Enabled                 bool      `json:"enabled"`
	BaseURL                 string    `json:"baseUrl"`
	AccountID               int64     `json:"accountId"`
	InboxID                 int64     `json:"inboxId"`
	MarkAsReadOnPhoneReply  bool      `json:"markAsReadOnPhoneReply"`
	TokenConfigured         bool      `json:"tokenConfigured"`
	WebhookSecretConfigured bool      `json:"webhookSecretConfigured"`
	SignMessages            bool      `json:"signMessages"`
	SignDelimiter           string    `json:"signDelimiter"`
	ConversationPending     bool      `json:"conversationPending"`
	ReopenConversation      bool      `json:"reopenConversation"`
	IgnoreJids              string    `json:"ignoreJids"`
	CreatedAt               time.Time `json:"createdAt"`
	UpdatedAt               time.Time `json:"updatedAt"`
}

func ToResponse(c *ChatwootConfig) *ConfigResponse {
	if c == nil {
		return nil
	}
	return &ConfigResponse{
		Id:                      c.Id,
		InstanceID:              c.InstanceID,
		Enabled:                 c.Enabled,
		BaseURL:                 c.BaseURL,
		AccountID:               c.AccountID,
		InboxID:                 c.InboxID,
		MarkAsReadOnPhoneReply:  c.MarkAsReadOnPhoneReply,
		TokenConfigured:         c.Token != "",
		WebhookSecretConfigured: c.WebhookSecret != "",
		SignMessages:            c.SignMessages,
		SignDelimiter:           c.SignDelimiter,
		ConversationPending:     c.ConversationPending,
		ReopenConversation:      c.ReopenConversation,
		IgnoreJids:              c.IgnoreJids,
		CreatedAt:               c.CreatedAt,
		UpdatedAt:               c.UpdatedAt,
	}
}
