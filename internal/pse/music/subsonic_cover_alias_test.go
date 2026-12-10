package music

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
)

func TestSubsonicArtistCoverAlias(t *testing.T) {
	h := newHarness(t, "")
	params := url.Values{"u": {"alice"}, "p": {"secret"}, "size": {"300"}}
	var portrait string
	for _, id := range []string{"p-" + pictureUUID, "ar-1"} {
		params.Set("id", id)
		rec := h.raw("getCoverArt", params, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("%s: %d %s", id, rec.Code, rec.Body.String())
		}
		if portrait == "" {
			portrait = rec.Body.String()
		}
		if rec.Body.String() != portrait || portrait != "JPEG/images/11111111/2222/3333/4444/555555555555/320x320.jpg" {
			t.Fatalf("different portrait for %s: %s", id, rec.Body.String())
		}
	}
	// The public metadata retains the coverArt ID used by other clients.
	r := h.call("alice", "getArtist", "id", "ar-1")
	a := r["artist"].(map[string]any)
	if a["id"] != "ar-1" || a["coverArt"] != "p-"+pictureUUID || a["artistImageUrl"] == "" {
		t.Fatal(a)
	}
	for _, id := range []string{"ar-0", "ar--1", "ar-invalid", "ar-1/../2", "ar-999", "al-10", "p-../../etc"} {
		params.Set("id", id)
		if rec := h.raw("getCoverArt", params, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", id, rec.Code)
		}
	}
	params.Set("id", "ar-1")
	params.Set("p", "wrong")
	before := len(*h.calls)
	rec := h.raw("getCoverArt", params, nil)
	if rec.Body.String() == portrait || len(*h.calls) != before {
		t.Fatal("unauthenticated portrait lookup")
	}
}

func TestSubsonicArtistCoverAliasRespectsAccessAndRevocation(t *testing.T) {
	h := newHarness(t, "")
	db := h.srv.o.Library.db
	ctx := withMusicViewer(t.Context(), 7)
	if err := mediaaccess.Create(ctx, db, "ibroadcast:7", 7); err != nil {
		t.Fatal(err)
	}
	artist := Artist{ID: localmedia.AudioBase + 124, Name: "Private artist", Picture: pictureUUID}
	track := Track{ID: localmedia.AudioBase + 123, Title: "Private track", Artist: artist,
		Album: Album{ID: localmedia.AudioBase + 125, Title: "Private album", Artist: artist}}
	if err := ReplaceOwned(ctx, db, "ibroadcast:7", []Track{track}); err != nil {
		t.Fatal(err)
	}
	h.srv.o.Source = &OwnedSource{DB: db, Remote: h.srv.o.Source}
	params := url.Values{"u": {"bob"}, "p": {"s3cret"}, "id": {artistID(artist.ID)}}
	check := func(want int) {
		t.Helper()
		before := len(*h.calls)
		rec := h.raw("getCoverArt", params, nil)
		if rec.Code != want {
			t.Fatalf("want %d: %d %s", want, rec.Code, rec.Body.String())
		}
		if want == http.StatusNotFound && len(*h.calls) != before {
			t.Fatal("forbidden image fetched")
		}
	}
	check(http.StatusNotFound)
	if err := mediaaccess.Update(ctx, db, "ibroadcast:7", 7, mediaaccess.Policy{Viewers: []int64{8}}); err != nil {
		t.Fatal(err)
	}
	check(http.StatusOK)
	if err := mediaaccess.Update(ctx, db, "ibroadcast:7", 7, mediaaccess.Policy{}); err != nil {
		t.Fatal(err)
	}
	check(http.StatusNotFound)
	// A known artist without a portrait must not produce a made-up image URL.
	track.Artist.Picture = ""
	track.Album.Artist.Picture = ""
	if err := ReplaceOwned(ctx, db, "ibroadcast:7", []Track{track}); err != nil {
		t.Fatal(err)
	}
	params.Set("u", "alice")
	params.Set("p", "secret")
	check(http.StatusNotFound)
}
