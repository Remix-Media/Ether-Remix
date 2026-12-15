package collections

import (
	"context"
	"database/sql"

	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	// Ether and Remix assigned different meanings to collections/9. Use a
	// Remix-owned component so an upstream ledger cannot skip this repair.
	store.RegisterAfter("collections_remix", "collections")
	store.Register("collections_remix", 1, "SELECT 1;")
	// collections/19 holds the visibility conversion here, which hides the
	// rebuild queue Remix registered under the same number: a new database
	// never gets it. Create it under a Remix-owned version.
	store.Register("collections_remix", 2, "SELECT 1;")
	for _, dialect := range []store.Dialect{store.SQLite, store.Postgres} {
		d := dialect
		bind := store.RegisterSQLiteApply
		if d == store.Postgres {
			bind = store.RegisterPostgresApply
		}
		bind("collections_remix", 1, func(ctx context.Context, tx *sql.Tx) error { return repairMemberOrigins(ctx, tx, d) })
		bind("collections_remix", 2, func(ctx context.Context, tx *sql.Tx) error { return ensureRebuildQueue(ctx, tx, d) })
	}
}

// tableHasColumn asks catalog metadata with a fixed one-column result. A
// SELECT * would be prepared and cached by the PostgreSQL driver, and the
// cached plan fails once a later migration in the same transaction drops a
// column (collections/20 drops enabled).
func tableHasColumn(ctx context.Context, tx *sql.Tx, dialect store.Dialect, table, column string) (bool, error) {
	query := `SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`
	if dialect == store.Postgres {
		query = `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name=? AND column_name=?`
	}
	var n int
	if err := tx.QueryRowContext(ctx, query, table, column).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func ensureRebuildQueue(ctx context.Context, tx *sql.Tx, dialect store.Dialect) error {
	has, err := tableHasColumn(ctx, tx, dialect, "collections_specs", "rebuild_queued")
	if err != nil {
		return err
	}
	if !has {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE collections_specs ADD COLUMN rebuild_queued INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS collections_specs_rebuild_queue ON collections_specs(id) WHERE rebuild_queued=1`)
	return err
}

func repairMemberOrigins(ctx context.Context, tx *sql.Tx, dialect store.Dialect) error {
	// SQL identifiers are fixed; an unexpected schema or SQL error must abort
	// the migration.
	has, err := tableHasColumn(ctx, tx, dialect, "collections_members", "origins_json")
	if err != nil || has {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE collections_members ADD COLUMN origins_json TEXT NOT NULL DEFAULT 'null'`); err != nil {
		return err
	}
	// Keep membership and access flags. Unknown provenance stays fail-closed
	// for private local sources until a normal rebuild repopulates it.
	_, err = tx.ExecContext(ctx, `UPDATE collections_specs SET build_hash=''`)
	return err
}
