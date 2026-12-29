package plugins

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/braedonsaunders/ether/internal/store"
)

// Ether and Remix shipped different meanings for plugins/7 and plugins/11-14.
// Keep the published version ledger, but inspect the actual schema before
// applying overlapping additions. Never suppress arbitrary migration errors.
func registerRemixMigrationCompatibility() {
	// The v11 Go callback bypassed PostgreSQL's INTEGER to BIGINT translation.
	// Widen existing timestamps before v11 can seed calls in milliseconds.
	// A separate component also reaches installations already past v11.
	store.RegisterAfter("plugins", "plugins_schedule_remix")
	store.Register("plugins_schedule_remix", 1, "SELECT 1;")
	store.RegisterPostgresApply("plugins_schedule_remix", 1, func(ctx context.Context, tx *sql.Tx) error {
		var narrow bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
WHERE table_schema=current_schema() AND table_name='plugins_schedule_runs'
AND column_name='last_run' AND data_type='integer')`).Scan(&narrow)
		if err != nil || !narrow {
			return err
		}
		_, err = tx.ExecContext(ctx, `ALTER TABLE plugins_schedule_runs ALTER COLUMN last_run TYPE BIGINT`)
		return err
	})
	store.RegisterApply("plugins", 11, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS plugins_schedule_runs(plugin TEXT NOT NULL,call TEXT NOT NULL,last_run BIGINT NOT NULL,PRIMARY KEY(plugin,call));
INSERT INTO plugins_schedule_runs(plugin,call,last_run) SELECT plugin,route,MAX(created)*1000 FROM plugins_calls GROUP BY plugin,route ON CONFLICT(plugin,call) DO NOTHING;`)
		return err
	})
	store.RegisterApply("plugins", 12, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS plugins_kv_usage(plugin TEXT PRIMARY KEY,byte_count BIGINT NOT NULL DEFAULT 0,key_count BIGINT NOT NULL DEFAULT 0);
INSERT INTO plugins_kv_usage(plugin,byte_count,key_count) SELECT plugin,COALESCE(SUM(size),0),COUNT(*) FROM plugins_kv GROUP BY plugin ON CONFLICT(plugin) DO NOTHING;`)
		return err
	})
	store.RegisterApplyByDialect("plugins", 13, pluginColumnMigration("plugins_installed", "replace_libraries", "INTEGER NOT NULL DEFAULT 0"))
	store.RegisterApplyByDialect("plugins", 14, pluginColumnMigration("plugins_calls", "failure_json", "TEXT NOT NULL DEFAULT ''"))
	// Ether already records v7 for schedules, so Remix's refresh setting would
	// otherwise remain absent even after the duplicate failure_json is fixed.
	store.Register("plugins", 15, `ALTER TABLE plugins_installed ADD COLUMN manifest_refresh_hours INTEGER NOT NULL DEFAULT 1;`)
	store.RegisterApplyByDialect("plugins", 15, pluginColumnMigration("plugins_installed", "manifest_refresh_hours", "INTEGER NOT NULL DEFAULT 1"))
}

// All identifiers and definitions are fixed internal constants, never input.
func pluginColumnMigration(table, column, definition string) func(context.Context, *sql.Tx, store.Dialect) error {
	return func(ctx context.Context, tx *sql.Tx, dialect store.Dialect) error {
		has, err := store.TableHasColumn(ctx, tx, dialect, table, column)
		if err != nil || has {
			return err
		}
		_, err = tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition))
		return err
	}
}
