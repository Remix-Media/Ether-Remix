package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

// Only libraries with our deterministic key AND backing collection are managed.
// Deselecting hides them, preserving IDs and client settings for reactivation.
func (a *App) publishRSSLibraries(ctx context.Context, sp core.CollectionSpec) error {
	if sp.RSSCatalog == nil || a.libraries == nil {
		return nil
	}
	id, err := strconv.ParseInt(sp.ID, 10, 64)
	if err != nil {
		return err
	}
	libs, err := a.libraries.List(ctx)
	if err != nil {
		return err
	}
	for _, dest := range []struct {
		typ  core.MediaType
		name string
	}{{core.TypeMovie, sp.RSSCatalog.MovieLibrary}, {core.TypeShow, sp.RSSCatalog.ShowLibrary}} {
		key := fmt.Sprintf("rss-catalog-%d-%s", id, dest.typ)
		name := strings.TrimSpace(dest.name)
		enabled := !bool(sp.Disabled) && name != "" && (sp.MediaType == "mixed" || sp.MediaType == string(dest.typ))
		var existing *core.Library
		for i := range libs {
			if libs[i].Key == key && libs[i].CollectionID == id {
				existing = &libs[i]
				break
			}
		}
		if existing != nil {
			if enabled && existing.Name != name {
				if err := a.libraries.Rename(ctx, existing.ID, name); err != nil {
					return err
				}
			}
			if existing.Hidden == enabled {
				if err := a.libraries.SetHidden(ctx, existing.ID, !enabled); err != nil {
					return err
				}
			}
		} else if enabled {
			mb, vela, stremio := "movies", "movies", "movie"
			if dest.typ == core.TypeShow {
				mb, vela, stremio = "tvshows", "shows", "series"
			}
			present := core.Presentations{Plex: &core.PlexPresentation{Base: string(dest.typ)}, MediaBrowser: &core.MediaBrowserPresentation{CollectionType: mb}, Vela: &core.VelaPresentation{Type: vela}, Stremio: &core.StremioPresentation{Type: stremio}}
			if _, err := a.libraries.CreateCollection(ctx, name, id, dest.typ, present, func(l *core.Library) { l.Key = key }); err != nil {
				return err
			}
		}
	}
	return nil
}
