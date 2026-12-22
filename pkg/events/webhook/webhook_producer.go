package webhook_producer

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	producer_interfaces "github.com/wamux-dev/wamux/pkg/events/interfaces"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
	"github.com/wamux-dev/wamux/pkg/safego"
	"github.com/wamux-dev/wamux/pkg/ssrf"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

const (
	// deliveryTimeout bounds one attempt end to end. Without it a webhook
	// endpoint that accepts the connection and never answers pins a goroutine
	// forever, and the retry below never gets to run.
	deliveryTimeout = 30 * time.Second

	// maxDeliveryAttempts counts the first try plus retries.
	maxDeliveryAttempts = 5

	// retryBaseDelay is doubled each attempt up to retryMaxDelay, so a briefly
	// unavailable endpoint is retried quickly while a long outage backs off.
	retryBaseDelay = 2 * time.Second
	retryMaxDelay  = 60 * time.Second

	// maxResponseBytes caps what is read back. The body is only logged, so a
	// misbehaving endpoint must not be able to stream unbounded data into memory.
	maxResponseBytes = 8 * 1024

	// Delivery capacity is budgeted per endpoint, never shared. A dead endpoint
	// retries for minutes, so a shared budget meant one tenant's outage dropped
	// every other tenant's events.
	//
	// endpointConcurrency bounds goroutines and sockets per URL.
	endpointConcurrency = 8

	// endpointQueueSize and maxEndpointQueueBytes bound the backlog per URL.
	// The byte budget bounds RAM-held payloads: spooled deliveries already
	// live on disk, so they count only toward the count cap (their logical
	// size is still tracked separately for observability/disk accounting).
	endpointQueueSize     = 256
	maxEndpointQueueBytes = 64 << 20
)

// errQueueFull is the dead-letter reason for an event that never got a delivery
// attempt because its endpoint's backlog was full.
var errQueueFull = errors.New("webhook endpoint backlog is full")

// errShuttingDown is the dead-letter reason for an event produced after Drain
// started: the process is stopping, so it is not going to be delivered now.
var errShuttingDown = errors.New("webhook producer is shutting down")

// delivery is one event bound for one URL. eventID is generated once for the
// logical event and kept identical across every endpoint and retry.
type delivery struct {
	url     string
	payload []byte
	// spool, when non-nil, replaces payload with a seekable temp file holding
	// the JSON body (streamed base64 media). The delivery releases one spool
	// reference after its final attempt; the last reference deletes the file.
	spool   *spoolPayload
	userID  string
	hmacKey []byte
	eventID string
	// enqueuedAt stamps queue entry for backlog-age observability. Zero for
	// deliveries that bypass the backlog (direct retry calls in tests).
	enqueuedAt time.Time
	// Durable backend fields. A durable metadata delivery has only the row id
	// and URL/identity; payload/spool/hmac key are loaded from SQLite by the
	// worker per delivery (and remain in RAM at most while one attempt runs).
	durableStore *SQLiteBacklog
	dbID         int64
	attempts     int64
	notBefore    time.Time
}

// ramBytes is the in-memory cost of this delivery while queued. Spooled
// payloads live on disk, so they contribute nothing to the RAM byte budget;
// they are bounded by the count cap instead.
func (d delivery) ramBytes() int {
	if d.spool != nil {
		return 0
	}
	return len(d.payload)
}

// spoolBytes is the on-disk logical size of a spooled payload (0 for
// in-memory deliveries), tracked for backlog observability.
func (d delivery) spoolBytes() int64 {
	if d.spool == nil {
		return 0
	}
	return d.spool.size
}

func (d delivery) releaseSpool() {
	if d.spool != nil {
		d.spool.release()
	}
}

// spoolPayload is a shared spool file delivered to one or more endpoints.
// remaining counts endpoint deliveries still owning it.
type spoolPayload struct {
	path      string
	size      int64
	remaining atomic.Int64
	// detached marks a file-backed payload owned by the durable store rather
	// than a per-producer reference count; releasing it must not remove the file.
	detached bool
}

func (s *spoolPayload) release() {
	if s == nil || s.detached {
		return
	}
	if s.remaining.Add(-1) == 0 {
		_ = os.Remove(s.path)
	}
}

// deadLetterMetadata is the event attempt context stored alongside a failed
// delivery so an operator/replay can keep the same event identity and continue
// the attempt sequence.
type deadLetterMetadata struct {
	eventID   string
	attempt   int
	timestamp int64
}

// endpoint is one URL's backlog and running workers, guarded by webhookProducer.mu.
// It only exists while it has work.
type endpoint struct {
	backlog []delivery
	// backlogBytes counts RAM-held payload bytes queued (the budgeted
	// resource); backlogSpoolBytes counts spooled payloads' logical size.
	backlogBytes      int
	backlogSpoolBytes int64
	workers           int
}

type webhookProducer struct {
	url           string
	client        *http.Client
	guard         *ssrf.Guard
	loggerWrapper *logger_wrapper.LoggerManager

	mu        sync.Mutex
	endpoints map[string]*endpoint
	// pending counts deliveries queued or being attempted, for QueueDepth.
	pending atomic.Int64
	// closing makes Drain stop new work. Deliveries accepted after it are sent
	// to the dead-letter queue instead of growing the backlog during shutdown.
	closing atomic.Bool

	// Retry knobs, defaulted from the constants above. They are fields rather
	// than plain constants so tests can shrink the waits instead of sleeping
	// through a real backoff.
	maxAttempts int
	baseDelay   time.Duration
	maxDelay    time.Duration

	// now supplies the Unix timestamp of each delivery attempt. Tests override
	// it to assert timestamps change across retries without sleeping a second.
	now func() time.Time

	// deadLetter, when set, receives webhooks that failed permanently (all
	// attempts exhausted, or a non-retryable response) so an operator can
	// inspect/replay them. errorQueue is the destination queue name.
	deadLetter producer_interfaces.Producer
	errorQueue string

	// observer receives deliver/DLQ outcomes for metrics. Optional.
	observer producer_interfaces.Observer

	// backlog, when set, persists every accepted delivery in SQLite before it
	// enters the in-memory work queue so pending work survives restarts/crashes.
	backlog *SQLiteBacklog
}

// SetObserver wires the metrics observer after construction.
func (p *webhookProducer) SetObserver(o producer_interfaces.Observer) {
	p.observer = o
}

// Option configures a webhookProducer.
type Option func(*webhookProducer)

// WithGuard overrides the SSRF guard. The default is ssrf.Integrations(), which
// blocks private destinations unless INTEGRATIONS_ALLOW_PRIVATE=true. Tests use
// this to reach an httptest server on loopback.
func WithGuard(g *ssrf.Guard) Option {
	return func(p *webhookProducer) {
		if g != nil {
			p.guard = g
		}
	}
}

// WithDeadLetterQueue routes permanently failed deliveries to publisher under
// queueName. It is normally wired only when RabbitMQ is configured.
func WithDeadLetterQueue(publisher producer_interfaces.Producer, queueName string) Option {
	return func(p *webhookProducer) {
		p.deadLetter = publisher
		p.errorQueue = queueName
	}
}

// WithSQLiteBacklog enables the durable SQLite backlog: accepted deliveries are
// committed to disk before entering the work queue and pending rows are
// replayed on construction.
func WithSQLiteBacklog(store *SQLiteBacklog) Option {
	return func(p *webhookProducer) {
		p.backlog = store
	}
}

func NewWebhookProducer(
	url string,
	loggerWrapper *logger_wrapper.LoggerManager,
	opts ...Option,
) producer_interfaces.Producer {
	guard := ssrf.Integrations()
	p := &webhookProducer{
		url:           url,
		guard:         guard,
		endpoints:     make(map[string]*endpoint),
		loggerWrapper: loggerWrapper,
		maxAttempts:   maxDeliveryAttempts,
		baseDelay:     retryBaseDelay,
		maxDelay:      retryMaxDelay,
		now:           time.Now,
	}
	// Apply the guard option before building the client.
	for _, opt := range opts {
		opt(p)
	}
	transport := p.guard.Transport()
	// Webhooks are usually a handful of endpoints receiving many events, so keep
	// connections warm instead of paying a TLS handshake per delivery.
	transport.MaxIdleConnsPerHost = 16
	p.client = &http.Client{Transport: transport, Timeout: deliveryTimeout}
	if p.backlog != nil {
		p.restoreBacklog()
	}
	return p
}

// restoreBacklog rebuilds the endpoint work queues from durable rows left by a
// previous process. Only metadata is read here; payloads are loaded by workers
// when they deliver, so startup heap stays bounded even with a large backlog.
func (p *webhookProducer) restoreBacklog() {
	pending, err := p.backlog.ListPending()
	if err != nil {
		p.loggerWrapper.GetLogger("").LogError("[webhook] failed to load durable backlog: %v", err)
		return
	}
	for _, m := range pending {
		d := delivery{
			url:          m.Endpoint,
			userID:       m.UserID,
			eventID:      m.EventID,
			durableStore: p.backlog,
			dbID:         m.ID,
			attempts:     m.Attempts,
			enqueuedAt:   time.UnixMilli(m.EnqueuedAt),
		}
		if m.NextAttemptAt > 0 {
			d.notBefore = time.UnixMilli(m.NextAttemptAt)
		}
		if !p.enqueue(d) {
			p.loggerWrapper.GetLogger(m.UserID).LogWarn("[webhook] durable row %d ignored during restore (shutting down)", m.ID)
		}
	}
	if len(pending) > 0 {
		p.loggerWrapper.GetLogger("").LogInfo("[webhook] restored %d durable backlog delivery(ies)", len(pending))
	}
}

// Produce fans one event out to the global webhook and the instance's own.
//
// Delivery is asynchronous, so a nil return means "accepted for delivery", not
// "delivered" — the outcome is reported through the logs.
func (p *webhookProducer) Produce(
	queueName string,
	payload []byte,
	webhookUrl string,
	userID string,
) error {
	return p.produce(queueName, payload, webhookUrl, userID, nil, "")
}

// ProduceSigned is Produce plus an HMAC-SHA256 signature over the exact bytes
// that are sent, so a consumer can authenticate the body. An empty key falls
// back to the unsigned behaviour of Produce.
func (p *webhookProducer) ProduceSigned(
	queueName string,
	payload []byte,
	webhookUrl string,
	userID string,
	hmacKey []byte,
) error {
	return p.produce(queueName, payload, webhookUrl, userID, hmacKey, "")
}

// ProduceSignedEvent is ProduceSigned with an explicit logical event id shared
// by every endpoint and retry of this event. An empty eventID asks the producer
// to create one.
func (p *webhookProducer) ProduceSignedEvent(
	queueName string,
	payload []byte,
	webhookUrl string,
	userID string,
	hmacKey []byte,
	eventID string,
) error {
	return p.produce(queueName, payload, webhookUrl, userID, hmacKey, eventID)
}

func (p *webhookProducer) produce(
	queueName string,
	payload []byte,
	webhookUrl string,
	userID string,
	hmacKey []byte,
	eventID string,
) error {
	// One logical event gets one id, shared by the global URL and every
	// instance URL below. Retries inside the worker keep this same id.
	eventID = p.ensureEventID(eventID, payload)
	// The queue name is meaningless for HTTP delivery: it names an AMQP queue,
	// and the webhook body already carries the event. It used to be parsed here
	// and anything without a dot was dropped, which silently discarded events
	// posted under a bare name such as "sendstatus".
	if p.backlog != nil {
		return p.produceDurable(payload, webhookUrl, userID, hmacKey, eventID)
	}

	if p.url != "" {
		p.deliverEvent(p.url, payload, userID, hmacKey, eventID)
	}

	// Multiple webhooks per instance. The instance's Webhook field may contain
	// several URLs (newline/comma/semicolon separated, or a JSON array); the same
	// payload is delivered to each. Fully backwards compatible with one URL.
	// A URL equal to the global webhook is skipped: it already got the event.
	for _, url := range splitWebhookURLs(webhookUrl) {
		if url == p.url {
			continue
		}
		p.deliverEvent(url, payload, userID, hmacKey, eventID)
	}

	return nil
}

// produceDurable persists one row per endpoint before queueing its lightweight
// metadata. Large []byte payloads are spilled once to a temp file shared by the
// endpoint rows, so neither SQLite nor the heap holds the body for the whole
// retry window.
func (p *webhookProducer) produceDurable(payload []byte, webhookUrl, userID string, hmacKey []byte, eventID string) error {
	urls := make([]string, 0, 2)
	if p.url != "" {
		urls = append(urls, p.url)
	}
	for _, url := range splitWebhookURLs(webhookUrl) {
		if url == p.url {
			continue
		}
		urls = append(urls, url)
	}
	if len(urls) == 0 {
		return nil
	}

	var spoolPath string
	var spoolSize int64
	if len(payload) > durableInlinePayloadLimit {
		f, err := localmedia.CreateTempPattern("wamux-webhook-*.json")
		if err != nil {
			p.loggerWrapper.GetLogger(userID).LogError("[%s] webhook durable backlog: could not create payload spool: %v", userID, err)
			return err
		}
		spoolPath = f.Name()
		if _, err := f.Write(payload); err != nil {
			_ = f.Close()
			_ = os.Remove(spoolPath)
			p.loggerWrapper.GetLogger(userID).LogError("[%s] webhook durable backlog: could not write payload spool: %v", userID, err)
			return err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(spoolPath)
			p.loggerWrapper.GetLogger(userID).LogError("[%s] webhook durable backlog: could not close payload spool: %v", userID, err)
			return err
		}
		spoolSize = int64(len(payload))
	}

	accepted := 0
	for _, url := range urls {
		if p.deliverDurable(url, payload, spoolPath, spoolSize, userID, hmacKey, eventID) {
			accepted++
		}
	}
	if spoolPath != "" && accepted == 0 {
		_ = os.Remove(spoolPath)
	}
	return nil
}

// deliverDurable persists one endpoint delivery and queues its metadata.
// It returns true when a durable row was accepted.
func (p *webhookProducer) deliverDurable(url string, payload []byte, spoolPath string, spoolSize int64, userID string, hmacKey []byte, eventID string) bool {
	logger := p.loggerWrapper.GetLogger(userID)
	deadLetterBody := func() []byte {
		if spoolPath != "" {
			body, err := os.ReadFile(spoolPath)
			if err != nil {
				logger.LogError("[%s] failed to read spooled webhook payload for dead-letter - url: %s: %v", userID, url, err)
				return nil
			}
			return body
		}
		return payload
	}
	if p.closing.Load() {
		logger.LogWarn("[%s] webhook produced during shutdown - url: %s", userID, url)
		p.publishDeadLetter(url, deadLetterBody(), userID, 0, nil, errShuttingDown, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
		return false
	}
	var inline []byte
	if spoolPath == "" {
		inline = payload
	}
	now := p.now()
	id, err := p.backlog.Enqueue(backlogRow{
		Endpoint:   url,
		EventID:    eventID,
		UserID:     userID,
		Payload:    inline,
		SpoolPath:  spoolPath,
		SpoolSize:  spoolSize,
		HMACKey:    hmacKey,
		EnqueuedAt: now.UnixMilli(),
	})
	if err != nil {
		logger.LogError("[%s] webhook durable backlog enqueue failed - url: %s: %v", userID, url, err)
		p.publishDeadLetter(url, deadLetterBody(), userID, 0, nil, err, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
		return false
	}
	d := delivery{
		url:          url,
		userID:       userID,
		eventID:      eventID,
		enqueuedAt:   now,
		durableStore: p.backlog,
		dbID:         id,
	}
	if !p.enqueue(d) {
		// Drain began between the closing pre-check and enqueue. The row is
		// already committed to SQLite; keep it (and its spool file) so
		// restoreBacklog delivers it after the next start instead of losing it.
		// Returning true keeps the shared spool alive for that row.
		logger.LogWarn("[%s] webhook produced during shutdown; left durable row %d for restart - url: %s", userID, id, url)
		return true
	}
	return true
}

// splitWebhookURLs splits an instance's webhook field into one or more URLs.
// Accepts a JSON array (["https://a","https://b"]) or a newline/comma/semicolon
// separated list. Empty entries, duplicates and the "disabled" marker are
// dropped.
func splitWebhookURLs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "disabled" {
		return nil
	}

	var parts []string
	if strings.HasPrefix(raw, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(raw), &arr); err == nil {
			parts = arr
		}
	}
	if parts == nil {
		parts = strings.FieldsFunc(raw, func(r rune) bool {
			return r == '\n' || r == '\r' || r == ',' || r == ';'
		})
	}

	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "disabled" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// deliver queues one delivery on its endpoint with a fresh event id. It exists
// for callers/tests that do not have an event id yet; delivery fan-out uses
// deliverEvent so every endpoint sees the same id.
func (p *webhookProducer) deliver(url string, payload []byte, userID string, hmacKey []byte) {
	p.deliverEvent(url, payload, userID, hmacKey, "")
}

// deliverEvent queues one delivery on its endpoint. It never blocks. An event
// that does not fit means that endpoint is far behind, so it goes to the
// dead-letter queue rather than growing memory or affecting any other endpoint.
func (p *webhookProducer) deliverEvent(url string, payload []byte, userID string, hmacKey []byte, eventID string) {
	eventID = p.ensureEventID(eventID, payload)
	if p.closing.Load() {
		p.loggerWrapper.GetLogger(userID).LogWarn(
			"[%s] webhook produced during shutdown - url: %s", userID, url,
		)
		p.publishDeadLetter(url, payload, userID, 0, nil, errShuttingDown, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
		return
	}
	if p.enqueue(delivery{url: url, payload: payload, userID: userID, hmacKey: hmacKey, eventID: eventID, enqueuedAt: time.Now()}) {
		return
	}
	// Closing can begin between the check above and enqueue; report it as a
	// shutdown drop rather than a full backlog.
	if p.closing.Load() {
		p.publishDeadLetter(url, payload, userID, 0, nil, errShuttingDown, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
		return
	}

	p.loggerWrapper.GetLogger(userID).LogError(
		"[%s] webhook dropped, endpoint backlog is full - url: %s", userID, url,
	)
	p.publishDeadLetter(url, payload, userID, 0, nil, errQueueFull, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
}

// ensureEventID returns eventID unchanged when supplied (trimmed), or creates a
// fresh UUID for a new logical event. The fallback only runs if the OS random
// source fails: it derives a deterministic ID from the payload and second so a
// delivery still never regenerates its id per attempt.
func (p *webhookProducer) ensureEventID(eventID string, payload []byte) string {
	if eventID = strings.TrimSpace(eventID); eventID != "" {
		return eventID
	}
	if id, err := webhooksign.NewEventID(); err == nil && id != "" {
		return id
	}
	sum := sha256.Sum256(append([]byte(strconv.FormatInt(p.nowUnix(), 10)+":"), payload...))
	return hex.EncodeToString(sum[:16])
}

func (p *webhookProducer) nowUnix() int64 {
	if p.now != nil {
		return p.now().Unix()
	}
	return time.Now().Unix()
}

// Drain stops accepting new deliveries and waits for the accepted backlog to
// finish. It returns ctx.Err() when the deadline wins; the remaining deliveries
// stay in memory and die with the process, which is still better than delaying
// shutdown indefinitely on a dead endpoint.
func (p *webhookProducer) Drain(ctx context.Context) error {
	// Set closing under the enqueue lock so an in-flight enqueue either lands
	// before this (and is counted in pending) or sees closing and refuses.
	p.mu.Lock()
	p.closing.Store(true)
	p.mu.Unlock()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	var retErr error
	for {
		if p.pending.Load() == 0 {
			break
		}
		select {
		case <-ctx.Done():
			retErr = ctx.Err()
			goto done
		case <-ticker.C:
		}
	}
done:
	if p.backlog != nil {
		if cerr := p.backlog.Close(); cerr != nil && p.loggerWrapper != nil {
			p.loggerWrapper.GetLogger("").LogError("[webhook] failed to close durable backlog: %v", cerr)
		}
	}
	return retErr
}

// enqueue adds d to its endpoint's backlog, starting a worker if the endpoint has
// capacity. It reports false when the backlog is full.
func (p *webhookProducer) enqueue(d delivery) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Checked under the same lock Drain uses to establish the final backlog:
	// an event cannot slip in after Drain has observed pending == 0.
	if p.closing.Load() {
		return false
	}

	ep, ok := p.endpoints[d.url]
	if !ok {
		ep = &endpoint{}
		p.endpoints[d.url] = ep
	}

	if d.durableStore == nil {
		// A lone oversized event is still accepted: the byte budget exists to stop a
		// backlog building up, not to make a large event undeliverable. Spooled
		// deliveries cost no RAM while queued, so they skip the byte budget and
		// are bounded by the count cap alone.
		overBudget := ep.backlogBytes > 0 && ep.backlogBytes+d.ramBytes() > maxEndpointQueueBytes
		if len(ep.backlog) >= endpointQueueSize || overBudget {
			return false
		}
		ep.backlogBytes += d.ramBytes()
		ep.backlogSpoolBytes += d.spoolBytes()
	}
	// Durable deliveries hold only metadata in RAM; the global row/byte quota
	// is enforced by the SQLite backlog on insert, so the in-memory count/byte
	// caps do not apply to them.
	ep.backlog = append(ep.backlog, d)
	p.pending.Add(1)

	if ep.workers < endpointConcurrency {
		ep.workers++
		safego.Go("webhook-drain", func() { p.drain(d.url, ep) })
	}
	return true
}

// drain delivers from one endpoint's backlog until it is empty. Retries run here,
// so a failing endpoint only ever occupies its own workers.
func (p *webhookProducer) drain(url string, ep *endpoint) {
	for {
		d, ok := p.next(url, ep)
		if !ok {
			return
		}
		if d.durableStore != nil {
			loaded, err := p.loadDurableDelivery(d)
			if err != nil {
				p.loggerWrapper.GetLogger(d.userID).LogError("[%s] webhook durable row %d could not be loaded: %v", d.userID, d.dbID, err)
				p.pending.Add(-1)
				continue
			}
			d = loaded
			if wait := time.Until(d.notBefore); wait > 0 {
				time.Sleep(wait)
			}
		}
		p.sendDeliveryWithRetry(d)
		p.pending.Add(-1)
	}
}

// loadDurableDelivery reads the full row (payload/spool/HMAC key) for a queued
// metadata delivery right before it is attempted.
func (p *webhookProducer) loadDurableDelivery(d delivery) (delivery, error) {
	row, err := d.durableStore.Load(d.dbID)
	if err != nil {
		return d, err
	}
	d.url = row.Endpoint
	d.eventID = row.EventID
	d.userID = row.UserID
	d.hmacKey = row.HMACKey
	d.attempts = row.Attempts
	d.enqueuedAt = time.UnixMilli(row.EnqueuedAt)
	d.notBefore = time.Time{}
	if row.NextAttemptAt > 0 {
		d.notBefore = time.UnixMilli(row.NextAttemptAt)
	}
	d.payload = row.Payload
	if row.SpoolPath != "" {
		d.spool = &spoolPayload{path: row.SpoolPath, size: row.SpoolSize, detached: true}
	} else {
		d.spool = nil
	}
	return d, nil
}

// next pops the oldest delivery, or retires this worker when there is none.
// Popping and retiring share the lock with enqueue, so a delivery can never be
// left behind by a worker that has just decided to exit.
func (p *webhookProducer) next(url string, ep *endpoint) (delivery, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(ep.backlog) == 0 {
		ep.workers--
		if ep.workers == 0 {
			delete(p.endpoints, url)
		}
		return delivery{}, false
	}

	d := ep.backlog[0]
	ep.backlog[0] = delivery{} // release the payload
	ep.backlog = ep.backlog[1:]
	ep.backlogBytes -= d.ramBytes()
	ep.backlogSpoolBytes -= d.spoolBytes()
	return d, true
}

func (p *webhookProducer) sendWebhookWithRetry(url string, body []byte, userID string, hmacKey []byte, eventID string) {
	p.sendDeliveryWithRetry(delivery{url: url, payload: body, userID: userID, hmacKey: hmacKey, eventID: eventID})
}

// sendDeliveryWithRetry runs one delivery to completion (success, permanent
// refusal or retries exhausted). File-backed deliveries stream from the spool
// file on every attempt and release their spool reference on return.
func (p *webhookProducer) retryDelayFor(attempt int) time.Duration {
	delay := p.baseDelay
	for i := 1; i < attempt; i++ {
		if delay >= p.maxDelay {
			return p.maxDelay
		}
		delay *= 2
	}
	if delay > p.maxDelay {
		delay = p.maxDelay
	}
	return delay
}

// finishDurable removes the durable row after a terminal delivery outcome.
func (p *webhookProducer) finishDurable(d *delivery) {
	if d.durableStore == nil {
		return
	}
	if err := d.durableStore.Delete(d.dbID); err != nil {
		p.loggerWrapper.GetLogger(d.userID).LogError("[%s] webhook durable row %d could not be removed: %v", d.userID, d.dbID, err)
	}
}

func (p *webhookProducer) sendDeliveryWithRetry(d delivery) {
	defer d.releaseSpool()
	url, userID, hmacKey := d.url, d.userID, d.hmacKey
	logger := p.loggerWrapper.GetLogger(userID)
	startedAt := time.Now()
	if d.spool != nil {
		d.eventID = p.ensureEventIDFile(d.eventID, d.spool)
	} else {
		d.eventID = p.ensureEventID(d.eventID, d.payload)
	}
	eventID := d.eventID
	startAttempt := 1
	if d.durableStore != nil {
		startAttempt = int(d.attempts) + 1
	}
	reportDelivery := func(result string) {
		if p.observer != nil {
			p.observer.ObserveEventDelivery("webhook", result, time.Since(startedAt))
		}
	}
	deadLetterBody := func() []byte {
		if d.spool == nil {
			return d.payload
		}
		body, err := os.ReadFile(d.spool.path)
		if err != nil {
			logger.LogError("[%s] failed to read spooled webhook payload for dead-letter - url: %s: %v", userID, url, err)
			return nil
		}
		return body
	}

	var lastStatus int
	var lastResponse []byte
	var lastErr error
	var lastAttempt int
	var lastTimestamp int64

	if startAttempt > p.maxAttempts {
		logger.LogError("[%s] webhook retries exhausted before attempt %d - url: %s", userID, startAttempt, url)
		reportDelivery("error")
		p.publishDeadLetter(url, deadLetterBody(), userID, lastStatus, lastResponse, errors.New("retries exhausted"), deadLetterMetadata{
			eventID: eventID, attempt: int(d.attempts), timestamp: p.nowUnix(),
		})
		p.finishDurable(&d)
		return
	}

	for attempt := startAttempt; attempt <= p.maxAttempts; attempt++ {
		// The timestamp is resolved per attempt; retries refresh it while the
		// event id stays identical and attempt increments.
		timestamp := p.nowUnix()
		lastAttempt, lastTimestamp = attempt, timestamp
		var statusCode int
		var responseBody []byte
		var retryable bool
		var err error
		if d.spool != nil {
			statusCode, responseBody, retryable, err = p.sendWebhookSpool(url, d.spool.path, d.spool.size, hmacKey, eventID, attempt, timestamp)
		} else {
			statusCode, responseBody, retryable, err = p.sendWebhook(url, d.payload, hmacKey, eventID, attempt, timestamp)
		}
		lastStatus, lastResponse, lastErr = statusCode, responseBody, err
		if err == nil {
			logger.LogInfo(
				"[%s] webhook delivered - url: %s, status: %d, attempt: %d, response: %s",
				userID, url, statusCode, attempt, string(responseBody),
			)
			reportDelivery("ok")
			p.finishDurable(&d)
			return
		}

		// 4xx means the endpoint understood the request and refused it. Retrying
		// cannot change that, and five attempts a minute apart only hammer it.
		if !retryable {
			logger.LogError(
				"[%s] webhook rejected, not retrying - url: %s, status: %d, error: %v, response: %s",
				userID, url, statusCode, err, string(responseBody),
			)
			reportDelivery("error")
			p.publishDeadLetter(url, deadLetterBody(), userID, lastStatus, lastResponse, lastErr, deadLetterMetadata{
				eventID: eventID, attempt: lastAttempt, timestamp: lastTimestamp,
			})
			p.finishDurable(&d)
			return
		}

		if attempt == p.maxAttempts {
			break
		}

		delay := p.retryDelayFor(attempt)
		logger.LogWarn(
			"[%s] webhook failed, retrying in %s - url: %s, attempt: %d/%d, error: %v",
			userID, delay, url, attempt, p.maxAttempts, err,
		)
		if d.durableStore != nil {
			if rerr := d.durableStore.RecordAttempt(d.dbID, int64(attempt), time.Now().Add(delay).UnixMilli(), err.Error()); rerr != nil {
				logger.LogError("[%s] webhook durable row %d attempt could not be recorded: %v", userID, d.dbID, rerr)
			}
			d.attempts = int64(attempt)
		}
		time.Sleep(delay)
	}

	logger.LogError("[%s] webhook failed after %d attempts - url: %s", userID, p.maxAttempts, url)
	reportDelivery("error")
	p.publishDeadLetter(url, deadLetterBody(), userID, lastStatus, lastResponse, lastErr, deadLetterMetadata{
		eventID: eventID, attempt: lastAttempt, timestamp: lastTimestamp,
	})
	p.finishDurable(&d)
}

// ProduceSignedEventFile delivers a payload that lives in a seekable spool file
// (streamed base64 media payload) instead of a byte slice. The producer takes
// ownership of filePath and removes it after the last endpoint attempt (or
// immediately when there is nowhere to deliver).
func (p *webhookProducer) ProduceSignedEventFile(
	queueName string,
	filePath string,
	size int64,
	webhookUrl string,
	userID string,
	hmacKey []byte,
	eventID string,
) error {
	urls := make([]string, 0, 2)
	if p.url != "" {
		urls = append(urls, p.url)
	}
	for _, url := range splitWebhookURLs(webhookUrl) {
		if url == p.url {
			continue
		}
		urls = append(urls, url)
	}
	if len(urls) == 0 {
		_ = os.Remove(filePath)
		return nil
	}
	if p.backlog != nil {
		eventID = p.ensureEventID(eventID, nil)
		accepted := 0
		for _, url := range urls {
			if p.deliverDurable(url, nil, filePath, size, userID, hmacKey, eventID) {
				accepted++
			}
		}
		if accepted == 0 {
			_ = os.Remove(filePath)
		}
		return nil
	}
	spool := &spoolPayload{path: filePath, size: size}
	spool.remaining.Store(int64(len(urls)))
	eventID = p.ensureEventIDFile(eventID, spool)
	for _, url := range urls {
		p.deliverEventFile(url, spool, userID, hmacKey, eventID)
	}
	return nil
}

func (p *webhookProducer) ensureEventIDFile(eventID string, spool *spoolPayload) string {
	if eventID = strings.TrimSpace(eventID); eventID != "" {
		return eventID
	}
	if id, err := webhooksign.NewEventID(); err == nil && id != "" {
		return id
	}
	sum := sha256.Sum256([]byte(strconv.FormatInt(p.nowUnix(), 10) + ":" + spool.path))
	return hex.EncodeToString(sum[:16])
}

func (p *webhookProducer) deliverEventFile(url string, spool *spoolPayload, userID string, hmacKey []byte, eventID string) {
	if p.closing.Load() {
		p.loggerWrapper.GetLogger(userID).LogWarn(
			"[%s] webhook produced during shutdown - url: %s", userID, url,
		)
		p.publishDeadLetterFile(url, spool, userID, 0, nil, errShuttingDown, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
		spool.release()
		return
	}
	if p.enqueue(delivery{url: url, spool: spool, userID: userID, hmacKey: hmacKey, eventID: eventID, enqueuedAt: time.Now()}) {
		return
	}
	if p.closing.Load() {
		p.publishDeadLetterFile(url, spool, userID, 0, nil, errShuttingDown, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
		spool.release()
		return
	}
	p.loggerWrapper.GetLogger(userID).LogError(
		"[%s] webhook dropped, endpoint backlog is full - url: %s", userID, url,
	)
	p.publishDeadLetterFile(url, spool, userID, 0, nil, errQueueFull, deadLetterMetadata{eventID: eventID, timestamp: p.nowUnix()})
	spool.release()
}

func (p *webhookProducer) publishDeadLetterFile(url string, spool *spoolPayload, userID string, statusCode int, responseBody []byte, err error, meta deadLetterMetadata) {
	if p.deadLetter == nil || p.errorQueue == "" {
		return
	}
	body, rerr := os.ReadFile(spool.path)
	if rerr != nil {
		p.loggerWrapper.GetLogger(userID).LogError("[%s] failed to read spooled webhook payload for dead-letter %s: %v", userID, url, rerr)
		return
	}
	p.publishDeadLetter(url, body, userID, statusCode, responseBody, err, meta)
}

// sendWebhookSpool performs one attempt streaming the body from a spool file.
// Signatures are computed over the streamed bytes so the headers match the
// byte-for-byte contract of sendWebhook.
func (p *webhookProducer) sendWebhookSpool(url, path string, size int64, hmacKey []byte, eventID string, attempt int, timestamp int64) (status int, response []byte, retryable bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, false, err
	}
	defer f.Close()

	req, err := http.NewRequest(http.MethodPost, url, f)
	if err != nil {
		return 0, nil, false, err
	}
	req.ContentLength = size
	req.GetBody = func() (io.ReadCloser, error) { return os.Open(path) }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "WaMux-Webhook/1.0")
	req.Header.Set(webhooksign.EventIDHeader, eventID)
	req.Header.Set(webhooksign.TimestampHeader, strconv.FormatInt(timestamp, 10))
	req.Header.Set(webhooksign.AttemptHeader, strconv.Itoa(attempt))
	if len(hmacKey) > 0 {
		macBody := hmac.New(sha256.New, hmacKey)
		macEvent := hmac.New(sha256.New, hmacKey)
		prefix := strconv.FormatInt(timestamp, 10) + "." + eventID + "." + strconv.Itoa(attempt) + "."
		_, _ = macEvent.Write([]byte(prefix))
		if _, herr := io.Copy(io.MultiWriter(macBody, macEvent), io.LimitReader(f, size)); herr != nil {
			return 0, nil, false, herr
		}
		req.Header.Set(webhooksign.SignatureHeader, hex.EncodeToString(macBody.Sum(nil)))
		req.Header.Set(webhooksign.EventSignatureHeader, hex.EncodeToString(macEvent.Sum(nil)))
		if _, serr := f.Seek(0, io.SeekStart); serr != nil {
			return 0, nil, false, serr
		}
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return 0, nil, true, err
	}
	defer resp.Body.Close()

	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if readErr != nil {
		return resp.StatusCode, nil, true, fmt.Errorf("failed to read response: %w", readErr)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp.StatusCode, responseBody, false, nil
	}
	retryable = resp.StatusCode >= 500 ||
		resp.StatusCode == http.StatusRequestTimeout ||
		resp.StatusCode == http.StatusTooManyRequests
	return resp.StatusCode, responseBody, retryable, fmt.Errorf("received non-2xx response: %s", resp.Status)
}

// publishDeadLetter sends a permanently failed delivery to the configured
// dead-letter queue. It is a no-op when no queue is configured, and never
// fails the caller: the webhook has already failed, so a dead-letter failure
// is only logged.
func (p *webhookProducer) publishDeadLetter(url string, body []byte, userID string, statusCode int, responseBody []byte, err error, meta deadLetterMetadata) {
	if p.deadLetter == nil || p.errorQueue == "" {
		return
	}

	payload := json.RawMessage(body)
	if !json.Valid(body) {
		if quoted, qErr := json.Marshal(string(body)); qErr == nil {
			payload = quoted
		}
	}

	errText := ""
	if err != nil {
		errText = err.Error()
	}

	envelope, mErr := json.Marshal(map[string]any{
		"url":         url,
		"userID":      userID,
		"payload":     payload,
		"statusCode":  statusCode,
		"response":    string(responseBody),
		"attemptTime": time.Now().UTC().Format(time.RFC3339),
		"error":       errText,
		// Additive metadata so a replay keeps the event identity and continues
		// the attempt sequence with a fresh timestamp.
		"eventId":   meta.eventID,
		"attempt":   meta.attempt,
		"timestamp": meta.timestamp,
	})
	if mErr != nil {
		p.loggerWrapper.GetLogger(userID).LogError("[%s] failed to encode dead-letter payload for %s: %v", userID, url, mErr)
		return
	}

	if perr := p.deadLetter.Produce(p.errorQueue, envelope, "enabled", userID); perr != nil {
		p.loggerWrapper.GetLogger(userID).LogError("[%s] failed to publish webhook to dead-letter queue %s: %v", userID, p.errorQueue, perr)
		return
	}
	if p.observer != nil {
		reason := "delivery_failed"
		switch {
		case errors.Is(err, errQueueFull):
			reason = "queue_full"
		case errors.Is(err, errShuttingDown):
			reason = "shutting_down"
		}
		p.observer.ObserveEventDeadLetter("webhook", reason)
	}
	p.loggerWrapper.GetLogger(userID).LogWarn("[%s] webhook moved to dead-letter queue %s - url: %s", userID, p.errorQueue, url)
}

// sendWebhook performs one attempt. retryable reports whether trying again could
// plausibly succeed: network failures and 5xx yes, an outright refusal no.
// eventID, attempt and timestamp are the exact metadata bound by the signature
// headers; body is the exact byte slice handed to the request.
func (p *webhookProducer) sendWebhook(url string, body []byte, hmacKey []byte, eventID string, attempt int, timestamp int64) (status int, response []byte, retryable bool, err error) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		// A malformed URL will not fix itself on the next attempt.
		return 0, nil, false, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "WaMux-Webhook/1.0")
	req.Header.Set(webhooksign.EventIDHeader, eventID)
	req.Header.Set(webhooksign.TimestampHeader, strconv.FormatInt(timestamp, 10))
	req.Header.Set(webhooksign.AttemptHeader, strconv.Itoa(attempt))
	if len(hmacKey) > 0 {
		// Legacy header stays byte-for-byte compatible: body-only HMAC.
		req.Header.Set(webhooksign.SignatureHeader, webhooksign.Sign(hmacKey, body))
		// New header binds metadata headers and the exact sent body.
		req.Header.Set(webhooksign.EventSignatureHeader, webhooksign.SignEvent(hmacKey, timestamp, eventID, attempt, body))
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return 0, nil, true, err
	}
	defer resp.Body.Close()

	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if readErr != nil {
		return resp.StatusCode, nil, true, fmt.Errorf("failed to read response: %w", readErr)
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp.StatusCode, responseBody, false, nil
	}

	// 408 and 429 are the two 4xx that do resolve on their own.
	retryable = resp.StatusCode >= 500 ||
		resp.StatusCode == http.StatusRequestTimeout ||
		resp.StatusCode == http.StatusTooManyRequests

	return resp.StatusCode, responseBody, retryable, fmt.Errorf("received non-2xx response: %s", resp.Status)
}

// CreateGlobalQueues does nothing for the webhook producer.
// QueueDepth reports how many webhook deliveries are queued or being attempted,
// across every endpoint. A sustained high value means an endpoint is slow.
func (p *webhookProducer) QueueDepth() int {
	return int(p.pending.Load())
}

// BacklogStats reports the queued payload bytes across endpoints (RAM-held
// payloads plus spooled payloads' logical size) and the age of the oldest
// queued delivery. In-flight deliveries (already popped by a worker) are not
// counted in either value.
func (p *webhookProducer) BacklogStats() (bytes int64, oldestAgeSeconds float64) {
	if p.backlog != nil {
		return p.backlog.BacklogStats()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for _, ep := range p.endpoints {
		bytes += int64(ep.backlogBytes) + ep.backlogSpoolBytes
		if len(ep.backlog) == 0 {
			continue
		}
		at := ep.backlog[0].enqueuedAt
		if at.IsZero() {
			continue
		}
		if age := now.Sub(at).Seconds(); age > oldestAgeSeconds {
			oldestAgeSeconds = age
		}
	}
	return bytes, oldestAgeSeconds
}

func (p *webhookProducer) CreateGlobalQueues() error {
	return nil
}
