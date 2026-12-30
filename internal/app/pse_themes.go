package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/braedonsaunders/ether/internal/auth"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/frenchcat"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/pse/themes"
)

// pseThemes prépare une fois les bibliothèques à thème de PSE et les
// publie au serveur Plex. Voir docs/pse/FORK.fr.md.
func (a *App) pseThemes() *themes.Service {
	rt := pseRuntimeOf(a)
	rt.thOnce.Do(func() {
		if a.db == nil {
			return
		}
		var cols themes.Collections
		if a.collections != nil {
			cols = a.collections
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := libopts.Load(ctx, a.db); err != nil {
			a.log.Warn("réglages Ether-Remix des bibliothèques illisibles", "err", err)
		}
		svc, err := themes.New(ctx, a.db, cols)
		if err != nil {
			a.log.Warn("bibliothèques à thème Ether-Remix illisibles", "err", err)
		}
		rt.themes = svc
		if svc != nil {
			svc.SetSources(a.librarySourceChoices)
			svc.SetSectionReservations(auth.RemixLibraryReservations)
		}
		frontend.SetPSEThemes(svc)
		if a.collections != nil {
			a.collections.SetBuiltHook(func() {
				frontend.BumpPSEThemesGeneration()
				// Le contenu d'une collection désactivée a pu changer.
				pseRuntimeOf(a).noIndexBuilds.Add(1)
			})
		}
		if svc != nil {
			rt.exemptKick = make(chan struct{}, 1)
			a.workers.Start(func(ctx context.Context) { a.runPSELangExempt(ctx, svc, rt.exemptKick) })
			if a.collections != nil {
				a.background.Start(func(ctx context.Context) {
					if err := svc.UpgradeConcertCollections(ctx, a.collections); err != nil && ctx.Err() == nil {
						a.log.Warn("mise à jour des collections Concerts Ether-Remix", "err", err)
					}
					if err := svc.ShowPresetCollections(ctx, a.collections); err != nil && ctx.Err() == nil {
						a.log.Warn("collections des modèles Ether-Remix", "err", err)
					}
				})
			}
		}
	})
	return rt.themes
}

// pseLangExemptEvery : cadence de mise à jour des exceptions de langue (les
// collections se reconstruisent en arrière-plan).
const pseLangExemptEvery = 15 * time.Minute

const pseQualityRefreshTimeout = 30 * time.Minute

// runPSELangExempt publie dans le catalogue les titres qui échappent au
// filtre de langue (bibliothèques « toutes langues », collections
// d'exception), au démarrage, après chaque modification et toutes les
// 15 minutes. Le nettoyage des références n'a lieu que si les critères
// ont changé.
func (a *App) runPSELangExempt(ctx context.Context, svc *themes.Service, kick <-chan struct{}) {
	st := releasedb.NewStore(a.db)
	// pruneSig : empreinte des critères au dernier nettoyage réussi.
	var pruneSig string
	// written, last : dernière liste d'exceptions enregistrée.
	var written bool
	var last []core.RatingKey
	t := time.NewTicker(pseLangExemptEvery)
	defer t.Stop()
	for {
		run, cancel := context.WithTimeout(ctx, 2*time.Minute)
		if err := a.syncPSESeerrCollections(run, svc); err != nil && ctx.Err() == nil {
			a.log.Warn("collections SeerrCatalog Ether-Remix non mises à jour", "err", err)
		}
		themeKeys, themeErr := svc.ReadExemptKeys(run)
		selectionReady := themeErr == nil
		// Budget propre : le parcours des bibliothèques ne prend rien aux thèmes.
		libRun, libCancel := context.WithTimeout(ctx, 2*time.Minute)
		lang, libErr := a.pseLibraryLang(libRun)
		a.pseNoIndexReset()
		libCancel()
		if libErr != nil {
			// La liste précédente reste exemptée ; rien n'est nettoyé.
			selectionReady = false
			a.log.Warn("bibliothèques « toutes langues » non relues", "err", libErr)
		}
		exempt := append(slices.Clone(themeKeys), lang.keys...)
		slices.Sort(exempt)
		exempt = slices.Compact(exempt)
		// Sans aucune relecture réussie, la table en place est conservée. Elle
		// n'est réécrite que si la liste change.
		if themeErr != nil {
			a.log.Warn("exceptions de langue des bibliothèques Remix non relues", "err", themeErr)
		} else if lang.loaded && (!written || !slices.Equal(exempt, last)) {
			write, writeCancel := context.WithTimeout(ctx, time.Minute)
			err := st.SetLangExempt(write, exempt)
			writeCancel()
			if err != nil {
				selectionReady = false
				a.log.Warn("exceptions de langue Ether-Remix non enregistrées", "err", err)
			} else {
				written, last = true, exempt
				a.pseLangPublish(lang)
			}
		} else if lang.loaded {
			a.pseLangPublish(lang)
		}
		cancel()
		// Large catalogues need an independent budget: Seerr and language updates
		// must not consume the time available for the playable rebuild.
		qualityRun, qualityCancel := context.WithTimeout(ctx, pseQualityRefreshTimeout)
		qualityErr := a.refreshPSEQuality(qualityRun, svc)
		qualityCancel()
		if err := qualityErr; err != nil {
			selectionReady = false
			a.log.Warn("profils qualité non actualisés", "err", err)
		}
		// Run after language exemptions and scoped profiles have been refreshed.
		if selectionReady {
			// Un ajout n'invalide aucune référence : seuls les retraits des
			// bibliothèques relancent le nettoyage.
			pruneSig = a.pruneSelectionIfChanged(ctx, pruneSig, themeKeys, lang.removals)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-kick:
		}
	}
}

// pseSelectionSignature résume tout ce dont dépend acceptReference, hors
// langue originale du catalogue : profils qualité et leurs membres,
// exceptions de langue, filtre « lisible uniquement » et filtre VF.
func (a *App) pseSelectionSignature(exempt []core.RatingKey, libraryRemovals int) string {
	keys := append([]core.RatingKey(nil), exempt...)
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	raw, _ := json.Marshal(struct {
		Active   bool
		Quality  string
		Exempt   []core.RatingKey
		Playable releasedb.PlayableSettings
		French   frenchcat.Settings
		Removals int
	}{quality.Active(a.db), quality.Signature(a.db), keys, releasedb.Playable(), frenchcat.Current(), libraryRemovals})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// pruneSelectionIfChanged ne relit toutes les références que si les critères
// ont changé depuis le dernier nettoyage réussi : les nouvelles références
// sont déjà filtrées à l'écriture. Renvoie l'empreinte à mémoriser.
func (a *App) pruneSelectionIfChanged(ctx context.Context, last string, exempt []core.RatingKey, libraryRemovals int) string {
	sig := a.pseSelectionSignature(exempt, libraryRemovals)
	if sig == last {
		a.log.Debug("critères des références inchangés, nettoyage ignoré")
		return last
	}
	start := time.Now()
	n, err := a.releaseLibrary().PruneSelection(ctx)
	if err != nil {
		if ctx.Err() == nil {
			a.log.Warn("nettoyage des références hors critères interrompu", "err", err)
		}
		return last
	}
	if n > 0 {
		frontend.BumpPSEThemesGeneration()
	}
	a.log.Info("références hors critères nettoyées", "removed", n, "duration", time.Since(start).Round(time.Millisecond))
	return sig
}

// pseLangExemptChanged relance la mise à jour des exceptions de langue.
func (a *App) pseLangExemptChanged() {
	if k := pseRuntimeOf(a).exemptKick; k != nil {
		select {
		case k <- struct{}{}:
		default:
		}
	}
}

// pseThemePriority donne à l'indexeur les titres des bibliothèques à thème.
// Les priorités choisies dans la console passent devant.
func (a *App) pseThemePriority(ctx context.Context, typ core.MediaType) []releasedb.PriorityKey {
	t := a.pseThemes()
	if t == nil {
		return nil
	}
	var out []releasedb.PriorityKey
	for k, level := range t.PriorityLevels(ctx, typ) {
		out = append(out, releasedb.PriorityKey{Key: k, Level: level})
	}
	// Exceptions de langue d'abord : sans release indexée, elles ne
	// peuvent pas apparaître au catalogue.
	for _, k := range append(append(t.ExemptKeys(ctx), a.pseLibraryLangKeys()...), t.AllKeys(ctx, typ)...) {
		out = append(out, releasedb.PriorityKey{Key: k})
	}
	return out
}

// psePriorityHooks relie la console à l'indexeur en cours.
func (a *App) psePriorityHooks(rt *pseRuntime) themes.PriorityHooks {
	current := func() *releasedb.Service {
		rt.mu.Lock()
		defer rt.mu.Unlock()
		return rt.indexer
	}
	return themes.PriorityHooks{
		Max:          releasedb.PriorityMax,
		EtherKeys:    a.pseEtherPriorityKeys,
		EtherOn:      pseEtherOn,
		EtherAllKeys: a.pseEtherAllKeys,
		Changed: func() {
			a.pseNoIndexReset()
			if ix := current(); ix != nil {
				ix.InvalidatePriority()
			}
		},
		Search: func(ctx context.Context, keys []core.RatingKey) (int, error) {
			ix := current()
			if ix == nil {
				return 0, fmt.Errorf("%w : indexation indisponible", themes.ErrInvalid)
			}
			n, err := ix.SearchNow(ctx, keys)
			if errors.Is(err, releasedb.ErrIndexerOff) {
				return 0, fmt.Errorf("%w : la recherche de releases est désactivée dans Ether-Remix", themes.ErrInvalid)
			}
			return n, err
		},
	}
}

// pseThemesIfReady renvoie les bibliothèques à thème déjà publiées, sans
// les préparer (appelé pendant le service d'une collection).
func (a *App) pseThemesIfReady() *themes.Service {
	t, _ := frontend.CurrentPSEThemes().(*themes.Service)
	return t
}
