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
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles(key INTEGER PRIMARY KEY, language TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatal(err)
	}
	fr, vost := core.MovieKey(1), core.MovieKey(2)
	st := releasedb.New(releasedb.Deps{DB: db}).Store()
	if _, err := st.ReplaceSourceTitles(t.Context(), "s", []releasedb.SourceTitle{{Key: fr, Releases: 1, FR: 1}, {Key: vost, Releases: 1, VOSTFR: 1}}); err != nil {
		t.Fatal(err)
	}
	s := Settings{Enabled: true, Releases: []string{"french", "multi"}, Types: map[core.MediaType]bool{core.TypeMovie: true}}
	clause, args := s.SQL("t.key", "t.type", core.TypeMovie, 0, false)
	for key, want := range map[core.RatingKey]bool{fr: true, vost: false, core.MovieKey(3): false} {
		var got bool
		all := append([]any{int64(key)}, args...)
		if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM (SELECT ? AS key) t WHERE `+clause+`)`, all...).Scan(&got); err != nil || got != want {
			t.Fatalf("clé %d : %v (attendu %v) %v", key, got, want, err)
		}
	}
	// Étiquette inexprimable : seule la branche des releases copiées reste.
	s.Releases = []string{"vfq"}
	clause, _ = s.SQL("t.key", "t.type", core.TypeMovie, 0, false)
	if releasedb.SourceTitlesLangSQL("t.key", s.Releases) != "" || len(clause) == 0 {
		t.Fatal("vfq ne doit pas passer par le résumé")
	}
}
