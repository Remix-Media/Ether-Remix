package releasedb

import (
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

func newQuebecEnv(t *testing.T) *freshEnv {
	t.Helper()
	e := newFreshEnv(t)
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS catalog_titles(key BIGINT PRIMARY KEY, language TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS catalog_home_release_dates(key BIGINT NOT NULL, country TEXT NOT NULL, kind INTEGER NOT NULL, released_ts BIGINT NOT NULL)`,
	} {
		if _, err := e.s.st.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *freshEnv) saveNames(t *testing.T, key core.RatingKey, names ...string) {
	t.Helper()
	var rels []Release
	for _, n := range names {
		rels = append(rels, Release{ID: n + key.String(), TitleKey: key, Type: core.TypeMovie, SourceID: "a", Name: n, Height: releaseparse.Parse(n).Height, Languages: releaseLanguages(n, releaseparse.Parse(n).Languages), Protocol: "http"})
	}
	if err := e.s.st.Save(e.ctx, rels, e.now); err != nil {
		t.Fatal(err)
	}
}

func TestHideQuebecOnlyMovies(t *testing.T) {
	e := newQuebecEnv(t)
	const vfq1, vfq2, vfq3 = "Film.2026.MULTi.VFQ.1080p.WEB-A", "Film.2026.FRENCH.VFQ.720p.WEB-B", "Film.2026.MULTi.CA.2160p.WEB-C"
	const multi1, multi2, french = "Film.2026.MULTi.1080p.WEB-D", "Film.2026.MULTi.2160p.WEB-E", "Film.2026.FRENCH.1080p.WEB-F"
	for i, c := range []struct {
		why      string
		show     bool
		language string
		inFrance time.Duration // sortie en France, par rapport à maintenant ; 0 : aucune
		names    []string
		hidden   bool
	}{
		{why: "une seule VFQ", names: []string{vfq1}, hidden: true},
		{why: "trois VFQ et autant de versions muettes", names: []string{vfq1, vfq2, vfq3, multi1, multi2, french}, hidden: true},
		{why: "VFQ minoritaire", names: []string{vfq1, multi1}},
		{why: "aucune VFQ", names: []string{multi1, french}},
		{why: "une VFF", names: []string{vfq1, vfq2, vfq3, "Film.2026.MULTi.VFF.1080p.WEB-G"}},
		{why: "les deux doublages", names: []string{vfq1, vfq2, vfq3, "Film.2026.MULTi.VF2.1080p.WEB-G"}},
		{why: "sorti en France", inFrance: -time.Hour, names: []string{vfq1, vfq2, vfq3, multi1}},
		{why: "pas encore sorti en France", inFrance: time.Hour, names: []string{vfq1, vfq2, vfq3, multi1}, hidden: true},
		{why: "tourné en français", language: "fr", names: []string{vfq1, vfq2, vfq3}},
		{why: "série", show: true, names: []string{vfq1, vfq2, vfq3}},
	} {
		key, kind := core.MovieKey(int64(100+i)), core.TypeMovie
		if c.show {
			key, kind = core.ShowKey(int64(100+i)), core.TypeShow
		}
		if c.language != "" {
			if _, err := e.s.st.db.Exec(`INSERT INTO catalog_titles(key,language) VALUES(?,?)`, int64(key), c.language); err != nil {
				t.Fatal(err)
			}
		}
		if c.inFrance != 0 {
			if _, err := e.s.st.db.Exec(`INSERT INTO catalog_home_release_dates VALUES(?,'FR',4,?)`, int64(key), e.now.Add(c.inFrance).Unix()); err != nil {
				t.Fatal(err)
			}
		}
		var rels []Release
		for _, n := range c.names {
			rels = append(rels, Release{ID: n + key.String(), TitleKey: key, Type: kind, SourceID: "a", Name: n, Languages: releaseLanguages(n, releaseparse.Parse(n).Languages), Protocol: "http"})
		}
		if err := e.s.st.Save(e.ctx, rels, e.now); err != nil {
			t.Fatal(err)
		}
		p := NewPlayable(1, "lang=fr,multi", false)
		off, err := e.s.st.countPlayable(e.ctx, key, p)
		if err != nil {
			t.Fatal(err)
		}
		if off.releases != len(c.names) {
			t.Errorf("%s : option éteinte, %d versions comptées sur %d", c.why, off.releases, len(c.names))
		}
		p.HideQuebec = true
		on, err := e.s.st.countPlayable(e.ctx, key, p)
		if err != nil {
			t.Fatal(err)
		}
		if (on.releases == 0) != c.hidden || (!c.hidden && on.releases != off.releases) || on.anyLang != off.anyLang {
			t.Errorf("%s : %+v, masqué attendu %v", c.why, on, c.hidden)
		}
		if err := e.s.st.RefreshPlayableBatch(e.ctx, []core.RatingKey{key}, p); err != nil {
			t.Fatal(err)
		}
		if n := e.playable(t, key); n != on.releases {
			t.Errorf("%s : %d par lot, %d seul", c.why, n, on.releases)
		}
	}
}

// Une VFF que la définition demandée écarte prouve quand même que la VF existe.
func TestHideQuebecReadsEveryVersion(t *testing.T) {
	e := newQuebecEnv(t)
	key := core.MovieKey(200)
	e.saveNames(t, key, "Film.2026.MULTi.VFQ.1080p.WEB-A", "Film.2026.FRENCH.VFQ.1080p.WEB-B", "Film.2026.MULTi.CA.1080p.WEB-C", "Film.2026.MULTi.1080p.WEB-D", "Film.2026.MULTi.VFF.720p.WEB-E")
	p := NewPlayable(1, "lang=fr,multi;min=1080", false)
	p.HideQuebec = true
	if n, err := e.s.st.countPlayable(e.ctx, key, p); err != nil || n.releases != 4 {
		t.Fatalf("VFF en 720p : %+v, %v ; attendu 4", n, err)
	}
}

// Le film revient quand sa sortie en France est apprise, puis quand elle est
// atteinte, ou quand sa langue d'origine est corrigée, sans nouvelle release.
func TestHideQuebecFollowsTheCatalogue(t *testing.T) {
	for _, c := range []struct {
		why, change string
		at          time.Duration
		wait        time.Duration
	}{
		{why: "sortie apprise", at: -time.Hour},
		{why: "sortie atteinte", at: time.Hour, wait: 2 * time.Hour},
		{why: "langue corrigée", change: "fr"},
	} {
		e := newQuebecEnv(t)
		key := core.MovieKey(300)
		e.saveNames(t, key, "Film.2026.MULTi.VFQ.1080p.WEB-A", "Film.2026.FRENCH.VFQ.720p.WEB-B", "Film.2026.MULTi.CA.2160p.WEB-C", "Film.2026.MULTi.1080p.WEB-D")
		p := NewPlayable(1, "lang=fr,multi", false)
		p.HideQuebec = true
		if _, err := e.s.st.SyncPlayable(e.ctx, p); err != nil {
			t.Fatal(err)
		}
		if n := e.playable(t, key); n != 0 {
			t.Fatalf("%s : %d versions avant, attendu 0", c.why, n)
		}
		var err error
		if c.change != "" {
			_, err = e.s.st.db.Exec(`INSERT INTO catalog_titles(key,language) VALUES(?,?)`, int64(key), c.change)
		} else {
			_, err = e.s.st.db.Exec(`INSERT INTO catalog_home_release_dates VALUES(?,'FR',4,?)`, int64(key), e.now.Add(c.at).Unix())
		}
		if err != nil {
			t.Fatal(err)
		}
		if c.wait > 0 {
			if res, err := e.s.st.Maintain(e.ctx, e.now, nil, p); err != nil || res.Recomputed != 0 {
				t.Fatalf("%s : recompté trop tôt, %+v, %v", c.why, res, err)
			}
			e.now = e.now.Add(c.wait)
		}
		if res, err := e.s.st.Maintain(e.ctx, e.now, nil, p); err != nil || res.Recomputed != 1 {
			t.Fatalf("%s : %+v, %v", c.why, res, err)
		}
		if n := e.playable(t, key); n != 4 {
			t.Errorf("%s : %d versions après, attendu 4", c.why, n)
		}
		if res, err := e.s.st.Maintain(e.ctx, e.now, nil, p); err != nil || res.Recomputed != 0 {
			t.Errorf("%s : recompté deux fois, %+v, %v", c.why, res, err)
		}
	}
}

func TestHideQuebecSetting(t *testing.T) {
	defer pseenv.Replace(map[string]string{})()
	for _, c := range []struct {
		value, filter string
		want          bool
	}{
		{"", "lang=vff,multi", false}, {"off", "lang=vff,multi", false}, {"on", "lang=vff,multi", true},
		{"on", "", true}, {"on", "lang=vfq,vff", false}, {"on", "lang=qc", false},
	} {
		pseenv.Replace(map[string]string{"PSE_PLAYABLE": "on", "PSE_PLAYABLE_FILTER": c.filter, "PSE_PLAYABLE_HIDE_VFQ": c.value})
		p := LoadPlayable()
		if p.HideQuebec != c.want {
			t.Errorf("%q avec %q : %v", c.value, c.filter, p.HideQuebec)
		}
		off := p
		off.HideQuebec = false
		if (p.signature() != off.signature()) != c.want {
			t.Errorf("signature : le catalogue ne serait pas recalculé, ou le serait pour rien (%q, %q)", c.value, c.filter)
		}
	}
}
