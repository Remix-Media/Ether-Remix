package releasedb

import (
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

func TestHideQuebecOnlyMovies(t *testing.T) {
	e := newFreshEnv(t)
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS catalog_titles(key INTEGER PRIMARY KEY, language TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS catalog_home_release_dates(key INTEGER NOT NULL, country TEXT NOT NULL, kind INTEGER NOT NULL, released_ts INTEGER NOT NULL)`,
	} {
		if _, err := e.s.st.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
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
		if (on.releases == 0) != c.hidden || on.anyLang != off.anyLang {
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
