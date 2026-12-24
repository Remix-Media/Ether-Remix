package releasedb

import (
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
	s := NewStore(db)
	a, b, c := core.MovieKey(1), core.ShowKey(2), core.MovieKey(3)
	if err = s.Save(ctx, []Release{
		{ID: "episode", TitleKey: core.EpisodeKey(2, 1, 7), Height: 720, SourceID: "idx"},
		{ID: "film", TitleKey: a, Type: core.TypeMovie, Languages: []string{"french"}, Height: 1080, SourceID: "idx"},
		{ID: "series", TitleKey: b, Season: 2, Episode: 3, Height: 2160, SourceID: "idx"},
		{ID: "old", TitleKey: c, SourceID: "seerrcatalog"},
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err = s.Save(ctx, []Release{{ID: "expired", TitleKey: c, SourceID: "idx"}}, time.Now().Add(-MaxAge-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS catalog_titles(key INTEGER PRIMARY KEY,title TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO catalog_titles(key,title) VALUES(?, 'Series'), (?, 'Movie')", b, a); err != nil {
		t.Fatal(err)
	}
	idx, err := s.RequestIndex(ctx, []core.RatingKey{a, b, c})
	for coord, hit := range idx {
		if coord.Key == b && hit.Title != "Series" || coord.Key == a && hit.Title != "Movie" {
			t.Fatal(coord, hit)
		}
	}
	if err != nil || len(idx) != 4 || idx[requests.Coordinate{Key: b, Season: 1, Episode: 7}].State != "indexed" || idx[requests.Coordinate{Key: a}].State != "VF" || idx[requests.Coordinate{Key: b, Season: 2, Episode: 3, UHD: true}].State != "indexed" {
		t.Fatal(idx, err)
	}
}
