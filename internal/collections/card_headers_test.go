package collections_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
)

func TestCollectionCardProbesLiveFacetWithoutMaterializingMembers(t *testing.T) {
	e := newEnv(t, withOpts(collections.WithCollectionCardFilter(func(_ context.Context, u *core.User, typ core.MediaType) (core.Filter, bool, error) {
		f := core.Filter{Type: typ, LocalOnly: true}
		if !u.IsOwner {
			f.ExcludeGenres = []string{"Science Fiction"}
		}
		return f, true, nil
	})))
	sp := spec("Science Fiction cards", "movie", catalogSource(), rl("genre", "is", "Science Fiction"))
	sp.LocalOnly = true
	sp.Folder = "Science fiction"
	sp.Artwork = core.CollectionArtwork{Mode: "custom", URL: "/custom-card.jpg"}
	saved, err := e.svc.CreateSpecDeferred(e.ctx, sp)
	if err != nil {
		t.Fatal(err)
	}
	key, err := core.ParseRatingKey(saved.RatingKey)
	if err != nil {
		t.Fatal(err)
	}
	db := e.db.(*sql.DB)
	for _, viewer := range []*core.User{{ID: 1, IsOwner: true}, {ID: 2}} {
		headers, err := e.svc.CollectionCardHeaders(e.ctx, viewer, []core.RatingKey{key})
		if err != nil {
			t.Fatal(err)
		}
		h := headers[key]
		if viewer.IsOwner {
			if h == nil || h.PosterPath != sp.Artwork.URL || h.ChildCount == 0 {
				t.Fatalf("missing owner card or assigned artwork: %+v", h)
			}
		} else if h != nil {
			t.Fatal("a facet with no visible titles produced a card")
		}
	}
	var listed bool
	_, err = e.svc.VisitSharedCollections(e.ctx, &core.User{ID: 1, IsOwner: true}, core.TypeMovie, "science fiction cards", 1, 0, func(cols []core.Collection) (bool, error) {
		if len(cols) != 1 || cols[0].Key != key || cols[0].Folder != sp.Folder {
			t.Fatalf("unexpected indexed collection page: %+v", cols)
		}
		listed = true
		return true, nil
	})
	if err != nil || !listed {
		t.Fatalf("shared collection was not listed: %v", err)
	}
	var built bool
	if err := db.QueryRowContext(e.ctx, "SELECT EXISTS (SELECT 1 FROM collections_members WHERE spec_id=?)", key.TMDB()).Scan(&built); err != nil || built {
		t.Fatalf("reading cards materialized facet members: built=%v err=%v", built, err)
	}
	sp.BrowseInApps = false
	if _, err := e.svc.UpdateSpec(e.ctx, saved.ID, sp); err != nil {
		t.Fatal(err)
	}
	headers, err := e.svc.CollectionCardHeaders(e.ctx, owner, []core.RatingKey{key})
	if err != nil || headers[key] != nil {
		t.Fatalf("hidden collection appeared in cards: %v (%v)", headers[key], err)
	}
	keys, err := e.svc.FindCollectionCardKeys(e.ctx, "Science", 10)
	if err != nil || len(keys) != 0 {
		t.Fatalf("hidden collection appeared in card name matches: %v (%v)", keys, err)
	}

}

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
