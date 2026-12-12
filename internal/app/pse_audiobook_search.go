package app

import (
	"context"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pluginitems"
)

// The owner console uses the same bounded metadata discovery as clients.
// Local folders and plugins without live search keep their local-only search.
func (c *librariesConsole) prepareAudiobookSearch(ctx context.Context, items *pluginitems.Service, lib core.Library, query string) (bool, error) {
	if c.app.pluginsRT == nil || c.app.pluginsRT.kindCatalog == nil || core.IsShortSearch(query) {
		return false, nil
	}
	rec, err := items.GetKindByLibrary(ctx, lib.ID)
	if err != nil {
		return false, err
	}
	if rec.Decl.Media != string(core.MediaClassAudiobook) || !rec.Decl.Browse.LiveSearch {
		return false, nil
	}
	owner, err := c.app.users.Owner(ctx)
	if err != nil {
		return false, err
	}
	if owner == nil {
		return false, core.ErrNotAvailable
	}
	work, pending := core.WithSearchPending(core.WithCatalogViewer(ctx, owner))
	_, err = c.app.pluginsRT.kindCatalog.SearchCount(work, lib, query, 48)
	return pending.Pending(), err
}
