package app

import (
	"context"
	"errors"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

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
			a.pseNoIndexReset()
			if th := a.pseThemesIfReady(); th != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if err := th.PruneEtherPriorities(ctx, func(id string) bool {
					n, err := strconv.ParseInt(id, 10, 64)
					return err == nil && libopts.AllLanguages(core.LibraryID(n))
				}); err != nil {
					a.log.Warn("priorités des bibliothèques non nettoyées", "err", err)
				}
			}
			if ix := a.pseIndexerService(); ix != nil {
				ix.InvalidatePriority()
			}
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

func (a *App) pseIndexerService() *releasedb.Service {
	rt := pseRuntimeOf(a)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.indexer
}

// pseNoIndex : dernière lecture des titres à ne pas chercher.
type pseNoIndex struct {
	loaded bool
	gen    uint64
	builds uint64
	keys   map[core.RatingKey]bool
	err    error
	at     time.Time
}

// pseNoIndexRetry : délai avant de relire après une erreur.
const pseNoIndexRetry = 10 * time.Second

// pseNoIndexRebuilt : après la reconstruction de collections, les titres sont
// relus au plus une fois par pseNoIndexRebuildEvery.
const pseNoIndexRebuildEvery = time.Minute

func (c pseNoIndex) fresh(gen, builds uint64, now time.Time) bool {
	switch {
	case !c.loaded || c.gen != gen:
		return false
	case c.err != nil:
		return now.Sub(c.at) < pseNoIndexRetry
	}
	return c.builds == builds || now.Sub(c.at) < pseNoIndexRebuildEvery
}

// pseNoIndexReset fait relire les titres à ne pas chercher. Une lecture en
// cours est alors périmée.
func (a *App) pseNoIndexReset() { pseRuntimeOf(a).noIndexGen.Add(1) }

// pseNotIndexed liste les titres des collections et bibliothèques dont la
// recherche est désactivée (la carte renvoyée n'est jamais modifiée). La
// liste est lue au premier besoin.
func (a *App) pseNotIndexed(ctx context.Context) (map[core.RatingKey]bool, error) {
	rt := pseRuntimeOf(a)
	rt.noIndexMu.Lock()
	defer rt.noIndexMu.Unlock()
	c := rt.noIndex
	gen := rt.noIndexGen.Load()
	builds := rt.noIndexBuilds.Load()
	if c.fresh(gen, builds, time.Now()) {
		return c.keys, c.err
	}
	c = pseNoIndex{loaded: true, gen: gen, builds: builds, at: time.Now()}
	if th := a.pseThemes(); th != nil {
		c.keys, c.err = th.ExcludedKeys(ctx)
	}
	// Une requête annulée n'est pas une erreur à retenir.
	if ctx.Err() == nil {
		rt.noIndex = c
	}
	return c.keys, c.err
}

func pseEtherOn(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && libopts.AllLanguages(core.LibraryID(n))
}

// pseEtherAllKeys donne tous les titres d'une bibliothèque Ether.
func (a *App) pseEtherAllKeys(ctx context.Context, id string) ([]core.RatingKey, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	lib := core.LibraryID(n)
	if err != nil || !libopts.AllLanguages(lib) {
		return nil, nil
	}
	keys, _, err := a.pseLibraryAllKeys(ctx, lib, libopts.Sources(lib), math.MaxInt32)
	return keys, err
}

// pseEtherPriorityKeys donne les titres d'une bibliothèque « toutes
// langues », jamais cherchés d'abord (la file est bornée).
func (a *App) pseEtherPriorityKeys(ctx context.Context, id string) ([]core.RatingKey, bool) {
	n, err := strconv.ParseInt(id, 10, 64)
	lib := core.LibraryID(n)
	if err != nil || !libopts.AllLanguages(lib) {
		return nil, false
	}
	keys, _, err := a.pseLibraryKeys(ctx, lib, libopts.Sources(lib))
	if err != nil {
		a.log.Warn("titres de la bibliothèque illisibles", "library", lib, "err", err)
		return nil, true
	}
	indexed := map[core.RatingKey]bool{}
	rows, err := a.db.QueryContext(ctx, `SELECT title_key FROM pse_index_titles WHERE last_indexed>0`)
	if err != nil {
		return keys, true
	}
	defer rows.Close()
	for rows.Next() {
		var k int64
		if rows.Scan(&k) == nil {
			indexed[core.RatingKey(k)] = true
		}
	}
	slices.SortStableFunc(keys, func(x, y core.RatingKey) int {
		switch {
		case indexed[x] == indexed[y]:
			return 0
		case indexed[y]:
			return -1
		}
		return 1
	})
	return keys, true
}

// pseLibraryKeys liste les titres d'une bibliothèque, quelle que soit leur
// langue. Au-delà de la limite, le parcours s'arrête : keys est nil et count
// dépasse la limite sans être forcément le total.
func (a *App) pseLibraryKeys(ctx context.Context, id core.LibraryID, sources string) ([]core.RatingKey, int, error) {
	keys, count, err := a.pseLibraryAllKeys(ctx, id, sources, libopts.MaxLangTitles+1)
	if err != nil || count > libopts.MaxLangTitles {
		return nil, count, err
	}
	return keys, count, nil
}

// pseLibraryAllKeys lit au plus max titres.
func (a *App) pseLibraryAllKeys(ctx context.Context, id core.LibraryID, sources string, limit int) (keys []core.RatingKey, count int, err error) {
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
		batch, err := a.catalog.PSEFilterKeys(ctx, f, alko, limit-len(keys))
		if err != nil {
			return nil, 0, err
		}
		keys = append(keys, batch...)
		if len(keys) >= limit {
			break
		}
	}
	return keys, len(keys), nil
}

// pseLibraryFilter applique à la console les réglages d'une bibliothèque,
// comme ses grilles dans les applications.
func pseLibraryFilter(f core.Filter, id core.LibraryID) core.Filter {
	o := libopts.Get(id)
	f.PSESources, f.PSELangFree = o.Sources, f.PSELangFree || o.AllLanguages
	return f
}

// pseLangGrace : relectures pendant lesquelles un titre disparu d'une
// bibliothèque reste exempté. Une absence passagère (synchronisation en
// cours) ne doit pas faire supprimer ses références.
const pseLangGrace = 3

// pseLangState : titres des bibliothèques « toutes langues » retenus.
type pseLangState struct {
	loaded bool
	libs   []core.LibraryID
	// suspended : bibliothèques au-delà de la limite.
	suspended []core.LibraryID
	keys      []core.RatingKey // triés
	missing   map[core.RatingKey]int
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
	var suspended []core.LibraryID
	for _, id := range libs {
		keys, count, err := a.pseLibraryKeys(ctx, id, libopts.Sources(id))
		if err != nil {
			return previous, err
		}
		if keys == nil {
			a.log.Warn("« toutes langues » suspendu : bibliothèque trop grande", "library", id, "titles", count, "limit", libopts.MaxLangTitles)
			suspended = append(suspended, id)
			continue
		}
		fresh = append(fresh, keys...)
	}
	next := previous.next(libs, fresh)
	next.suspended = suspended
	return next, nil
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
