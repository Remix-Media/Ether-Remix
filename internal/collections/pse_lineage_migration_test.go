package collections

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/store"
)

func openCeiling(t *testing.T, ceiling map[string]int) (context.Context, *sql.DB) {
	t.Helper()
	ctx := t.Context()
	db, err := store.OpenMemory(store.WithMigrationCeiling(ctx, ceiling))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return ctx, db
}

func schemaHas(t *testing.T, db *sql.DB, kind, name string) bool {
	t.Helper()
	q := `SELECT COUNT(*) FROM sqlite_master WHERE type=? AND name=?`
	args := []any{kind, name}
	if store.DialectOf(db) == store.Postgres {
		args = []any{name}
		switch kind {
		case "table":
			q = `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=current_schema() AND table_name=$1`
		case "trigger":
			q = `SELECT COUNT(*) FROM pg_trigger WHERE tgname=$1`
		default:
			q = `SELECT COUNT(*) FROM pg_indexes WHERE schemaname=current_schema() AND indexname=$1`
		}
	}
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

// A new database must get the rebuild queue: collections/19 is the visibility
// conversion, which used to hide the queue registered under the same number.
func TestNewDatabaseHasRebuildQueue(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO collections_specs(id,spec_json) VALUES(1,'{}')`); err != nil {
		t.Fatal(err)
	}
	svc := &Service{db: db}
	if _, err := db.ExecContext(ctx, `UPDATE collections_specs SET rebuild_queued=1 WHERE id=1`); err != nil {
		t.Fatalf("rebuild_queued column: %v", err)
	}
	queued, err := svc.queuedRebuilds(ctx)
	if err != nil || !queued[1] {
		t.Fatalf("queued %v: %v", queued, err)
	}
	if !schemaHas(t, db, "index", "collections_specs_rebuild_queue") {
		t.Fatal("rebuild queue index missing")
	}
}

// An Ether database that stopped at collections/12 already holds the title
// reference table and triggers; Remix numbers 13 and 14 create them again.
func TestTitleRefsMigrationsTolerateExistingObjects(t *testing.T) {
	// viewer_policy/9 needs the browse columns added in collections/17.
	// The later exclusion index must also upgrade the original refs trigger.
	ctx, db := openCeiling(t, map[string]int{
		"collections":              14,
		"viewer_policy":            8,
		"collections_removed_refs": 0,
	})
	if !schemaHas(t, db, "table", "collections_title_refs") {
		t.Fatal("setup: title refs table missing")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE component='collections' AND version IN (13,14)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO collections_specs(id,spec_json) VALUES(1,'{"sources":[{"kind":"titles","keys":["a"]}]}')`); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate over existing objects: %v", err)
	}
	var keys int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM collections_title_refs WHERE spec_id=1`).Scan(&keys); err != nil || keys != 1 {
		t.Fatalf("title refs %d: %v", keys, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE collections_specs SET spec_json='{"sources":[{"kind":"titles","keys":["b","c"]}]}' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM collections_title_refs WHERE spec_id=1`).Scan(&keys); err != nil || keys != 2 {
		t.Fatalf("trigger not kept: %d refs: %v", keys, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE collections_specs SET spec_json='{"excludeKeys":["d"]}' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	var key string
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*),MIN(title_key) FROM collections_title_refs WHERE spec_id=1`).Scan(&keys, &key); err != nil || keys != 1 || key != "d" {
		t.Fatalf("expected only the exclusion after trigger upgrade: %d refs, %q, %v", keys, key, err)
	}
}

// A Remix database that recorded collections/19 as its rebuild queue reaches
// 20 without the visibility conversion. A hidden collection must stay hidden
// when 20 drops the enabled column.
func TestLegacyQueueLineageKeepsHiddenCollections(t *testing.T) {
	ctx, db := openCeiling(t, map[string]int{"collections": 18, "viewer_policy": 9})
	for _, q := range []string{
		// The queue already exists here (collections_remix/2 is outside the
		// ceiling), as it did in that lineage.
		`INSERT INTO schema_migrations(component,version) VALUES('collections',19)`,
		`INSERT INTO collections_specs(id,spec_json,enabled) VALUES
			(1,'{"name":"Draft","browseInApps":true}',0),
			(2,'{"name":"Shown","browseInApps":true}',1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var doc string
	if err := db.QueryRowContext(ctx, `SELECT spec_json FROM collections_specs WHERE id=1`).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc, `"enabled":false`) || !strings.Contains(doc, `"browseInApps":false`) {
		t.Fatalf("hidden collection lost its state: %s", doc)
	}
	if err := db.QueryRowContext(ctx, `SELECT spec_json FROM collections_specs WHERE id=2`).Scan(&doc); err != nil || strings.Contains(doc, `"enabled":false`) {
		t.Fatalf("visible collection changed: %s %v", doc, err)
	}
	if !schemaHas(t, db, "index", "collections_specs_rebuild_queue") {
		t.Fatal("rebuild queue index lost")
	}
}
