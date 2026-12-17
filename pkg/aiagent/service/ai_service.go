package aiagent_service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	aiagent_model "github.com/wamux-dev/wamux/pkg/aiagent/model"
	aiagent_repository "github.com/wamux-dev/wamux/pkg/aiagent/repository"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

const (
	aiHTTPTimeout     = 2 * time.Minute
	aiMaxResponseSize = 1 << 20 // 1 MiB
	defaultTimeoutMs  = 30000
	defaultContext    = 12
	defaultTemp       = 0.7
)

var (
	ErrConfigNotFound = errors.New("ai config not found")
	ErrConfigExists   = errors.New("ai config already exists for this instance")
)

type AIService interface {
	ProcessMessage(instance *instance_model.Instance, remoteJid, pushName, content string, fromMe bool)

	CreateConfig(instanceID string, req *aiagent_model.AIConfigRequest) (*aiagent_model.AIConfigResponse, error)
	GetConfig(instanceID string) (*aiagent_model.AIConfigResponse, error)
	UpdateConfig(instanceID, id string, req *aiagent_model.AIConfigRequest) (*aiagent_model.AIConfigResponse, error)
	DeleteConfig(instanceID, id string) error
	ListSessions(instanceID string) ([]aiagent_model.AISession, error)
	DeleteSession(instanceID, id string) error
}

type aiService struct {
	repo          aiagent_repository.AIRepository
	sendService   send_service.SendService
	config        *config.Config
	loggerWrapper *logger_wrapper.LoggerManager
	httpClient    *http.Client
}

func NewAIService(
	repo aiagent_repository.AIRepository,
	sendService send_service.SendService,
	cfg *config.Config,
	loggerWrapper *logger_wrapper.LoggerManager,
) AIService {
	return &aiService{
		repo:          repo,
		sendService:   sendService,
		config:        cfg,
		loggerWrapper: loggerWrapper,
		httpClient:    ssrf.Integrations().Client(aiHTTPTimeout),
	}
}

func (s *aiService) log(instanceID string) *logger_wrapper.Logger {
	return s.loggerWrapper.GetLogger(instanceID)
}

func (s *aiService) encKey() []byte {
	if s.config == nil {
		return nil
	}
	if len(s.config.DataEncryptionKey) > 0 {
		return s.config.DataEncryptionKey
	}
	return s.config.WebhookHmacEncryptionKey
}

func (s *aiService) encrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	return webhooksign.Encrypt(s.encKey(), value)
}

func (s *aiService) decrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	return webhooksign.Decrypt(s.encKey(), value)
}

func normalizeProvider(value string, fallback string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return fallback
	}
	return value
}

func validateAIURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("baseUrl must be a valid http(s) URL")
	}
	return nil
}

func validateAIConfig(cfg *aiagent_model.AIConfig, apiKeyConfigured bool) error {
	if !aiagent_model.IsSupportedProvider(cfg.Provider) {
		return fmt.Errorf("unsupported provider %q (want openai, dify, flowise or webhook)", cfg.Provider)
	}
	if err := validateAIURL(cfg.BaseURL); err != nil {
		return err
	}
	switch cfg.Provider {
	case aiagent_model.ProviderOpenAI:
		if strings.TrimSpace(cfg.Model) == "" {
			return errors.New("model is required for the openai provider")
		}
	case aiagent_model.ProviderDify:
		if !apiKeyConfigured {
			return errors.New("apiKey is required for the dify provider")
		}
	case aiagent_model.ProviderFlowise:
		// Flowise accepts either a full prediction URL or base URL + chatflow ID
		// in the model field. API key is optional for private/self-hosted setups.
		if strings.TrimSpace(cfg.Model) == "" && !strings.Contains(strings.ToLower(cfg.BaseURL), "/prediction") {
			return errors.New("model (chatflow ID) is required for the flowise provider unless baseUrl already ends in /prediction/...")
		}
	}
	return nil
}

func applyAIRequestDefaults(cfg *aiagent_model.AIConfig) {
	if cfg.Provider == "" {
		cfg.Provider = aiagent_model.ProviderOpenAI
	}
	if cfg.Provider == aiagent_model.ProviderOpenAI && strings.TrimSpace(cfg.BaseURL) == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.ContextMessages < 0 {
		cfg.ContextMessages = 0
	}
	if cfg.ContextMessages > 100 {
		cfg.ContextMessages = 100
	}
	if cfg.Temperature < 0 {
		cfg.Temperature = 0
	}
	if cfg.Temperature > 2 {
		cfg.Temperature = 2
	}
	if cfg.MaxTokens < 0 {
		cfg.MaxTokens = 0
	}
	if cfg.TimeoutMs <= 0 {
		cfg.TimeoutMs = defaultTimeoutMs
	}
	if cfg.TimeoutMs > 120000 {
		cfg.TimeoutMs = 120000
	}
}

func (s *aiService) CreateConfig(instanceID string, req *aiagent_model.AIConfigRequest) (*aiagent_model.AIConfigResponse, error) {
	existing, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrConfigExists
	}
	if req == nil {
		req = &aiagent_model.AIConfigRequest{}
	}
	cfg := &aiagent_model.AIConfig{
		InstanceID:      instanceID,
		Enabled:         true,
		Provider:        aiagent_model.ProviderOpenAI,
		ContextMessages: defaultContext,
		Temperature:     defaultTemp,
		TimeoutMs:       defaultTimeoutMs,
		IgnoreGroups:    true,
	}
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	cfg.Provider = normalizeProvider(req.Provider, cfg.Provider)
	cfg.Name = strings.TrimSpace(req.Name)
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	cfg.Model = strings.TrimSpace(req.Model)
	if req.SystemPrompt != nil {
		cfg.SystemPrompt = *req.SystemPrompt
	}
	if req.ContextMessages != nil {
		cfg.ContextMessages = *req.ContextMessages
	}
	if req.Temperature != nil {
		cfg.Temperature = *req.Temperature
	}
	if req.MaxTokens != nil {
		cfg.MaxTokens = *req.MaxTokens
	}
	if req.TimeoutMs != nil {
		cfg.TimeoutMs = *req.TimeoutMs
	}
	if req.IgnoreGroups != nil {
		cfg.IgnoreGroups = *req.IgnoreGroups
	}
	applyAIRequestDefaults(cfg)
	if err := validateAIConfig(cfg, strings.TrimSpace(req.APIKey) != ""); err != nil {
		return nil, err
	}
	enc, err := s.encrypt(req.APIKey)
	if err != nil {
		return nil, err
	}
	cfg.APIKey = enc
	if err := s.repo.CreateConfig(cfg); err != nil {
		return nil, err
	}
	return aiagent_model.ToResponse(cfg), nil
}

func (s *aiService) GetConfig(instanceID string) (*aiagent_model.AIConfigResponse, error) {
	cfg, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, ErrConfigNotFound
	}
	return aiagent_model.ToResponse(cfg), nil
}

func (s *aiService) UpdateConfig(instanceID, id string, req *aiagent_model.AIConfigRequest) (*aiagent_model.AIConfigResponse, error) {
	cfg, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return nil, err
	}
	if cfg == nil || cfg.Id != id {
		return nil, ErrConfigNotFound
	}
	if req == nil {
		req = &aiagent_model.AIConfigRequest{}
	}
	merged := *cfg
	updates := map[string]interface{}{}
	if req.Enabled != nil {
		merged.Enabled = *req.Enabled
		updates["enabled"] = *req.Enabled
	}
	if strings.TrimSpace(req.Provider) != "" {
		merged.Provider = normalizeProvider(req.Provider, merged.Provider)
		updates["provider"] = merged.Provider
	}
	if strings.TrimSpace(req.Name) != "" {
		merged.Name = strings.TrimSpace(req.Name)
		updates["name"] = merged.Name
	}
	if strings.TrimSpace(req.BaseURL) != "" {
		merged.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		updates["base_url"] = merged.BaseURL
	}
	if strings.TrimSpace(req.Model) != "" {
		merged.Model = strings.TrimSpace(req.Model)
		updates["model"] = merged.Model
	}
	if req.SystemPrompt != nil {
		merged.SystemPrompt = *req.SystemPrompt
		updates["system_prompt"] = merged.SystemPrompt
	}
	if req.ContextMessages != nil {
		merged.ContextMessages = *req.ContextMessages
		updates["context_messages"] = merged.ContextMessages
	}
	if req.Temperature != nil {
		merged.Temperature = *req.Temperature
		updates["temperature"] = merged.Temperature
	}
	if req.MaxTokens != nil {
		merged.MaxTokens = *req.MaxTokens
		updates["max_tokens"] = merged.MaxTokens
	}
	if req.TimeoutMs != nil {
		merged.TimeoutMs = *req.TimeoutMs
		updates["timeout_ms"] = merged.TimeoutMs
	}
	if req.IgnoreGroups != nil {
		merged.IgnoreGroups = *req.IgnoreGroups
		updates["ignore_groups"] = *req.IgnoreGroups
	}
	applyAIRequestDefaults(&merged)
	if err := validateAIConfig(&merged, merged.APIKey != "" || req.APIKey != ""); err != nil {
		return nil, err
	}
	if req.APIKey != "" {
		enc, err := s.encrypt(req.APIKey)
		if err != nil {
			return nil, err
		}
		updates["api_key"] = enc
	}
	if len(updates) > 0 {
		if err := s.repo.UpdateConfig(id, updates); err != nil {
			return nil, err
		}
	}
	return s.GetConfig(instanceID)
}

func (s *aiService) DeleteConfig(instanceID, id string) error {
	cfg, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return err
	}
	if cfg == nil || cfg.Id != id {
		return ErrConfigNotFound
	}
	return s.repo.DeleteConfig(instanceID, id)
}

func (s *aiService) ListSessions(instanceID string) ([]aiagent_model.AISession, error) {
	return s.repo.ListSessions(instanceID)
}

func (s *aiService) DeleteSession(instanceID, id string) error {
	return s.repo.DeleteSession(instanceID, id)
}

// ProcessMessage resolves the instance's active AI config, asks the configured
// provider for a reply and sends it back through the normal send router.
// Failures are logged and never propagated into WhatsApp event processing.
func (s *aiService) ProcessMessage(instance *instance_model.Instance, remoteJid, pushName, content string, fromMe bool) {
	if instance == nil || fromMe || strings.TrimSpace(content) == "" {
		return
	}
	if remoteJid == "" || strings.Contains(remoteJid, "@broadcast") || strings.Contains(remoteJid, "@newsletter") {
		return
	}
	cfg, err := s.repo.GetActiveConfig(instance.Id)
	if err != nil {
		s.log(instance.Id).LogError("[%s] ai: config lookup: %v", instance.Id, err)
		return
	}
	if cfg == nil {
		return
	}
	if cfg.IgnoreGroups && strings.HasSuffix(remoteJid, "@g.us") {
		return
	}
	apiKey, err := s.decrypt(cfg.APIKey)
	if err != nil {
		s.log(instance.Id).LogError("[%s] ai: decrypt api key: %v", instance.Id, err)
		return
	}
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = defaultTimeoutMs * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var answer string
	switch cfg.Provider {
	case aiagent_model.ProviderOpenAI:
		answer, err = s.askOpenAI(ctx, cfg, apiKey, instance, remoteJid, content)
	case aiagent_model.ProviderDify:
		answer, err = s.askDify(ctx, cfg, apiKey, instance, remoteJid, content)
	case aiagent_model.ProviderFlowise:
		answer, err = s.askFlowise(ctx, cfg, apiKey, instance, remoteJid, content)
	case aiagent_model.ProviderWebhook:
		answer, err = s.askWebhook(ctx, cfg, apiKey, instance, remoteJid, pushName, content)
	default:
		err = fmt.Errorf("unsupported provider %q", cfg.Provider)
	}
	if err != nil {
		s.log(instance.Id).LogError("[%s] ai: %s request failed: %v", instance.Id, cfg.Provider, err)
		return
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return
	}
	if _, err := s.sendService.SendText(&send_service.TextStruct{
		Number: numberFromJid(remoteJid),
		Text:   answer,
	}, instance); err != nil {
		s.log(instance.Id).LogError("[%s] ai: send reply to %s: %v", instance.Id, remoteJid, err)
	}
}

// numberFromJid mirrors the Typebot integration: @lid JIDs are passed whole,
// phone JIDs contribute just the user part.
func numberFromJid(remoteJid string) string {
	if strings.Contains(remoteJid, "@lid") {
		return remoteJid
	}
	if i := strings.Index(remoteJid, "@"); i >= 0 {
		return remoteJid[:i]
	}
	return remoteJid
}

// postJSON sends one JSON request and returns the bounded response body. API
// errors include the status code and provider error message when present,
// never the message content.
func (s *aiService) postJSON(ctx context.Context, endpoint, apiKey string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, aiMaxResponseSize))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("provider responded %d%s", resp.StatusCode, providerErrorDetail(raw))
	}
	return raw, nil
}

// providerErrorDetail extracts a short provider error message without echoing
// arbitrary content (used only in logs).
func providerErrorDetail(raw []byte) string {
	var parsed struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return ""
	}
	msg := parsed.Message
	if len(parsed.Error) > 0 {
		var s string
		if json.Unmarshal(parsed.Error, &s) == nil && s != "" {
			msg = s
		} else {
			var obj struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(parsed.Error, &obj) == nil && obj.Message != "" {
				msg = obj.Message
			}
		}
	}
	msg = strings.TrimSpace(msg)
	if len(msg) > 200 {
		msg = msg[:200]
	}
	if msg == "" {
		return ""
	}
	return ": " + msg
}
