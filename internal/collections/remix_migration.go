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
	store.RegisterApply("collections_remix", 1, repairMemberOrigins)
	// collections/19 holds the visibility conversion here, which hides the
	// rebuild queue Remix registered under the same number: a new database
	// never gets it. Create it under a Remix-owned version.
	store.Register("collections_remix", 2, "SELECT 1;")
	store.RegisterApply("collections_remix", 2, ensureRebuildQueue)
}

// tableHasColumn reads column metadata, which works on SQLite and PostgreSQL.
func tableHasColumn(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT * FROM `+table+` WHERE 1=0`)
	if err != nil {
		return false, err
	}
	columns, err := rows.Columns()
	closeErr := rows.Close()
	if err != nil {
		return false, err
	}
	if closeErr != nil {
		return false, closeErr
	}
	for _, c := range columns {
		if c == column {
			return true, nil
		}
	}
	return false, nil
}

func ensureRebuildQueue(ctx context.Context, tx *sql.Tx) error {
	has, err := tableHasColumn(ctx, tx, "collections_specs", "rebuild_queued")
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

func repairMemberOrigins(ctx context.Context, tx *sql.Tx) error {
	// SQL identifiers are fixed; an unexpected schema or SQL error must abort
	// the migration.
	has, err := tableHasColumn(ctx, tx, "collections_members", "origins_json")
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
