package releasedb

import (
	"context"
	"github.com/braedonsaunders/ether/internal/core"
	"testing"
)

func TestAlkoTitlesUsesRetainedReferencesAndCountsDistinctEpisodes(t *testing.T) {
	e := newFreshEnv(t)
	movie, show := core.MovieKey(42), core.ShowKey(7)
	for i, k := range []core.RatingKey{movie, core.EpisodeKey(7, 1, 1), core.EpisodeKey(7, 1, 1), core.EpisodeKey(7, 2, 3)} {
		if _, err := e.s.st.db.Exec(`INSERT INTO pse_release_library(title_key,release_id,source_id,source_signature,payload,first_seen,last_seen,expires) VALUES(?,?,?,?,?,?,?,?)`, int64(k), i, AlkoSourceID, "x", "x", 1, 1, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := RebuildAlkoTitles(e.ctx, e.s.st.db); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[core.RatingKey]int{movie: 0, show: 2} {
		var n int
		if err := e.s.st.db.QueryRow(`SELECT episodes FROM pse_alko_titles WHERE title_key=?`, int64(k)).Scan(&n); err != nil || n != want {
			t.Fatalf("%d: %d %v", k, n, err)
		}
	}
	if _, err := e.s.st.db.Exec(`DELETE FROM pse_release_library WHERE title_key=?`, int64(movie)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(e.ctx)
	cancel()
	if err := RebuildAlkoTitles(ctx, e.s.st.db); err == nil {
		t.Fatal("cancelled rebuild succeeded")
	}
	var n int
	if err := e.s.st.db.QueryRow(`SELECT count(*) FROM pse_alko_titles`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("snapshot lost: %d %v", n, err)
	}
	if err := RebuildAlkoTitles(e.ctx, e.s.st.db); err != nil {
		t.Fatal(err)
	}
	if err := e.s.st.db.QueryRow(`SELECT count(*) FROM pse_alko_titles`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("snapshot stale: %d %v", n, err)
	}
}

func TestAlkoResetInvalidatesLibrarySnapshots(t *testing.T) {
	e := newFreshEnv(t)
	changed := 0
	p := &AlkoPublisher{DB: e.s.st.db, Changed: func() { changed++ }}
	if _, err := e.s.st.db.Exec(`INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,0)`, int64(core.MovieKey(42))); err != nil {
		t.Fatal(err)
	}
	if err := p.ForgetAll(e.ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.s.st.db.QueryRow(`SELECT COUNT(*) FROM pse_alko_titles`).Scan(&n); err != nil || n != 0 || changed != 1 {
		t.Fatalf("reset: titles=%d notifications=%d error=%v", n, changed, err)
	}
	ctx, cancel := context.WithCancel(e.ctx)
	cancel()
	if err := p.Finalize(ctx); err == nil {
		t.Fatal("cancelled finalize succeeded")
	}
	if changed != 1 {
		t.Fatal("failed snapshot invalidated caches")
	}
}
