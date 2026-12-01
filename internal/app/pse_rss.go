package app

import (
	"context"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

func (a *App) rssReleaseClient(id string) *newznab.Client {
	if !strings.HasPrefix(id, "rss:") || a.collections == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cfg, ok := a.collections.RSSIndexer(ctx, id)
	if !ok {
		return nil
	}
	return newznab.New(cfg, a.db, newznab.Options{})
}

// Feed discovery does not claim playback availability. Store only links whose
// identity and quality pass the same admission used by normal searches.
func (a *App) retainRSSReleases(ctx context.Context, t core.Title, rs []core.Release) error {
	if pseRuntimeOf(a).associationPending.Load() {
		return nil
	}
	for _, r := range rs {
		req := core.SearchRequest{Type: core.TypeMovie, IDs: t.IDs, Title: t.Title, OriginalTitle: t.OriginalTitle, Year: t.Year, AlternativeTitles: t.AlternativeTitles}
		keys := []core.RatingKey{t.Key}
		if t.Type == core.TypeShow {
			req.Type = core.TypeEpisode
			if len(r.Info.Seasons) != 1 {
				continue
			}
			req.Season = r.Info.Seasons[0]
			keys = nil
			for _, ep := range r.Info.Episodes {
				if ep > 0 {
					keys = append(keys, core.EpisodeKey(t.Key.TMDB(), req.Season, ep))
				}
			}
			// Season packs are kept on the show's key and selected again against the
			// requested episode at playback, never marked playable for every episode.
			if len(keys) == 0 && r.Info.FullSeason && req.Season > 0 {
				keys = append(keys, t.Key)
			}
		}
		for _, key := range keys {
			req.Episode = key.Episode()
			if key.Kind() == core.KindShow {
				req.Episode = 1
			}
			checked := releasedb.CheckSeriesIdentity(ctx, a.db, req)
			if releaseparse.AssociationReason(checked, r) != "" || releaseparse.ReferenceReason(r) != "" {
				continue
			}
			if err := a.releaseLibrary().Save(ctx, key, []core.Release{r}); err != nil {
				return err
			}
		}
	}
	return nil
}
