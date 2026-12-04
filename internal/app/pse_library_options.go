package app

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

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
			_, count, err := a.pseLibraryKeys(ctx, id, sources)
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
// langue. Au-delà de la limite, le parcours s'arrête : keys est nil et count
// dépasse la limite sans être forcément le total.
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
			if count > libopts.MaxLangTitles {
				return nil, count, nil
			}
			offset += len(page.Items)
			if len(page.Items) < 500 {
				break
			}
		}
	}
	return keys, count, nil
}

// pseAlkoMembers garde les titres ayant un fichier Alkodiques (une requête
// par page).
func (a *App) pseAlkoMembers(ctx context.Context, keys []core.RatingKey) ([]core.RatingKey, error) {
	if len(keys) == 0 {
		return keys, nil
	}
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = int64(k)
	}
	rows, err := a.db.QueryContext(ctx, `SELECT title_key FROM pse_alko_titles WHERE title_key IN (?`+strings.Repeat(",?", len(keys)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	member := map[core.RatingKey]bool{}
	for rows.Next() {
		var k int64
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		member[core.RatingKey(k)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]core.RatingKey, 0, len(member))
	for _, k := range keys {
		if member[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

// pseLangGrace : relectures pendant lesquelles un titre disparu d'une
// bibliothèque reste exempté. Une absence passagère (synchronisation en
// cours) ne doit pas faire supprimer ses références.
const pseLangGrace = 3

// pseLangState : titres des bibliothèques « toutes langues » retenus.
type pseLangState struct {
	loaded  bool
	libs    []core.LibraryID
	keys    []core.RatingKey // triés
	missing map[core.RatingKey]int
	// removals compte les relectures ayant retiré des titres.
	removals int
}

// next applique une relecture. Désactiver ou supprimer une bibliothèque
// retire ses titres tout de suite ; sinon le délai de grâce s'applique.
func (p pseLangState) next(libs []core.LibraryID, fresh []core.RatingKey) pseLangState {
	n := pseLangState{loaded: true, libs: libs, missing: map[core.RatingKey]int{}, removals: p.removals}
	kept := map[core.RatingKey]bool{}
	for _, k := range fresh {
		kept[k] = true
	}
	removed := false
	same := slices.Equal(p.libs, libs)
	for _, k := range p.keys {
		if kept[k] {
			continue
		}
		if age := p.missing[k] + 1; same && age < pseLangGrace {
			kept[k], n.missing[k] = true, age
		} else {
			removed = true
		}
	}
	if removed {
		n.removals++
	}
	n.keys = slices.Sorted(maps.Keys(kept))
	return n
}

// pseLibraryLang relit les titres des bibliothèques « toutes langues », sans
// les publier. Une bibliothèque au-delà de la limite est suspendue : aucun de
// ses titres n'est retenu.
func (a *App) pseLibraryLang(ctx context.Context) (pseLangState, error) {
	previous := a.pseLangPublished()
	// Relu à chaque fois : un échec au démarrage ne doit pas passer pour
	// « aucune bibliothèque ».
	if err := libopts.Load(ctx, a.db); err != nil {
		return previous, err
	}
	libs := libopts.LangLibraries()
	fresh := []core.RatingKey{}
	for _, id := range libs {
		keys, count, err := a.pseLibraryKeys(ctx, id, libopts.Sources(id))
		if err != nil {
			return previous, err
		}
		if keys == nil {
			a.log.Warn("« toutes langues » suspendu : bibliothèque trop grande", "library", id, "titles", count, "limit", libopts.MaxLangTitles)
			continue
		}
		fresh = append(fresh, keys...)
	}
	return previous.next(libs, fresh), nil
}

func (a *App) pseLangPublished() pseLangState {
	rt := pseRuntimeOf(a)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.libraryLang
}

// pseLangPublish retient une liste enregistrée dans la base et périme ce qui
// en dépend.
func (a *App) pseLangPublish(state pseLangState) {
	rt := pseRuntimeOf(a)
	rt.mu.Lock()
	changed := !slices.Equal(rt.libraryLang.keys, state.keys)
	rt.libraryLang = state
	indexer := rt.indexer
	rt.mu.Unlock()
	if !changed {
		return
	}
	if indexer != nil {
		indexer.InvalidatePriority()
	}
	a.pseLibraryListsChanged()
}

// pseLibraryLangKeys renvoie la dernière liste publiée, sans accès à la base.
func (a *App) pseLibraryLangKeys() []core.RatingKey {
	return slices.Clone(a.pseLangPublished().keys)
}
