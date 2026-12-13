package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeAPI(t *testing.T) (*httptest.Server, *[]string, *[]string, *[]string) {
	t.Helper()
	var paths, keys []string
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		keys = append(keys, r.Header.Get("apikey"))
		body := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
		bodies = append(bodies, string(body))
		switch r.URL.Path {
		case "/instance/all":
			_, _ = w.Write([]byte(`[{"id":"i1","name":"Desk"}]`))
		case "/send/text":
			_, _ = w.Write([]byte(`{"message":"success","data":{"id":"WAMID1"}}`))
		case "/cloud/templates", "/chat/chats", "/group/list":
			_, _ = w.Write([]byte(`{"message":"success","data":[]}`))
		case "/send/template", "/send/poll", "/group/info":
			_, _ = w.Write([]byte(`{"message":"success","data":{"id":"WAMID2"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &paths, &keys, &bodies
}

func call(t *testing.T, c *apiClient, line string) rpcResponse {
	t.Helper()
	resp, handled := handleLine(c, []byte(line))
	if !handled {
		t.Fatalf("line not handled: %s", line)
	}
	return resp
}

func TestInitializeEchoesProtocol(t *testing.T) {
	srv, _, _, _ := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, http: srv.Client()}
	resp := call(t, c, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-01-01"}}`)
	if resp.Error != nil {
		t.Fatalf("error: %+v", resp.Error)
	}
	data, _ := json.Marshal(resp.Result)
	if !strings.Contains(string(data), `"protocolVersion":"2025-01-01"`) {
		t.Fatalf("result = %s", data)
	}
	if !strings.Contains(string(data), `"name":"wamux-mcp"`) {
		t.Fatalf("serverInfo missing: %s", data)
	}
}

func TestToolsListAndCallSendText(t *testing.T) {
	srv, paths, keys, _ := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, globalKey: "global", http: srv.Client()}

	resp := call(t, c, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	data, _ := json.Marshal(resp.Result)
	if !strings.Contains(string(data), "send_text") || !strings.Contains(string(data), "chat_history") {
		t.Fatalf("tools/list missing expected tools: %s", data)
	}

	resp = call(t, c, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"send_text","arguments":{"instanceToken":"inst-tok","number":"5511","text":"hi"}}}`)
	if resp.Error != nil {
		t.Fatalf("call error: %+v", resp.Error)
	}
	result, _ := json.Marshal(resp.Result)
	if !strings.Contains(string(result), "WAMID1") {
		t.Fatalf("result = %s", result)
	}
	if len(*paths) != 1 || (*paths)[0] != "POST /send/text" {
		t.Fatalf("paths = %v", *paths)
	}
	if (*keys)[0] != "inst-tok" {
		t.Fatalf("apikey header = %q, want inst-tok", (*keys)[0])
	}
}

func TestUnknownToolAndMethod(t *testing.T) {
	srv, _, _, _ := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, http: srv.Client()}

	resp := call(t, c, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)
	data, _ := json.Marshal(resp.Result)
	if !strings.Contains(string(data), "unknown tool") {
		t.Fatalf("result = %s", data)
	}

	resp = call(t, c, `{"jsonrpc":"2.0","id":5,"method":"bogus/method"}`)
	if resp.Error == nil || resp.Error.Code != -32601 {
		t.Fatalf("error = %+v, want -32601", resp.Error)
	}

	resp = call(t, c, `{not json`)
	if resp.Error == nil || resp.Error.Code != -32700 {
		t.Fatalf("error = %+v, want -32700", resp.Error)
	}
}

func TestNotificationHasNoResponse(t *testing.T) {
	srv, _, _, _ := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, http: srv.Client()}
	if _, handled := handleLine(c, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); handled {
		t.Fatal("notification should not produce a response")
	}
}

func TestRunLoopServesLines(t *testing.T) {
	srv, _, _, _ := fakeAPI(t)
	_ = srv
	in := strings.NewReader(
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n" +
			"{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n" +
			"{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n")
	var out strings.Builder
	// Swap the default client base via env is process-wide; run() builds its
	// own client from env, so just verify the loop framing with ping/list
	// (tools/list needs no backend).
	if code := run(in, &out); code != 0 {
		t.Fatalf("run() = %d", code)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses (notification skipped), got %d: %q", len(lines), out.String())
	}
}

func TestNewToolsCallEndpoints(t *testing.T) {
	srv, paths, keys, bodies := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, http: srv.Client()}

	resp := call(t, c, `{"jsonrpc":"2.0","id":10,"method":"tools/list"}`)
	listing, _ := json.Marshal(resp.Result)
	for _, want := range []string{"list_templates", "send_template", "send_poll", "list_groups", "get_group_info", "list_chats"} {
		if !strings.Contains(string(listing), want) {
			t.Fatalf("tools/list missing %s: %s", want, listing)
		}
	}

	calls := []struct {
		name string
		line string
		path string
	}{
		{"list_templates", `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"list_templates","arguments":{"instanceToken":"tok"}}}`, "GET /cloud/templates"},
		{"send_template", `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"send_template","arguments":{"instanceToken":"tok","number":"5511","name":"hello","language":"pt_BR","components":[{"type":"BODY","parameters":[{"type":"text","text":"Ana"}]}]}}}`, "POST /send/template"},
		{"send_poll", `{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"send_poll","arguments":{"instanceToken":"tok","number":"5511","question":"Café?","options":["sim","não"]}}}`, "POST /send/poll"},
		{"list_groups", `{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"list_groups","arguments":{"instanceToken":"tok"}}}`, "GET /group/list"},
		{"get_group_info", `{"jsonrpc":"2.0","id":15,"method":"tools/call","params":{"name":"get_group_info","arguments":{"instanceToken":"tok","groupJid":"120363@g.us"}}}`, "POST /group/info"},
		{"list_chats", `{"jsonrpc":"2.0","id":16,"method":"tools/call","params":{"name":"list_chats","arguments":{"instanceToken":"tok","limit":5}}}`, "GET /chat/chats"},
	}
	for _, tc := range calls {
		resp := call(t, c, tc.line)
		if resp.Error != nil {
			t.Fatalf("%s: rpc error %+v", tc.name, resp.Error)
		}
		result, _ := json.Marshal(resp.Result)
		if strings.Contains(string(result), `"isError":true`) {
			t.Fatalf("%s returned isError: %s", tc.name, result)
		}
		found := false
		for _, p := range *paths {
			if p == tc.path {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: expected call %s, paths = %v", tc.name, tc.path, *paths)
		}
	}
	for _, k := range *keys {
		if k != "tok" {
			t.Fatalf("apikey = %q, want tok (all: %v)", k, *keys)
		}
	}
	// Components pass through verbatim; poll defaults maxAnswer to 1.
	var sawTemplate, sawPoll bool
	for _, b := range *bodies {
		if strings.Contains(b, `"components"`) && strings.Contains(b, "Ana") {
			sawTemplate = true
		}
		if strings.Contains(b, "Café?") && strings.Contains(b, `"maxAnswer":1`) {
			sawPoll = true
		}
	}
	if !sawTemplate || !sawPoll {
		t.Fatalf("payloads wrong: template=%v poll=%v bodies=%v", sawTemplate, sawPoll, *bodies)
	}

	// Missing groupJid is a tool error, not an HTTP call.
	before := len(*paths)
	resp = call(t, c, `{"jsonrpc":"2.0","id":17,"method":"tools/call","params":{"name":"get_group_info","arguments":{"instanceToken":"tok"}}}`)
	result, _ := json.Marshal(resp.Result)
	if !strings.Contains(string(result), "groupJid is required") || len(*paths) != before {
		t.Fatalf("missing groupJid: result=%s paths %d -> %d", result, before, len(*paths))
	}
}

func TestHTTPTransport(t *testing.T) {
	srv, _, _, _ := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, http: srv.Client()}
	mcp := httptest.NewServer(mcpHTTPHandler(c, "sekret"))
	defer mcp.Close()

	post := func(path, auth, body string) (int, string) {
		req, _ := http.NewRequest(http.MethodPost, mcp.URL+path, strings.NewReader(body))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := mcp.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		buf := make([]byte, 4096)
		n, _ := resp.Body.Read(buf)
		return resp.StatusCode, string(buf[:n])
	}

	if st, _ := post("/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); st != http.StatusUnauthorized {
		t.Fatalf("no-auth status = %d, want 401", st)
	}
	st, body := post("/mcp", "Bearer sekret", `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)
	if st != http.StatusOK || !strings.Contains(body, "wamux-mcp") {
		t.Fatalf("initialize = %d %s", st, body)
	}
	st, _ = post("/mcp", "Bearer sekret", `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if st != http.StatusAccepted {
		t.Fatalf("notification status = %d, want 202", st)
	}
	req, _ := http.NewRequest(http.MethodGet, mcp.URL+"/mcp", nil)
	req.Header.Set("Authorization", "Bearer sekret")
	resp, err := mcp.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp status = %d, want 405", resp.StatusCode)
	}
	resp, err = mcp.Client().Get(mcp.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", resp.StatusCode)
	}
}

func TestHTTPTransportRejectsBrowserOrigin(t *testing.T) {
	srv, paths, _, _ := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, http: srv.Client()}
	// No token: the loopback-without-auth case a web page could reach.
	mcp := httptest.NewServer(mcpHTTPHandler(c, ""))
	defer mcp.Close()

	req, _ := http.NewRequest(http.MethodPost, mcp.URL+"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_instances"}}`))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := mcp.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	if len(*paths) != 0 {
		t.Fatalf("browser request reached the API: %v", *paths)
	}
}

func TestLoopbackAddr(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:8080": true,
		"[::1]:8080":     true,
		"localhost:8080": true,
		":8080":          false,
		"0.0.0.0:8080":   false,
		"10.0.0.5:8080":  false,
		"garbage":        false,
	}
	for addr, want := range cases {
		if got := loopbackAddr(addr); got != want {
			t.Errorf("loopbackAddr(%q) = %v, want %v", addr, got, want)
		}
	}
}
