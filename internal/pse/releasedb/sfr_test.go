package releasedb

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

type sfrFake struct {
	rows           []sfrRow
	since          []int64
	asked          [][]int64
	titlesErr      error
	onTitles       func()
	packReads      []string
	packsFailFrom  string
	cacheAvailable bool
}

func (f *sfrFake) hasDebridCache() bool { return f.cacheAvailable }

func (f *sfrFake) packs(_ context.Context, after string, _ bool, limit int) ([]sfrRow, error) {
	f.packReads = append(f.packReads, after)
	if f.packsFailFrom != "" && after == f.packsFailFrom {
		return nil, errors.New("page indisponible")
	}
	var out []sfrRow
	for _, r := range f.rows {
		if r.ID > after && r.Media == "tv" && slices.Equal(sfrNumbers(r.Seasons), []int{1}) &&
			len(sfrNumbers(r.Episodes)) == 0 && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *sfrFake) close() {}
func (f *sfrFake) page(_ context.Context, after string, since int64, _ bool, limit int) ([]sfrRow, error) {
	f.since = append(f.since, since)
	var out []sfrRow
	for _, r := range f.rows {
		if r.ID > after && r.Stamp >= since && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *sfrFake) titles(_ context.Context, ids []int64, after string, _ bool, limit int) ([]sfrRow, error) {
	f.asked = append(f.asked, ids)
	if f.onTitles != nil {
		f.onTitles()
	}
	if f.titlesErr != nil {
		return nil, f.titlesErr
	}
	var out []sfrRow
	for _, r := range f.rows {
		if r.ID > after && slices.Contains(ids, r.TMDB) && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *sfrFake) wasAsked(id int64) bool {
	return slices.ContainsFunc(f.asked, func(ids []int64) bool { return slices.Contains(ids, id) })
}

func sfrCatalog(t *testing.T, e *freshEnv, typ string, keys ...core.RatingKey) {
	t.Helper()
	if _, err := e.s.st.db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles(key BIGINT PRIMARY KEY,type TEXT,show_tmdb INTEGER,season INTEGER,tmdb_id INTEGER,popularity REAL NOT NULL DEFAULT 0, imdb TEXT NOT NULL DEFAULT '',tvdb INTEGER NOT NULL DEFAULT 0,title TEXT NOT NULL DEFAULT 'Film',original_title TEXT NOT NULL DEFAULT '',english_title TEXT NOT NULL DEFAULT '',year INTEGER NOT NULL DEFAULT 2020,language TEXT NOT NULL DEFAULT ''); CREATE TABLE IF NOT EXISTS catalog_release_names(name TEXT,key BIGINT); CREATE TABLE IF NOT EXISTS catalog_alt_titles(key BIGINT,title TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if _, err := e.s.st.db.Exec(`INSERT INTO catalog_titles(key,type,tmdb_id) VALUES(?,?,?)`, int64(k), typ, int64(k)%sfrTestKeyBase); err != nil {
			t.Fatal(err)
		}
	}
	if typ == "show" {
		if _, err := e.s.st.db.Exec(`UPDATE catalog_titles SET title='Serie' WHERE type='show'`); err != nil {
			t.Fatal(err)
		}
	}
}

// Base qui retrouve l'identifiant TMDB d'une clé de test.
const sfrTestKeyBase = 1_000_000

func sfrUse(e *freshEnv, fake *sfrFake) SFRSettings {
	e.s.openSFR = func(context.Context, string) (sfrReader, error) { return fake, nil }
	return SFRSettings{Enabled: true, URL: "postgres://x"}
}

func TestSFRFirstEpisode(t *testing.T) {
	cases := []struct {
		s, e string
		want bool
	}{{"[1]", "[1]", true}, {"[1]", "[2]", false}, {"[1]", "", true}, {"[1,2]", "[]", true}, {"[2]", "[1]", false}, {"", "", false}}
	for _, c := range cases {
		if got := sfrFirstEpisode(c.s, c.e); got != c.want {
			t.Errorf("%q %q : %v", c.s, c.e, got)
		}
	}
}

func TestSFRCycle(t *testing.T) {
	e := newFreshEnv(t)
	movie := core.MovieKey(42)
	sfrCatalog(t, e, "movie", movie)
	fake := &sfrFake{rows: []sfrRow{
		{ID: "a", Name: "Film.2020.MULTi.VFF.1080p.WEB.x264-GRP", Hash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Media: "movie", TMDB: 42, Stamp: 1000000},
		{ID: "b", Name: "Inconnu.2020.FRENCH.1080p", Hash: "dddddddddddddddddddddddddddddddddddddddd", Media: "movie", TMDB: 7, Stamp: 2000000},
	}}
	e.s.openSFR = func(context.Context, string) (sfrReader, error) { return fake, nil }
	cfg := SFRSettings{Enabled: true, URL: "postgres://x"}
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	rels, err := e.s.st.Releases(e.ctx, movie, Filter{})
	if err != nil || len(rels) != 1 {
		t.Fatalf("releases %v %v", rels, err)
	}
	if rels[0].SourceID != SFRSourceID || len(rels[0].DebridCached) != 0 {
		t.Fatalf("release %+v", rels[0])
	}
	if st := e.s.st.LoadSFRStatus(e.ctx); st.State != "ok" || st.Releases != 1 || st.Titles != 1 {
		t.Fatalf("statut %+v", st)
	}
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if got := fake.since[len(fake.since)-1]; got != 2000000-sfrOverlap {
		t.Fatalf("depuis %d", got)
	}
}

func TestSFRCatchesUpLateTitle(t *testing.T) {
	e := newFreshEnv(t)
	early, late := core.MovieKey(42), core.MovieKey(7)
	sfrCatalog(t, e, "movie", early)
	fake := &sfrFake{rows: []sfrRow{
		{ID: "a", Name: "Film.2020.MULTi.VFF.1080p.WEB.x264-GRP", Hash: "dddddddddddddddddddddddddddddddddddddddd", Media: "movie", TMDB: 7, Stamp: 1000000},
		{ID: "b", Name: "Film.2020.MULTi.VFF.1080p.WEB.x264-GRP", Hash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Media: "movie", TMDB: 42, Stamp: 2000000},
	}}
	cfg := sfrUse(e, fake)
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if rels, err := e.s.st.Releases(e.ctx, late, Filter{}); err != nil || len(rels) != 0 {
		t.Fatalf("avant l'arrivée au catalogue : %v %v", rels, err)
	}
	sfrCatalog(t, e, "movie", late)
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if got := fake.since[len(fake.since)-1]; got <= 1000000 {
		t.Fatalf("la lecture incrémentale couvre la release : depuis %d", got)
	}
	rels, err := e.s.st.Releases(e.ctx, late, Filter{})
	if err != nil || len(rels) != 1 || rels[0].SourceID != SFRSourceID {
		t.Fatalf("releases %v %v", rels, err)
	}
	if n := e.playable(t, late); n != 1 {
		t.Fatalf("lisible : %d", n)
	}
	if st := e.s.st.LoadSFRStatus(e.ctx); st.State != "ok" || st.Releases != 2 || st.Titles != 2 {
		t.Fatalf("statut %+v", st)
	}
}

func TestSFRCheckedTitleWaitsForRecheck(t *testing.T) {
	e := newFreshEnv(t)
	sfrCatalog(t, e, "movie", core.MovieKey(7))
	fake := &sfrFake{}
	cfg := sfrUse(e, fake)
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 1 || !fake.wasAsked(7) {
		t.Fatalf("premier passage : %v", fake.asked)
	}
	e.now = e.now.Add(sfrTitlesRecheck - time.Hour)
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 1 {
		t.Fatalf("redemandé trop tôt : %v", fake.asked)
	}
	e.now = e.now.Add(2 * time.Hour)
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 2 {
		t.Fatalf("nouvelle vérification absente : %v", fake.asked)
	}
}

func TestSFRCatchUpKeepsFirstEpisodeAndSeasonPack(t *testing.T) {
	e := newFreshEnv(t)
	show := core.ShowKey(9)
	sfrCatalog(t, e, "show", show)
	fake := &sfrFake{rows: []sfrRow{
		{ID: "a", Name: "Serie.S02E03.MULTi.1080p.WEB.x264-GRP", Hash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Media: "tv", TMDB: 9, Stamp: 1, Seasons: "[2]", Episodes: "[3]"},
		{ID: "b", Name: "Serie.2020.S01E01.MULTi.1080p.WEB.x264-GRP", Hash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Media: "tv", TMDB: 9, Stamp: 1, Seasons: "[1]", Episodes: "[1]"},
		{ID: "c", Name: "Serie.S01.MULTi.1080p.WEB.x264-GRP", Hash: "cccccccccccccccccccccccccccccccccccccccc", Media: "tv", TMDB: 9, Stamp: 1, Seasons: "[1]"},
		{ID: "d", Name: "Serie.S01E02.MULTi.1080p.WEB.x264-GRP", Hash: "dddddddddddddddddddddddddddddddddddddddd", Media: "tv", TMDB: 9, Stamp: 1, Seasons: "[1]", Episodes: "[2]"},
		{ID: "e", Name: "Autre.S01.FRENCH.1080p", Hash: strings.Repeat("e", 40), Media: "tv", TMDB: 9, Seasons: "[1]"},
		{ID: "f", Name: "Serie.S02.FRENCH.1080p", Hash: strings.Repeat("f", 40), Media: "tv", TMDB: 9, Seasons: "[1]"},
		{ID: "g", Name: "Serie.S01.FRENCH.1080p", Hash: strings.Repeat("1", 40), Media: "tv", TMDB: 9, Seasons: "[2]"},
		{ID: "h", Name: "Serie.S01-S02.FRENCH.1080p", Hash: strings.Repeat("2", 40), Media: "tv", TMDB: 9, Seasons: "[1,2]"},
		{ID: "i", Name: "Serie.S01.FRENCH.1080p", Hash: strings.Repeat("3", 40), Media: "tv", TMDB: 9, Seasons: "[1]", Episodes: "[1]"},
		{ID: "j", Name: "Serie.S01+S02.FRENCH.1080p", Hash: strings.Repeat("4", 40), Media: "tv", TMDB: 9, Seasons: "[1]", Episodes: "[]"},
		{ID: "k", Name: "Serie.S01.01-03.FRENCH.1080p", Hash: strings.Repeat("5", 40), Media: "tv", TMDB: 9, Seasons: "[1]", Episodes: "[]"},
	}}
	var remembered []core.Release
	e.s.d.Remember = func(_ context.Context, _ core.RatingKey, rs []core.Release) {
		remembered = append(remembered, rs...)
	}
	// Le passage incrémental ne voit rien : seul le rattrapage importe.
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil {
		t.Fatal(err)
	}
	rels, err := e.s.st.Releases(e.ctx, show, Filter{})
	if err != nil || len(rels) != 2 {
		t.Fatalf("releases %v %v", rels, err)
	}
	want := map[string]int{fake.rows[1].Name: 1, fake.rows[2].Name: 0}
	for _, r := range rels {
		if ep, ok := want[r.Name]; !ok || r.TitleKey != show || r.Season != 1 || r.Episode != ep {
			t.Fatalf("release %+v", r)
		}
	}
	if len(remembered) != 1 || remembered[0].Name != fake.rows[1].Name {
		t.Fatalf("références conservées : %+v", remembered)
	}
	if _, err := e.s.sfrSave(e.ctx, fake.rows); err != nil {
		t.Fatal(err)
	}
	replayed, err := e.s.st.Releases(e.ctx, show, Filter{})
	if err != nil || !slices.EqualFunc(rels, replayed, func(a, b Release) bool {
		return a.ID == b.ID && a.Name == b.Name && a.Season == b.Season && a.Episode == b.Episode && a.FirstSeen.Equal(b.FirstSeen)
	}) {
		t.Fatalf("rejeu : %v %v", replayed, err)
	}
	report, err := AuditAssociations(e.ctx, e.s.st.db, nil, false)
	if err != nil || report.Sources["pse_releases:"+sfrName]["confirmed"] != 2 {
		t.Fatalf("audit du pack sans année : %+v %v", report, err)
	}
}

func TestSFRHashScopeFollowsCorrections(t *testing.T) {
	e := newFreshEnv(t)
	key := core.ShowKey(42)
	sfrCatalog(t, e, "show", key)
	single := sfrRow{ID: "a", TMDB: 42, Media: "tv", Seasons: "[1]", Episodes: "[1]", Hash: strings.Repeat("a", 40), Name: "Serie.S01E01.FRENCH.1080p"}
	pack := single
	pack.Name, pack.Episodes = "Serie.S01.FRENCH.2160p", "[]"
	firstSeen := e.now
	identity := func(s string) (string, error) { return s, nil }
	library := Library{Store: e.s.st, Seal: identity, Open: identity}
	e.s.d.Remember = func(ctx context.Context, key core.RatingKey, rs []core.Release) {
		if err := library.Save(ctx, key, rs); err != nil {
			t.Fatal(err)
		}
	}
	for i, row := range []sfrRow{single, pack, pack, single} {
		if i == 1 {
			reject := `CREATE TRIGGER reject_pack BEFORE INSERT ON pse_releases
WHEN NEW.episode=0 BEGIN SELECT RAISE(ABORT, 'reject_pack'); END`
			allow := `DROP TRIGGER reject_pack`
			if store.DialectOf(e.s.st.db) == store.Postgres {
				reject = `ALTER TABLE pse_releases ADD CONSTRAINT reject_pack CHECK (episode <> 0)`
				allow = `ALTER TABLE pse_releases DROP CONSTRAINT reject_pack`
			}
			if _, err := e.s.st.db.Exec(reject); err != nil {
				t.Fatal(err)
			}
			if _, err := e.s.sfrSave(e.ctx, []sfrRow{pack}); err == nil || !strings.Contains(err.Error(), "reject_pack") {
				t.Fatalf("refus du pack attendu lors du changement de portée, obtenu : %v", err)
			}
			rs, err := e.s.st.Releases(e.ctx, key, Filter{})
			if err != nil || len(rs) != 1 || rs[0].Episode != 1 {
				t.Fatalf("épisode original après rollback : %v (%v)", rs, err)
			}
			if _, err := e.s.st.db.Exec(allow); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.s.sfrSave(e.ctx, []sfrRow{row}); err != nil {
			t.Fatal(err)
		}
		wantEpisode, wantHeight := 1, 1080
		if row.Episodes == "[]" {
			wantEpisode, wantHeight = 0, 2160
		}
		rs, err := e.s.st.Releases(e.ctx, key, Filter{})
		if err != nil || len(rs) != 1 || rs[0].Name != row.Name || rs[0].Episode != wantEpisode || rs[0].Height != wantHeight || !rs[0].FirstSeen.Equal(firstSeen) {
			t.Fatalf("portée attendue : 1/%d à %dp, obtenue %v (%v)", wantEpisode, wantHeight, rs, err)
		}
		entries, err := library.Entries(e.ctx, core.EpisodeKey(42, 1, 1))
		if err != nil || len(entries) != wantEpisode {
			t.Fatalf("référence de lecture en 1/1 : %v (%v)", entries, err)
		}
		e.now = e.now.Add(time.Minute)
	}
	single.Stamp, pack.Stamp = 4, 3
	if _, err := e.s.sfrSave(e.ctx, []sfrRow{single, pack}); err != nil {
		t.Fatal(err)
	}
	rs, err := e.s.st.Releases(e.ctx, key, Filter{})
	if err != nil || len(rs) != 1 || rs[0].Episode != 1 {
		t.Fatalf("dernière version SFR dans la page : %v (%v)", rs, err)
	}
}

func TestSFRYearlessPackNeedsAnUnambiguousSeries(t *testing.T) {
	e := newFreshEnv(t)
	key, namesake := core.ShowKey(42), core.ShowKey(43)
	sfrCatalog(t, e, "show", key)
	row := sfrRow{ID: "a", TMDB: 42, Media: "tv", Seasons: "[1]", Episodes: "[]", Hash: strings.Repeat("a", 40), Name: "Serie.S01.FRENCH.1080p"}
	if n, err := e.s.sfrSave(e.ctx, []sfrRow{row}); n != 1 || err != nil {
		t.Fatalf("pack sans année et série unique : %d (%v)", n, err)
	}
	sfrCatalog(t, e, "show", namesake)
	if _, err := e.s.st.db.Exec(`UPDATE catalog_titles SET year=2025 WHERE key=?`, namesake); err != nil {
		t.Fatal(err)
	}
	report, err := AuditAssociations(e.ctx, e.s.st.db, nil, false)
	if err != nil || report.Sources["pse_releases:"+sfrName]["unconfirmed_series_year"] != 1 {
		t.Fatalf("audit après arrivée d’un homonyme : %+v (%v)", report, err)
	}
	if n, err := e.s.sfrSave(e.ctx, []sfrRow{row}); n != 0 || err != nil {
		t.Fatalf("pack sans année et série homonyme : %d (%v)", n, err)
	}
	row.Name = "Serie.2020.S01.FRENCH.1080p"
	if n, err := e.s.sfrSave(e.ctx, []sfrRow{row}); n != 1 || err != nil {
		t.Fatalf("pack avec année : %d (%v)", n, err)
	}
}

func TestSFRPackOnlyMeetsCatalogueThresholdUntilCacheExpires(t *testing.T) {
	e := newFreshEnv(t)
	key := core.ShowKey(42)
	sfrCatalog(t, e, "show", key)
	t.Cleanup(OverridePlayable(NewPlayable(2, "lang=fr;min=1080;cached=1", false)))
	rows := []sfrRow{
		{ID: "a", TMDB: 42, Media: "tv", Seasons: "[1]", Episodes: "[]", Hash: strings.Repeat("a", 40), Name: "Serie.S01.FRENCH.1080p.WEB"},
		{ID: "b", TMDB: 42, Media: "tv", Seasons: "[1]", Episodes: "null", Hash: strings.Repeat("b", 40), Name: "Serie.S01.FRENCH.2160p.WEB"},
	}
	for i := range rows {
		rows[i].Cached = []string{"realdebrid"}
		rows[i].CacheUntil = e.now.Add(time.Duration(i+1) * time.Minute).Unix()
	}
	fake := &sfrFake{rows: rows}
	if err := e.s.sfrCycle(e.ctx, sfrUse(e, fake)); err != nil {
		t.Fatal(err)
	}
	if st := e.s.st.LoadSFRStatus(e.ctx); st.Titles != 1 || st.Releases != 2 {
		t.Fatalf("série indexée uniquement par ses packs : %+v", st)
	}
	clause, args := Playable().PlayableSQL(e.s.st.db, "key", false)
	for _, want := range []bool{true, false} {
		var got bool
		err := e.s.st.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM catalog_titles WHERE `+clause+`) `, args...).Scan(&got)
		if err != nil || got != want {
			t.Fatalf("catalogue visible = %v, attendu %v (%v)", got, want, err)
		}
		e.now = e.now.Add(time.Minute)
		if err := e.s.expireSFRCache(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSFRPackWithoutCacheIsRecheckedForCachedCatalogue(t *testing.T) {
	e := newFreshEnv(t)
	key := core.ShowKey(42)
	sfrCatalog(t, e, "show", key)
	t.Cleanup(OverridePlayable(NewPlayable(1, "lang=fr;cached=1", false)))
	row := sfrRow{ID: "a", TMDB: 42, Media: "tv", Seasons: "[1]", Episodes: "[]", Hash: strings.Repeat("a", 40), Name: "Serie.S01.FRENCH.1080p", Stamp: 1}
	if _, err := e.s.sfrSave(e.ctx, []sfrRow{row}); err != nil {
		t.Fatal(err)
	}
	fake := &sfrFake{rows: []sfrRow{row}}
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil || len(fake.asked) != 0 {
		t.Fatalf("rattrapage sans accès au cache : lectures=%v, %v", fake.asked, err)
	}
	fake.cacheAvailable = true
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil || len(fake.asked) != 1 {
		t.Fatalf("première vérification : lectures=%v, %v", fake.asked, err)
	}
	fake.rows[0].Cached = []string{"realdebrid"}
	fake.rows[0].CacheUntil = e.now.Add(24 * time.Hour).Unix()
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil || len(fake.asked) != 1 || e.playable(t, key) != 0 {
		t.Fatalf("nouvelle vérification trop tôt : lectures=%v, %v", fake.asked, err)
	}
	e.now = e.now.Add(sfrDefaultStep + time.Second)
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil || len(fake.asked) != 2 || e.playable(t, key) != 1 {
		t.Fatalf("nouvelle vérification après six heures : lectures=%v, %v", fake.asked, err)
	}
}

func TestSFRBackfillsHistoricalPacksForAlreadyIndexedShows(t *testing.T) {
	e := newFreshEnv(t)
	key := core.ShowKey(42)
	sfrCatalog(t, e, "show", key)
	individual := sfrRow{ID: "a", Name: "Serie.S01E01.FRENCH.1080p", Hash: strings.Repeat("a", 40), TMDB: 42, Media: "tv", Seasons: "[1]", Episodes: "[1]", Stamp: 1}
	historical := sfrRow{ID: "z", Name: "Serie.S01.FRENCH.1080p", Hash: strings.Repeat("b", 40), TMDB: 42, Media: "tv", Seasons: "[1]", Stamp: 1}
	known := sfrRow{ID: "b", Name: "Serie.S01.FRENCH.2160p", Hash: strings.Repeat("c", 40), TMDB: 42, Media: "tv", Seasons: "[1]", Stamp: 1}
	older := known
	older.Name = "Serie.S01.FRENCH.720p"
	fake := &sfrFake{rows: []sfrRow{individual, older}}
	for i := range sfrPage - 1 {
		fake.rows = append(fake.rows, sfrRow{ID: fmt.Sprintf("p%04d", i), TMDB: 404, Media: "tv", Seasons: "[1]", Stamp: 1})
	}
	pageEnd := fake.rows[len(fake.rows)-1].ID
	fake.rows = append(fake.rows, historical)
	fake.packsFailFrom = pageEnd
	cfg := sfrUse(e, fake)
	if _, err := e.s.sfrSave(e.ctx, []sfrRow{individual, known}); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"sfr_sig": sfrSignature(cfg), "sfr_cursor": "1000000"} {
		if err := e.s.st.sfrSet(e.ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	fake.packsFailFrom = ""
	for range 2 {
		if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := e.s.st.Releases(e.ctx, key, Filter{})
	if err != nil || len(rs) != 3 || len(fake.asked) != 0 || !slices.Equal(fake.packReads, []string{"", pageEnd, pageEnd}) {
		t.Fatalf("rejeu historique : releases %v, lectures %v, rattrapage %v, erreur %v", rs, fake.packReads, fake.asked, err)
	}
	for _, row := range []sfrRow{individual, known, historical} {
		if !slices.ContainsFunc(rs, func(r Release) bool { return r.Name == row.Name }) {
			t.Fatalf("release manquante après le rejeu : %s", row.Name)
		}
	}
}

func TestSFRCatchUpReadsEveryPage(t *testing.T) {
	e := newFreshEnv(t)
	show := core.ShowKey(9)
	sfrCatalog(t, e, "show", show)
	fake := &sfrFake{}
	// Les épisodes écartés remplissent la première page sans écriture.
	for i := range sfrTitlesRows {
		fake.rows = append(fake.rows, sfrRow{ID: fmt.Sprintf("a%06d", i), Name: "Serie.S02E03", Hash: "X", Media: "tv", TMDB: 9, Seasons: "[2]", Episodes: "[3]"})
	}
	fake.rows = append(fake.rows, sfrRow{ID: "b", Name: "Serie.S01E01.MULTi.1080p.WEB.x264-GRP", Hash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Media: "tv", TMDB: 9, Seasons: "[1]", Episodes: "[1]"})
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 2 {
		t.Fatalf("pages lues : %d", len(fake.asked))
	}
	if rels, err := e.s.st.Releases(e.ctx, show, Filter{}); err != nil || len(rels) != 1 {
		t.Fatalf("releases %v %v", rels, err)
	}
}

func sfrManyTitles(t *testing.T, e *freshEnv, n int) {
	t.Helper()
	keys := make([]core.RatingKey, n)
	for i := range keys {
		keys[i] = core.MovieKey(int64(i + 1))
	}
	sfrCatalog(t, e, "movie", keys...)
}

func TestSFRCatchUpBatchesAreBounded(t *testing.T) {
	e := newFreshEnv(t)
	sfrManyTitles(t, e, sfrTitlesBatch+1)
	fake := &sfrFake{}
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 2 || len(fake.asked[0]) != sfrTitlesBatch || len(fake.asked[1]) != 1 {
		t.Fatalf("lots : %d", len(fake.asked))
	}
}

func TestSFRCatchUpStopsAtTimeBudget(t *testing.T) {
	e := newFreshEnv(t)
	sfrManyTitles(t, e, 3*sfrTitlesBatch)
	fake := &sfrFake{onTitles: func() { e.now = e.now.Add(sfrTitlesBudget) }}
	if err := e.s.sfrCatchUp(e.ctx, fake, SFRSettings{}); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 1 {
		t.Fatalf("requêtes : %d", len(fake.asked))
	}
}

func TestSFRCatchUpWaitsForPlayback(t *testing.T) {
	e := newFreshEnv(t)
	sfrCatalog(t, e, "movie", core.MovieKey(7))
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	e.s.d.Active = func() bool { cancel(); return true }
	fake := &sfrFake{}
	if err := e.s.sfrCatchUp(ctx, fake, SFRSettings{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("erreur %v", err)
	}
	if len(fake.asked) != 0 {
		t.Fatalf("lecture pendant une lecture en cours : %v", fake.asked)
	}
}

func TestSFRCatchUpFailureKeepsCycleAndRetries(t *testing.T) {
	e := newFreshEnv(t)
	sfrCatalog(t, e, "movie", core.MovieKey(7))
	fake := &sfrFake{titlesErr: errString("panne")}
	cfg := sfrUse(e, fake)
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if st := e.s.st.LoadSFRStatus(e.ctx); st.State != "ok" {
		t.Fatalf("statut %+v", st)
	}
	fake.titlesErr = nil
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 2 {
		t.Fatalf("le lot en échec n'a pas été repris : %v", fake.asked)
	}
}

func TestSFRForgetClearsChecks(t *testing.T) {
	e := newFreshEnv(t)
	sfrCatalog(t, e, "movie", core.MovieKey(7))
	fake := &sfrFake{}
	cfg := sfrUse(e, fake)
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Private = true
	if err := e.s.sfrCycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if len(fake.asked) != 2 {
		t.Fatalf("vérifications conservées : %v", fake.asked)
	}
}

func TestSFRErrorHidesDetails(t *testing.T) {
	err := errString("connexion impossible: postgres://u:secret@h")
	if got := sfrPublicError(err); got != "connexion impossible" {
		t.Fatal(got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestSFRSaveEmptyPageDoesNotLoadCatalogue(t *testing.T) {
	e := newFreshEnv(t)
	// No catalogue tables exist: an empty import must return before looking up identities.
	n, err := e.s.sfrSave(e.ctx, nil)
	if err != nil || n != 0 {
		t.Fatalf("empty import: %d %v", n, err)
	}
}
