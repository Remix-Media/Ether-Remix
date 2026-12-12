package app

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestPSEAnimeDiagnosticsRejectViewer(t *testing.T) {
	a := setupTestApp(t, true)
	for _, method := range []string{"GET", "POST"} {
		r := httptest.NewRequest(method, "/anime-metadata/lookup", strings.NewReader(`{"tmdb":20,"season":1,"episode":1}`))
		r = r.WithContext(core.WithCatalogViewer(r.Context(), &core.User{ID: 99}))
		w := httptest.NewRecorder()
		a.pseAnimeMetadataAPI(w, r)
		if w.Code != 403 {
			t.Fatalf("viewer %s: %d", method, w.Code)
		}
	}
}
