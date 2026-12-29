package releasedb

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestReferencePruningRechecksLateSaveBehindCursor(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db := store.OpenTest(t)
	identity := func(s string) (string, error) { return s, nil }
	prune := Library{Store: NewStore(db), Seal: identity, Open: identity}
	ref := func(id string) core.Release {
		return core.Release{ID: id, Name: "Film", Protocol: core.ProtocolHTTP, StreamURL: "https://source.test/file"}
	}
	if err := prune.Save(ctx, core.MovieKey(42), []core.Release{ref("anchor")}); err != nil {
		t.Fatal(err)
	}
	// A different Library and Store can share the same database. Pause the
	// last decision made under the old filter until pruning has read its page.
	writer := Library{Store: NewStore(db), Seal: identity, Open: identity}
	ready, resume := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	old := true
	writer.Accept = func(ctx context.Context, key core.RatingKey, r core.Release) (bool, error) {
		// Selection can query the catalogue, including during a retry on
		// single-connection SQLite.
		var n int
		if err := db.QueryRowContext(ctx, "SELECT 1").Scan(&n); err != nil {
			return false, err
		}
		if old && r.ID == "blocked" {
			old = false
			close(ready)
			select {
			case <-resume:
				return true, nil
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}
		return r.ID != "blocked", nil
	}
	key := core.MovieKey(7)
	go func() { done <- writer.Save(ctx, key, []core.Release{ref("valid"), ref("blocked")}) }()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("save ended before validation: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	prune.Accept = func(ctx context.Context, _ core.RatingKey, r core.Release) (bool, error) {
		if r.ID == "anchor" {
			close(resume)
			select {
			case err := <-done:
				return true, err
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}
		return r.ID != "blocked", nil
	}
	if _, err := prune.PruneSelection(ctx); err != nil {
		t.Fatal(err)
	}
	entries, err := (Library{Store: NewStore(db), Open: identity}).Entries(ctx, key)
	if err != nil || len(entries) != 1 || entries[0].Release.ID != "valid" {
		t.Fatalf("late save behind cursor: %d references, error %v", len(entries), err)
	}
}

func TestReferencePruningRejectsStaleAlkoSelection(t *testing.T) {
	e := newFreshEnv(t)
	key := core.MovieKey(42)
	sfrCatalog(t, e, "movie", key)
	identity := func(s string) (string, error) { return s, nil }
	lib := Library{Store: e.s.st, Seal: identity, Open: identity}
	prune := lib
	prune.Accept = func(context.Context, core.RatingKey, core.Release) (bool, error) { return false, nil }
	p := alkoPub(e, nil)
	p.Retain = lib.Save // Alko has already filtered the batch.
	p.Select = func(ctx context.Context, _ core.RatingKey, _ core.Release) (string, error) {
		_, err := prune.PruneSelection(ctx)
		return "", err
	}
	files := []AlkoFile{{ID: "a", Kind: "movie", TMDB: 42, Name: "Film.2020.FRENCH.1080p.mkv", URL: "https://alldebrid.com/f/a", Size: 10}}
	if _, err := p.Publish(e.ctx, files, true); !errors.Is(err, errSelectionChanged) {
		t.Fatalf("publisher should retry a stale selection, got %v", err)
	}
	if entries, err := lib.Entries(e.ctx, key); err != nil || len(entries) != 0 {
		t.Fatalf("stale Alko selection: %d references, error %v", len(entries), err)
	}
}

func TestReferencePruningBatchesAndFailsClosed(t *testing.T) {
	ctx := context.Background()
	st := NewStore(store.OpenTest(t))
	lib := Library{Store: st, Seal: func(s string) (string, error) { return s, nil }, Open: func(s string) (string, error) { return s, nil }, Signature: "test"}
	for i := int64(1); i <= 300; i++ {
		if err := lib.Save(ctx, core.MovieKey(i), []core.Release{{ID: "r", Name: "Film", Protocol: core.ProtocolHTTP, StreamURL: "https://source.test/file"}}); err != nil {
			t.Fatal(err)
		}
	}
	lib.Accept = func(context.Context, core.RatingKey, core.Release) (bool, error) {
		return false, errors.New("selection unavailable")
	}
	if _, err := lib.PruneSelection(ctx); err == nil {
		t.Fatal("selection failure ignored")
	}
	var count int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM pse_release_library`).Scan(&count); err != nil || count != 300 {
		t.Fatal("deleted without selection", count, err)
	}
	lib.Accept = func(_ context.Context, key core.RatingKey, _ core.Release) (bool, error) {
		return key.TMDB()%2 == 0, nil
	}
	n, err := lib.PruneSelection(ctx)
	if err != nil || n != 150 {
		t.Fatal(n, err)
	}
	if n, err = lib.PruneSelection(ctx); err != nil || n != 0 {
		t.Fatal("not idempotent", n, err)
	}
}

func TestReferencePruningSharedKeysAndConcurrentRefresh(t *testing.T) {
	ctx := t.Context()
	st := NewStore(store.OpenTest(t))
	key := core.MovieKey(10)
	// The first title spans more than one batch. The last two references
	// share a release ID and payload with the first source.
	if _, err := st.db.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i<257)
INSERT INTO pse_release_library(title_key,source_id,release_id,source_signature,payload,first_seen,last_seen,expires)
SELECT CAST(? AS BIGINT),'a',CAST(i AS TEXT),'s','{}',1,1,1 FROM n
UNION ALL SELECT CAST(? AS BIGINT),'b','0','s','{}',1,1,1
UNION ALL SELECT CAST(? AS BIGINT),'a','0','s','{}',1,1,1`, int64(key), int64(key), int64(core.MovieKey(11))); err != nil {
		t.Fatal(err)
	}
	visits := 0
	lib := Library{Store: st, Open: func(s string) (string, error) { return s, nil }}
	lib.Accept = func(ctx context.Context, k core.RatingKey, _ core.Release) (bool, error) {
		visits++
		if visits == 1 {
			// Both changes occur after selection read the old values.
			_, err := st.db.ExecContext(ctx, `UPDATE pse_release_library
SET payload=CASE WHEN release_id='0' THEN '{"id":"new"}' ELSE payload END,
    last_seen=CASE WHEN release_id='1' THEN 2 ELSE last_seen END
WHERE title_key=? AND source_id='a' AND release_id IN ('0','1')`, int64(key))
			return false, err
		}
		return k != key, nil
	}
	if n, err := lib.PruneSelection(ctx); err != nil || n != 257 || visits != 260 {
		t.Fatalf("removed=%d visits=%d err=%v", n, visits, err)
	}
	var kept int
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pse_release_library WHERE source_id='a'
AND (title_key<>? OR payload<> '{}' OR last_seen=2)`, int64(key)).Scan(&kept); err != nil || kept != 3 {
		t.Fatalf("refreshed or accepted references lost: kept=%d err=%v", kept, err)
	}
}
