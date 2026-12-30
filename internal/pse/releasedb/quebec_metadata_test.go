package releasedb

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/dlclark/regexp2"
)

// Sans nouvelle release, la maintenance doit suivre les corrections dans
// les deux sens et ne recompter que les films dont la visibilité change.
func TestHideQuebecMetadataCorrections(t *testing.T) {
	e := newQuebecEnv(t)
	mixed, only := core.MovieKey(345), core.MovieKey(346)
	for _, key := range []core.RatingKey{mixed, only} {
		e.saveNames(t, key, "Film.2026.MULTi.VFQ.1080p.WEB-A", "Film.2026.FRENCH.VFQ.720p.WEB-B", "Film.2026.MULTi.CA.2160p.WEB-C")
	}
	e.saveNames(t, mixed, "Film.2026.MULTi.1080p.WEB-D")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.s.st.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	past, future := e.now.Add(-time.Hour).Unix(), e.now.Add(time.Hour).Unix()
	exec("INSERT INTO catalog_home_release_dates VALUES(?,'FR',4,?),(?,'FR',4,?)", int64(mixed), past, int64(only), past)
	p := NewPlayable(1, "lang=fr,multi", false)
	p.HideQuebec = true
	if _, err := e.s.st.SyncPlayable(e.ctx, p); err != nil {
		t.Fatal(err)
	}
	check := func(wantMixed, wantOnly, recomputed int) {
		t.Helper()
		res, err := e.s.st.Maintain(e.ctx, e.now, nil, p)
		if err != nil || res.Recomputed != recomputed {
			t.Fatalf("maintenance %+v, %v, attendu %d recalcul(s)", res, err, recomputed)
		}
		if m, o := e.playable(t, mixed), e.playable(t, only); m != wantMixed || o != wantOnly {
			t.Fatalf("MULTi et VFQ seules : (%d, %d), attendu (%d, %d)", m, o, wantMixed, wantOnly)
		}
	}
	check(4, 0, 0)
	// La sortie française ne suffit pas au second film. Il reste suivi.
	exec("INSERT INTO catalog_titles(key,language) VALUES(?,'fr')", int64(only))
	check(4, 3, 1)
	exec("UPDATE catalog_titles SET language='en' WHERE key=?", int64(only))
	check(4, 0, 1)

	// Une correction après une publication par lot doit également être détectée.
	if err := e.s.st.RefreshPlayableBatch(e.ctx, []core.RatingKey{mixed, only}, p); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE catalog_home_release_dates SET released_ts=? WHERE key=?", future, int64(mixed))
	check(0, 0, 1)
	exec("UPDATE catalog_home_release_dates SET released_ts=? WHERE key=?", past, int64(mixed))
	check(4, 0, 1)
	exec("DELETE FROM catalog_home_release_dates WHERE key=?", int64(mixed))
	check(0, 0, 1)
	check(0, 0, 0)

	// Une VFF rend la date et la langue sans effet, même en cas de correction.
	e.saveNames(t, mixed, "Film.2026.VFF.1080p.WEB-E")
	if err := e.s.st.RefreshPlayable(e.ctx, mixed, p); err != nil {
		t.Fatal(err)
	}
	check(5, 0, 0)
}

// L'horloge simulée franchit une sortie déjà enregistrée, sans écriture
// du catalogue ni recherche programmée.
func TestHideQuebecWithoutIndexer(t *testing.T) {
	// regexp2 partage son origine de temps entre les tests. Arrêter son
	// horloge réelle puis avancer l'horloge simulée au-delà de cette origine
	// pour que le dernier minuteur VFQ puisse s'arrêter dans synctest.
	regexp2.StopTimeoutClock()
	start := time.Now()
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(start.Sub(time.Now()))
		t.Cleanup(regexp2.StopTimeoutClock)
		e := newQuebecEnv(t)
		e.now = time.Now()
		e.s.d.Now, e.s.st.now = time.Now, time.Now
		previous := riskCur.Load()
		t.Cleanup(func() { riskCur.Store(previous) })
		key := core.MovieKey(347)
		e.saveNames(t, key, "Film.MULTi.VFQ.1080p.WEB-A", "Film.MULTi.VFQ.720p.WEB-B", "Film.MULTi.1080p.WEB-C")
		if _, err := e.s.st.db.Exec("INSERT INTO catalog_home_release_dates VALUES(?,'FR',4,?)", int64(key), e.now.Add(maintainEvery).Unix()); err != nil {
			t.Fatal(err)
		}
		p := NewPlayable(1, "lang=fr,multi", false)
		p.HideQuebec = true
		t.Cleanup(OverridePlayable(p))
		e.s.d.Settings.Enabled = false
		e.s.Start()
		defer e.s.Close()
		synctest.Wait()
		if n := e.playable(t, key); n != 0 {
			t.Fatalf("avant la sortie : %d versions", n)
		}
		advance := func(want int) {
			t.Helper()
			time.Sleep(maintainEvery)
			synctest.Wait()
			if n := e.playable(t, key); n != want {
				t.Fatalf("sans indexeur : %d versions, attendu %d", n, want)
			}
		}
		advance(3)
		if _, err := e.s.st.db.Exec("DELETE FROM catalog_home_release_dates WHERE key=?", int64(key)); err != nil {
			t.Fatal(err)
		}
		advance(0)
	})
}
