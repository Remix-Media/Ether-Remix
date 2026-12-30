package app

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/pse/themes"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestSeerrWatchlistLibraryLifecycle(t *testing.T) {
	const base = "https://192.0.2.1"
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": base, "PSE_REQUESTS_KEY": "fixture"})()
	ctx, db := t.Context(), store.OpenTest(t)
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_titles(key,type) VALUES(?,'movie'),(?,'show')", core.MovieKey(42), core.ShowKey(42)); err != nil {
		t.Fatal(err)
	}
	th, err := themes.New(ctx, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	var empty atomic.Bool
	client := &http.Client{Transport: seerrPiperTransport(func(r *http.Request) (*http.Response, error) {
		var data string
		if r.Method != "GET" {
			return nil, fmt.Errorf("unexpected write to SeerrNG")
		}
		switch r.URL.Path {
		case "/api/v1/request":
			data = `{"results":[],"pageInfo":{"results":0}}`
		case "/api/v1/user/7":
			data = `{"id":7}`
		case "/api/v1/user/7/watchlist":
			data = `{"page":1,"totalPages":1,"totalResults":2,"results":[{"mediaType":"movie","tmdbId":42},{"mediaType":"tv","tmdbId":42}]}`
			if empty.Load() {
				data = `{"page":1,"totalPages":1,"totalResults":0,"results":[]}`
			}
		default:
			return nil, fmt.Errorf("unexpected route")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	service := requests.Start(db, seerrcatalog.New(db, client), client, nil, nil, nil, nil)
	defer service.Close()
	a := &App{db: db, log: slog.Default()}
	defer pseRuntimes.Delete(a)
	defer a.workers.Close()
	a.startSeerrWatchlists(service, th)
	handler := th.Handler(nil, a.pseLangExemptChanged)
	call := func(method, path, data string) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(data)))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	payload := fmt.Sprintf(`{"name":"Suivi","contentMode":"seerrWatchlist","type":"mixed","users":[9],"visibility":{"watchlist":{"id":7,"server":"%x"},"default":"show","rules":[]}}`, sha256.Sum256([]byte(base)))
	if body := call("POST", "/visibility/preview", payload); !strings.Contains(body, `"visible":2`) {
		t.Fatal(body)
	}
	if body := call("POST", "/", payload); !strings.Contains(body, `"watchlistStatus"`) || strings.Contains(body, "fixture") {
		t.Fatal("missing or unsafe watchlist status")
	}
	parts := th.Themes()
	if len(parts) != 2 {
		t.Fatal("missing mixed sections")
	}
	viewer := &core.User{ID: 9}
	wait := func(want ...core.RatingKey) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			var got []core.RatingKey
			for _, part := range parts {
				if !part.VisibleTo(viewer) || part.VisibleTo(&core.User{ID: 10}) {
					t.Fatal("incorrect audience")
				}
				got = append(got, frontend.PSEThemeKeys(ctx, th, part, viewer)...)
			}
			if slices.Equal(got, want) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("expected %v, got %v", want, got)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait(core.MovieKey(42), core.ShowKey(42))
	if body := call("GET", "/", ""); strings.Contains(body, `"lastSync":0`) {
		t.Fatal("no last sync")
	}
	empty.Store(true)
	w := httptest.NewRecorder()
	service.Admin(w, httptest.NewRequest("POST", "/requests", strings.NewReader(`{"action":"sync"}`)))
	if w.Code != 202 {
		t.Fatal(w.Code)
	}
	wait()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM pse_requests").Scan(&n); err != nil || n != 0 {
		t.Fatal("watchlist became a request", err)
	}
}
