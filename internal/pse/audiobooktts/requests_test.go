package audiobooktts

import (
	"encoding/json"
	"errors"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestEbookRequestSubmission(t *testing.T) {
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{DB: store.OpenTest(t), Sealer: cfg}
	ctx := t.Context()
	var calls, writes, status atomic.Int32
	var disable atomic.Bool
	const row = `{"_id":"0123456789abcdef01234567","title":"Mon livre","author":"Test","status":"pending","category":"ebook","format":"epub","private":"test-only"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("wrong credentials")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/books/search":
			if r.URL.Query().Get("q") != "Un & deux" || r.URL.Query().Get("maxResults") != "10" {
				t.Error("bad catalogue query")
			}
			io.WriteString(w, `{"results":[{"volumeInfo":{"title":"Mon livre","authors":["Test"],"description":"test-only"}},{"volumeInfo":{"title":"Suite","authors":["Auteur inconnu"]}}]}`)
		case "GET /api/requests/my-requests":
			if disable.Load() {
				pseenv.Replace(map[string]string{"PSE_AUDIOBOOK_DOWNLOADS": "off"})
			}
			if r.URL.RawQuery != "" {
				t.Error("unexpected history filter")
			}
			if writes.Load() == 1 && status.Load() == 0 {
				io.WriteString(w, "["+row+"]")
				return
			}
			io.WriteString(w, `[]`)
		case "POST /api/requests":
			writes.Add(1)
			var body map[string]string
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 4 || body["title"] != "Mon livre" || body["author"] != "Test" || body["category"] != "ebook" || body["format"] != "epub" {
				t.Error("wrong submission")
			}
			if status.Load() != 0 {
				w.WriteHeader(int(status.Load()))
				return
			}
			w.WriteHeader(201)
			io.WriteString(w, row)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	if err = s.SaveEbook(ctx, EbookSettings{URL: server.URL, Token: "test-only"}); err != nil {
		t.Fatal(err)
	}
	book := EbookTitle{Title: " Mon livre ", Author: "Test"}
	rev, err := s.EbookConfirmation(ctx)
	if err != nil || rev == "" {
		t.Fatal(err)
	}
	if _, err = s.RequestEbook(ctx, book, "stale"); err == nil {
		t.Fatal("stale confirmation accepted")
	}
	restore := pseenv.Replace(map[string]string{"PSE_AUDIOBOOK_DOWNLOADS": "off"})
	_, e1 := s.RequestEbook(ctx, book, rev)
	_, e2 := s.SearchEbooks(ctx, "Test")
	restore()
	_, e3 := s.RequestEbook(ctx, EbookTitle{Title: "Test"}, rev)
	if e1 == nil || e2 == nil || e3 == nil || calls.Load() != 0 {
		t.Fatal("disabled or invalid request escaped")
	}
	hits, err := s.SearchEbooks(ctx, "Un & deux")
	if err != nil || len(hits) != 2 || hits[0].Author != "Test" || hits[1].Author != "" || calls.Load() != 1 {
		t.Fatal(hits, err)
	}
	reset := pseenv.Replace(map[string]string{})
	disable.Store(true)
	_, err = s.RequestEbook(ctx, book, rev)
	reset()
	disable.Store(false)
	if err == nil || writes.Load() != 0 {
		t.Fatal("write after disabling downloads")
	}
	first, err := s.RequestEbook(ctx, book, rev)
	if err != nil || first.Existing || first.Status != "pending" {
		t.Fatal(first, err)
	}
	again, err := s.RequestEbook(ctx, EbookTitle{Title: "MON  LIVRE", Author: "test"}, rev)
	if err != nil || !again.Existing || first.ID != again.ID || writes.Load() != 1 {
		t.Fatal(again, err)
	}
	for _, code := range []int32{429, 502, 201} {
		status.Store(code)
		before := writes.Load()
		_, err = s.RequestEbook(ctx, book, rev)
		if err == nil || writes.Load() != before+1 || (code != 429 && !errors.Is(err, errUnconfirmed)) {
			t.Fatal(code, err)
		}
	}
}
