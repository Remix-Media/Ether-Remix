package collections

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestRemixCollectionOriginsMigration(t *testing.T) {
	for _, missing := range []bool{true, false} {
		t.Run(fmt.Sprintf("missing=%v", missing), func(t *testing.T) {
			ctx := t.Context()
			db := store.OpenTest(t)
			exec := func(q string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, q, args...); err != nil {
					t.Fatal(err)
				}
			}
			const raw = `{"name":"Imported","sources":[{"kind":"localFiles","label":"private"}]}`
			exec(`INSERT INTO collections_specs(id,spec_json,build_hash,item_count) VALUES(876,?,'kept',1)`, raw)
			exec(`INSERT INTO collections_members(spec_id,pos,key,shared,origins_json) VALUES(876,0,123,0,'["local:private"]')`)
			// Ether has already recorded the overlapping collections versions,
			// including /9, but its members table has no Remix provenance column.
			if missing {
				if store.DialectOf(db) == store.SQLite {
					exec(`DROP TRIGGER IF EXISTS viewer_policy_collections_members_update`)
				} else {
					exec(`DROP TRIGGER IF EXISTS viewer_policy_collections_members_update ON collections_members`)
				}
				exec(`ALTER TABLE collections_members DROP COLUMN origins_json`)
			}
			exec(`INSERT INTO schema_migrations(component,version) VALUES('collections',22) ON CONFLICT DO NOTHING`)
			exec(`DELETE FROM schema_migrations WHERE component IN ('collections_remix','collections_remix_origins_backfill')`)
			for range 2 {
				if err := store.Migrate(ctx, db); err != nil {
					t.Fatal(err)
				}
			}
			var recorded int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE component='collections' AND version IN (9,22)`).Scan(&recorded); err != nil || recorded != 2 {
				t.Fatalf("upstream migration ledger changed: %d %v", recorded, err)
			}
			var key, shared, count int
			var origins, hash, spec string
			if err := db.QueryRowContext(ctx, `SELECT key,shared,origins_json FROM collections_members WHERE spec_id=876 AND pos=0`).Scan(&key, &shared, &origins); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, `SELECT spec_json,build_hash,item_count FROM collections_specs WHERE id=876`).Scan(&spec, &hash, &count); err != nil {
				t.Fatal(err)
			}
			wantOrigins, wantHash := `["local:private"]`, "kept"
			if missing {
				wantOrigins, wantHash = "null", ""
			}
			if key != 123 || shared != 0 || origins != wantOrigins || hash != wantHash || spec != raw || count != 1 {
				t.Fatalf("migration lost data: key=%d shared=%d origins=%s hash=%q spec=%s count=%d", key, shared, origins, hash, spec, count)
			}
			// Exercise the real reconstruction writer that failed in #293.
			s := &Service{db: db}
			_, err := s.saveBuild(ctx, 876, raw, raw, []core.RatingKey{456}, nil, 1, nil, "rebuilt", time.Now(), map[core.RatingKey][]string{456: {"local:private"}})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, `SELECT key,shared,origins_json FROM collections_members WHERE spec_id=876 AND key=456`).Scan(&key, &shared, &origins); err != nil || key != 456 || shared != 1 || origins != `["local:private"]` {
				t.Fatalf("reconstruction: %d %d %s %v", key, shared, origins, err)
			}
		})
	}
}

func TestRemixCollectionOriginsRepairRollsBackOnFailure(t *testing.T) {
	db := store.OpenTest(t)
	drop := `DROP TRIGGER IF EXISTS viewer_policy_collections_members_update`
	reject := `CREATE TRIGGER reject_collection_repair BEFORE INSERT ON schema_migration_progress WHEN NEW.component='collections_remix_origins_backfill' BEGIN SELECT RAISE(ABORT,'reject_collection_repair'); END`
	allow := `DROP TRIGGER reject_collection_repair`
	if store.DialectOf(db) == store.Postgres {
		drop += " ON collections_members"
		reject = `ALTER TABLE schema_migration_progress ADD CONSTRAINT reject_collection_repair CHECK (component <> 'collections_remix_origins_backfill')`
		allow = `ALTER TABLE schema_migration_progress DROP CONSTRAINT reject_collection_repair`
	}
	for _, q := range []string{
		`INSERT INTO collections_specs(id,spec_json,build_hash) VALUES(876,'{}','kept')`,
		drop,
		`ALTER TABLE collections_members DROP COLUMN origins_json`,
		`DELETE FROM schema_migrations WHERE component IN ('collections_remix','collections_remix_origins_backfill')`,
		reject,
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Migrate(t.Context(), db); err == nil || !strings.Contains(err.Error(), "reject_collection_repair") {
		t.Fatalf("expected injected repair failure, got %v", err)
	}
	var recorded int
	if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM schema_migrations WHERE component='collections_remix'`).Scan(&recorded); err != nil || recorded != 0 {
		t.Fatalf("failed repair was recorded: %d %v", recorded, err)
	}
	if _, err := db.ExecContext(t.Context(), `SELECT origins_json FROM collections_members`); err == nil {
		t.Fatal("column addition was not rolled back")
	}
	if _, err := db.ExecContext(t.Context(), allow); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
}
