package releasedb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/sfrapi"
	"github.com/braedonsaunders/ether/internal/store"
)

// SFRAPISourceID identifie les résumés par titre lus par l'API de
// StreamFusion (table pse_source_titles). Les releases elles-mêmes ne sont
// jamais copiées : la lecture les demande en direct.
const SFRAPISourceID = "sfr-api"

const (
	sfrAPIPage       = 2000
	sfrAPIMaxPages   = 10
	sfrAPISearchWait = 6 * time.Second
	sfrAPIPause      = 200 * time.Millisecond
	sfrAPIRetryRev   = time.Minute
	sfrAPISigKey     = "sfrapi_sig"
)

func sfrAPIPerimetre(cfg SFRSettings) sfrapi.Perimetre {
	return sfrapi.Perimetre{Prives: cfg.Private, Inconnus: cfg.Unknown}
}

// sfrAPIError garde un message sans adresse ni clé pour la console.
func sfrAPIError(err error) error {
	switch {
	case errors.Is(err, sfrapi.ErrCle), errors.Is(err, sfrapi.ErrInterdit):
		return fmt.Errorf("StreamFusion access refused: %w", core.ErrUnauthorized)
	default:
		return fmt.Errorf("StreamFusion API unavailable: %w", core.ErrSourceUnavailable)
	}
}

// searchSFRAPI demande les candidats à StreamFusion en direct, page par page,
// sans plafond de 200 : les filtres de saison et d'épisode s'appliquent avant
// la limite, côté serveur.
func searchSFRAPI(ctx context.Context, cfg SFRSettings, req core.SearchRequest) ([]core.Release, error) {
	cl, err := sfrapi.New(cfg.URL, cfg.Key)
	if err != nil {
		return nil, sfrAPIError(err)
	}
	ctx, cancel := context.WithTimeout(ctx, sfrAPISearchWait)
	defer cancel()
	q := sfrapi.Recherche{TMDBID: int(req.IDs.TMDB), MediaType: "movie", Limite: sfrAPIPage}
	if req.Type != core.TypeMovie {
		q.MediaType = "tv"
		if req.Season > 0 {
			q.Saison = &req.Season
		}
		if req.Episode > 0 {
			q.Episode = &req.Episode
		}
	}
	var rows []sfrRow
	var failed error
	per := sfrAPIPerimetre(cfg)
	for page := 0; ; page++ {
		if page >= sfrAPIMaxPages { // résultats tronqués : le dire plutôt que les présenter complets
			failed = sfrAPIError(sfrapi.ErrIndisponible)
			break
		}
		res, err := cl.Recherche(ctx, per, q)
		if errors.Is(err, sfrapi.ErrInterdit) && (per.Prives || per.Inconnus) {
			// Option non autorisée côté StreamFusion : les torrents publics restent
			// lisibles. Le curseur et les résultats déjà lus dépendent du périmètre
			// refusé : on repart de la première page, en public seulement.
			per = sfrapi.Perimetre{}
			rows, q.Apres, page = nil, nil, 0
			res, err = cl.Recherche(ctx, per, q)
		}
		if err != nil {
			failed = sfrAPIError(err)
			break
		}
		for _, r := range res.Elements {
			rows = append(rows, sfrRowFromAPI(r))
		}
		if res.Suivant == nil {
			break
		}
		q.Apres = res.Suivant
	}
	// Une pagination interrompue renvoie ce qui a été lu, avec l'erreur.
	return sfrCandidates(rows, req), failed
}

func sfrRowFromAPI(r sfrapi.Release) sfrRow {
	stamp := max(r.CreatedAt, r.UpdatedAt)
	return sfrRow{ID: r.ID, Name: r.RawTitle, Hash: r.InfoHash, Media: r.TMDBMediaType,
		Seasons: sfrJSONInts(r.Seasons), Episodes: sfrJSONInts(r.Episodes),
		Size: r.Size, TMDB: int64(r.TMDBID), Stamp: stamp}
}

func sfrJSONInts(ns []int) string {
	if len(ns) == 0 {
		return ""
	}
	b, _ := json.Marshal(ns)
	return string(b)
}

// Les preuves de cache peuvent évoluer sans changement du catalogue.
// Leur sélection est donc relue à chaque cycle, même à révision identique.
func (s *Service) runSFRAPI(ctx context.Context, cfg SFRSettings) {
	wait := sfrStartDelay
	for sleepCtx(ctx, wait) {
		wait = cfg.Every
		if err := s.sfrAPICycle(ctx, cfg); err != nil && ctx.Err() == nil {
			s.d.Logger.Warn("pse streamfusion api sync failed", "err", sfrAPILogError(err))
			// La dernière synchronisation réussie reste affichée avec l'échec.
			st := s.st.LoadSFRStatus(ctx)
			st.State, st.Error, st.API = "error", sfrAPIStatusError(err), true
			_ = s.st.sfrSetStatus(ctx, st)
			wait = min(cfg.Every, sfrRetry)
		}
	}
}

func sfrAPILogError(err error) string {
	switch {
	case errors.Is(err, sfrapi.ErrCle):
		return "clé refusée par StreamFusion"
	case errors.Is(err, sfrapi.ErrInterdit):
		return "option non autorisée côté StreamFusion"
	case errors.Is(err, sfrapi.ErrAbsent):
		return "API absente ou désactivée"
	case errors.Is(err, sfrapi.ErrInjoignable):
		return "StreamFusion injoignable"
	}
	return "synchronisation interrompue"
}

func sfrAPIStatusError(err error) string { return sfrAPILogError(err) }

// sfrAPIPerimeterShrinks : la signature enregistrée (révision|privés|inconnus|…)
// couvrait une catégorie que le périmètre actuel n'inclut plus.
func sfrAPIPerimeterShrinks(sig string, per sfrapi.Perimetre) bool {
	f := strings.Split(sig, "|")
	if len(f) < 3 {
		return false
	}
	return (f[1] == "true" && !per.Prives) || (f[2] == "true" && !per.Inconnus)
}

func (s *Service) sfrAPICycle(ctx context.Context, cfg SFRSettings) error {
	cl, err := sfrapi.New(cfg.URL, cfg.Key)
	if err != nil {
		return err
	}
	err = s.sfrAPISync(ctx, cl, cfg)
	if errors.Is(err, sfrapi.ErrCle) || errors.Is(err, sfrapi.ErrInterdit) || errors.Is(err, sfrapi.ErrAbsent) {
		// Accès retiré ou API coupée : les données de cette source disparaissent aussitôt.
		if cerr := s.st.ClearSourceTitles(ctx, SFRAPISourceID); cerr != nil {
			return cerr
		}
		_ = s.st.sfrSet(ctx, sfrAPISigKey, "")
	}
	return err
}

func (s *Service) sfrAPISync(ctx context.Context, cl *sfrapi.Client, cfg SFRSettings) error {
	// Le périmètre effectif ne dépasse jamais ce que StreamFusion autorise.
	base, err := cl.Etat(ctx, sfrapi.Perimetre{})
	if err != nil {
		return err
	}
	per := sfrAPIPerimetre(cfg)
	per.Prives = per.Prives && slices.Contains(base.CategoriesAutorisees, "prive")
	per.Inconnus = per.Inconnus && slices.Contains(base.CategoriesAutorisees, "inconnu")
	old, _ := s.st.sfrGet(ctx, sfrAPISigKey)
	if sfrAPIPerimeterShrinks(old, per) {
		// Catégorie retirée : ses titres disparaissent aussitôt, quoi qu'il arrive ensuite.
		if err := s.st.ClearSourceTitles(ctx, SFRAPISourceID); err != nil {
			return err
		}
		if err := s.st.sfrSet(ctx, sfrAPISigKey, ""); err != nil {
			return err
		}
		old = ""
	}
	etat := base
	if per.Prives || per.Inconnus {
		if etat, err = cl.Etat(ctx, per); err != nil {
			return err
		}
	}
	var filters *sfrapi.FiltresTitres
	var filterKey string
	if p := Playable(); etat.FiltresTitres && p.Enabled && !quality.Active(s.st.db) {
		filters, filterKey = sfrTitleSelection(p.Filter)
	}
	sum := sha256.Sum256([]byte(cfg.URL + filterKey))
	sig := fmt.Sprintf("%s|%t|%t|%s", etat.Revision, per.Prives, per.Inconnus, hex.EncodeToString(sum[:6]))
	n, rel, _ := s.st.CountSourceTitles(ctx, SFRAPISourceID)
	if old == sig && n > 0 && (filters == nil || !filters.EnCache) {
		// Rien à relire ; une purge de l'ancien import interrompue reprend ici.
		if err := s.sfrPurgeLegacy(ctx); err != nil {
			return err
		}
		return s.st.sfrSetStatus(ctx, SFRStatus{State: "ok", Last: s.d.Now().Unix(), Releases: rel, Titles: n, API: true})
	}
	var rows []SourceTitle
	for attempt := 0; ; attempt++ {
		if rows, err = s.sfrAPITitles(ctx, cl, per, filters, filterKey); err != nil {
			return err
		}
		again, err := cl.Etat(ctx, per)
		if err != nil {
			return err
		}
		if again.FiltresTitres != etat.FiltresTitres {
			return sfrapi.ErrProtocole
		}
		// Une révision qui bouge pendant le parcours : un second essai, puis
		// on applique quand même (la révision lue au départ force une nouvelle passe).
		if again.Revision == etat.Revision || attempt >= 1 {
			break
		}
		if !sleepCtx(ctx, sfrAPIRetryRev) {
			return ctx.Err()
		}
		if etat, err = cl.Etat(ctx, per); err != nil {
			return err
		}
		sig = fmt.Sprintf("%s|%t|%t|%s", etat.Revision, per.Prives, per.Inconnus, hex.EncodeToString(sum[:6]))
	}
	if _, err := s.st.ReplaceSourceTitles(ctx, SFRAPISourceID, rows); err != nil {
		return err
	}
	if err := s.st.sfrSet(ctx, sfrAPISigKey, sig); err != nil {
		return err
	}
	if err := s.sfrPurgeLegacy(ctx); err != nil {
		return err
	}
	n, rel, _ = s.st.CountSourceTitles(ctx, SFRAPISourceID)
	s.d.Logger.Info("pse streamfusion api sync done", "titles", n, "releases", rel)
	return s.st.sfrSetStatus(ctx, SFRStatus{State: "ok", Last: s.d.Now().Unix(), Releases: rel, Titles: n, API: true})
}

// sfrAPITitles parcourt /titres en mémoire (une petite structure par titre).
func (s *Service) sfrAPITitles(ctx context.Context, cl *sfrapi.Client, per sfrapi.Perimetre, filters *sfrapi.FiltresTitres, filterKey string) ([]SourceTitle, error) {
	var out []SourceTitle
	var after *string
	for {
		if err := s.sfrIdle(ctx); err != nil {
			return nil, err
		}
		page, err := cl.TitresFiltres(ctx, per, after, sfrAPIPage, filters)
		if err != nil {
			return nil, err
		}
		for _, t := range page.Elements {
			if t.TMDBID <= 0 {
				continue
			}
			var key core.RatingKey
			switch strings.ToLower(t.MediaType) {
			case "movie":
				key = core.MovieKey(int64(t.TMDBID))
			case "tv":
				key = core.ShowKey(int64(t.TMDBID))
			default:
				continue
			}
			row := SourceTitle{Key: key, Releases: t.Releases, FR: t.Langues.FR, Multi: t.Langues.Multi, VOSTFR: t.Langues.VostFR}
			if filters != nil && t.Selection.Releases > 0 {
				row.SelectionFilter = filterKey
				row.SelectionCount = t.Selection.Releases
				row.SelectionUntil = t.Selection.ExpirationCache
			}
			out = append(out, row)
		}
		if page.Suivant == nil {
			return out, nil
		}
		after = page.Suivant
		if !sleepCtx(ctx, sfrAPIPause) {
			return nil, ctx.Err()
		}
	}
}

// sfrPurgeLegacy retire par petits lots les releases de l'ancien import
// PostgreSQL (source sfr-db), devenues inutiles en mode API. Elles ne comptent
// déjà plus : la source n'est plus active (activeSourceIDs). Une interruption
// reprend au cycle suivant.
func (s *Service) sfrPurgeLegacy(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		res, err := s.st.db.ExecContext(ctx, `DELETE FROM pse_releases WHERE id IN (SELECT id FROM pse_releases WHERE source_id=? LIMIT 5000)`, SFRSourceID)
		if err != nil {
			return errors.New("purge de l'ancien import impossible")
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		if err := store.WaitWALBudget(ctx, s.st.db); err != nil {
			return err
		}
		if !sleepCtx(ctx, sfrAPIPause) {
			return ctx.Err()
		}
	}
}
