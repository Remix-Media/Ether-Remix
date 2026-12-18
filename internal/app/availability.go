package app

import (
	"context"
	"time"

	"github.com/braedonsaunders/ether/internal/availability"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/watchlist"
)

func (a *App) buildAvailability() error {
	const discoveryDemandTopic = "availability.discovery-demand"
	var reportDiscoveryDemand func(context.Context)
	if a.clustered() {
		reportDiscoveryDemand = func(ctx context.Context) {
			if a.cluster.IsLeader() {
				return
			}
			if err := a.cluster.Publish(ctx, discoveryDemandTopic, nil); err != nil && ctx.Err() == nil {
				a.log.Debug("availability discovery demand publish failed", "error", err)
			}
		}
	}
	if a.resolver != nil {
		a.catalog.SetPlaybackPins(a.resolver.HasPlaybackPin)
	}
	s, err := availability.New(availability.Deps{Clustered: a.clustered(), DB: a.db, Config: a.cfg.Read, ConfigGeneration: a.cfg.Generation, Feeds: a.indexers, Catalog: a.catalog, Validator: a.resolver,
		CacheCheck: a.debrid.CheckCached, PackFiles: a.debrid.CachedPackMatcher, Search: func(ctx context.Context, req core.SearchRequest) ([]core.Release, error) {
			if a.indexers == nil {
				return nil, nil
			}
			return a.indexers.Search(ctx, req)
		}, Watchlist: func(ctx context.Context) (map[core.RatingKey]bool, error) {
			out := map[core.RatingKey]bool{}
			keys, err := watchlist.ListedTitleKeys(ctx, a.db)
			if err != nil {
				return nil, err
			}
			if a.state != nil {
				recent, err := a.state.RecentlyViewedKeys(ctx, time.Now().Add(-30*24*time.Hour), 200)
				if err != nil {
					return nil, err
				}
				keys = append(keys, recent...)
			}
			parents, err := a.catalog.ChildAncestry(ctx, keys)
			if err != nil {
				return nil, err
			}
			for _, key := range keys {
				out[key] = true
				if show := parents[key].ShowKey; show != 0 {
					out[show] = true
				}
			}
			return out, nil
		}, Active: func() bool { return len(a.playback.Sessions()) > 0 },
		Seal: func(raw string) (string, error) { return a.cfg.Seal("availability-release", []byte(raw)) },
		Open: func(raw string) (string, error) {
			b, e := a.cfg.Unseal("availability-release", raw)
			return string(b), e
		},
		Logger:                a.log.With("component", "availability"),
		ReportDiscoveryDemand: reportDiscoveryDemand,
		// Section and home loads can start policy seeding, then read the
		// published and provisional evidence while the worker runs.
		Async: true,
		// Background requests to one indexer stay at least this far apart.
		Pace: 3 * time.Second,
	})
	a.availability = s
	a.availabilityLive.Store(s)
	if err == nil {
		a.closers = append(a.closers, s.Close)
		if reportDiscoveryDemand != nil {
			a.closers = append(a.closers, a.cluster.Subscribe(discoveryDemandTopic, func([]byte) {
				if a.cluster.IsLeader() {
					s.RequestDiscoverySeed()
				}
			}))
		}
	}
	return err
}
func (a *App) discoveredReleases(ctx context.Context, t *core.Title) []core.Release {
	if t == nil || pseRuntimeOf(a).associationPending.Load() {
		return nil
	}
	var out []core.Release
	if releasedb.LibraryEnabled() && t != nil {
		out = a.releaseLibrary().Candidates(ctx, t.Key)
	}
	if a.availability != nil {
		out = append(out, a.availability.Candidates(ctx, t)...)
	}

	requests, err := releasedb.AssociationRequestsFor(ctx, a.db, []core.RatingKey{t.Key, core.ShowKey(t.Key.TMDB())})
	if err != nil {
		return nil
	}
	req, ok := releasedb.AssociationRequest(requests, t.Key, 0, 0)
	if !ok {
		return nil
	}
	verified := make([]core.Release, 0, len(out))
	for _, r := range out {
		if strictReferenceAdmission(req, r) == "" {
			verified = append(verified, r)
		}
	}
	return verified
}
func strictReferenceAdmission(req core.SearchRequest, r core.Release) string {
	// The native library already matched the file and granted this viewer access.
	if r.GrantedLocalFile() {
		return ""
	}
	if req.Type != core.TypeMovie && req.Type != core.TypeEpisode && req.Type != core.TypeShow {
		return ""
	}
	if pack, ok := releasedb.SFRPackRequest(req, r); ok { // PSE-HOOK: packs S01 SFR admis pour un épisode — voir docs/pse/FORK.fr.md
		req = pack
	}
	if reason := releaseparse.AssociationReason(req, r); reason != "" {
		return reason
	}
	return releaseparse.ReferenceReason(r)
}
func (a *App) observeRelease(ctx context.Context, t *core.Title, r core.Release) {
	if a.availability != nil {
		a.availability.Observe(ctx, t, r)
	}
}

func (a *App) invalidatePinVisibility() {
	if a.catalog != nil {
		a.catalog.InvalidatePlaybackPinVisibility()
	}
	if a.availability != nil {
		a.availability.InvalidateTitleMatches()
	}
}

func (a *App) invalidateRelease(ctx context.Context, id string) {
	if releasedb.LibraryEnabled() {
		a.releaseLibrary().Invalidate(ctx, id)
	}
	if a.availability != nil {
		a.availability.Invalidate(ctx, id)
	}
}

func (a *App) observeSearch(ctx context.Context, t *core.Title, rs []core.Release) {
	if a.availability != nil {
		a.availability.RecordSearch(ctx, t, rs)
	}
}

func (a *App) revealTitleSeason(key core.RatingKey) {
	if a.availability != nil {
		a.availability.RevealTitleSeason(key)
	}
}
