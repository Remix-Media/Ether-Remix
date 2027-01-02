package releasedb

import (
	"context"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func newTitlesStore(t *testing.T) *Store {
	t.Helper()
	return New(Deps{DB: store.OpenTest(t)}).Store()
}

func titlesOf(t *testing.T, st *Store, source string) map[core.RatingKey]SourceTitle {
	t.Helper()
	out := map[core.RatingKey]SourceTitle{}
	rows, err := st.db.Query(`SELECT title_key,releases,fr,multi,vostfr FROM pse_source_titles WHERE source_id=?`, source)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k int64
		var r SourceTitle
		if err := rows.Scan(&k, &r.Releases, &r.FR, &r.Multi, &r.VOSTFR); err != nil {
			t.Fatal(err)
		}
		r.Key = core.RatingKey(k)
		out[r.Key] = r
	}
	return out
}

func TestSourceTitlesUpgrade(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenMemory(store.WithMigrationCeiling(ctx, map[string]int{"pse_source_titles": 1}))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	old := SourceTitle{Key: 42, Releases: 3, FR: 2}
	if _, err := db.ExecContext(ctx, `INSERT INTO pse_source_titles(title_key,source_id,releases,fr) VALUES(?,'src',?,?)`, old.Key, old.Releases, old.FR); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	st := NewStore(db)
	show := SourceTitle{Key: core.ShowKey(42), Releases: 1, VOSTFR: 1}
	if n, err := st.ReplaceSourceTitles(ctx, "src", []SourceTitle{old, show}); err != nil || n != 1 {
		t.Fatalf("migration des résumés : %d écriture(s), %v", n, err)
	}
	if got := titlesOf(t, st, "src"); len(got) != 2 || got[old.Key] != old || got[show.Key] != show {
		t.Fatalf("résumés après migration : %+v", got)
	}
}

func TestReplaceSourceTitles(t *testing.T) {
	ctx := context.Background()
	st := newTitlesStore(t)
	a, b, c := core.MovieKey(1), core.MovieKey(2), core.ShowKey(3)
	if n, err := st.ReplaceSourceTitles(ctx, "autre", []SourceTitle{{Key: a, Releases: 9, FR: 9}}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	first := []SourceTitle{{Key: a, Releases: 2, FR: 2}, {Key: b, Releases: 1, Multi: 1}}
	if n, err := st.ReplaceSourceTitles(ctx, "src", first); err != nil || n != 2 {
		t.Fatalf("insertion : %d %v", n, err)
	}
	// Identique : aucune écriture.
	if n, err := st.ReplaceSourceTitles(ctx, "src", first); err != nil || n != 0 {
		t.Fatalf("idempotence : %d %v", n, err)
	}
	// a mis à jour, b retiré, c ajouté : 3 écritures.
	next := []SourceTitle{{Key: a, Releases: 3, FR: 2, Multi: 1}, {Key: c, Releases: 4, VOSTFR: 4}}
	if n, err := st.ReplaceSourceTitles(ctx, "src", next); err != nil || n != 3 {
		t.Fatalf("diff : %d %v", n, err)
	}
	got := titlesOf(t, st, "src")
	if len(got) != 2 || got[a] != next[0] || got[c] != next[1] {
		t.Fatalf("part de la source : %+v", got)
	}
	if o := titlesOf(t, st, "autre"); len(o) != 1 || o[a].Releases != 9 {
		t.Fatalf("l'autre source a bougé : %+v", o)
	}
	if n, rel, err := st.CountSourceTitles(ctx, "src"); err != nil || n != 2 || rel != 7 {
		t.Fatal(n, rel, err)
	}
	if err := st.ClearSourceTitles(ctx, "src"); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := st.CountSourceTitles(ctx, "src"); n != 0 {
		t.Fatal("part non vidée")
	}
	if n, _, _ := st.CountSourceTitles(ctx, "autre"); n != 1 {
		t.Fatal("l'autre source a été vidée")
	}
}

// visibleBy exécute pour de vrai une condition SQL sur une clé de titre.
func visibleBy(t *testing.T, st *Store, clause string, args []any, key core.RatingKey) bool {
	t.Helper()
	var ok bool
	all := append([]any{int64(key)}, args...)
	if err := st.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM (SELECT CAST(? AS BIGINT) AS key) t WHERE `+clause+`)`, all...).Scan(&ok); err != nil {
		t.Fatalf("%s : %v", clause, err)
	}
	return ok
}

func TestSourceTitlesLangSQL(t *testing.T) {
	ctx := context.Background()
	st := newTitlesStore(t)
	fr, multi, vost, none := core.MovieKey(1), core.MovieKey(2), core.MovieKey(3), core.MovieKey(4)
	if _, err := st.ReplaceSourceTitles(ctx, "s", []SourceTitle{
		{Key: fr, Releases: 1, FR: 1}, {Key: multi, Releases: 1, Multi: 1}, {Key: vost, Releases: 1, VOSTFR: 1}, {Key: none, Releases: 5},
	}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		langs []string
		want  map[core.RatingKey]bool
	}{
		{[]string{"french"}, map[core.RatingKey]bool{fr: true}},
		{[]string{"french", "multi"}, map[core.RatingKey]bool{fr: true, multi: true}},
		{[]string{"vostfr"}, map[core.RatingKey]bool{vost: true}},
		{[]string{"french", "multi", "vostfr"}, map[core.RatingKey]bool{fr: true, multi: true, vost: true}},
	}
	for _, c := range cases {
		clause := SourceTitlesLangSQL("t.key", c.langs)
		if clause == "" {
			t.Fatalf("%v : condition vide", c.langs)
		}
		for _, k := range []core.RatingKey{fr, multi, vost, none} {
			if got := visibleBy(t, st, clause, nil, k); got != c.want[k] {
				t.Fatalf("%v clé %d : %v", c.langs, k, got)
			}
		}
	}
	// Étiquettes inexprimables : ignorées ; sans aucune étiquette utilisable, la condition est vide.
	for _, langs := range [][]string{{"vfq"}, {"english"}, nil} {
		if got := SourceTitlesLangSQL("t.key", langs); got != "" {
			t.Fatalf("%v : condition attendue vide, %q", langs, got)
		}
	}
	if clause := SourceTitlesLangSQL("t.key", []string{"french", "vfq"}); clause == "" || strings.Contains(clause, "multi") {
		t.Fatalf("french+vfq : seule la colonne fr est attendue, %q", clause)
	}
}

func TestSourceTitlesPlayableSQL(t *testing.T) {
	ctx := context.Background()
	st := newTitlesStore(t)
	onlyFR, onlyMulti, both, vost := core.MovieKey(1), core.MovieKey(2), core.MovieKey(3), core.MovieKey(4)
	if _, err := st.ReplaceSourceTitles(ctx, "s", []SourceTitle{
		{Key: onlyFR, Releases: 2, FR: 2},
		{Key: onlyMulti, Releases: 3, Multi: 3},
		{Key: both, Releases: 2, FR: 1, Multi: 1}, // un même hash compte dans les deux : MAX = 1, jamais 2
		{Key: vost, Releases: 2, VOSTFR: 2},
	}); err != nil {
		t.Fatal(err)
	}
	check := func(f Filter, min int, want map[core.RatingKey]bool) {
		t.Helper()
		clause, args := sourceTitlesPlayableSQL(st.db, "t.key", f, min)
		if clause == "" {
			t.Fatalf("%+v : condition vide", f)
		}
		for _, k := range []core.RatingKey{onlyFR, onlyMulti, both, vost} {
			if got := visibleBy(t, st, clause, args, k); got != want[k] {
				t.Fatalf("%+v min %d clé %d : %v", f, min, k, got)
			}
		}
	}
	check(Filter{Languages: []string{"french"}}, 2, map[core.RatingKey]bool{onlyFR: true})
	check(Filter{Languages: []string{"french", "multi"}}, 2, map[core.RatingKey]bool{onlyFR: true, onlyMulti: true})
	check(Filter{Languages: []string{"french", "multi"}}, 1, map[core.RatingKey]bool{onlyFR: true, onlyMulti: true, both: true})
	check(Filter{Languages: []string{"vostfr"}}, 2, map[core.RatingKey]bool{vost: true})
	check(Filter{}, 3, map[core.RatingKey]bool{onlyMulti: true})
	check(Filter{}, 2, map[core.RatingKey]bool{onlyFR: true, onlyMulti: true, both: true, vost: true})
	// Les lignes d'une ancienne API n'ont aucun compteur technique.
	check(Filter{Languages: []string{"french"}, MinHeight: 1080}, 1, nil)
	check(Filter{Languages: []string{"french"}, MaxHeight: 720}, 1, nil)
	check(Filter{Languages: []string{"french"}, VideoCodecs: []string{"hevc"}}, 1, nil)
	check(Filter{Languages: []string{"french"}, CachedOnly: true}, 1, nil)
	check(Filter{CachedOnly: true}, 1, nil)
	for _, f := range []Filter{
		{Languages: []string{"vfq"}},
		{Languages: []string{"vff"}, MinHeight: 1080},
		{VideoCodecs: []string{"inconnu"}},
		{MinHeight: 1080, MaxHeight: 720},
	} {
		if clause, args := sourceTitlesPlayableSQL(st.db, "t.key", f, 1); clause != "" || args != nil {
			t.Fatalf("%+v : condition attendue vide, %q", f, clause)
		}
	}
}

// Un titre présent seulement dans pse_source_titles devient visible par
// PlayableSQL ; sans résumé, il ne l'est pas.
func TestPlayableSQLSeesSourceTitles(t *testing.T) {
	ctx := context.Background()
	st := newTitlesStore(t)
	key, other := core.MovieKey(10), core.MovieKey(11)
	p := NewPlayable(2, "lang=fr", false)
	clause, args := p.PlayableSQL(st.db, "t.key", false)
	if visibleBy(t, st, clause, args, key) {
		t.Fatal("visible sans résumé")
	}
	if _, err := st.ReplaceSourceTitles(ctx, "s", []SourceTitle{{Key: key, Releases: 2, FR: 2}, {Key: other, Releases: 1, FR: 1}}); err != nil {
		t.Fatal(err)
	}
	if !visibleBy(t, st, clause, args, key) {
		t.Fatal("titre résumé invisible")
	}
	if visibleBy(t, st, clause, args, other) {
		t.Fatal("seuil min ignoré")
	}
	// Filtre que le résumé ne sait pas exprimer : il ne rend rien visible.
	clause, args = NewPlayable(1, "lang=fr;cached=1", false).PlayableSQL(st.db, "t.key", false)
	if visibleBy(t, st, clause, args, key) {
		t.Fatal("le résumé ne connaît pas le cache")
	}
	if err := st.ClearSourceTitles(ctx, "s"); err != nil {
		t.Fatal(err)
	}
	clause, args = p.PlayableSQL(st.db, "t.key", false)
	if visibleBy(t, st, clause, args, key) {
		t.Fatal("encore visible après effacement")
	}
}
