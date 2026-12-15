package collections_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
)

func TestCollectionCardsStayClosedWhenLocalFolderIsDenied(t *testing.T) {
	e := newEnv(t, withOpts(collections.WithCollectionCardFilter(func(_ context.Context, _ *core.User, typ core.MediaType) (core.Filter, bool, error) {
		return core.Filter{Type: typ, LocalOnly: true}, true, nil
	})))
	db := e.db.(*sql.DB)
	if err := mediaaccess.Create(e.ctx, db, "local:prive", 1); err != nil {
		t.Fatal(err)
	}
	sp := spec("Dossier privé", "movie", catalogSource())
	sp.Sources = append(sp.Sources, core.CollectionSource{Kind: "localFiles", Label: "prive"})
	saved, err := e.svc.CreateSpecDeferred(e.ctx, sp)
	if err != nil {
		t.Fatal(err)
	}
	key, err := core.ParseRatingKey(saved.RatingKey)
	if err != nil {
		t.Fatal(err)
	}
	var movie core.RatingKey
	if err = db.QueryRowContext(e.ctx, "SELECT key FROM catalog_titles WHERE type=? LIMIT 1", core.TypeMovie).Scan(&movie); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(e.ctx, "UPDATE collections_specs SET item_count=1,build_hash='test' WHERE id=?", key.TMDB()); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(e.ctx, "INSERT INTO collections_members (spec_id,pos,key,shared,origins_json) VALUES (?,0,?,1,'[\"local:prive\"]')", key.TMDB(), movie); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		viewer *core.User
		want   bool
	}{{&core.User{ID: 1}, true}, {&core.User{ID: 2}, false}} {
		headers, err := e.svc.CollectionCardHeaders(e.ctx, c.viewer, []core.RatingKey{key})
		if err != nil || (headers[key] != nil) != c.want {
			t.Fatalf("viewer %d: carte=%v want=%v err=%v", c.viewer.ID, headers[key] != nil, c.want, err)
		}
		page, _, err := e.svc.CollectionCardPage(e.ctx, c.viewer, key, -1, 0, 5)
		if c.want && (err != nil || len(page) != 1) {
			t.Fatalf("viewer %d: page=%v err=%v", c.viewer.ID, page, err)
		}
		if !c.want && (err == nil || len(page) != 0) {
			t.Fatalf("viewer %d: page servie sans droit: %v", c.viewer.ID, page)
		}
	}
}

func TestCollectionMemberCountsSkipDeniedLocalOrigins(t *testing.T) {
	e := newEnv(t)
	db := e.db.(*sql.DB)
	if err := mediaaccess.Create(e.ctx, db, "local:prive", 1); err != nil {
		t.Fatal(err)
	}
	var keys []core.RatingKey
	rows, err := db.QueryContext(e.ctx, "SELECT key FROM catalog_titles WHERE type=? LIMIT 2", core.TypeMovie)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k core.RatingKey
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	rows.Close()
	if len(keys) < 2 {
		t.Skip("fixtures sans deux films")
	}
	const spec = 4242
	for i, origins := range []string{`["local:prive"]`, `[""]`} {
		if _, err := db.ExecContext(e.ctx, "INSERT INTO collections_members (spec_id,pos,key,shared,origins_json) VALUES (?,?,?,1,?)", spec, i, keys[i], origins); err != nil {
			t.Fatal(err)
		}
	}
	for viewer, want := range map[int64]int{1: 2, 2: 1} {
		ctx := core.WithCatalogViewer(e.ctx, &core.User{ID: viewer})
		got, err := e.cat.CollectionMemberCounts(ctx, core.Filter{Type: core.TypeMovie}, []int64{spec})
		if err != nil || got[spec] != want {
			t.Fatalf("viewer %d: compte %v (err %v), attendu %d", viewer, got, err, want)
		}
	}
}
