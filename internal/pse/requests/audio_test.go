package requests

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestBookConversionIsApprovedButNotImported(t *testing.T) {
	// Piper accepted the job, but no exported book has been matched yet.
	item := (Audio{Kind: "ebook", State: "conversion", Receipt: "job-id"}).book()
	if id, ok := item["matchedBookId"]; !ok || id != nil || item["status"] != "approved" {
		t.Fatalf("unexpected BookOrbit status: %+v", item)
	}
}

func TestAudioAdapters(t *testing.T) {
	s, _ := fixture(t)
	h := s.Dispatch(nil)
	const dn = "droppedneedle/api/v3/"
	const bo = "bookorbit/api/v1/"
	const id = "25726f6a-9b48-4123-a782-7e12680ddaa1"
	const album = `{"musicbrainz_id":"` + id + `","album":"Album","artist":"Name"}`
	const book = `{"title":"Test","authors":["Author"],"providerKey":"openlibrary","providerId":"OL2W"}`
	key := "bok_" + strings.Repeat("X", 49)
	call := func(method, path, body, credential string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, DispatchPath+path, strings.NewReader(body))
		if strings.HasPrefix(path, bo) {
			r.Header.Set("Authorization", "Bearer "+credential)
		} else {
			r.Header.Set("X-Api-Key", credential)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	call("GET", bo+"auth/me", "", key, 404)
	opts := map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": "https://example.invalid", "PSE_REQUESTS_KEY": "sync", "PSE_REQUESTS_AUDIO_KEY": key}
	defer pseenv.Replace(opts)()
	c := Load()
	call("GET", dn+"version", "", "sync", 404)
	call("GET", bo+"auth/me", "", "sync", 404)
	call("GET", dn+"version", "", key, 200)
	call("GET", dn+"library/stats", "", key, 200)
	call("POST", bo+"book-requests/availability", "{}", key, 200)
	call("POST", bo+"books/query", "{}", key, 200)
	call("POST", bo+"book-requests", book, key, 400)
	call("POST", dn+"requests/albums", "{}", key, 400)
	call("POST", dn+"requests/albums", album, key, 200)
	call("POST", dn+"requests/albums", album, key, 200)
	if !strings.Contains(call("GET", dn+"requests/active", "", key, 200), id) {
		t.Fatal("missing album")
	}
	var pair struct {
		Ebook, Audiobook struct {
			Request struct {
				ID                int64
				MediaKind, Status string
			}
		}
	}
	data := call("POST", bo+"book-requests/pairs", book, key, 200)
	if json.Unmarshal([]byte(data), &pair) != nil || pair.Ebook.Request.ID == 0 || pair.Ebook.Request.ID == pair.Audiobook.Request.ID || pair.Ebook.Request.Status != "pending" || pair.Audiobook.Request.MediaKind != "audiobook" {
		t.Fatal("invalid pair")
	}
	if data != call("POST", bo+"book-requests/pairs", book, key, 200) {
		t.Fatal("replayed pair changed")
	}
	if list, err := s.AudioList(t.Context(), c, ""); err != nil || len(list) != 3 {
		t.Fatal("duplicate records", err)
	}
	path := bo + fmt.Sprintf("book-requests/%d", pair.Ebook.Request.ID)
	call("POST", path+"/cancel", "", key, 200)
	call("DELETE", dn+"requests/active/"+id, "", key, 200)
	if !strings.Contains(call("GET", path, "", key, 200), "cancelled") {
		t.Fatal("not cancelled")
	}
	if data == call("POST", bo+"book-requests/pairs", book, key, 200) {
		t.Fatal("cancelled receipt reused")
	}
	if list, err := s.AudioList(t.Context(), c, "review"); err != nil || len(list) != 2 {
		t.Fatal("incorrect active records")
	}
	opts["PSE_REQUESTS_URL"] = "https://other.invalid"
	defer pseenv.Replace(opts)()
	call("GET", bo+"auth/me", "", key, 404)
	if list, err := s.AudioList(t.Context(), Load(), ""); err != nil || len(list) != 0 {
		t.Fatal("cross-server history")
	}
}

func TestAudioReservation(t *testing.T) {
	s, _ := fixture(t)
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": "https://example.invalid", "PSE_REQUESTS_KEY": "sync", "PSE_REQUESTS_AUDIO_KEY": "bok_" + strings.Repeat("X", 49)})()
	ctx := t.Context()
	c := Load()
	for _, source := range []string{"first", "second"} {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		item, err := acceptAudio(ctx, tx, c, Audio{Kind: "ebook", Title: "Test", Creator: "Name", Source: source})
		if err != nil || tx.Commit() != nil {
			t.Fatal("insert", err)
		}
		if s.MoveAudio(ctx, c, item, "uncertain", "", "") != nil || s.MoveAudio(ctx, c, item, "uncertain", "", "") == nil {
			t.Fatal("duplicate confirmation")
		}
		item.State = "uncertain"
		if err := s.MoveAudio(ctx, c, item, "waiting", "file", "account/voice"); err != nil {
			t.Fatal(err)
		}
	}
	waiting, err := s.AudioList(ctx, c, "waiting")
	if err != nil || len(waiting) != 1 {
		t.Fatal("same file queued twice", err)
	}
	if s.MoveAudio(ctx, c, waiting[0], "cancelled", "", "") != nil || s.MoveAudio(ctx, c, waiting[0], "uncertain", "", "") == nil {
		t.Fatal("cancelled work started")
	}
}
