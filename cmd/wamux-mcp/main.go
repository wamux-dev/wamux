// Command wamux-mcp is a Model Context Protocol (MCP) server over stdio
// that exposes a subset of the WaMux HTTP API as tools for MCP clients
// (Claude Desktop, Cursor, agents). It talks only to the HTTP API with the
// configured tokens; it never opens the database or holds WhatsApp sessions.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	serverName    = "wamux-mcp"
	serverVersion = "0.1.0"
	protocolDate  = "2024-11-05"
)

func main() {
	os.Exit(run(os.Stdin, os.Stdout))
}

// apiClient is the WaMux HTTP surface the tools call.
type apiClient struct {
	baseURL       string
	globalKey     string
	instanceToken string
	http          *http.Client
}

func newAPIClient() *apiClient {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("WAMUX_API_URL")), "/")
	if base == "" {
		base = "http://localhost:8080"
	}
	return &apiClient{
		baseURL:       base,
		globalKey:     strings.TrimSpace(os.Getenv("WAMUX_GLOBAL_API_KEY")),
		instanceToken: strings.TrimSpace(os.Getenv("WAMUX_INSTANCE_TOKEN")),
		http:          &http.Client{Timeout: 35 * time.Second},
	}
}

func (c *apiClient) do(method, path, token string, payload []byte) (string, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, c.baseURL+path, body)
	if err != nil {
		return "", err
	}
	if token != "" {
		req.Header.Set("apikey", token)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("waMux API %s %s: HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return string(data), nil
}

func (c *apiClient) tokenFor(args map[string]any) (string, error) {
	if v, ok := args["instanceToken"].(string); ok && v != "" {
		return v, nil
	}
	if c.instanceToken != "" {
		return c.instanceToken, nil
	}
	return "", fmt.Errorf("instanceToken argument or WAMUX_INSTANCE_TOKEN env is required")
}

// --- JSON-RPC plumbing -------------------------------------------------------

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func run(in io.Reader, out io.Writer) int {
	client := newAPIClient()
	enc := json.NewEncoder(out)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 10<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		resp, handled := handleLine(client, line)
		if !handled {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return 1
		}
	}
	return 0
}

// handleLine processes one JSON-RPC line. Notifications (no id) are handled
// silently and report handled=false, per the MCP spec.
func handleLine(c *apiClient, line []byte) (rpcResponse, bool) {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32700, Message: "parse error"},
		}, true
	}
	isNotification := len(req.ID) == 0
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": negotiateProtocol(req.Params),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolDefinitions()}
	case "tools/call":
		text, isErr := callTool(c, req.Params)
		resp.Result = map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}
	default:
		if isNotification {
			return resp, false
		}
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	if isNotification {
		return resp, false
	}
	return resp, true
}

func negotiateProtocol(params json.RawMessage) string {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 && json.Unmarshal(params, &p) == nil && p.ProtocolVersion != "" {
		return p.ProtocolVersion
	}
	return protocolDate
}

// --- tools -------------------------------------------------------------------

type toolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

func schema(props string, required ...string) json.RawMessage {
	req := ""
	if len(required) > 0 {
		quoted := make([]string, len(required))
		for i, r := range required {
			quoted[i] = `"` + r + `"`
		}
		req = `,"required":[` + strings.Join(quoted, ",") + `]`
	}
	return json.RawMessage(`{"type":"object","properties":{` + props + `}` + req + `}`)
}

func toolDefinitions() []toolDef {
	instanceToken := `"instanceToken":{"type":"string","description":"Per-instance apikey token (or WAMUX_INSTANCE_TOKEN env)"}`
	return []toolDef{
		{"list_instances", "List WaMux instances (admin; uses WAMUX_GLOBAL_API_KEY)",
			schema("")},
		{"get_instance", "Get one instance by ID (admin)",
			schema(`"instanceId":{"type":"string"}`, "instanceId")},
		{"send_text", "Send a WhatsApp text message via an instance token",
			schema(instanceToken+`,"number":{"type":"string"},"text":{"type":"string"}`, "number", "text")},
		{"send_media", "Send media by URL via an instance token (image, video, document, audio)",
			schema(instanceToken+`,"number":{"type":"string"},"url":{"type":"string"},"type":{"type":"string"},"caption":{"type":"string"}`, "number", "url", "type")},
		{"check_numbers", "Check which phone numbers are on WhatsApp",
			schema(instanceToken+`,"numbers":{"type":"array","items":{"type":"string"}}`, "numbers")},
		{"list_contacts", "List the instance's WhatsApp contacts",
			schema(instanceToken)},
		{"chat_history", "Read stored message history for one chat (newest first)",
			schema(instanceToken+`,"chat":{"type":"string"},"limit":{"type":"integer"}`, "chat")},
	}
}

func callTool(c *apiClient, params json.RawMessage) (string, bool) {
	var call struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &call); err != nil {
		return "invalid tools/call params: " + err.Error(), true
	}
	args := map[string]any{}
	if len(call.Arguments) > 0 {
		if err := json.Unmarshal(call.Arguments, &args); err != nil {
			return "invalid tool arguments: " + err.Error(), true
		}
	}
	str := func(key string) string {
		if v, ok := args[key].(string); ok {
			return v
		}
		return ""
	}

	switch call.Name {
	case "list_instances":
		if c.globalKey == "" {
			return "WAMUX_GLOBAL_API_KEY is not set", true
		}
		return c.unwrap(c.do(http.MethodGet, "/instance/all", c.globalKey, nil))
	case "get_instance":
		id := str("instanceId")
		if id == "" {
			return "instanceId is required", true
		}
		if c.globalKey == "" {
			return "WAMUX_GLOBAL_API_KEY is not set", true
		}
		return c.unwrap(c.do(http.MethodGet, "/instance/info/"+url.PathEscape(id), c.globalKey, nil))
	case "send_text":
		token, err := c.tokenFor(args)
		if err != nil {
			return err.Error(), true
		}
		return c.unwrap(c.postJSON("/send/text", token, map[string]any{
			"number": str("number"), "text": str("text"),
		}))
	case "send_media":
		token, err := c.tokenFor(args)
		if err != nil {
			return err.Error(), true
		}
		payload := map[string]any{"number": str("number"), "url": str("url"), "type": str("type")}
		if caption := str("caption"); caption != "" {
			payload["caption"] = caption
		}
		return c.unwrap(c.postJSON("/send/media", token, payload))
	case "check_numbers":
		token, err := c.tokenFor(args)
		if err != nil {
			return err.Error(), true
		}
		return c.unwrap(c.postJSON("/user/check", token, map[string]any{"number": args["numbers"]}))
	case "list_contacts":
		token, err := c.tokenFor(args)
		if err != nil {
			return err.Error(), true
		}
		return c.unwrap(c.do(http.MethodGet, "/user/contacts", token, nil))
	case "chat_history":
		token, err := c.tokenFor(args)
		if err != nil {
			return err.Error(), true
		}
		q := url.Values{}
		q.Set("chat", str("chat"))
		if limit, ok := args["limit"].(float64); ok && limit > 0 {
			q.Set("limit", fmt.Sprintf("%d", int(limit)))
		}
		return c.unwrap(c.do(http.MethodGet, "/chat/history?"+q.Encode(), token, nil))
	default:
		return "unknown tool: " + call.Name, true
	}
}

func (c *apiClient) postJSON(path, token string, payload map[string]any) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return c.do(http.MethodPost, path, token, data)
}

// unwrap turns an API call outcome into MCP tool-result text + isError flag.
func (c *apiClient) unwrap(text string, err error) (string, bool) {
	if err != nil {
		return err.Error(), true
	}
	return text, false
}
