package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/audiobooktts"
	"github.com/braedonsaunders/ether/internal/pse/bookacquisition"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

func audioFixture(t *testing.T) (*App, *requests.Service) {
	a := setupTestAppOwner(t)
	t.Cleanup(pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_AUDIO_KEY": "bok_" + strings.Repeat("X", 49), "PSE_REQUESTS_KEY": "test", "PSE_REQUESTS_URL": "http://127.0.0.1", "PSE_AUDIOBOOK_DOWNLOADS": "on"}))
	return a, pseRuntimeOf(a).requests
}
func dispatchTestAudio(t *testing.T, a *App, path, payload string) {
	t.Helper()
	r := httptest.NewRequest("POST", requests.DispatchPath+path, strings.NewReader(payload))
	key := pseenv.Get("PSE_REQUESTS_AUDIO_KEY")
	if strings.HasPrefix(path, "bookorbit") {
		r.Header.Set("Authorization", "Bearer "+key)
	} else {
		r.Header.Set("X-Api-Key", key)
	}
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("dispatch %s: %d", path, w.Code)
	}
}
func adminTestAudio(t *testing.T, a *App, s *requests.Service, payload string, want int) string {
	t.Helper()
	r := httptest.NewRequest("POST", "/requests/audio", strings.NewReader(payload))
	w := httptest.NewRecorder()
	a.seerrAudioAdmin(w, r, s)
	if w.Code != want {
		t.Fatalf("admin: %d, want %d", w.Code, want)
	}
	return w.Body.String()
}

func audioSelection(t *testing.T, a *App, s *requests.Service, id int64) string {
	t.Helper()
	var result struct {
		Choices []struct{ Token string }
		Viewers []struct{ ID int64 }
	}
	data := adminTestAudio(t, a, s, fmt.Sprintf(`{"id":%d,"action":"choices"}`, id), 200)
	if json.Unmarshal([]byte(data), &result) != nil || len(result.Choices) != 1 || result.Choices[0].Token == "" {
		t.Fatal("expected exactly one selection")
	}
	viewer := int64(0)
	if len(result.Viewers) > 0 {
		viewer = result.Viewers[0].ID
	}
	return fmt.Sprintf(`{"id":%d,"action":"confirm","viewer":%d,"token":%q}`, id, viewer, result.Choices[0].Token)
}

func TestSeerrAudioOwnerConfirmation(t *testing.T) {
	a, s := audioFixture(t)
	r := httptest.NewRequest("GET", "/requests/audio", nil)
	w := httptest.NewRecorder()
	a.seerrAudioAdmin(w, r.WithContext(core.WithCatalogViewer(r.Context(), &core.User{ID: 99})), s)
	if w.Code != 403 {
		t.Fatal("viewer read audio queue")
	}
	var sends atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/audiobooks/search":
			io.WriteString(w, `{"results":[{"asin":"1","author":"Test","title":"Volume","language":"fr"},{"asin":"2","author":"Other","title":"Volume","language":"fr"},{"asin":"3","author":"Test","title":"Volume","language":"en"}]}`)
		case "/api/requests":
			sends.Add(1)
			io.WriteString(w, `{"request":{"id":"fixture"}}`)
		case "/search/album":
			io.WriteString(w, `{"data":[{"id":7,"title":"Synth","artist":{"name":"Test"}},{"id":8,"title":"Other","artist":{"name":"Test"}}]}`)
		case "/album/7":
			io.WriteString(w, `{"id":7,"title":"Synth","artist":{"name":"Test"},"nb_tracks":1,"tracks":{"data":[{"id":5,"title":"Test only"}]}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer remote.Close()
	svc := bookacquisition.Service{DB: a.db, Sealer: a.cfg}
	if err := svc.Save(t.Context(), bookacquisition.Settings{Provider: "readmeabook", URL: remote.URL, Token: "test-only"}); err != nil {
		t.Fatal(err)
	}
	pseRuntimeOf(a).playlistSync(a).Deezer.API = remote.URL
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"audiobook","title":"Volume","authors":["Test"]}`)
	dispatchTestAudio(t, a, "droppedneedle/api/v3/requests/albums", `{"album":"Synth","artist":"Test","musicbrainz_id":"25726f6a-9b48-4123-a782-7e12680ddaa1"}`)
	rows, err := s.AudioList(t.Context(), requests.Load(), "review")
	if err != nil || len(rows) != 2 || sends.Load() != 0 {
		t.Fatal("unexpected initial queue")
	}
	for _, row := range rows {
		cmd := audioSelection(t, a, s, row.ID)
		adminTestAudio(t, a, s, cmd, 200)
		adminTestAudio(t, a, s, cmd, 409)
		after, err := s.AudioItem(t.Context(), requests.Load(), row.ID)
		if err != nil || after.Receipt == "" || after.State != map[string]string{"audiobook": "requested", "music": "playlist"}[row.Kind] {
			t.Fatal("incorrect receipt")
		}
	}
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM pse_music_playlists WHERE name LIKE 'SeerrNG%'").Scan(&count); err != nil || count != 1 || sends.Load() != 1 {
		t.Fatal("duplicate or missing action")
	}
}

func TestSeerrEPUBIdentity(t *testing.T) {
	item := requests.Audio{Kind: "ebook", Receipt: "id", Revision: "account/voice", Title: "Test", Creator: "Author"}
	b := audiobooktts.EPUB{Title: "test", Author: "Author", Revision: "account", ID: "id"}
	if !sameSeerrBook(item, b, "voice") || sameSeerrBook(item, b, "other") {
		t.Fatal("voice")
	}
	for _, change := range []func(*audiobooktts.EPUB){func(b *audiobooktts.EPUB) { b.Revision = "other" }, func(b *audiobooktts.EPUB) { b.ID = "other" }, func(b *audiobooktts.EPUB) { b.Author = "other" }, func(b *audiobooktts.EPUB) { b.Title = "other" }} {
		copy := b
		change(&copy)
		if sameSeerrBook(item, copy, "voice") {
			t.Fatal("mismatch accepted")
		}
	}
}
