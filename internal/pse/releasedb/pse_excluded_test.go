package releasedb

import (
	"context"
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// Un titre exclu ne sort d'aucune file, et le parcours avance.
func TestIndexerExcluded(t *testing.T) {
	ctx := context.Background()
	hidden := core.MovieKey(1)
	var failure error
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
		Excluded: func(context.Context) (map[core.RatingKey]bool, error) {
			return map[core.RatingKey]bool{hidden: true}, failure
		},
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
	// Erreur de lecture : rien n'est cherché, la file reste intacte.
	failure = errors.New("illisible")
	s.urgent = map[core.MediaType][]core.Title{core.TypeMovie: {all[1]}}
	if _, err := s.next(ctx); err == nil || len(s.urgent[core.TypeMovie]) != 1 {
		t.Fatalf("erreur ignorée ou file vidée : %v", err)
	}
	// « Chercher maintenant » l'ignore, la recherche d'un spectateur non.
	failure = nil
	s.urgent = map[core.MediaType][]core.Title{}
	if n, err := s.SearchNow(ctx, []core.RatingKey{hidden}); err != nil || n != 0 {
		t.Fatalf("SearchNow = %d, %v", n, err)
	}
	if _, err := s.SearchSoon(ctx, []core.RatingKey{hidden}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.next(ctx); err != nil || got.Key != hidden {
		t.Fatalf("recherche d'un spectateur bloquée : %v %v", got.Key, err)
	}
}
