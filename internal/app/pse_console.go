package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/braedonsaunders/ether/internal/animemap"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontend/kit/route"
	"github.com/braedonsaunders/ether/internal/frontend/kit/scrobview"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/pse/audiobookmetadata"
	"github.com/braedonsaunders/ether/internal/pse/console"
	"github.com/braedonsaunders/ether/internal/pse/discovery"
	"github.com/braedonsaunders/ether/internal/pse/frenchcat"
	"github.com/braedonsaunders/ether/internal/pse/jukebox"
	"github.com/braedonsaunders/ether/internal/pse/layouts"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/music"
	"github.com/braedonsaunders/ether/internal/pse/notifyfr"
	"github.com/braedonsaunders/ether/internal/pse/nuvio"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/pse/scrobpush"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/pse/statistics"
	"github.com/braedonsaunders/ether/internal/pse/submaker"
	"github.com/braedonsaunders/ether/internal/pse/themes"
	"github.com/braedonsaunders/ether/internal/pse/xperience"
)

// pseRuntime regroupe l'état des ajouts PSE d'une instance d'App, sans
// ajouter de champ à la structure d'Ether.
type pseRuntime struct {
	animeMap           atomic.Pointer[animemap.Service]
	bookMetadataOnce   sync.Once
	bookMetadata       *audiobookmetadata.Service
	associationPending atomic.Bool
	associationFailed  atomic.Bool

	ownedOnce         sync.Once
	local             *localmedia.Library
	ib                *music.IBroadcast
	ibAccounts        map[int64]*music.IBroadcast
	localKick, ibKick chan struct{}
	submakerOnce      sync.Once
	submaker          *submaker.Service
	qualityOnce       sync.Once
	quality           *quality.Service
	addons            music.AddonRegistry
	statistics        statistics.Service
	once              sync.Once
	mu                sync.Mutex
	requests          *requests.Service
	seerr             *seerrcatalog.Service
	indexer           *releasedb.Service
	music             atomic.Pointer[music.Server]
	musicConf         music.Settings
	musicAccounts     [32]byte
	ownedMusic        string // empreinte de pse_music_owned au dernier rechargement
	scrob             atomic.Pointer[scrobpush.Pusher]
	plOnce            sync.Once
	playlists         *music.PlaylistSync
	thOnce            sync.Once
	themes            *themes.Service
	// exemptKick relance la mise à jour des exceptions de langue.
	exemptKick chan struct{}
	// libraryLang : titres des bibliothèques Ether « toutes langues » (mu).
	libraryLang pseLangState
	// noIndex : titres que l'indexeur ne cherche pas ; nil : à relire.
	noIndexGen    atomic.Uint64
	noIndexBuilds atomic.Uint64
	noIndexMu     sync.Mutex
	noIndex       pseNoIndex
	// seerrSig résume les derniers titres SeerrCatalog rangés.

	seerrSig  atomic.Value
	lfmOnce   sync.Once
	lastfm    *music.Scrobbler
	torrent   pseTorrentState // client BitTorrent (PSE_TORRENT)
	peers     psePeerState
	xdcc      pseXdccState // source XDCC (PSE_XDCC)
	ftp       pseFTPState  // source FTP / SFTP (PSE_FTP)
	alko      pseAlkoState // source Alkodiques par l'API (PSE_ALKO)
	nuvioOnce sync.Once
	nuvio     *nuvio.Service // liaison Nuvio par spectateur
	// stremio : expérience et images signées de l'application Stremio.
	stremio atomic.Pointer[pseStremioSurface]
}

// scrobbler prépare l'envoi des écoutes à Last.fm.
func (rt *pseRuntime) scrobbler(a *App) *music.Scrobbler {
	rt.lfmOnce.Do(func() {
		rt.lastfm = &music.Scrobbler{
			DB:      a.db,
			Library: music.NewLibrary(a.db),
			Sealer:  a.cfg,
			Key:     music.LastFMKey,
			Secret:  music.LastFMSecret,
			Log:     a.log.With("component", "pse-lastfm"),
		}
	})
	return rt.lastfm
}

// playlistSync prépare l'import des playlists Deezer et Last.fm.
func (rt *pseRuntime) playlistSync(a *App) *music.PlaylistSync {
	rt.plOnce.Do(func() {
		rt.playlists = &music.PlaylistSync{
			Store:     &music.Playlists{DB: a.db},
			Deezer:    music.NewDeezerSource(nil, nil),
			LastFMKey: music.LastFMKey,
			Log:       a.log.With("component", "pse-playlists"),
		}
	})
	return rt.playlists
}

var pseRuntimes sync.Map // *App -> *pseRuntime

func pseRuntimeOf(a *App) *pseRuntime {
	v, _ := pseRuntimes.LoadOrStore(a, &pseRuntime{})
	return v.(*pseRuntime)
}

// prepare lit une fois les réglages enregistrés depuis la console.
func (rt *pseRuntime) prepare(a *App) {
	rt.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := console.LoadOverrides(ctx, a.db); err != nil {
			a.log.Warn("réglages Ether-Remix illisibles, variables d'environnement seules", "err", err)
		}
		if err := rt.addons.Load(ctx, a.db); err != nil {
			a.log.Warn("cache du registre musical illisible", "err", err)
		}
		rt.statistics.HTTP = egress.Client(egress.CapMetadata, 90*time.Second)
		if err := rt.statistics.Load(ctx, a.db); err != nil {
			a.log.Warn("cache des totaux TMDB illisible")
		}
		frenchcat.Override(frenchcat.Load())
		releasedb.OverridePlayable(releasedb.LoadPlayable())
	})
}

func (rt *pseRuntime) stopIndexer() {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.indexer != nil {
		rt.indexer.Close()
		rt.indexer = nil
	}
}

func (rt *pseRuntime) restartIndexer(a *App) {
	if a.catalog == nil || rt.associationPending.Load() {
		return
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.indexer != nil {
		rt.indexer.Close()
	}
	rt.indexer = a.newPSEIndexer()
	frontend.SetPSERisk(releasedb.RiskMarker{}) // titres risqués dans Plex, Jellyfin et les affiches
	rt.indexer.Start()
}

func (rt *pseRuntime) reloadMusic(a *App) {
	cfg := music.LoadSettings()
	accounts, _ := json.Marshal(a.cfg.Get().Debrid.Providers)
	fingerprint := sha256.Sum256(accounts)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.music.Load() != nil && cfg == rt.musicConf && fingerprint == rt.musicAccounts {
		return
	}
	rt.musicConf, rt.musicAccounts = cfg, fingerprint
	rt.ownedMusic = a.ownedMusicFingerprint(context.Background()) // état de la musique personnelle pris en compte
	if !cfg.Enabled() && !a.hasOwnedMusic(context.Background()) {
		rt.music.Store(nil)
		frontend.SetPSEMusic(nil)
		return
	}
	srv := a.newPSEMusic(cfg)
	rt.music.Store(srv)
	if srv != nil { // bibliothèque Musique des clients Jellyfin et Plex
		frontend.SetPSEMusic(srv)
	} else {
		frontend.SetPSEMusic(nil)
	}
	a.log.Info("API Subsonic Ether-Remix active", "path", "/rest/", "source", cfg.Mode())
}

// apply rend effectifs les réglages enregistrés depuis la console.
func (rt *pseRuntime) apply(a *App) {
	if rt.requests != nil {
		rt.requests.Wake()
		rt.requests.WakeWatchlists()
		frontend.BumpPSEThemesGeneration()
		a.pseLangExemptChanged()
	}
	if rt.seerr != nil {
		rt.seerr.Wake()
	}
	frenchcat.Override(frenchcat.Load())
	releasedb.OverridePlayable(releasedb.LoadPlayable())
	rt.reloadTorrent(a)
	rt.reloadXdcc(a)
	rt.reloadPeers(a)
	rt.reloadFTP(a)
	rt.reloadAlko(a)
	a.pseAlkoOnlyRefresh()
	if imp := a.pseAlkoImport(); imp != nil {
		imp.Wake()
	}
	rt.reloadMusic(a)
	a.reapplyAddonIndexers()
	a.pseLangExemptChanged()
	go rt.restartIndexer(a) // Close attend la fin du titre en cours
}

// pseHandlers ajoute l'API de la page PSE de la console (/ether/api/pse/).
func (a *App) pseHandlers(m map[string]http.Handler) {
	if a.db == nil {
		return
	}
	rt := pseRuntimeOf(a)
	rt.prepare(a)
	scrob := scrobpush.Handler(scrobpush.HandlerDeps{
		Links:  scrobpush.Links{DB: a.db},
		Pusher: func() *scrobpush.Pusher { return rt.scrob.Load() },
		Viewers: func(ctx context.Context) ([]scrobpush.Viewer, error) {
			vs, err := a.pseViewers(ctx)
			if err != nil {
				return nil, err
			}
			activity, err := identity.LastSurfaceActivity(ctx, a.db, "jellyfin", time.Now())
			if err != nil {
				return nil, err
			}
			out := make([]scrobpush.Viewer, 0, len(vs))
			for _, v := range vs {
				out = append(out, scrobpush.Viewer{ID: v.ID, Name: v.Name, JellyfinLastAt: activity[v.ID]})
			}
			return out, err
		},
	})
	playlistAPI := &music.PlaylistAPI{Sync: rt.playlistSync(a), Viewers: a.pseViewers}
	playlistAPI.Spotify = &music.SpotifyPlaylists{Store: playlistAPI.Sync.Store, Sealer: a.cfg}
	playlists := playlistAPI.Handler()
	lastfm := rt.scrobbler(a).Handler(playlistAPI.Known)
	stats := music.StatsHandler(music.NewLibrary(a.db))
	musicHistory := music.HistoryHandler(music.NewLibrary(a.db))
	indexDetails := a.pseIndexDetailsHandler()
	diagnose := a.psePlaylistDiagnose()
	settings := console.Handler(console.Deps{
		DB:           a.db,
		Apply:        func(context.Context) { rt.apply(a) },
		ApplyIndexer: func(context.Context) { go rt.restartIndexer(a) },
		Status: func(ctx context.Context) map[string]any {
			return a.pseStatus(ctx, rt)
		},
		Sources: func() []console.Option {
			var out []console.Option
			for _, ix := range peerIndexers(ftpIndexers(alkoIndexers(xdccIndexers(a.cfg.Get().Indexers)))) {
				if ix.ID == "" {
					continue
				}
				if ix.ID == xdccSourceID {
					out = append(out, console.Option{Value: ix.ID, Label: console.Text{FR: "XDCC (Grabscher)", EN: "XDCC (Grabscher)"}})
					continue
				}
				if ix.ID == ftpSourceID {
					out = append(out, console.Option{Value: ix.ID, Label: console.Text{FR: "FTP / SFTP", EN: "FTP / SFTP"}})
					continue
				}
				if ix.ID == alkoSourceID {
					out = append(out, console.Option{Value: ix.ID, Label: console.Text{FR: releasedb.AlkoIndexerName, EN: releasedb.AlkoIndexerName}})
					continue
				}
				name := ix.Name
				if name == "" {
					name = ix.ID
				}
				kind := "Stremio"
				if ix.Kind != config.IndexerKindStremio {
					kind = "Newznab/Torznab"
				}
				if !ix.Enabled {
					kind += ", désactivé"
				}
				label := name + " (" + kind + ")"
				out = append(out, console.Option{Value: ix.ID, Label: console.Text{FR: label, EN: label}})
			}
			sort.Slice(out, func(i, j int) bool { return out[i].Label.FR < out[j].Label.FR })
			return out
		},
		TestPre: func(ctx context.Context, get func(string) string) any {
			return releasedb.TestPreFeeds(ctx, releasedb.LoadPreDBSettingsWith(get))
		},
		TestMusic: func(ctx context.Context, key, value string) (string, error) {
			if music.IsCommunityKey(key) {
				key = "PSE_MUSIC_ECLIPSE_URL"
			}
			switch key {
			case "PSE_MUSIC_ALLDEBRID":
				return a.testPSEMusicDebrid(ctx, config.DebridAllDebrid)
			case "PSE_MUSIC_DMM":
				return a.testPSEMusicDebrid(ctx, music.DMMSource)
			case "PSE_MUSIC_REALDEBRID":
				return a.testPSEMusicDebrid(ctx, config.DebridRealDebrid)
			case "PSE_MUSIC_TORBOX":
				return a.testPSEMusicDebrid(ctx, config.DebridTorBox)
			case "PSE_MUSIC_ECLIPSE_URL":
				e := music.NewEclipse(music.ParseEclipseURLs(value), nil)
				if err := e.Check(ctx); err != nil {
					return "", err
				}
				_, err := music.NewDeezerSource(e, nil).SearchTracks(ctx, "test", 1, 0)
				return "Addon Eclipse et catalogue Deezer joignables", err
			}
			_, err := music.NewClient(value, nil).SearchTracks(ctx, "test", 1, 0)
			return "La HiFi API répond", err
		},
	})
	libraryOptionsAPI := a.pseLibraryOptionsAPI()
	var themeAPI http.Handler = http.NotFoundHandler()
	if th := a.pseThemes(); th != nil {
		var creator themes.Creator
		if a.collections != nil {
			creator = a.collections
		}
		th.SetPriorityHooks(a.psePriorityHooks(rt))
		themeAPI = th.Handler(creator, a.pseLangExemptChanged)
	}
	var layoutAPI http.Handler = http.NotFoundHandler()
	if th := a.pseThemes(); th != nil && a.personalize != nil && a.collections != nil && a.libraries != nil {
		// PSE-HOOK: branchement de l’import/export des dispositions — voir docs/pse/FORK.fr.md
		hooks := a.personalize.PortableLayoutHooks()
		a.collections.AddPortableLayoutHooks(&hooks)
		a.libraries.AddPortableLayoutHooks(&hooks)
		layoutAPI = layouts.New(a.db, a.personalize.LayoutTemplatePart(), th.LayoutTemplatePart(), a.libraries.LayoutTemplatePart(), a.collections.LayoutTemplatePart()).Handler(hooks)
	}
	indexActivity := a.pseIndexActivityHandler(false)
	indexSources := a.pseIndexActivityHandler(true)
	indexHistory := a.pseIndexHistoryHandler()
	var qualityAPI http.Handler = http.NotFoundHandler()
	if q := a.pseQuality(); q != nil {
		qualityAPI = q.Handler(a.pseLangExemptChanged)
	}
	var submakerAPI http.Handler = http.NotFoundHandler()
	if s := a.pseSubmaker(); s != nil {
		submakerAPI = s.Handler()
	}
	ownedAPI := a.ownedMediaAPI()
	var jukeboxAPI http.Handler = http.NotFoundHandler()
	if a.collections != nil && a.libraries != nil {
		jukeboxAPI = jukebox.New(a.collections, a.libraries).Handler()
	}
	var xperienceAPI http.Handler = http.NotFoundHandler()
	if a.collections != nil && a.libraries != nil && a.pluginManager() != nil {
		xperienceAPI = xperience.New(a.collections, a.libraries, xperienceBackend{app: a}).Handler()
	}
	var discoveryAPI http.Handler = http.NotFoundHandler()
	if a.collections != nil && a.cfg != nil {
		discoveryAPI = discovery.New(a.collections, func() bool { return a.cfg.Get().DiscoveryCards }, func(enabled bool) error {
			return a.cfg.Update(func(c *config.Config) error { c.DiscoveryCards = enabled; return nil })
		}).Handler()
	}
	m["libnup"] = a.libnupHandler()
	m["pse"] = route.Opaque(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/requests/audio" && rt.requests != nil {
			a.seerrAudioAdmin(w, r, rt.requests)
			return
		}
		if r.URL.Path == "/requests" && rt.requests != nil {
			rt.requests.Admin(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/audiobook-metadata/") {
			a.pseAudiobookMetadataAPI(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/anime-metadata/") {
			a.pseAnimeMetadataAPI(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/audiobook-tts/") {
			a.pseAudiobookTTSAPI(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/books/") {
			a.pseBookAcquisitionAPI(w, r)
			return
		}
		if r.URL.Path == "/layouts" || strings.HasPrefix(r.URL.Path, "/layouts/") {
			http.StripPrefix("/layouts", layoutAPI).ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/release-library" {
			a.pseReleaseLibraryAPI(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/discovery/") {
			http.StripPrefix("/discovery", discoveryAPI).ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/xperience/") {
			http.StripPrefix("/xperience", xperienceAPI).ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/jukebox/") {
			http.StripPrefix("/jukebox", jukeboxAPI).ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/peer/") {
			a.psePeerAPI(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/xdcc/") {
			a.pseXdccAPI(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/ftp/") {
			a.pseFTPAPI(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/alko/") {
			a.pseAlkoAPI(w, r)
			return
		}
		if r.URL.Path == "/music/access" {
			a.pseMusicAccess(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/owned/") {
			http.StripPrefix("/owned", ownedAPI).ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/quality/manifest" {
			a.pseQualityImport(w, r)
			return
		}
		if r.URL.Path == "/submaker" || strings.HasPrefix(r.URL.Path, "/submaker/") {
			http.StripPrefix("/submaker", submakerAPI).ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/quality" || strings.HasPrefix(r.URL.Path, "/quality/") {
			http.StripPrefix("/quality", qualityAPI).ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/library-lang/") {
			http.StripPrefix("/library-lang", http.HandlerFunc(a.pseLibraryLangAPI)).ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/library-options/") {
			http.StripPrefix("/library-options", libraryOptionsAPI).ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/themes" || strings.HasPrefix(r.URL.Path, "/themes/") {
			http.StripPrefix("/themes", themeAPI).ServeHTTP(w, r)
			return
		}
		if pseIsNuvioPath(r.URL.Path) {
			a.pseNuvioAPI(w, r)
			return
		}
		if r.URL.Path == "/scrob" || strings.HasPrefix(r.URL.Path, "/scrob/") {
			http.StripPrefix("/scrob", scrob).ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/music/lastfm" || strings.HasPrefix(r.URL.Path, "/music/lastfm/") {
			http.StripPrefix("/music/lastfm", lastfm).ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/indexer/coverage" {
			a.pseIndexCoverage(w, r)
			return
		}
		if r.URL.Path == "/indexer/activity" {
			indexActivity.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/indexer/sources" {
			indexSources.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/indexer/history" {
			indexHistory.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/indexer/details" {
			indexDetails.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/music/addons" {
			rt.addons.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/music/diagnose" {
			diagnose.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/music/history" || r.URL.Path == "/music/listening" {
			musicHistory.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/music/stats" {
			stats.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/music/playlists" || strings.HasPrefix(r.URL.Path, "/music/playlists/") {
			http.StripPrefix("/music/playlists", playlists).ServeHTTP(w, r)
			return
		}
		settings.ServeHTTP(w, r)
	}))
}

func (a *App) pseStatus(ctx context.Context, rt *pseRuntime) map[string]any {
	lang := "en"
	if notifyfr.Enabled() {
		lang = "fr"
	}
	out := map[string]any{
		"notify": map[string]any{"language": lang},
		"french": map[string]any{"active": frenchcat.Current().Enabled},
		"scrob":  map[string]any{"active": scrobview.Enabled() || scrobpush.Enabled(), "views": scrobview.Enabled(), "push": scrobpush.Enabled()},
	}
	if rt.seerr != nil {
		out["seerrcatalog"] = map[string]any{"active": seerrcatalog.Load().Enabled, "sync": rt.seerr.Status()}
	}
	idx := releasedb.LoadSettings()
	playable := releasedb.Playable()
	indexer := map[string]any{"active": idx.Enabled}
	if st, err := releasedb.NewStore(a.db).ConsoleStats(ctx, playable.ShowMin()); err == nil {
		indexer["stats"] = st
		out["playable"] = map[string]any{"active": playable.Enabled, "titles": st.Playable, "min": playable.ShowMin()}
	} else {
		out["playable"] = map[string]any{"active": playable.Enabled}
	}
	out["indexer"] = indexer
	out["sfr"] = map[string]any{"active": releasedb.LoadSFRSettings().Enabled, "import": releasedb.NewStore(a.db).LoadSFRStatus(ctx)}
	out["predb"] = map[string]any{"active": releasedb.LoadPreDBSettings().Active(), "import": releasedb.NewStore(a.db).LoadPreDBStatus(ctx)}
	m := map[string]any{"active": rt.music.Load() != nil, "path": "/rest/", "source": music.LoadSettings().Mode()}
	if totals, err := music.NewLibrary(a.db).Totals(ctx); err == nil {
		m["library"] = totals
	}
	out["music"] = m
	out["torrent"] = a.pseTorrentStatus(ctx)
	out["xdcc"] = a.pseXdccStatus(ctx)
	out["ftp"] = a.pseFTPStatus(ctx)
	out["alko"] = a.pseAlkoStatus(ctx)
	return out
}

// pseViewers liste le propriétaire et les spectateurs, pour les réglages
// par spectateur de la page PSE.
func (a *App) pseViewers(ctx context.Context) ([]music.Viewer, error) {
	if a.users == nil {
		return nil, nil
	}
	infos, err := a.users.AllUsers(ctx)
	if err != nil {
		return nil, err
	}
	users := make([]core.User, 0, len(infos)+1)
	if o, err := a.users.Owner(ctx); err == nil && o != nil {
		users = append(users, *o)
	}
	for _, u := range infos {
		users = append(users, u.User)
	}
	seen := map[int64]bool{}
	out := make([]music.Viewer, 0, len(users))
	for _, u := range users {
		if u.ID <= 0 || seen[u.ID] {
			continue
		}
		seen[u.ID] = true
		name := u.Title
		if name == "" {
			name = u.Username
		}
		if name == "" {
			name = "#" + strconv.FormatInt(u.ID, 10)
		}
		out = append(out, music.Viewer{ID: u.ID, Name: name})
	}
	return out, nil
}

func (a *App) pseIndexCoverage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "méthode non prise en charge", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	coverage, err := releasedb.NewStore(a.db).Coverage(ctx)
	if err != nil {
		http.Error(w, "couverture du catalogue indisponible", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(coverage)
}
