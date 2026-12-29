package plugins

import (
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

func TestScheduleMigrationPreservesUnixMilliseconds(t *testing.T) {
	for _, layout := range []string{"before-schedules", "existing", "existing-before-seed"} {
		t.Run(layout, func(t *testing.T) {
			ctx := t.Context()
			db := store.OpenTest(t)
			exec := func(q string) {
				t.Helper()
				if _, err := db.ExecContext(ctx, q); err != nil {
					t.Fatal(err)
				}
			}
			exec(`DELETE FROM schema_migrations WHERE component='plugins_schedule_remix'`)
			if layout == "before-schedules" {
				exec(`DROP TABLE plugins_schedule_runs`)
			} else {
				if store.DialectOf(db) == store.Postgres {
					exec(`ALTER TABLE plugins_schedule_runs ALTER COLUMN last_run TYPE INTEGER`)
				}
				exec(`INSERT INTO plugins_schedule_runs(plugin,call,last_run) VALUES('plugin','kept',123000)`)
			}
			if layout != "existing" {
				exec(`DELETE FROM schema_migrations WHERE component='plugins' AND version=11`)
				exec(`INSERT INTO plugins_calls(plugin,route,method,status,ms,created) VALUES('plugin','seeded','GET',200,1,1795000000)`)
			}
			for range 2 {
				if err := store.Migrate(ctx, db); err != nil {
					t.Fatal(err)
				}
			}
			st := &storage{db: db}
			check := func(call string, want int64) {
				t.Helper()
				got, err := st.scheduleLastRun(ctx, "plugin", call)
				if err != nil || got.UnixMilli() != want {
					t.Fatalf("%s: last_run=%d want %d err=%v", call, got.UnixMilli(), want, err)
				}
			}
			if layout != "before-schedules" {
				check("kept", 123000)
			}
			if layout != "existing" {
				check("seeded", 1795000000000)
			}
			at := time.UnixMilli(1795000000123)
			if err := st.markScheduleRun(ctx, "plugin", "kept", at); err != nil {
				t.Fatal(err)
			}
			check("kept", at.UnixMilli())
		})
	}
}
