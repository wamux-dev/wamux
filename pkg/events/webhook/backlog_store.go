package webhook_producer

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"github.com/wamux-dev/wamux/pkg/webhooksign"
)

const (
	// durableInlinePayloadLimit is the largest []byte payload stored inline as a
	// SQLite BLOB. Larger payloads are spilled to a temp file so the SQLite row
	// and queue metadata stay small and heap does not grow with payload size.
	durableInlinePayloadLimit = 64 << 10

	defaultBacklogMaxRows  = 100000
	defaultBacklogMaxBytes = 1 << 30 // 1 GiB
)

// ErrBacklogClosed is returned when a durable backlog is no longer accepting
// work (shutdown or failed open).
var ErrBacklogClosed = errors.New("webhook backlog is closed")

// backlogRow is the durable representation of one endpoint delivery. HMACKey
// is encrypted by the store before it reaches the database; callers never see
// the encrypted form.
type backlogRow struct {
	Endpoint      string
	EventID       string
	UserID        string
	Payload       []byte
	SpoolPath     string
	SpoolSize     int64
	HMACKey       []byte
	Attempts      int64
	NextAttemptAt int64 // Unix milliseconds; 0 means eligible now
	EnqueuedAt    int64 // Unix milliseconds
	LastError     string
}

type backlogInsert struct {
	endpoint      string
	eventID       string
	userID        string
	payload       []byte
	spoolPath     string
	spoolSize     int64
	hmacKeyEnc    string
	attempts      int64
	nextAttemptAt int64
	enqueuedAt    int64
}

func (r backlogInsert) size() int64 {
	if r.spoolSize > 0 || r.spoolPath != "" {
		return r.spoolSize
	}
	return int64(len(r.payload))
}

type backlogEnqueueRequest struct {
	row  backlogInsert
	id   int64
	err  error
	done chan struct{}
}

// backlogMeta is the lightweight row loaded on startup to rebuild the
// in-memory work queue without reading payloads.
type backlogMeta struct {
	ID            int64
	Endpoint      string
	EventID       string
	UserID        string
	Attempts      int64
	NextAttemptAt int64
	EnqueuedAt    int64
}

// SQLiteBacklog is a durable webhook backlog backed by SQLite in WAL mode.
// Inserts are group-committed by a single writer goroutine; accepted means the
// row is committed to disk (synchronous=NORMAL: survives process crash/deploy,
// not a power-loss event).
type SQLiteBacklog struct {
	db       *sql.DB
	path     string
	encKey   []byte
	maxRows  int64
	maxBytes int64
	rows     atomic.Int64
	bytes    atomic.Int64

	mu         sync.Mutex
	closed     bool
	ch         chan *backlogEnqueueRequest
	writerDone chan struct{}
	closeOnce  sync.Once
}

// OpenSQLiteBacklog opens (or creates) the backlog database at path. encKey
// encrypts per-delivery HMAC keys at rest (pass nil only in tests/dev).
func OpenSQLiteBacklog(path string, encKey []byte, maxRows, maxBytes int64) (*SQLiteBacklog, error) {
	if path == "" {
		return nil, errors.New("webhook backlog: empty database path")
	}
	if maxRows <= 0 {
		maxRows = defaultBacklogMaxRows
	}
	if maxBytes <= 0 {
		maxBytes = defaultBacklogMaxBytes
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o751); err != nil {
			return nil, fmt.Errorf("webhook backlog: create dir: %w", err)
		}
	}
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("webhook backlog: open: %w", err)
	}
	// One connection serializes reads/writes and avoids SQLITE_BUSY between
	// the group-commit writer and workers loading/deleting rows.
	db.SetMaxOpenConns(1)
	schema := []string{
		`CREATE TABLE IF NOT EXISTS webhook_backlog (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			endpoint TEXT NOT NULL,
			event_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			payload BLOB,
			spool_path TEXT NOT NULL DEFAULT '',
			spool_size INTEGER NOT NULL DEFAULT 0,
			hmac_key TEXT NOT NULL DEFAULT '',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_attempt_at INTEGER NOT NULL DEFAULT 0,
			enqueued_at INTEGER NOT NULL,
			last_error TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_webhook_backlog_endpoint ON webhook_backlog(endpoint, id)`,
		`CREATE INDEX IF NOT EXISTS idx_webhook_backlog_spool ON webhook_backlog(spool_path)`,
	}
	for _, stmt := range schema {
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("webhook backlog: schema: %w", err)
		}
	}
	s := &SQLiteBacklog{
		db:         db,
		path:       path,
		encKey:     append([]byte(nil), encKey...),
		maxRows:    maxRows,
		maxBytes:   maxBytes,
		ch:         make(chan *backlogEnqueueRequest, 512),
		writerDone: make(chan struct{}),
	}
	var rows, bytes int64
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(COALESCE(length(payload),0)+spool_size),0) FROM webhook_backlog`).Scan(&rows, &bytes); err != nil {
		db.Close()
		return nil, fmt.Errorf("webhook backlog: count existing rows: %w", err)
	}
	s.rows.Store(rows)
	s.bytes.Store(bytes)
	go s.writeLoop()
	return s, nil
}

// Close flushes pending group-commit requests and closes the database. Safe to
// call more than once.
func (s *SQLiteBacklog) Close() error {
	if s == nil {
		return nil
	}
	var err error
	s.closeOnce.Do(func() {
		s.mu.Lock()
		if !s.closed {
			s.closed = true
			close(s.ch)
		}
		s.mu.Unlock()
		<-s.writerDone
		err = s.db.Close()
	})
	return err
}

func (s *SQLiteBacklog) encryptHMAC(key []byte) (string, error) {
	if len(key) == 0 {
		return "", nil
	}
	if len(s.encKey) > 0 {
		return webhooksign.Encrypt(s.encKey, string(key))
	}
	return string(key), nil
}

func (s *SQLiteBacklog) decryptHMAC(stored string) ([]byte, error) {
	if stored == "" {
		return nil, nil
	}
	if len(s.encKey) > 0 {
		plain, err := webhooksign.Decrypt(s.encKey, stored)
		if err != nil {
			return nil, fmt.Errorf("webhook backlog: decrypt hmac key: %w", err)
		}
		return []byte(plain), nil
	}
	return []byte(stored), nil
}

// Enqueue persists one delivery. It returns only after the row is committed to
// disk; concurrent callers are batched into one transaction by the writer goroutine.
func (s *SQLiteBacklog) Enqueue(row backlogRow) (int64, error) {
	if s == nil {
		return 0, ErrBacklogClosed
	}
	encKey, err := s.encryptHMAC(row.HMACKey)
	if err != nil {
		return 0, err
	}
	req := &backlogEnqueueRequest{
		row: backlogInsert{
			endpoint:      row.Endpoint,
			eventID:       row.EventID,
			userID:        row.UserID,
			payload:       row.Payload,
			spoolPath:     row.SpoolPath,
			spoolSize:     row.SpoolSize,
			hmacKeyEnc:    encKey,
			attempts:      row.Attempts,
			nextAttemptAt: row.NextAttemptAt,
			enqueuedAt:    row.EnqueuedAt,
		},
		done: make(chan struct{}),
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, ErrBacklogClosed
	}
	s.ch <- req
	s.mu.Unlock()
	<-req.done
	return req.id, req.err
}

func (s *SQLiteBacklog) writeLoop() {
	defer close(s.writerDone)
	batch := make([]*backlogEnqueueRequest, 0, 256)
	for req := range s.ch {
		batch = append(batch[:0], req)
		// Drain already-queued requests so concurrent producers share one
		// transaction (group commit). A lone request commits immediately.
		for len(batch) < cap(batch) {
			select {
			case next, ok := <-s.ch:
				if !ok {
					s.flushInsertBatch(batch)
					return
				}
				batch = append(batch, next)
			default:
				goto flush
			}
		}
	flush:
		s.flushInsertBatch(batch)
	}
}

func (s *SQLiteBacklog) flushInsertBatch(batch []*backlogEnqueueRequest) {
	if len(batch) == 0 {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		for _, req := range batch {
			req.err = err
			close(req.done)
		}
		return
	}
	accepted := make([]*backlogEnqueueRequest, 0, len(batch))
	projectedRows := s.rows.Load()
	projectedBytes := s.bytes.Load()
	for _, req := range batch {
		size := req.row.size()
		if (s.maxRows > 0 && projectedRows >= s.maxRows) ||
			(s.maxBytes > 0 && projectedBytes > 0 && projectedBytes+size > s.maxBytes) {
			req.err = errQueueFull
			continue
		}
		res, execErr := tx.Exec(
			`INSERT INTO webhook_backlog(endpoint, event_id, user_id, payload, spool_path, spool_size, hmac_key, attempts, next_attempt_at, enqueued_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?)`,
			req.row.endpoint, req.row.eventID, req.row.userID, nullableBytes(req.row.payload),
			req.row.spoolPath, req.row.spoolSize, req.row.hmacKeyEnc, req.row.attempts,
			req.row.nextAttemptAt, req.row.enqueuedAt,
		)
		if execErr != nil {
			_ = tx.Rollback()
			for _, r := range batch {
				if r.err == nil {
					r.err = execErr
				}
			}
			for _, r := range batch {
				close(r.done)
			}
			return
		}
		id, idErr := res.LastInsertId()
		if idErr != nil {
			_ = tx.Rollback()
			for _, r := range batch {
				if r.err == nil {
					r.err = idErr
				}
			}
			for _, r := range batch {
				close(r.done)
			}
			return
		}
		req.id = id
		projectedRows++
		projectedBytes += size
		accepted = append(accepted, req)
	}
	if err := tx.Commit(); err != nil {
		for _, req := range batch {
			if req.err == nil {
				req.err = err
			}
			close(req.done)
		}
		return
	}
	if len(accepted) > 0 {
		var acceptedBytes int64
		for _, req := range accepted {
			acceptedBytes += req.row.size()
		}
		s.rows.Add(int64(len(accepted)))
		s.bytes.Add(acceptedBytes)
	}
	for _, req := range batch {
		close(req.done)
	}
}

func nullableBytes(b []byte) any {
	if b == nil {
		return nil
	}
	return b
}

// Load returns the full delivery row (including payload and decrypted HMAC key).
func (s *SQLiteBacklog) Load(id int64) (backlogRow, error) {
	var row backlogRow
	var payload []byte
	var hmacEnc string
	err := s.db.QueryRow(
		`SELECT endpoint, event_id, user_id, payload, spool_path, spool_size, hmac_key, attempts, next_attempt_at, enqueued_at, last_error
		 FROM webhook_backlog WHERE id = ?`, id,
	).Scan(&row.Endpoint, &row.EventID, &row.UserID, &payload, &row.SpoolPath, &row.SpoolSize,
		&hmacEnc, &row.Attempts, &row.NextAttemptAt, &row.EnqueuedAt, &row.LastError)
	if err != nil {
		return backlogRow{}, err
	}
	row.Payload = payload
	key, err := s.decryptHMAC(hmacEnc)
	if err != nil {
		return backlogRow{}, err
	}
	row.HMACKey = key
	return row, nil
}

// ListPending returns lightweight metadata for every queued row, ordered by id.
func (s *SQLiteBacklog) ListPending() ([]backlogMeta, error) {
	rows, err := s.db.Query(
		`SELECT id, endpoint, event_id, user_id, attempts, next_attempt_at, enqueued_at
		 FROM webhook_backlog ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []backlogMeta
	for rows.Next() {
		var m backlogMeta
		if err := rows.Scan(&m.ID, &m.Endpoint, &m.EventID, &m.UserID, &m.Attempts, &m.NextAttemptAt, &m.EnqueuedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RecordAttempt persists the attempt count and next eligible time before a
// retry sleep so a restart resumes with the same attempt number and delay.
func (s *SQLiteBacklog) RecordAttempt(id int64, attempts, nextAttemptAt int64, lastErr string) error {
	_, err := s.db.Exec(
		`UPDATE webhook_backlog SET attempts = ?, next_attempt_at = ?, last_error = ? WHERE id = ?`,
		attempts, nextAttemptAt, lastErr, id)
	return err
}

// Delete removes a terminal delivery and removes its spool file when no other
// row references the same file (one spooled event can fan out to several URLs).
func (s *SQLiteBacklog) Delete(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	var payloadLen, spoolSize int64
	var spoolPath string
	err = tx.QueryRow(
		`SELECT COALESCE(length(payload),0), spool_size, spool_path FROM webhook_backlog WHERE id = ?`, id,
	).Scan(&payloadLen, &spoolSize, &spoolPath)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return nil
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM webhook_backlog WHERE id = ?`, id); err != nil {
		_ = tx.Rollback()
		return err
	}
	removeSpool := false
	if spoolPath != "" {
		var remaining int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM webhook_backlog WHERE spool_path = ?`, spoolPath).Scan(&remaining); err != nil {
			_ = tx.Rollback()
			return err
		}
		removeSpool = remaining == 0
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.rows.Add(-1)
	s.bytes.Add(-(payloadLen + spoolSize))
	if removeSpool {
		_ = os.Remove(spoolPath)
	}
	return nil
}

// BacklogStats reports queued payload bytes (rows remaining, including in-flight
// claims until finalized) and the age of the oldest queued row.
func (s *SQLiteBacklog) BacklogStats() (bytes int64, oldestAgeSeconds float64) {
	if s == nil {
		return 0, 0
	}
	var oldest int64
	if err := s.db.QueryRow(
		`SELECT COALESCE(SUM(COALESCE(length(payload),0)+spool_size),0), COALESCE(MIN(enqueued_at),0) FROM webhook_backlog`,
	).Scan(&bytes, &oldest); err != nil {
		return 0, 0
	}
	if oldest > 0 {
		if age := float64(time.Now().UnixMilli()-oldest) / 1000.0; age > 0 {
			oldestAgeSeconds = age
		}
	}
	return bytes, oldestAgeSeconds
}

// PendingCount returns the number of rows in the durable backlog.
func (s *SQLiteBacklog) PendingCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM webhook_backlog`).Scan(&n)
	return n, err
}
