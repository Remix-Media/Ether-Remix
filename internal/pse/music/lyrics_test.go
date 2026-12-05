package music

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// Deliberately fictitious lyrics: these fixtures contain no song text.
const fakeLyrics = `{"plainLyrics":"First fixture line\nSecond fixture line","syncedLyrics":"[00:00.00]First fixture line\n[00:02.50]Second fixture line"}`

func fakeLyricsClient(t *testing.T, status int, body string) (*lyricsClient, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !strings.Contains(r.Header.Get("User-Agent"), "Ether-Remix/") {
			t.Error("missing client identification")
		}
		if r.URL.Query().Get("track_name") == "" || r.URL.Query().Get("artist_name") == "" {
			t.Error("missing metadata")
		}
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	l := newLyricsClient()
	l.http = srv.Client()
	l.base = srv.URL + "/api/get"
	return l, calls
}
func TestLyricsFeishinAndLegacyResponses(t *testing.T) {
	h := newHarness(t, "")
	l, calls := fakeLyricsClient(t, 200, fakeLyrics)
	h.srv.lyrics = l
	ext := h.call("alice", "getOpenSubsonicExtensions")["openSubsonicExtensions"].([]any)
	if len(ext) != 1 || ext[0].(map[string]any)["name"] != "songLyrics" || ext[0].(map[string]any)["versions"].([]any)[0] != float64(1) {
		t.Fatalf("extensions: %#v", ext)
	}
	res := h.call("alice", "getLyricsBySongId", "id", "tr-100")
	lyrics := res["lyricsList"].(map[string]any)["structuredLyrics"].([]any)
	song := lyrics[0].(map[string]any)
	lines := song["line"].([]any)
	if song["synced"] != true || song["lang"] != "und" || lines[1].(map[string]any)["start"] != float64(2500) {
		t.Fatalf("Feishin lyrics: %#v", song)
	}
	legacy := h.call("alice", "getLyrics", "id", "tr-100")["lyrics"].(map[string]any)
	if legacy["value"] != "First fixture line\nSecond fixture line" || calls.Load() != 1 {
		t.Fatalf("legacy/cache: %#v calls=%d", legacy, calls.Load())
	}
	params := url.Values{"u": {"alice"}, "p": {"secret"}, "id": {"tr-100"}}
	xmlResponse := h.raw("getLyricsBySongId.view", params, nil)
	var wire struct {
		List struct {
			Songs []struct {
				Synced bool `xml:"synced,attr"`
				Lines  []struct {
					Start int64  `xml:"start,attr"`
					Text  string `xml:",chardata"`
				} `xml:"line"`
			} `xml:"structuredLyrics"`
		} `xml:"lyricsList"`
	}
	if err := xml.Unmarshal(xmlResponse.Body.Bytes(), &wire); err != nil || len(wire.List.Songs) != 1 || wire.List.Songs[0].Lines[1].Start != 2500 {
		t.Fatalf("XML: %s (%v)", xmlResponse.Body.String(), err)
	}
	query := h.call("alice", "getLyrics", "artist", "Fixture artist", "title", "Fixture title")["lyrics"].(map[string]any)
	if query["value"] != legacy["value"] {
		t.Fatalf("artist/title lookup: %#v", query)
	}
}
func TestLyricsJellyfinTimedAndPlain(t *testing.T) {
	for _, body := range []string{fakeLyrics, `{"plainLyrics":"First fixture line\nSecond fixture line"}`} {
		t.Run(body, func(t *testing.T) {
			h := newHarness(t, "")
			h.srv.lyrics, _ = fakeLyricsClient(t, 200, body)
			for _, path := range []string{"/Audio/", "/Items/"} {
				rec := httptest.NewRecorder()
				if !h.srv.ServeJellyfin(rec, httptest.NewRequest("GET", path+JellyfinGUID(guidTrack, 100)+"/Lyrics", nil), 7, Jellyfin{}) || rec.Code != 200 {
					t.Fatalf("Jellyfin: %d %s", rec.Code, rec.Body.String())
				}
				var dto struct {
					Metadata struct{ IsSynced bool }
					Lyrics   []map[string]any
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil || len(dto.Lyrics) != 2 {
					t.Fatalf("DTO %s (%v)", rec.Body.String(), err)
				}
				if dto.Metadata.IsSynced {
					if dto.Lyrics[1]["Start"] != float64(25_000_000) {
						t.Fatal(dto.Lyrics)
					}
				} else if _, ok := dto.Lyrics[0]["Start"]; ok {
					t.Fatal("plain text must not claim timing")
				}
			}
		})
	}
}
func TestLyricsCacheMissErrorsAndExpiry(t *testing.T) {
	track := Track{Title: "Fixture", Artist: Artist{Name: "Artist"}, Duration: 201}
	for _, status := range []int{200, 404, 429, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			l, calls := fakeLyricsClient(t, status, fakeLyrics)
			now := time.Now()
			l.now = func() time.Time { return now }
			for range 2 {
				_, err := l.get(context.Background(), track)
				if (err != nil) != (status >= 429) {
					t.Fatalf("status %d err %v", status, err)
				}
			}
			if calls.Load() != 1 {
				t.Fatalf("cache calls %d", calls.Load())
			}
			other := track
			other.Album.Title = "Another recording"
			_, _ = l.get(context.Background(), other)
			want := int32(2)
			if status == 429 {
				want = 1
			}
			if calls.Load() != want {
				t.Fatalf("recording/cooldown calls %d", calls.Load())
			}
			now = now.Add(25 * time.Hour)
			_, _ = l.get(context.Background(), track)
			if calls.Load() != want+1 {
				t.Fatal("cache did not expire")
			}
		})
	}
}
func TestLyricsSingleflight(t *testing.T) {
	l, calls := fakeLyricsClient(t, 200, fakeLyrics)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := l.get(context.Background(), Track{Title: "Fixture", Artist: Artist{Name: "Artist"}})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("concurrent calls %d", calls.Load())
	}
}

// Authorizations are checked before consulting a warm public lyrics cache.
type lyricRestrictedSource struct{ Source }

func (s lyricRestrictedSource) Track(ctx context.Context, id int64) (Track, error) {
	if core.CatalogViewerID(ctx) != 7 {
		return Track{}, ErrNotFound
	}
	return s.Source.Track(ctx, id)
}
func TestLyricsViewerIsolationAndAuthentication(t *testing.T) {
	h := newHarness(t, "")
	h.srv.o.Source = lyricRestrictedSource{h.srv.o.Source}
	l, calls := fakeLyricsClient(t, 200, fakeLyrics)
	h.srv.lyrics = l
	h.call("alice", "getLyricsBySongId", "id", "tr-100")
	res := h.call("bob", "getLyricsBySongId", "id", "tr-100")
	if res["status"] != "failed" {
		t.Fatalf("private track exposed: %#v", res)
	}
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, httptest.NewRequest("GET", "/rest/getLyricsBySongId?id=tr-100", nil))
	if !strings.Contains(rec.Body.String(), `status="failed"`) || calls.Load() != 1 {
		t.Fatal("unauthenticated lyrics")
	}
	rec = httptest.NewRecorder()
	if !h.srv.ServeJellyfin(rec, httptest.NewRequest("GET", "/Audio/"+JellyfinGUID(guidTrack, 100)+"/Lyrics", nil), 8, Jellyfin{}) || rec.Code != 404 {
		t.Fatalf("private Jellyfin track: %d", rec.Code)
	}
}
func TestLyricsEmptyAndInvalid(t *testing.T) {
	h := newHarness(t, "")
	l, calls := fakeLyricsClient(t, 404, "")
	h.srv.lyrics = l
	list := h.call("alice", "getLyricsBySongId", "id", "tr-100")["lyricsList"].(map[string]any)["structuredLyrics"].([]any)
	if len(list) != 0 || l.possible(Track{Title: "One More Time", Artist: Artist{Name: "Daft Punk"}, Album: Album{Title: "Discovery"}, Duration: 201}) {
		t.Fatal("missing lyrics advertised")
	}
	for _, id := range []string{"", "al-10", "tr-999"} {
		if h.call("alice", "getLyricsBySongId", "id", id)["status"] != "failed" {
			t.Fatalf("invalid id %q", id)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("invalid IDs called provider")
	}
	for _, body := range []string{"broken JSON", strings.Repeat("x", (1<<20)+1), `{"syncedLyrics":"` + strings.Repeat("[00:01.00]x\\n", 9000) + `"}`} {
		l, _ := fakeLyricsClient(t, 200, body)
		if _, err := l.get(context.Background(), Track{Title: "Fixture", Artist: Artist{Name: "Artist"}}); err == nil {
			t.Fatal("invalid provider payload accepted")
		}
	}
}

func TestLyricsBlankLinesInstrumentalAndNoTiming(t *testing.T) {
	for _, body := range []string{`{"plainLyrics":"First fixture line\n\nLast fixture line"}`, `{"syncedLyrics":"[00:00.00]\n[00:02.00]Fixture"}`, `{"instrumental":true}`} {
		t.Run(body, func(t *testing.T) {
			h := newHarness(t, "")
			h.srv.lyrics, _ = fakeLyricsClient(t, 200, body)
			song := h.call("alice", "getLyricsBySongId", "id", "tr-100")["lyricsList"].(map[string]any)["structuredLyrics"].([]any)[0].(map[string]any)
			for _, entry := range song["line"].([]any) {
				line := entry.(map[string]any)
				if _, ok := line["value"].(string); !ok {
					t.Fatalf("Feishin requires value even on empty lines: %#v", line)
				}
				if song["synced"] == false {
					if _, ok := line["start"]; ok {
						t.Fatal("plain lyrics claim timing")
					}
				}
			}
		})
	}
}
func TestLyricsLookupMetadataAndCancellation(t *testing.T) {
	requests := make(chan url.Values, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Query()
		_, _ = io.WriteString(w, fakeLyrics)
	}))
	defer srv.Close()
	l := newLyricsClient()
	l.http = srv.Client()
	l.base = srv.URL
	track := Track{Title: "Song & fixture", Artist: Artist{Name: "Artist / fixture"}, Album: Album{Title: "Album + fixture"}, Duration: 201}
	if _, err := l.get(context.Background(), track); err != nil {
		t.Fatal(err)
	}
	q := <-requests
	if q.Get("track_name") != track.Title || q.Get("artist_name") != track.Artist.Name || q.Get("album_name") != track.Album.Title || q.Get("duration") != "201" || len(q) != 4 {
		t.Fatalf("metadata: %#v", q)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.get(ctx, track); err != context.Canceled {
		t.Fatalf("cancel: %v", err)
	}
}
