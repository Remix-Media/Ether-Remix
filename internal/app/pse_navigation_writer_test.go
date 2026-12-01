package app

import (
	"context"
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/plextv"
	"github.com/braedonsaunders/ether/internal/store"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A background writer must not make warm Plex navigation wait for its write gate.
func TestPSEPlexNavigationWithBusyWriter(t *testing.T) {
	a := setupTestApp(t, true)
	ctx := context.Background()
	if err := a.users.SetOwner(ctx, plextv.Account{ID: 42, Username: "owner"}, "owner-token"); err != nil {
		t.Fatal(err)
	}
	title := core.Title{Key: core.MovieKey(777), Type: core.TypeMovie, Title: "Navigation", Year: 2020, Released: time.Unix(1, 0)}
	if err := a.catalog.UpsertTitle(ctx, title, true); err != nil {
		t.Fatal(err)
	}
	inst, ok := a.frontends.registry.Instance("plex")
	if !ok {
		t.Fatal("Plex not mounted")
	}
	paths := []string{"/hubs/promoted", fmt.Sprintf("/library/metadata/%d", title.Key), "/library/sections/1/all?X-Plex-Container-Size=12"}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			call := func(ctx context.Context) *httptest.ResponseRecorder {
				r := httptest.NewRequest("GET", path, nil).WithContext(ctx)
				r.RemoteAddr = "192.0.2.20:1234"
				r.Header.Set("X-Plex-Token", "owner-token")
				r.Header.Set("X-Plex-Product", "Plex Web")
				r.Header.Set("X-Plex-Client-Identifier", "navigation-test")
				w := httptest.NewRecorder()
				inst.Handler().ServeHTTP(w, r)
				return w
			}
			if w := call(ctx); w.Code != 200 {
				t.Fatalf("warm: %d %s", w.Code, w.Body.String())
			}
			writer, err := a.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Rollback()
			run, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			measured, stats := store.WithQueryStats(run)
			start := time.Now()
			w := call(measured)
			elapsed := time.Since(start)
			if strings.HasPrefix(path, "/library/metadata/") && !strings.Contains(w.Body.String(), "Navigation") {
				t.Fatalf("missing title: %s", w.Body.String())
			}
			if w.Code != 200 || run.Err() != nil {
				t.Fatalf("blocked navigation: %d %v after %v", w.Code, run.Err(), elapsed)
			}
			if stats.Writes() != 0 || stats.WriteTransactions() != 0 {
				t.Fatalf("navigation wrote: statements=%d transactions=%d", stats.Writes(), stats.WriteTransactions())
			}
			t.Logf("warm navigation with held writer: %s, queries=%d rows=%d lock=%s", elapsed, stats.Queries(), stats.Rows(), stats.LockWait())
		})
	}
}
