package app

import (
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSeerrIndexScannerRouting(t *testing.T) {
	const token = "test-scanner-owner"
	t.Setenv("PSE_REQUESTS_ON", "on")
	t.Setenv("PSE_REQUESTS_PLEX_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(token))))
	a := setupTestApp(t, true)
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
