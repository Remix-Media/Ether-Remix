package music

import (
	"strconv"

	"github.com/braedonsaunders/ether/internal/frontends/plex/model"
)

// Découverte côté Plex : rangées « Découvertes » et tops par pays sur
// l'accueil Musique, navigation « Par style », artistes similaires et
// radio sur la page d'un artiste.

// playlistHubs met en rangées les playlists système du spectateur.
func (q *psemReq) playlistHubs() []model.Hub {
	var hubs []model.Hub
	for _, pl := range q.m.playlistsOf(q.ctx(), q.viewer) {
		if pl.Source != SourceDiscover && pl.Source != SourceCharts {
			continue
		}
		items := make([]model.Metadata, 0, min(len(pl.Tracks), 30))
		for _, t := range pl.Tracks {
			if len(items) == 30 {
				break
			}
			items = append(items, q.trackMD(t))
		}
		if len(items) > 0 {
			hubs = append(hubs, psemHub("pl."+pl.Ref, pl.Name, "track", items))
		}
	}
	return hubs
}

// genres liste les styles (/library/sections/5053/genre).
func (q *psemReq) genres() {
	mc := psemContainer()
	mc.LibrarySectionID = model.Ptr(pseMusicSection)
	mc.Title1 = pseMusicTitle
	mc.Title2 = "Par style"
	sec := "/library/sections/" + strconv.Itoa(pseMusicSection)
	for _, g := range q.m.Genres(q.ctx()) {
		id := strconv.FormatInt(g.ID, 10)
		mc.Directory = append(mc.Directory, model.Directory{Key: id, ID: id, Title: g.Name, Type: "genre",
			FastKey: sec + "/all?type=9&genre=" + id})
	}
	mc.Size = len(mc.Directory)
	q.p.Write(q.w, q.r, mc)
}

// genreItems sert all?genre=ID : albums (par défaut), artistes (type=8)
// ou titres (type=10) du moment pour ce style.
func (q *psemReq) genreItems(raw, typ string) {
	g, ok := q.m.GenreByName(q.ctx(), raw)
	if !ok {
		q.empty()
		return
	}
	if typ == "" {
		typ = "9"
	}
	ar, al, tr := q.m.GenreCharts(q.ctx(), g.ID)
	var out []model.Metadata
	switch typ {
	case "8":
		for _, a := range ar {
			out = append(out, q.artistMD(a))
		}
	case "10":
		for _, t := range tr {
			out = append(out, q.trackMD(t))
		}
	default:
		for _, a := range al {
			out = append(out, q.albumMD(a))
		}
	}
	q.p.Write(q.w, q.r, q.container(out, g.Name))
}

// relatedHubs sert /hubs/metadata/{artiste}[/related] : artistes proches
// et radio de l'artiste.
func (q *psemReq) relatedHubs(key string) bool {
	kind, id, ok := psemParse(key)
	if !ok {
		return false
	}
	mc := psemContainer()
	mc.LibrarySectionID = model.Ptr(pseMusicSection)
	mc.LibrarySectionTitle = pseMusicTitle
	mc.LibrarySectionUUID = pseMusicUUID
	mc.Hub = q.relatedHubList(kind, id)
	mc.Size = len(mc.Hub)
	q.p.Write(q.w, q.r, mc)
	return true
}

// relatedArtist renvoie l'artiste d'un artiste, d'un album ou d'un titre.
func (q *psemReq) relatedArtist(kind int, id int64) int64 {
	switch kind {
	case psemArtist:
		return id
	case psemAlbum:
		if a, _, err := q.m.o.Source.Album(q.ctx(), id); err == nil {
			return a.Artist.ID
		}
	case psemTrack:
		if t, err := q.m.o.Source.Track(q.ctx(), id); err == nil {
			return t.Artist.ID
		}
	}
	return 0
}

// Chaque rangée doit avoir une adresse propre à l'artiste que Plexamp peut
// recharger. Plex Web utilise aussi cette clé en passant d'une fiche à l'autre.
func (q *psemReq) relatedHubList(kind int, id int64) []model.Hub {
	artist := q.relatedArtist(kind, id)
	if artist <= 0 {
		return nil
	}
	var hubs []model.Hub
	base := "/library/metadata/" + psemKey(psemArtist, artist) + "/"
	add := func(name, title, typ, release string, items []model.Metadata) {
		if len(items) == 0 {
			return
		}
		hub := psemHub(name, title, typ, items)
		hub.Key = base + "children?" + psemReleaseParam + "=" + release
		if name == "similar" {
			hub.Key = base + "similar"
		}
		hub.HubKey = hub.Key
		hub.More = len(items) > hub.Size
		hub.TotalSize = model.Ptr(len(items))
		hubs = append(hubs, hub)
	}
	if kind == psemArtist {
		_, groups := q.artistReleases(artist)
		for _, row := range releaseRows {
			add(row.hub, row.title, "album", row.kind, q.albumItems(groups[row.kind]))
		}
		add("playlists", "Playlists", "playlist", releasePlaylists, q.artistPlaylists(artist))
	}
	add("similar", "Artistes similaires", "artist", "", q.similarItems(artist))
	add("radio", "Dans le même esprit", "track", releaseRadio, q.radioItems(artist))
	return hubs
}

func (q *psemReq) artistReleases(id int64) (Artist, map[string][]Album) {
	a, albums, err := q.m.ArtistAlbums(q.ctx(), id)
	if err != nil {
		return Artist{}, nil
	}
	return a, q.m.releaseGroups(q.ctx(), id, albums)
}

func (q *psemReq) artistChildren(id int64, release string) *model.MediaContainer {
	var out []model.Metadata
	var a Artist
	switch release {
	case releasePlaylists:
		out = q.artistPlaylists(id)
	case releaseRadio:
		out = q.radioItems(id)
	default:
		artist, groups := q.artistReleases(id)
		a = artist
		out = q.albumItems(groups[release])
	}
	mc := q.container(out, a.Name)
	mc.ParentTitle = a.Name
	mc.ParentRatingKey = psemKey(psemArtist, id)
	return mc
}

func (q *psemReq) albumItems(albums []Album) []model.Metadata {
	items := make([]model.Metadata, 0, len(albums))
	for _, al := range albums {
		items = append(items, q.albumMD(al))
	}
	return items
}

func (q *psemReq) radioItems(artist int64) []model.Metadata {
	var out []model.Metadata
	for _, t := range q.m.Radio(q.ctx(), artist, 30) {
		out = append(out, q.trackMD(t))
	}
	return out
}

// similarArtists sert /library/metadata/{artiste}/similar.
func (q *psemReq) similarArtists(kind int, id int64) {
	items := q.similarItems(q.relatedArtist(kind, id))
	q.p.Write(q.w, q.r, q.container(items, ""))
}

func (q *psemReq) similarItems(artist int64) []model.Metadata {
	var out []model.Metadata
	for _, a := range q.m.Similar(q.ctx(), artist, 20) {
		out = append(out, q.artistMD(a))
	}
	return out
}

func (q *psemReq) popularTracks(id int64, limit int) []model.Metadata {
	tracks := q.m.TopTracks(q.ctx(), id, limit)
	out := make([]model.Metadata, 0, len(tracks))
	for _, track := range tracks {
		out = append(out, q.trackMD(track))
	}
	return out
}
