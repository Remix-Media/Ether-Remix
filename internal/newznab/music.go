package newznab

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// The manager already reflects integration availability, imports and owner
// edits. Only Torznab clients speak the audio search API.
func musicIndexer(cfg config.Indexer) bool {
	return cfg.Enabled && !cfg.ProwlarrTagStopped && cfg.Protocol == "torrent" &&
		(cfg.Kind == "" || cfg.Kind == config.IndexerKindNewznab) && strings.TrimSpace(cfg.URL) != ""
}

func (m *Manager) HasMusicIndexer() bool {
	if m != nil {
		for _, c := range m.Clients() {
			if musicIndexer(c.Config()) {
				return true
			}
		}
	}
	return false
}

// SearchMusic submits one audio query per eligible client. Prowlarr's global
// search bypasses local source selection, quotas and per-indexer cooldowns.
func (m *Manager) SearchMusic(ctx context.Context, query string) ([]core.Release, error) {
	if pseenv.ProtectedWork(ctx) {
		return nil, core.ErrForegroundOnly
	}
	query = strings.TrimSpace(query)
	if m == nil || query == "" {
		return nil, core.ErrNoSources
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	clients := m.Clients()
	out := make([]searchOutcome, len(clients))
	parallel := 8
	if m.par > 0 {
		parallel = min(parallel, m.par)
	}
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	eligible := false
	queried := make(map[string]bool)
	for i, c := range clients {
		cfg := c.Config()
		if !musicIndexer(cfg) || !core.QuickIndexerAllowed(ctx, cfg.ID) || core.IndexerSkipped(ctx, c.indexerID()) {
			out[i].skipped = true
			continue
		}
		// A manually added alias and its Prowlarr import share one source.
		// Do not dispatch two parallel queries before its first 429 arrives.
		if key := c.prowlarrWindow(cfg).key; key != "" {
			if queried[key] {
				out[i].skipped = true
				continue
			}
			queried[key] = true
		}
		eligible = true
		wg.Go(func() {
			out[i].name = c.Name()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				out[i].err = ctx.Err()
				return
			}
			params := url.Values{"t": {"search"}, "q": {query}, "cat": {"3000"}, "limit": {"100"}}
			out[i].results, out[i].err = c.doSearch(ctx, params, c.clientIdentity(), config.IdentityMediaAny)
		})
	}
	wg.Wait()
	if !eligible {
		return nil, core.ErrNoSources
	}
	// The music ranker deduplicates by hash or actual download. Albums
	// with the same name and size can have distinct grab links.
	var releases []core.Release
	for _, o := range out {
		releases = append(releases, o.results...)
	}
	if len(releases) != 0 {
		return releases, nil
	}
	return classifySearchOutcomes(ctx, out)
}
