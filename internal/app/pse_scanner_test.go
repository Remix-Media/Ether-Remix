package app

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/plextv"
)

func TestSeerrRequestIndexWaitsForAudit(t *testing.T) {
	a := &App{}
	defer pseRuntimes.Delete(a)
	rt := pseRuntimeOf(a)
	rt.associationPending.Store(true)
	if _, err := a.seerrRequestIndex(t.Context(), nil); err == nil {
		t.Fatal("audit must prevent cursor advancement")
	}
}

func TestSeerrIndexScannerRouting(t *testing.T) {
	const token = "test-scanner-owner"
	t.Setenv("PSE_REQUESTS_ON", "on")
	t.Setenv("PSE_REQUESTS_PLEX_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(token))))
	tv := &velaPlexTVRoundTripper{accounts: map[string]plextv.Account{token: {ID: 1, Username: "scanner"}}}
	a := setupTestAppWith(t, true, Options{plextvHTTP: &http.Client{Transport: tv}})
	for _, test := range []struct {
		product, auth string
		visible       bool
	}{
		{"Seerr", token, true}, {"SeerrNG", token, true}, {"Seerr", "wrong", false}, {"Plex", token, false}, {"", "", false},
	} {
		r := httptest.NewRequest("GET", "/library/sections", nil)
		r.Header.Set("X-Plex-Product", test.product)
		r.Header.Set("X-Plex-Token", test.auth)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), "Index Remix") != test.visible {
			t.Fatalf("%s: HTTP %d", test.product, w.Code)
		}
	}
}

func TestSeerrJellyfinRoutingWithoutPlex(t *testing.T) {
	t.Setenv("PSE_REQUESTS_SCANNER", "jellyfin")
	t.Setenv("PSE_REQUESTS_JELLYFIN_SECRET", strings.Repeat("x", 40))
	a := setupTestApp(t, true)
	for path, status := range map[string]int{"/System/Info/Public": 200, "/Library/MediaFolders": 401} {
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/integrations/seerr/jellyfin"+path, nil))
		if w.Code != status {
			t.Fatalf("%s HTTP %d", path, w.Code)
		}
	}
}
