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
}

func repairMemberOrigins(ctx context.Context, tx *sql.Tx) error {
	// Column metadata works on both SQLite and PostgreSQL. SQL identifiers
	// are fixed; an unexpected schema or SQL error must abort the migration.
	rows, err := tx.QueryContext(ctx, `SELECT * FROM collections_members WHERE 1=0`)
	if err != nil {
		return err
	}
	columns, err := rows.Columns()
	closeErr := rows.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	for _, column := range columns {
		if column == "origins_json" {
			return nil
		}
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE collections_members ADD COLUMN origins_json TEXT NOT NULL DEFAULT 'null'`); err != nil {
		return err
	}
	// Keep membership and access flags. Unknown provenance stays fail-closed
	// for private local sources until a normal rebuild repopulates it.
	_, err = tx.ExecContext(ctx, `UPDATE collections_specs SET build_hash=''`)
	return err
}
