package releasedb

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

// RequestSources identifies the effective source set regardless of display order.
func (svc *Service) RequestSources() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ids, err := svc.observationSources(ctx)
	if err != nil {
		return ""
	}
	// A PRE can signal a release but never satisfies a request for a file.
	ids = slices.DeleteFunc(ids, func(id string) bool { return id == PreDBSourceID })
	slices.Sort(ids)
	data, _ := json.Marshal(slices.Compact(ids))
	return string(data)
}

// RequestIndex reads positive observations only. An attempted scan, a catalog
// entry or an imported SeerrCatalog status cannot prove that a release exists.
func (svc *Service) RequestIndex(ctx context.Context, keys []core.RatingKey) (requests.Index, error) {
	// Do not rely on the asynchronous maintenance snapshot. Both the
	// scanner and publisher can run before the first maintenance pass.
	out := requests.Index{}
	active := map[string]bool{}
	ids, err := svc.observationSources(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		active[id] = id != PreDBSourceID
	}
	if len(active) == 0 {
		return out, nil
	}
	s := svc.st
	names := make(map[core.RatingKey]string)
	now := s.now()
	ranks := map[string]int{"VF": 3, "VOSTFR": 2, "indexed": 1}
	for len(keys) > 0 {
		n := min(100, len(keys))
		batch := keys[:n]
		keys = keys[n:]
		args := make([]any, len(batch))
		for i, k := range batch {
			args[i] = int64(k)
		}
		where := "title_key IN (" + store.Placeholders(len(batch)) + ")"
		// Some providers use the episode key instead of show + coordinates.
		for _, k := range batch {
			if k.Kind() == core.KindShow {
				where += " OR title_key BETWEEN ? AND ?"
				args = append(args, int64(core.EpisodeKey(k.TMDB(), 0, 0)), int64(core.EpisodeKey(k.TMDB(), 999, 9999)))
			}
		}
		rows, e := s.db.QueryContext(ctx, `SELECT title_key,season,episode,source_id,last_seen,languages,subtitle_languages,height,name FROM pse_releases WHERE `+where, args...)
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var key core.RatingKey
			var r Release
			var last int64
			var langs, subs string
			if err := rows.Scan(&key, &r.Season, &r.Episode, &r.SourceID, &last, &langs, &subs, &r.Height, &r.Name); err != nil {
				rows.Close()
				return nil, err
			}
			r.LastSeen = time.Unix(last, 0)
			r.Languages, r.SubtitleLanguages = split(langs), split(subs)
			if !active[r.SourceID] || !observationFresh(r, now) || r.SourceID == "" || strings.Contains(strings.ToLower(r.SourceID), "seerrcatalog") {
				continue
			}
			sn, ep := r.Season, r.Episode
			if key.Kind() == core.KindEpisode {
				sn, ep = key.Season(), key.Episode()
			}
			if key.Kind() == core.KindShow && (sn <= 0 || ep <= 0) {
				continue
			}
			state := "indexed"
			if wantedLanguage(r, []string{"french", "multi", "vff", "vfq", "vfi"}) || contains(r.Languages, "fr") {
				state = "VF"
			} else if wantedLanguage(r, []string{"vostfr"}) || contains(r.SubtitleLanguages, "fr") {
				state = "VOSTFR"
			}
			height := r.Height
			if height == 0 {
				height = releaseparse.Parse(r.Name).Height
			}
			put := func(uhd bool) {
				k := requests.Coordinate{Key: key, Season: sn, Episode: ep, UHD: uhd}
				if key.Kind() == core.KindEpisode {
					k.Key = core.ShowKey(key.TMDB())
				}
				h := out[k]
				if ranks[state] > ranks[h.State] {
					h.State = state
				}
				h.FourK = h.FourK || height >= 2160
				h.Standard = h.Standard || height < 2160
				out[k] = h
			}
			put(false)
			if height >= 2160 {
				put(true)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		// The catalog schema belongs to the host app. Standalone stores
		// without it can still supply availability by TMDB id.
		titles, e := s.db.QueryContext(ctx, "SELECT key,title FROM catalog_titles WHERE key IN ("+store.Placeholders(n)+")", args[:n]...)
		if e != nil {
			if strings.Contains(e.Error(), "no such table: catalog_titles") {
				continue
			}
			return nil, e
		}
		for titles.Next() {
			var key core.RatingKey
			var name string
			if err := titles.Scan(&key, &name); err != nil {
				titles.Close()
				return nil, err
			}
			names[key] = name
		}
		titles.Close()
		if err := titles.Err(); err != nil {
			return nil, err
		}
	}
	for coord, hit := range out {
		hit.Title = names[coord.Key]
		out[coord] = hit
	}
	return out, nil
}
