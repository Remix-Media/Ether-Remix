package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
)

func TestLibnupStremioMasksPersonalManifestFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "private upstream failure", http.StatusBadGateway)
	}))
	defer server.Close()
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = cfg.Update(func(c *config.Config) error {
		c.Indexers = []config.Indexer{{ID: "personal", Kind: config.IndexerKindStremio, Enabled: true, URL: server.URL + "/secret-personal-token/manifest.json"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a := &App{cfg: cfg}
	_, err = a.libnupStremio(context.Background(), config.DebridProvider{Libnup: config.LibnupOptions{StremioSourceID: "personal"}}, core.Release{}, debrid.File{ID: "12345678-1234-1234-1234-123456789abc_f1", Path: "Movie.mkv", Size: 100})
	if !errors.Is(err, core.ErrNotAvailable) {
		t.Fatalf("expected sanitized availability error, got %v", err)
	}
}

func TestLibnupRoutesRejectUnauthenticated(t *testing.T) {
	a := &App{}
	handler := a.libnupHandler()
	for _, tc := range []struct{ method, path string }{
		{"GET", "/account/status"}, {"HEAD", "/account/status"},
		{"POST", "/account/protect"}, {"POST", "/account/add-link"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != http.StatusForbidden {
				t.Fatalf("status=%d, expected owner-only denial", w.Code)
			}
		})
	}
}

func TestLibnupOwnerRoutesReachAccountHandler(t *testing.T) {
	a := setupTestAppOwner(t)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/libnup/missing/status", ""},
		{"HEAD", "/api/libnup/missing/status", ""},
		{"POST", "/api/libnup/missing/protect", `{}`},
		{"POST", "/api/libnup/missing/add-link", `{"name":"Test","link":"https://example.invalid/test"}`},
	} {
		w := doAdminAPI(t, a, tc.method, tc.path, tc.body)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body)
		}
	}
}
