package releasedb

import (
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/store"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPlayableBatchMatchesIndividualRefresh(t *testing.T) {
	e := newFreshEnv(t)
	var keys []core.RatingKey
	var releases []Release
	for i := 1; i <= 70; i++ {
		k := core.MovieKey(int64(i))
		keys = append(keys, k)
		for j, lang := range []string{"french", "english", "french"} {
			releases = append(releases, Release{ID: fmt.Sprintf("%d-%d", i, j), TitleKey: k, Type: core.TypeMovie, SourceID: "a", Name: fmt.Sprintf("Film.%d.%s.1080p.WEB.x264", i, lang), Height: 1080, Languages: []string{lang}, Protocol: "http", DebridCached: []string{"direct"}})
		}
	}
	keys = append(keys, core.MovieKey(999))
	if err := e.s.st.Save(e.ctx, releases, e.now); err != nil {
		t.Fatal(err)
	}
	p := NewPlayable(1, "lang=fr;min=1080", false)
	expected := map[core.RatingKey][2]int{}
	for _, k := range keys {
		if err := e.s.st.RefreshPlayable(e.ctx, k, p); err != nil {
			t.Fatal(err)
		}
		var counts [2]int
		if err := e.s.st.db.QueryRow(`SELECT releases,any_lang FROM pse_playable WHERE title_key=?`, int64(k)).Scan(&counts[0], &counts[1]); err != nil {
			t.Fatal(err)
		}
		expected[k] = counts
	}
	if _, err := e.s.st.db.Exec(`DELETE FROM pse_playable`); err != nil {
		t.Fatal(err)
	}
	if err := e.s.st.RefreshPlayableBatch(e.ctx, keys, p); err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		var got [2]int
		if err := e.s.st.db.QueryRow(`SELECT releases,any_lang FROM pse_playable WHERE title_key=?`, int64(k)).Scan(&got[0], &got[1]); err != nil {
			t.Fatal(err)
		}
		if got != expected[k] {
			t.Fatalf("%d: got %v want %v", k, got, expected[k])
		}
	}
}

// Disk-backed measurement kept opt-in to avoid wall-clock assertions in CI.
func TestPlayableBatchDiskProfile(t *testing.T) {
	if os.Getenv("PSE_PLAYABLE_BENCH") != "1" {
		t.Skip("set PSE_PLAYABLE_BENCH=1")
	}
	ctx := t.Context()
	db, err := store.OpenPath(ctx, filepath.Join(t.TempDir(), "playable.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := NewStore(db)
	var keys []core.RatingKey
	var releases []Release
	for i := 1; i <= 2000; i++ {
		k := core.MovieKey(int64(i))
		keys = append(keys, k)
		for j := 0; j < 5; j++ {
			releases = append(releases, Release{ID: fmt.Sprintf("%d-%d", i, j), TitleKey: k, Type: core.TypeMovie, SourceID: "a", Name: fmt.Sprintf("Film.%d.FRENCH.1080p.WEB.x264-G%d", i, j), Height: 1080, Languages: []string{"french"}, Protocol: "http", DebridCached: []string{"direct"}})
		}
	}
	if err = st.Save(ctx, releases, time.Now()); err != nil {
		t.Fatal(err)
	}
	p := NewPlayable(1, "lang=fr;min=1080", false)
	for _, batch := range []bool{false, true} {
		store.ResetWriteGateHolds()
		start := time.Now()
		if batch {
			err = st.RefreshPlayableBatch(ctx, keys, p)
		} else {
			for _, k := range keys {
				if err = st.RefreshPlayable(ctx, k, p); err != nil {
					break
				}
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		holds := store.ReadWriteGateHolds()
		t.Logf("batch=%t titles=%d elapsed=%s writer_holds=%d writer_max=%s", batch, len(keys), time.Since(start), holds.Holds, holds.Max)
	}
}

func TestPlayableBatchHonorsScopedQualityAndConcurrentRebuild(t *testing.T) {
	e := newFreshEnv(t)
	e.stub.rels["a"] = []core.Release{frRelease("Film.2020.FRENCH.1080p-GOOD"), frRelease("Film.2020.FRENCH.1080p-BAD")}
	e.index(t, 1)
	q, err := quality.New(e.ctx, e.s.st.db)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err = q.Save(e.ctx, quality.Config{Profiles: []quality.Profile{{ID: "global", Name: "Exclude BAD", Scope: "global", Rules: []core.ReleaseRule{{ID: "bad", Name: "BAD", Action: "avoid", Match: "any", Conditions: []core.ReleaseCondition{{Field: "name", Operator: "regex", Value: "BAD"}}}}}}}); err != nil {
		t.Fatal(err)
	}
	build := &playableBuild{signature: "old", updated: map[core.RatingKey]playableCount{}}
	playableBuilds.Store(e.s.st.db, build)
	defer playableBuilds.Delete(e.s.st.db)
	if err = e.s.st.RefreshPlayableBatch(e.ctx, []core.RatingKey{1}, NewPlayable(1, "min=2160", false)); err != nil {
		t.Fatal(err)
	}
	if n := e.playable(t, 1); n != 1 {
		t.Fatalf("quality count=%d", n)
	}
	if !build.invalidated || build.updated[1].releases != 1 {
		t.Fatalf("rebuild missed updated count: %+v", build)
	}
}
