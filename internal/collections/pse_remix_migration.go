package collections

import (
	"context"
	"database/sql"

	"github.com/braedonsaunders/ether/internal/store"
)

const originBackfill = "collections_remix_origins_backfill"

func init() {
	// Ether and Remix assigned different meanings to collections/9. Use a
	// Remix-owned component so an upstream ledger cannot skip this repair.
	store.RegisterAfter("collections_remix", "collections")
	store.Register("collections_remix", 1, "SELECT 1;")
	// collections/19 holds the visibility conversion here, which hides the
	// rebuild queue Remix registered under the same number: a new database
	// never gets it. Create it under a Remix-owned version.
	store.Register("collections_remix", 2, "SELECT 1;")
	store.RegisterApplyByDialect("collections_remix", 1, repairMemberOrigins)
	store.RegisterApplyByDialect("collections_remix", 2, ensureRebuildQueue)
	invalidate := []string{`UPDATE collections_specs SET build_hash='' WHERE $range AND build_hash<>''`}
	store.RegisterRangeBackfill(originBackfill, "collections_remix", 1, "collections_specs", "id", 200, invalidate, invalidate)
}

func ensureRebuildQueue(ctx context.Context, tx *sql.Tx, dialect store.Dialect) error {
	has, err := store.TableHasColumn(ctx, tx, dialect, "collections_specs", "rebuild_queued")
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
	has, err := store.TableHasColumn(ctx, tx, dialect, "collections_members", "origins_json")
	if err != nil || has {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE collections_members ADD COLUMN origins_json TEXT NOT NULL DEFAULT 'null'`); err != nil {
		return err
	}
	// Keep membership and access flags. Unknown provenance stays fail-closed
	// for private local sources until a normal rebuild repopulates it.
	// Seuls les serveurs qui ont dû ajouter la colonne doivent forcer
	// une reconstruction. Le marqueur est atomique avec cet ajout.
	_, err = tx.ExecContext(ctx, store.BackfillPending(originBackfill))
	return err
}
