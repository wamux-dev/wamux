package chatwoot_service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	chatwoot_model "github.com/wamux-dev/wamux/pkg/chatwoot/model"
	chatwoot_repository "github.com/wamux-dev/wamux/pkg/chatwoot/repository"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	send_service "github.com/wamux-dev/wamux/pkg/sendMessage/service"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

const chatwootHTTPTimeout = 30 * time.Second

var (
	// ErrWebhookNotConfigured: no config (or no secret) for the instance.
	ErrWebhookNotConfigured = errors.New("chatwoot webhook not configured for instance")
	// ErrWebhookBadSignature: HMAC verification failed.
	ErrWebhookBadSignature = errors.New("chatwoot webhook signature invalid")
	// ErrWebhookStale: signed, but the timestamp is outside webhookMaxSkew.
	ErrWebhookStale = errors.New("chatwoot webhook timestamp too old or too far ahead")
	// ErrConfigNotFound for CRUD by id.
	ErrConfigNotFound = errors.New("chatwoot config not found")
	// ErrConfigExists: the instance already has a config. Chatwoot config
	// is a singleton in practice (reads/writes only see the first row), so
	// a second create would silently shadow-update. Best-effort check: no
	// unique index, since existing databases may already hold duplicates.
	ErrConfigExists = errors.New("chatwoot config already exists for instance")
)

type ChatwootService interface {
	ProcessMessage(instance *instance_model.Instance, remoteJid, pushName, content string, fromMe bool)
	ProcessMedia(instance *instance_model.Instance, remoteJid, pushName, caption, mimeType, fileName string, data []byte, fromMe bool)
	HandleWebhook(ctx context.Context, instanceID string, payload []byte, signature, timestamp string) error

	CreateConfig(instanceID string, req *chatwoot_model.ConfigRequest) (*chatwoot_model.ConfigResponse, error)
	GetConfig(instanceID string) (*chatwoot_model.ConfigResponse, error)
	UpdateConfig(instanceID, id string, req *chatwoot_model.ConfigRequest) (*chatwoot_model.ConfigResponse, error)
	DeleteConfig(instanceID, id string) error
	ListSessions(instanceID string) ([]chatwoot_model.ChatwootSession, error)
	DeleteSession(instanceID, id string) error
}

type chatwootService struct {
	repo          chatwoot_repository.ChatwootRepository
	instanceRepo  instance_repository.InstanceRepository
	sendService   send_service.SendService
	config        *config.Config
	loggerWrapper *logger_wrapper.LoggerManager
	httpClient    *http.Client
}

func NewChatwootService(
	repo chatwoot_repository.ChatwootRepository,
	instanceRepo instance_repository.InstanceRepository,
	sendService send_service.SendService,
	config *config.Config,
	loggerWrapper *logger_wrapper.LoggerManager,
) ChatwootService {
	return &chatwootService{
		repo:          repo,
		instanceRepo:  instanceRepo,
		sendService:   sendService,
		config:        config,
		loggerWrapper: loggerWrapper,
		httpClient:    ssrf.Integrations().Client(chatwootHTTPTimeout),
	}
}

func (s *chatwootService) log(instanceID string) *logger_wrapper.Logger {
	if s.loggerWrapper == nil {
		return logger_wrapper.NewLoggerManager(&config.Config{}).GetLogger(instanceID)
	}
	return s.loggerWrapper.GetLogger(instanceID)
}

func (s *chatwootService) encKey() []byte {
	if s.config == nil {
		return nil
	}
	if len(s.config.DataEncryptionKey) > 0 {
		return s.config.DataEncryptionKey
	}
	return s.config.WebhookHmacEncryptionKey
}

func (s *chatwootService) decrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	return webhooksign.Decrypt(s.encKey(), value)
}

func (s *chatwootService) encrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	return webhooksign.Encrypt(s.encKey(), value)
}

func (s *chatwootService) clientFor(cfg *chatwoot_model.ChatwootConfig) (*chatwootClient, error) {
	token, err := s.decrypt(cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("chatwoot token: %w", err)
	}
	if token == "" {
		return nil, errors.New("chatwoot token not configured")
	}
	return newChatwootClient(cfg.BaseURL, cfg.AccountID, token, s.httpClient), nil
}

// waIdentity splits a remote JID into the Chatwoot contact identifier
// (stable WA identity: phone digits, or the LID user when only that is
// known) and an E.164 phone number when the JID is phone-based.
func waIdentity(remoteJid string) (identifier, phoneNumber string) {
	user, server, _ := strings.Cut(remoteJid, "@")
	user, _, _ = strings.Cut(user, ":")
	user = strings.TrimPrefix(user, "+")
	identifier = user
	if server == "s.whatsapp.net" {
		phoneNumber = "+" + user
	}
	return identifier, phoneNumber
}

// waNumber is the Number value send-service expects for a 1:1 chat:
// digits for phone JIDs, the full JID for LID chats.
func waNumber(remoteJid string) string {
	if strings.HasSuffix(remoteJid, "@s.whatsapp.net") {
		user, _, _ := strings.Cut(remoteJid, "@")
		user, _, _ = strings.Cut(user, ":")
		return strings.TrimPrefix(user, "+")
	}
	return remoteJid
}

func (s *chatwootService) supportedChat(remoteJid string) bool {
	return !strings.Contains(remoteJid, "@g.us") &&
		!strings.Contains(remoteJid, "@broadcast") &&
		!strings.Contains(remoteJid, "@newsletter")
}

func (s *chatwootService) ensureSession(cfg *chatwoot_model.ChatwootConfig, client *chatwootClient, instance *instance_model.Instance, remoteJid, pushName string) (*chatwoot_model.ChatwootSession, error) {
	sess, err := s.repo.GetSessionByRemoteJid(instance.Id, remoteJid)
	if err != nil {
		return nil, err
	}
	if sess != nil && sess.ConversationID != 0 && sess.ConfigID == cfg.Id {
		return sess, nil
	}

	contactID := int64(0)
	if sess != nil {
		contactID = sess.ContactID
	}
	if contactID == 0 {
		identifier, phone := waIdentity(remoteJid)
		contactID, err = client.createContact(identifier, pushName, phone)
		if err != nil {
			return nil, err
		}
	}
	if cfg.InboxID == 0 {
		return nil, errors.New("chatwoot inboxId not configured")
	}
	conversationID, err := client.createConversation(contactID, cfg.InboxID, cfg.ConversationPending)
	if err != nil {
		return nil, err
	}
	fresh := &chatwoot_model.ChatwootSession{
		InstanceID:     instance.Id,
		ConfigID:       cfg.Id,
		RemoteJid:      remoteJid,
		PushName:       pushName,
		ContactID:      contactID,
		ConversationID: conversationID,
	}
	if err := s.repo.UpsertSession(fresh); err != nil {
		return nil, err
	}
	stored, err := s.repo.GetSessionByRemoteJid(instance.Id, remoteJid)
	if err != nil || stored == nil {
		return fresh, err
	}
	return stored, nil
}

// markReadOnPhoneReply marks the Chatwoot conversation as seen by the agent
// when the reply came from the phone (or another linked device) instead of
// from Chatwoot itself, clearing its unread count.
func (s *chatwootService) markReadOnPhoneReply(instance *instance_model.Instance, remoteJid string) {
	if instance == nil || !s.supportedChat(remoteJid) {
		return
	}
	cfg, err := s.repo.GetActiveConfig(instance.Id)
	if err != nil {
		s.log(instance.Id).LogWarn("[%s] chatwoot config lookup: %v", instance.Id, err)
		return
	}
	if cfg == nil || !cfg.MarkAsReadOnPhoneReply {
		return
	}
	client, err := s.clientFor(cfg)
	if err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot client: %v", instance.Id, err)
		return
	}
	sess, err := s.repo.GetSessionByRemoteJid(instance.Id, remoteJid)
	if err != nil {
		s.log(instance.Id).LogWarn("[%s] chatwoot session lookup for %s: %v", instance.Id, remoteJid, err)
		return
	}
	if sess == nil || sess.ConversationID == 0 || sess.ConfigID != cfg.Id {
		return
	}
	if err := client.markConversationSeenByAgent(sess.ConversationID); err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot mark conversation %d read: %v", instance.Id, sess.ConversationID, err)
	}
}

// ProcessMessage forwards one inbound WhatsApp text message to Chatwoot.
// Fire-and-forget from the event pipeline: failures are logged, never
// propagated into message processing. A fromMe message is a reply sent from
// the phone/linked device; it is not mirrored, but it marks the conversation
// as read when markAsReadOnPhoneReply is enabled.
func (s *chatwootService) ProcessMessage(instance *instance_model.Instance, remoteJid, pushName, content string, fromMe bool) {
	if instance == nil || !s.supportedChat(remoteJid) {
		return
	}
	if fromMe {
		s.markReadOnPhoneReply(instance, remoteJid)
		return
	}
	if content == "" {
		return
	}
	cfg, err := s.repo.GetActiveConfig(instance.Id)
	if err != nil || cfg == nil {
		if err != nil {
			s.log(instance.Id).LogWarn("[%s] chatwoot config lookup: %v", instance.Id, err)
		}
		return
	}
	if cfg.IgnoresJID(remoteJid) {
		return
	}
	client, err := s.clientFor(cfg)
	if err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot client: %v", instance.Id, err)
		return
	}
	sess, err := s.ensureSession(cfg, client, instance, remoteJid, pushName)
	if err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot session for %s: %v", instance.Id, remoteJid, err)
		return
	}
	if cfg.ReopenConversation {
		if err := client.reopenConversationIfResolved(sess.ConversationID); err != nil {
			s.log(instance.Id).LogWarn("[%s] chatwoot reopen conversation %d: %v", instance.Id, sess.ConversationID, err)
		}
	}
	if err := client.createMessage(sess.ConversationID, content); err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot message to conversation %d: %v", instance.Id, sess.ConversationID, err)
	}
}

// ProcessMedia forwards one inbound media message (bytes already
// downloaded by the whatsmeow pipeline) as a Chatwoot attachment.
func (s *chatwootService) ProcessMedia(instance *instance_model.Instance, remoteJid, pushName, caption, mimeType, fileName string, data []byte, fromMe bool) {
	if instance == nil || !s.supportedChat(remoteJid) {
		return
	}
	if fromMe {
		s.markReadOnPhoneReply(instance, remoteJid)
		return
	}
	if len(data) == 0 {
		if caption != "" {
			s.ProcessMessage(instance, remoteJid, pushName, caption, fromMe)
		}
		return
	}
	cfg, err := s.repo.GetActiveConfig(instance.Id)
	if err != nil || cfg == nil {
		return
	}
	if cfg.IgnoresJID(remoteJid) {
		return
	}
	client, err := s.clientFor(cfg)
	if err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot client: %v", instance.Id, err)
		return
	}
	sess, err := s.ensureSession(cfg, client, instance, remoteJid, pushName)
	if err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot session for %s: %v", instance.Id, remoteJid, err)
		return
	}
	if cfg.ReopenConversation {
		if err := client.reopenConversationIfResolved(sess.ConversationID); err != nil {
			s.log(instance.Id).LogWarn("[%s] chatwoot reopen conversation %d: %v", instance.Id, sess.ConversationID, err)
		}
	}
	if err := client.createMessageWithFile(sess.ConversationID, caption, fileName, mimeType, data); err != nil {
		s.log(instance.Id).LogError("[%s] chatwoot media to conversation %d: %v", instance.Id, sess.ConversationID, err)
	}
}

type chatwootWebhookPayload struct {
	ID          int64  `json:"id"`
	Event       string `json:"event"`
	MessageType string `json:"message_type"`
	Private     bool   `json:"private"`
	Content     string `json:"content"`
	Sender      struct {
		Name string `json:"name"`
	} `json:"sender"`
	Conversation struct {
		ID int64 `json:"id"`
	} `json:"conversation"`
	Attachments []struct {
		DataURL  string `json:"data_url"`
		FileType string `json:"file_type"`
	} `json:"attachments"`
}

// signedContent applies the optional Chatwoot agent signature to an outgoing
// agent reply before it is forwarded to WhatsApp.
func signedContent(content, senderName string, cfg *chatwoot_model.ChatwootConfig) string {
	if cfg == nil || !cfg.SignMessages {
		return content
	}
	name := strings.TrimSpace(senderName)
	if name == "" {
		return content
	}
	delimiter := cfg.SignDelimiter
	if delimiter == "" {
		delimiter = "\n"
	}
	return fmt.Sprintf("*%s*%s%s", name, delimiter, content)
}

// webhookMaxSkew is how far X-Chatwoot-Timestamp may be from this server's
// clock. Deliveries outside it are rejected as replays (or a badly wrong clock).
const webhookMaxSkew = 5 * time.Minute

// webhookNow is the clock the replay checks use; tests replace it.
var webhookNow = time.Now

// freshTimestamp reports whether a Unix-seconds timestamp lies within
// webhookMaxSkew of now.
func freshTimestamp(timestamp string, now time.Time) bool {
	ts, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
	if err != nil {
		return false
	}
	delta := now.Sub(time.Unix(ts, 0))
	if delta < 0 {
		delta = -delta
	}
	return delta <= webhookMaxSkew
}

// replayCache remembers recently accepted webhook message ids. Entries only need
// to outlive the freshness window: anything older fails freshTimestamp anyway.
// It is per process; behind a load balancer the timestamp window still bounds
// a replay to a few minutes.
type replayCache struct {
	mu        sync.Mutex
	seen      map[string]time.Time
	lastSweep time.Time
}

var webhookReplays = &replayCache{seen: make(map[string]time.Time)}

// firstSeen records key and reports whether it was new.
func (c *replayCache) firstSeen(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	ttl := 2 * webhookMaxSkew
	if now.Sub(c.lastSweep) >= ttl {
		for k, at := range c.seen {
			if now.Sub(at) >= ttl {
				delete(c.seen, k)
			}
		}
		c.lastSweep = now
	}
	if at, ok := c.seen[key]; ok && now.Sub(at) < ttl {
		return false
	}
	c.seen[key] = now
	return true
}

// verifySignature checks X-Chatwoot-Signature ("sha256=" + HMAC-SHA256 of
// "{timestamp}.{body}") in constant time.
func verifySignature(secret string, timestamp string, payload []byte, signature string) bool {
	if secret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// HandleWebhook verifies and forwards one Chatwoot webhook delivery.
// Agent messages (message_type "outgoing", not private) are sent to the
// mapped WhatsApp chat. Everything else is acknowledged and ignored —
// including our own incoming pushes, which is what prevents echo loops.
func (s *chatwootService) HandleWebhook(_ context.Context, instanceID string, payload []byte, signature, timestamp string) error {
	cfg, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return err
	}
	if cfg == nil || !cfg.Enabled {
		return ErrWebhookNotConfigured
	}
	secret, err := s.decrypt(cfg.WebhookSecret)
	if err != nil {
		return fmt.Errorf("chatwoot webhook secret: %w", err)
	}
	if secret == "" {
		return ErrWebhookNotConfigured
	}
	if !verifySignature(secret, timestamp, payload, signature) {
		return ErrWebhookBadSignature
	}
	// The signature covers the timestamp, so a fresh one proves the delivery is
	// recent. Without this check a captured delivery replays forever.
	if !freshTimestamp(timestamp, webhookNow()) {
		return ErrWebhookStale
	}

	var p chatwootWebhookPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("chatwoot webhook payload: %w", err)
	}
	if p.Event != "message_created" || p.MessageType != "outgoing" || p.Private {
		return nil
	}
	// Within the freshness window a replay is caught by the message id: the same
	// agent reply is never sent to WhatsApp twice.
	if p.ID != 0 && !webhookReplays.firstSeen(instanceID+"|"+strconv.FormatInt(p.ID, 10), webhookNow()) {
		s.log(instanceID).LogWarn("[%s] chatwoot webhook: duplicate delivery of message %d ignored", instanceID, p.ID)
		return nil
	}
	sess, err := s.repo.GetSessionByConversation(instanceID, p.Conversation.ID)
	if err != nil {
		return err
	}
	if sess == nil {
		s.log(instanceID).LogWarn("[%s] chatwoot webhook for unknown conversation %d", instanceID, p.Conversation.ID)
		return nil
	}
	instance, err := s.instanceRepo.GetInstanceByID(instanceID)
	if err != nil {
		return err
	}

	number := waNumber(sess.RemoteJid)
	for _, att := range p.Attachments {
		if att.DataURL == "" {
			continue
		}
		mediaType := "document"
		switch att.FileType {
		case "image":
			mediaType = "image"
		case "audio":
			mediaType = "audio"
		case "video":
			mediaType = "video"
		}
		_, err := s.sendService.SendMediaUrl(&send_service.MediaStruct{
			Number:  number,
			Url:     att.DataURL,
			Type:    mediaType,
			Caption: signedContent(p.Content, p.Sender.Name, cfg),
		}, instance)
		return err
	}
	if p.Content == "" {
		return nil
	}
	_, err = s.sendService.SendText(&send_service.TextStruct{
		Number: number,
		Text:   signedContent(p.Content, p.Sender.Name, cfg),
	}, instance)
	return err
}

// --- CRUD (handler-facing) ---

func (s *chatwootService) CreateConfig(instanceID string, req *chatwoot_model.ConfigRequest) (*chatwoot_model.ConfigResponse, error) {
	existing, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrConfigExists
	}
	token, err := s.encrypt(req.Token)
	if err != nil {
		return nil, err
	}
	secret, err := s.encrypt(req.WebhookSecret)
	if err != nil {
		return nil, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	markOnPhoneReply := true
	if req.MarkAsReadOnPhoneReply != nil {
		markOnPhoneReply = *req.MarkAsReadOnPhoneReply
	}
	cfg := &chatwoot_model.ChatwootConfig{
		InstanceID:             instanceID,
		Enabled:                enabled,
		BaseURL:                strings.TrimSpace(req.BaseURL),
		AccountID:              req.AccountID,
		InboxID:                req.InboxID,
		MarkAsReadOnPhoneReply: markOnPhoneReply,
		Token:                  token,
		WebhookSecret:          secret,
	}
	applyChatwootRequestOptions(cfg, req)
	if err := s.repo.CreateConfig(cfg); err != nil {
		return nil, err
	}
	return chatwoot_model.ToResponse(cfg), nil
}

// applyChatwootRequestOptions sets the optional behavior fields present in req.
func applyChatwootRequestOptions(cfg *chatwoot_model.ChatwootConfig, req *chatwoot_model.ConfigRequest) {
	if req == nil {
		return
	}
	if req.SignMessages != nil {
		cfg.SignMessages = *req.SignMessages
	}
	if req.SignDelimiter != nil {
		cfg.SignDelimiter = *req.SignDelimiter
	}
	if req.ConversationPending != nil {
		cfg.ConversationPending = *req.ConversationPending
	}
	if req.ReopenConversation != nil {
		cfg.ReopenConversation = *req.ReopenConversation
	}
	if req.IgnoreJids != nil {
		cfg.IgnoreJids = strings.TrimSpace(*req.IgnoreJids)
	}
}

func (s *chatwootService) GetConfig(instanceID string) (*chatwoot_model.ConfigResponse, error) {
	cfg, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, ErrConfigNotFound
	}
	return chatwoot_model.ToResponse(cfg), nil
}

func (s *chatwootService) UpdateConfig(instanceID, id string, req *chatwoot_model.ConfigRequest) (*chatwoot_model.ConfigResponse, error) {
	cfg, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return nil, err
	}
	if cfg == nil || cfg.Id != id {
		return nil, ErrConfigNotFound
	}
	updates := map[string]interface{}{}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if strings.TrimSpace(req.BaseURL) != "" {
		updates["base_url"] = strings.TrimSpace(req.BaseURL)
	}
	if req.AccountID != 0 {
		updates["account_id"] = req.AccountID
	}
	if req.InboxID != 0 {
		updates["inbox_id"] = req.InboxID
	}
	if req.MarkAsReadOnPhoneReply != nil {
		updates["mark_as_read_on_phone_reply"] = *req.MarkAsReadOnPhoneReply
	}
	if req.Token != "" {
		enc, err := s.encrypt(req.Token)
		if err != nil {
			return nil, err
		}
		updates["token"] = enc
	}
	if req.WebhookSecret != "" {
		enc, err := s.encrypt(req.WebhookSecret)
		if err != nil {
			return nil, err
		}
		updates["webhook_secret"] = enc
	}
	if req.SignMessages != nil {
		updates["sign_messages"] = *req.SignMessages
	}
	if req.SignDelimiter != nil {
		updates["sign_delimiter"] = *req.SignDelimiter
	}
	if req.ConversationPending != nil {
		updates["conversation_pending"] = *req.ConversationPending
	}
	if req.ReopenConversation != nil {
		updates["reopen_conversation"] = *req.ReopenConversation
	}
	if req.IgnoreJids != nil {
		updates["ignore_jids"] = strings.TrimSpace(*req.IgnoreJids)
	}
	if len(updates) > 0 {
		if err := s.repo.UpdateConfig(id, updates); err != nil {
			return nil, err
		}
	}
	return s.GetConfig(instanceID)
}

func (s *chatwootService) DeleteConfig(instanceID, id string) error {
	cfg, err := s.repo.GetConfigByInstance(instanceID)
	if err != nil {
		return err
	}
	if cfg == nil || cfg.Id != id {
		return ErrConfigNotFound
	}
	return s.repo.DeleteConfig(id)
}

func (s *chatwootService) ListSessions(instanceID string) ([]chatwoot_model.ChatwootSession, error) {
	return s.repo.ListSessions(instanceID)
}

func (s *chatwootService) DeleteSession(instanceID, id string) error {
	sessions, err := s.repo.ListSessions(instanceID)
	if err != nil {
		return err
	}
	for _, sess := range sessions {
		if sess.Id == id {
			return s.repo.DeleteSession(id)
		}
	}
	return ErrConfigNotFound
}
