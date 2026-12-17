package aiagent_service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	aiagent_model "github.com/wamux-dev/wamux/pkg/aiagent/model"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
)

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func parseOpenAIHistory(raw string) []openAIMessage {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var history []openAIMessage
	if err := json.Unmarshal([]byte(raw), &history); err != nil {
		return nil
	}
	return history
}

func openAIEndpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

func contentToText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	// Some OpenAI-compatible providers return an array of content parts.
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, part := range parts {
			if part.Text != "" {
				b.WriteString(part.Text)
			}
		}
		return b.String()
	}
	return ""
}

func (s *aiService) askOpenAI(
	ctx context.Context,
	cfg *aiagent_model.AIConfig,
	apiKey string,
	instance *instance_model.Instance,
	remoteJid, content string,
) (string, error) {
	limit := cfg.ContextMessages
	var session *aiagent_model.AISession
	var history []openAIMessage
	if limit > 0 {
		var err error
		session, err = s.repo.GetSessionByRemoteJid(instance.Id, remoteJid)
		if err != nil {
			return "", fmt.Errorf("session lookup: %w", err)
		}
		if session != nil {
			history = parseOpenAIHistory(session.History)
		}
	}

	messages := make([]openAIMessage, 0, len(history)+2)
	if strings.TrimSpace(cfg.SystemPrompt) != "" {
		messages = append(messages, openAIMessage{Role: "system", Content: cfg.SystemPrompt})
	}
	messages = append(messages, history...)
	messages = append(messages, openAIMessage{Role: "user", Content: content})

	payload := map[string]any{
		"model":    cfg.Model,
		"messages": messages,
	}
	if cfg.Temperature >= 0 {
		payload["temperature"] = cfg.Temperature
	}
	if cfg.MaxTokens > 0 {
		payload["max_tokens"] = cfg.MaxTokens
	}

	raw, err := s.postJSON(ctx, openAIEndpoint(cfg.BaseURL), apiKey, payload)
	if err != nil {
		return "", err
	}
	var resp struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
			Text string `json:"text"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", nil
	}
	answer := strings.TrimSpace(contentToText(resp.Choices[0].Message.Content))
	if answer == "" {
		answer = strings.TrimSpace(resp.Choices[0].Text)
	}
	if answer == "" {
		return "", nil
	}

	if limit > 0 {
		history = append(history,
			openAIMessage{Role: "user", Content: content},
			openAIMessage{Role: "assistant", Content: answer},
		)
		if len(history) > limit {
			history = history[len(history)-limit:]
		}
		encoded, err := json.Marshal(history)
		if err != nil {
			return answer, nil
		}
		if session == nil {
			session = &aiagent_model.AISession{
				InstanceID: instance.Id,
				RemoteJid:  remoteJid,
			}
		}
		session.History = string(encoded)
		if err := s.repo.UpsertSession(session); err != nil {
			s.log(instance.Id).LogWarn("[%s] ai: could not persist conversation history: %v", instance.Id, err)
		}
	}
	return answer, nil
}

func difyEndpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	switch {
	case strings.HasSuffix(base, "/chat-messages"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/chat-messages"
	default:
		return base + "/v1/chat-messages"
	}
}

func (s *aiService) askDify(
	ctx context.Context,
	cfg *aiagent_model.AIConfig,
	apiKey string,
	instance *instance_model.Instance,
	remoteJid, content string,
) (string, error) {
	session, err := s.repo.GetSessionByRemoteJid(instance.Id, remoteJid)
	if err != nil {
		return "", fmt.Errorf("session lookup: %w", err)
	}
	payload := map[string]any{
		"inputs":        map[string]any{},
		"query":         content,
		"response_mode": "blocking",
		"user":          remoteJid,
	}
	if session != nil && session.ConversationID != "" {
		payload["conversation_id"] = session.ConversationID
	}
	raw, err := s.postJSON(ctx, difyEndpoint(cfg.BaseURL), apiKey, payload)
	if err != nil {
		return "", err
	}
	var resp struct {
		Answer         string `json:"answer"`
		ConversationID string `json:"conversation_id"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if resp.ConversationID != "" {
		if session == nil {
			session = &aiagent_model.AISession{
				InstanceID: instance.Id,
				RemoteJid:  remoteJid,
			}
		}
		session.ConversationID = resp.ConversationID
		if err := s.repo.UpsertSession(session); err != nil {
			s.log(instance.Id).LogWarn("[%s] ai: could not persist dify conversation id: %v", instance.Id, err)
		}
	}
	return resp.Answer, nil
}

// flowiseEndpoint builds the Flowise prediction URL. A baseUrl that already
// contains /prediction is used as-is; otherwise the chatflow ID (model field)
// is appended under /api/v1/prediction/<id>.
func flowiseEndpoint(base, chatflowID string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.Contains(strings.ToLower(base), "/prediction") {
		return base
	}
	id := url.PathEscape(strings.TrimSpace(chatflowID))
	if strings.HasSuffix(strings.ToLower(base), "/api/v1") {
		return base + "/prediction/" + id
	}
	return base + "/api/v1/prediction/" + id
}

func (s *aiService) askFlowise(
	ctx context.Context,
	cfg *aiagent_model.AIConfig,
	apiKey string,
	instance *instance_model.Instance,
	remoteJid, content string,
) (string, error) {
	payload := map[string]any{"question": content}
	// Flowise keeps conversation memory server-side keyed by sessionId; reuse
	// the same instance:chat key the other providers use.
	if cfg.ContextMessages > 0 {
		payload["overrideConfig"] = map[string]any{
			"sessionId": instance.Id + ":" + remoteJid,
		}
	}
	if strings.TrimSpace(cfg.SystemPrompt) != "" {
		payload["overrideConfig"].(map[string]any)["systemMessage"] = cfg.SystemPrompt
	}
	raw, err := s.postJSON(ctx, flowiseEndpoint(cfg.BaseURL, cfg.Model), apiKey, payload)
	if err != nil {
		return "", err
	}
	return extractWebhookReply(raw), nil
}

func (s *aiService) askWebhook(
	ctx context.Context,
	cfg *aiagent_model.AIConfig,
	apiKey string,
	instance *instance_model.Instance,
	remoteJid, pushName, content string,
) (string, error) {
	payload := map[string]any{
		"instanceId":   instance.Id,
		"instanceName": instance.Name,
		"remoteJid":    remoteJid,
		"pushName":     pushName,
		"message":      content,
		"sessionId":    instance.Id + ":" + remoteJid,
	}
	raw, err := s.postJSON(ctx, cfg.BaseURL, apiKey, payload)
	if err != nil {
		return "", err
	}
	return extractWebhookReply(raw), nil
}

var preferredReplyKeys = []string{"reply", "text", "message", "output", "answer", "response", "result", "content"}

func findReplyValue(value any, depth int) string {
	if depth > 4 {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.TrimSpace(findReplyValue(item, depth+1)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		for _, key := range preferredReplyKeys {
			if child, ok := v[key]; ok {
				if s := strings.TrimSpace(findReplyValue(child, depth+1)); s != "" {
					return s
				}
			}
		}
		for _, child := range v {
			if s := strings.TrimSpace(findReplyValue(child, depth+1)); s != "" {
				return s
			}
		}
	}
	return ""
}

// extractWebhookReply accepts a plain text response or JSON in the common
// shapes agents return: {"reply":"..."}, {"output":"..."}, {"data":{...}} or
// n8n-style arrays. Key preference avoids accidentally returning metadata.
func extractWebhookReply(raw []byte) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
		if s, ok := parsed.(string); ok {
			return s
		}
		return findReplyValue(parsed, 0)
	}
	return trimmed
}
