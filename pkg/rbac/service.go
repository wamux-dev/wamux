package rbac

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	ErrNotFound     = errors.New("rbac: not found")
	ErrInvalidRole  = errors.New("rbac: invalid role (want admin, operator or viewer)")
	ErrInvalidInput = errors.New("rbac: invalid input")
	ErrUnauthorized = errors.New("rbac: invalid or expired token")
)

// Service manages users, tokens and token resolution.
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// hashToken stores a lookup digest for a 256-bit random bearer token, not a
// user-chosen password. A fast deterministic hash is required to find the token
// row by index; brute-forcing the 256-bit value is infeasible. Password login
// uses bcrypt (see CreateUserWithPassword/Login), never this function.
func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return TokenPrefix + hex.EncodeToString(buf), nil
}

func splitScope(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func joinScope(ids []string) string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return strings.Join(out, ",")
}

// CreateUser creates an RBAC user with a valid role (no password login).
func (s *Service) CreateUser(name, email, role string) (*User, error) {
	return s.CreateUserWithPassword(name, email, role, "")
}

// CreateUserWithPassword creates an RBAC user; when password is non-empty it is
// stored as a bcrypt hash for POST /rbac/login.
func (s *Service) CreateUserWithPassword(name, email, role, password string) (*User, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	role = strings.ToLower(strings.TrimSpace(role))
	if name == "" {
		return nil, ErrInvalidInput
	}
	if !ValidRole(role) {
		return nil, ErrInvalidRole
	}
	hash := ""
	if password != "" {
		if len(password) < 8 {
			return nil, errors.New("rbac: password must be at least 8 characters")
		}
		h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		hash = string(h)
	}
	u := &User{Name: name, Email: email, Role: role, PasswordHash: hash}
	if err := s.db.Create(u).Error; err != nil {
		return nil, err
	}
	return u, nil
}

// SetPassword sets or clears a user's login password.
func (s *Service) SetPassword(userID, password string) error {
	if len(password) > 0 && len(password) < 8 {
		return errors.New("rbac: password must be at least 8 characters")
	}
	hash := ""
	if password != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		hash = string(h)
	}
	res := s.db.Model(&User{}).Where("id = ?", userID).UpdateColumn("password_hash", hash)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// Login verifies e-mail + password and issues a short-lived RBAC session token
// (24h) with the user's role and full instance scope.
func (s *Service) Login(email, password string) (string, *TokenView, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return "", nil, ErrUnauthorized
	}
	var u User
	if err := s.db.First(&u, "email = ?", email).Error; err != nil {
		return "", nil, ErrUnauthorized
	}
	if u.PasswordHash == "" {
		return "", nil, ErrUnauthorized
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return "", nil, ErrUnauthorized
	}
	exp := s.now().Add(24 * time.Hour)
	return s.issueToken(&u, "login", nil, &exp)
}

func (s *Service) issueToken(u *User, name string, instanceIDs []string, expiresAt *time.Time) (string, *TokenView, error) {
	raw, err := generateToken()
	if err != nil {
		return "", nil, err
	}
	tok := &Token{
		UserID:      u.ID,
		Name:        strings.TrimSpace(name),
		TokenHash:   hashToken(raw),
		TokenPrefix: raw[:len(TokenPrefix)+8],
		InstanceIDs: joinScope(instanceIDs),
		ExpiresAt:   expiresAt,
	}
	if err := s.db.Create(tok).Error; err != nil {
		return "", nil, err
	}
	view := s.viewFor(tok, u)
	return raw, &view, nil
}

func (s *Service) ListUsers() ([]User, error) {
	var users []User
	if err := s.db.Order("created_at ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	if users == nil {
		users = []User{}
	}
	return users, nil
}

func (s *Service) UpdateUser(id, name, role string) (*User, error) {
	var u User
	if err := s.db.First(&u, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if n := strings.TrimSpace(name); n != "" {
		u.Name = n
	}
	if r := strings.ToLower(strings.TrimSpace(role)); r != "" {
		if !ValidRole(r) {
			return nil, ErrInvalidRole
		}
		u.Role = r
	}
	if err := s.db.Save(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) DeleteUser(id string) error {
	now := s.now()
	res := s.db.Model(&Token{}).Where("user_id = ? AND revoked_at IS NULL", id).Update("revoked_at", now)
	if res.Error != nil {
		return res.Error
	}
	res = s.db.Delete(&User{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateToken issues a new token for userID and returns the plaintext once.
func (s *Service) CreateToken(userID, name string, instanceIDs []string, expiresAt *time.Time) (string, *TokenView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return "", nil, ErrInvalidInput
	}
	var u User
	if err := s.db.First(&u, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil, ErrNotFound
		}
		return "", nil, err
	}
	return s.issueToken(&u, name, instanceIDs, expiresAt)
}

func (s *Service) viewFor(tok *Token, user *User) TokenView {
	now := s.now()
	active := tok.RevokedAt == nil && (tok.ExpiresAt == nil || tok.ExpiresAt.After(now))
	v := TokenView{
		ID:          tok.ID,
		UserID:      tok.UserID,
		Name:        tok.Name,
		TokenPrefix: tok.TokenPrefix,
		InstanceIDs: splitScope(tok.InstanceIDs),
		ExpiresAt:   tok.ExpiresAt,
		LastUsedAt:  tok.LastUsedAt,
		RevokedAt:   tok.RevokedAt,
		CreatedAt:   tok.CreatedAt,
		Active:      active,
	}
	if user != nil {
		v.UserName = user.Name
		v.UserRole = user.Role
	}
	return v
}

func (s *Service) ListTokens() ([]TokenView, error) {
	var tokens []Token
	if err := s.db.Order("created_at DESC").Find(&tokens).Error; err != nil {
		return nil, err
	}
	var users []User
	if err := s.db.Find(&users).Error; err != nil {
		return nil, err
	}
	byID := make(map[string]*User, len(users))
	for i := range users {
		byID[users[i].ID] = &users[i]
	}
	out := make([]TokenView, 0, len(tokens))
	for i := range tokens {
		out = append(out, s.viewFor(&tokens[i], byID[tokens[i].UserID]))
	}
	return out, nil
}

func (s *Service) RevokeToken(id string) error {
	now := s.now()
	res := s.db.Model(&Token{}).Where("id = ? AND revoked_at IS NULL", id).Update("revoked_at", now)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// ResolveToken authenticates a plaintext RBAC token and returns its principal.
func (s *Service) ResolveToken(raw string) (*Principal, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, TokenPrefix) {
		return nil, ErrUnauthorized
	}
	var tok Token
	if err := s.db.First(&tok, "token_hash = ?", hashToken(raw)).Error; err != nil {
		return nil, ErrUnauthorized
	}
	now := s.now()
	if tok.RevokedAt != nil {
		return nil, ErrUnauthorized
	}
	if tok.ExpiresAt != nil && !tok.ExpiresAt.After(now) {
		return nil, ErrUnauthorized
	}
	var user User
	if err := s.db.First(&user, "id = ?", tok.UserID).Error; err != nil {
		return nil, ErrUnauthorized
	}
	if tok.LastUsedAt == nil || now.Sub(*tok.LastUsedAt) > time.Minute {
		_ = s.db.Model(&Token{}).Where("id = ?", tok.ID).UpdateColumn("last_used_at", now).Error
	}
	return &Principal{
		TokenID:     tok.ID,
		UserID:      user.ID,
		Name:        user.Name,
		Role:        user.Role,
		InstanceIDs: splitScope(tok.InstanceIDs),
		ReadOnly:    user.Role == RoleViewer,
	}, nil
}
