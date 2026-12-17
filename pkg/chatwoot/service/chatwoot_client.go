package chatwoot_service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// chatwootClient is a thin Platform-API client for one account. Responses
// are parsed tolerantly: Chatwoot wraps some payloads in "payload" and
// returns bare objects for others, and both shapes have been seen in the
// wild across versions.
type chatwootClient struct {
	baseURL string
	account int64
	token   string
	http    *http.Client
}

func newChatwootClient(baseURL string, account int64, token string, httpClient *http.Client) *chatwootClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &chatwootClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		account: account,
		token:   token,
		http:    httpClient,
	}
}

func (c *chatwootClient) accountPath(suffix string) string {
	return fmt.Sprintf("%s/api/v1/accounts/%d%s", c.baseURL, c.account, suffix)
}

// doJSON performs one API call and decodes the JSON body into out (when
// non-nil). Non-2xx is an error carrying a bounded body snippet — never
// the request payload, which holds no secrets but may hold message text.
func (c *chatwootClient) doJSON(method, path string, payload any, out any) (int, error) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	return c.execute(req, out)
}

func (c *chatwootClient) execute(req *http.Request, out any) (int, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("chatwoot %s %s: %d: %s", req.Method, req.URL.Path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("chatwoot: decode response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

// extractID pulls an entity id out of the tolerant response shapes.
func extractID(raw json.RawMessage) (int64, bool) {
	var direct struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal(raw, &direct) == nil && direct.ID != 0 {
		return direct.ID, true
	}
	var wrapped struct {
		Payload json.RawMessage `json:"payload"`
	}
	if json.Unmarshal(raw, &wrapped) == nil && len(wrapped.Payload) > 0 {
		if json.Unmarshal(wrapped.Payload, &direct) == nil && direct.ID != 0 {
			return direct.ID, true
		}
		var list []struct {
			ID int64 `json:"id"`
		}
		if json.Unmarshal(wrapped.Payload, &list) == nil && len(list) > 0 {
			return list[0].ID, true
		}
	}
	var list []struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		return list[0].ID, true
	}
	return 0, false
}

// createContact registers (or finds) the WhatsApp user in Chatwoot.
// identifier is the stable WA identity (phone digits, or the LID user for
// LID-only chats); phoneNumber is "+digits" when known.
func (c *chatwootClient) createContact(identifier, name, phoneNumber string) (int64, error) {
	payload := map[string]any{"identifier": identifier}
	if name != "" {
		payload["name"] = name
	}
	if phoneNumber != "" {
		payload["phone_number"] = phoneNumber
	}
	var raw json.RawMessage
	status, err := c.doJSON(http.MethodPost, c.accountPath("/contacts"), payload, &raw)
	if err == nil {
		if id, ok := extractID(raw); ok {
			return id, nil
		}
		return 0, fmt.Errorf("chatwoot: contact create returned no id")
	}
	if status != http.StatusUnprocessableEntity && status != http.StatusConflict {
		return 0, err
	}
	// Already exists: find by search.
	searchURL := c.accountPath("/contacts/search") + "?q=" + url.QueryEscape(identifier)
	var searchRaw json.RawMessage
	if _, serr := c.doJSON(http.MethodGet, searchURL, nil, &searchRaw); serr != nil {
		return 0, err
	}
	if id, ok := extractID(searchRaw); ok {
		return id, nil
	}
	return 0, fmt.Errorf("chatwoot: contact %s exists but search found nothing", identifier)
}

func (c *chatwootClient) createConversation(contactID, inboxID int64, pending bool) (int64, error) {
	payload := map[string]any{
		"source_id":             contactID,
		"inbox_id":              inboxID,
		"additional_attributes": map[string]any{},
	}
	var raw json.RawMessage
	if _, err := c.doJSON(http.MethodPost, c.accountPath("/conversations"), payload, &raw); err != nil {
		return 0, err
	}
	id, ok := extractID(raw)
	if !ok {
		return 0, fmt.Errorf("chatwoot: conversation create returned no id")
	}
	if pending {
		if err := c.toggleConversationStatus(id, "pending"); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// toggleConversationStatus changes a Chatwoot conversation status
// (open, pending or resolved).
func (c *chatwootClient) toggleConversationStatus(conversationID int64, status string) error {
	path := c.accountPath(fmt.Sprintf("/conversations/%d/toggle_status", conversationID))
	_, err := c.doJSON(http.MethodPost, path, map[string]any{"status": status}, nil)
	return err
}

// conversationStatus fetches the current status, accepting both bare and
// payload-wrapped response shapes.
func (c *chatwootClient) conversationStatus(conversationID int64) (string, error) {
	path := c.accountPath(fmt.Sprintf("/conversations/%d", conversationID))
	var raw json.RawMessage
	if _, err := c.doJSON(http.MethodGet, path, nil, &raw); err != nil {
		return "", err
	}
	var direct struct {
		Status  string `json:"status"`
		Payload struct {
			Status string `json:"status"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &direct); err != nil {
		return "", fmt.Errorf("chatwoot: decode conversation: %w", err)
	}
	if direct.Status != "" {
		return direct.Status, nil
	}
	return direct.Payload.Status, nil
}

// reopenConversationIfResolved reopens a resolved conversation when the option
// is enabled. Other statuses (open, pending) are left untouched.
func (c *chatwootClient) reopenConversationIfResolved(conversationID int64) error {
	status, err := c.conversationStatus(conversationID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(status, "resolved") {
		return nil
	}
	return c.toggleConversationStatus(conversationID, "open")
}

// markConversationSeenByAgent marks a conversation as seen by the agent,
// clearing its unread count (Chatwoot's agent-side update_last_seen endpoint).
func (c *chatwootClient) markConversationSeenByAgent(conversationID int64) error {
	_, err := c.doJSON(http.MethodPost, c.accountPath(fmt.Sprintf("/conversations/%d/update_last_seen", conversationID)), map[string]any{}, nil)
	return err
}


func (c *chatwootClient) createMessage(conversationID int64, content string) error {
	payload := map[string]any{
		"content":      content,
		"message_type": "incoming",
		"private":      false,
	}
	_, err := c.doJSON(http.MethodPost, c.accountPath(fmt.Sprintf("/conversations/%d/messages", conversationID)), payload, nil)
	return err
}

// createMessageWithFile posts a message with one attachment (multipart),
// the shape Chatwoot requires for files.
func (c *chatwootClient) createMessageWithFile(conversationID int64, content, fileName, mimeType string, data []byte) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if content != "" {
		_ = w.WriteField("content", content)
	}
	_ = w.WriteField("message_type", "incoming")
	_ = w.WriteField("private", "false")
	if fileName == "" {
		fileName = "file"
	}
	part, err := w.CreateFormFile("attachments[]", fileName)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = mimeType // part content type is sniffed by Chatwoot from the filename/bytes

	req, err := http.NewRequest(http.MethodPost, c.accountPath(fmt.Sprintf("/conversations/%d/messages", conversationID)), &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", w.FormDataContentType())
	_, err = c.execute(req, nil)
	return err
}
