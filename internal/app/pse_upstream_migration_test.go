package app

import (
	"context"
	"github.com/braedonsaunders/ether/internal/store"
	"testing"
)

// Reopen a database carrying the published Remix migration numbers. Incoming
// migrations must still run and must not re-add the fork's existing columns.
func TestRemixUpgradeKeepsPublishedMigrations(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DROP TABLE plugins_schedule_runs`)
	exec(`DELETE FROM schema_migrations WHERE (component='plugins' AND version=11) OR (component='collections' AND version=10)`)
	exec(`INSERT INTO plugins_installed(id,name,version,manifest,source_kind,installed_at,updated_at,manifest_refresh_hours) VALUES('upgrade-test','Upgrade','1','{}','url',1,1,24)`)
	exec(`INSERT INTO plugins_calls(plugin,route,method,status,ms,created) VALUES('upgrade-test','scheduled','GET',200,1,123)`)
	exec(`INSERT INTO collections_specs(id,spec_json,build_hash) VALUES(987654,'{}','kept')`)
	exec(`INSERT INTO collections_members(spec_id,pos,key,shared,origins_json) VALUES(987654,0,1000000000000001,1,'["local"]')`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var hours, last int64
	if err := db.QueryRowContext(ctx, `SELECT manifest_refresh_hours FROM plugins_installed WHERE id='upgrade-test'`).Scan(&hours); err != nil || hours != 24 {
		t.Fatalf("manifest interval %d: %v", hours, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT last_run FROM plugins_schedule_runs WHERE plugin='upgrade-test' AND call='scheduled'`).Scan(&last); err != nil || last != 123000 {
		t.Fatalf("schedule migration %d: %v", last, err)
	}
	var origins, hash string
	if err := db.QueryRowContext(ctx, `SELECT origins_json FROM collections_members WHERE spec_id=987654`).Scan(&origins); err != nil || origins != `["local"]` {
		t.Fatalf("origins %q: %v", origins, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT build_hash FROM collections_specs WHERE id=987654`).Scan(&hash); err != nil || hash != "kept" {
		t.Fatalf("collection %q: %v", hash, err)
	}
	var versions int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE (component='plugins' AND version IN (7,11)) OR (component='collections' AND version IN (9,10))`).Scan(&versions); err != nil || versions != 4 {
		t.Fatalf("versions %d: %v", versions, err)
	}
}

func TestEtherPluginMigrationPreservesManualIPTV(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	const channel = `{"id":"manual-iptv","name":"Manual IPTV","url":"https://example.invalid/live.m3u8"}`
	const source = `{"id":"manual-source","name":"Manual source"}`
	for _, q := range []string{
		`ALTER TABLE plugins_installed DROP COLUMN manifest_refresh_hours`,
		`DELETE FROM schema_migrations WHERE component='plugins' AND version>13`,
		`INSERT INTO livetv_sources(id,data) VALUES('manual-source','` + source + `')`,
		`INSERT INTO livetv_channels(id,data) VALUES('manual-iptv','` + channel + `')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, err = store.Open(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		for table, want := range map[string]string{"livetv_sources": source, "livetv_channels": channel} {
			var got string
			if err := db.QueryRowContext(ctx, "SELECT data FROM "+table+" WHERE id LIKE 'manual-%'").Scan(&got); err != nil || got != want {
				db.Close()
				t.Fatalf("%s: %q, %v", table, got, err)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// Reuse the component numbers published before Ether 0.4.2, including
// the last Libnup migration. Reopening must keep those rows intact.
func TestRemix042UpgradeKeepsLibnup(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	old := store.WithMigrationCeiling(ctx, map[string]int{"debrid": 10, "plugins": 17, "plexwatch_pms": 11, "collections_remix": 2})
	db, err := store.Open(old, dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO libnup_jobs(account,release_key,metadata,snapshot,created_at,file_id,source_key,owned) VALUES ('sample','film','{}','{}',1,'42','folder',1)`)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM libnup_jobs WHERE account='sample' AND file_id='42' AND source_key='folder' AND owned=1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("migrated Libnup rows = %d, err=%v", n, err)
	}
	for _, query := range []string{
		`SELECT remove_lookup_at FROM debrid_claims LIMIT 0`,
		`SELECT book_token FROM libnup_submissions LIMIT 0`,
		`SELECT title_key FROM libnup_jobs LIMIT 0`,
		`SELECT title_key FROM debrid_storage_fallbacks LIMIT 0`,
		`SELECT package_revision,marketplace_id,update_marketplace_id,source_scope FROM plugins_installed LIMIT 0`,
		`SELECT origins_json,sort_key FROM collections_members LIMIT 0`,
	} {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
}
