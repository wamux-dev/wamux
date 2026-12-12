// Package outbox implements durable async sends: a send request is persisted
// as a queued job, acknowledged with 202, and delivered by a worker pool
// that replays it through the same send service the synchronous routes use.
// Delivery is at-least-once: a crash after WhatsApp accepts a message but
// before the job is marked sent can resend it — clients that need exactly-once
// at the API layer should still use Idempotency-Key semantics on the enqueue
// call (duplicate enqueues return the existing job).
package outbox

import (
	"errors"
	"time"
)

// Job kinds the worker knows how to replay.
const (
	KindText  = "text"
	KindMedia = "media"
)

// Job statuses.
const (
	StatusQueued  = "queued"
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
)

// MaxAttempts bounds delivery tries before a job is marked failed.
const MaxAttempts = 5

// ErrNotFound is returned when a job does not exist (for the instance).
var ErrNotFound = errors.New("job not found")

// Job is one persisted async send. Payload is the raw JSON request body for
// the kind, replayed verbatim through the send service.
type Job struct {
	ID              string     `json:"jobId" gorm:"type:uuid;primaryKey"`
	InstanceID      string     `json:"instanceId" gorm:"column:instance_id;type:uuid;not null;index"`
	Kind            string     `json:"kind" gorm:"column:kind;not null"`
	Payload         string     `json:"payload" gorm:"column:payload;type:text;not null"`
	IdempotencyKey  *string    `json:"idempotencyKey,omitempty" gorm:"column:idempotency_key"`
	Status          string     `json:"status" gorm:"column:status;not null;default:queued;index"`
	Attempts        int        `json:"attempts" gorm:"column:attempts;not null;default:0"`
	LastError       string     `json:"lastError,omitempty" gorm:"column:last_error;type:text;not null;default:''"`
	ResultMessageID string     `json:"resultMessageId,omitempty" gorm:"column:result_message_id;not null;default:''"`
	ServerID        string     `json:"-" gorm:"column:server_id;not null;default:''"`
	NextAttemptAt   *time.Time `json:"nextAttemptAt,omitempty" gorm:"column:next_attempt_at"`
	CreatedAt       time.Time  `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt       time.Time  `json:"updatedAt" gorm:"autoUpdateTime"`
}

// TableName pins the table created by migration 0038.
func (Job) TableName() string { return "send_outbox" }
