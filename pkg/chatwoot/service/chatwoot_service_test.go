package chatwoot_service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	chatwoot_model "github.com/wamux-dev/wamux/pkg/chatwoot/model"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

// --- fakes ---

type fakeRepo struct {
	cfg      *chatwoot_model.ChatwootConfig
	sessions map[string]*chatwoot_model.ChatwootSession
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{sessions: map[string]*chatwoot_model.ChatwootSession{}}
}

func (r *fakeRepo) GetConfigByInstance(string) (*chatwoot_model.ChatwootConfig, error) {
	return r.cfg, nil
}
func (r *fakeRepo) GetActiveConfig(string) (*chatwoot_model.ChatwootConfig, error) {
	if r.cfg != nil && r.cfg.Enabled {
		return r.cfg, nil
	}
	return nil, nil
}
func (r *fakeRepo) CreateConfig(c *chatwoot_model.ChatwootConfig) error { r.cfg = c; return nil }
func (r *fakeRepo) UpdateConfig(_ string, updates map[string]interface{}) error {
	for k, v := range updates {
		switch k {
		case "token":
			r.cfg.Token = v.(string)
		case "webhook_secret":
			r.cfg.WebhookSecret = v.(string)
		case "base_url":
			r.cfg.BaseURL = v.(string)
		case "mark_as_read_on_phone_reply":
			r.cfg.MarkAsReadOnPhoneReply = v.(bool)
		}
	}
	return nil
}
func (r *fakeRepo) DeleteConfig(string) error { r.cfg = nil; return nil }
func (r *fakeRepo) GetSessionByRemoteJid(_, jid string) (*chatwoot_model.ChatwootSession, error) {
	return r.sessions[jid], nil
}
func (r *fakeRepo) GetSessionByConversation(_ string, id int64) (*chatwoot_model.ChatwootSession, error) {
	for _, s := range r.sessions {
		if s.ConversationID == id {
			return s, nil
		}
	}
	return nil, nil
}
func (r *fakeRepo) UpsertSession(s *chatwoot_model.ChatwootSession) error {
	if s.Id == "" {
		s.Id = "sess-1"
	}
	r.sessions[s.RemoteJid] = s
	return nil
}
func (r *fakeRepo) ListSessions(string) ([]chatwoot_model.ChatwootSession, error) {
	out := []chatwoot_model.ChatwootSession{}
	for _, s := range r.sessions {
		out = append(out, *s)
	}
	return out, nil
}
func (r *fakeRepo) DeleteSession(id string) error {
	for k, s := range r.sessions {
		if s.Id == id {
			delete(r.sessions, k)
		}
	}
	return nil
}

type fakeSender struct {
	send_service.SendService
	text  *send_service.TextStruct
	media *send_service.MediaStruct
}

func (f *fakeSender) SendText(d *send_service.TextStruct, _ *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	f.text = d
	return &send_service.MessageSendStruct{}, nil
}
func (f *fakeSender) SendMediaUrl(d *send_service.MediaStruct, _ *instance_model.Instance) (*send_service.MessageSendStruct, error) {
	f.media = d
	return &send_service.MessageSendStruct{}, nil
}

type fakeInstances struct {
	instance_repository.InstanceRepository
}

func (f fakeInstances) GetInstanceByID(id string) (*instance_model.Instance, error) {
	return &instance_model.Instance{Id: id}, nil
}

// --- fake Chatwoot server ---

type fakeChatwoot struct {
	mu       sync.Mutex
	contacts int
	convs    int
	messages []map[string]any
	seen     []int64
	authSeen string
	statuses map[int64]string
	toggles  []string
	srv      *httptest.Server
}

func conversationIDFromPath(path string) int64 {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == "conversations" && i+1 < len(parts) {
			id, _ := strconv.ParseInt(parts[i+1], 10, 64)
			return id
		}
	}
	return 0
}

func (f *fakeChatwoot) seenCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.seen)

}

func newFakeChatwoot(t *testing.T) *fakeChatwoot {
	t.Helper()
	f := &fakeChatwoot{statuses: map[int64]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.authSeen = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/contacts"):
			f.contacts++
			_, _ = w.Write([]byte(`{"id":42,"identifier":"5511999999999"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/conversations"):
			f.convs++
			f.statuses[99] = "open"
			_, _ = w.Write([]byte(`{"id":99}`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/toggle_status"):
			var toggle struct {
				Status string `json:"status"`
			}
			_ = json.Unmarshal(raw, &toggle)
			id := conversationIDFromPath(r.URL.Path)
			f.statuses[id] = toggle.Status
			f.toggles = append(f.toggles, toggle.Status)
			_, _ = w.Write([]byte(`{"payload":{"success":true,"current_status":"` + toggle.Status + `"}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/conversations/"):
			id := conversationIDFromPath(r.URL.Path)
			status := f.statuses[id]
			if status == "" {
				status = "open"
			}
			_, _ = w.Write([]byte(`{"payload":{"id":` + strconv.FormatInt(id, 10) + `,"status":"` + status + `"}}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/update_last_seen"):
			var id int64
			if _, err := fmt.Sscanf(r.URL.Path, "/api/v1/accounts/1/conversations/%d/update_last_seen", &id); err == nil {
				f.seen = append(f.seen, id)
			}
			_, _ = w.Write([]byte(`{}`))

		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/messages"):
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			f.messages = append(f.messages, m)
			_, _ = w.Write([]byte(`{"id":7}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func testService(t *testing.T, repo *fakeRepo, sender *fakeSender, baseURL string) ChatwootService {
	t.Helper()
	// The fake Chatwoot server is on loopback; the SSRF guard would
	// otherwise refuse it (production needs INTEGRATIONS_ALLOW_PRIVATE
	// for a self-hosted Chatwoot on a private network, same as Typebot).
	t.Setenv("INTEGRATIONS_ALLOW_PRIVATE", "true")
	key, err := webhooksign.DeriveEncryptionKey("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{WebhookHmacEncryptionKey: key, DataEncryptionKey: key}
	logger := logger_wrapper.NewLoggerManager(&config.Config{})
	return NewChatwootService(repo, fakeInstances{}, sender, cfg, logger)
}

func enabledConfig(t *testing.T, svc ChatwootService, baseURL string) {
	t.Helper()
	_, err := svc.CreateConfig("inst-1", &chatwoot_model.ConfigRequest{
		BaseURL: baseURL, AccountID: 1, InboxID: 5, Token: "cw-token", WebhookSecret: "whsec",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProcessMessageCreatesChain(t *testing.T) {
	fake := newFakeChatwoot(t)
	sender := &fakeSender{}
	svc := testService(t, newFakeRepo(), sender, fake.srv.URL)
	enabledConfig(t, svc, fake.srv.URL)

	inst := &instance_model.Instance{Id: "inst-1"}
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "oi", false)

	if fake.contacts != 1 || fake.convs != 1 {
		t.Fatalf("contacts=%d convs=%d", fake.contacts, fake.convs)
	}
	if fake.authSeen != "Bearer cw-token" {
		t.Fatalf("auth = %q", fake.authSeen)
	}
	if len(fake.messages) != 1 || fake.messages[0]["content"] != "oi" || fake.messages[0]["message_type"] != "incoming" {
		t.Fatalf("messages = %v", fake.messages)
	}
	// fromMe is not mirrored but marks the mapped conversation seen; groups
	// are still skipped entirely.
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "echo", true)
	svc.ProcessMessage(inst, "120363@g.us", "Grupo", "oi grupo", false)
	if len(fake.messages) != 1 {
		t.Fatalf("messages after skips = %v", fake.messages)
	}
	if got := fake.seenCount(); got != 1 {
		t.Fatalf("seen updates = %d, want 1", got)
	}
}

func TestMarkAsReadOnPhoneReply(t *testing.T) {
	fake := newFakeChatwoot(t)
	repo := newFakeRepo()
	svc := testService(t, repo, &fakeSender{}, fake.srv.URL)
	enabledConfig(t, svc, fake.srv.URL)

	cfg, err := svc.GetConfig("inst-1")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.MarkAsReadOnPhoneReply {
		t.Fatal("markAsReadOnPhoneReply must default to true")
	}
	repo.sessions["5511999999999@s.whatsapp.net"] = &chatwoot_model.ChatwootSession{
		Id: "sess-1", InstanceID: "inst-1", RemoteJid: "5511999999999@s.whatsapp.net", ConversationID: 99,
	}
	inst := &instance_model.Instance{Id: "inst-1"}

	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "resposta do celular", true)
	if got := fake.seenCount(); got != 1 {
		t.Fatalf("seen updates = %d, want 1", got)
	}
	// Media replies from the phone also clear the unread count.
	svc.ProcessMedia(inst, "5511999999999@s.whatsapp.net", "Maria", "", "image/jpeg", "a.jpg", []byte("x"), true)
	if got := fake.seenCount(); got != 2 {
		t.Fatalf("seen updates after media = %d, want 2", got)
	}
	// Rollback #1: disabled via update.
	disabled := false
	id := cfg.Id
	if _, err := svc.UpdateConfig("inst-1", id, &chatwoot_model.ConfigRequest{MarkAsReadOnPhoneReply: &disabled}); err != nil {
		t.Fatal(err)
	}
	cfg, _ = svc.GetConfig("inst-1")
	if cfg.MarkAsReadOnPhoneReply {
		t.Fatal("config was not updated")
	}
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "outra", true)
	if got := fake.seenCount(); got != 2 {
		t.Fatalf("seen updates with option disabled = %d, want 2", got)
	}
	// Unknown chats do nothing and never fail.
	svc.ProcessMessage(inst, "5511888888888@s.whatsapp.net", "Joao", "oi", true)
}

func sign(secret, ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestHandleWebhookForwardsAgentReply(t *testing.T) {
	fake := newFakeChatwoot(t)
	repo := newFakeRepo()
	sender := &fakeSender{}
	svc := testService(t, repo, sender, fake.srv.URL)
	enabledConfig(t, svc, fake.srv.URL)
	repo.sessions["5511999999999@s.whatsapp.net"] = &chatwoot_model.ChatwootSession{
		Id: "sess-1", InstanceID: "inst-1", RemoteJid: "5511999999999@s.whatsapp.net", ConversationID: 99,
	}

	body := []byte(`{"event":"message_created","message_type":"outgoing","private":false,"content":"ola de volta","conversation":{"id":99}}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	if err := svc.HandleWebhook(context.Background(), "inst-1", body, sign("whsec", ts, body), ts); err != nil {
		t.Fatal(err)
	}
	if sender.text == nil || sender.text.Text != "ola de volta" || sender.text.Number != "5511999999999" {
		t.Fatalf("sent = %+v", sender.text)
	}

	// Bad signature rejected.
	if err := svc.HandleWebhook(context.Background(), "inst-1", body, "sha256=deadbeef", ts); !errors.Is(err, ErrWebhookBadSignature) {
		t.Fatalf("err = %v", err)
	}
	// Incoming echoes ignored (no loop).
	sender.text = nil
	echo := []byte(`{"event":"message_created","message_type":"incoming","private":false,"content":"oi","conversation":{"id":99}}`)
	if err := svc.HandleWebhook(context.Background(), "inst-1", echo, sign("whsec", ts, echo), ts); err != nil {
		t.Fatal(err)
	}
	if sender.text != nil {
		t.Fatal("incoming echo must not be sent to WhatsApp")
	}
	// Attachment forwards as media.
	sender2 := sender
	sender2.media = nil
	att := []byte(`{"event":"message_created","message_type":"outgoing","private":false,"content":"foto","conversation":{"id":99},"attachments":[{"data_url":"https://example.com/a.jpg","file_type":"image"}]}`)
	if err := svc.HandleWebhook(context.Background(), "inst-1", att, sign("whsec", ts, att), ts); err != nil {
		t.Fatal(err)
	}
	if sender.media == nil || sender.media.Type != "image" || sender.media.Url != "https://example.com/a.jpg" {
		t.Fatalf("media = %+v", sender.media)
	}
}

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func TestChatwootExtraOptions(t *testing.T) {
	fake := newFakeChatwoot(t)
	repo := newFakeRepo()
	sender := &fakeSender{}
	svc := testService(t, repo, sender, fake.srv.URL)
	_, err := svc.CreateConfig("inst-1", &chatwoot_model.ConfigRequest{
		BaseURL: fake.srv.URL, AccountID: 1, InboxID: 5, Token: "cw-token", WebhookSecret: "whsec",
		SignMessages:        boolPtr(true),
		SignDelimiter:       strPtr(" | "),
		ConversationPending: boolPtr(true),
		ReopenConversation:  boolPtr(true),
		IgnoreJids:          strPtr("5511888888888, 999@lid"),
	})
	if err != nil {
		t.Fatalf("CreateConfig: %v", err)
	}
	resp, err := svc.GetConfig("inst-1")
	if err != nil || !resp.SignMessages || resp.SignDelimiter != " | " || !resp.ConversationPending ||
		!resp.ReopenConversation || resp.IgnoreJids != "5511888888888, 999@lid" {
		t.Fatalf("response = %+v err=%v", resp, err)
	}

	inst := &instance_model.Instance{Id: "inst-1"}
	// New conversation starts pending.
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "oi", false)
	if len(fake.messages) != 1 || len(fake.toggles) != 1 || fake.toggles[0] != "pending" {
		t.Fatalf("messages=%v toggles=%v", fake.messages, fake.toggles)
	}
	// Resolved conversation is reopened before the next message.
	fake.mu.Lock()
	fake.statuses[99] = "resolved"
	fake.mu.Unlock()
	svc.ProcessMessage(inst, "5511999999999@s.whatsapp.net", "Maria", "de novo", false)
	if len(fake.toggles) != 2 || fake.toggles[1] != "open" {
		t.Fatalf("toggles = %v", fake.toggles)
	}
	// Ignored JID (matching digits) is not mirrored.
	svc.ProcessMessage(inst, "5511888888888@s.whatsapp.net", "Ignorado", "nao", false)
	if len(fake.messages) != 2 {
		t.Fatalf("ignored jid produced a message: %v", fake.messages)
	}

	// Outgoing agent replies are signed with the sender name and delimiter.
	body := []byte(`{"event":"message_created","message_type":"outgoing","private":false,"content":"ola","sender":{"name":"Ana"},"conversation":{"id":99}}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	if err := svc.HandleWebhook(context.Background(), "inst-1", body, sign("whsec", ts, body), ts); err != nil {
		t.Fatal(err)
	}
	if sender.text == nil || sender.text.Text != "*Ana* | ola" {
		t.Fatalf("signed text = %+v", sender.text)
	}
}

func TestChatwootIgnoresJID(t *testing.T) {
	cfg := &chatwoot_model.ChatwootConfig{IgnoreJids: "5511999999999, abc@s.whatsapp.net, 123@lid"}
	cases := map[string]bool{
		"5511999999999@s.whatsapp.net": true,
		"+5511999999999":               true,
		"abc@s.whatsapp.net":           true,
		"123@lid":                      true,
		"5511000000000@s.whatsapp.net": false,
		"":                             false,
	}
	for jid, want := range cases {
		if got := cfg.IgnoresJID(jid); got != want {
			t.Errorf("IgnoresJID(%q) = %v, want %v", jid, got, want)
		}
	}
}

func TestWaIdentity(t *testing.T) {
	id, phone := waIdentity("5511999999999@s.whatsapp.net")
	if id != "5511999999999" || phone != "+5511999999999" {
		t.Fatalf("pn: %q %q", id, phone)
	}
	id, phone = waIdentity("123456789012345@lid")
	if id != "123456789012345" || phone != "" {
		t.Fatalf("lid: %q %q", id, phone)
	}
	if got := waNumber("5511999999999:15@s.whatsapp.net"); got != "5511999999999" {
		t.Fatalf("waNumber device suffix = %q", got)
	}
}

func TestHandleWebhookRejectsReplays(t *testing.T) {
	webhookReplays = &replayCache{seen: make(map[string]time.Time)}
	fake := newFakeChatwoot(t)
	repo := newFakeRepo()
	sender := &fakeSender{}
	svc := testService(t, repo, sender, fake.srv.URL)
	enabledConfig(t, svc, fake.srv.URL)
	repo.sessions["5511999999999@s.whatsapp.net"] = &chatwoot_model.ChatwootSession{
		Id: "sess-1", InstanceID: "inst-1", RemoteJid: "5511999999999@s.whatsapp.net", ConversationID: 99,
	}
	body := []byte(`{"id":4242,"event":"message_created","message_type":"outgoing","private":false,"content":"uma vez","conversation":{"id":99}}`)

	// A validly signed but old delivery is refused.
	old := strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)
	if err := svc.HandleWebhook(context.Background(), "inst-1", body, sign("whsec", old, body), old); !errors.Is(err, ErrWebhookStale) {
		t.Fatalf("stale err = %v", err)
	}
	if sender.text != nil {
		t.Fatal("stale delivery must not be sent")
	}
	// So is a non-numeric timestamp.
	if err := svc.HandleWebhook(context.Background(), "inst-1", body, sign("whsec", "x", body), "x"); !errors.Is(err, ErrWebhookStale) {
		t.Fatalf("garbage ts err = %v", err)
	}

	// A fresh one is sent once; replaying it in the window is acknowledged but not resent.
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	if err := svc.HandleWebhook(context.Background(), "inst-1", body, sign("whsec", ts, body), ts); err != nil {
		t.Fatal(err)
	}
	if sender.text == nil || sender.text.Text != "uma vez" {
		t.Fatalf("sent = %+v", sender.text)
	}
	sender.text = nil
	if err := svc.HandleWebhook(context.Background(), "inst-1", body, sign("whsec", ts, body), ts); err != nil {
		t.Fatal(err)
	}
	if sender.text != nil {
		t.Fatal("replayed delivery was sent again")
	}
}

func TestFreshTimestamp(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cases := map[string]bool{
		"1800000000": true,
		"1799999701": true,  // 299 s old
		"1799999699": false, // 301 s old
		"1800000299": true,
		"1800000301": false,
		"":           false,
		"abc":        false,
	}
	for ts, want := range cases {
		if got := freshTimestamp(ts, now); got != want {
			t.Errorf("freshTimestamp(%q) = %v, want %v", ts, got, want)
		}
	}
}

func TestCreateConfigRejectsSecondConfig(t *testing.T) {
	svc := testService(t, newFakeRepo(), &fakeSender{}, "https://chatwoot.example")
	req := &chatwoot_model.ConfigRequest{
		BaseURL: "https://chatwoot.example", AccountID: 1, InboxID: 5, Token: "tok",
	}
	if _, err := svc.CreateConfig("inst-1", req); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if _, err := svc.CreateConfig("inst-1", req); !errors.Is(err, ErrConfigExists) {
		t.Fatalf("second create err = %v, want ErrConfigExists", err)
	}
}
