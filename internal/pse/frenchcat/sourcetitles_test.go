package frenchcat

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/store"
)

// Un titre résumé par une source sans copie de releases compte pour le filtre français.
func TestSQLSeesSourceTitles(t *testing.T) {
	db := store.OpenTest(t)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles(key BIGINT PRIMARY KEY, language TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatal(err)
	}
	fr, vost := core.MovieKey(1), core.MovieKey(2)
	st := releasedb.New(releasedb.Deps{DB: db}).Store()
	if _, err := st.ReplaceSourceTitles(t.Context(), "s", []releasedb.SourceTitle{{Key: fr, Releases: 1, FR: 1}, {Key: vost, Releases: 1, VOSTFR: 1}}); err != nil {
		t.Fatal(err)
	}
	s := Settings{Enabled: true, Releases: []string{"french", "multi"}, Types: map[core.MediaType]bool{core.TypeMovie: true}}
	if _, err := db.Exec(`INSERT INTO pse_releases(id,title_key,media_type,source_id,source_name,name,languages,first_seen,last_seen)
		VALUES ('ca',?,'movie','s','s','MULTi.CA','multi',1,1),
		       ('fr',?,'movie','s','s','Film.MULTi.CANAL','multi',1,1)`, core.MovieKey(4), core.MovieKey(5)); err != nil {
		t.Fatal(err)
	}
	clause, args := s.SQL(store.DialectOf(db), "t.key", "t.type", core.TypeMovie, 0, false)
	for key, want := range map[core.RatingKey]bool{fr: true, vost: false, core.MovieKey(3): false, core.MovieKey(4): false, core.MovieKey(5): true} {
		var got bool
		all := append([]any{int64(key)}, args...)
		if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM (SELECT CAST(? AS BIGINT) AS key) t WHERE `+clause+`)`, all...).Scan(&got); err != nil || got != want {
			t.Fatalf("clé %d : %v (attendu %v) %v", key, got, want, err)
		}
	}
	// Étiquette inexprimable : seule la branche des releases copiées reste.
	s.Releases = []string{"vfq"}
	clause, _ = s.SQL(store.DialectOf(db), "t.key", "t.type", core.TypeMovie, 0, false)
	if releasedb.SourceTitlesLangSQL("t.key", s.Releases) != "" || len(clause) == 0 {
		t.Fatal("vfq ne doit pas passer par le résumé")
	}
}
