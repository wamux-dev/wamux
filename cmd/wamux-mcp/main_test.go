package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeAPI(t *testing.T) (*httptest.Server, *[]string, *[]string) {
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
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &paths, &keys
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
	srv, _, _ := fakeAPI(t)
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
	srv, paths, keys := fakeAPI(t)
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
	srv, _, _ := fakeAPI(t)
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
	srv, _, _ := fakeAPI(t)
	c := &apiClient{baseURL: srv.URL, http: srv.Client()}
	if _, handled := handleLine(c, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); handled {
		t.Fatal("notification should not produce a response")
	}
}

func TestRunLoopServesLines(t *testing.T) {
	srv, _, _ := fakeAPI(t)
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
