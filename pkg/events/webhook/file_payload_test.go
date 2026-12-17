package webhook_producer

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

func TestProduceSignedEventFileStreamsTwoEndpointsAndCleansUp(t *testing.T) {
	srv, got := newCaptureServer(t, nil)
	p := newTestProducer(t, srv.URL)

	key := []byte("0123456789abcdef0123456789abcdef")
	body := []byte(`{"event":"Message","data":{"Message":{"base64":"QUJDRA=="}}}`)
	path := filepath.Join(t.TempDir(), "payload.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := p.ProduceSignedEventFile("q", path, int64(len(body)), srv.URL+"/second", "i1", key, "evt-file-1"); err != nil {
		t.Fatalf("ProduceSignedEventFile: %v", err)
	}

	// The event is delivered to the global URL and the instance URL, both from
	// the same spool file, with signatures over the exact streamed bytes.
	for i := 0; i < 2; i++ {
		req := nextRequest(t, got)
		if !bytes.Equal(req.body, body) {
			t.Fatalf("delivered body mismatch: %q", req.body)
		}
		if gotID := req.headers.Get(webhooksign.EventIDHeader); gotID != "evt-file-1" {
			t.Fatalf("event id header = %q", gotID)
		}
		ts, _ := strconv.ParseInt(req.headers.Get(webhooksign.TimestampHeader), 10, 64)
		attempt, _ := strconv.Atoi(req.headers.Get(webhooksign.AttemptHeader))
		if got := req.headers.Get(webhooksign.SignatureHeader); got != webhooksign.Sign(key, body) {
			t.Fatalf("legacy signature mismatch: %q", got)
		}
		if got := req.headers.Get(webhooksign.EventSignatureHeader); got != webhooksign.SignEvent(key, ts, "evt-file-1", attempt, body) {
			t.Fatalf("event signature mismatch: %q", got)
		}
		if ct := req.headers.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("content-type = %q", ct)
		}
	}

	waitFor(t, func() bool {
		_, err := os.Stat(path)
		return os.IsNotExist(err)
	}, "spool file was not removed after the last delivery")

	// A delivery that permanently fails still releases the spool file.
	srvBad, gotBad := newCaptureServer(t, func(int) int { return http.StatusBadRequest })
	p2 := newTestProducer(t, srvBad.URL)
	path2 := filepath.Join(t.TempDir(), "payload2.json")
	if err := os.WriteFile(path2, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p2.ProduceSignedEventFile("q", path2, int64(len(body)), "", "i1", nil, "evt-file-2"); err != nil {
		t.Fatal(err)
	}
	_ = nextRequest(t, gotBad)
	waitFor(t, func() bool {
		_, err := os.Stat(path2)
		return os.IsNotExist(err)
	}, "spool file not removed after a rejected delivery")
}
