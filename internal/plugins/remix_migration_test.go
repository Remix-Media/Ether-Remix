package plugins

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

// Build the actual pre-0.4.2 schema before rolling back older Remix or
// Ether versions. Resetting the ledger alone leaves PostgreSQL triggers
// that did not exist in those releases.
func openBefore042(t *testing.T) *sql.DB {
	t.Helper()
	ctx := store.WithMigrationCeiling(t.Context(), map[string]int{"plugins": 17})
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestRemixPluginUpgradePreservesSettings(t *testing.T) {
	ctx := context.Background()
	db := openBefore042(t)
	// Recreate the previously shipped Remix v12 schema with existing data.
	for _, q := range []string{
		`ALTER TABLE plugins_installed DROP COLUMN package_revision`,
		`ALTER TABLE plugins_installed DROP COLUMN replace_libraries`,
		`ALTER TABLE plugins_calls DROP COLUMN failure_json`,
		`DELETE FROM schema_migrations WHERE component='plugins' AND version>=14`,
		`DELETE FROM schema_migrations WHERE component='plugins' AND version=13`,
		`INSERT INTO plugins_installed(id,name,version,manifest,installed_at,updated_at,manifest_refresh_hours) VALUES('upgrade','Upgrade','1','{}',1,1,24)`,
		`INSERT INTO plugins_schedule_runs(plugin,call,last_run) VALUES('upgrade','sync',123000)`,
		`INSERT INTO plugins_kv_usage(plugin,byte_count,key_count) VALUES('upgrade',3,1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO plugins_kv(plugin,kkey,value,size) VALUES('upgrade','key',?,3)`, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var failure string
	if err := db.QueryRowContext(ctx, `SELECT failure_json FROM plugins_calls LIMIT 1`).Scan(&failure); err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	st := &storage{db: db, now: time.Now}
	r, err := st.record(ctx, "upgrade")
	if err != nil {
		t.Fatal(err)
	}
	if r.ManifestRefreshHours != 24 || r.ReplaceLibraries {
		t.Fatalf("settings after upgrade: %+v", r)
	}
	r.ReplaceLibraries = true
	if err := st.upsert(ctx, r); err != nil {
		t.Fatal(err)
	}
	r, err = st.record(ctx, "upgrade")
	if err != nil || !r.ReplaceLibraries || r.ManifestRefreshHours != 24 {
		t.Fatalf("settings after update: %+v, %v", r, err)
	}
	at, err := st.scheduleLastRun(ctx, "upgrade", "sync")
	if err != nil || at.UnixMilli() != 123000 {
		t.Fatalf("schedule: %v, %v", at, err)
	}
	usage, err := st.kvUsage(ctx, "upgrade")
	if err != nil || usage.Keys != 1 || usage.Bytes != 3+KVKeyChargeBytes {
		t.Fatalf("usage: %+v, %v", usage, err)
	}
	var value []byte
	if err := db.QueryRowContext(ctx, `SELECT value FROM plugins_kv WHERE plugin='upgrade' AND kkey='key'`).Scan(&value); err != nil || string(value) != "abc" {
		t.Fatalf("KV value: %q, %v", value, err)
	}
}

// Model the shipped upstream schemas, whose migration numbers overlap Remix.
func TestEtherPluginUpgradePreservesSettings(t *testing.T) {
	for _, version := range []int{10, 11, 12, 13, 14, 15} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			ctx := context.Background()
			db := openBefore042(t)
			exec := func(q string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, q, args...); err != nil {
					t.Fatal(err)
				}
			}
			exec(`ALTER TABLE plugins_installed DROP COLUMN manifest_refresh_hours`)
			if version < 15 {
				exec(`ALTER TABLE plugins_installed DROP COLUMN package_revision`)
			}
			exec(`DELETE FROM schema_migrations WHERE component='plugins' AND version>?`, version)
			if version < 13 {
				exec(`ALTER TABLE plugins_calls DROP COLUMN failure_json`)
			}
			if version < 12 {
				exec(`ALTER TABLE plugins_installed DROP COLUMN replace_libraries`)
			}
			if version < 11 {
				exec(`DROP TABLE plugins_kv_usage`)
			}
			exec(`INSERT INTO plugins_installed(id,name,version,manifest,installed_at,updated_at) VALUES('ether','Ether','1','{}',1,1)`)
			exec(`INSERT INTO plugins_settings(plugin,settings) VALUES('ether','{"channels":["manual-iptv"]}')`)
			exec(`INSERT INTO plugins_schedule_runs(plugin,call,last_run) VALUES('ether','sync',987000)`)
			exec(`INSERT INTO plugins_kv(plugin,kkey,value,size) VALUES('ether','key',?,3)`, []byte("abc"))
			exec(`INSERT INTO plugins_calls(plugin,route,method,status,ms,created) VALUES('ether','sync','GET',200,1,123)`)
			if version >= 11 {
				exec(`INSERT INTO plugins_kv_usage(plugin,byte_count,key_count) VALUES('ether',3,1)`)
			}
			if version >= 12 {
				exec(`UPDATE plugins_installed SET replace_libraries=1`)
			}
			if version >= 13 {
				exec(`UPDATE plugins_calls SET failure_json='{"kind":"kept"}'`)
			}
			for range 2 {
				if err := store.Migrate(ctx, db); err != nil {
					t.Fatal(err)
				}
			}
			st := &storage{db: db, now: time.Now}
			r, err := st.record(ctx, "ether")
			if err != nil || r.ManifestRefreshHours != 1 || r.ReplaceLibraries != (version >= 12) {
				t.Fatalf("record: %+v, %v", r, err)
			}
			at, err := st.scheduleLastRun(ctx, "ether", "sync")
			if err != nil || at.UnixMilli() != 987000 {
				t.Fatalf("schedule: %v, %v", at, err)
			}
			var settings, failure string
			if err := db.QueryRowContext(ctx, `SELECT settings FROM plugins_settings WHERE plugin='ether'`).Scan(&settings); err != nil || settings != `{"channels":["manual-iptv"]}` {
				t.Fatalf("settings: %q, %v", settings, err)
			}
			if err := db.QueryRowContext(ctx, `SELECT failure_json FROM plugins_calls WHERE plugin='ether'`).Scan(&failure); err != nil {
				t.Fatal(err)
			}
			if version >= 13 && failure != `{"kind":"kept"}` {
				t.Fatalf("failure lost: %q", failure)
			}
			usage, err := st.kvUsage(ctx, "ether")
			if err != nil || usage.Keys != 1 || usage.Bytes != 3+KVKeyChargeBytes {
				t.Fatalf("usage: %+v, %v", usage, err)
			}
		})
	}
}
