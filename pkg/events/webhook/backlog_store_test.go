package webhook_producer

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wamux-dev/wamux/pkg/config"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

func testBacklogKey() []byte { return bytes.Repeat([]byte{7}, 32) }

func TestSQLiteBacklogPersistsEncryptsAndCleansSpool(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "backlog.db")
	store, err := OpenSQLiteBacklog(path, testBacklogKey(), 3, 1<<20)
	if err != nil {
		t.Fatal(err)
	}

	key := []byte("0123456789abcdef0123456789abcdef")
	id1, err := store.Enqueue(backlogRow{
		Endpoint: "https://hook.example/a", EventID: "evt-1", UserID: "inst",
		Payload: []byte(`{"event":"Message"}`), HMACKey: key, EnqueuedAt: time.Now().UnixMilli(),
	})
	if err != nil {
		t.Fatal(err)
	}
	spoolFile := filepath.Join(dir, "payload.json")
	if err := os.WriteFile(spoolFile, []byte(`{"event":"SendMessage"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	id2, err := store.Enqueue(backlogRow{
		Endpoint: "https://hook.example/b", EventID: "evt-1", UserID: "inst",
		SpoolPath: spoolFile, SpoolSize: 25, EnqueuedAt: time.Now().UnixMilli(),
	})
	if err != nil {
		t.Fatal(err)
	}

	// HMAC key must not be stored in plaintext.
	var rawKey string
	if err := store.db.QueryRow(`SELECT hmac_key FROM webhook_backlog WHERE id = ?`, id1).Scan(&rawKey); err != nil {
		t.Fatal(err)
	}
	if rawKey == string(key) || rawKey == "" {
		t.Fatalf("hmac_key stored unencrypted: %q", rawKey)
	}

	row, err := store.Load(id1)
	if err != nil {
		t.Fatal(err)
	}
	if string(row.HMACKey) != string(key) || string(row.Payload) != `{"event":"Message"}` || row.EventID != "evt-1" {
		t.Fatalf("loaded row mismatch: %+v", row)
	}
	if err := store.RecordAttempt(id1, 2, time.Now().Add(time.Minute).UnixMilli(), "timeout"); err != nil {
		t.Fatal(err)
	}
	row, err = store.Load(id1)
	if err != nil || row.Attempts != 2 || row.LastError != "timeout" || row.NextAttemptAt == 0 {
		t.Fatalf("attempt state not persisted: %+v err=%v", row, err)
	}

	pending, err := store.ListPending()
	if err != nil || len(pending) != 2 {
		t.Fatalf("ListPending = %d, err=%v", len(pending), err)
	}
	statsBytes, statsAge := store.BacklogStats()
	if statsBytes <= 0 || statsAge < 0 {
		t.Fatalf("BacklogStats = %d, %v", statsBytes, statsAge)
	}

	// Third and fourth rows hit the row quota (maxRows=3; id1/id2 already there).
	if _, err := store.Enqueue(backlogRow{Endpoint: "https://hook.example/c", EventID: "evt-2", UserID: "inst", Payload: []byte("x"), EnqueuedAt: time.Now().UnixMilli()}); err != nil {
		t.Fatalf("third row: %v", err)
	}
	if _, err := store.Enqueue(backlogRow{Endpoint: "https://hook.example/c", EventID: "evt-3", UserID: "inst", Payload: []byte("y"), EnqueuedAt: time.Now().UnixMilli()}); err != errQueueFull {
		t.Fatalf("quota error = %v, want errQueueFull", err)
	}

	if err := store.Delete(id1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(spoolFile); err != nil {
		t.Fatalf("spool file removed while another row references it: %v", err)
	}
	if err := store.Delete(id2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(spoolFile); !os.IsNotExist(err) {
		t.Fatalf("spool file not removed after last reference: %v", err)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen: the remaining third row survives a process restart.
	store2, err := OpenSQLiteBacklog(path, testBacklogKey(), 3, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	pending, err = store2.ListPending()
	if err != nil || len(pending) != 1 || pending[0].EventID != "evt-2" {
		t.Fatalf("reopened pending = %+v err=%v", pending, err)
	}
}

func TestDurableBacklogReplaysAfterRestartAndCleansRows(t *testing.T) {
	srv, got := newCaptureServer(t, nil)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "backlog.db")
	key := []byte("0123456789abcdef0123456789abcdef")
	body := []byte(`{"event":"Message","data":{"Message":{"conversation":"hi"}}}`)

	store1, err := OpenSQLiteBacklog(dbPath, testBacklogKey(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store1.Enqueue(backlogRow{
		Endpoint: srv.URL, EventID: "evt-durable-1", UserID: "i1", Payload: body,
		HMACKey: key, EnqueuedAt: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	// Simulate the process dying before delivery: close the database without a
	// producer Drain; reopening must replay the row.
	if err := store1.Close(); err != nil {
		t.Fatal(err)
	}

	store2, err := OpenSQLiteBacklog(dbPath, testBacklogKey(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	t.Cleanup(func() { _ = logs.GetLogger("i1").Close() })
	p := NewWebhookProducer("", logs,
		WithGuard(ssrf.New(ssrf.WithAllowPrivateNetworks(true))),
		WithSQLiteBacklog(store2),
	).(*webhookProducer)

	req := nextRequest(t, got)
	if !bytes.Equal(req.body, body) {
		t.Fatalf("replayed body mismatch: %q", req.body)
	}
	if gotID := req.headers.Get(webhooksign.EventIDHeader); gotID != "evt-durable-1" {
		t.Fatalf("event id = %q", gotID)
	}
	if !webhooksign.Verify(key, req.body, req.headers.Get(webhooksign.SignatureHeader)) {
		t.Fatal("legacy signature did not verify after replay")
	}
	if gotSig := req.headers.Get(webhooksign.EventSignatureHeader); gotSig == "" {
		t.Fatal("missing event signature after replay")
	}

	waitFor(t, func() bool {
		n, err := store2.PendingCount()
		return err == nil && n == 0
	}, "durable row not removed after successful delivery")
	if err := p.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
}

func TestDurableBacklogSpooledFileContract(t *testing.T) {
	srv, got := newCaptureServer(t, nil)
	dbPath := filepath.Join(t.TempDir(), "backlog.db")
	store, err := OpenSQLiteBacklog(dbPath, testBacklogKey(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	t.Cleanup(func() { _ = logs.GetLogger("i1").Close() })
	p := NewWebhookProducer("", logs,
		WithGuard(ssrf.New(ssrf.WithAllowPrivateNetworks(true))),
		WithSQLiteBacklog(store),
	).(*webhookProducer)

	body := []byte(`{"event":"Message","data":{"Message":{"base64":"QUJDRA=="}}}`)
	path := filepath.Join(t.TempDir(), "payload.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.ProduceSignedEventFile("q", path, int64(len(body)), srv.URL, "i1", nil, "evt-file-durable"); err != nil {
		t.Fatal(err)
	}
	req := nextRequest(t, got)
	if !bytes.Equal(req.body, body) {
		t.Fatalf("spooled body mismatch: %q", req.body)
	}
	if gotID := req.headers.Get(webhooksign.EventIDHeader); gotID != "evt-file-durable" {
		t.Fatalf("event id = %q", gotID)
	}
	waitFor(t, func() bool {
		n, err := store.PendingCount()
		if err != nil || n != 0 {
			return false
		}
		_, err = os.Stat(path)
		return os.IsNotExist(err)
	}, "durable spool file not removed after delivery")
	if err := p.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
}

func TestDurableBacklogLargePayloadSpillsAndCleans(t *testing.T) {
	if err := localmedia.SetTempDir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = localmedia.SetTempDir("") })
	spoolDir := localmedia.SpoolDir()

	srv, got := newCaptureServer(t, nil)
	dbPath := filepath.Join(t.TempDir(), "backlog.db")
	store, err := OpenSQLiteBacklog(dbPath, testBacklogKey(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	t.Cleanup(func() { _ = logs.GetLogger("i1").Close() })
	p := NewWebhookProducer("", logs,
		WithGuard(ssrf.New(ssrf.WithAllowPrivateNetworks(true))),
		WithSQLiteBacklog(store),
	).(*webhookProducer)

	payload := bytes.Repeat([]byte("a"), durableInlinePayloadLimit+1024)
	if err := p.ProduceSignedEvent("q", payload, srv.URL, "i1", nil, "evt-large"); err != nil {
		t.Fatal(err)
	}
	req := nextRequest(t, got)
	if !bytes.Equal(req.body, payload) {
		t.Fatalf("large payload mismatch: got %d bytes, want %d", len(req.body), len(payload))
	}
	waitFor(t, func() bool {
		n, err := store.PendingCount()
		if err != nil || n != 0 {
			return false
		}
		entries, err := os.ReadDir(spoolDir)
		return err == nil && len(entries) == 0
	}, "spool file not cleaned after large payload delivery")
	if err := p.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
}
