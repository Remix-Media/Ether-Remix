package plexwatch

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/store"
)

func TestPMSUpgradeFromBothV6Layouts(t *testing.T) {
	for _, upstream := range []bool{false, true} {
		name := "Remix"
		if upstream {
			name = "Ether"
		}
		t.Run(name, func(t *testing.T) {
			db := store.OpenTest(t)
			exec := func(q string) {
				t.Helper()
				if _, err := db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			exec("DELETE FROM schema_migrations WHERE component='plexwatch_pms' AND version IN (7,11)")
			exec("ALTER TABLE plexwatch_pms_viewer DROP COLUMN in_boundary")
			if upstream {
				exec("ALTER TABLE plexwatch_pms_viewer DROP COLUMN in_library_section")
				exec("ALTER TABLE plexwatch_pms_viewer DROP COLUMN in_library_start")
			} else {
				exec("DROP INDEX plexwatch_pms_sent_retry")
				exec("ALTER TABLE plexwatch_pms DROP COLUMN held_capped")
				exec("ALTER TABLE plexwatch_pms_sent DROP COLUMN retry_at")
			}
			exec("INSERT INTO plexwatch_pms(id,name,base_url,token,machine_id) VALUES(1,'server','','','machine')")
			if upstream {
				exec("UPDATE plexwatch_pms SET held_capped=1")
			}
			for range 2 {
				if err := store.Migrate(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				var held int
				if err := db.QueryRow("SELECT held_capped FROM plexwatch_pms WHERE machine_id='machine'").Scan(&held); err != nil || (held == 1) != upstream {
					t.Fatalf("held=%d err=%v", held, err)
				}
				exec("SELECT in_boundary,in_library_start,in_library_section FROM plexwatch_pms_viewer")
				exec("SELECT retry_at FROM plexwatch_pms_sent")
			}
		})
	}
}
