package app

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/reqmemo"
)

// Use the same publication and membership rules for rows and playback.
// A console request without a client can use any published presentation.
func publishedFor(lib core.Library, protocol core.Protocol) bool {
	if lib.Hidden || lib.RulesBroken || lib.Present.AdapterOnly {
		return false
	}
	if protocol != "" && protocol != designerProtocol {
		_, _, ok := presentLibraryForProtocol(lib.Present, protocol, lib.MediaType)
		return ok
	}
	for p := range libraryPresentations {
		if _, _, ok := presentLibraryForProtocol(lib.Present, p, lib.MediaType); ok {
			return true
		}
	}
	return false
}

func (a *App) libraryContainsTitle(ctx context.Context, v *core.User, lib core.Library, title *core.Title) (bool, error) {
	key := libraryProfileKey(title)
	if lib.ArrBacked() || lib.Source == core.LibraryLocalFolders {
		key = title.Key
	}
	return a.catalog.TitleInFilter(core.WithCatalogViewer(ctx, v), libraryTitleAccessFilter(lib, key), key)
}

// Only extend the section check. Rating, viewer policy and availability
// remain mandatory. Never infer membership from a matching media type.
func (a *App) customLibraryGrant(protocol core.Protocol) func(context.Context, *core.User, *core.Title) bool {
	return func(ctx context.Context, v *core.User, t *core.Title) bool {
		if v == nil || v.IsOwner || len(v.AllowedLibraries) == 0 || t == nil || t.Key == 0 || t.Key.IsPluginKey() || t.Key.IsLocalPersonalKey() || a.libraries == nil || a.catalog == nil {
			return false
		}
		p := protocol
		if p == "" {
			p = core.Protocol(core.LiveApp(ctx))
		}
		libs, err := reqmemo.Do(ctx, "remix:library-access", func() ([]core.Library, error) { return a.libraries.ListCurrent(ctx) })
		if err != nil {
			return false
		}
		for _, lib := range libs {
			if core.IsBuiltinLibrary(lib.ID) || lib.IsPluginBacked() || !frontend.SectionAllowed(v, int(lib.ID)) || !publishedFor(lib, p) {
				continue
			}
			if lib.Source != core.LibraryCatalog && lib.Source != core.LibraryCollection && lib.Source != core.LibraryLocalFolders {
				continue
			}
			if lib.Source == core.LibraryCollection && lib.CollectionID <= 0 {
				continue
			}
			if lib.MediaType != "" && string(lib.MediaType) != titleMedia(t) {
				continue
			}
			if t.Key.Kind() == core.KindSmart {
				if lib.Source == core.LibraryCollection && t.Key == core.SmartKey(lib.CollectionID) {
					return true
				}
				if lib.Source == core.LibraryCatalog && frontend.IsCollectionRowCheck(ctx) {
					return true
				}
				continue
			}
			if ok, err := a.libraryContainsTitle(ctx, v, lib, t); err == nil && ok {
				return true
			}
		}
		return false
	}
}
