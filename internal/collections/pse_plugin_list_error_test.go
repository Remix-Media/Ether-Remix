package collections

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// Issue #341: a list whose evaluation fails before any result exists (evaluate
// returns nil, err) must not crash the background read.
func TestPluginListRowSurvivesEvaluateFailure(t *testing.T) {
	db := store.OpenTest(t)
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cat.Close)
	svc, err := New(db, cat, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := svc.listRowCache()
	c.mu.Lock()
	c.entries["bad"] = &listRowEntry{usedAt: time.Now()}
	c.mu.Unlock()
	svc.readPluginList(context.Background(), "bad", core.CollectionSpec{MediaType: MediaShow, Sources: []core.CollectionSource{{Kind: "inconnu"}}})
}
