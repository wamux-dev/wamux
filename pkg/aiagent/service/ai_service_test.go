package aiagent_service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	aiagent_model "github.com/wamux-dev/wamux/pkg/aiagent/model"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

type fakeAIRepo struct {
	mu       sync.Mutex
	cfg      *aiagent_model.AIConfig
	sessions map[string]*aiagent_model.AISession
}

func newFakeAIRepo() *fakeAIRepo {
	return &fakeAIRepo{sessions: map[string]*aiagent_model.AISession{}}
}

func (r *fakeAIRepo) GetConfigByInstance(string) (*aiagent_model.AIConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cfg == nil {
		return nil, nil
	}
	copied := *r.cfg
	return &copied, nil
}

func (r *fakeAIRepo) GetActiveConfig(string) (*aiagent_model.AIConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cfg == nil || !r.cfg.Enabled {
		return nil, nil
	}
	copied := *r.cfg
	return &copied, nil
}

func (r *fakeAIRepo) CreateConfig(cfg *aiagent_model.AIConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *cfg
	r.cfg = &copied
	return nil
}

func (r *fakeAIRepo) UpdateConfig(id string, updates map[string]interface{}) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cfg == nil || r.cfg.Id != id {
		return nil
	}
	for k, v := range updates {
		switch k {
		case "enabled":
			r.cfg.Enabled = v.(bool)
		case "provider":
			r.cfg.Provider = v.(string)
		case "name":
			r.cfg.Name = v.(string)
		case "base_url":
			r.cfg.BaseURL = v.(string)
		case "api_key":
			r.cfg.APIKey = v.(string)
		case "model":
			r.cfg.Model = v.(string)
		case "system_prompt":
			r.cfg.SystemPrompt = v.(string)
		case "context_messages":
			r.cfg.ContextMessages = v.(int)
		case "temperature":
			r.cfg.Temperature = v.(float64)
		case "max_tokens":
			r.cfg.MaxTokens = v.(int)
		case "timeout_ms":
			r.cfg.TimeoutMs = v.(int)
		case "ignore_groups":
			r.cfg.IgnoreGroups = v.(bool)
		}
	}
	return nil
}

func (r *fakeAIRepo) DeleteConfig(_, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfg = nil
	r.sessions = map[string]*aiagent_model.AISession{}
	return nil
}

func (r *fakeAIRepo) GetSessionByRemoteJid(_, jid string) (*aiagent_model.AISession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.sessions[jid]
	if s == nil {
		return nil, nil
	}
	copied := *s
	return &copied, nil
}

func (r *fakeAIRepo) UpsertSession(session *aiagent_model.AISession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := *session
	r.sessions[session.RemoteJid] = &copied
	return nil
}

func (r *fakeAIRepo) ListSessions(string) ([]aiagent_model.AISession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]aiagent_model.AISession, 0, len(r.sessions))
	for _, s := range r.sessions {
		out = append(out, *s)
	}
	return out, nil
}

func (r *fakeAIRepo) DeleteSession(_, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, s := range r.sessions {
		if s.Id == id {
			delete(r.sessions, k)
		}
	}
	return nil
}

type fakeAISender struct {
	send_service.SendService
	mu   sync.Mutex
	text *send_service.TextStruct
	sent []string
}

func (f *fakeAISender) SendText(d *send_service.TextStruct, _ *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := *d
	f.text = &copied
	f.sent = append(f.sent, d.Text)
	return &send_service.MessageSendStruct{}, nil
}

func (f *fakeAISender) lastText() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.sent, "|")
}

func newTestAIService(t *testing.T, repo *fakeAIRepo, sender *fakeAISender) AIService {
	t.Helper()
	t.Setenv("INTEGRATIONS_ALLOW_PRIVATE", "true")
	key, err := webhooksign.DeriveEncryptionKey("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{WebhookHmacEncryptionKey: key, DataEncryptionKey: key}
	logger := logger_wrapper.NewLoggerManager(&config.Config{})
	return NewAIService(repo, sender, cfg, logger)
}

func instanceFor(id string) *instance_model.Instance {
	return &instance_model.Instance{Id: id, Name: "Test"}
}

func TestOpenAIProcessMessageKeepsHistory(t *testing.T) {
	var mu sync.Mutex
	var requests []map[string]any
	var authSeen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		authSeen = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		requests = append(requests, body)
		n := len(requests)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Olá!"}}]}`))
		} else {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":[{"type":"text","text":"Segunda"}]}}]}`))
		}
	}))
	defer srv.Close()

	repo := newFakeAIRepo()
	sender := &fakeAISender{}
	svc := newTestAIService(t, repo, sender)
	repo.cfg = &aiagent_model.AIConfig{
		Id: "cfg-1", InstanceID: "inst-1", Enabled: true, Provider: aiagent_model.ProviderOpenAI,
		BaseURL: srv.URL + "/v1", APIKey: mustEncryptKey(t, svc, "sk-test"), Model: "gpt-4o-mini",
		SystemPrompt: "Seja breve", ContextMessages: 4, Temperature: 0.2, TimeoutMs: 2000, IgnoreGroups: true,
	}

	inst := instanceFor("inst-1")
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "oi", false)
	if sender.lastText() != "Olá!" {
		t.Fatalf("sent = %q", sender.lastText())
	}
	if authSeen != "Bearer sk-test" {
		t.Fatalf("auth = %q", authSeen)
	}

	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "e agora?", false)
	if sender.lastText() != "Olá!|Segunda" {
		t.Fatalf("sent = %q", sender.lastText())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("requests = %d", len(requests))
	}
	msgs, _ := requests[1]["messages"].([]any)
	if len(msgs) != 4 { // system + user + assistant + new user
		t.Fatalf("second request messages = %v", msgs)
	}
	if msgs[0].(map[string]any)["role"] != "system" || msgs[0].(map[string]any)["content"] != "Seja breve" {
		t.Fatalf("system message = %v", msgs[0])
	}
	if msgs[2].(map[string]any)["content"] != "Olá!" {
		t.Fatalf("history not sent: %v", msgs)
	}
	if requests[0]["model"] != "gpt-4o-mini" {
		t.Fatalf("model = %v", requests[0]["model"])
	}

	// fromMe, status broadcast and groups (IgnoreGroups=true) are skipped.
	before := sender.lastText()
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "eco", true)
	svc.ProcessMessage(inst, "120363000000000001@g.us", "Grupo", "oi grupo", false)
	svc.ProcessMessage(inst, "status@broadcast", "Status", "oi", false)
	if sender.lastText() != before {
		t.Fatalf("skipped messages produced replies: %q", sender.lastText())
	}
}

func mustEncryptKey(t *testing.T, svc AIService, key string) string {
	t.Helper()
	enc, err := svc.(*aiService).encrypt(key)
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

func TestDifyProcessMessageStoresConversationID(t *testing.T) {
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat-messages" {
			t.Errorf("path = %s", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"answer":"resposta dify","conversation_id":"conv-123"}`))
	}))
	defer srv.Close()

	repo := newFakeAIRepo()
	sender := &fakeAISender{}
	svc := newTestAIService(t, repo, sender)
	repo.cfg = &aiagent_model.AIConfig{
		Id: "cfg-1", InstanceID: "inst-1", Enabled: true, Provider: aiagent_model.ProviderDify,
		BaseURL: srv.URL, APIKey: mustEncryptKey(t, svc, "dify-key"), TimeoutMs: 2000, IgnoreGroups: true,
	}
	inst := instanceFor("inst-1")
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "primeira", false)
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "segunda", false)
	if sender.lastText() != "resposta dify|resposta dify" {
		t.Fatalf("sent = %q", sender.lastText())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 {
		t.Fatalf("bodies = %d", len(bodies))
	}
	if bodies[0]["conversation_id"] != nil {
		t.Fatalf("first call had conversation id: %v", bodies[0])
	}
	if bodies[1]["conversation_id"] != "conv-123" || bodies[1]["user"] != "5511999999999@s.whatsapp.net" {
		t.Fatalf("second call = %v", bodies[1])
	}
	session := repo.sessions["5511999999999@s.whatsapp.net"]
	if session == nil || session.ConversationID != "conv-123" {
		t.Fatalf("session = %+v", session)
	}
}

func TestWebhookProviderExtractsReplyAndPayload(t *testing.T) {
	var seen map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &seen)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"json":{"output":"via n8n"}}]`))
	}))
	defer srv.Close()

	repo := newFakeAIRepo()
	sender := &fakeAISender{}
	svc := newTestAIService(t, repo, sender)
	repo.cfg = &aiagent_model.AIConfig{
		Id: "cfg-1", InstanceID: "inst-1", Enabled: true, Provider: aiagent_model.ProviderWebhook,
		BaseURL: srv.URL, APIKey: mustEncryptKey(t, svc, "hook-key"), TimeoutMs: 2000, IgnoreGroups: true,
	}
	svc.ProcessMessage(instanceFor("inst-1"), "1234@lid", "João", "olá", false)
	if sender.lastText() != "via n8n" {
		t.Fatalf("sent = %q", sender.lastText())
	}
	if auth != "Bearer hook-key" {
		t.Fatalf("auth = %q", auth)
	}
	if seen["message"] != "olá" || seen["remoteJid"] != "1234@lid" || seen["pushName"] != "João" ||
		seen["instanceId"] != "inst-1" || seen["sessionId"] != "inst-1:1234@lid" {
		t.Fatalf("payload = %v", seen)
	}
	if got := sender.text.Number; got != "1234@lid" {
		t.Fatalf("lid number = %q", got)
	}
}

func TestWebhookReplyExtraction(t *testing.T) {
	cases := map[string]string{
		`{"reply":"oi"}`:                              "oi",
		`{"data":{"text":"nested"}}`:                  "nested",
		`{"answer":"dify-like"}`:                      "dify-like",
		`plain text`:                                  "plain text",
		`[{"json":{"message":"lista"}}]`:              "lista",
		`{"meta":{"x":1},"result":"resultado"}`:       "resultado",
		`{"message":"","output":"fallback de chave"}`: "fallback de chave",
	}
	for input, want := range cases {
		if got := extractWebhookReply([]byte(input)); got != want {
			t.Errorf("extractWebhookReply(%s) = %q, want %q", input, got, want)
		}
	}
}

func TestAIConfigCRUDValidationAndSecretHandling(t *testing.T) {
	repo := newFakeAIRepo()
	svc := newTestAIService(t, repo, &fakeAISender{})
	enabled := true
	temp := 0.3
	ctx := 5
	_, err := svc.CreateConfig("inst-1", &aiagent_model.AIConfigRequest{
		Provider: aiagent_model.ProviderOpenAI, APIKey: "secret-key", Model: "gpt-4o-mini",
		Enabled: &enabled, Temperature: &temp, ContextMessages: &ctx,
	})
	if err != nil {
		t.Fatalf("CreateConfig: %v", err)
	}
	if repo.cfg.APIKey == "secret-key" || repo.cfg.APIKey == "" {
		t.Fatalf("api key was not encrypted: %q", repo.cfg.APIKey)
	}
	if repo.cfg.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("default base url = %q", repo.cfg.BaseURL)
	}
	if _, err := svc.CreateConfig("inst-1", &aiagent_model.AIConfigRequest{Provider: "openai", Model: "x"}); err != ErrConfigExists {
		t.Fatalf("second create err = %v", err)
	}
	if _, err := svc.CreateConfig("inst-2", &aiagent_model.AIConfigRequest{Provider: "unknown"}); err == nil {
		t.Fatal("unsupported provider accepted")
	}
	resp, err := svc.GetConfig("inst-1")
	if err != nil {
		t.Fatal(err)
	}
	if !resp.APIKeyConfigured || resp.Provider != "openai" || resp.ContextMessages != 5 {
		t.Fatalf("response = %+v", resp)
	}
	// Update without APIKey keeps the stored encrypted key.
	prompt := "Novo prompt"
	if _, err := svc.UpdateConfig("inst-1", resp.Id, &aiagent_model.AIConfigRequest{SystemPrompt: &prompt}); err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	if repo.cfg.APIKey == "" || repo.cfg.SystemPrompt != prompt {
		t.Fatalf("update lost secret or prompt: %+v", repo.cfg)
	}
	if err := svc.DeleteConfig("inst-1", resp.Id); err != nil {
		t.Fatalf("DeleteConfig: %v", err)
	}
	if _, err := svc.GetConfig("inst-1"); err != ErrConfigNotFound {
		t.Fatalf("get after delete err = %v", err)
	}
}

func TestDifyRequiresAPIKey(t *testing.T) {
	svc := newTestAIService(t, newFakeAIRepo(), &fakeAISender{})
	_, err := svc.CreateConfig("inst-1", &aiagent_model.AIConfigRequest{
		Provider: aiagent_model.ProviderDify, BaseURL: "https://dify.example.com/v1",
	})
	if err == nil {
		t.Fatal("dify config without apiKey accepted")
	}
}
