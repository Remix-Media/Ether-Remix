package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestPSEIndexCoverage(t *testing.T) {
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: store.OpenTest(t), log: slog.Default(), cfg: cfg}
	t.Cleanup(func() { pseRuntimes.Delete(a) })
	pseRuntimeOf(a).once.Do(func() {}) // preserve process-wide console overrides
	handlers := map[string]http.Handler{}
	a.pseHandlers(handlers)
	endpoint := http.StripPrefix("/pse", handlers["pse"])
	request := func(method string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		endpoint.ServeHTTP(w, httptest.NewRequest(method, "/pse/indexer/coverage", nil))
		return w
	}
	if w := request(http.MethodPost); w.Code != http.StatusMethodNotAllowed {
		t.Fatal(w.Code)
	}
	if _, err := a.db.Exec(`INSERT INTO catalog_titles(key,type,browsable) VALUES(?,'movie',1)`, core.MovieKey(1)); err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{0, 1} {
		if count == 1 {
			if _, err := a.db.Exec(`INSERT INTO pse_alko_titles(title_key) VALUES(?)`, core.MovieKey(1)); err != nil {
				t.Fatal(err)
			}
		}
		w := request(http.MethodGet)
		var c releasedb.Coverage
		if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || c.Movie.Titles != 1 || c.Movie.Alko != count || w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status %d, body %s, error %v", w.Code, w.Body, err)
		}
	}
}
