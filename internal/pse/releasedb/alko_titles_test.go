package releasedb

import (
	"context"
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"testing"
)

func TestAlkoTitlesUsesRetainedReferencesAndCountsDistinctEpisodes(t *testing.T) {
	e := newFreshEnv(t)
	movie, show := core.MovieKey(42), core.ShowKey(7)
	for i, k := range []core.RatingKey{movie, core.EpisodeKey(7, 1, 1), core.EpisodeKey(7, 1, 1), core.EpisodeKey(7, 2, 3)} {
		if _, err := e.s.st.db.Exec(`INSERT INTO pse_release_library(title_key,release_id,source_id,source_signature,payload,first_seen,last_seen,expires) VALUES(?,?,?,?,?,?,?,?)`, int64(k), fmt.Sprint(core.VerifiedFileIDPrefix, i), AlkoSourceID, "x", "x", 1, 1, 0); err != nil {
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

func TestAlkoTitlesIncludesAnyVerifiedSourceOnly(t *testing.T) {
	e := newFreshEnv(t)
	for i, source := range []string{AlkoSourceID, "remix-sfr-search", "other"} {
		for _, prefix := range []string{core.VerifiedFileIDPrefix, "torrent:"} {
			key := core.MovieKey(int64(i + 1))
			if prefix == "torrent:" {
				key = core.MovieKey(int64(i + 10))
			}
			if _, err := e.s.st.db.Exec(`INSERT INTO pse_release_library(title_key,release_id,source_id,source_signature,payload,first_seen,last_seen,expires) VALUES(?,?,?,'s','p',1,1,0)`, int64(key), prefix+"file", source); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := RebuildAlkoTitles(e.ctx, e.s.st.db); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := e.s.st.db.QueryRow(`SELECT COUNT(*) FROM pse_alko_titles WHERE title_key IN (?,?,?)`, core.MovieKey(1), core.MovieKey(2), core.MovieKey(3)).Scan(&count); err != nil || count != 3 {
		t.Fatalf("verified sources: %d %v", count, err)
	}
	if err := e.s.st.db.QueryRow(`SELECT COUNT(*) FROM pse_alko_titles`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("ordinary torrents included: %d %v", count, err)
	}
}

func TestLibrarySearchRefreshesAlkoSnapshotAfterCommit(t *testing.T) {
	e := newFreshEnv(t)
	notifications := 0
	l := Library{Store: e.s.st, Seal: func(s string) (string, error) { return s, nil }, AlkoChanged: func() {
		notifications++
		var n int
		if err := e.s.st.db.QueryRow(`SELECT COUNT(*) FROM pse_alko_titles`).Scan(&n); err != nil || n == 0 {
			t.Fatalf("notification before snapshot commit: %d %v", n, err)
		}
	}}
	r := core.Release{ID: core.VerifiedFileIDPrefix + "file", IndexerID: "remix-sfr-search", Protocol: core.ProtocolHTTP, StreamURL: "https://example.test/file", StreamDebrid: "alldebrid", StreamOnDemand: true}
	keys := []core.RatingKey{core.MovieKey(42), core.EpisodeKey(7, 1, 1), core.EpisodeKey(7, 1, 1), core.EpisodeKey(7, 2, 3)}
	for _, key := range keys {
		if err := l.Save(e.ctx, key, []core.Release{r}); err != nil {
			t.Fatal(err)
		}
	}
	for key, want := range map[core.RatingKey]int{core.MovieKey(42): 0, core.ShowKey(7): 2} {
		var got int
		if err := e.s.st.db.QueryRow(`SELECT episodes FROM pse_alko_titles WHERE title_key=?`, key).Scan(&got); err != nil || got != want {
			t.Fatalf("snapshot %d: %d %v", key, got, err)
		}
	}
	if notifications != 4 {
		t.Fatalf("notifications: %d", notifications)
	}
	l.Accept = func(context.Context, core.RatingKey, core.Release) (bool, error) { return false, nil }
	if err := l.Save(e.ctx, core.MovieKey(99), []core.Release{r}); err != nil {
		t.Fatal(err)
	}
	l.Accept = nil
	l.Seal = func(string) (string, error) { return "", fmt.Errorf("seal failed") }
	if err := l.Save(e.ctx, core.MovieKey(100), []core.Release{r}); err == nil {
		t.Fatal("expected failure")
	}
	var n int
	if err := e.s.st.db.QueryRow(`SELECT COUNT(*) FROM pse_alko_titles`).Scan(&n); err != nil || n != 2 || notifications != 4 {
		t.Fatalf("rejected/failed write changed snapshot: %d %d %v", n, notifications, err)
	}
}
