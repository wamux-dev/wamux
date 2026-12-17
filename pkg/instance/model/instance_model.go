package instance_model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Instance struct {
	Id   string `json:"id" gorm:"type:uuid;primaryKey"`
	Name string `json:"name"`
	// Integration selects the transport: WHATSAPP-BAILEYS (default) or
	// WHATSAPP-BUSINESS (Meta Cloud API). Existing rows default to Baileys.
	Integration string `json:"integration" gorm:"column:integration;not null;default:WHATSAPP-BAILEYS;index"`
	// Token is the legacy plaintext credential. Uniqueness for rows that still
	// carry one is enforced by the partial unique index created in migration
	// 0006; encrypted rows leave it blank and authenticate via TokenHash, so a
	// plain UNIQUE constraint here would collide on the second blank row.
	Token string `json:"token"`
	// TokenHash is HMAC-SHA256(Token) under the server key: deterministic and
	// indexable, so authentication looks the instance up by it. TokenEnc is
	// AES-256-GCM(Token) for recovery/display. Together they replace storing the
	// plaintext credential. Token itself is retained for backwards compatibility
	// during migration but is cleared once encrypted (see the token migration).
	TokenHash string `json:"-" gorm:"column:token_hash;index"`
	TokenEnc  string `json:"-" gorm:"column:token_enc;type:text"`
	Webhook   string `json:"webhook"`
	// WebhookEnabled is the per-instance on/off switch for the webhook sink.
	// Pointer so rows created before this setting (and struct literals in
	// callers) keep the historical default of enabled.
	WebhookEnabled *bool `json:"webhookEnabled,omitempty" gorm:"column:webhook_enabled;default:true"`
	// WebhookByEvents appends the event name to the webhook URL (Evolution's
	// "webhook by events" route per event).
	WebhookByEvents bool `json:"webhookByEvents" gorm:"column:webhook_by_events;not null;default:false"`
	// WebhookBase64 controls whether media is embedded as base64 in this
	// instance's webhook payloads. Nil inherits the global WEBHOOK_FILES setting.
	WebhookBase64   *bool  `json:"webhookBase64,omitempty" gorm:"column:webhook_base64"`
	RabbitmqEnable  string `json:"rabbitmqEnable"`
	WebSocketEnable string `json:"websocketEnable"`
	NatsEnable      string `json:"natsEnable"`
	KafkaEnable     string `json:"kafkaEnable"`
	SqsEnable       string `json:"sqsEnable"`
	// Per-channel event subscriptions. Empty means "inherit the instance's
	// Events list" (backwards compatible); "NONE" means explicitly no events.
	WebsocketEvents string `json:"websocketEvents" gorm:"column:websocket_events;type:text;not null;default:''"`
	RabbitmqEvents  string `json:"rabbitmqEvents" gorm:"column:rabbitmq_events;type:text;not null;default:''"`
	NatsEvents      string `json:"natsEvents" gorm:"column:nats_events;type:text;not null;default:''"`
	KafkaEvents     string `json:"kafkaEvents" gorm:"column:kafka_events;type:text;not null;default:''"`
	SqsEvents       string `json:"sqsEvents" gorm:"column:sqs_events;type:text;not null;default:''"`
	Jid             string `json:"jid" gorm:"column:jid"`
	Qrcode          string `json:"qrcode" gorm:"type:text"`
	Connected       bool   `json:"connected"`
	// AutoReconnect records operator intent: true means "bring this instance
	// back on boot". Connect/pairing set it true; Disconnect sets it false so an
	// explicit disconnect is not undone by a restart. The live Connected flag is
	// not usable for this because it is false immediately after every restart.
	AutoReconnect    bool      `json:"-" gorm:"column:auto_reconnect;not null;default:true"`
	Expiration       int64     `json:"expiration"`
	DisconnectReason string    `json:"disconnect_reason"`
	Events           string    `json:"events"`
	OsName           string    `json:"os_name"`
	Proxy            string    `json:"proxy"`
	ClientName       string    `json:"client_name"`
	CreatedAt        time.Time `json:"createdAt" gorm:"autoCreateTime"`

	// HmacKey is the per-instance webhook signing key, AES-256-GCM encrypted
	// with the process encryption key. It is never serialized: it is only used
	// server-side to sign outbound webhook deliveries. Empty means "use the
	// global WEBHOOK_HMAC_KEY, if configured".
	HmacKey string `json:"-" gorm:"type:text"`

	// Advanced Settings
	AlwaysOnline  bool   `json:"alwaysOnline" gorm:"default:false"`
	RejectCall    bool   `json:"rejectCall" gorm:"default:false"`
	MsgRejectCall string `json:"msgRejectCall" gorm:"default:''"`
	ReadMessages  bool   `json:"readMessages" gorm:"default:false"`
	IgnoreGroups  bool   `json:"ignoreGroups" gorm:"default:false"`
	IgnoreStatus  bool   `json:"ignoreStatus" gorm:"default:false"`
	// ReadStatus marks incoming status broadcasts as read without marking
	// regular chats. Unlike ReadMessages it does not affect other messages.
	ReadStatus bool `json:"readStatus" gorm:"column:read_status;not null;default:false"`
	// SyncFullHistory requests the full history backfill when linking a new
	// device. Nil keeps the historical default (enabled).
	SyncFullHistory *bool `json:"syncFullHistory,omitempty" gorm:"column:sync_full_history;not null;default:true"`
	// SendDelayMs/SendJitterMs pace outbound sends for this instance
	// (base delay plus uniform random jitter, milliseconds between sends).
	// Zero means "use the deployment defaults" (WAMUX_SEND_DELAY_MS/
	// WAMUX_SEND_JITTER_MS); see the envio-seguro guide.
	SendDelayMs  int `json:"sendDelayMs" gorm:"column:send_delay_ms;not null;default:0"`
	SendJitterMs int `json:"sendJitterMs" gorm:"column:send_jitter_ms;not null;default:0"`

	// Per-instance S3-compatible media storage. When enabled it takes precedence
	// over the global MinIO config for this instance's inbound media webhooks.
	// S3SecretKey is AES-256-GCM encrypted at rest and never serialized.
	S3Enabled       bool   `json:"s3Enabled" gorm:"default:false"`
	S3Endpoint      string `json:"s3Endpoint"`
	S3Region        string `json:"s3Region"`
	S3Bucket        string `json:"s3Bucket"`
	S3AccessKey     string `json:"s3AccessKey"`
	S3SecretKey     string `json:"-"`
	S3PathStyle     bool   `json:"s3PathStyle"`
	S3PublicURL     string `json:"s3PublicUrl"`
	S3MediaDelivery string `json:"s3MediaDelivery"` // base64 | s3 | both
}

// AdvancedSettings representa as configurações avançadas de uma instância.
// Bool fields are pointers so omitted JSON keys are not written as false on PUT.
type AdvancedSettings struct {
	AlwaysOnline    *bool  `json:"alwaysOnline" example:"false"`
	RejectCall      *bool  `json:"rejectCall" example:"false"`
	MsgRejectCall   string `json:"msgRejectCall" example:"Chamada recusada, envie uma mensagem."`
	ReadMessages    *bool  `json:"readMessages" example:"false"`
	IgnoreGroups    *bool  `json:"ignoreGroups" example:"false"`
	IgnoreStatus    *bool  `json:"ignoreStatus" example:"false"`
	ReadStatus      *bool  `json:"readStatus" example:"false"`
	SyncFullHistory *bool  `json:"syncFullHistory" example:"true"`
}

// WebhookBase64Enabled resolves the per-instance base64 webhook setting,
// falling back to the deployment-wide WEBHOOK_FILES when the instance did not
// choose an explicit value.
func (i *Instance) WebhookBase64Enabled(fallback bool) bool {
	if i != nil && i.WebhookBase64 != nil {
		return *i.WebhookBase64
	}
	return fallback
}

// SyncFullHistoryEnabled reports whether linking a device should request the
// full history backfill; nil keeps the historical enabled default.
func (i *Instance) SyncFullHistoryEnabled() bool {
	if i == nil || i.SyncFullHistory == nil {
		return true
	}
	return *i.SyncFullHistory
}

func (m *Instance) BeforeCreate(tx *gorm.DB) (err error) {
	if m.Id == "" {
		m.Id = uuid.New().String()
	}
	return
}

// BoolPtr returns a pointer to v (helper for AdvancedSettings responses/tests).
func BoolPtr(v bool) *bool {
	return &v
}

// IsPaired reports whether the instance has a WhatsApp session. Jid is only
// persisted after a successful login, so an empty Jid means the instance has
// never been paired (or was logged out). Callers that need to talk to WhatsApp
// should check this before starting a client: doing so avoids the long
// connection wait (and the nil client/store dereference) for instances that
// cannot possibly answer.
func (i *Instance) IsPaired() bool {
	return i != nil && i.Jid != ""
}
