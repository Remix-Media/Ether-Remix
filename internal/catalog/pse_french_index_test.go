package catalog_test

import (
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/frenchcat"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestFrenchReleaseIndexUpgrade(t *testing.T) {
	db := store.OpenTest(t)
	if store.DialectOf(db) != store.SQLite {
		t.Skip("SQLite only")
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Reconstituer l’index de la version 14 avec des releases déjà présentes.
	exec("DROP INDEX pse_releases_title")
	exec("CREATE INDEX pse_releases_title ON pse_releases(title_key)")
	exec("DELETE FROM schema_migrations WHERE component='pse_releases' AND version=15")
	for i, lang := range []string{"english", "english,multi", "french", "notfrench", "english"} {
		key := core.ShowKey(int64(i))
		if i == 4 {
			key = core.ShowKey(1)
		}
		exec(`INSERT INTO pse_releases(id,title_key,media_type,source_id,source_name,name,languages,first_seen,last_seen)
 VALUES(?,?,'show','test','test','test',?,1,1)`, i, key, lang)
	}
	settings := frenchcat.Settings{Enabled: true, Types: map[core.MediaType]bool{core.TypeShow: true}, Releases: []string{"french", "multi"}}
	where, args := settings.SQL(store.DialectOf(db), "t.key", "t.type", core.TypeShow, 0, false)
	query := "SELECT " + where + " FROM (SELECT ? AS key) t"
	check := func() {
		t.Helper()
		for i, want := range []bool{false, true, true, false} {
			var got bool
			if err := db.QueryRow(query, append(args, core.ShowKey(int64(i)))...).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("show %d: got %t, want %t", i, got, want)
			}
		}
	}
	check()
	if err := store.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	check()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, append(args, core.ShowKey(1))...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(plan, "\n"), "USING COVERING INDEX pse_releases_title (title_key=?)") {
		t.Fatalf("expected covering lookup: %v", plan)
	}
}
