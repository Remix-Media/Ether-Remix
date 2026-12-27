package releasedb

import (
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/store"
	"testing"
	"time"
)

func TestRequestIndex(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := config.Config{Indexers: []config.Indexer{{ID: "idx", Enabled: true}, {ID: "disabled"}, {ID: "seerrcatalog", Enabled: true}}}
	svc := New(Deps{DB: db, Settings: Settings{PreDB: PreDBSettings{Enabled: true, Public: true}}, Config: func() config.Config { return cfg }})
	s := svc.Store()
	a, b, c := core.MovieKey(1), core.ShowKey(2), core.MovieKey(3)
	if err = s.Save(ctx, []Release{
		{ID: "episode", TitleKey: core.EpisodeKey(2, 1, 7), Height: 720, SourceID: "idx"},
		{ID: "film", TitleKey: a, Type: core.TypeMovie, Languages: []string{"french"}, Height: 1080, SourceID: "idx"},
		{ID: "series", TitleKey: b, Season: 2, Episode: 3, Height: 2160, SourceID: "idx"},
		{ID: "disabled", TitleKey: c, SourceID: "disabled"},
		{ID: "old", TitleKey: c, SourceID: "seerrcatalog"},
		{ID: "pre", TitleKey: c, SourceID: PreDBSourceID, DebridCached: []string{"direct"}},
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err = s.Save(ctx, []Release{{ID: "expired", TitleKey: c, SourceID: "idx"}}, time.Now().Add(-MaxAge-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS catalog_titles(key BIGINT PRIMARY KEY,title TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO catalog_titles(key,title) VALUES(?, 'Series'), (?, 'Movie')", b, a); err != nil {
		t.Fatal(err)
	}
	idx, err := svc.RequestIndex(ctx, []core.RatingKey{a, b, c})
	for coord, hit := range idx {
		if coord.Key == b && hit.Title != "Series" || coord.Key == a && hit.Title != "Movie" {
			t.Fatal(coord, hit)
		}
	}
	if err != nil || len(idx) != 4 || idx[requests.Coordinate{Key: b, Season: 1, Episode: 7}].State != "indexed" || idx[requests.Coordinate{Key: a}].State != "VF" || idx[requests.Coordinate{Key: b, Season: 2, Episode: 3, UHD: true}].State != "indexed" {
		t.Fatal(idx, err)
	}
	cfg.Indexers[0].Enabled = false
	if hits, err := svc.RequestIndex(ctx, []core.RatingKey{a, b, c}); err != nil || len(hits) != 0 {
		t.Fatal("disabled sources visible before maintenance", hits, err)
	}
	cfg.Indexers[1].Enabled = true
	if hits, err := svc.RequestIndex(ctx, []core.RatingKey{c}); err != nil || len(hits) != 1 {
		t.Fatal("source activation missed", hits, err)
	}
}
