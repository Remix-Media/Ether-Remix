package releasedb

import (
	"context"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

func qualifiesStage(ctx context.Context, name string, height int) bool {
	if !requests.RequiresUHD(ctx) {
		return true
	}
	if height == 0 {
		height = releaseparse.Parse(name).Height
	}
	return height >= 2160
}

func (s *Service) rememberStage(ctx context.Context, t core.Title, req core.SearchRequest, refs []core.Release) {
	if s.d.Remember == nil || !LibraryEnabled() || len(refs) == 0 {
		return
	}
	key := t.Key
	if t.Type == core.TypeShow {
		key = core.EpisodeKey(t.Key.TMDB(), req.Season, req.Episode)
	}
	s.d.Remember(ctx, key, refs)
}

// Count unique releases, not occurrences of the same name across trackers.
func (s *Service) localStages(ctx context.Context, t core.Title, req core.SearchRequest, seen map[string]bool, rss map[string][]Release, out *[]core.Release) error {
	keys := []core.RatingKey{t.Key}
	if req.Type == core.TypeEpisode {
		keys = []core.RatingKey{core.ShowKey(req.IDs.TMDB), core.EpisodeKey(req.IDs.TMDB, req.Season, req.Episode)}
	}
	now := s.d.Now()
	rows, err := s.st.releasesForKeys(ctx, keys, Filter{})
	if err != nil {
		return err
	}
	announced := map[string]bool{}
observations:
	for _, key := range keys {
		for _, r := range rows[key] {
			if !(s.d.Settings.PreDB.Active() && r.SourceID == PreDBSourceID || s.d.Settings.Alko && r.SourceID == AlkoSourceID) || !observationFresh(r, now) {
				continue
			}
			sn, ep := r.Season, r.Episode
			if r.TitleKey.Kind() == core.KindEpisode {
				sn, ep = r.TitleKey.Season(), r.TitleKey.Episode()
			}
			if sn != req.Season || ep != req.Episode || !qualifiesStage(ctx, r.Name, r.Height) {
				continue
			}
			if n := releaseparse.NormalizeTitle(r.Name); n != "" {
				if r.SourceID == PreDBSourceID {
					announced[n] = true
					// A file request still needs a reference. A PRE is a hint for
					// matching retained links, never proof that a file is available.
					if out != nil {
						continue
					}
				}
				seen[n] = true
			}
			if len(seen) >= 2 && out == nil {
				if len(announced) == 0 {
					return nil
				}
				break observations
			}
		}
	}
	if s.d.Feed == nil {
		return nil
	}
	var batch []Release
	var refs []core.Release
	// A PRE establishes a name but carries no reusable source. Keep the
	// matching RSS link without counting that release a second time.
	linked := map[string]bool{}
	feed := s.d.Feed(ctx, req)
	// Prefer the local links for the announced releases. Keep alternatives
	// for file requests when a PRE has no matching URL in the feed.
	if out != nil && len(announced) > 0 {
		preferred := make([]core.Release, 0, len(feed))
		var other []core.Release
		for _, r := range feed {
			if announced[releaseparse.NormalizeTitle(r.Name)] {
				preferred = append(preferred, r)
			} else {
				other = append(other, r)
			}
		}
		feed = append(preferred, other...)
	}
	aliases := append([]string{req.OriginalTitle, req.EnglishTitle}, req.AlternativeTitles...)
	for _, r := range feed {
		if r.IndexerID == "" || releaseparse.AssociationReason(req, r) != "" || releaseparse.ReferenceReason(r) != "" {
			continue
		}
		if !releaseparse.TitleMatchesAny(r.Info, req.Title, aliases) || !releaseparse.YearMatches(r.Info.Year, req.Year) {
			continue
		}
		if req.Type == core.TypeEpisode && !releaseparse.EpisodeMatches(r.Info, req.Season, req.Episode) {
			continue
		}
		if req.Type == core.TypeMovie && (len(r.Info.Seasons) > 0 || len(r.Info.Episodes) > 0) {
			continue
		}
		n := releaseparse.NormalizeTitle(r.Name)
		if n == "" || linked[n] || (out == nil && len(seen) >= 2 && !seen[n]) || !qualifiesStage(ctx, r.Name, r.Info.Height) {
			continue
		}
		linked[n] = true
		seen[n] = true
		row := FromCore(t, req.Season, req.Episode, r.IndexerID, r, nil)
		batch = append(batch, row)
		// Collection references already live in the library. Reading one must
		// not renew its expiry or turn a failed reference back into a hit.
		if !strings.HasPrefix(r.IndexerID, "rss:") {
			refs = append(refs, r)
		}
		rss[r.IndexerID] = append(rss[r.IndexerID], row)
		if out != nil {
			*out = append(*out, r)
		}
		if len(linked) >= 2 {
			break
		}
	}
	if len(batch) > 0 {
		if err := s.st.Save(ctx, batch, now); err != nil {
			return err
		}
		s.rememberStage(ctx, t, req, refs)
	}
	return nil
}
