package bookacquisition

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestShelfmarkFrenchBookRequestAndStatuses(t *testing.T) {
	var writes atomic.Int32
	s, server := testService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/metadata/search":
			if r.URL.Query().Get("content_type") != "audiobook" || r.URL.Query().Get("language") != "fr" {
				t.Error("missing audiobook/French scope")
			}
			w.Write([]byte(`{"books":[{"provider":"hardcover","provider_id":"12","title":"Dune","authors":["Frank Herbert"],"language":"fr"},{"provider":"openlibrary","provider_id":"12","title":"Dune","authors":["Frank Herbert"],"language":"fre"},{"provider":"hardcover","provider_id":"13","title":"Dune","authors":["Frank Herbert"],"language":"en"}]}`))
		case "/api/requests":
			if r.Method == "POST" {
				writes.Add(1)
				var body struct {
					Context map[string]string `json:"context"`
					Book    map[string]string `json:"book_data"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.Context["content_type"] != "audiobook" || body.Context["request_level"] != "book" || body.Book["provider_id"] != "12" || body.Book["language"] != "fr" {
					t.Errorf("wrong request %+v", body)
				}
				w.WriteHeader(201)
				w.Write([]byte(`{"id":42,"status":"pending"}`))
			} else {
				w.Write([]byte(`[{"id":42,"status":"fulfilled"}]`))
			}
		default:
			t.Error("unexpected route", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	if err := s.Save(t.Context(), Settings{Provider: "shelfmark", URL: server.URL, Token: "shelfmark-secret"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Test(t.Context()); err != nil {
		t.Fatal(err)
	}
	books, err := s.Search(t.Context(), "Dune")
	if err != nil || len(books) != 2 {
		t.Fatalf("books %+v %v", books, err)
	}
	if writes.Load() != 0 {
		t.Fatal("search submitted acquisition")
	}
	r, err := s.Submit(t.Context(), books[0].Ticket, 7)
	if err != nil || r.RemoteID != "42" {
		t.Fatalf("request %+v %v", r, err)
	}
	if err = s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	requests, err := s.Requests(t.Context())
	if err != nil || requests[0].Status != "fulfilled" {
		t.Fatalf("states %+v %v", requests, err)
	}
	if !strings.HasPrefix(books[0].ID, "hardcover:") || !strings.HasPrefix(books[1].ID, "openlibrary:") {
		t.Fatal("metadata provider identities collided")
	}
	if err = s.Save(t.Context(), Settings{Provider: "readmeabook", URL: server.URL, Token: "rmab-secret"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Submit(t.Context(), books[1].Ticket, 7); err == nil {
		t.Fatal("Shelfmark selection submitted to ReadMeABook")
	}
}
