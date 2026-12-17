package webhook_producer

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wamux-dev/wamux/pkg/config"
	producer_interfaces "github.com/wamux-dev/wamux/pkg/events/interfaces"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

func TestWebhookGuardBlocksPrivateByDefault(t *testing.T) {
	t.Setenv("INTEGRATIONS_ALLOW_PRIVATE", "")
	p := NewWebhookProducer("", nil).(*webhookProducer)
	if !p.guard.BlockedIP(net.ParseIP("127.0.0.1")) {
		t.Fatal("webhook guard allowed loopback without the opt-in")
	}
	if p.guard.BlockedIP(net.ParseIP("93.184.216.34")) {
		t.Fatal("webhook guard blocked a public address")
	}
}

// newTestProducer builds a producer with waits short enough to test a real
// backoff without sleeping through it.
func newTestProducer(t *testing.T, globalURL string) *webhookProducer {
	t.Helper()

	logs := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: t.TempDir()})
	p := NewWebhookProducer(globalURL, logs, WithGuard(ssrf.New(ssrf.WithAllowPrivateNetworks(true)))).(*webhookProducer)
	p.maxAttempts = 3
	p.baseDelay = time.Millisecond
	p.maxDelay = 2 * time.Millisecond
	// Deliveries run in the background and log when they finish. Wait for them
	// and close the logger before t.TempDir's cleanup removes the directory;
	// otherwise a late log line races the removal and can recreate it.
	t.Cleanup(func() {
		deadline := time.Now().Add(3 * time.Second)
		for p.QueueDepth() > 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		_ = logs.GetLogger("i1").Close()
	})
	return p
}

// waitFor polls until cond holds or the deadline passes, so tests do not depend
// on a fixed sleep to observe an asynchronous delivery.
func waitFor(t *testing.T, cond func() bool, msg string) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal(msg)
}

type capturedRequest struct {
	body    []byte
	headers http.Header
}

// newCaptureServer records every request and decides its status from the
// 1-based hit number. Responses are written immediately so retries proceed.
func newCaptureServer(t *testing.T, statusForHit func(hit int) int) (*httptest.Server, <-chan capturedRequest) {
	t.Helper()
	got := make(chan capturedRequest, 16)
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- capturedRequest{body: body, headers: r.Header.Clone()}
		hit := int(atomic.AddInt64(&hits, 1))
		status := http.StatusOK
		if statusForHit != nil {
			status = statusForHit(hit)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func nextRequest(t *testing.T, got <-chan capturedRequest) capturedRequest {
	t.Helper()
	select {
	case req := <-got:
		return req
	case <-time.After(3 * time.Second):
		t.Fatal("webhook request was never delivered")
		return capturedRequest{}
	}
}

func headerTimestamp(t *testing.T, h http.Header) int64 {
	t.Helper()
	raw := h.Get(webhooksign.TimestampHeader)
	ts, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("X-Wamux-Timestamp = %q, not Unix seconds: %v", raw, err)
	}
	return ts
}

func headerAttempt(t *testing.T, h http.Header) int {
	t.Helper()
	raw := h.Get(webhooksign.AttemptHeader)
	attempt, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatalf("X-Wamux-Attempt = %q, not an integer: %v", raw, err)
	}
	return attempt
}

func assertDualSignatures(t *testing.T, key, body []byte, h http.Header, eventID string, attempt int, timestamp int64) {
	t.Helper()
	legacy := h.Get(webhooksign.SignatureHeader)
	if legacy == "" {
		t.Fatal("missing legacy " + webhooksign.SignatureHeader)
	}
	if want := webhooksign.Sign(key, body); legacy != want {
		t.Fatalf("legacy signature = %q, want body-only HMAC %q", legacy, want)
	}
	if !webhooksign.Verify(key, body, legacy) {
		t.Fatal("legacy signature does not verify over the delivered body")
	}

	eventSig := h.Get(webhooksign.EventSignatureHeader)
	if eventSig == "" {
		t.Fatal("missing " + webhooksign.EventSignatureHeader)
	}
	if len(eventSig) != 64 || eventSig != strings.ToLower(eventSig) {
		t.Fatalf("event signature %q is not 64 lowercase hex characters", eventSig)
	}
	if !webhooksign.VerifyEvent(key, timestamp, eventID, attempt, body, eventSig) {
		t.Fatal("event signature does not verify over timestamp/eventId/attempt/body")
	}
	if eventSig == legacy {
		t.Fatal("event signature unexpectedly equals the legacy body-only signature")
	}
}

func TestSplitWebhookURLs(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{"empty", "", nil},
		{"disabled", "disabled", nil},
		{"single", "https://a.example/hook", []string{"https://a.example/hook"}},
		{
			"newline comma semicolon",
			"https://a.example/hook\nhttps://b.example/hook, https://c.example/hook;https://d.example/hook",
			[]string{"https://a.example/hook", "https://b.example/hook", "https://c.example/hook", "https://d.example/hook"},
		},
		{
			"json array",
			`["https://a.example/hook","https://b.example/hook"]`,
			[]string{"https://a.example/hook", "https://b.example/hook"},
		},
		{
			"duplicates and blanks dropped",
			"https://a.example/hook\n\nhttps://a.example/hook,https://b.example/hook,",
			[]string{"https://a.example/hook", "https://b.example/hook"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitWebhookURLs(tt.raw)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("splitWebhookURLs(%q) = %#v, want %#v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestDeliversPayloadToInstanceWebhook(t *testing.T) {
	var hits int64
	var body atomic.Value

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ := io.ReadAll(r.Body)
		body.Store(string(received))
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	if err := p.Produce("inst.message", []byte(`{"event":"Message"}`), server.URL, "i1"); err != nil {
		t.Fatalf("Produce: %v", err)
	}

	waitFor(t, func() bool { return atomic.LoadInt64(&hits) == 1 }, "webhook was never delivered")
	if got := body.Load(); got != `{"event":"Message"}` {
		t.Errorf("body = %v, want the original payload", got)
	}
}

// Signed deliveries must carry the header a consumer can verify, and the
// signature must cover the exact bytes that were sent.
func TestProduceSignedAddsVerifiableSignature(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	payload := []byte(`{"event":"Message","instanceId":"i1"}`)

	var sig atomic.Value
	var received atomic.Value
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received.Store(string(body))
		sig.Store(r.Header.Get(webhooksign.SignatureHeader))
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	if err := p.ProduceSigned("inst.message", payload, server.URL, "i1", key); err != nil {
		t.Fatalf("ProduceSigned: %v", err)
	}
	waitFor(t, func() bool { return atomic.LoadInt64(&hits) == 1 }, "signed webhook was never delivered")

	gotSig, _ := sig.Load().(string)
	if gotSig == "" {
		t.Fatal("signed delivery is missing the " + webhooksign.SignatureHeader + " header")
	}
	if !webhooksign.Verify(key, []byte(received.Load().(string)), gotSig) {
		t.Fatalf("signature %q does not verify over the delivered body", gotSig)
	}
}

func TestSignedDeliveryCarriesMetadataAndDualSignatures(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	payload := []byte(`{"event":"Message","data":{"id":"abc"}}`)
	server, got := newCaptureServer(t, nil)

	before := time.Now().Unix()
	p := newTestProducer(t, "")
	if err := p.ProduceSigned("inst.message", payload, server.URL, "i1", key); err != nil {
		t.Fatalf("ProduceSigned: %v", err)
	}
	req := nextRequest(t, got)
	after := time.Now().Unix()

	if !bytes.Equal(req.body, payload) {
		t.Fatalf("body = %q, want %q", req.body, payload)
	}
	eventID := req.headers.Get(webhooksign.EventIDHeader)
	if eventID == "" {
		t.Fatal("missing " + webhooksign.EventIDHeader)
	}
	ts := headerTimestamp(t, req.headers)
	if ts < before || ts > after {
		t.Fatalf("timestamp = %d, want between %d and %d", ts, before, after)
	}
	if attempt := headerAttempt(t, req.headers); attempt != 1 {
		t.Fatalf("attempt = %d, want 1", attempt)
	}
	assertDualSignatures(t, key, req.body, req.headers, eventID, 1, ts)
}

// Retries keep the event id, increment the attempt and refresh the timestamp,
// while re-signing the exact same body with both schemes.
func TestRetriesPreserveEventIDIncrementAttemptAndRefreshTimestamp(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	payload := []byte(`{"event":"Message","data":{"id":"retry"}}`)
	server, got := newCaptureServer(t, func(hit int) int {
		if hit < 3 {
			return http.StatusInternalServerError
		}
		return http.StatusOK
	})

	p := newTestProducer(t, "")
	p.maxAttempts = 3
	ticks := []time.Time{
		time.Unix(1760000100, 0),
		time.Unix(1760000200, 0),
		time.Unix(1760000300, 0),
	}
	var clockMu sync.Mutex
	tickIndex := 0
	p.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		i := tickIndex
		if tickIndex < len(ticks)-1 {
			tickIndex++
		}
		return ticks[i]
	}

	if err := p.ProduceSigned("inst.message", payload, server.URL, "i1", key); err != nil {
		t.Fatalf("ProduceSigned: %v", err)
	}

	var eventID, legacy string
	for i := 0; i < 3; i++ {
		req := nextRequest(t, got)
		if !bytes.Equal(req.body, payload) {
			t.Fatalf("attempt %d body = %q, want %q", i+1, req.body, payload)
		}
		if gotID := req.headers.Get(webhooksign.EventIDHeader); gotID == "" {
			t.Fatalf("attempt %d missing event id", i+1)
		} else if eventID == "" {
			eventID = gotID
		} else if gotID != eventID {
			t.Fatalf("attempt %d event id = %q, want stable %q", i+1, gotID, eventID)
		}

		if wantAttempt := i + 1; headerAttempt(t, req.headers) != wantAttempt {
			t.Fatalf("attempt header = %d, want %d", headerAttempt(t, req.headers), wantAttempt)
		}
		ts := headerTimestamp(t, req.headers)
		if wantTs := ticks[i].Unix(); ts != wantTs {
			t.Fatalf("attempt %d timestamp = %d, want %d", i+1, ts, wantTs)
		}

		assertDualSignatures(t, key, req.body, req.headers, eventID, i+1, ts)
		gotLegacy := req.headers.Get(webhooksign.SignatureHeader)
		if legacy == "" {
			legacy = gotLegacy
		} else if gotLegacy != legacy {
			t.Fatalf("attempt %d legacy signature changed across retries", i+1)
		}
	}
}

// A caller-supplied event id is shared by the global and the instance endpoint.
func TestEventIDIsSharedAcrossEndpoints(t *testing.T) {
	globalServer, globalGot := newCaptureServer(t, nil)
	instanceServer, instanceGot := newCaptureServer(t, nil)

	p := newTestProducer(t, globalServer.URL)
	if err := p.ProduceSignedEvent("inst.message", []byte(`{"event":"Message"}`), instanceServer.URL, "i1", nil, "evt-shared"); err != nil {
		t.Fatalf("ProduceSignedEvent: %v", err)
	}
	for name, got := range map[string]<-chan capturedRequest{
		"global": globalGot, "instance": instanceGot,
	} {
		req := nextRequest(t, got)
		if id := req.headers.Get(webhooksign.EventIDHeader); id != "evt-shared" {
			t.Fatalf("%s endpoint event id = %q, want evt-shared", name, id)
		}
		if attempt := headerAttempt(t, req.headers); attempt != 1 {
			t.Fatalf("%s endpoint attempt = %d, want 1", name, attempt)
		}
	}
}

// An empty key must keep signatures absent; metadata headers are still sent.
func TestProduceSignedWithEmptyKeyIsUnsigned(t *testing.T) {
	server, got := newCaptureServer(t, nil)

	p := newTestProducer(t, "")
	_ = p.ProduceSigned("inst.message", []byte(`{}`), server.URL, "i1", nil)
	req := nextRequest(t, got)

	if req.headers.Get(webhooksign.SignatureHeader) != "" {
		t.Fatal("unsigned producer sent the legacy signature header")
	}
	if req.headers.Get(webhooksign.EventSignatureHeader) != "" {
		t.Fatal("unsigned producer sent the event signature header")
	}
	if req.headers.Get(webhooksign.EventIDHeader) == "" {
		t.Fatal("unsigned producer omitted the event id header")
	}
	if headerTimestamp(t, req.headers) == 0 {
		t.Fatal("unsigned producer omitted the timestamp header")
	}
	if headerAttempt(t, req.headers) != 1 {
		t.Fatal("unsigned producer omitted the attempt header")
	}
}

// The producer must satisfy the interface the whatsmeow service type-asserts.
func TestProducerImplementsSignedProducer(t *testing.T) {
	producer := NewWebhookProducer("", nil)
	if _, ok := producer.(producer_interfaces.SignedProducer); !ok {
		t.Fatal("webhookProducer does not implement producer_interfaces.SignedProducer")
	}
	if _, ok := producer.(producer_interfaces.EventProducer); !ok {
		t.Fatal("webhookProducer does not implement producer_interfaces.EventProducer")
	}
}

// A queue name without a dot used to be dropped before any HTTP call, which
// silently discarded every "sendstatus" event.
func TestDeliversEvenWhenQueueNameHasNoDot(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	_ = p.Produce("sendstatus", []byte(`{"event":"SendStatus"}`), server.URL, "i1")

	waitFor(t, func() bool { return atomic.LoadInt64(&hits) == 1 }, "bare queue name was dropped")
}

// 4xx means the endpoint understood and refused; retrying only hammers it.
func TestDoesNotRetryClientErrors(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	_ = p.Produce("inst.message", []byte(`{}`), server.URL, "i1")

	waitFor(t, func() bool { return atomic.LoadInt64(&hits) >= 1 }, "endpoint was never called")
	time.Sleep(50 * time.Millisecond) // long enough for retries to have happened

	if got := atomic.LoadInt64(&hits); got != 1 {
		t.Errorf("called %d times, want exactly 1 (4xx must not be retried)", got)
	}
}

func TestRetriesServerErrorsThenSucceeds(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt64(&hits, 1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	_ = p.Produce("inst.message", []byte(`{}`), server.URL, "i1")

	waitFor(t, func() bool { return atomic.LoadInt64(&hits) == 3 }, "5xx was not retried to success")
}

// 429 is the one 4xx that does resolve on its own.
func TestRetriesTooManyRequests(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt64(&hits, 1) < 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	_ = p.Produce("inst.message", []byte(`{}`), server.URL, "i1")

	waitFor(t, func() bool { return atomic.LoadInt64(&hits) == 2 }, "429 was not retried")
}

func TestStopsAfterMaxAttempts(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	_ = p.Produce("inst.message", []byte(`{}`), server.URL, "i1")

	waitFor(t, func() bool { return atomic.LoadInt64(&hits) == 3 }, "did not reach the attempt limit")
	time.Sleep(50 * time.Millisecond)

	if got := atomic.LoadInt64(&hits); got != 3 {
		t.Errorf("called %d times, want exactly maxAttempts (3)", got)
	}
}

// The global webhook and the instance webhook are both delivered, but the same
// URL configured in both places must not receive the event twice.
func TestGlobalAndInstanceWebhooksAreDeduplicated(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, server.URL)
	_ = p.Produce("inst.message", []byte(`{}`), server.URL, "i1")

	waitFor(t, func() bool { return atomic.LoadInt64(&hits) >= 1 }, "webhook was never delivered")
	time.Sleep(50 * time.Millisecond)

	if got := atomic.LoadInt64(&hits); got != 1 {
		t.Errorf("delivered %d times, want 1 (same URL must not be sent twice)", got)
	}
}

func TestGlobalAndInstanceWebhooksBothReceiveWhenDistinct(t *testing.T) {
	var globalHits, instanceHits int64

	globalServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&globalHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer globalServer.Close()

	instanceServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&instanceHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer instanceServer.Close()

	p := newTestProducer(t, globalServer.URL)
	_ = p.Produce("inst.message", []byte(`{}`), instanceServer.URL, "i1")

	waitFor(t, func() bool {
		return atomic.LoadInt64(&globalHits) == 1 && atomic.LoadInt64(&instanceHits) == 1
	}, "both webhooks should have received the event")
}

// A hung endpoint must not pin the delivery goroutine forever. Without a client
// timeout this test would run until the test binary's own deadline.
func TestSlowEndpointTimesOutInsteadOfHanging(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)

	p := newTestProducer(t, "")
	p.maxAttempts = 1
	p.client.Timeout = 50 * time.Millisecond

	done := make(chan struct{})
	go func() {
		p.sendWebhookWithRetry(server.URL, []byte(`{}`), "i1", nil, "evt-timeout")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("delivery hung past the client timeout")
	}
}

// An unreachable host is a network failure, which is retryable.
func TestUnreachableHostIsRetried(t *testing.T) {
	p := newTestProducer(t, "")
	p.maxAttempts = 2

	done := make(chan struct{})
	go func() {
		// Port 0 is never listening, so every attempt fails fast.
		p.sendWebhookWithRetry("http://127.0.0.1:0/hook", []byte(`{}`), "i1", nil, "evt-unreachable")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("retry loop did not finish")
	}
}

func TestInFlightBudgetIsReleased(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	for i := 0; i < endpointQueueSize; i++ {
		_ = p.Produce("inst.message", []byte(`{}`), server.URL, "i1")
	}

	waitFor(t, func() bool { return p.QueueDepth() == 0 }, "in-flight deliveries were not released")
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.endpoints) != 0 {
		t.Fatalf("idle endpoints were not released: %d", len(p.endpoints))
	}
}

// The multiple-webhook fan-out must still deliver to every instance URL.
func TestFansOutToMultipleInstanceWebhooks(t *testing.T) {
	var a, b int64
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&a, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer serverA.Close()
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&b, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer serverB.Close()

	p := newTestProducer(t, "")
	_ = p.Produce("inst.message", []byte(`{}`), serverA.URL+","+serverB.URL, "i1")

	waitFor(t, func() bool {
		return atomic.LoadInt64(&a) == 1 && atomic.LoadInt64(&b) == 1
	}, "both instance webhooks should have received the event")
}

// fakeProducer captures dead-letter publications.
type fakeProducer struct {
	mu       sync.Mutex
	queues   []string
	payloads [][]byte
}

func (f *fakeProducer) Produce(queueName string, payload []byte, _ string, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queues = append(f.queues, queueName)
	f.payloads = append(f.payloads, append([]byte(nil), payload...))
	return nil
}

func (f *fakeProducer) CreateGlobalQueues() error { return nil }

func (f *fakeProducer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queues)
}

func (f *fakeProducer) last() (string, []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queues) == 0 {
		return "", nil
	}
	return f.queues[len(f.queues)-1], f.payloads[len(f.payloads)-1]
}

var _ producer_interfaces.Producer = (*fakeProducer)(nil)

// A webhook that exhausts its retries must be published to the dead-letter
// queue with enough context to inspect or replay it, including the event id,
// final attempt and timestamp needed to reproduce the signed contract.
func TestExhaustedWebhookGoesToDeadLetter(t *testing.T) {
	server, got := newCaptureServer(t, func(int) int { return http.StatusInternalServerError })

	fake := &fakeProducer{}
	p := newTestProducer(t, "")
	p.maxAttempts = 2
	p.deadLetter = fake
	p.errorQueue = "webhook_errors"
	p.now = func() time.Time { return time.Unix(1760000500, 0) }

	_ = p.Produce("inst.message", []byte(`{"event":"Message","data":{"id":"abc"}}`), server.URL, "i1")

	waitFor(t, func() bool { return fake.count() == 1 }, "exhausted webhook was not dead-lettered")

	req1 := nextRequest(t, got)
	req2 := nextRequest(t, got)
	eventID := req2.headers.Get(webhooksign.EventIDHeader)
	if eventID == "" || req1.headers.Get(webhooksign.EventIDHeader) != eventID {
		t.Fatalf("retries did not share event id: %q vs %q", req1.headers.Get(webhooksign.EventIDHeader), eventID)
	}
	if headerAttempt(t, req2.headers) != 2 {
		t.Fatalf("last attempt = %d, want 2", headerAttempt(t, req2.headers))
	}

	queue, payload := fake.last()
	if queue != "webhook_errors" {
		t.Fatalf("dead-letter queue = %q, want webhook_errors", queue)
	}

	var envelope map[string]any
	if err := json.Unmarshal(payload, &envelope); err != nil {
		t.Fatalf("dead-letter payload is not JSON: %v", err)
	}
	if envelope["url"] != server.URL {
		t.Fatalf("envelope url = %v, want %s", envelope["url"], server.URL)
	}
	if envelope["userID"] != "i1" {
		t.Fatalf("envelope userID = %v, want i1", envelope["userID"])
	}
	if _, ok := envelope["payload"].(map[string]any); !ok {
		t.Fatalf("envelope payload should preserve the original JSON object, got %T", envelope["payload"])
	}
	if envelope["error"] == "" || envelope["error"] == nil {
		t.Fatal("envelope should carry the failure reason")
	}
	if envelope["eventId"] != eventID {
		t.Fatalf("envelope eventId = %v, want %q", envelope["eventId"], eventID)
	}
	if gotAttempt, _ := envelope["attempt"].(float64); int(gotAttempt) != 2 {
		t.Fatalf("envelope attempt = %v, want 2", envelope["attempt"])
	}
	if gotTs, _ := envelope["timestamp"].(float64); int64(gotTs) != 1760000500 {
		t.Fatalf("envelope timestamp = %v, want 1760000500", envelope["timestamp"])
	}
}

// A non-retryable (4xx) response is permanent too, so it must be dead-lettered.
func TestRejectedWebhookGoesToDeadLetter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	fake := &fakeProducer{}
	p := newTestProducer(t, "")
	p.deadLetter = fake
	p.errorQueue = "webhook_errors"

	_ = p.Produce("inst.message", []byte(`{"event":"Message"}`), server.URL, "i1")

	waitFor(t, func() bool { return fake.count() == 1 }, "rejected webhook was not dead-lettered")
	if q, _ := fake.last(); q != "webhook_errors" {
		t.Fatalf("dead-letter queue = %q", q)
	}
}

// With no dead-letter configured, failures must not try to publish anywhere.
func TestNoDeadLetterConfiguredIsNotAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	p.maxAttempts = 1
	// no deadLetter/errorQueue set
	_ = p.Produce("inst.message", []byte(`{}`), server.URL, "i1")
	// Reaching here without a panic is the assertion.
}

// One tenant's dead endpoint must not cost another tenant any events. The shared
// budget this replaces delivered 0 of 100 here.
func TestDeadEndpointDoesNotStarveOtherEndpoints(t *testing.T) {
	var healthyHits atomic.Int64
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		healthyHits.Add(1)
	}))
	defer healthy.Close()

	release := make(chan struct{})
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer dead.Close()
	defer close(release)

	p := newTestProducer(t, "")
	for i := 0; i < endpointQueueSize; i++ {
		p.deliver(dead.URL, []byte(`{}`), "i1", nil)
	}
	for i := 0; i < 100; i++ {
		p.deliver(healthy.URL, []byte(`{}`), "i1", nil)
	}

	waitFor(t, func() bool { return healthyHits.Load() == 100 }, "healthy endpoint was starved")
}

type recordingDeadLetter struct {
	mu     sync.Mutex
	bodies [][]byte
}

func (r *recordingDeadLetter) Produce(_ string, payload []byte, _ string, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bodies = append(r.bodies, payload)
	return nil
}
func (r *recordingDeadLetter) CreateGlobalQueues() error { return nil }

// A full backlog is bounded, and what it refuses reaches the dead-letter queue
// instead of disappearing.
func TestFullBacklogGoesToDeadLetterQueue(t *testing.T) {
	release := make(chan struct{})
	stuck := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer stuck.Close()
	defer close(release)

	p := newTestProducer(t, "")
	dlq := &recordingDeadLetter{}
	p.deadLetter, p.errorQueue = dlq, "errors"

	const overflow = 5
	total := endpointConcurrency + endpointQueueSize + overflow
	for i := 0; i < total; i++ {
		p.deliver(stuck.URL, []byte(`{}`), "i1", nil)
		// Let the workers take their first deliveries so capacity is exact.
		if i == endpointConcurrency-1 {
			waitFor(t, func() bool {
				p.mu.Lock()
				defer p.mu.Unlock()
				return len(p.endpoints[stuck.URL].backlog) == 0
			}, "workers did not start")
		}
	}

	dlq.mu.Lock()
	defer dlq.mu.Unlock()
	if len(dlq.bodies) != overflow {
		t.Fatalf("dead-lettered %d, want %d", len(dlq.bodies), overflow)
	}
	if !bytes.Contains(dlq.bodies[0], []byte(errQueueFull.Error())) {
		t.Fatalf("dead letter lacks the reason: %s", dlq.bodies[0])
	}
}

// The backlog is also bounded in bytes, because an event can carry media.
func TestBacklogIsBoundedInBytes(t *testing.T) {
	release := make(chan struct{})
	stuck := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer stuck.Close()
	defer close(release)

	p := newTestProducer(t, "")
	payload := make([]byte, maxEndpointQueueBytes/2+1)

	p.mu.Lock()
	p.endpoints[stuck.URL] = &endpoint{workers: endpointConcurrency} // no worker drains it
	p.mu.Unlock()

	d := delivery{url: stuck.URL, payload: payload, userID: "i1"}
	if !p.enqueue(d) {
		t.Fatal("a lone oversized event must be accepted")
	}
	if p.enqueue(d) {
		t.Fatal("a second event over the byte budget must be refused")
	}

	p.mu.Lock()
	delete(p.endpoints, stuck.URL)
	p.mu.Unlock()
	p.pending.Store(0)
}

func TestDrainFlushesAcceptedDeliveries(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Millisecond)
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	for range 5 {
		if err := p.Produce("inst.message", []byte(`{"event":"Message"}`), server.URL, "i1"); err != nil {
			t.Fatalf("Produce: %v", err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := p.Drain(ctx); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if got := atomic.LoadInt64(&hits); got != 5 {
		t.Fatalf("delivered %d, want 5", got)
	}
}

func TestDrainRefusesNewDeliveries(t *testing.T) {
	var hits int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := newTestProducer(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := p.Drain(ctx); err != nil {
		t.Fatalf("Drain: %v", err)
	}

	if err := p.Produce("inst.message", []byte(`{"event":"Message"}`), server.URL, "i1"); err != nil {
		t.Fatalf("Produce after drain: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := atomic.LoadInt64(&hits); got != 0 {
		t.Fatalf("delivered %d after drain, want 0", got)
	}
}
