package whatsmeow_service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/wamux-dev/wamux/pkg/config"
)

// These tests exercise the real hypermeow upgrade runner (through
// newSQLStoreContainer + Container.Upgrade) against schema versions 18-20.
// They reproduce upstream issue #82: a pre-existing column made the v19 (and
// equivalently v20/v21) unguarded ALTER fail with 42701 on Postgres and a
// duplicate-column error on SQLite.

type authUpgradeFixture struct {
	version       int
	compat        int
	hasWasa       bool
	hasHosted     bool
	hasGroupState bool
}

func seedAuthSchema(t *testing.T, ctx context.Context, db *sql.DB, f authUpgradeFixture) {
	t.Helper()
	deviceCols := `jid TEXT PRIMARY KEY`
	if f.hasHosted {
		deviceCols = `jid TEXT PRIMARY KEY, is_hosted BOOLEAN NOT NULL DEFAULT false`
	}
	chatCols := `our_jid TEXT NOT NULL, chat_jid TEXT NOT NULL, PRIMARY KEY (our_jid, chat_jid)`
	if f.hasWasa {
		chatCols = `our_jid TEXT NOT NULL, chat_jid TEXT NOT NULL, wasa_root_secret_id TEXT NOT NULL DEFAULT '', PRIMARY KEY (our_jid, chat_jid)`
	}
	eventCols := `our_jid TEXT NOT NULL, ciphertext_hash BYTEA NOT NULL, PRIMARY KEY (our_jid, ciphertext_hash)`
	if f.hasGroupState {
		eventCols = `our_jid TEXT NOT NULL, ciphertext_hash BYTEA NOT NULL, group_status BOOLEAN, PRIMARY KEY (our_jid, ciphertext_hash)`
	}
	stmts := []string{
		`CREATE TABLE whatsmeow_version (version INTEGER, compat INTEGER)`,
		`CREATE TABLE whatsmeow_device (` + deviceCols + `)`,
		`CREATE TABLE whatsmeow_chat_settings (` + chatCols + `)`,
		`CREATE TABLE whatsmeow_event_buffer (` + eventCols + `)`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO whatsmeow_version (version, compat) VALUES ($1, $2)`, f.version, f.compat); err != nil {
		t.Fatalf("seed version: %v", err)
	}
	if f.hasWasa {
		if _, err := db.ExecContext(ctx, `INSERT INTO whatsmeow_chat_settings (our_jid, chat_jid, wasa_root_secret_id) VALUES ('a', 'b', 'keep-me')`); err != nil {
			t.Fatalf("seed chat settings row: %v", err)
		}
	}
}

func runGuardedUpgrade(t *testing.T, ctx context.Context, db *sql.DB, dialect string) {
	t.Helper()
	container, err := newSQLStoreContainer(db, dialect, nil)
	if err != nil {
		t.Fatalf("newSQLStoreContainer: %v", err)
	}
	if err := container.Upgrade(ctx); err != nil {
		t.Fatalf("container.Upgrade: %v", err)
	}
}

func authVersion(t *testing.T, ctx context.Context, db *sql.DB) (int, int) {
	t.Helper()
	var version, compat int
	if err := db.QueryRowContext(ctx, `SELECT version, compat FROM whatsmeow_version LIMIT 1`).Scan(&version, &compat); err != nil {
		t.Fatalf("read whatsmeow_version: %v", err)
	}
	return version, compat
}

func authColumnExists(t *testing.T, ctx context.Context, db *sql.DB, dialect, table, column string) bool {
	t.Helper()
	var exists bool
	var err error
	switch dialect {
	case "postgres":
		err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name=$1 AND column_name=$2)`, table, column).Scan(&exists)
	case "sqlite":
		var count int
		err = db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info(?) WHERE name=?`, table, column).Scan(&count)
		exists = count > 0
	default:
		t.Fatalf("unsupported dialect %q", dialect)
	}
	if err != nil {
		t.Fatalf("check column %s.%s: %v", table, column, err)
	}
	return exists
}

func assertUpgradedToLatest(t *testing.T, ctx context.Context, db *sql.DB, dialect string, f authUpgradeFixture) {
	t.Helper()
	version, compat := authVersion(t, ctx, db)
	if version != 22 || compat != 8 {
		t.Fatalf("version = %d/%d, want 22/8", version, compat)
	}
	if !authColumnExists(t, ctx, db, dialect, "whatsmeow_device", "is_hosted") {
		t.Fatal("whatsmeow_device.is_hosted missing after upgrade")
	}
	if !authColumnExists(t, ctx, db, dialect, "whatsmeow_chat_settings", "wasa_root_secret_id") {
		t.Fatal("whatsmeow_chat_settings.wasa_root_secret_id missing after upgrade")
	}
	if !authColumnExists(t, ctx, db, dialect, "whatsmeow_event_buffer", "group_status") {
		t.Fatal("whatsmeow_event_buffer.group_status missing after upgrade")
	}
	var tables int
	switch dialect {
	case "postgres":
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema=current_schema() AND table_name IN ('whatsmeow_kyber_pre_keys','whatsmeow_kyber_state')`).Scan(&tables); err != nil {
			t.Fatalf("check kyber tables: %v", err)
		}
	case "sqlite":
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('whatsmeow_kyber_pre_keys','whatsmeow_kyber_state')`).Scan(&tables); err != nil {
			t.Fatalf("check kyber tables: %v", err)
		}
	}
	if tables != 2 {
		t.Fatalf("kyber tables = %d, want 2", tables)
	}
	if f.hasWasa {
		var secret string
		if err := db.QueryRowContext(ctx, `SELECT wasa_root_secret_id FROM whatsmeow_chat_settings WHERE our_jid='a' AND chat_jid='b'`).Scan(&secret); err != nil || secret != "keep-me" {
			t.Fatalf("existing wasa secret = %q, err=%v; want keep-me", secret, err)
		}
	}
}

func upgradeCases() []struct {
	name string
	f    authUpgradeFixture
} {
	return []struct {
		name string
		f    authUpgradeFixture
	}{
		{"v18 normal", authUpgradeFixture{version: 18, compat: 8}},
		{"v18 wasa column already present", authUpgradeFixture{version: 18, compat: 8, hasWasa: true}},
		{"v19 hosted column already present", authUpgradeFixture{version: 19, compat: 8, hasWasa: true, hasHosted: true}},
		{"v20 group_status column already present", authUpgradeFixture{version: 20, compat: 8, hasWasa: true, hasHosted: true, hasGroupState: true}},
	}
}

func TestGuardedUpgradeSQLite(t *testing.T) {
	for _, tc := range upgradeCases() {
		t.Run(tc.name, func(t *testing.T) {
			dsn := "file:" + filepath.Join(t.TempDir(), "auth.db") + "?_pragma=foreign_keys(1)"
			db, err := sql.Open("sqlite", dsn)
			if err != nil {
				t.Fatalf("open sqlite: %v", err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1)

			ctx := context.Background()
			seedAuthSchema(t, ctx, db, tc.f)
			runGuardedUpgrade(t, ctx, db, "sqlite")
			assertUpgradedToLatest(t, ctx, db, "sqlite", tc.f)
		})
	}
}

// openTempPostgres creates a throwaway database on the Postgres server named
// by WAMUX_TEST_POSTGRES_DSN, so tests never touch tables in an existing
// database. The DSN must be a postgres:// URL for the admin database (for
// example postgresql://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable).
func openTempPostgres(t *testing.T) *sql.DB {
	t.Helper()
	adminDSN := os.Getenv("WAMUX_TEST_POSTGRES_DSN")
	if adminDSN == "" {
		t.Skip("set WAMUX_TEST_POSTGRES_DSN to run the real Postgres upgrade test")
	}
	u, err := url.Parse(adminDSN)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Skip("WAMUX_TEST_POSTGRES_DSN must be a postgres:// URL")
	}
	admin, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatalf("open admin postgres: %v", err)
	}
	if err := admin.Ping(); err != nil {
		admin.Close()
		t.Fatalf("ping admin postgres: %v", err)
	}
	name := fmt.Sprintf("wamux_upgrade_test_%d_%d", os.Getpid(), time.Now().UnixNano())
	quotedName := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	if _, err := admin.Exec(`CREATE DATABASE ` + quotedName); err != nil {
		admin.Close()
		t.Fatalf("create test database: %v", err)
	}
	testURL := *u
	testURL.Path = "/" + name
	db, err := sql.Open("pgx", testURL.String())
	if err != nil {
		_, _ = admin.Exec(`DROP DATABASE ` + quotedName)
		admin.Close()
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = admin.Exec(`DROP DATABASE IF EXISTS ` + quotedName + ` WITH (FORCE)`)
		_ = admin.Close()
	})
	return db
}

func TestGuardedUpgradePostgres(t *testing.T) {
	for _, tc := range upgradeCases() {
		t.Run(tc.name, func(t *testing.T) {
			db := openTempPostgres(t)
			ctx := context.Background()
			seedAuthSchema(t, ctx, db, tc.f)
			runGuardedUpgrade(t, ctx, db, "postgres")
			assertUpgradedToLatest(t, ctx, db, "postgres", tc.f)
		})
	}
}

// The upgrade table index assumptions in hardenedUpgradeTable must be
// re-checked on every hypermeow bump: these indices correspond to
// v19/v20/v21 migrations; v22 is the current latest.
func TestHardenedUpgradeTableAssumptions(t *testing.T) {
	if len(hardenedUpgradeTable()) != 22 {
		t.Fatalf("hypermeow upgrade table length = %d, want 22; re-audit sqlstore_upgrade.go guards on bump", len(hardenedUpgradeTable()))
	}
	if upgradeCompatV19Plus != 8 {
		t.Fatalf("compat version = %d, want 8", upgradeCompatV19Plus)
	}
}

// A stuck auth database must not hold sharedSQLStore.mu forever: the upgrade
// context deadline releases the mutex and a later attempt can retry.
func TestSharedAuthStoreUpgradeHonorsTimeoutAndReleasesMutex(t *testing.T) {
	raw := sql.OpenDB(blockingAuthConnector{})
	t.Cleanup(func() { _ = raw.Close() })

	svc := whatsmeowService{
		config: &config.Config{
			PostgresAuthDB:          "postgres://blocked.invalid/auth",
			AuthStoreUpgradeTimeout: 50 * time.Millisecond,
		},
		authStore: &sharedSQLStore{},
		authDB:    raw,
	}

	for attempt := 1; attempt <= 2; attempt++ {
		start := time.Now()
		container, err := svc.getSharedSQLStoreContainer()
		elapsed := time.Since(start)
		if err == nil || container != nil {
			t.Fatalf("attempt %d: got container=%v err=%v, want timeout error", attempt, container, err)
		}
		if elapsed > 2*time.Second {
			t.Fatalf("attempt %d blocked for %s; mutex or context deadline was not respected", attempt, elapsed)
		}
		if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "context deadline exceeded") {
			t.Fatalf("attempt %d error = %v, want context deadline exceeded", attempt, err)
		}
		if svc.authStore.container != nil {
			t.Fatalf("attempt %d cached a container after failure", attempt)
		}
	}
}

type blockingAuthConnector struct{}

func (blockingAuthConnector) Connect(context.Context) (driver.Conn, error) {
	return blockingAuthConn{}, nil
}

func (blockingAuthConnector) Driver() driver.Driver { return blockingAuthDriver{} }

type blockingAuthDriver struct{}

func (blockingAuthDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("not supported")
}

type blockingAuthConn struct{}

func (blockingAuthConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not supported")
}
func (blockingAuthConn) Close() error              { return nil }
func (blockingAuthConn) Begin() (driver.Tx, error) { return nil, errors.New("not supported") }
func (blockingAuthConn) QueryContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}
func (blockingAuthConn) ExecContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Result, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}
