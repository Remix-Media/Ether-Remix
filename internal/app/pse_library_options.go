package app

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
)

// Réglages Ether-Remix des bibliothèques Ether — voir docs/pse/ALKODIQUES.fr.md.

func (a *App) pseLibraryOptionsAPI() http.Handler {
	if a.libraries == nil {
		return http.NotFoundHandler()
	}
	return libopts.Handler(libopts.Deps{
		DB: a.db,
		Exists: func(ctx context.Context, id core.LibraryID) (bool, error) {
			lib, err := a.libraries.Get(ctx, id)
			if errors.Is(err, core.ErrNotFound) {
				return false, nil
			}
			return err == nil && (lib.Source == core.LibraryCatalog || lib.Source == core.LibraryCollection), err
		},
		Count: func(ctx context.Context, id core.LibraryID, sources string) (int, error) {
			keys, count, err := a.pseLibraryKeys(ctx, id, sources)
			if keys != nil {
				count = len(keys)
			}
			return count, err
		},
		Indexer: func() libopts.Indexer {
			s := releasedb.LoadSettings()
			return libopts.Indexer{Enabled: s.Enabled, Daily: s.Daily}
		},
		Changed: func() {
			a.pseLibraryListsChanged()
			// Les exceptions de langue et la priorité d'indexation suivent.
			a.pseLangExemptChanged()
		},
	})
}

func (a *App) pseLibraryListsChanged() {
	if a.catalog != nil {
		a.catalog.PSEListsChanged()
	}
	frontend.BumpPSEThemesGeneration()
}

// pseLibraryKeys liste les titres d'une bibliothèque, quelle que soit leur
// langue. Au-delà de la limite, keys est nil et count donne le total.
func (a *App) pseLibraryKeys(ctx context.Context, id core.LibraryID, sources string) (keys []core.RatingKey, count int, err error) {
	if a.catalog == nil || a.libraries == nil {
		return []core.RatingKey{}, 0, nil
	}
	lib, err := a.libraries.Get(ctx, id)
	if errors.Is(err, core.ErrNotFound) {
		return []core.RatingKey{}, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	types := []core.MediaType{lib.MediaType}
	if lib.MediaType == "" {
		types = []core.MediaType{core.TypeMovie, core.TypeShow}
	}
	keys = []core.RatingKey{}
	for _, typ := range types {
		// PSEUnplayable : sans les filtres Remix, dont celui de la langue.
		f := libraryScopeFilter(lib, core.Filter{Type: typ})
		f.Type, f.PSEUnplayable = typ, true
		alko := sources == libopts.Alko || sources == libopts.Follow && alkoonly.Active(typ)
		for offset := 0; ; {
			page, err := a.catalog.Browse(ctx, core.BrowseQuery{Filter: f, Sort: core.SortTitle, Offset: offset, Limit: 500})
			if err != nil {
				return nil, 0, err
			}
			// Une bibliothèque trop grande n'est pas parcourue en entier.
			if offset == 0 && !alko && count+page.Total > libopts.MaxLangTitles {
				return nil, count + page.Total, nil
			}
			batch := make([]core.RatingKey, len(page.Items))
			for i, t := range page.Items {
				batch[i] = t.Key
			}
			if alko {
				if batch, err = a.pseAlkoMembers(ctx, batch); err != nil {
					return nil, 0, err
				}
			}
			keys, count = append(keys, batch...), count+len(batch)
			offset += len(page.Items)
			if len(page.Items) < 500 {
				break
			}
		}
	}
	if count > libopts.MaxLangTitles {
		return nil, count, nil
	}
	return keys, count, nil
}

// pseAlkoMembers garde les titres ayant un fichier Alkodiques.
func (a *App) pseAlkoMembers(ctx context.Context, keys []core.RatingKey) ([]core.RatingKey, error) {
	out := keys[:0]
	for _, k := range keys {
		var member bool
		if err := a.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pse_alko_titles WHERE title_key=?)`, int64(k)).Scan(&member); err != nil {
			return nil, err
		}
		if member {
			out = append(out, k)
		}
	}
	return out, nil
}

// pseLibraryLang relit les titres des bibliothèques « toutes langues ». Une
// bibliothèque au-delà de la limite est suspendue : aucun de ses titres n'est
// retenu. En cas d'erreur, la liste précédente reste en place.
func (a *App) pseLibraryLang(ctx context.Context) ([]core.RatingKey, error) {
	out := []core.RatingKey{}
	for _, id := range libopts.LangLibraries() {
		keys, count, err := a.pseLibraryKeys(ctx, id, libopts.Sources(id))
		if err != nil {
			return nil, err
		}
		if keys == nil {
			a.log.Warn("« toutes langues » suspendu : bibliothèque trop grande", "library", id, "titles", count, "limit", libopts.MaxLangTitles)
			continue
		}
		out = append(out, keys...)
	}
	rt := pseRuntimeOf(a)
	rt.mu.Lock()
	changed := !slices.Equal(rt.libraryLang, out)
	rt.libraryLang = out
	indexer := rt.indexer
	rt.mu.Unlock()
	if changed && indexer != nil {
		indexer.InvalidatePriority()
	}
	return out, nil
}

// pseLibraryLangKeys renvoie la dernière liste relue, sans accès à la base.
func (a *App) pseLibraryLangKeys() []core.RatingKey {
	rt := pseRuntimeOf(a)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return slices.Clone(rt.libraryLang)
}
