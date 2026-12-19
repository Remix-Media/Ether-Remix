package animemap

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func pseFixture(t *testing.T, rules string) *index { return buildIndex(nil, pseRecords(t, rules), nil) }
func pseRecords(t *testing.T, rules string) []*rawRecord {
	t.Helper()
	records, err := parseAnimeListsRecords(strings.NewReader(`<anime-list><anime anidbid="10" tmdbtv="20" tvdbid="30" tmdbseason="1" defaulttvdbseason="1"><name>Example</name><mapping-list>` + rules + `</mapping-list></anime></anime-list>`))
	if err != nil {
		t.Fatal(err)
	}
	return records
}
func TestPSEExplicitMappings(t *testing.T) {
	req := core.SearchRequest{Type: core.TypeEpisode, Season: 2, Episode: 1}
	req.IDs.TMDB = 20
	idx := pseFixture(t, `<mapping anidbseason="1" tmdbseason="2" start="13" end="24" offset="-12"/><mapping anidbseason="1" tvdbseason="3" start="13" end="24" offset="-12"/>`)
	id, ep, ok, covered := idx.pseLookup(req, AniDB)
	if id != 10 || ep != 13 || !ok || !covered {
		t.Fatalf("%d %d %v %v", id, ep, ok, covered)
	}
	cour, ok, _ := idx.pseCour(req)
	if !ok || cour.TVDBSeason != 3 || cour.TVDBEpisode != 1 {
		t.Fatalf("%+v %v", cour, ok)
	}
	req.Episode = 13
	if _, _, ok, _ := idx.pseLookup(req, AniDB); ok {
		t.Fatal("outside finite span")
	}
	req.Season = 0
	req.Episode = 1
	if _, _, ok, _ := idx.pseLookup(req, AniDB); ok {
		t.Fatal("invented special")
	}
	req.Season = 3
	req.EpisodeSource = core.MetadataTVDB
	req.IDs.TVDB = 30
	if id, ep, ok, _ := idx.pseLookup(req, AniDB); !ok || id != 10 || ep != 13 {
		t.Fatal("TVDB coordinates not honoured")
	}
}
func TestPSERejectsAmbiguousAndCompoundMappings(t *testing.T) {
	for _, rule := range []string{
		`<mapping anidbseason="1" tmdbseason="1">;1-1;</mapping><mapping anidbseason="1" tmdbseason="1">;2-1+2;</mapping>`,
		`<mapping anidbseason="1" tmdbseason="1">;1-1;</mapping><mapping anidbseason="1" tmdbseason="1">;oops;</mapping>`,
		`<mapping anidbseason="1" tmdbseason="1">;1-1;</mapping><mapping anidbseason="1" tmdbseason="1">;1-0;</mapping>`,
		`<mapping anidbseason="1" tmdbseason="1">;1-1+2;</mapping>`,
		`<mapping anidbseason="1" tmdbseason="1">;1-1;2-1;</mapping>`,
		`<mapping anidbseason="0" tmdbseason="1">;1-1;</mapping>`,
		`<mapping anidbseason="1" tmdbseason="1">;oops;</mapping>`,
		`<mapping anidbseason="1" tmdbseason="1" start="1" end="3" offset="0">;1-0;</mapping>`,
		`<mapping anidbseason="1" tmdbseason="1">;1-1;</mapping><mapping anidbseason="1" tmdbseason="2">;1-1;</mapping>`,
	} {
		t.Run(rule, func(t *testing.T) {
			idx := pseFixture(t, rule)
			req := core.SearchRequest{Type: core.TypeEpisode, Season: 1, Episode: 1}
			req.IDs.TMDB = 20
			if _, _, ok, covered := idx.pseLookup(req, AniDB); ok || !covered {
				t.Fatalf("unsafe mapping ok=%v covered=%v", ok, covered)
			}
		})
	}
}
func TestPSEDisabledAndPersistent(t *testing.T) {
	records := pseRecords(t, `<mapping anidbseason="1" tmdbseason="1">;9-1;</mapping>`)
	enabled := false
	s := New(Options{CacheDir: t.TempDir(), PSEEpisodeMappings: func() bool { return enabled }})
	if err := s.writeDiskCache([feedCount]feedState{primaryFeed: {records: []*rawRecord{{ids: map[string]int64{AniDB: 11}}}, lastSuccess: time.Now()}, xmlFeed: {records: records, lastSuccess: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	req := core.SearchRequest{Type: core.TypeEpisode, Season: 1, Episode: 1}
	req.IDs.TMDB = 20
	_, ep, ok := s.LookupCached(req, AniDB)
	if !ok || ep != 1 {
		t.Fatalf("disabled changed baseline: %d %v", ep, ok)
	}
	enabled = true
	_, ep, ok, err := s.Lookup(context.Background(), req, AniDB)
	if err != nil || !ok || ep != 9 {
		t.Fatalf("persistent %d %v %v", ep, ok, err)
	}
	enabled = false
	_, ep, ok = s.LookupCached(req, AniDB)
	if !ok || ep != 1 {
		t.Fatal("disable did not restore baseline")
	}
}

func TestPSERejectsDifferentTVDBIdentity(t *testing.T) {
	idx := pseFixture(t, `<mapping anidbseason="1" tmdbseason="1">;1-1;</mapping><mapping anidbseason="1" tvdbseason="2">;1-1;</mapping>`)
	req := core.SearchRequest{Type: core.TypeEpisode, Season: 1, Episode: 1}
	req.IDs.TMDB = 20
	req.IDs.TVDB = 999
	if _, ok, _ := idx.pseCour(req); ok {
		t.Fatal("wrong TVDB series")
	}
}
