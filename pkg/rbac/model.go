// Package rbac implements scoped users, roles and API tokens for the gateway.
//
// The global API key remains the bootstrap credential and is not stored here.
// RBAC tokens are additional credentials resolved by the auth middleware:
//   - role admin: same reach as the global key (admin + instance routes);
//   - role operator: instance routes only (read/write);
//   - role viewer: read-only instance routes (GET/HEAD/OPTIONS).
//
// A token can be scoped to one or more instance ids; an empty scope means all
// instances. Tokens are stored as SHA-256 hashes (the plaintext is returned once
// at creation).
package rbac

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"

	// TokenPrefix marks RBAC tokens so the middleware can dispatch on shape
	// without a database lookup.
	TokenPrefix = "wmx_"
)

// ValidRole reports whether role is one of admin/operator/viewer.
func ValidRole(role string) bool {
	switch role {
	case RoleAdmin, RoleOperator, RoleViewer:
		return true
	}
	return false
}

// User is an RBAC principal. Authentication is token-based; role lives here and
// tokens inherit it.
type User struct {
	ID    string `json:"id" gorm:"type:text;primaryKey"`
	Name  string `json:"name" gorm:"not null;default:''"`
	Email string `json:"email" gorm:"not null;default:''"`
	Role  string `json:"role" gorm:"not null;default:'operator'"`
	// PasswordHash is the bcrypt hash for POST /rbac/login; never serialized.
	PasswordHash string    `json:"-" gorm:"column:password_hash;type:text;not null;default:''"`
	CreatedAt    time.Time `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt    time.Time `json:"updatedAt" gorm:"autoUpdateTime"`
}

func (User) TableName() string { return "rbac_users" }

func (u *User) BeforeCreate(*gorm.DB) error {
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	return nil
}

// Token is an API credential issued to a user. InstanceIDs is a comma-separated
// scope list (empty = all instances).
type Token struct {
	ID          string     `json:"id" gorm:"type:text;primaryKey"`
	UserID      string     `json:"userId" gorm:"column:user_id;not null;index"`
	Name        string     `json:"name" gorm:"not null;default:''"`
	TokenHash   string     `json:"-" gorm:"column:token_hash;uniqueIndex;not null"`
	TokenPrefix string     `json:"tokenPrefix" gorm:"column:token_prefix;not null;default:''"`
	InstanceIDs string     `json:"-" gorm:"column:instance_ids;type:text;not null;default:''"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty" gorm:"column:expires_at"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty" gorm:"column:last_used_at"`
	RevokedAt   *time.Time `json:"revokedAt,omitempty" gorm:"column:revoked_at"`
	CreatedAt   time.Time  `json:"createdAt" gorm:"autoCreateTime"`
}

func (Token) TableName() string { return "rbac_tokens" }

func (t *Token) BeforeCreate(*gorm.DB) error {
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	return nil
}

// TokenView is the API view of a token: never exposes the hash.
type TokenView struct {
	ID          string     `json:"id"`
	UserID      string     `json:"userId"`
	UserName    string     `json:"userName,omitempty"`
	UserRole    string     `json:"userRole,omitempty"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"tokenPrefix"`
	InstanceIDs []string   `json:"instanceIds"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	RevokedAt   *time.Time `json:"revokedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	Active      bool       `json:"active"`
}

// Principal is the authenticated subject attached to a request.
type Principal struct {
	TokenID     string
	UserID      string
	Name        string
	Role        string
	InstanceIDs []string
	ReadOnly    bool
}

// CanAccessInstance reports whether the principal may act on instanceID. An
// empty scope grants every instance.
func (p *Principal) CanAccessInstance(instanceID string) bool {
	if p == nil {
		return false
	}
	if len(p.InstanceIDs) == 0 {
		return true
	}
	for _, id := range p.InstanceIDs {
		if id == instanceID {
			return true
		}
	}
	return false
}

// IsAdmin reports whether the principal has the admin role.
func (p *Principal) IsAdmin() bool { return p != nil && p.Role == RoleAdmin }
