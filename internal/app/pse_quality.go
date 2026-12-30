package app

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/pse/themes"
)

func (a *App) pseQuality() *quality.Service {
	rt := pseRuntimeOf(a)
	rt.qualityOnce.Do(func() {
		if a.db == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		s, err := quality.New(ctx, a.db)
		if err != nil {
			a.log.Error("profils qualité Remix", "err", err)
			return
		}
		rt.quality = s
		a.closers = append(a.closers, s.Close)
	})
	return rt.quality
}
func (a *App) refreshPSEQuality(ctx context.Context, th *themes.Service) error {
	s := a.pseQuality()
	if s == nil || a.collections == nil {
		return fmt.Errorf("scoped quality context unavailable")
	}
	m := map[string][]core.RatingKey{}
	c := s.Config()
	libs := map[string]themes.Library{}
	for _, l := range th.Libraries() {
		libs[strconv.FormatInt(l.ID, 10)] = l
	}
	for _, p := range c.Profiles {
		if p.Scope == "collection" {
			m["collection:"+p.Target] = a.collections.PSEQualityKeys(ctx, p.Target)
		}
		if p.Scope == "library" {
			lib := libs[p.Target]
			if lib.ContentMode == themes.ContentSeerrWatchlist {
				keys, err := th.WatchlistKeys(ctx, lib)
				if err != nil {
					return err
				}
				m["library:"+p.Target] = keys
				continue
			}
			if lib.ContentMode == themes.ContentAlko {
				keys, err := th.AlkoKeys(ctx, lib.Type)
				if err != nil {
					return err
				}
				m["library:"+p.Target] = keys
				continue
			}
			for _, id := range lib.Collections {
				m["library:"+p.Target] = append(m["library:"+p.Target], a.collections.PSEQualityKeys(ctx, id)...)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.SetMembers(m)
	st := releasedb.NewStore(a.db)
	if _, err := st.SyncPlayable(ctx, releasedb.Playable()); err != nil && ctx.Err() == nil {
		return err
	}
	return ctx.Err()
}
