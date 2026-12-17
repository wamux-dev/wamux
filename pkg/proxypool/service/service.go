package proxy_pool_service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	proxy_pool_model "github.com/wamux-dev/wamux/pkg/proxypool/model"
	proxy_pool_repository "github.com/wamux-dev/wamux/pkg/proxypool/repository"
	"github.com/wamux-dev/wamux/pkg/utils"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

var (
	// ErrPoolExhausted is returned on connect/create when enabled pool entries
	// exist but all are at max_devices capacity and the fallback is "block".
	ErrPoolExhausted = errors.New("proxy pool exhausted: all enabled proxies are at capacity")
	// ErrEntryNotFound is returned for an unknown pool entry id.
	ErrEntryNotFound = errors.New("proxy pool entry not found")
	// ErrEntryInUse is returned when deleting an entry that still has instances.
	ErrEntryInUse = errors.New("proxy pool entry still has assigned instances")
	// ErrAssignmentNotFound is returned when releasing an instance without a pool slot.
	ErrAssignmentNotFound = errors.New("proxy pool assignment not found")
	// ErrInvalidProxy covers malformed proxy fields and URLs.
	ErrInvalidProxy = errors.New("invalid proxy configuration")
	// ErrCapacityBelowAssigned means max_devices would drop below the number
	// of instances already assigned to the entry.
	ErrCapacityBelowAssigned = errors.New("max_devices cannot be lower than assigned_count")
)

// CreateInput is the body of POST /instance/proxy-pool. Either proxy_url
// (scheme://[user:pass@]host:port, schemes http/https/socks5) or the individual
// protocol/host/port/username/password fields may be used.
type CreateInput struct {
	Label      string `json:"label" example:"residential-1"`
	ProxyURL   string `json:"proxy_url" example:"socks5://user:pass@203.0.113.10:1080"`
	Protocol   string `json:"protocol" example:"socks5"`
	Host       string `json:"host" example:"203.0.113.10"`
	Port       string `json:"port" example:"1080"`
	Username   string `json:"username" example:"user"`
	Password   string `json:"password" example:"secret"`
	MaxDevices int    `json:"max_devices" example:"2"`
	Enabled    *bool  `json:"enabled,omitempty" example:"true"`
}

// UpdateInput is the body of PUT /instance/proxy-pool/{id}; omitted fields are
// preserved. Sending proxy_url replaces the address and its inline credentials.
type UpdateInput struct {
	Label      *string `json:"label"`
	ProxyURL   *string `json:"proxy_url"`
	Protocol   *string `json:"protocol"`
	Host       *string `json:"host"`
	Port       *string `json:"port"`
	Username   *string `json:"username"`
	Password   *string `json:"password"`
	MaxDevices *int    `json:"max_devices"`
	Enabled    *bool   `json:"enabled"`
}

// EntryView is the non-secret pool entry returned by admin endpoints. The
// password is never serialized; proxy_url carries "xxxxx" in its password
// position when the entry has a stored password.
type EntryView struct {
	ID            string `json:"id" example:"8b117183-7e30-35ec-be79-3409fb58baf2"`
	Label         string `json:"label" example:"residential-1"`
	ProxyURL      string `json:"proxy_url" example:"socks5://user:xxxxx@203.0.113.10:1080"`
	MaxDevices    int    `json:"max_devices" example:"2"`
	Enabled       bool   `json:"enabled" example:"true"`
	AssignedCount int64  `json:"assigned_count" example:"1"`
	HasPassword   bool   `json:"has_password" example:"true"`
	CreatedAt     string `json:"created_at,omitempty" example:"2026-01-15T10:30:00Z"`
	UpdatedAt     string `json:"updated_at,omitempty" example:"2026-01-15T10:30:00Z"`
}

// AssignmentResult reports the proxy chosen for an instance. Assigned is false
// when the pool is empty/disabled or fallback=direct left the instance direct.
type AssignmentResult struct {
	ProxyID   string
	ProxyJSON string
	Assigned  bool
}

// HandlerService is the admin API surface the handler consumes.
type HandlerService interface {
	List(ctx context.Context) ([]EntryView, error)
	Create(ctx context.Context, in *CreateInput) (*EntryView, error)
	Update(ctx context.Context, id string, in *UpdateInput) (*EntryView, error)
	Delete(ctx context.Context, id string) error
	Release(ctx context.Context, instanceID string) error
}

type Service struct {
	repo        proxy_pool_repository.ProxyPoolRepository
	instances   instance_repository.InstanceRepository
	config      *config.Config
	fallback    string
	encryptTest func([]byte, string) (string, error)
}

func NewService(repo proxy_pool_repository.ProxyPoolRepository, instances instance_repository.InstanceRepository, cfg *config.Config) *Service {
	fallback := "block"
	if cfg != nil && strings.EqualFold(strings.TrimSpace(cfg.ProxyPoolFallback), "direct") {
		fallback = "direct"
	}
	return &Service{
		repo:        repo,
		instances:   instances,
		config:      cfg,
		fallback:    fallback,
		encryptTest: webhooksign.Encrypt,
	}
}

func (s *Service) List(ctx context.Context) ([]EntryView, error) {
	entries, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]EntryView, 0, len(entries))
	for i := range entries {
		out = append(out, toView(&entries[i]))
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, in *CreateInput) (*EntryView, error) {
	if in == nil {
		return nil, ErrInvalidProxy
	}
	protocol := strings.TrimSpace(in.Protocol)
	host := strings.TrimSpace(in.Host)
	port := strings.TrimSpace(in.Port)
	username := strings.TrimSpace(in.Username)
	password := in.Password
	if raw := strings.TrimSpace(in.ProxyURL); raw != "" {
		p, h, po, u, pw, err := parseProxyURL(raw)
		if err != nil {
			return nil, err
		}
		protocol, host, port, username, password = p, h, po, u, pw
	}
	protocol, host, port, err := validateProxyFields(protocol, host, port)
	if err != nil {
		return nil, err
	}
	maxDevices := in.MaxDevices
	if maxDevices == 0 {
		maxDevices = 1
	}
	if maxDevices < 1 {
		return nil, fmt.Errorf("%w: max_devices must be at least 1", ErrInvalidProxy)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	passwordEnc := ""
	if password != "" {
		passwordEnc, err = s.encryptPassword(password)
		if err != nil {
			return nil, err
		}
	}
	entry := &proxy_pool_model.ProxyPoolEntry{
		Label:       strings.TrimSpace(in.Label),
		Protocol:    protocol,
		Host:        host,
		Port:        port,
		Username:    username,
		PasswordEnc: passwordEnc,
		MaxDevices:  maxDevices,
		Enabled:     enabled,
	}
	if err := s.repo.Create(ctx, entry); err != nil {
		return nil, err
	}
	entry.AssignedCount = 0
	view := toView(entry)
	return &view, nil
}

func (s *Service) Update(ctx context.Context, id string, in *UpdateInput) (*EntryView, error) {
	if in == nil {
		return nil, ErrInvalidProxy
	}
	entry, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, ErrEntryNotFound
	}
	old := *entry
	label := entry.Label
	protocol := entry.Protocol
	host := entry.Host
	port := entry.Port
	username := entry.Username
	passwordEnc := entry.PasswordEnc
	maxDevices := entry.MaxDevices
	enabled := entry.Enabled

	if in.ProxyURL != nil {
		raw := strings.TrimSpace(*in.ProxyURL)
		if raw == "" {
			return nil, fmt.Errorf("%w: proxy_url cannot be empty", ErrInvalidProxy)
		}
		p, h, po, u, pw, err := parseProxyURL(raw)
		if err != nil {
			return nil, err
		}
		protocol, host, port, username = p, h, po, u
		passwordEnc = ""
		if pw != "" {
			passwordEnc, err = s.encryptPassword(pw)
			if err != nil {
				return nil, err
			}
		}
	}
	if in.Protocol != nil {
		protocol = strings.TrimSpace(*in.Protocol)
	}
	if in.Host != nil {
		host = strings.TrimSpace(*in.Host)
	}
	if in.Port != nil {
		port = strings.TrimSpace(*in.Port)
	}
	if in.Username != nil {
		username = strings.TrimSpace(*in.Username)
	}
	if in.Password != nil && *in.Password != "" {
		passwordEnc, err = s.encryptPassword(*in.Password)
		if err != nil {
			return nil, err
		}
	}
	if in.Label != nil {
		label = strings.TrimSpace(*in.Label)
	}
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if in.MaxDevices != nil {
		if *in.MaxDevices < 1 {
			return nil, fmt.Errorf("%w: max_devices must be at least 1", ErrInvalidProxy)
		}
		count, err := s.repo.CountAssignments(ctx, id)
		if err != nil {
			return nil, err
		}
		if int64(*in.MaxDevices) < count {
			return nil, fmt.Errorf("%w (%d < %d)", ErrCapacityBelowAssigned, *in.MaxDevices, count)
		}
		maxDevices = *in.MaxDevices
	}
	protocol, host, port, err = validateProxyFields(protocol, host, port)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{
		"label":        label,
		"protocol":     protocol,
		"host":         host,
		"port":         port,
		"username":     username,
		"password_enc": passwordEnc,
		"max_devices":  maxDevices,
		"enabled":      enabled,
	}
	if err := s.repo.Update(ctx, id, updates); err != nil {
		return nil, err
	}

	proxyChanged := protocol != old.Protocol || host != old.Host || port != old.Port ||
		username != old.Username || passwordEnc != old.PasswordEnc
	if proxyChanged && s.instances != nil {
		ids, err := s.repo.ListAssignedInstances(ctx, id)
		if err != nil {
			return nil, err
		}
		proxyJSON, err := buildInstanceProxyJSON(protocol, host, port, username, passwordEnc)
		if err != nil {
			return nil, err
		}
		for _, instanceID := range ids {
			if err := s.instances.UpdateProxy(instanceID, proxyJSON); err != nil {
				return nil, err
			}
		}
	}

	updated, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrEntryNotFound
	}
	view := toView(updated)
	return &view, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	err := s.repo.Delete(ctx, id)
	if errors.Is(err, proxy_pool_repository.ErrEntryInUse) {
		return ErrEntryInUse
	}
	if errors.Is(err, proxy_pool_repository.ErrEntryNotFound) {
		return ErrEntryNotFound
	}
	return err
}

// Release clears the pool slot held by an instance and its saved proxy. The
// next connect assigns a pool proxy again. Admin release endpoint.
func (s *Service) Release(ctx context.Context, instanceID string) error {
	released, err := s.repo.Release(ctx, instanceID)
	if err != nil {
		return err
	}
	if !released {
		return ErrAssignmentNotFound
	}
	inst, err := s.instances.GetInstanceByID(instanceID)
	if err != nil {
		// The slot is freed even if the row vanished; nothing to clear then.
		return nil
	}
	if inst != nil {
		if err := s.instances.UpdateProxy(instanceID, ""); err != nil {
			return err
		}
	}
	return nil
}

// EnsureAssigned assigns a sticky pool proxy to an instance that has no
// explicit proxy and no existing assignment. Pool assignment wins over the
// global env only when the instance was created with no explicit proxy; a
// non-empty per-instance proxy is never touched. When every enabled entry is
// full, fallback=direct leaves the instance direct (nothing saved, so a later
// connect tries again), while the default block returns ErrPoolExhausted.
func (s *Service) EnsureAssigned(ctx context.Context, instance *instance_model.Instance) (*AssignmentResult, error) {
	if s == nil || instance == nil || instance.Id == "" {
		return nil, nil
	}
	// A deployment-wide PROXY_HOST proxy is the existing operator-configured
	// default; keep it ahead of the pool so upgrades do not move traffic.
	if s.config != nil && strings.TrimSpace(s.config.ProxyHost) != "" {
		return nil, nil
	}
	assignment, err := s.repo.GetAssignment(ctx, instance.Id)
	if err != nil {
		return nil, err
	}
	if assignment != nil {
		entry, err := s.repo.Get(ctx, assignment.ProxyID)
		if err != nil {
			return nil, err
		}
		if entry != nil {
			proxyJSON, err := buildInstanceProxyJSON(entry.Protocol, entry.Host, entry.Port, entry.Username, entry.PasswordEnc)
			if err != nil {
				return nil, err
			}
			if instance.Proxy != proxyJSON {
				if err := s.instances.UpdateProxy(instance.Id, proxyJSON); err != nil {
					return nil, err
				}
				instance.Proxy = proxyJSON
			}
			return &AssignmentResult{ProxyID: entry.ID, ProxyJSON: proxyJSON, Assigned: true}, nil
		}
		if _, err := s.repo.Release(ctx, instance.Id); err != nil {
			return nil, err
		}
	}

	if hasExplicitProxy(instance.Proxy) {
		return nil, nil
	}

	entry, err := s.repo.AssignLeastLoaded(ctx, instance.Id)
	if err != nil {
		if errors.Is(err, proxy_pool_repository.ErrPoolExhausted) {
			if s.fallback == "direct" {
				return nil, nil
			}
			return nil, ErrPoolExhausted
		}
		return nil, err
	}
	if entry == nil {
		return nil, nil
	}
	proxyJSON, err := buildInstanceProxyJSON(entry.Protocol, entry.Host, entry.Port, entry.Username, entry.PasswordEnc)
	if err != nil {
		_, _ = s.repo.Release(ctx, instance.Id)
		return nil, err
	}
	if err := s.instances.UpdateProxy(instance.Id, proxyJSON); err != nil {
		// Do not hold a pool slot for an instance whose row was not updated.
		_, _ = s.repo.Release(ctx, instance.Id)
		return nil, err
	}
	instance.Proxy = proxyJSON
	return &AssignmentResult{ProxyID: entry.ID, ProxyJSON: proxyJSON, Assigned: true}, nil
}

// ReleaseAssignment frees an instance's pool slot without clearing the proxy
// column. Used by explicit SetProxy/RemoveProxy/Delete flows in instance_service.
func (s *Service) ReleaseAssignment(ctx context.Context, instanceID string) (bool, error) {
	if s == nil || instanceID == "" {
		return false, nil
	}
	return s.repo.Release(ctx, instanceID)
}

func (s *Service) encryptPassword(password string) (string, error) {
	key, err := s.encryptionKey()
	if err != nil {
		return "", err
	}
	enc := s.encryptTest
	if enc == nil {
		enc = webhooksign.Encrypt
	}
	return enc(key, password)
}

func (s *Service) encryptionKey() ([]byte, error) {
	if s.config != nil {
		if len(s.config.DataEncryptionKey) > 0 {
			return s.config.DataEncryptionKey, nil
		}
		if strings.TrimSpace(s.config.GlobalApiKey) != "" {
			return webhooksign.DeriveWebhookHMACEncryptionKey("", s.config.GlobalApiKey)
		}
	}
	return nil, errors.New("no encryption key configured for proxy credentials")
}

func parseProxyURL(raw string) (protocol, host, port, username, password string, err error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", "", "", "", fmt.Errorf("%w: proxy_url must be scheme://host:port", ErrInvalidProxy)
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	switch scheme {
	case "http", "https", "socks5":
	default:
		return "", "", "", "", "", fmt.Errorf("%w: proxy protocol must be http, https or socks5", ErrInvalidProxy)
	}
	host = u.Hostname()
	port = u.Port()
	if host == "" || port == "" {
		return "", "", "", "", "", fmt.Errorf("%w: proxy_url must include host and port", ErrInvalidProxy)
	}
	if u.User != nil {
		username = u.User.Username()
		password, _ = u.User.Password()
	}
	return scheme, host, port, username, password, nil
}

func validateProxyFields(protocol, host, port string) (string, string, string, error) {
	if host == "" {
		return "", "", "", fmt.Errorf("%w: host is required", ErrInvalidProxy)
	}
	if port == "" {
		return "", "", "", fmt.Errorf("%w: port is required", ErrInvalidProxy)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", "", "", fmt.Errorf("%w: port must be between 1 and 65535", ErrInvalidProxy)
	}
	protocol = utils.NormalizeProxyProtocol(protocol, port)
	switch protocol {
	case "http", "https", "socks5":
	default:
		return "", "", "", fmt.Errorf("%w: proxy protocol must be http, https or socks5", ErrInvalidProxy)
	}
	return protocol, host, port, nil
}

func toView(e *proxy_pool_model.ProxyPoolEntry) EntryView {
	view := EntryView{
		ID:            e.ID,
		Label:         e.Label,
		ProxyURL:      maskedProxyURL(e),
		MaxDevices:    e.MaxDevices,
		Enabled:       e.Enabled,
		AssignedCount: e.AssignedCount,
		HasPassword:   e.PasswordEnc != "",
	}
	if !e.CreatedAt.IsZero() {
		view.CreatedAt = e.CreatedAt.UTC().Format(time.RFC3339)
	}
	if !e.UpdatedAt.IsZero() {
		view.UpdatedAt = e.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return view
}

func maskedProxyURL(e *proxy_pool_model.ProxyPoolEntry) string {
	if e == nil {
		return ""
	}
	scheme := utils.NormalizeProxyProtocol(e.Protocol, e.Port)
	u := &url.URL{Scheme: scheme, Host: net.JoinHostPort(e.Host, e.Port)}
	if e.Username != "" {
		if e.PasswordEnc != "" {
			u.User = url.UserPassword(e.Username, "xxxxx")
		} else {
			u.User = url.User(e.Username)
		}
	}
	return u.String()
}

type instanceProxyJSON struct {
	Protocol    string `json:"protocol,omitempty"`
	Port        string `json:"port"`
	Username    string `json:"username,omitempty"`
	Host        string `json:"host"`
	PasswordEnc string `json:"password_enc,omitempty"`
}

func buildInstanceProxyJSON(protocol, host, port, username, passwordEnc string) (string, error) {
	b, err := json.Marshal(instanceProxyJSON{
		Protocol:    utils.NormalizeProxyProtocol(protocol, port),
		Host:        host,
		Port:        port,
		Username:    username,
		PasswordEnc: passwordEnc,
	})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func hasExplicitProxy(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return false
	}
	var cfg struct {
		Host string `json:"host"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		// A malformed operator-provided config must not be silently replaced.
		return true
	}
	return strings.TrimSpace(cfg.Host) != ""
}
