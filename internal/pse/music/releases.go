package music

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Rangées de la fiche d'un artiste. Singles et EP suivent le type Deezer. Les
// autres suivent MusicBrainz, comme Plex, avec repli sur Deezer et le titre.
const (
	psemReleaseParam = "release"
	releaseRadio     = "radio"
	releasePlaylists = "playlists"

	releaseAlbum       = ""
	releaseShort       = "single"
	releaseLive        = "live"
	releaseCompilation = "compilation"
	releaseRemix       = "remix"
)

var releaseRows = []struct{ kind, hub, title string }{
	{releaseShort, "singles", "Singles et EP"},
	{releaseLive, "live", "Albums live"},
	{releaseCompilation, "compilations", "Compilations"},
	{releaseRemix, "remixes", "Remixes"},
}

var (
	liveTitleRe    = regexp.MustCompile(`(?i)\blive (?:at|in|from|on|au|aux|en)\b|\blive à\s|[(\[]live\b|\blive[)\]]|\bunplugged\b|\ben concert\b|\ben public\b`)
	remixTitleRe   = regexp.MustCompile(`(?i)\bremix(?:es|ed)?\b`)
	compileTitleRe = regexp.MustCompile(`(?i)\bgreatest hits\b|\bbest of\b|\bthe very best\b|\banthology\b|\bles indispensables\b`)
	editionRe      = regexp.MustCompile(`(?i)[(\[][^)\]]*(?:deluxe|edition|édition|remaster|expanded|explicit|version|anniversary|bonus)[^)\]]*[)\]]`)
)

func releaseFromTitle(title string) string {
	switch {
	case liveTitleRe.MatchString(title):
		return releaseLive
	case remixTitleRe.MatchString(title):
		return releaseRemix
	case compileTitleRe.MatchString(title):
		return releaseCompilation
	}
	return releaseAlbum
}

// releaseKey compare les titres sans accents, casse ni ponctuation.
func releaseKey(title string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(title)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type mbRelease struct {
	kind string
	year int
}

type mbReleases map[string][]mbRelease

// kind cherche l'album par son titre exact, puis sans la mention d'édition.
// Entre homonymes, l'année la plus proche l'emporte.
func (m mbReleases) kind(a Album) (string, bool) {
	if len(m) == 0 {
		return "", false
	}
	year := a.Year()
	for _, title := range []string{a.Title, editionRe.ReplaceAllString(a.Title, "")} {
		key := releaseKey(title)
		if key == "" {
			continue
		}
		best, gap, ambiguous := "", -1, false
		for _, r := range m[key] {
			d := 10000
			if year > 0 && r.year > 0 {
				d = max(r.year-year, year-r.year)
			}
			if gap < 0 || d < gap {
				best, gap, ambiguous = r.kind, d, false
			} else if gap == d && best != r.kind {
				ambiguous = true
			}
		}
		if gap >= 0 {
			return best, !ambiguous
		}
	}
	return "", false
}

func classifyRelease(a Album, mb mbReleases) string {
	if a.RecordType == "single" || a.RecordType == "ep" {
		return releaseShort
	}
	if kind, ok := mb.kind(a); ok {
		return kind
	}
	switch a.RecordType {
	case "live", "remix":
		return a.RecordType
	case "compile", "compilation":
		return releaseCompilation
	}
	return releaseFromTitle(a.Title)
}

// releaseGroups range chaque sortie dans une seule rangée, dans l'ordre de la
// source. Sans aucun album ordinaire, tout reste dans la liste principale pour
// ne pas laisser la fiche vide.
func (s *Server) releaseGroups(ctx context.Context, artist int64, albums []Album) map[string][]Album {
	if len(albums) < 2 || ownedID(artist) || s.deezerCatalog() == nil {
		return map[string][]Album{releaseAlbum: albums}
	}
	mb := s.releaseTypesOf(ctx, artist)
	groups := map[string][]Album{}
	for _, a := range albums {
		kind := classifyRelease(a, mb)
		groups[kind] = append(groups[kind], a)
	}
	if len(groups[releaseAlbum]) == 0 {
		return map[string][]Album{releaseAlbum: albums}
	}
	return groups
}

// Les requêtes pour les albums et les rangées arrivent séparément. Elles
// partagent la même décision pendant deux minutes, même si MusicBrainz
// répond après les six secondes accordées au premier affichage.
func (s *Server) releaseTypesOf(ctx context.Context, artist int64) mbReleases {
	c := s.artistMeta
	if c == nil || artist <= 0 || ownedID(artist) || s.deezerCatalog() == nil {
		return nil
	}
	key := "releases:" + strconv.FormatInt(artist, 10)
	now := s.clock()
	types, _ := memoizedContext(ctx, c.releaseViews, key, now, func() (mbReleases, error) {
		wait, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		// Un résultat arrivé tard reste disponible dans le cache de 24 h.
		mb, err := memoizedContext(wait, c.cache, key, now, func() (mbReleases, error) {
			load, stop := context.WithTimeout(context.Background(), 20*time.Second)
			defer stop()
			return c.mbReleaseTypes(load, artist)
		})
		if err != nil {
			s.o.Logger.Debug("types d'albums MusicBrainz indisponibles", "artist", artist, "err", err)
			return nil, nil
		}
		return mb, nil
	})
	return types
}

// En cas de surcharge temporaire, toutes les tentatives repassent par la
// file des genres. Pas de relance si le serveur impose plus d'une seconde.
func (c *artistInfoClient) mbReleasePage(ctx context.Context, path string, into any) error {
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
		err = c.mbGet(ctx, path, into)
		if !errors.Is(err, errArtistBusy) {
			break
		}
	}
	return err
}

// mbReleaseTypes suit le lien MusicBrainz vers la page Deezer de l'artiste. Un
// artiste inconnu donne une table vide, sans erreur.
func (c *artistInfoClient) mbReleaseTypes(ctx context.Context, artist int64) (mbReleases, error) {
	var link struct {
		Relations []struct {
			Artist struct {
				ID string `json:"id"`
			} `json:"artist"`
		} `json:"relations"`
	}
	v := url.Values{"resource": {"https://www.deezer.com/artist/" + strconv.FormatInt(artist, 10)}, "inc": {"artist-rels"}, "fmt": {"json"}}
	if err := c.mbReleasePage(ctx, "/url?"+v.Encode(), &link); err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	out := mbReleases{}
	// Une page Deezer partagée entre plusieurs homonymes ne suffit pas.
	var mbid string
	for _, rel := range link.Relations {
		id := strings.ToLower(rel.Artist.ID)
		if !mbidRe.MatchString(id) {
			continue
		}
		if mbid != "" && mbid != id {
			return out, nil
		}
		mbid = id
	}
	if mbid == "" {
		return out, nil
	}
	offset := 0
	for range 5 {
		var page struct {
			Count  int `json:"release-group-count"`
			Groups []struct {
				Title     string   `json:"title"`
				Primary   string   `json:"primary-type"`
				Secondary []string `json:"secondary-types"`
				Date      string   `json:"first-release-date"`
			} `json:"release-groups"`
		}
		v := url.Values{"artist": {mbid}, "type": {"album"}, "limit": {"100"}, "offset": {strconv.Itoa(offset)},
			"release-group-status": {"website-default"}, "fmt": {"json"}}
		if err := c.mbReleasePage(ctx, "/release-group?"+v.Encode(), &page); err != nil {
			return nil, err
		}
		for _, g := range page.Groups {
			// Un single homonyme ne dit rien de l'album.
			if g.Primary != "Album" {
				continue
			}
			year := 0
			if len(g.Date) >= 4 {
				year, _ = strconv.Atoi(g.Date[:4])
			}
			key := releaseKey(g.Title)
			out[key] = append(out[key], mbRelease{kind: mbReleaseKind(g.Secondary), year: year})
		}
		offset += len(page.Groups)
		if len(page.Groups) == 0 || offset >= page.Count {
			break
		}
	}
	return out, nil
}

func mbReleaseKind(secondary []string) string {
	has := map[string]bool{}
	for _, t := range secondary {
		has[t] = true
	}
	switch {
	case has["Live"]:
		return releaseLive
	case has["Remix"]:
		return releaseRemix
	case has["Compilation"]:
		return releaseCompilation
	}
	return releaseAlbum
}
