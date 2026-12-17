package migrations

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// newSQLite returns an in-memory database with a minimal `messages` table so the
// index migrations have something to target.
func newSQLite(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	_, err = db.Exec(`CREATE TABLE messages (
		id TEXT PRIMARY KEY,
		message_id TEXT UNIQUE,
		instance_id TEXT,
		chat_jid TEXT,
		"timestamp" TEXT,
		status TEXT,
		is_from_me INTEGER NOT NULL DEFAULT 0,
		message_type TEXT,
		channel TEXT NOT NULL DEFAULT 'baileys',
		contact_id TEXT
	)`)
	if err != nil {
		t.Fatalf("create messages: %v", err)
	}

	_, err = db.Exec(`CREATE TABLE instances (
		id TEXT PRIMARY KEY,
		name TEXT,
		token TEXT,
		disconnect_reason TEXT,
		auto_reconnect BOOLEAN NOT NULL DEFAULT 1,
		integration TEXT NOT NULL DEFAULT 'WHATSAPP-BAILEYS'
	)`)
	if err != nil {
		t.Fatalf("create instances: %v", err)
	}
	return db
}

func TestApplyRunsAllStepsOnce(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)

	ran, err := Apply(ctx, db, "sqlite")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(ran) != len(Names()) {
		t.Fatalf("first run applied %d steps, want %d", len(ran), len(Names()))
	}

	// Second run must be a no-op: everything is already recorded.
	ran2, err := Apply(ctx, db, "sqlite")
	if err != nil {
		t.Fatalf("second Apply: %v", err)
	}
	if len(ran2) != 0 {
		t.Fatalf("second run applied %v, want nothing", ran2)
	}
}

func TestApplyRecordsVersions(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)

	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	applied, err := appliedVersions(ctx, db)
	if err != nil {
		t.Fatalf("appliedVersions: %v", err)
	}
	for _, name := range Names() {
		if !applied[name] {
			t.Fatalf("migration %s not recorded", name)
		}
	}
}

// The composite index must actually exist after Apply, proving the SQL ran and
// not just that the version row was written.
func TestApplyCreatesCompositeIndex(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)

	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	var count int
	err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='idx_messages_instance_chat_ts'`,
	).Scan(&count)
	if err != nil {
		t.Fatalf("query index: %v", err)
	}
	if count != 1 {
		t.Fatalf("composite index not created (count=%d)", count)
	}
}

func TestApplyIsIdempotentOnPartialState(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)

	// Apply once, then delete one version row to simulate a migration that ran
	// but was not recorded (e.g. a crash between the DDL and the insert). A
	// re-run must not fail on the already-created index because the statements
	// are idempotent (IF NOT EXISTS).
	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("first Apply: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE version = ?`, Names()[0]); err != nil {
		t.Fatalf("delete version: %v", err)
	}

	ran, err := Apply(ctx, db, "sqlite")
	if err != nil {
		t.Fatalf("re-Apply after partial state: %v", err)
	}
	if len(ran) != 1 || ran[0] != Names()[0] {
		t.Fatalf("re-ran %v, want just %s", ran, Names()[0])
	}
}

func TestApplyRejectsNilDB(t *testing.T) {
	if _, err := Apply(context.Background(), nil, "postgres"); err == nil {
		t.Fatalf("expected an error for a nil database")
	}
}

// The old UNIQUE(token) constraint broke instance creation as soon as two
// encrypted rows stored an empty plaintext token. The replacement must allow
// any number of blank/NULL tokens while still rejecting duplicate legacy ones.
func TestInstanceTokenPartialUniqueIndex(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)

	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	var count int
	err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='uni_instances_token_present'`,
	).Scan(&count)
	if err != nil {
		t.Fatalf("query index: %v", err)
	}
	if count != 1 {
		t.Fatalf("partial unique index not created (count=%d)", count)
	}

	// Encrypted rows carry a blank (or NULL) plaintext token.
	if _, err := db.Exec(`INSERT INTO instances (id, name, token) VALUES ('a','a',''), ('b','b','')`); err != nil {
		t.Fatalf("two blank tokens should be allowed: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO instances (id, name, token) VALUES ('c','c',NULL), ('d','d',NULL)`); err != nil {
		t.Fatalf("two NULL tokens should be allowed: %v", err)
	}

	// A legacy plaintext token is still unique.
	if _, err := db.Exec(`INSERT INTO instances (id, name, token) VALUES ('e','e','same')`); err != nil {
		t.Fatalf("first legacy token: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO instances (id, name, token) VALUES ('f','f','same')`); err == nil {
		t.Fatal("duplicate legacy token should be rejected")
	}
}

// Boot-time reconnect must respect an explicit API disconnect recorded before
// the auto_reconnect column existed, while leaving normal paired rows enabled.
func TestAutoReconnectBackfillPreservesExplicitDisconnect(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)

	if _, err := db.Exec(`INSERT INTO instances (id, name, token, disconnect_reason) VALUES
		('keep', 'keep', NULL, NULL),
		('paused', 'paused', NULL, 'Disconnected by API')`); err != nil {
		t.Fatalf("seed instances: %v", err)
	}

	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	readAutoReconnect := func(id string) bool {
		t.Helper()
		var enabled bool
		if err := db.QueryRowContext(ctx, `SELECT auto_reconnect FROM instances WHERE id = ?`, id).Scan(&enabled); err != nil {
			t.Fatalf("read %s: %v", id, err)
		}
		return enabled
	}

	if !readAutoReconnect("keep") {
		t.Fatal("a normal paired instance must be restored on boot")
	}
	if readAutoReconnect("paused") {
		t.Fatal("an instance disconnected via the API must stay down after a restart")
	}
}

// The phone-read backfill advances each chat to its newest inbound Read/Played
// message (those statuses on inbound rows only came from phone reads), never
// backwards, and ignores outbound rows and still-unread inbound rows.
func TestPhoneReadBackfillAdvancesChatReadsForwardOnly(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)
	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("apply: %v", err)
	}

	seed := []struct {
		id, chat, ts, status string
		fromMe               bool
	}{
		{"m1", "chat1@s.whatsapp.net", "2026-01-01 10:00:00", "Received", false},
		{"m2", "chat1@s.whatsapp.net", "2026-01-01 11:00:00", "Read", false},
		{"m3", "chat1@s.whatsapp.net", "2026-01-01 12:00:00", "Received", false},
		{"m4", "chat1@s.whatsapp.net", "2026-01-01 13:00:00", "Read", true},
		{"m5", "chat2@s.whatsapp.net", "2026-01-01 08:00:00", "Played", false},
	}
	for _, m := range seed {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO messages (id, message_id, instance_id, chat_jid, "timestamp", status, is_from_me, message_type)
			 VALUES (?, ?, 'i1', ?, ?, ?, ?, 'text')`,
			m.id, m.id, m.chat, m.ts, m.status, m.fromMe); err != nil {
			t.Fatalf("seed %s: %v", m.id, err)
		}
	}
	// chat1's position predates the phone read; chat2's is already past it.
	for _, r := range []struct{ chat, at string }{
		{"chat1@s.whatsapp.net", "2026-01-01 09:00:00"},
		{"chat2@s.whatsapp.net", "2026-01-02 00:00:00"},
	} {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO chat_reads (instance_id, chat_jid, read_at) VALUES ('i1', ?, ?)`,
			r.chat, r.at); err != nil {
			t.Fatalf("seed read %s: %v", r.chat, err)
		}
	}

	// Re-run only the backfill step.
	if _, err := db.ExecContext(ctx,
		`DELETE FROM schema_migrations WHERE version = '0042_chat_reads_phone_backfill'`); err != nil {
		t.Fatalf("reset backfill: %v", err)
	}
	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("re-apply: %v", err)
	}

	readAt := func(chat string) string {
		t.Helper()
		var at string
		if err := db.QueryRowContext(ctx,
			`SELECT read_at FROM chat_reads WHERE instance_id = 'i1' AND chat_jid = ?`, chat).Scan(&at); err != nil {
			t.Fatalf("read_at %s: %v", chat, err)
		}
		return at
	}
	if got := readAt("chat1@s.whatsapp.net"); got != "2026-01-01 11:00:00" {
		t.Fatalf("chat1 read_at = %q, want the newest phone-read inbound", got)
	}
	if got := readAt("chat2@s.whatsapp.net"); got != "2026-01-02 00:00:00" {
		t.Fatalf("chat2 read_at moved backwards to %q", got)
	}
}

// Uniqueness is per instance, and the new index replaces the older one with the
// same columns.
func TestMessagesUniquePerInstanceIndex(t *testing.T) {
	db := newSQLite(t)
	if _, err := Apply(context.Background(), db, "sqlite"); err != nil {
		t.Fatalf("apply: %v", err)
	}

	var unique int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='uni_messages_instance_message'`).Scan(&unique); err != nil {
		t.Fatal(err)
	}
	var replaced int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='idx_messages_instance_message'`).Scan(&replaced); err != nil {
		t.Fatal(err)
	}
	if unique != 1 || replaced != 0 {
		t.Fatalf("uni_messages_instance_message=%d idx_messages_instance_message=%d", unique, replaced)
	}
}

func TestProxyPoolMigrationCreatesTables(t *testing.T) {
	ctx := context.Background()
	db := newSQLite(t)
	if _, err := Apply(ctx, db, "sqlite"); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	for _, name := range []string{"proxy_pool", "proxy_pool_assignments"} {
		var count int
		if err := db.QueryRowContext(ctx,
			`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, name,
		).Scan(&count); err != nil {
			t.Fatalf("query %s: %v", name, err)
		}
		if count != 1 {
			t.Fatalf("table %s not created", name)
		}
	}
}
