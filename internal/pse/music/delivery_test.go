package music

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestDeliveryIsScopedAndSavedWithListening(t *testing.T) {
	h := newHarness(t, "")
	s, l := h.srv, h.srv.o.Library
	now := time.Now()
	l.now = func() time.Time { return now }
	r := httptest.NewRequest("GET", "/rest/stream?c=player", nil)
	r.Form = r.URL.Query()
	ctx := withMusicRequest(r, 7, "subsonic")
	identity, _ := ctx.Value(musicDeliveryContextKey{}).(string)
	s.rememberDelivery(ctx, 100, Stream{Source: "Indexer", Provider: "TorBox #1", Debrid: "TorBox #1", URL: "https://example.invalid/secret"})
	if got := l.delivery(identity, 100); got.Source != "Indexer" || got.Debrid != "TorBox #1" {
		t.Fatalf("delivery = %+v", got)
	}
	s.nowPlaying = map[string]MusicSession{identity: {ID: identity, Title: "Song", track: 100, expires: s.clock().Add(time.Hour)}}
	sessions := s.NowPlaying()
	if len(sessions) != 1 || sessions[0].SourceIndexer != "Indexer" || sessions[0].Debrid != "TorBox #1" {
		t.Fatalf("now playing: %+v", sessions)
	}
	other := withMusicRequest(r, 8, "subsonic")
	if err := l.recordPlay(other, 8, Track{ID: 100, Title: "Other viewer"}); err != nil {
		t.Fatal(err)
	}
	r2 := r.Clone(r.Context())
	r2.Form = r.URL.Query()
	r2.Form.Set("c", "other-player")
	otherClient := withMusicRequest(r2, 7, "subsonic")
	if err := l.recordPlay(otherClient, 7, Track{ID: 100, Title: "Other client"}); err != nil {
		t.Fatal(err)
	}
	if err := l.recordPlay(ctx, 7, Track{ID: 100, Title: "Actual play"}); err != nil {
		t.Fatal(err)
	}
	page, err := l.History(ctx, now.Add(-time.Hour), now.Add(time.Hour), 0, 0)
	if err != nil || len(page.Plays) != 3 {
		t.Fatalf("history: %+v %v", page, err)
	}
	for _, p := range page.Plays {
		if p.Title == "Actual play" {
			if p.Source != "Indexer" || p.Debrid != "TorBox #1" {
				t.Fatal(p)
			}
		} else if p.Source != "" || p.Debrid != "" {
			t.Fatalf("provenance leaked: %+v", p)
		}
	}
	// A successful fallback replaces the actual stream; a direct source clears debrid.
	s.rememberDelivery(ctx, 100, Stream{Provider: "Audius"})
	if got := l.delivery(identity, 100); got.Source != "Audius" || got.Debrid != "" {
		t.Fatal(got)
	}
	now = now.Add(7 * time.Hour)
	if got := l.delivery(identity, 100); got.Source != "" {
		t.Fatalf("stale delivery: %+v", got)
	}
	// Persisted history remains after the short-lived delivery observation expires.
	page, err = l.History(ctx, now.Add(-24*time.Hour), now, 7, 0)
	if err != nil || len(page.Plays) != 2 || page.Plays[0].Source != "Indexer" {
		t.Fatalf("persisted: %+v %v", page, err)
	}
}
