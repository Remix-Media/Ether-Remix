package music

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestArtistPlaylistLimitsAndPrivacy(t *testing.T) {
	var pages atomic.Int32
	dz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/artist/27/playlists":
			var data []dzPlaylist
			for i := range 25 {
				data = append(data, dzPlaylist{ID: int64(i + 1), Title: "Liste"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		case "/playlist/1":
			fmt.Fprint(w, `{"id":1,"title":"Liste","picture_type":"artist","md5_image":"0123456789abcdef0123456789abcdef"}`)
		case "/playlist/1/tracks":
			pages.Add(1)
			v := r.URL.Query()
			start, _ := strconv.Atoi(v.Get("index"))
			if (start != 0 && start != 100) || v.Get("limit") != strconv.Itoa(200-start) {
				t.Errorf("pagination %s", r.URL)
			}
			// Même si la seconde réponse dépasse la limite demandée.
			count := 100
			if start > 0 {
				count = 115
			}
			tracks := make([]dzTrack, count)
			for i := range tracks {
				tracks[i].ID = int64(start + i + 1)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": tracks, "total": 300})
		case "/playlist/2":
			fmt.Fprint(w, `{"id":2,"title":"Privée","public":false}`)
		case "/playlist/3":
			fmt.Fprint(w, `{"id":4,"title":"Autre"}`)
		default:
			t.Errorf("appel Deezer indu %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(dz.Close)
	src := NewDeezerSource(nil, dz.Client())
	src.API = dz.URL
	s := NewServer(Options{Source: src})
	q := &psemReq{m: s, viewer: 7, r: httptest.NewRequest("GET", "/", nil)}
	if items := q.artistPlaylists(ibBase + 1); len(items) != 0 {
		t.Fatal("playlists pour un artiste local")
	}
	lists := q.artistPlaylists(27)
	if len(lists) != 20 {
		t.Fatalf("%d listes", len(lists))
	}
	kind, id, ok := psemParse(lists[0].RatingKey)
	if !ok || kind != psemPlaylist || id != publicPlaylistBase+1 || id <= maxPlaylistID {
		t.Fatalf("clé de playlist %s", lists[0].RatingKey)
	}
	if pl, ok := q.playlist(id); !ok || len(pl.Tracks) != 200 || pl.Tracks[199].ID != 200 || pl.Picture != "" || pages.Load() != 2 {
		t.Fatalf("titres %d, pages %d, image %q", len(pl.Tracks), pages.Load(), pl.Picture)
	}
	if _, ok := s.playlist(t.Context(), 7, id); ok {
		t.Fatal("playlist publique hors de Plex")
	}
	for _, invalid := range []int64{1, maxPlaylistID, publicPlaylistBase, publicPlaylistBase + 2, publicPlaylistBase + 3, publicPlaylistBase + maxPublicPlaylistID} {
		if _, ok := q.playlist(invalid); ok {
			t.Errorf("playlist invalide, privée ou locale %d", invalid)
		}
	}
}
