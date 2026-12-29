package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/store"
)

func TestRemixSiloProfileSaves(t *testing.T) {
	for _, path := range []string{"/api/v2/profile/sections", "/silo/api/v2/audio-prefs/123", "/silo/api/v2/subtitle-prefs/123", "/silo/api/v2/play/123"} {
		for _, method := range []string{"GET", "PUT", "DELETE", "POST"} {
			want := method != "GET" && path != "/silo/api/v2/play/123"
			appSaves(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				if store.PersonSaves(r.Context()) != want {
					t.Errorf("attente des sauvegardes %s %s, attendu %v", method, path, want)
				}
			})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, path, nil))
		}
	}
}
