package aiagent_model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Supported providers. "openai" covers every OpenAI-compatible chat completions
// API (OpenAI, Groq, OpenRouter, Ollama, vLLM, LM Studio); "dify" talks to a
// Dify chat app; "webhook" posts the message to an HTTP endpoint such as an
// n8n workflow or agent and forwards the JSON/text reply.
const (
	ProviderOpenAI  = "openai"
	ProviderDify    = "dify"
	ProviderFlowise = "flowise"
	ProviderWebhook = "webhook"
)

// IsSupportedProvider reports whether provider is one of the implemented ones.
func IsSupportedProvider(provider string) bool {
	switch provider {
	case ProviderOpenAI, ProviderDify, ProviderFlowise, ProviderWebhook:
		return true
	}
	return false
}

// AIConfig is the per-instance AI agent configuration. One config per instance:
// the provider can be switched without creating another row.
type AIConfig struct {
	Id         string `json:"id" gorm:"type:uuid;primaryKey" example:"11111111-2222-3333-4444-555555555555"`
	InstanceID string `json:"instanceId" gorm:"column:instance_id;not null;uniqueIndex:uni_ai_configs_instance" example:"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"`

	Enabled  bool   `json:"enabled" gorm:"not null;default:true" example:"true"`
	Provider string `json:"provider" gorm:"not null;default:'openai'" example:"openai"`
	Name     string `json:"name" example:"Atendimento com IA"`
	BaseURL  string `json:"baseUrl" gorm:"column:base_url;not null;default:''" example:"https://api.openai.com/v1"`
	// APIKey is AES-GCM encrypted and never serialized.
	APIKey string `json:"-" gorm:"column:api_key;type:text;not null;default:''"`

	Model           string  `json:"model" gorm:"not null;default:''" example:"gpt-4o-mini"`
	SystemPrompt    string  `json:"systemPrompt" gorm:"column:system_prompt;type:text;not null;default:''"`
	ContextMessages int     `json:"contextMessages" gorm:"column:context_messages;not null;default:12" example:"12"`
	Temperature     float64 `json:"temperature" gorm:"not null;default:0.7" example:"0.7"`
	MaxTokens       int     `json:"maxTokens" gorm:"column:max_tokens;not null;default:0" example:"0"`
	TimeoutMs       int     `json:"timeoutMs" gorm:"column:timeout_ms;not null;default:30000" example:"30000"`
	IgnoreGroups    bool    `json:"ignoreGroups" gorm:"column:ignore_groups;not null;default:true" example:"true"`

	CreatedAt time.Time `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updatedAt" gorm:"autoUpdateTime"`
}

func (m *AIConfig) BeforeCreate(tx *gorm.DB) (err error) {
	if m.Id == "" {
		m.Id = uuid.New().String()
	}
	return
}

// AISession stores provider state per WhatsApp chat: OpenAI-compatible message
// history, or the Dify conversation id. Dify/webhook sessions may have no
// history; webhook providers do not need a session row at all.
type AISession struct {
	Id             string    `json:"id" gorm:"type:uuid;primaryKey"`
	InstanceID     string    `json:"instanceId" gorm:"column:instance_id;not null;uniqueIndex:uni_ai_sessions_chat,priority:1"`
	RemoteJid      string    `json:"remoteJid" gorm:"column:remote_jid;not null;uniqueIndex:uni_ai_sessions_chat,priority:2"`
	ConversationID string    `json:"conversationId" gorm:"column:conversation_id;type:text;not null;default:''"`
	History        string    `json:"history,omitempty" gorm:"type:text;not null;default:''"`
	CreatedAt      time.Time `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt      time.Time `json:"updatedAt" gorm:"autoUpdateTime"`
}

func (m *AISession) BeforeCreate(tx *gorm.DB) (err error) {
	if m.Id == "" {
		m.Id = uuid.New().String()
	}
	return
}

// AIConfigRequest is the create/update body. Pointer fields distinguish
// "omitted" from zero values; APIKey empty on update keeps the stored secret.
type AIConfigRequest struct {
	Enabled         *bool    `json:"enabled"`
	Provider        string   `json:"provider"`
	Name            string   `json:"name"`
	BaseURL         string   `json:"baseUrl"`
	APIKey          string   `json:"apiKey"`
	Model           string   `json:"model"`
	SystemPrompt    *string  `json:"systemPrompt"`
	ContextMessages *int     `json:"contextMessages"`
	Temperature     *float64 `json:"temperature"`
	MaxTokens       *int     `json:"maxTokens"`
	TimeoutMs       *int     `json:"timeoutMs"`
	IgnoreGroups    *bool    `json:"ignoreGroups"`
}

type AIConfigResponse struct {
	Id               string    `json:"id"`
	InstanceID       string    `json:"instanceId"`
	Enabled          bool      `json:"enabled"`
	Provider         string    `json:"provider"`
	Name             string    `json:"name"`
	BaseURL          string    `json:"baseUrl"`
	APIKeyConfigured bool      `json:"apiKeyConfigured"`
	Model            string    `json:"model"`
	SystemPrompt     string    `json:"systemPrompt"`
	ContextMessages  int       `json:"contextMessages"`
	Temperature      float64   `json:"temperature"`
	MaxTokens        int       `json:"maxTokens"`
	TimeoutMs        int       `json:"timeoutMs"`
	IgnoreGroups     bool      `json:"ignoreGroups"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

func ToResponse(c *AIConfig) *AIConfigResponse {
	if c == nil {
		return nil
	}
	return &AIConfigResponse{
		Id:               c.Id,
		InstanceID:       c.InstanceID,
		Enabled:          c.Enabled,
		Provider:         c.Provider,
		Name:             c.Name,
		BaseURL:          c.BaseURL,
		APIKeyConfigured: c.APIKey != "",
		Model:            c.Model,
		SystemPrompt:     c.SystemPrompt,
		ContextMessages:  c.ContextMessages,
		Temperature:      c.Temperature,
		MaxTokens:        c.MaxTokens,
		TimeoutMs:        c.TimeoutMs,
		IgnoreGroups:     c.IgnoreGroups,
		CreatedAt:        c.CreatedAt,
		UpdatedAt:        c.UpdatedAt,
	}
}
