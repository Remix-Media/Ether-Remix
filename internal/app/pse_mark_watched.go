package app

import (
	"context"
	"errors"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/state"
)

// pseMarkWatched passe par le même chemin qu'un import d'historique : une
// lecture locale plus récente est conservée et rien n'est envoyé ailleurs.
func (a *App) pseMarkWatched(ctx context.Context, userID int64, items map[core.RatingKey]time.Time) (int, error) {
	watched := true
	n := 0
	for key, at := range items {
		err := a.state.ApplyRemote(ctx, userID, key, &watched, at, nil, time.Time{})
		if errors.Is(err, state.ErrLocalNewer) {
			continue
		}
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
