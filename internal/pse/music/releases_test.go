package music

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestReleaseClassification(t *testing.T) {
	mb := mbReleases{"ete": {{releaseLive, 1997}, {releaseRemix, 2007}}, "bestof": {{releaseAlbum, 2020}}}
	for _, tc := range []struct{ title, year, typ, want string }{
		{"Été", "1997", "album", releaseLive},
		{"ETE (Édition deluxe)", "2008", "compile", releaseRemix},
		{"Été", "", "compile", releaseCompilation},
		{"Été", "2007", "single", releaseShort},
		{"Best Of", "2020", "album", releaseAlbum},
		{"Live à Lyon", "", "ep", releaseShort},
		{"Live à Lyon", "", "", releaseLive},
		{"En concert", "", "", releaseLive},
		{"Les remixes", "", "album", releaseRemix},
		{"Greatest Hits", "", "", releaseCompilation},
		{"Live Forever", "", "album", releaseAlbum},
	} {
		got := classifyRelease(Album{Title: tc.title, ReleaseDate: tc.year, RecordType: tc.typ}, mb)
		if got != tc.want {
			t.Errorf("%+v : classement %q", tc, got)
		}
	}
	s := NewServer(Options{Source: NewDeezerSource(nil, nil)})
	short := []Album{{Title: "A", RecordType: "single"}, {Title: "B", RecordType: "ep"}}
	if groups := s.releaseGroups(t.Context(), 27, short); len(groups) != 1 || len(groups[releaseAlbum]) != 2 {
		t.Fatalf("artiste sans album : %v", groups)
	}
}

func TestReleaseMusicBrainz(t *testing.T) {
	const mbid = "12345678-9abc-4def-8123-456789abcdef"
	var calls atomic.Int32
	mb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/url":
			if q.Get("resource") != "https://www.deezer.com/artist/27" || q.Get("inc") != "artist-rels" || q.Get("fmt") != "json" {
				t.Errorf("lien %s", r.URL)
			}
			if calls.Add(1) == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprintf(w, `{"relations":[{"artist":{"id":%q}}]}`, mbid)
		case "/release-group":
			calls.Add(1)
			if q.Get("artist") != mbid || q.Get("type") != "album" || q.Get("limit") != "100" {
				t.Errorf("groupes %s", r.URL)
			}
			switch q.Get("offset") {
			case "0":
				fmt.Fprint(w, `{"release-group-count":2,"release-groups":[{"title":"Concert","primary-type":"Album","secondary-types":["Live","Compilation"],"first-release-date":"1997-11-02"}]}`)
			case "1":
				fmt.Fprint(w, `{"release-group-count":2,"release-groups":[{"title":"Club","primary-type":"Album","secondary-types":["Remix"]}]}`)
			default:
				t.Errorf("page en trop %s", r.URL)
				http.NotFound(w, r)
			}
		default:
			t.Errorf("requête inattendue %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(mb.Close)
	s := NewServer(Options{Source: &OwnedSource{Remote: NewDeezerSource(nil, nil)}, ArtistLanguage: func() string { return "fr" }})
	s.artistMeta.http, s.artistMeta.mb = mb.Client(), mb.URL
	now := time.Now()
	s.clock = func() time.Time { return now }
	albums := []Album{{Title: "Studio"}, {Title: "Concert"}, {Title: "Club"}, {Title: "Autre", RecordType: "ep"}}
	for _, elapsed := range []time.Duration{0, time.Minute, 23 * time.Hour} {
		now = now.Add(elapsed)
		groups := s.releaseGroups(t.Context(), 27, albums)
		for _, kind := range []string{releaseAlbum, releaseShort, releaseLive, releaseRemix} {
			if len(groups[kind]) != 1 {
				t.Fatalf("classement %q à %v : %v", kind, elapsed, groups)
			}
		}
	}
	if calls.Load() != 4 {
		t.Fatalf("cache MusicBrainz : %d requêtes", calls.Load())
	}
}

func TestReleaseFallbackAndOwnedArtists(t *testing.T) {
	var calls atomic.Int32
	mb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(mb.Close)
	s := NewServer(Options{Source: NewDeezerSource(nil, nil), ArtistLanguage: func() string { return "fr" }})
	s.artistMeta.http, s.artistMeta.mb = mb.Client(), mb.URL
	albums := []Album{{Title: "Studio"}, {Title: "Live in Tokyo"}}
	if g := s.releaseGroups(t.Context(), ibBase+1, albums); len(g[releaseAlbum]) != 2 || calls.Load() != 0 {
		t.Fatal("artiste personnel envoyé à MusicBrainz")
	}
	for range 2 {
		if g := s.releaseGroups(t.Context(), 27, albums); len(g[releaseLive]) != 1 {
			t.Fatalf("classement de repli : %v", g)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("nouvel appel prématuré après erreur : %d", calls.Load())
	}
}
