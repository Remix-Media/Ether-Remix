package app

import (
	"context"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

// A local subtitle read may outlive its context. Bound the number of such
// reads, track them through shutdown and never hold a stop past its deadline.
func (a *App) newCreditsReader() func(context.Context, core.RatingKey, core.MediaInfo) []frontend.Marker {
	slots := make(chan struct{}, 8)
	return func(ctx context.Context, key core.RatingKey, info core.MediaInfo) []frontend.Marker {
		if ctx.Err() != nil || a.markers == nil {
			return nil
		}
		select {
		case slots <- struct{}{}:
		default:
			return nil
		}
		result := make(chan []frontend.Marker, 1)
		if !a.background.Start(func(context.Context) {
			defer func() { <-slots }()
			result <- a.creditsMarkers(ctx, key, info)
		}) {
			<-slots
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case found := <-result:
			return found
		}
	}
}

// ItemMarkers drops the Final flag. Preserve the marker service's decision
// that a scene after the last credits range still belongs to the episode.
func (a *App) creditsMarkers(ctx context.Context, key core.RatingKey, info core.MediaInfo) []frontend.Marker {
	// A partial cache result may still contain validated chapter ranges.
	ranges, _ := a.markers.CachedMarkers(ctx, key, info)
	var credits []frontend.Marker
	for _, r := range ranges {
		if r.Type != "credits" {
			continue
		}
		credits = append(credits, frontend.Marker{Type: r.Type, Start: time.Duration(r.StartMS) * time.Millisecond, End: time.Duration(r.EndMS) * time.Millisecond})
		if r.Final {
			return credits
		}
	}
	return nil
}
