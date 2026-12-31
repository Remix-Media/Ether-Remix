package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/stremio"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/pse/nuvio"
	"github.com/braedonsaunders/ether/internal/remote"
)

// Liaison Nuvio par spectateur (internal/pse/nuvio). Voir docs/pse/FORK.fr.md.

// nuvioCatalog convertit les identifiants IMDb de Nuvio en clés d'Ether.
type nuvioCatalog struct{ a *App }

func (c nuvioCatalog) KeyFor(ctx context.Context, t nuvio.Target) (core.RatingKey, bool) {
	if c.a.catalog == nil {
		return 0, false
	}
	if !t.Series {
		m, err := c.a.catalog.ByExternalIDForType(ctx, "imdb", t.IMDB, core.TypeMovie)
		if err != nil || m == nil {
			return 0, false
		}
		return m.Key, true
	}
	show, err := c.a.catalog.ByExternalIDForType(ctx, "imdb", t.IMDB, core.TypeShow)
	if err != nil || show == nil {
		return 0, false
	}
	key, err := c.a.catalog.ResolveEpisode(ctx, show.Key, t.Season, t.Episode)
	if err != nil || key == 0 {
		return 0, false
	}
	return key, true
}

func (c nuvioCatalog) TargetOf(ctx context.Context, key core.RatingKey) (nuvio.Target, string, bool) {
	if c.a.catalog == nil {
		return nuvio.Target{}, "", false
	}
	t, err := c.a.catalog.Get(ctx, key)
	if err != nil || t == nil {
		return nuvio.Target{}, "", false
	}
	switch key.Kind() {
	case core.KindMovie:
		return nuvio.Target{IMDB: t.IDs.IMDB}, t.Title, t.IDs.IMDB != ""
	case core.KindEpisode:
		imdb := t.ShowIDs.IMDB
		if imdb == "" {
			if show, err := c.a.catalog.Get(ctx, core.ShowKey(key.TMDB())); err == nil && show != nil {
				imdb = show.IDs.IMDB
			}
		}
		return nuvio.Target{IMDB: imdb, Series: true, Season: key.Season(), Episode: key.Episode()}, t.Title, imdb != ""
	}
	return nuvio.Target{}, "", false
}

// pseNuvio construit une fois le service Nuvio de l'instance.
func (a *App) pseNuvio() *nuvio.Service {
	rt := pseRuntimeOf(a)
	rt.nuvioOnce.Do(func() {
		if a.db == nil || a.state == nil || a.catalog == nil {
			return
		}
		rt.nuvio = &nuvio.Service{
			Store:   &nuvio.Store{DB: a.db, Sealer: a.cfg},
			Client:  nuvio.NewClient(nil),
			Catalog: nuvioCatalog{a},
			Applier: nuvioWriter{a},
			Verify:  a.nuvioVerify,
			Rows:    a.nuvioRows,
			Covers:  a.nuvioCovers,
			Log:     a.log.With("component", "pse-nuvio"),
		}
	})
	return rt.nuvio
}

// startPSENuvio démarre la lecture périodique et l'envoi des événements.
func (a *App) startPSENuvio() {
	svc := a.pseNuvio()
	if svc == nil {
		return
	}
	a.workers.Start(svc.Run)
	unsub := a.state.Subscribe(svc.Handle)
	frontend.SetPSENuvioBackend(nuvioBackend{a})
	frontend.SetPSENuvioIncoming(func(user int64, key core.RatingKey) { svc.MarkIncoming(user, key) })
	a.closers = append(a.closers, func() { unsub(); frontend.SetPSENuvioIncoming(nil); frontend.SetPSENuvioBackend(nil) })
}

// pseNuvioAPI sert /ether/api/pse/viewers/{id}/nuvio….
func (a *App) pseNuvioAPI(w http.ResponseWriter, r *http.Request) {
	svc := a.pseNuvio()
	if svc == nil {
		http.NotFound(w, r)
		return
	}
	exists := func(ctx context.Context, id int64) bool {
		vs, err := a.pseViewers(ctx)
		if err != nil {
			return false
		}
		for _, v := range vs {
			if v.ID == id {
				return true
			}
		}
		return false
	}
	http.StripPrefix("/viewers", svc.Handler(exists)).ServeHTTP(w, r)
}

func pseIsNuvioPath(p string) bool {
	return strings.HasPrefix(p, "/viewers/") && strings.Contains(p, "/nuvio")
}

// nuvioWriter écrit l'historique directement dans l'état, sans test de
// visibilité : le contrôle parental évolue dans le temps et ne s'applique qu'à
// la lecture ; l'historique d'un compte est conservé entièrement. Un titre doit
// seulement être reconnu dans le catalogue.
type nuvioWriter struct{ a *App }

func (w nuvioWriter) Apply(ctx context.Context, user int64, key core.RatingKey, p frontend.OfflineProgress) error {
	if w.a.state == nil {
		return core.ErrNotAvailable
	}
	_, err := w.a.state.ApplyOfflineProgress(ctx, user, key, p)
	return err
}

// nuvioBackend sert les ressources player et library de l'addon Stremio.
type nuvioBackend struct{ a *App }

func (b nuvioBackend) Resolve(ctx context.Context, imdb, kind string, season, episode int) (core.RatingKey, bool) {
	return nuvioCatalog{b.a}.KeyFor(ctx, nuvio.Target{IMDB: imdb, Series: kind == "episode", Season: season, Episode: episode})
}

func (b nuvioBackend) Progress(ctx context.Context, user int64, key core.RatingKey, p frontend.OfflineProgress) error {
	return nuvioWriter{b.a}.Apply(ctx, user, key, p)
}

func (b nuvioBackend) Played(ctx context.Context, user int64, key core.RatingKey, played bool) error {
	if b.a.state == nil {
		return core.ErrNotAvailable
	}
	if played {
		return b.a.state.Scrobble(ctx, user, key)
	}
	return b.a.state.Unscrobble(ctx, user, key)
}

func hostOnly(h string) string {
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return strings.ToLower(strings.Trim(h, "[]"))
}

// nuvioVerify accepte un lien …/stremio/<jeton>[/fichiers][/o/<options>][/manifest.json]
// publié sur un hôte d'Ether (celui de la requête de la console ou une adresse
// publiée de Stremio) et renvoie le spectateur du jeton.
func (a *App) nuvioVerify(ctx context.Context, u *url.URL, requestHost string) (int64, error) {
	allowed := map[string]bool{}
	if requestHost != "" {
		allowed[hostOnly(requestHost)] = true
	}
	for _, raw := range a.cfg.Get().Frontends["stremio"].EffectivePublishedAddresses() {
		if p, err := remote.ParsePublishedAddress(raw); err == nil {
			allowed[strings.ToLower(p.Host)] = true
		}
	}
	if !allowed[hostOnly(u.Host)] {
		return 0, errors.New("hôte étranger")
	}
	credential, ok := nuvioLinkCredential(u)
	if !ok {
		return 0, errors.New("lien Stremio d'Ether attendu")
	}
	grants, err := identity.NewGrants(a.db, a.users, 30*24*time.Hour, nil, a.cfg)
	if err != nil {
		return 0, err
	}
	viewer, err := grants.Resolve(ctx, "stremio", credential)
	if err != nil || viewer == nil {
		return 0, errors.New("jeton refusé")
	}
	return viewer.ID, nil
}

// nuvioLinkCredential lit le jeton d'un lien d'addon d'Ether : lien complet ou
// « fichiers », avec ou sans options. Nuvio TV enregistre les adresses sans
// « /manifest.json » : les deux formes sont admises.
func nuvioLinkCredential(u *url.URL) (string, bool) {
	seg := strings.Split(strings.Trim(strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/manifest.json"), "/"), "/")
	at := slices.IndexFunc(seg, core.IsGrantCredential)
	if at < 1 || seg[at-1] != "stremio" {
		return "", false
	}
	rest := seg[at+1:]
	if len(rest) > 0 && rest[0] == "fichiers" {
		rest = rest[1:]
	}
	return seg[at], len(rest) == 0 || len(rest) == 2 && rest[0] == "o" && stremio.PSEValidLinkOptions(rest[1])
}
