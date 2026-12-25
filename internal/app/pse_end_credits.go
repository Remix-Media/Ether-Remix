package app

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/experience"
	"github.com/braedonsaunders/ether/internal/frontend"
)

// creditsMarkers reads the markers Silo was given for a playing file, from
// local data only: ending a playback never waits for a remote lookup.
func (a *App) creditsMarkers(ctx context.Context, key core.RatingKey, info core.MediaInfo) []frontend.Marker {
	if a.markers == nil {
		return nil
	}
	return experience.ItemMarkers(ctx, a.markers, key, info)
}
