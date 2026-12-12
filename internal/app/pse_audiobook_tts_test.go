package app

import (
	"github.com/braedonsaunders/ether/internal/core"
	"net/http/httptest"
	"testing"
)

func TestAudiobookTTSRejectsViewer(t *testing.T) {
	a := setupTestApp(t, true)
	for _, path := range []string{"/audiobook-tts/local", "/audiobook-tts/settings", "/audiobook-tts/jobs", "/audiobook-tts/preview"} {
		r := httptest.NewRequest("GET", path, nil)
		r = r.WithContext(core.WithCatalogViewer(r.Context(), &core.User{ID: 99}))
		w := httptest.NewRecorder()
		a.pseAudiobookTTSAPI(w, r)
		if w.Code != 403 {
			t.Fatalf("viewer accepted on %s: %d", path, w.Code)
		}
	}
}
func TestAudiobookTTSRoutesBounded(t *testing.T) {
	for _, path := range []string{"/../settings", "/jobs/../../secret", "/health?token=x", "/jobs/other/segments/0"} {
		if ttsRoute.MatchString(path) {
			t.Fatalf("unsafe path %s", path)
		}
	}
}
