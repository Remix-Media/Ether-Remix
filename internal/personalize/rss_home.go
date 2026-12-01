package personalize

import (
	"context"
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
)

// SetRSSHome offers the row at the top once. Subsequent refreshes never undo
// an owner's reordering or removal in Recommendations.
func (e *Engine) SetRSSHome(ctx context.Context, sp core.CollectionSpec) error {
	key := e.pageKeyFor(ctx, "home")
	page, _ := e.Page(ctx, key)
	row, ok := e.legacyRow(key, legacyPolicy{Row: KindCollectionPrefix + sp.ID, Status: "always"})
	if !ok {
		return nil
	}
	offer := "rss:collection:" + sp.ID
	if !sp.RSSHome {
		if !slices.Contains(page.Offered, offer) {
			return nil
		}
		page.Rows = slices.DeleteFunc(page.Rows, func(r core.Row) bool { return rowSourceKey(r) == rowSourceKey(row) })
		page.Offered = slices.DeleteFunc(page.Offered, func(s string) bool { return s == offer })
	} else {
		if !sp.Enabled || slices.Contains(page.Offered, offer) {
			return nil
		}
		found := false
		for _, existing := range page.Rows {
			if rowSourceKey(existing) == rowSourceKey(row) {
				found = true
				break
			}
		}
		if !found {
			page.Rows = append([]core.Row{row}, page.Rows...)
		}
		page.Offered = append(page.Offered, offer)
	}
	_, err := e.SavePage(ctx, page)
	return err
}
