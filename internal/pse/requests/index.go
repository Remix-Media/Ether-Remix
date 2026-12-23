package requests

import (
	"context"
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
)

// Coordinate is a Remix title key and an exact episode (0/0 for a film).
// Standard requests may consume higher quality. UHD always requires proof.
type Coordinate struct {
	Key             core.RatingKey
	Season, Episode int
	UHD             bool
}
type Hit struct {
	State, Title    string
	Standard, FourK bool
}
type Index map[Coordinate]Hit
type Lookup func(context.Context, []core.RatingKey) (Index, error)

func (s *Service) observations(ctx context.Context, jobs []Job, c Config) (Index, error) {
	if s.lookup == nil {
		return nil, nil
	}
	keys := []core.RatingKey{}
	seen := map[core.RatingKey]bool{}
	for _, j := range jobs {
		if !j.active(c) || j.Manual || j.Migrated || seen[j.key()] {
			continue
		}
		seen[j.key()] = true
		keys = append(keys, j.key())
	}
	return s.lookup(ctx, keys)
}
func (b *cycle) applyIndex(j *Job, now int64) bool {
	if !j.active(b.Config) || j.Migrated || j.Manual {
		return false
	}
	id := Coordinate{Key: j.key(), UHD: j.Request.Is4k}
	if j.Request.Type != "movie" {
		return false
	}
	hit, ok := b.index[id]
	if !ok {
		return false
	}
	if j.State == hit.State && j.Indexed && (j.Problem == "" || j.Next > now) {
		return true
	}
	if hit.Title != "" {
		j.Title = hit.Title
	}
	if j.Title == "" {
		j.Title = fmt.Sprintf("TMDB %d", j.Request.Media.TMDBID)
	}
	j.Last = now
	j.Next = 0
	j.State = hit.State
	j.Indexed = true
	j.Problem = ""
	j.Ready = 1
	j.Total = 1
	j.Original = 0
	if j.First == 0 {
		j.First = now
	}
	if hit.State == "VOSTFR" {
		j.Original = 1
	}
	return true
}

// A new observation can complete a season before the scheduled retry.
func (b *cycle) episodeChanged(j Job) bool {
	if j.Request.Type != "tv" || j.Manual || j.Migrated || !j.active(b.Config) || j.Problem != "" {
		return false
	}
	for k, ev := range j.Checks {
		var sn, ep int
		if _, e := fmt.Sscanf(k, "%d/%d", &sn, &ep); e != nil {
			continue
		}
		h, ok := b.index[Coordinate{Key: j.key(), Season: sn, Episode: ep, UHD: j.Request.Is4k}]
		if ok != ev.Indexed || ok && h.State != ev.Language {
			return true
		}
	}
	return false
}
