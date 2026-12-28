package releasedb

import (
	"context"
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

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
