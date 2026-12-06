package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/alko"
	"github.com/braedonsaunders/ether/internal/pse/alkoimport"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
	"github.com/braedonsaunders/ether/internal/pse/frenchcat"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/tmdb"
)

// Source « Alkodiques (API StreamFusion) » en option (PSE_ALKO, désactivée par
// défaut) : une ligne d'indexeur de plus dans le gestionnaire d'Ether, servie
// par internal/pse/alko depuis un miroir local, sans appel réseau à la
// recherche. Voir docs/pse/ALKODIQUES.fr.md.

const alkoSourceID = releasedb.AlkoSourceID

// alkoSealPurpose sépare le chiffrement des liens du miroir de celui de la
// bibliothèque de références.
const alkoSealPurpose = "pse-alko"

type pseAlkoState struct {
	mu  sync.Mutex
	key [32]byte
	svc *alko.Service
	imp *alkoimport.Service // fiches manquantes, « uniquement les Alkodiques »
}

// reloadAlko applique les réglages PSE_ALKO_* : arrêt de l'ancienne source,
// démarrage de la nouvelle. La clé entre dans l'empreinte de changement, jamais
// dans un journal.
func (rt *pseRuntime) reloadAlko(a *App) {
	st := &rt.alko
	s := alko.LoadSettings()
	raw, _ := json.Marshal(s)
	key := sha256.Sum256(raw)
	st.mu.Lock()
	defer st.mu.Unlock()
	if key == st.key && (st.svc != nil) == s.Enabled {
		return
	}
	st.key = key
	frontend.BumpPSEThemesGeneration()
	if st.svc != nil {
		st.svc.Close()
		st.svc = nil
		a.log.Info("source Alkodiques (API) Ether-Remix arrêtée")
	}
	if !s.Enabled || a.db == nil {
		return
	}
	log := a.log.With("component", "pse-alko")
	svc := &alko.Service{
		Settings: s, DB: a.db, Log: log,
		Seal: func(v string) (string, error) { return a.cfg.Seal(alkoSealPurpose, []byte(v)) },
		Open: func(v string) (string, error) { b, err := a.cfg.Unseal(alkoSealPurpose, v); return string(b), err },
		SelectionSignature: func() string {
			raw, _ := json.Marshal([]any{quality.Signature(a.db), frenchcat.Current(), releasedb.Playable(), a.releaseLibrary().Signature})
			return fmt.Sprintf("%x", sha256.Sum256(raw))
		},
		Publisher: &releasedb.AlkoPublisher{DB: a.db, Changed: a.pseAlkoOnlyRefresh, Select: a.referenceSelectionReason, Retain: func(ctx context.Context, key core.RatingKey, rs []core.Release) error {
			if pseRuntimeOf(a).associationPending.Load() {
				return errors.New("audit des associations en cours")
			}
			lib := a.releaseLibrary()
			lib.Accept = nil // Already selected by the publisher; errors must propagate.
			return lib.Save(ctx, key, rs)
		}},
		Idle: a.pseAlkoIdle,
	}
	if err := svc.Start(); err != nil {
		log.Warn("source Alkodiques (API) non démarrée", "err", err)
		return
	}
	st.svc = svc
	log.Info("source Alkodiques (API) Ether-Remix active", "intervalle", s.Every.String(), "filtreFR", s.LangFR)
}

// pseAlkoIdle attend la fin des lectures en cours : une lecture passe avant la
// synchronisation (même logique que l'import SFR).
func (a *App) pseAlkoIdle(ctx context.Context) error {
	for a.playback != nil && len(a.playback.Sessions()) > 0 {
		t := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
	return ctx.Err()
}

func (rt *pseRuntime) stopAlko() {
	st := &rt.alko
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.svc != nil {
		st.svc.Close()
		st.svc = nil
	}
}

func (a *App) startPSEAlko() {
	rt := pseRuntimeOf(a)
	rt.reloadAlko(a)
	a.pseAlkoOnlyRefresh()
	a.closers = append(a.closers, rt.stopAlko)
	a.startPSEAlkoImport()
}

// startPSEAlkoImport lance l'import des fiches manquantes ; il ne demande rien
// tant que « uniquement les Alkodiques » est désactivé.
func (a *App) startPSEAlkoImport() {
	if a.db == nil || a.catalog == nil {
		return
	}
	st := &pseRuntimeOf(a).alko
	imp := &alkoimport.Service{
		DB: a.db, Log: a.log.With("component", "pse-alko-import"),
		Types: pseAlkoImportTypes,
		Idle:  a.pseAlkoIdle,
		Fetch: func(ctx context.Context, key core.RatingKey) error {
			// Tâche de fond : le limiteur TMDB garde la priorité à la navigation.
			_, err := a.catalog.RefreshTitle(tmdb.Background(ctx), key, true)
			return err
		},
		// La synchronisation publie les fichiers des nouvelles fiches.
		Imported: func() {
			if svc := a.pseAlko(); svc != nil {
				svc.Wake()
			}
		},
	}
	imp.Start()
	st.mu.Lock()
	st.imp = imp
	st.mu.Unlock()
	a.closers = append(a.closers, imp.Close)
}

func pseAlkoImportTypes() []core.MediaType {
	if !releasedb.AlkoAPIEnabled() {
		return nil
	}
	s := alkoonly.Load()
	var out []core.MediaType
	if s.Movies {
		out = append(out, core.TypeMovie)
	}
	if s.Shows {
		out = append(out, core.TypeShow)
	}
	return out
}

func (a *App) pseAlkoImport() *alkoimport.Service {
	st := &pseRuntimeOf(a).alko
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.imp
}

// pseAlko renvoie la source active, ou nil.
func (a *App) pseAlko() *alko.Service {
	st := &pseRuntimeOf(a).alko
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.svc
}

// pseAlkoIdentity résume les réglages de la source quand elle est active ("" sinon).
func pseAlkoIdentity() string {
	if s := alko.LoadSettings(); s.Enabled {
		return s.Identity()
	}
	return ""
}

// alkoIndexers ajoute la ligne de la source aux indexeurs d'Ether quand elle
// est active : cache, filtres de langue et de qualité et classement restent
// ceux d'Ether. Priorité 0 : interrogée la première, sans appel réseau.
func alkoIndexers(rows []config.Indexer) []config.Indexer {
	s := alko.LoadSettings()
	if !s.Enabled {
		return rows
	}
	out := append([]config.Indexer(nil), rows...)
	return append(out, config.Indexer{ID: alkoSourceID, Name: releasedb.AlkoIndexerName, Kind: config.IndexerKindAddon, Protocol: "torrent",
		Enabled: true, Priority: 0, DailyLimit: 1000000, URL: "https://remix.invalid/alko/" + s.Identity()})
}

// alkoBackend relie la ligne à la source active (remplacée à chaque
// changement de réglages). La recherche lit le miroir local.
type alkoBackend struct{ a *App }

func (b alkoBackend) Search(ctx context.Context, req core.SearchRequest, _ func(context.Context, string) error) ([]core.Release, error) {
	svc := b.a.pseAlko()
	if svc == nil {
		return nil, nil
	}
	return svc.Search(ctx, req)
}

func (alkoBackend) FetchNZB(context.Context, core.Release, func(context.Context, string) error) ([]byte, error) {
	return nil, errors.New("Alkodiques : fichier AllDebrid, pas de NZB")
}

func (alkoBackend) ResolveTorrent(_ context.Context, r core.Release, _ func(context.Context, string) error) (core.Release, error) {
	return r, nil
}

// pseAlkoStatus est l'état affiché dans la console.
func (a *App) pseAlkoStatus(ctx context.Context) map[string]any {
	svc := a.pseAlko()
	if svc == nil {
		s := alko.LoadSettings()
		out := map[string]any{"active": false}
		if releasedb.AlkoAPIEnabled() {
			out["problem"] = s.Problem()
		}
		return out
	}
	out := map[string]any{"active": true, "state": svc.Status(ctx)}
	// « Uniquement les Alkodiques » : par type coché, filtre effectif ou en
	// attente d'un premier titre, et avancement de l'import.
	if types := pseAlkoImportTypes(); len(types) > 0 {
		only := map[core.MediaType]bool{}
		for _, t := range types {
			only[t] = alkoonly.Active(t)
		}
		out["only"] = only
		if imp := a.pseAlkoImport(); imp != nil {
			if st, err := imp.Status(ctx); err == nil {
				out["import"] = st
			}
		}
	}
	return out
}

// pseAlkoAPI répond aux actions Alkodiques de la console (/ether/api/pse/alko/…),
// réservées à l'administration comme le reste de la page PSE.
func (a *App) pseAlkoAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "méthode non autorisée", http.StatusMethodNotAllowed)
		return
	}
	switch strings.TrimPrefix(r.URL.Path, "/alko/") {
	case "test":
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		// Corps facultatif : valeurs saisies, pas encore enregistrées.
		var draft struct {
			URL string `json:"url"`
			Key string `json:"key"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&draft); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "requête invalide", http.StatusBadRequest)
			return
		}
		s := alko.LoadSettings().Draft(draft.URL, draft.Key)
		s.Enabled = true
		writePSEJSON(w, http.StatusOK, alko.Test(ctx, s, nil))
	case "setup":
		// Préremplissage de l'assistant : la clé n'est jamais renvoyée.
		s := alko.LoadSettings()
		writePSEJSON(w, http.StatusOK, map[string]any{"enabled": s.Enabled, "url": s.URL, "keySet": s.Key != ""})
	case "sync":
		svc := a.pseAlko()
		if svc == nil {
			writePSEJSON(w, http.StatusOK, map[string]any{"ok": false, "message": "Source Alkodiques désactivée ou incomplète"})
			return
		}
		svc.Wake()
		if imp := a.pseAlkoImport(); imp != nil {
			imp.Wake()
		}
		writePSEJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Synchronisation lancée"})
	default:
		http.NotFound(w, r)
	}
}

// pseAlkoOnlyRefresh relit « uniquement les Alkodiques » (réglages et titres
// disponibles) et périme les listes mises en cache.
func (a *App) pseAlkoOnlyRefresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := alkoonly.Refresh(ctx, a.db, releasedb.AlkoAPIEnabled()); err != nil {
		a.log.Warn("filtre Alkodiques non actualisé", "err", err)
	}
	if a.catalog != nil {
		a.catalog.PSEListsChanged()
	}
	frontend.BumpPSEThemesGeneration()
}

// pseAlkoTitleSeen suit un fichier vérifié trouvé hors synchronisation : les
// listes mises en cache sont périmées, et le filtre est relu tant qu'un type
// coché attend son premier titre.
func (a *App) pseAlkoTitleSeen() {
	for _, t := range pseAlkoImportTypes() {
		if !alkoonly.Active(t) {
			a.pseAlkoOnlyRefresh()
			return
		}
	}
	if a.catalog != nil {
		a.catalog.PSEListsChanged()
	}
	frontend.BumpPSEThemesGeneration()
}
