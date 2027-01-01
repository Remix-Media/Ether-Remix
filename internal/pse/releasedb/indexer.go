package releasedb

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

// Settings règle l'indexeur (variables d'environnement PSE_INDEXER_*).
type Settings struct {
	// Enabled : PSE_INDEXER=on. Désactivé par défaut.
	Enabled bool
	// Sources : PSE_INDEXER_SOURCES, identifiants d'indexeurs séparés par
	// des virgules. Vide : aucun appel par étapes, sinon les addons Stremio activés. Un indexeur
	// Newznab/Torznab n'est interrogé que s'il est listé ici.
	Sources []string
	// Daily : PSE_INDEXER_DAILY, requêtes maximum par source et par jour
	// UTC (défaut 1000). Pour un indexeur Newznab/Torznab, la limite est
	// aussi plafonnée à 5 % de sa limite quotidienne déclarée (50 si
	// inconnue hors Prowlarr). Une limite Prowlarr inconnue bloque le fond.
	Daily int
	// Pace : PSE_INDEXER_PACE, délai minimum entre deux requêtes (défaut
	// 10 s, minimum 2 s).
	Pace time.Duration
	// Types : PSE_INDEXER_TYPES, "movie", "show" ou les deux (défaut).
	Types []core.MediaType
	// SFR : import depuis une base StreamFusion Reborn (sfr.go).
	SFR SFRSettings
	// Alko : source Alkodiques par l'API de StreamFusion (alko_publish.go).
	Alko bool
	// PreDB : index des annonces de releases (predb.go).
	PreDB PreDBSettings
}

// LoadSettings lit la configuration depuis l'environnement.
func LoadSettings() Settings {
	s := Settings{Daily: 1000, Pace: 10 * time.Second, Types: []core.MediaType{core.TypeMovie, core.TypeShow}, SFR: LoadSFRSettings(), Alko: AlkoAPIEnabled(), PreDB: LoadPreDBSettings()}
	switch strings.ToLower(strings.TrimSpace(pseenv.Get("PSE_INDEXER"))) {
	case "on", "1", "true", "yes", "oui":
		s.Enabled = !pseenv.Passive()
	}
	for _, id := range strings.Split(pseenv.Get("PSE_INDEXER_SOURCES"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			s.Sources = append(s.Sources, id)
		}
	}
	if n, err := strconv.Atoi(strings.TrimSpace(pseenv.Get("PSE_INDEXER_DAILY"))); err == nil && n >= 0 {
		s.Daily = n
	}
	if d, err := time.ParseDuration(strings.TrimSpace(pseenv.Get("PSE_INDEXER_PACE"))); err == nil {
		s.Pace = d
	}
	if s.Pace < 2*time.Second {
		s.Pace = 2 * time.Second
	}
	if v := strings.TrimSpace(pseenv.Get("PSE_INDEXER_TYPES")); v != "" {
		s.Types = nil
		for _, t := range strings.Split(v, ",") {
			switch strings.ToLower(strings.TrimSpace(t)) {
			case "movie", "movies", "film", "films":
				s.Types = append(s.Types, core.TypeMovie)
			case "show", "shows", "series", "série", "séries":
				s.Types = append(s.Types, core.TypeShow)
			}
		}
	}
	return s
}

// Deps relie l'indexeur à l'application.
type Deps struct {
	DB             *sql.DB
	Feed           func(context.Context, core.SearchRequest) []core.Release
	RSSSourceIDs   func(context.Context) ([]string, error)
	Remember       func(context.Context, core.RatingKey, []core.Release)
	ReferenceReady func(context.Context, core.RatingKey) bool
	Config         func() config.Config
	Browse         func(context.Context, core.BrowseQuery) (core.Page, error)
	Search         func(context.Context, core.SearchRequest) ([]core.Release, error)
	Active         func() bool // une lecture est en cours : l'indexation attend
	// Resolve relie une release analysée à un titre du catalogue (série ou
	// film), en l'ajoutant au catalogue s'il n'y est pas encore (pre).
	Resolve func(context.Context, core.ReleaseInfo) (core.Title, bool)
	// Priority renvoie les titres à indexer avant le reste du catalogue
	// (bibliothèques à thème, priorités de la console) ; facultatif.
	Priority func(context.Context, core.MediaType) []PriorityKey
	// Excluded liste les titres que l'indexeur ne cherche pas de lui-même
	// (clés de films et de séries) ; facultatif. En cas d'erreur, rien n'est
	// cherché et les files restent intactes.
	Excluded func(context.Context) (map[core.RatingKey]bool, error)
	Now      func() time.Time
	Logger   *slog.Logger
	Settings Settings
}

// Service indexe le catalogue en arrière-plan.
type Service struct {
	activity activityLog
	d        Deps
	st       *Store
	mu       sync.Mutex
	queue    map[core.MediaType][]core.Title
	prio     map[core.MediaType][]core.Title
	prioAt   map[core.MediaType]time.Time
	levels   map[core.RatingKey]int
	urgent   map[core.MediaType][]core.Title // « Chercher maintenant »
	// viewer : titres de urgent demandés par un spectateur, cherchés même
	// désactivés.
	viewer  map[core.RatingKey]bool
	turn    int
	done    int
	stop    context.CancelFunc
	sfrStop context.CancelFunc
	preStop context.CancelFunc
	openSFR func(context.Context, string) (sfrReader, error)
	wg      sync.WaitGroup
}

const (
	pageSize       = 50
	sourceTimeout  = 45 * time.Second
	refreshFound   = 14 * 24 * time.Hour
	refreshMissing = 7 * 24 * time.Hour
	refreshRecent  = 2 * 24 * time.Hour
	refreshFailed  = 24 * time.Hour // panne : nouvel essai le lendemain
	maintainEvery  = time.Hour
	recentWindow   = 60 * 24 * time.Hour
	priorityEvery  = 30 * time.Minute
	priorityMax    = 2000
	riskEvery      = 2 * time.Minute // relecture des titres risqués (risk.go)
)

// New construit le service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	st := NewStore(d.DB)
	st.now = d.Now
	return &Service{d: d, st: st, queue: map[core.MediaType][]core.Title{},
		prio: map[core.MediaType][]core.Title{}, prioAt: map[core.MediaType]time.Time{},
		levels: map[core.RatingKey]int{}, urgent: map[core.MediaType][]core.Title{}}
}

// Store donne accès aux releases indexées.
func (s *Service) Store() *Store { return s.st }

// Start prépare le catalogue « lisible uniquement » puis lance la boucle
// d'indexation si elle est activée.
func (s *Service) Start() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.syncPlayable(context.Background())
		s.maintain(context.Background())
		s.refreshRisk(context.Background())
	}()
	if cfg := s.d.Settings.SFR; !cfg.Enabled || !cfg.API {
		// Plus de source par API : ses résumés ne comptent plus.
		s.wg.Add(1)
		go func() { defer s.wg.Done(); _ = s.st.ClearSourceTitles(context.Background(), SFRAPISourceID) }()
	}
	if cfg := s.d.Settings.SFR; cfg.Enabled {
		ctx, cancel := context.WithCancel(context.Background())
		s.sfrStop = cancel
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.watchSFRCache(ctx) }()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runSFR(ctx, cfg)
		}()
	}
	if cfg := s.d.Settings.PreDB; cfg.Active() {
		ctx, cancel := context.WithCancel(context.Background())
		s.preStop = cancel
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.runPreDB(ctx, cfg) }()
	}
	if !s.d.Settings.Enabled || len(s.d.Settings.Types) == 0 {
		s.d.Logger.Info("pse release indexer disabled (set PSE_INDEXER=on to enable)")
		// Sans boucle d'indexation, les exceptions VFQ peuvent encore
		// changer au fil du temps ou après une correction du catalogue.
		if p := Playable(); p.Enabled && p.HideQuebec {
			ctx, cancel := context.WithCancel(context.Background())
			s.stop = cancel
			s.wg.Go(func() { s.watchQuebec(ctx) })
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.d.Logger.Info("pse release indexer started", "pace", s.d.Settings.Pace.String(), "daily", s.d.Settings.Daily)
		t := time.NewTicker(s.d.Settings.Pace)
		defer t.Stop()
		lastMaintain, lastRisk := s.d.Now(), s.d.Now()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			if now := s.d.Now(); now.Sub(lastMaintain) >= maintainEvery {
				lastMaintain = now
				s.maintain(ctx)
			}
			if now := s.d.Now(); now.Sub(lastRisk) >= riskEvery {
				lastRisk = now
				s.refreshRisk(ctx)
			}
			if s.d.Active != nil && s.d.Active() {
				continue
			}
			// An exhausted daily budget is normal; keep ticking for maintenance
			// and let indexing resume when the UTC daily budget resets.
			if err := s.Step(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, errNothingToDo) && !errors.Is(err, core.ErrBudgetExhausted) {
				s.d.Logger.Warn("pse release indexer step failed", "err", err)
			}
		}
	}()
}

func (s *Service) syncPlayable(ctx context.Context) {
	p := Playable()
	if !p.Enabled {
		if err := s.st.ForgetPlayable(ctx); err != nil {
			s.d.Logger.Warn("pse playable reset failed", "err", err)
		}
		return
	}
	n, err := s.st.SyncPlayable(ctx, p)
	if err != nil {
		s.d.Logger.Warn("pse playable rebuild failed", "err", err)
		return
	}
	s.d.Logger.Info("pse playable-only catalogue enabled", "min", p.Min, "filter", p.raw, "pending", p.Pending, "rebuilt", n)
}

// activeSourceIDs liste les indexeurs activés dans Ether : les releases
// d'une source supprimée ou désactivée ne comptent plus.
func (s *Service) activeSourceIDs() []string {
	if s.d.Config == nil {
		return nil
	}
	ids := []string{}
	for _, ix := range s.d.Config().EffectiveIndexers() {
		if ix.Enabled && ix.ID != "" {
			ids = append(ids, ix.ID)
		}
	}
	if s.d.Settings.SFR.Enabled && !s.d.Settings.SFR.API { // en mode API, ses résumés comptent à part
		ids = append(ids, SFRSourceID)
	}
	if s.d.Settings.Alko {
		ids = append(ids, AlkoSourceID)
	}
	if s.d.Settings.PreDB.Active() {
		ids = append(ids, PreDBSourceID)
	}
	return ids
}

func (s *Service) observationSources(ctx context.Context) ([]string, error) {
	ids := s.activeSourceIDs()
	if s.d.RSSSourceIDs == nil {
		return ids, nil
	}
	rss, err := s.d.RSSSourceIDs(ctx)
	return append(ids, rss...), err
}

// maintain purge les observations expirées et applique la liste des
// sources actives (freshness.go).
func (s *Service) maintain(ctx context.Context) {
	_, _ = s.st.db.ExecContext(ctx, "DELETE FROM pse_index_activity WHERE day<?", s.d.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02"))
	ids, err := s.observationSources(ctx)
	if err != nil {
		return
	}
	res, err := s.st.Maintain(ctx, s.d.Now(), ids, Playable())
	if err != nil {
		if ctx.Err() == nil {
			s.d.Logger.Warn("pse release maintenance failed", "err", err)
		}
		return
	}
	if res.Expired > 0 || res.Recomputed > 0 {
		s.d.Logger.Info("pse release maintenance", "expired", res.Expired, "recomputed", res.Recomputed)
	}
}

// Close arrête la boucle.
func (s *Service) Close() {
	if s.sfrStop != nil {
		s.sfrStop()
	}
	if s.preStop != nil {
		s.preStop()
	}
	if s.stop != nil {
		s.stop()
	}
	s.wg.Wait()
}

var errNothingToDo = errors.New("nothing to index")

// Step indexe le prochain titre à échéance (un seul par appel).
func (s *Service) Step(ctx context.Context) error {
	if pseenv.Passive() {
		return ErrIndexerOff
	}
	sources := s.sources()
	if len(sources) == 0 && !pseenv.Staged() {
		return errNothingToDo
	}
	t, err := s.next(ctx)
	if err != nil {
		return err
	}
	return s.IndexTitle(ctx, t, sources)
}

type source struct {
	id, name string
	limit    int
}

// sources liste les sources interrogées et leur limite quotidienne.
func (s *Service) sources() []source {
	// Explicit empty selection; an empty setting retains legacy Stremio auto mode.
	if len(s.d.Settings.Sources) == 1 && s.d.Settings.Sources[0] == "__none__" {
		return nil
	}
	cfg := s.d.Config()
	staged := pseenv.Staged()
	explicit := map[string]bool{}
	for _, id := range s.d.Settings.Sources {
		explicit[id] = true
	}
	var out []source
	for _, ix := range cfg.EffectiveIndexers() {
		if !ix.Enabled || ix.ID == "" {
			continue
		}
		if ix.ID == core.SFRSearchIndexerID && s.d.Settings.SFR.API {
			continue // lue en direct, jamais copiée release par release
		}
		if staged && (!ix.IsProwlarr() || ix.UsesBackend() || ix.IsAddon() || ix.IsStremio()) {
			continue
		}
		stremio := ix.Kind == config.IndexerKindStremio
		if len(explicit) > 0 && !explicit[ix.ID] {
			continue
		}
		if len(explicit) == 0 && (staged || !stremio || ix.IsProwlarr()) {
			continue
		}
		limit := s.d.Settings.Daily
		if ix.IsProwlarr() {
			// Le transport applique aussi la fenêtre glissante de l'indexeur.
			// Ne jamais extrapoler une limite horaire sur 24 heures.
			limit = min(limit, ix.ProwlarrBackgroundLimit())
		} else if !stremio {
			share := 50
			if ix.DailyLimit > 0 {
				share = ix.DailyLimit / 20
			}
			limit = min(limit, share)
		}
		if limit > 0 {
			out = append(out, source{id: ix.ID, name: ix.Name, limit: limit})
		}
	}
	return out
}

func (s *Service) exclusions(ctx context.Context) (map[core.RatingKey]bool, error) {
	if s.d.Excluded == nil {
		return nil, nil
	}
	return s.d.Excluded(ctx)
}

// excluded : un épisode ou une saison suit sa série.
func excluded(off map[core.RatingKey]bool, key core.RatingKey) bool {
	if k := key.Kind(); k == core.KindEpisode || k == core.KindSeason {
		key = core.ShowKey(key.TMDB())
	}
	return off[key]
}

// next choisit le prochain titre à échéance, en alternant films et séries
// et en parcourant le catalogue par popularité décroissante.
func (s *Service) next(ctx context.Context) (core.Title, error) {
	// Lu une fois, avant de retirer quoi que ce soit d'une file.
	off, err := s.exclusions(ctx)
	if err != nil {
		return core.Title{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	types := s.d.Settings.Types
	now := s.d.Now()
	for range types {
		typ := types[s.turn%len(types)]
		s.turn++
		// Alternate recovery with the normal catalogue so a large old index
		// cannot indefinitely starve new titles or explicit priorities.
		if (s.turn-1)/len(types)%2 == 0 {
			if t, ok, err := s.nextReferenceBackfill(ctx, typ, now, off); err != nil {
				return core.Title{}, err
			} else if ok {
				return t, nil
			}
		}
		if t, ok, err := s.nextPriority(ctx, typ, now, off); err != nil {
			return core.Title{}, err
		} else if ok {
			return t, nil
		}
		for scanned := 0; scanned < 4*pageSize; scanned++ {
			if len(s.queue[typ]) == 0 {
				if err := s.fill(ctx, typ); err != nil {
					return core.Title{}, err
				}
				if len(s.queue[typ]) == 0 {
					break
				}
			}
			t := s.queue[typ][0]
			s.queue[typ] = s.queue[typ][1:]
			if t.Key.Kind() == core.KindLocal || excluded(off, t.Key) {
				continue
			}
			due, err := s.st.dueAt(ctx, t.Key)
			if err != nil {
				return core.Title{}, err
			}
			if due.IsZero() || !due.After(now) {
				return t, nil
			}
		}
	}
	return core.Title{}, errNothingToDo
}

// nextPriority renvoie le prochain titre prioritaire à échéance. La liste
// est relue au plus toutes les 30 minutes.
func (s *Service) nextPriority(ctx context.Context, typ core.MediaType, now time.Time, off map[core.RatingKey]bool) (core.Title, bool, error) {
	for len(s.urgent[typ]) > 0 {
		t := s.urgent[typ][0]
		s.urgent[typ] = s.urgent[typ][1:]
		viewer := s.viewer[t.Key]
		delete(s.viewer, t.Key)
		if t.Key.Kind() == core.KindLocal || !viewer && excluded(off, t.Key) {
			continue
		}
		return t, true, nil
	}
	if s.d.Priority == nil {
		return core.Title{}, false, nil
	}
	if len(s.prio[typ]) == 0 && now.Sub(s.prioAt[typ]) >= priorityEvery {
		s.prioAt[typ] = now
		// Retirés avant la limite : ils n'y prennent pas de place.
		wanted := slices.DeleteFunc(s.d.Priority(ctx, typ), func(p PriorityKey) bool { return excluded(off, p.Key) })
		keys, levels := orderPriority(wanted)
		for k, l := range levels {
			s.levels[k] = l
		}
		if len(keys) > 0 {
			page, err := s.d.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: typ, IncludeKeys: keys}, Sort: core.SortPopularity, Desc: true, Limit: len(keys), NoTotal: true})
			if err != nil {
				return core.Title{}, false, err
			}
			// Le catalogue renvoie par popularité : les niveaux passent avant.
			sort.SliceStable(page.Items, func(i, j int) bool { return levels[page.Items[i].Key] > levels[page.Items[j].Key] })
			s.prio[typ] = page.Items
		}
	}
	for len(s.prio[typ]) > 0 {
		t := s.prio[typ][0]
		s.prio[typ] = s.prio[typ][1:]
		if t.Key.Kind() == core.KindLocal || excluded(off, t.Key) {
			continue
		}
		due, err := s.st.dueFor(ctx, t.Key, s.levels[t.Key])
		if err != nil {
			return core.Title{}, false, err
		}
		if due.IsZero() || !due.After(now) {
			return t, true, nil
		}
	}
	return core.Title{}, false, nil
}

// fill charge la page suivante du catalogue ; en fin de catalogue, le
// parcours reprend au début.
func (s *Service) fill(ctx context.Context, typ core.MediaType) error {
	off, err := s.st.cursor(ctx, typ)
	if err != nil {
		return err
	}
	page, err := s.d.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: typ}, Sort: core.SortPopularity, Desc: true, Offset: off, Limit: pageSize, NoTotal: true})
	if err != nil {
		return err
	}
	next := off + len(page.Items)
	if len(page.Items) < pageSize {
		next = 0
	}
	if err := s.st.setCursor(ctx, typ, next); err != nil {
		return err
	}
	s.queue[typ] = append(s.queue[typ], page.Items...)
	return nil
}

// IndexTitle interroge chaque source pour un titre et enregistre ce qui
// est trouvé.
func (s *Service) IndexTitle(ctx context.Context, t core.Title, sources []source) error {
	return s.indexTitle(ctx, t, sources, nil)
}

// SearchRequest uses the same ordering, admission rules and counters as the
// scheduled scan. PRE metadata is never returned as a playback URL.
func (s *Service) SearchRequest(ctx context.Context, req core.SearchRequest) ([]core.Release, error) {
	if !s.d.Settings.Enabled || !pseenv.Staged() || req.IDs.TMDB <= 0 || s.d.Active != nil && s.d.Active() {
		return nil, core.ErrBudgetExhausted
	}
	key := core.MovieKey(req.IDs.TMDB)
	if req.Type == core.TypeEpisode {
		key = core.EpisodeKey(req.IDs.TMDB, req.Season, req.Episode)
	}
	t := core.Title{
		Key: key, Type: req.Type, IDs: req.IDs, Year: req.Year, Season: req.Season, Episode: req.Episode,
		Title: req.Title, OriginalTitle: req.OriginalTitle, EnglishTitle: req.EnglishTitle, AlternativeTitles: req.AlternativeTitles,
	}
	var results []core.Release
	err := s.indexTitle(ctx, t, s.sources(), &results)
	return results, err
}

func (s *Service) indexTitle(ctx context.Context, t core.Title, sources []source, results *[]core.Release) error {
	if pseenv.Passive() {
		return ErrIndexerOff
	}
	// Local files, including personal videos, must never be sent to external indexers.
	if t.Key.Kind() == core.KindLocal {
		return nil
	}
	// A recent SeerrCatalog availability replaces this duplicate catalogue check.
	if !LibraryEnabled() && seerrcatalog.Trusted(ctx, s.st.db, t.Key) {
		return nil
	}
	req := core.SearchRequest{
		Type: t.Type, IDs: t.IDs, Year: t.Year, Released: t.Released, Anime: t.IsAnime(), AbsoluteEpisode: t.AbsoluteEpisode,
		Title: t.Title, OriginalTitle: t.OriginalTitle, EnglishTitle: t.EnglishTitle, AlternativeTitles: t.AlternativeTitles,
	}
	season, episode := 0, 0
	if t.Type == core.TypeEpisode {
		season, episode = t.Season, t.Episode
		req.Season, req.Episode = season, episode
	}
	if t.Type == core.TypeShow {
		// Une série est représentée par son premier épisode.
		season, episode = 1, 1
		req.Type, req.Season, req.Episode, req.AbsoluteEpisode = core.TypeEpisode, 1, 1, 1
	}
	req = CheckSeriesIdentity(ctx, s.st.db, req)
	now := s.d.Now()
	// Issue de chaque source : réussie (complète, éventuellement sans
	// résultat), partielle (erreur avec des résultats), en panne ou sans
	// budget. Seule une recherche réussie efface les releases disparues.
	found, asked, denied, failed, partial := 0, 0, 0, 0, 0
	seen := map[string]bool{}
	rss := map[string][]Release{}
	if pseenv.Staged() {
		if err := s.localStages(ctx, t, req, seen, rss, results); err != nil {
			return err
		}
		found = len(seen)
		if found > 0 || (results == nil && len(sources) == 0) {
			asked++
		}
	}
	for _, src := range sources {
		if pseenv.Staged() && len(seen) >= 2 {
			break
		}
		event := s.beginSearch(t, src)
		sctx, cancel := context.WithTimeout(s.budgetContext(ctx, src), sourceTimeout)
		sctx, coverage := core.WithSearchCoverage(sctx)
		rels, err := s.d.Search(sctx, req)
		cancel()
		// The manager may merge partial answers and return a nil error.
		// Such an answer cannot invalidate previously indexed observations.
		if err == nil && coverage.Incomplete() {
			err = core.ErrSourceUnavailable
		}
		if ctx.Err() != nil {
			s.finishSearch(ctx, event, len(rels), ctx.Err())
		} else {
			s.finishSearch(ctx, event, len(rels), err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && len(rels) == 0 {
			if errors.Is(err, core.ErrBudgetExhausted) {
				denied++
			} else {
				failed++
			}
			continue
		}
		asked++
		// Une source qui marque le cache (⚡, +…) sur au moins une release
		// le marque sur toutes : ses flux non marqués ne sont pas en cache.
		marks := false
		for _, r := range rels {
			marks = marks || len(r.DebridCached) > 0 || len(r.DebridUncached) > 0
		}
		batch := rss[src.id]
		var references []core.Release
		for _, r := range rels {
			if releaseparse.AssociationReason(req, r) != "" || releaseparse.ReferenceReason(r) != "" {
				continue
			}
			cached := r.DebridCached
			if !marks {
				cached = cachedHints(r)
			}
			if src.id == XDCCSourceID || src.id == "remix-amule" || src.id == "remix-slskd" {
				cached = nil // un paquet XDCC se télécharge d'abord : jamais « en cache »
			}
			if src.id == FTPSourceID && FTPCopyFirst.Load() {
				cached = nil // copie complète avant lecture
			}
			batch = append(batch, FromCore(t, season, episode, src.id, r, cached))
			if r.IndexerID == "" {
				r.IndexerID = src.id
			}
			references = append(references, r)
			if pseenv.Staged() {
				if name := releaseparse.NormalizeTitle(r.Name); name != "" && qualifiesStage(ctx, r.Name, r.Info.Height) {
					seen[name] = true
				}
			}
			if results != nil {
				*results = append(*results, r)
			}
		}
		if err != nil {
			// Résultats partiels : on garde aussi les anciennes releases.
			partial++
			if err := s.st.Save(ctx, batch, now); err != nil {
				return err
			}
		} else if _, err := s.st.Replace(ctx, Scope{SourceID: src.id, TitleKey: t.Key, Season: season, Episode: episode}, batch, now); err != nil {
			return err
		}
		s.rememberStage(ctx, t, req, references)
		if pseenv.Staged() {
			found = len(seen)
		} else {
			found += len(batch)
		}
	}
	refkey := t.Key
	if t.Type == core.TypeShow {
		refkey = core.EpisodeKey(t.Key.TMDB(), 1, 1)
	}
	if LibraryEnabled() && asked > 0 && denied == 0 && failed == 0 && partial == 0 && s.d.ReferenceReady != nil && s.d.ReferenceReady(ctx, refkey) {
		if _, err := s.st.db.ExecContext(ctx, `DELETE FROM pse_reference_backfill WHERE title_key=?`, t.Key); err != nil {
			return err
		}
	}
	if p := Playable(); p.Enabled {
		if err := s.st.RefreshPlayable(ctx, t.Key, p); err != nil {
			return err
		}
	}
	if asked == 0 && denied > 0 {
		// Budgets du jour épuisés : le titre reste à échéance.
		return core.ErrBudgetExhausted
	}
	next := now.Add(refreshMissing)
	status := "none"
	switch {
	case !t.Released.IsZero() && now.Sub(t.Released) < recentWindow:
		next = now.Add(refreshRecent)
	case found > 0:
		next = now.Add(refreshFound)
	}
	if found > 0 {
		status = "found"
	}
	if failed > 0 || partial > 0 {
		// Une source n'a pas (entièrement) répondu : nouvel essai bientôt,
		// sans attendre le cycle normal.
		if status == "none" {
			status = "failed"
		} else {
			status = "partial"
		}
		next = now.Add(refreshFailed)
	}
	if asked == 0 {
		status = "failed"
	}
	if results != nil {
		if failed > 0 || partial > 0 || denied > 0 || asked == 0 || (len(seen) > 0 && len(*results) == 0) {
			core.NoteSearchIncomplete(ctx)
		}
		return nil
	}
	if err := s.st.markIndexed(ctx, t, found, status, now, next); err != nil {
		return err
	}
	s.mu.Lock()
	s.done++
	done := s.done
	s.mu.Unlock()
	if done%100 == 0 {
		if st, err := s.st.Stats(ctx, now); err == nil {
			s.d.Logger.Info("pse release indexer progress", "titles", st.Titles, "withReleases", st.TitlesWithReleases, "releases", st.Releases)
		}
	}
	return nil
}

// budgetContext limite la recherche à une source et à son budget PSE.
// Seules les requêtes de recherche sont admises : aucun téléchargement de
// NZB, aucune lecture d'octets, aucune vérification debrid (donc aucun
// appel à l'API AllDebrid depuis l'indexeur).
func (s *Service) budgetContext(ctx context.Context, src source) context.Context {
	skip := map[string]bool{}
	for _, ix := range s.d.Config().Indexers {
		if ix.ID != src.id {
			skip[ix.ID] = true
		}
	}
	ctx = core.WithIndexerSkip(ctx, skip)
	ctx = core.WithRemixSourceSearch(ctx)
	ctx = core.WithUnattendedSearch(ctx)
	ctx = core.WithIndexerPurpose(ctx, core.IndexerPurposeAvailability)
	return s.withHitQuota(ctx, map[string]int{src.id: src.limit})
}

// cachedHints renvoie les services debrid qui ont la release en cache,
// pour une source qui ne marque pas le cache. Un flux HTTP d'addon Stremio
// (AIOStreams…) y est un lien déjà débridé, lisible tout de suite : il
// compte comme en cache (« direct ») sauf s'il est marqué hors cache.
func cachedHints(r core.Release) []string {
	if len(r.DebridCached) > 0 || r.Protocol != core.ProtocolHTTP || len(r.DebridUncached) > 0 {
		return r.DebridCached
	}
	return []string{"direct"}
}

// RequestContext shares the opt-in, source selection and daily counters
// of unattended indexing. Local index and cache reads do not need admission.
func (s *Service) RequestContext(ctx context.Context) (context.Context, error) {
	if pseenv.Passive() || !s.d.Settings.Enabled || s.d.Active != nil && s.d.Active() {
		return ctx, core.ErrBudgetExhausted
	}
	allowed := map[string]int{}
	skip := map[string]bool{}
	for _, src := range s.sources() {
		allowed[src.id] = src.limit
	}
	for _, ix := range s.d.Config().Indexers {
		if allowed[ix.ID] == 0 {
			skip[ix.ID] = true
		}
	}
	if len(allowed) == 0 && !pseenv.Staged() {
		return ctx, core.ErrBudgetExhausted
	}
	ctx = core.WithIndexerSkip(ctx, skip)
	return s.withHitQuota(ctx, allowed), nil
}

// Scheduled and delegated searches share the same daily ledger. Refund an
// unused reservation on the day it was charged, even after midnight UTC.
func (s *Service) withHitQuota(ctx context.Context, allowed map[string]int) context.Context {
	return core.WithQuotaBudget(ctx, func(ctx context.Context, resource, id string, n int64) error {
		limit := allowed[id]
		if resource != "hit" || limit <= 0 || n == 0 || n > int64(limit) || n < -int64(limit) {
			return core.ErrBudgetExhausted
		}
		receipt := core.BackgroundReceiptFrom(ctx)
		if n < 0 {
			day, units, ok := receipt.Refund(id, -n)
			if !ok || units == 0 {
				return core.ErrBudgetExhausted
			}
			_, err := s.st.db.ExecContext(ctx, "UPDATE pse_index_budget SET hits=hits-? WHERE day=? AND source_id=? AND hits>=?", units, day, id, units)
			return err
		}
		now := s.d.Now()
		ok, err := s.st.spend(ctx, id, int(n), limit, now)
		if err != nil {
			return err
		}
		if !ok {
			return core.ErrBudgetExhausted
		}
		receipt.Charged(now.UTC().Format(time.DateOnly), id, n)
		return nil
	})
}
