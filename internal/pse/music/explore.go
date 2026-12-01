package music

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const exploreSize = 24

type exploreItem struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	Cover  string `json:"cover,omitempty"`
	Date   string `json:"date,omitempty"`
}
type explorePage struct {
	Items []exploreItem `json:"items"`
	More  bool          `json:"more"`
	Next  int           `json:"next"`
	Note  string        `json:"note,omitempty"`
}

func exploreAlbum(a dzAlbum) exploreItem {
	return exploreItem{ID: a.ID, Kind: "album", Title: a.Title, Artist: a.Artist.conv().Name, Cover: a.MD5, Date: a.ReleaseDate}
}

// La console consulte les métadonnées publiques, sans charger de discographie
// entière ni résoudre de flux audio. Le cache ne contient aucun état personnel.
func (a *PlaylistAPI) exploreRoutes(mux *http.ServeMux) {
	cache := newMemo(10*time.Minute, 256)
	bounded := func(f http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			f(w, r.WithContext(ctx))
		}
	}
	mux.HandleFunc("GET /explore/options", bounded(func(w http.ResponseWriter, r *http.Request) {
		genres, err := memoizedContext(r.Context(), cache, "genres", time.Now(), func() ([]Genre, error) { return a.Sync.Deezer.Genres(r.Context()) })
		if err != nil {
			exploreError(w, err)
			return
		}
		countries := []map[string]string{}
		for _, c := range chartPlaylists {
			countries = append(countries, map[string]string{"code": c.Code, "name": c.Name})
		}
		apiJSON(w, 200, map[string]any{"genres": genres, "countries": countries})
	}))
	mux.HandleFunc("GET /explore", bounded(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		mode := q.Get("mode")
		if mode == "" {
			mode = "charts"
		}
		offset, err := strconv.Atoi(q.Get("offset"))
		if q.Get("offset") == "" {
			offset = 0
			err = nil
		}
		genre, e := strconv.ParseInt(q.Get("genre"), 10, 64)
		if q.Get("genre") == "" {
			genre = 0
			e = nil
		}
		if err != nil || e != nil || offset < 0 || offset > 984 || offset%exploreSize != 0 || genre < 0 || len(q.Get("q")) > 200 {
			apiJSON(w, 400, map[string]string{"error": "filtres invalides"})
			return
		}
		key := mode + ":" + strconv.FormatInt(genre, 10) + ":" + q.Get("country") + ":" + q.Get("q") + ":" + strconv.Itoa(offset)
		p, err := memoizedContext(r.Context(), cache, key, time.Now(), func() (explorePage, error) {
			return a.explore(r.Context(), mode, genre, q.Get("country"), strings.TrimSpace(q.Get("q")), offset)
		})
		if err != nil {
			exploreError(w, err)
			return
		}
		apiJSON(w, 200, p)
	}))
	mux.HandleFunc("GET /explore/detail", bounded(func(w http.ResponseWriter, r *http.Request) {
		kind := r.URL.Query().Get("kind")
		id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err != nil || id <= 0 || (kind != "album" && kind != "playlist") {
			apiJSON(w, 400, map[string]string{"error": "sélection invalide"})
			return
		}
		p, err := memoizedContext(r.Context(), cache, kind+":"+strconv.FormatInt(id, 10), time.Now(), func() (exploreDetail, error) { return a.exploreDetail(r.Context(), kind, id) })
		if err != nil {
			exploreError(w, err)
			return
		}
		apiJSON(w, 200, p)
	}))
	mux.HandleFunc("POST /explore/save", bounded(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Viewer int64  `json:"viewer"`
			ID     int64  `json:"id"`
			Kind   string `json:"kind"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b) != nil || b.ID <= 0 || (b.Kind != "album" && b.Kind != "playlist") || !a.Known(r.Context(), b.Viewer) {
			apiJSON(w, 400, map[string]string{"error": "sélection ou spectateur invalide"})
			return
		}
		p, err := memoizedContext(r.Context(), cache, b.Kind+":"+strconv.FormatInt(b.ID, 10), time.Now(), func() (exploreDetail, error) { return a.exploreDetail(r.Context(), b.Kind, b.ID) })
		if err != nil {
			exploreError(w, err)
			return
		}
		if len(p.Tracks) == 0 {
			apiJSON(w, 400, map[string]string{"error": "aucun titre disponible"})
			return
		}
		pl, err := a.Sync.Store.CreatePersonal(r.Context(), b.Viewer, p.Name, p.Tracks)
		if err != nil {
			apiJSON(w, 500, map[string]string{"error": "enregistrement impossible"})
			return
		}
		apiJSON(w, 200, map[string]any{"id": pl.ID, "name": pl.Name, "tracks": len(pl.Tracks)})
	}))
}
func exploreError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	if errors.Is(err, errDeezerQuota) {
		status = http.StatusTooManyRequests
		w.Header().Set("Retry-After", "60")
	}
	apiJSON(w, status, map[string]string{"error": err.Error()})
}
func (a *PlaylistAPI) explore(ctx context.Context, mode string, genre int64, country, query string, offset int) (explorePage, error) {
	out := explorePage{Items: []exploreItem{}, Next: offset + exploreSize}
	path := ""
	q := url.Values{"limit": {strconv.Itoa(exploreSize)}, "index": {strconv.Itoa(offset)}}
	switch mode {
	case "charts":
		path = chartPath(genre, "albums")
	case "releases":
		path = "/editorial/" + strconv.FormatInt(genre, 10) + "/releases"
	case "search":
		if query == "" {
			return out, errors.New("saisissez un artiste ou un album")
		}
		path = "/search/album"
		q.Set("q", query)
	case "country":
		for _, c := range chartPlaylists {
			if c.Code == country {
				path = "/playlist/" + strconv.FormatInt(c.ID, 10) + "/tracks"
			}
		}
		if path == "" {
			return out, errors.New("pays inconnu")
		}
		var p struct {
			Data []dzTrack
			Next string
		}
		if err := a.Sync.Deezer.get(ctx, path, q, &p); err != nil {
			return out, err
		}
		seen := map[int64]bool{}
		for _, t := range p.Data {
			if t.Album != nil && t.Album.ID > 0 && !seen[t.Album.ID] {
				al := *t.Album
				if al.Artist == nil {
					al.Artist = t.Artist
				}
				out.Items = append(out.Items, exploreAlbum(al))
				seen[al.ID] = true
			}
		}
		out.More = p.Next != "" && out.Next <= 984
		out.Note = "country"
		return out, nil
	default:
		return out, errors.New("exploration inconnue")
	}
	var p struct {
		Data []dzAlbum
		Next string
	}
	if err := a.Sync.Deezer.get(ctx, path, q, &p); err != nil {
		return out, err
	}
	// Deezer peut ne plus alimenter son flux releases. Présenter explicitement
	// des playlists de nouveautés plutôt que maquiller les tops en sorties récentes.
	if mode == "releases" && len(p.Data) == 0 {
		var lists struct {
			Data []struct {
				ID    int64
				Title string
				MD5   string `json:"md5_image"`
			}
			Next string
		}
		q.Set("q", "nouveautés")
		if genre > 0 {
			gs, err := a.Sync.Deezer.Genres(ctx)
			if err != nil {
				return out, err
			}
			for _, g := range gs {
				if g.ID == genre {
					q.Set("q", "nouveautés "+g.Name)
				}
			}
		}
		if err := a.Sync.Deezer.get(ctx, "/search/playlist", q, &lists); err != nil {
			return out, err
		}
		for _, p := range lists.Data {
			out.Items = append(out.Items, exploreItem{ID: p.ID, Kind: "playlist", Title: p.Title, Cover: p.MD5})
		}
		out.More = lists.Next != "" && out.Next <= 984
		out.Note = "release-playlists"
		return out, nil
	}
	for _, al := range p.Data {
		if al.ID > 0 {
			out.Items = append(out.Items, exploreAlbum(al))
		}
	}
	out.More = p.Next != "" && out.Next <= 984
	return out, nil
}

type exploreDetail struct {
	Name      string  `json:"name"`
	Tracks    []Track `json:"tracks"`
	Truncated bool    `json:"truncated"`
}

func (a *PlaylistAPI) exploreDetail(ctx context.Context, kind string, id int64) (exploreDetail, error) {
	if kind == "album" {
		al, tt, err := a.Sync.Deezer.Album(ctx, id)
		return exploreDetail{Name: al.Artist.Name + " · " + al.Title, Tracks: tt}, err
	}
	var meta dzPlaylist
	base := "/playlist/" + strconv.FormatInt(id, 10)
	if err := a.Sync.Deezer.get(ctx, base, nil, &meta); err != nil {
		return exploreDetail{}, err
	}
	var tracks struct {
		Data []dzTrack
		Next string
	}
	if err := a.Sync.Deezer.get(ctx, base+"/tracks", url.Values{"limit": {"100"}}, &tracks); err != nil {
		return exploreDetail{}, err
	}
	return exploreDetail{Name: meta.Title, Tracks: readable(tracks.Data), Truncated: tracks.Next != "" || meta.NbTracks > len(tracks.Data)}, nil
}
