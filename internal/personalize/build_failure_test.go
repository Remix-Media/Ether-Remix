package personalize

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestBuildTimeoutIdentifiesEvidenceAndPreservesModel(t *testing.T) {
	h := newHarness(t, func(o *Options) {
		o.Favorites = func(context.Context, *core.User) ([]FavoriteSignal, error) {
			return nil, context.DeadlineExceeded
		}
	})
	const viewer = 41
	h.users.users = []core.User{{ID: viewer}}
	previous := &userModel{version: 123}
	h.e.mu.Lock()
	h.e.models[viewer] = previous
	h.e.mu.Unlock()
	model, err := h.e.buildAndStore(t.Context(), viewer)
	if model != nil || !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "taste evidence: favorites:") {
		t.Fatalf("model=%v err=%v", model, err)
	}
	h.e.mu.Lock()
	defer h.e.mu.Unlock()
	if h.e.models[viewer] != previous {
		t.Fatal("failed build replaced the installed model")
	}
}

func TestBuildCancellationIdentifiesRunningGenerator(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var calls atomic.Int32
	h := newHarness(t, func(o *Options) {
		o.Favorites = func(context.Context, *core.User) ([]FavoriteSignal, error) {
			// Gathering evidence is the first call; generating the favorites
			// row is the second. The generic background build skips both.
			if calls.Add(1) == 2 {
				cancel()
				return nil, ctx.Err()
			}
			return nil, nil
		}
	})
	model, err := h.e.buildModel(ctx, core.User{ID: 41}, false)
	if model != nil || !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "generator "+KindFavorites+":") {
		t.Fatalf("model=%v err=%v", model, err)
	}
}
