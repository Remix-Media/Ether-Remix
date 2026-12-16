package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestPSEMarkWatchedIsOwnerOnly(t *testing.T) {
	called := false
	h := &Handler{}
	h.deps.PSEMarkWatched = func(context.Context, int64, map[core.RatingKey]time.Time) (int, error) {
		called = true
		return 0, nil
	}
	r := httptest.NewRequest(http.MethodPost, "/api/viewers/3/pse-watched", strings.NewReader(`{"items":[]}`))
	r.SetPathValue("id", "3")
	w := httptest.NewRecorder()
	h.handlePSEMarkWatched(w, r)
	if w.Code != http.StatusForbidden || called {
		t.Fatalf("status %d, called %v", w.Code, called)
	}
}
