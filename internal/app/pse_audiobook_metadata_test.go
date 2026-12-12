package app

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestAudiobookMetadataRejectsViewer(t *testing.T) {
	a := setupTestApp(t, true)
	for _, path := range []string{"status", "local", "search", "lookup", "apply", "remove", "identify"} {
		r := httptest.NewRequest("POST", "/audiobook-metadata/"+path, strings.NewReader(`{}`))
		r = r.WithContext(core.WithCatalogViewer(r.Context(), &core.User{ID: 99}))
		w := httptest.NewRecorder()
		a.pseAudiobookMetadataAPI(w, r)
		if w.Code != 403 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}
