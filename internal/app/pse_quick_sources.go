package app

import (
	"context"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/stremio"
)

func (a *App) quickSourceReady(source string) bool {
	switch source {
	case "debrid":
		return a.debrid != nil && a.debrid.HasRemoteTorrentProvider()
	case "torrent":
		return a.pseTorrentProvider() != nil || pseenv.StreamFirst() && a.debrid.CanSubmitLibnup("torrent")
	case "usenet":
		return a.fetcher != nil && a.fetcher.HasUsableProvider() || pseenv.StreamFirst() && a.debrid.CanDownloadNZB()
	}
	return true
}

// Use the existing manager so source caches, budgets, admission, egress and
// circuit breakers are shared with advanced playback and indexing.
func (a *App) searchQuickSource(ctx context.Context, req core.SearchRequest, source, seedstremID string) ([]core.Release, error) {
	if (source == "torrent" || source == "usenet") && !a.quickSourceReady(source) {
		return nil, nil
	}
	allowed := map[string]bool{}
	for _, client := range a.indexers.Clients() {
		ix := client.Config()
		if !ix.Enabled {
			continue
		}
		if quickIndexerSelected(ix, source, seedstremID) {
			allowed[ix.ID] = true
		}
	}
	if len(allowed) == 0 {
		return nil, nil
	}
	if source == "addons-rescue" {
		return a.sources.SearchRescue(core.WithQuickSource(ctx, "addons", allowed), req)
	}
	results, err := a.sources.Search(core.WithQuickSource(ctx, source, allowed), req)
	if source == "seedstrem" {
		filtered := results[:0]
		for _, r := range results {
			if r.Protocol == core.ProtocolHTTP && stremio.IsSeedstremStream(r.StreamURL) {
				filtered = append(filtered, r)
			}
		}
		results = filtered
	}
	return results, err
}

func quickIndexerSelected(ix config.Indexer, source, seedstremID string) bool {
	if !ix.Enabled {
		return false
	}
	switch source {
	case "alko":
		if releasedb.AlkoPostgresIgnored() { // source Alkodiques par l'API : miroir local à la place du chemin PostgreSQL
			return ix.ID == alkoSourceID
		}
		return ix.ID == sfrSearchID
	case "usenet":
		return !ix.IsStremio() && !ix.IsAddon() && !ix.IsTorrent()
	case "torrent", "debrid":
		// La ligne StreamFusion est de type addon mais fournit des torrents : elle
		// est cherchée ici (l'étage torrent écarte ses releases, voir quickReleaseAllowed).
		return ix.ID == sfrSearchID || (!ix.IsStremio() && !ix.IsAddon() && ix.IsTorrent())
	case "seedstrem":
		return ix.IsStremio() && ix.ID == seedstremID
	case "addons", "addons-rescue":
		if ix.IsStremio() {
			return pseenv.StreamFirst() || ix.ID != seedstremID
		}
		return pseenv.StreamFirst() && ix.IsAddon() && ix.ID != sfrSearchID && ix.ID != alkoSourceID
	}
	return false
}
