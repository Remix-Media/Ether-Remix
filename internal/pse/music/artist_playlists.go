package music

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/frontends/plex/model"
)

// Tous les identifiants locaux, même les plus petits, restent privés.
// Plex dispose d'une plage libre entre maxPlaylistID et psemBase.
const (
	sourcePublic        = "deezer-public"
	publicPlaylistBase  = maxPlaylistID + 1
	maxPublicPlaylistID = 100_000_000_000
)

func (p dzPlaylist) publicPlaylist() (Playlist, bool) {
	if p.ID <= 0 || p.ID >= maxPublicPlaylistID || strings.TrimSpace(p.Title) == "" || (p.Public != nil && !*p.Public) {
		return Playlist{}, false
	}
	pl := Playlist{ID: publicPlaylistBase + p.ID, Source: sourcePublic, Ref: strconv.FormatInt(p.ID, 10), Name: strings.TrimSpace(p.Title)}
	if p.PictureType == "playlist" && len(p.MD5) == 32 && imageRefRe.MatchString(p.MD5) {
		pl.Picture = strings.ToLower(p.MD5)
	}
	return pl, true
}

func (q *psemReq) artistPlaylists(artist int64) []model.Metadata {
	d := q.m.deezerCatalog()
	if d == nil || artist <= 0 || ownedID(artist) {
		return nil
	}
	id := strconv.FormatInt(artist, 10)
	lists, _ := memoizedFor(q.ctx(), q.m.discover, "apl:"+id, q.m.clock(), func() ([]dzPlaylist, error) {
		var r struct{ Data []dzPlaylist }
		err := d.get(q.ctx(), "/artist/"+id+"/playlists", url.Values{"limit": {"20"}}, &r)
		return r.Data[:min(20, len(r.Data))], err
	})
	var items []model.Metadata
	for _, p := range lists {
		if pl, ok := p.publicPlaylist(); ok {
			md := q.playlistMD(pl)
			md.LeafCount = nil // Le catalogue de l'artiste ne fournit pas le nombre de titres.
			items = append(items, md)
		}
	}
	return items
}

// Seul Plex expose les playlists publiques des artistes. Le contenu est lu
// à l'ouverture, sans import ni modification des listes du spectateur.
func (q *psemReq) playlist(id int64) (Playlist, bool) {
	if id <= maxPlaylistID {
		return q.m.playlist(q.ctx(), q.viewer, id)
	}
	d := q.m.deezerCatalog()
	raw := id - publicPlaylistBase
	if d == nil || raw <= 0 || raw >= maxPublicPlaylistID || q.viewer == 0 {
		return Playlist{}, false
	}
	ref := strconv.FormatInt(raw, 10)
	pl, err := memoizedFor(q.ctx(), q.m.discover, "pl:"+ref, q.m.clock(), func() (Playlist, error) {
		base := "/playlist/" + ref
		var p dzPlaylist
		if err := d.get(q.ctx(), base, nil, &p); err != nil {
			return Playlist{}, err
		}
		pl, ok := p.publicPlaylist()
		if !ok || pl.ID != id {
			return Playlist{}, ErrNotFound
		}
		tracks, err := d.publicPlaylistTracks(q.ctx(), base)
		if err != nil {
			return Playlist{}, err
		}
		pl.Tracks = tracks
		return pl, nil
	})
	return pl, err == nil
}

func (d *DeezerSource) publicPlaylistTracks(ctx context.Context, base string) ([]Track, error) {
	const limit = 200
	var tracks []Track
	for index := 0; index < limit; {
		var r struct {
			Data  []dzTrack
			Total int
		}
		if err := d.get(ctx, base+"/tracks", page(limit-index, index), &r); err != nil {
			return nil, err
		}
		n := min(len(r.Data), limit-index)
		tracks = append(tracks, readable(r.Data[:n])...)
		index += n
		if n == 0 || index >= r.Total {
			break
		}
	}
	return tracks, nil
}
