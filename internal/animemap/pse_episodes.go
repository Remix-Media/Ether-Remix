package animemap

import (
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// Exact rules use the XML's explicit coordinate systems. No TMDB season is
// ever treated as a TVDB season, and combined/cut episodes are not playable
// mappings. The XML stays runtime data, not a redistributed dataset.
type pseAnimeRecord struct {
	AniDB int64            `xml:"-" json:"anidb"`
	TMDB  string           `xml:"tmdbtv,attr" json:"tmdb"`
	TVDB  string           `xml:"tvdbid,attr" json:"tvdb"`
	Name  string           `xml:"name" json:"name,omitempty"`
	Rules []pseEpisodeRule `xml:"mapping-list>mapping" json:"rules,omitempty"`
}
type pseEpisodeRule struct {
	AniSeason  string `xml:"anidbseason,attr" json:"aniSeason"`
	TMDBSeason string `xml:"tmdbseason,attr" json:"tmdbSeason,omitempty"`
	TVDBSeason string `xml:"tvdbseason,attr" json:"tvdbSeason,omitempty"`
	Start      string `xml:"start,attr" json:"start,omitempty"`
	End        string `xml:"end,attr" json:"end,omitempty"`
	Offset     string `xml:"offset,attr" json:"offset,omitempty"`
	Pairs      string `xml:",chardata" json:"pairs,omitempty"`
}
type pseCoordinate struct{ season, episode int }
type pseMatch struct {
	record     pseAnimeRecord
	coordinate pseCoordinate
}

func (idx *index) pseAdd(record pseAnimeRecord) {
	if len(record.Rules) == 0 {
		return
	}
	if idx.pseByTMDB == nil {
		idx.pseByTMDB = map[int64][]pseAnimeRecord{}
		idx.pseByTVDB = map[int64][]pseAnimeRecord{}
	}
	idx.pseEpisodes = append(idx.pseEpisodes, record)
	for _, id := range csvPositiveInts(record.TMDB) {
		idx.pseByTMDB[id] = append(idx.pseByTMDB[id], record)
	}
	for _, id := range csvPositiveInts(record.TVDB) {
		idx.pseByTVDB[id] = append(idx.pseByTVDB[id], record)
	}
}

func (s *Service) pseEnabled() bool {
	return s.opts.PSEEpisodeMappings != nil && s.opts.PSEEpisodeMappings()
}
func pseInt(raw string, min int) (int, bool) {
	n, e := strconv.Atoi(strings.TrimSpace(raw))
	return n, e == nil && n >= min && n <= 100000
}
func (r pseEpisodeRule) season(provider string) (int, bool) {
	if provider == "tmdb" {
		return pseInt(r.TMDBSeason, 0)
	}
	return pseInt(r.TVDBSeason, 0)
}

// pairs records all edges, including zero and compound targets, so they can
// veto unsafe one-to-one interpretations instead of silently falling through.
func (r pseEpisodeRule) pairs() (map[int][]int, bool) {
	out := map[int][]int{}
	for _, part := range strings.Split(strings.TrimSpace(r.Pairs), ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		sides := strings.Split(part, "-")
		if len(sides) != 2 {
			return nil, false
		}
		from, ok := pseInt(sides[0], 1)
		if !ok {
			return nil, false
		}
		for _, v := range strings.Split(sides[1], "+") {
			to, ok := pseInt(v, 0)
			if !ok {
				return nil, false
			}
			out[from] = append(out[from], to)
		}
	}
	return out, true
}
func (r pseEpisodeRule) reverse(provider string, c pseCoordinate) ([]pseCoordinate, bool) {
	season, ok := r.season(provider)
	if !ok || season != c.season {
		return nil, false
	}
	aniSeason, ok := pseInt(r.AniSeason, 0)
	if !ok || aniSeason > 1 {
		return nil, true
	}
	pairs, valid := r.pairs()
	if !valid {
		return nil, true
	}
	var out []pseCoordinate
	for from, tos := range pairs {
		for _, to := range tos {
			if to == c.episode {
				if len(tos) != 1 {
					return nil, true
				}
				out = append(out, pseCoordinate{aniSeason, from})
			}
		}
	}
	if len(out) > 0 {
		return out, true
	}
	start, a := pseInt(r.Start, 1)
	end, b := pseInt(r.End, 1)
	offset, e := strconv.Atoi(r.Offset)
	if a && b && e == nil && start <= end && offset >= -100000 && offset <= 100000 {
		from := c.episode - offset
		if from >= start && from <= end {
			if _, overridden := pairs[from]; !overridden {
				return []pseCoordinate{{aniSeason, from}}, true
			}
		}
	}
	return nil, true
}
func (r pseEpisodeRule) forward(provider string, c pseCoordinate) ([]pseCoordinate, bool) {
	ani, ok := pseInt(r.AniSeason, 0)
	if !ok || ani != c.season {
		return nil, false
	}
	season, ok := r.season(provider)
	if !ok {
		return nil, false
	}
	pairs, valid := r.pairs()
	if !valid {
		return nil, true
	}
	if tos, exists := pairs[c.episode]; exists {
		if len(tos) != 1 || tos[0] <= 0 {
			return nil, true
		}
		return []pseCoordinate{{season, tos[0]}}, true
	}
	start, a := pseInt(r.Start, 1)
	end, b := pseInt(r.End, 1)
	offset, e := strconv.Atoi(r.Offset)
	if a && b && e == nil && start <= end && offset >= -100000 && offset <= 100000 && c.episode >= start && c.episode <= end && c.episode+offset > 0 {
		return []pseCoordinate{{season, c.episode + offset}}, true
	}
	return nil, false
}
func (idx *index) pseMatch(req core.SearchRequest) (pseMatch, bool, bool) {
	if req.Type != core.TypeEpisode || req.Season < 0 || req.Episode <= 0 {
		return pseMatch{}, false, false
	}
	provider, id := "tmdb", req.IDs.TMDB
	if req.EpisodeSource == core.MetadataTVDB || id <= 0 {
		provider, id = "tvdb", req.IDs.TVDB
	}
	if id <= 0 {
		return pseMatch{}, false, false
	}
	var result pseMatch
	covered, found, ambiguous := false, false, false
	target := pseCoordinate{req.Season, req.Episode}
	records := idx.pseByTMDB[id]
	if provider == "tvdb" {
		records = idx.pseByTVDB[id]
	}
	for _, record := range records {
		for _, rule := range record.Rules {
			coords, has := rule.reverse(provider, target)
			if season, applies := rule.season(provider); applies && season == target.season {
				pairs, valid := rule.pairs()
				if !valid {
					ambiguous = true
				}
				for _, targets := range pairs {
					for _, ep := range targets {
						if ep == target.episode && len(targets) != 1 {
							ambiguous = true
						}
					}
				}
			}
			covered = covered || has
			for _, c := range coords {
				// Require round-trip uniqueness across this entry's rules.
				count := 0
				for _, other := range record.Rules {
					destinations, applies := other.forward(provider, c)
					if applies && len(destinations) == 0 {
						ambiguous = true
					}
					for _, d := range destinations {
						if d != target {
							ambiguous = true
						}
						count++
					}
				}
				if count != 1 {
					ambiguous = true
				}
				if found && (result.record.AniDB != record.AniDB || result.coordinate != c) {
					ambiguous = true
				}
				result = pseMatch{record, c}
				found = true
			}
		}
	}
	return result, found && !ambiguous, covered
}
func (idx *index) pseLookup(req core.SearchRequest, db string) (int64, int, bool, bool) {
	match, ok, covered := idx.pseMatch(req)
	if !covered {
		return 0, 0, false, false
	}
	// Stremio's numeric anime episode contract cannot express AniDB S/C/T/O.
	if !ok || match.coordinate.season != 1 {
		return 0, 0, false, true
	}
	id := match.record.AniDB
	if db != AniDB {
		id = 0
		for _, list := range [][]entry{idx.shows[req.IDs.TMDB], idx.tvdbShows[req.IDs.TVDB]} {
			for _, e := range list {
				if e.IDs[AniDB] == match.record.AniDB && e.IDs[db] > 0 {
					if id != 0 && id != e.IDs[db] {
						return 0, 0, false, true
					}
					id = e.IDs[db]
				}
			}
		}
	}
	return id, match.coordinate.episode, id > 0, true
}
func (idx *index) pseCour(req core.SearchRequest) (core.CourMapping, bool, bool) {
	match, ok, covered := idx.pseMatch(req)
	if !covered {
		return core.CourMapping{}, false, false
	}
	if !ok || match.coordinate.season != 1 {
		return core.CourMapping{}, false, true
	}
	tvdb := csvPositiveInts(match.record.TVDB)
	if len(tvdb) != 1 || (req.IDs.TVDB > 0 && req.IDs.TVDB != tvdb[0]) {
		return core.CourMapping{}, false, true
	}
	var target pseCoordinate
	found, ambiguous := false, false
	for _, rule := range match.record.Rules {
		coords, applies := rule.forward("tvdb", match.coordinate)
		if applies && len(coords) == 0 {
			ambiguous = true
		}
		for _, c := range coords {
			if found && target != c {
				ambiguous = true
			}
			target = c
			found = true
		}
	}
	if !found || ambiguous || target.season <= 0 {
		return core.CourMapping{}, false, true
	}
	// The same cross-record check applies in the target coordinate system.
	reverseReq := core.SearchRequest{Type: core.TypeEpisode, EpisodeSource: core.MetadataTVDB, Season: target.season, Episode: target.episode}
	reverseReq.IDs.TVDB = tvdb[0]
	reverse, unique, _ := idx.pseMatch(reverseReq)
	if !unique || reverse.record.AniDB != match.record.AniDB || reverse.coordinate != match.coordinate {
		return core.CourMapping{}, false, true
	}
	return core.CourMapping{TVDBSeason: target.season, TVDBEpisode: target.episode}, true, true
}

// PSEStatus is cache-only: opening the console never triggers a download.
func (s *Service) PSEStatus() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	if idx := s.idx.Load(); idx != nil {
		count = len(idx.pseEpisodes)
	}
	feed := s.feeds[primaryFeed]
	var failed time.Time
	if feed.lastAttempt.After(feed.lastSuccess) {
		failed = feed.lastAttempt
	}
	return map[string]any{"enabled": s.pseEnabled(), "entries": count, "loadedAt": feed.lastSuccess, "failedAt": failed, "loading": s.loading != nil, "ttlHours": s.opts.TTL / time.Hour}
}

func (s *Service) PSEFirstEpisodeMapping() bool { return s.pseEnabled() }
