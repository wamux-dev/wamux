package whatsmeow_service

import (
	"context"
	"database/sql"
	"fmt"

	dbutil "go.mau.fi/util/dbutil"

	"github.com/polymorfa/hypermeow/store/sqlstore"
	"github.com/polymorfa/hypermeow/store/sqlstore/upgrades"
	waLog "github.com/polymorfa/hypermeow/util/log"
)

// hypermeow's v19, v20 and v21 migrations add columns with a bare
// ALTER TABLE ... ADD COLUMN. Databases created by another lineage (for
// example a tulir/latest-schema database, or one whose latest schema already
// shipped the column) can already have the column while whatsmeow_version is
// older, and Postgres then aborts the whole upgrade with 42701 ("column
// already exists"); SQLite has no ADD COLUMN IF NOT EXISTS either.
//
// Guard those three steps in WaMux by checking the column first. dbutil still
// owns the upgrade loop, transactions and whatsmeow_version bookkeeping, so
// the result is identical to upstream's migration on a normal database, while
// an already-present column is a no-op instead of a startup failure.
//
// Re-audit these indices whenever hypermeow's upgrades.Table changes: the
// entries at these positions must still be v19 (wasa_root_secret_id), v20
// (is_hosted) and v21 (group_status).
const (
	upgradeIndexV19 = 18
	upgradeIndexV20 = 19
	upgradeIndexV21 = 20
	// Every v19-v22 step is compatible with v8+.
	upgradeCompatV19Plus = 8
)

func hardenedUpgradeTable() dbutil.UpgradeTable {
	src := upgrades.Table
	table := make(dbutil.UpgradeTable, len(src))
	copy(table, src)

	guard := func(index, to int, tableName, column, ddl string) {
		if index >= len(table) {
			return
		}
		table[index] = dbutil.WrapUpgrade(
			index,
			to,
			upgradeCompatV19Plus,
			"guarded hypermeow upgrade: add "+tableName+"."+column,
			dbutil.TxnModeOn,
			guardedAddColumn(tableName, column, ddl),
		)
	}

	guard(upgradeIndexV19, 19, "whatsmeow_chat_settings", "wasa_root_secret_id",
		`ALTER TABLE whatsmeow_chat_settings ADD COLUMN wasa_root_secret_id TEXT NOT NULL DEFAULT ''`)
	guard(upgradeIndexV20, 20, "whatsmeow_device", "is_hosted",
		`ALTER TABLE whatsmeow_device ADD COLUMN is_hosted BOOLEAN NOT NULL DEFAULT false`)
	guard(upgradeIndexV21, 21, "whatsmeow_event_buffer", "group_status",
		`ALTER TABLE whatsmeow_event_buffer ADD COLUMN group_status BOOLEAN`)
	return table
}

// guardedAddColumn applies ddl only when the column is missing. ColumnExists
// uses information_schema on Postgres and pragma_table_info on SQLite, so both
// supported dialects are covered without dialect-specific ADD COLUMN syntax.
func guardedAddColumn(table, column, ddl string) func(context.Context, *dbutil.Database) error {
	return func(ctx context.Context, db *dbutil.Database) error {
		exists, err := db.ColumnExists(ctx, table, column)
		if err != nil {
			return fmt.Errorf("failed to check %s.%s before migration: %w", table, column, err)
		}
		if exists {
			return nil
		}
		if _, err := db.Exec(ctx, ddl); err != nil {
			return fmt.Errorf("failed to add %s.%s: %w", table, column, err)
		}
		return nil
	}
}

// newSQLStoreContainer wraps db with the guarded hypermeow upgrade table. The
// caller owns db and must keep it open for the lifetime of the container.
func newSQLStoreContainer(db *sql.DB, dialect string, log waLog.Logger) (*sqlstore.Container, error) {
	wrapped, err := dbutil.NewWithDB(db, dialect)
	if err != nil {
		return nil, err
	}
	wrapped.UpgradeTable = hardenedUpgradeTable()
	wrapped.VersionTable = "whatsmeow_version"
	return sqlstore.NewWithWrappedDB(wrapped, log), nil
}
