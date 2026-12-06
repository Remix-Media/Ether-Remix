package personalize

import (
	"context"
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
)

// SetRSSHome offers the row at the top once. Subsequent refreshes never undo
// an owner's reordering or removal in Recommendations.
func (e *Engine) SetRSSHome(ctx context.Context, sp core.CollectionSpec) error {
	if err := e.setRSSRow(ctx, sp, e.pageKeyFor(ctx, "home"), sp.RSSHome); err != nil {
		return err
	}
	if sp.RSSCatalog == nil {
		return nil
	}
	for _, dest := range []struct {
		id core.LibraryID
		on bool
	}{{1, sp.RSSCatalog.Movies && sp.MediaType != "show"}, {2, sp.RSSCatalog.Shows && sp.MediaType != "movie"}} {
		if err := e.setRSSRow(ctx, sp, core.LibraryPage(dest.id, "recommended"), dest.on); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) setRSSRow(ctx context.Context, sp core.CollectionSpec, key core.PageKey, enabled bool) error {
	page, _ := e.Page(ctx, key)
	row, ok := e.legacyRow(key, legacyPolicy{Row: KindCollectionPrefix + sp.ID, Status: "always"})
	if !ok {
		return nil
	}
	row.Placement.Mode = core.PlacementPinned
	row.Placement.Position = 1
	offer := "rss:collection:" + sp.ID
	if !enabled || bool(sp.Disabled) {
		if !slices.Contains(page.Offered, offer) {
			return nil
		}
		page.Rows = slices.DeleteFunc(page.Rows, func(r core.Row) bool { return rowSourceKey(r) == rowSourceKey(row) })
		page.Offered = slices.DeleteFunc(page.Offered, func(s string) bool { return s == offer })
	} else {
		if bool(sp.Disabled) || slices.Contains(page.Offered, offer) {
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
