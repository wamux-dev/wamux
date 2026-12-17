package proxy_pool_model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ProxyPoolEntry is one reusable outbound proxy in the admin-managed pool.
// PasswordEnc holds the AES-256-GCM ciphertext of the proxy password; the
// plaintext is only decrypted in memory when a proxy must be dialed.
type ProxyPoolEntry struct {
	ID          string    `json:"id" gorm:"primaryKey;column:id;type:text"`
	Label       string    `json:"label" gorm:"column:label;not null;default:''"`
	Protocol    string    `json:"protocol" gorm:"column:protocol;not null;default:'http'"`
	Host        string    `json:"host" gorm:"column:host;not null"`
	Port        string    `json:"port" gorm:"column:port;not null"`
	Username    string    `json:"username" gorm:"column:username;not null;default:''"`
	PasswordEnc string    `json:"-" gorm:"column:password_enc;not null;default:''"`
	MaxDevices  int       `json:"max_devices" gorm:"column:max_devices;not null;default:1"`
	Enabled     bool      `json:"enabled" gorm:"column:enabled;not null"`
	CreatedAt   time.Time `json:"created_at" gorm:"column:created_at"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"column:updated_at"`

	// AssignedCount is derived from proxy_pool_assignments and never stored.
	AssignedCount int64 `json:"assigned_count" gorm:"-"`
}

func (ProxyPoolEntry) TableName() string { return "proxy_pool" }

func (e *ProxyPoolEntry) BeforeCreate(_ *gorm.DB) error {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	if e.MaxDevices <= 0 {
		e.MaxDevices = 1
	}
	return nil
}

// ProxyPoolAssignment is the sticky mapping from an instance (WhatsApp
// session) to its pool proxy. The row survives reconnects and restarts until
// the instance is deleted, its explicit proxy is set, or an admin releases it.
type ProxyPoolAssignment struct {
	InstanceID string    `json:"instance_id" gorm:"primaryKey;column:instance_id;type:text"`
	ProxyID    string    `json:"proxy_id" gorm:"column:proxy_id;not null;index"`
	CreatedAt  time.Time `json:"created_at" gorm:"column:created_at"`
	UpdatedAt  time.Time `json:"updated_at" gorm:"column:updated_at"`
}

func (ProxyPoolAssignment) TableName() string { return "proxy_pool_assignments" }
