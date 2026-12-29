package localmedia

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestKnownSQLVideoAccess(t *testing.T) {
	db := store.OpenTest(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO pse_local_roots VALUES('r','r','/r','video')")
	exec("INSERT INTO pse_media_sources(id,owner_user_id) VALUES('local:r',1)")
	exec("INSERT INTO pse_media_shares VALUES('local:r',2)")
	for _, k := range []core.RatingKey{core.MovieKey(1), core.EpisodeKey(10, 0, 0), core.EpisodeKey(12, 999, 9999), core.ShowKey(15), core.EpisodeKey(99999999, 999, 9999)} {
		exec("INSERT INTO pse_local_files(root_id,path,kind,size,modified,data,title_key) VALUES('r',?,'video',1,1,'',?)", k.String(), k)
	}
	exec("INSERT INTO pse_local_files(root_id,path,kind,size,modified,data,title_key) VALUES('r','audio','audio',1,1,'',?)", core.EpisodeKey(11, 1, 1))
	check := func(k core.RatingKey, want bool, viewer ...int64) {
		t.Helper()
		var got bool
		if err := db.QueryRow("SELECT "+KnownSQL("t.key", viewer...)+" FROM (SELECT CAST(? AS BIGINT) AS key) t", k).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("key=%d viewer=%v got %v want %v", k, viewer, got, want)
		}
	}
	for _, k := range []core.RatingKey{core.MovieKey(1), core.ShowKey(10), core.ShowKey(12), core.ShowKey(15), core.ShowKey(99999999), core.EpisodeKey(10, 0, 0)} {
		check(k, true)
		check(k, true, 1)
		check(k, true, 2)
		check(k, false, 0)
		check(k, false, 3)
	}
	for _, k := range []core.RatingKey{core.ShowKey(9), core.ShowKey(11), core.ShowKey(13), core.ShowKey(100000000), core.LocalKey(1), core.EpisodeKey(10, 1, 1)} {
		check(k, false, 1)
	}
	exec("DELETE FROM pse_media_shares WHERE viewer_id=2")
	check(core.ShowKey(10), false, 2)
	exec("UPDATE pse_media_sources SET shared_all=1 WHERE id='local:r'")
	check(core.ShowKey(10), true, 3)
}

func TestKnownSQLIndexedEpisodeRange(t *testing.T) {
	db := store.OpenTest(t)
	if store.DialectOf(db) != store.SQLite {
		t.Skip("EXPLAIN QUERY PLAN is SQLite-specific")
	}
	// Avec une seule racine et beaucoup d’épisodes, ANALYZE révélait un
	// parcours complet des fichiers locaux pour chaque titre du catalogue.
	for _, q := range []string{
		"INSERT INTO pse_local_roots VALUES('r','r','/r','video')",
		"INSERT INTO pse_media_sources(id,owner_user_id) VALUES('local:r',1)",
		`WITH RECURSIVE seq(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM seq WHERE x<1000)
		 INSERT INTO pse_local_files(root_id,path,kind,size,modified,data,title_key)
		 SELECT 'r', 'episode-'||x, 'video', 1, 1, '', 4000000000000000+x*10000000+10001 FROM seq`,
		"ANALYZE",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	checkVideoLookups(t, db)
}

func TestKnownSQLAudioAndVideoAfterAnalyze(t *testing.T) {
	db := store.OpenTest(t)
	if store.DialectOf(db) != store.SQLite {
		t.Skip("SQLite migration")
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Repartir du schéma précédent avec uniquement de la musique (#358).
	exec("DROP INDEX IF EXISTS pse_local_files_video_key")
	exec("DELETE FROM schema_migrations WHERE component='pse_local_media' AND version=2")
	exec("INSERT INTO pse_local_roots VALUES('a','a','/a','audio')")
	exec("INSERT INTO pse_media_sources(id,owner_user_id) VALUES('local:a',1)")
	exec(`WITH RECURSIVE seq(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM seq WHERE x<11134)
		INSERT INTO pse_local_files(root_id,path,kind,size,modified,data)
		SELECT 'a','track-'||x,'audio',1,1,'{}' FROM seq`)
	exec("ANALYZE")
	if err := store.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	exec("ANALYZE")
	checkVideoLookups(t, db)

	exec("INSERT INTO pse_local_roots VALUES('v','v','/v','video')")
	exec("INSERT INTO pse_media_sources(id,owner_user_id) VALUES('local:v',1)")
	exec("INSERT INTO pse_local_files(root_id,path,kind,size,modified,data,title_key) VALUES('v','movie','video',1,1,'{}',?)", core.MovieKey(42))
	exec(`WITH RECURSIVE seq(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM seq WHERE x<1000)
		INSERT INTO pse_local_files(root_id,path,kind,size,modified,data,title_key)
		SELECT 'v','episode-'||x,'video',1,1,'{}',?+x*10000000 FROM seq`, core.EpisodeKey(0, 1, 1))
	exec("ANALYZE")
	checkVideoLookups(t, db)
	var tracks int
	if err := db.QueryRow("SELECT COUNT(*) FROM pse_local_files WHERE kind='audio' AND title_key=0").Scan(&tracks); err != nil || tracks != 11134 {
		t.Fatalf("tracks=%d err=%v", tracks, err)
	}
	for _, k := range []core.RatingKey{0, core.MovieKey(42), core.ShowKey(8), core.EpisodeKey(8, 1, 1), core.ShowKey(1001)} {
		for _, viewer := range []int64{1, 2} {
			want := viewer == 1 && k != 0 && k != core.ShowKey(1001)
			var got bool
			if err := db.QueryRow("SELECT "+KnownSQL("t.key", viewer)+" FROM (SELECT ? AS key) t", k).Scan(&got); err != nil || got != want {
				t.Fatalf("viewer=%d key=%d got=%t want=%t err=%v", viewer, k, got, want, err)
			}
		}
	}
}

func checkVideoLookups(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN SELECT COUNT(*) FROM (SELECT 1 AS key) t WHERE " + KnownSQL("t.key", 1))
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
	// SQLite peut préférer l’index général si toutes les lignes sont des
	// vidéos. Dans les deux cas, vérifier les bornes des deux recherches.
	var exact, episodes bool
	for _, detail := range plan {
		if strings.HasPrefix(detail, "SEARCH lf ") {
			exact = exact || strings.Contains(detail, "(title_key=?)")
			episodes = episodes || strings.Contains(detail, "(title_key>? AND title_key<?)")
		}
	}
	if !exact || !episodes {
		t.Fatalf("missing bounded video lookups: %v", plan)
	}
}
