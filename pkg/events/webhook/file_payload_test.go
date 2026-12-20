package webhook_producer

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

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

// Spooled deliveries are disk-backed, so enqueuing more logical bytes than
// the RAM byte budget (maxEndpointQueueBytes) must not reject them: only the
// count cap bounds them. In-memory payloads keep the byte budget (covered by
// the queue-full tests using []byte deliveries).
func TestSpoolBacklogExceedsRamByteBudget(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-time.After(20 * time.Second):
		}
	}))
	defer srv.Close()
	defer close(release)

	p := newTestProducer(t, srv.URL)
	dir := t.TempDir()
	const n = 80 // 80 MiB logical > the 64 MiB RAM byte budget
	const size = 1 << 20
	for i := 0; i < n; i++ {
		path := filepath.Join(dir, "spool-"+strconv.Itoa(i)+".json")
		if err := os.WriteFile(path, bytes.Repeat([]byte{byte(i)}, size), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := p.ProduceSignedEventFile("q", path, size, "", "i1", nil, "evt-spool-"+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}

	// Workers are stuck on the hanging endpoint, so every delivery is still
	// pending: 8 in flight + 72 queued. None was rejected by the byte budget.
	if got := p.QueueDepth(); got != n {
		t.Fatalf("pending = %d, want %d (spooled deliveries must skip the RAM byte budget)", got, n)
	}
	queuedBytes, _ := p.BacklogStats()
	if want := int64(72) << 20; queuedBytes != want {
		t.Fatalf("queued logical bytes = %d, want %d (80 spooled minus 8 in flight)", queuedBytes, want)
	}
}
