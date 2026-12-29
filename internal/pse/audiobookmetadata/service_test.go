package audiobookmetadata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func fixture() Book {
	return Book{ASIN: "B00YN5VOVM", Title: "Le Petit Prince", Authors: []Person{{Name: "Antoine de Saint-Exupéry"}}, Narrators: []Person{{Name: "Bernard Giraudeau"}}, Language: "french", Region: "fr", Duration: 108, Format: "unabridged", Summary: "<p>Résumé</p>", Image: "https://m.media-amazon.com/images/I/example.jpg"}
}
func testService(t *testing.T, handler http.HandlerFunc) *Service {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s := New(store.OpenTest(t), srv.Client())
	s.BaseURL = srv.URL
	s.Interval = 0
	return s
}
func TestCacheDedupPersistenceAndFallback(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			w.WriteHeader(503)
			return
		}
		if r.URL.Query().Get("region") != "fr" || r.URL.Query().Get("q") != "B00YN5VOVM" {
			t.Error("wrong region/ASIN")
		}
		_ = json.NewEncoder(w).Encode([]Book{fixture()})
	})
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.Lookup(t.Context(), "b00yn5vovm")
			if e != nil || len(r.Books) != 1 {
				t.Errorf("lookup: %v", e)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("requests %d", calls.Load())
	}
	restarted := New(s.DB, s.HTTP)
	restarted.BaseURL = s.BaseURL
	if _, e := restarted.Lookup(t.Context(), "B00YN5VOVM"); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 {
		t.Fatal("cache not persistent")
	}
	fail.Store(true)
	r, e := s.Refresh(t.Context(), "B00YN5VOVM")
	if e != nil || !r.Stale || len(r.Books) != 1 {
		t.Fatalf("fallback %+v %v", r, e)
	}
	if _, e = s.Lookup(t.Context(), "B00YN5VOVM"); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 2 {
		t.Fatal("backoff ignored")
	}
}
func TestRateLimitPersistsAcrossQueriesAndRestart(t *testing.T) {
	var calls atomic.Int32
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "7200")
		w.WriteHeader(429)
	})
	if _, e := s.Search(t.Context(), "first"); e == nil {
		t.Fatal("429 accepted")
	}
	var retry int64
	if err := s.DB.QueryRow("SELECT retry_at FROM pse_audiobook_metadata_cache WHERE cache_key='provider'").Scan(&retry); err != nil || retry < time.Now().Add(119*time.Minute).Unix() {
		t.Fatalf("long Retry-After shortened: %d %v", retry, err)
	}
	restarted := New(s.DB, s.HTTP)
	restarted.BaseURL = s.BaseURL
	if _, e := restarted.Search(t.Context(), "different"); e == nil {
		t.Fatal("provider backoff ignored")
	}
	if calls.Load() != 1 {
		t.Fatal("429 retried through another query")
	}
}
func TestInvalidForeignAndTimeout(t *testing.T) {
	for _, body := range []string{`null`, `{}`, `not-json`, `[{"asin":"B00YN5VOVM","title":"paper edition"}]`} {
		t.Run(body, func(t *testing.T) {
			s := testService(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) })
			if _, e := s.Lookup(t.Context(), "B00YN5VOVM"); e == nil {
				t.Fatal("invalid book accepted")
			}
		})
	}
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		b := fixture()
		b.Language = "english"
		_ = json.NewEncoder(w).Encode([]Book{b})
	})
	if r, e := s.Search(t.Context(), "Prince"); e != nil || len(r.Books) != 0 {
		t.Fatal("foreign edition included")
	}
	slow := testService(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	slow.HTTP.Timeout = 20 * time.Millisecond
	if _, e := slow.Search(t.Context(), "Prince"); e == nil {
		t.Fatal("timeout ignored")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := slow.Search(ctx, "another"); e == nil {
		t.Fatal("cancel ignored")
	}
}
func TestEditionEvidenceAndManualStorage(t *testing.T) {
	b := fixture()
	seed := Seed{Root: "r", ID: "book-1", Title: b.Title, Author: b.Authors[0].Name, Narrator: b.Narrators[0].Name, Duration: 6480}
	if _, ok := Select(seed, []Book{b}); !ok {
		t.Fatal("strong edition rejected")
	}
	cases := []Seed{seed, seed, seed, seed, seed}
	cases[0].Narrator = "Other"
	cases[1].Duration = 120
	cases[2].Author = "Other"
	cases[3].Narrator = ""
	cases[4].Conflicting = true
	for _, c := range cases {
		if _, ok := Select(c, []Book{b}); ok {
			t.Fatalf("weak evidence accepted %+v", c)
		}
	}
	other := b
	other.ASIN = "B00YN5VOVN"
	if _, ok := Select(seed, []Book{b, other}); ok {
		t.Fatal("ambiguous editions merged")
	}
	seed.ASIN = b.ASIN
	seed.Narrator = ""
	if _, ok := Select(seed, []Book{b, other}); !ok {
		t.Fatal("exact ASIN ignored")
	}
	s := testService(t, func(w http.ResponseWriter, r *http.Request) { t.Fatal("storage made a network request") })
	if e := s.Save(t.Context(), seed, b); e != nil {
		t.Fatal(e)
	}
	saved, e := s.Saved(t.Context(), "r", "book-1")
	if e != nil || saved.ASIN != b.ASIN {
		t.Fatal("manual match not stored", e)
	}
	if wrong, e := s.Saved(t.Context(), "other-root", "book-1"); e != nil || wrong != nil {
		t.Fatal("root isolation")
	}
	if e := s.Remove(t.Context(), "r", "book-1"); e != nil {
		t.Fatal(e)
	}
	if got, _ := s.Saved(t.Context(), "r", "book-1"); got != nil {
		t.Fatal("correction removal failed")
	}
}
func TestOverlayPreservesIdentityAndLocalDuration(t *testing.T) {
	b := fixture()
	item := core.KindItem{ID: "book-123", Key: core.PluginKey(456), Level: "book", ChildCount: 2, Fields: map[string]json.RawMessage{"durationSec": json.RawMessage(`6480`)}}
	Overlay(&item, b)
	if item.ID != "book-123" || item.Key != core.PluginKey(456) || item.ChildCount != 2 || string(item.Fields["durationSec"]) != "6480" {
		t.Fatal("identity or local duration changed")
	}
	if item.Title != b.Title || item.Summary != "Résumé" || len(item.Art) != 1 {
		t.Fatal("metadata missing")
	}
	b.Image = "http://127.0.0.1/private"
	item.Art = nil
	Overlay(&item, b)
	if len(item.Art) != 0 {
		t.Fatal("unsafe artwork allowed")
	}
}

func TestOverlayWithoutNarrators(t *testing.T) {
	b := fixture()
	b.Narrators = nil
	var item core.KindItem
	Overlay(&item, b)
	if _, ok := item.Fields["narrators"]; ok {
		t.Error("missing narrator credits must not produce a null field")
	}
	const local = `[{"name":"Local narrator"}]`
	item.Fields["narrators"] = json.RawMessage(local)
	for _, narrators := range [][]Person{nil, {}} {
		b.Narrators = narrators
		Overlay(&item, b)
		if got := string(item.Fields["narrators"]); got != local {
			t.Fatalf("local narrator credit replaced by %s", got)
		}
	}
}
