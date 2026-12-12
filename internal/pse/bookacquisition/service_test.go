package bookacquisition

import (
	"encoding/json"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/store"
)

func testService(t *testing.T, h http.HandlerFunc) (*Service, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{DB: store.OpenTest(t), Sealer: cfg, HTTP: server.Client()}
	if err = s.Save(t.Context(), Settings{Provider: "readmeabook", URL: server.URL, Token: "rmab_test_secret"}); err != nil {
		t.Fatal(err)
	}
	return s, server
}
func TestFrenchSearchExplicitSubmissionAndDeduplication(t *testing.T) {
	var writes atomic.Int32
	s, _ := testService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer rmab_test_secret" {
			t.Error("missing token")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/me":
			w.Write([]byte(`{"user":{"id":"owner"}}`))
		case "/api/audiobooks/search":
			w.Write([]byte(`{"results":[{"asin":"FR1","title":"Dune","author":"Frank Herbert","language":"French"},{"asin":"EN1","title":"Dune","language":"English"},{"asin":"UNKNOWN","title":"Dune"}]}`))
		case "/api/requests/request-1":
			w.Write([]byte(`{"request":{"id":"request-1","status":"available"}}`))
		case "/api/requests":
			if r.Method == "POST" {
				writes.Add(1)
				var body map[string]map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["audiobook"]["asin"] != "FR1" {
					t.Error("wrong edition")
				}
				w.Write([]byte(`{"request":{"id":"request-1"}}`))
			} else {
				w.Write([]byte(`{"requests":[{"id":"request-1","status":"available"}]}`))
			}
		default:
			t.Error("unexpected route", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	if err := s.Test(t.Context()); err != nil {
		t.Fatal(err)
	}
	books, err := s.Search(t.Context(), "Dune")
	if err != nil || len(books) != 1 || books[0].ID != "FR1" {
		t.Fatalf("books %+v %v", books, err)
	}
	if writes.Load() != 0 {
		t.Fatal("search submitted a request")
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Submit(t.Context(), books[0].Ticket, 7); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if writes.Load() != 1 {
		t.Fatal("duplicate submission", writes.Load())
	}
	if err = s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	requests, err := s.Requests(t.Context())
	if err != nil || len(requests) != 1 || requests[0].Status != "available" {
		t.Fatalf("requests %+v %v", requests, err)
	}
	settings, err := s.Settings(t.Context())
	if err != nil || settings.Token != "" || !settings.HasToken {
		t.Fatal("secret exposed")
	}
	var raw string
	if err = s.DB.QueryRow("SELECT secret FROM pse_book_acquisition_config").Scan(&raw); err != nil || strings.Contains(raw, "rmab_test_secret") {
		t.Fatal("secret not sealed")
	}
	if _, err = s.Submit(t.Context(), "forged", 7); err == nil {
		t.Fatal("forged choice accepted")
	}
}
func TestUncertainSubmissionIsNotRetried(t *testing.T) {
	var writes atomic.Int32
	s, _ := testService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			writes.Add(1)
			w.WriteHeader(502)
			return
		}
		w.Write([]byte(`{"results":[{"asin":"FR1","title":"Dune","language":"fr"}]}`))
	})
	books, err := s.Search(t.Context(), "Dune")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		r, err := s.Submit(t.Context(), books[0].Ticket, 7)
		if err != nil || r.Status != "uncertain" {
			t.Fatalf("request %+v %v", r, err)
		}
	}
	if writes.Load() != 1 {
		t.Fatal("retried ambiguous write")
	}
}
func TestEndpointChangeNeedsTokenAndInvalidatesChoices(t *testing.T) {
	s, server := testService(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[{"asin":"FR1","title":"Dune","language":"fr"}]}`))
	})
	books, err := s.Search(t.Context(), "Dune")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Save(t.Context(), Settings{Provider: "readmeabook", URL: "https://other.invalid"}); err == nil {
		t.Fatal("token reused across hosts")
	}
	if err = s.Save(t.Context(), Settings{Provider: "readmeabook", URL: server.URL}); err != nil {
		t.Fatal(err)
	}
	if err = s.Save(t.Context(), Settings{Provider: "readmeabook", URL: "https://other.invalid", Token: "other"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Submit(t.Context(), books[0].Ticket, 7); err == nil {
		t.Fatal("old endpoint choice accepted")
	}
}
func TestRedirectCannotForwardToken(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer target.Close()
	s, _ := testService(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) })
	if err := s.Test(t.Context()); err == nil || calls.Load() != 0 {
		t.Fatal("followed redirect with secret")
	}
}

func TestDisabledDownloadsRejectBeforeProviderOrDatabase(t *testing.T) {
	restore := pseenv.Replace(map[string]string{"PSE_AUDIOBOOK_DOWNLOADS": "off"})
	defer restore()
	// A nil DB/provider proves no request or external side effect is attempted.
	_, err := (&Service{}).Submit(t.Context(), "previously-issued-ticket", 1)
	if err == nil || !strings.Contains(err.Error(), "désactivées") {
		t.Fatalf("got %v", err)
	}
}
