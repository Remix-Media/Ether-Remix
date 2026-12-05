package releasedb

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// Un titre exclu ne sort d'aucune file, et le parcours avance.
func TestIndexerExcluded(t *testing.T) {
	ctx := context.Background()
	hidden := core.MovieKey(1)
	all := []core.Title{{Key: hidden, Type: core.TypeMovie}, {Key: core.MovieKey(2), Type: core.TypeMovie}}
	s := New(Deps{
		DB:       store.OpenTest(t),
		Settings: Settings{Enabled: true, Types: []core.MediaType{core.TypeMovie}},
		Browse: func(_ context.Context, q core.BrowseQuery) (core.Page, error) {
			if q.Offset > 0 {
				return core.Page{}, nil
			}
			return core.Page{Items: all}, nil
		},
		Priority: func(context.Context, core.MediaType) []PriorityKey { return []PriorityKey{{Key: hidden}} },
		Excluded: func(_ context.Context, k core.RatingKey) bool { return k == hidden },
	})
	for i := range 4 {
		got, err := s.next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got.Key == hidden {
			t.Fatalf("tour %d : titre exclu tiré", i)
		}
	}
	s.urgent = map[core.MediaType][]core.Title{core.TypeMovie: {all[0]}}
	if got, err := s.next(ctx); err == nil && got.Key == hidden {
		t.Fatal("titre exclu tiré de la file urgente")
	}
}
