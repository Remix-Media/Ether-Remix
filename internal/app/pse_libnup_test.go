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
