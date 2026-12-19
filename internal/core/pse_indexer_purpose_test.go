package core

import (
	"context"
	"testing"
)

func TestRemixSearchRespectsCacheOnlyParent(t *testing.T) {
	ctx := context.Background()
	scan := func(parent context.Context) context.Context {
		return WithIndexerPurpose(WithUnattendedSearch(WithRemixSourceSearch(parent)), IndexerPurposeAvailability)
	}
	if CachedIndexerSearch(scan(ctx)) || !SpeculativeIndexerWork(scan(ctx)) {
		t.Fatal("un scan configuré doit conserver son quota de recherche spéculative")
	}
	for _, parent := range []context.Context{WithCachedIndexerSearch(ctx), WithUnattendedSearch(ctx), WithIndexerPurpose(ctx, IndexerPurposeAvailability)} {
		if !CachedIndexerSearch(scan(parent)) {
			t.Fatal("un scan ne doit pas élargir les droits du contexte parent")
		}
	}
	if !CachedIndexerSearch(WithCachedIndexerSearch(scan(ctx))) {
		t.Fatal("cache seul ignoré après le début du scan")
	}
}
