package frontend

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
)

// Ajout Remix — voir docs/pse/FORK.fr.md.
type collectionRowKey struct{}

// IsCollectionRowCheck reports a grant asked for a collection shown as a row.
func IsCollectionRowCheck(ctx context.Context) bool {
	return ctx.Value(collectionRowKey{}) != nil
}

// CollectionRowAllowed checks a collection that only supplies a row's titles.
// A viewer limited to rule libraries may see the row: each title is still
// checked against those libraries and an empty row is dropped. This never
// opens the collection itself (card, artwork, counts, its own page).
func (v Visibility) CollectionRowAllowed(viewer *core.User, c *core.Collection) bool {
	if v.CollectionAllowed(viewer, c) {
		return true
	}
	return c.Key.Kind() == core.KindSmart && v.CustomLibraryAllowed(context.WithValue(context.Background(), collectionRowKey{}, true), viewer, &core.Title{Key: c.Key, Type: c.Type})
}
