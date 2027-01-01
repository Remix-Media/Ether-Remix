package music

// Fiche artiste enrichie pour les frontaux (Plex) : biographie, genres, pays
// et image de fond.
//
//   - Biographie : page artiste Deezer (API web, session ARL d'OpenDeezer),
//     sinon résumé Wikipédia dans la langue du catalogue (puis anglais).
//   - Wikidata relie l'identifiant artiste Deezer (P2722) à Wikipédia, à
//     MusicBrainz (P434) et au pays (P495, sinon P27).
//   - Genres : MusicBrainz (les plus votés).
//   - Image de fond : image principale de l'article Wikipédia.
//
// Tout est facultatif : une source muette laisse simplement le champ vide.
// Les fiches sont gardées en mémoire 24 h.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/braedonsaunders/ether/internal/egress"
	"golang.org/x/net/publicsuffix"
)

// artistInfo complète la fiche d'un artiste.
type artistInfo struct {
	Bio     string
	Genres  []string
	Country string
	Art     string // URL https de l'image de fond (Wikimedia), vide sinon
}

const artistInfoUA = "Ether-Remix/1.0 (+https://github.com/Remix-Media/Ether-Remix)"

type artistInfoClient struct {
	http         *http.Client
	wikidataAPI  string // https://www.wikidata.org/w/api.php
	wikipedia    string // https://%s.wikipedia.org (langue)
	mb           string // https://musicbrainz.org/ws/2
	deezerGW     string // https://www.deezer.com/ajax/gw-light.php
	arl          string
	lang         func() string
	cache        *memo
	releaseViews *memo

	dzMu    sync.Mutex
	dzHTTP  *http.Client
	dzToken string
	dzAt    time.Time
}

func newArtistInfoClient(arl string, lang func() string) *artistInfoClient {
	httpClient := egress.Client(egress.CapMetadata, 4*time.Second)
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		origin := via[0].URL
		if len(via) <= 3 && strings.HasSuffix(origin.Host, ".wikipedia.org") &&
			req.URL.Scheme == "https" && req.URL.Host == origin.Host && req.URL.User == nil {
			return nil
		}
		return http.ErrUseLastResponse
	}
	return &artistInfoClient{
		http:         httpClient,
		wikidataAPI:  "https://www.wikidata.org/w/api.php",
		wikipedia:    "https://%s.wikipedia.org",
		mb:           "https://musicbrainz.org/ws/2",
		deezerGW:     "https://www.deezer.com/ajax/gw-light.php",
		arl:          strings.TrimSpace(arl),
		lang:         lang,
		cache:        newMemo(24*time.Hour, 2000),
		releaseViews: newMemo(2*time.Minute, 2000),
	}
}

// plexArtistInfo renvoie la fiche enrichie (vide si rien n'est trouvé).
func (s *Server) plexArtistInfo(ctx context.Context, id int64) artistInfo {
	if s.artistMeta == nil || id <= 0 || ownedID(id) {
		return artistInfo{}
	}
	c := s.artistMeta
	lang := c.language()
	key := fmt.Sprintf("%d|%s", id, lang)
	info, err := memoizedContext(ctx, c.cache, key, s.clock(), func() (artistInfo, error) {
		// Le chargement continue si le client abandonne : le résultat
		// servira à l'affichage suivant.
		lctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return c.load(lctx, id, lang)
	})
	if err != nil {
		s.o.Logger.Debug("fiche artiste incomplète", "artist", id, "err", err)
	}
	return info
}

func (c *artistInfoClient) language() string {
	l := ""
	if c.lang != nil {
		l = c.lang()
	}
	l = strings.ToLower(strings.TrimSpace(l))
	if i := strings.IndexAny(l, "-_"); i > 0 {
		l = l[:i]
	}
	if len(l) < 2 || len(l) > 3 || strings.Trim(l, "abcdefghijklmnopqrstuvwxyz") != "" {
		return "en"
	}
	return l
}

// load assemble la fiche. Une erreur n'est renvoyée (et la fiche non gardée)
// que si une source a échoué sans qu'aucune n'ait rien donné.
func (c *artistInfoClient) load(ctx context.Context, id int64, lang string) (artistInfo, error) {
	var info artistInfo
	var errs []error

	bio, err := c.deezerBio(ctx, id, lang)
	if err != nil {
		errs = append(errs, err)
	}
	info.Bio = bio

	wd, err := c.wikidata(ctx, id, lang)
	if err != nil {
		errs = append(errs, err)
	}
	for _, wiki := range []string{lang, "en"} {
		if title := wd.titles[wiki]; title != "" {
			extract, img, err := c.wikiSummary(ctx, wiki, title)
			if err != nil && !errors.Is(err, ErrNotFound) {
				errs = append(errs, err)
			}
			if info.Bio == "" {
				info.Bio = extract
			}
			if info.Art == "" {
				info.Art = img
			}
		}
		if wiki == "en" || (info.Bio != "" && info.Art != "") {
			break
		}
	}
	info.Country = wd.country
	if wd.mbid != "" {
		g, err := c.mbGenres(ctx, wd.mbid)
		if err != nil {
			errs = append(errs, err)
		}
		info.Genres = g
	}
	if info.Bio == "" && len(info.Genres) == 0 && info.Country == "" && info.Art == "" && len(errs) > 0 {
		return info, errors.Join(errs...)
	}
	return info, nil
}

var errArtistBusy = errors.New("music: service de métadonnées occupé (503)")

func (c *artistInfoClient) getJSON(ctx context.Context, u string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", artistInfoUA)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode == http.StatusServiceUnavailable {
		switch res.Header.Get("Retry-After") {
		case "", "0", "1":
			return errArtistBusy
		}
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("music: %s a répondu %d", req.URL.Host, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(into)
}

// --- Deezer (page artiste, API web) ---

var (
	bioBreakRe = regexp.MustCompile(`(?i)<br\s*/?>`)
	bioTagRe   = regexp.MustCompile(`<[^>]*>`)
	bioBlankRe = regexp.MustCompile(`\n{3,}`)
)

func cleanBio(s string) string {
	s = html.UnescapeString(s)
	s = bioBreakRe.ReplaceAllString(s, "\n")
	s = bioTagRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r", "")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	s = bioBlankRe.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
	return strings.TrimSpace(s)
}

// dzSession renvoie un client à cookies et le jeton d'API de la session ARL.
func (c *artistInfoClient) dzSession(ctx context.Context, refresh bool) (*http.Client, string, error) {
	if c.arl == "" {
		return nil, "", nil
	}
	c.dzMu.Lock()
	defer c.dzMu.Unlock()
	if !refresh && c.dzHTTP != nil && time.Since(c.dzAt) < time.Hour {
		return c.dzHTTP, c.dzToken, nil
	}
	jar, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	gw, err := url.Parse(c.deezerGW)
	if err != nil {
		return nil, "", err
	}
	jar.SetCookies(&url.URL{Scheme: gw.Scheme, Host: gw.Host, Path: "/"}, []*http.Cookie{{Name: "arl", Value: c.arl, Path: "/"}})
	hc := *c.http
	hc.Jar = jar
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var r struct {
		Results struct {
			CheckForm string `json:"checkForm"`
			User      struct {
				ID json.Number `json:"USER_ID"`
			} `json:"USER"`
		} `json:"results"`
	}
	if err := c.gwCall(ctx, &hc, "deezer.getUserData", "", nil, &r); err != nil {
		return nil, "", err
	}
	if r.Results.CheckForm == "" || r.Results.User.ID.String() == "0" {
		return nil, "", errors.New("music: session Deezer (ARL) refusée pour la fiche artiste")
	}
	c.dzHTTP, c.dzToken, c.dzAt = &hc, r.Results.CheckForm, time.Now()
	return c.dzHTTP, c.dzToken, nil
}

func (c *artistInfoClient) gwCall(ctx context.Context, hc *http.Client, method, token string, body any, into any) error {
	q := url.Values{"method": {method}, "input": {"3"}, "api_version": {"1.0"}, "api_token": {token}}
	var rd io.Reader = strings.NewReader("{}")
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.deezerGW+"?"+q.Encode(), rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", artistInfoUA)
	res, err := hc.Do(req)
	if err != nil {
		return errors.New("music: Deezer injoignable pour la fiche artiste")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("music: Deezer (page artiste) a répondu %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(into)
}

type dzGWError struct {
	Error json.RawMessage `json:"error"`
}

func (e dzGWError) failed() (bool, bool) {
	s := strings.TrimSpace(string(e.Error))
	if s == "" || s == "[]" || s == "{}" || s == "null" {
		return false, false
	}
	return true, strings.Contains(s, "VALID_TOKEN_REQUIRED") || strings.Contains(s, "NEED_USER_AUTH_REQUIRED")
}

func (c *artistInfoClient) deezerBio(ctx context.Context, id int64, lang string) (string, error) {
	for attempt := 0; attempt < 2; attempt++ {
		hc, token, err := c.dzSession(ctx, attempt > 0)
		if err != nil || hc == nil {
			return "", err
		}
		var r struct {
			dzGWError
			Results struct {
				Bio *struct {
					Bio    string `json:"BIO"`
					Resume string `json:"RESUME"`
				} `json:"BIO"`
			} `json:"results"`
		}
		body := map[string]any{"art_id": fmt.Sprint(id), "lang": lang, "tab": 0}
		if err := c.gwCall(ctx, hc, "deezer.pageArtist", token, body, &r); err != nil {
			return "", err
		}
		if failed, retry := r.failed(); failed {
			if retry && attempt == 0 {
				continue
			}
			return "", nil // artiste inconnu ou page sans bio
		}
		if r.Results.Bio == nil {
			return "", nil
		}
		if b := cleanBio(r.Results.Bio.Bio); b != "" {
			return b, nil
		}
		return cleanBio(r.Results.Bio.Resume), nil
	}
	return "", nil
}

// --- Wikidata, Wikipédia ---

type wikidataHit struct {
	titles  map[string]string
	mbid    string
	country string
}

var (
	mbidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	qidRe  = regexp.MustCompile(`^Q[0-9]+$`)
	// wikiThumbRe : taille d'une vignette Wikimedia (…/3840px-Nom.jpg).
	wikiThumbRe = regexp.MustCompile(`/[0-9]+px-`)
)

func (c *artistInfoClient) wikidata(ctx context.Context, id int64, lang string) (wikidataHit, error) {
	var hit wikidataHit
	var s struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	q := url.Values{"action": {"query"}, "list": {"search"}, "format": {"json"}, "srlimit": {"1"},
		"srsearch": {fmt.Sprintf("haswbstatement:P2722=%d", id)}}
	if err := c.getJSON(ctx, c.wikidataAPI+"?"+q.Encode(), &s); err != nil {
		return hit, err
	}
	if len(s.Query.Search) == 0 || !qidRe.MatchString(s.Query.Search[0].Title) {
		return hit, nil
	}
	qid := s.Query.Search[0].Title
	type claim struct {
		Mainsnak struct {
			Datavalue struct {
				Value json.RawMessage `json:"value"`
			} `json:"datavalue"`
		} `json:"mainsnak"`
		Rank string `json:"rank"`
	}
	var e struct {
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Title string `json:"title"`
			} `json:"sitelinks"`
			Claims map[string][]claim `json:"claims"`
		} `json:"entities"`
	}
	sites := lang + "wiki"
	if lang != "en" {
		sites += "|enwiki"
	}
	q = url.Values{"action": {"wbgetentities"}, "format": {"json"}, "ids": {qid}, "props": {"sitelinks|claims"}, "sitefilter": {sites}}
	if err := c.getJSON(ctx, c.wikidataAPI+"?"+q.Encode(), &e); err != nil {
		return hit, err
	}
	ent, ok := e.Entities[qid]
	if !ok {
		return hit, nil
	}
	hit.titles = map[string]string{lang: ent.Sitelinks[lang+"wiki"].Title, "en": ent.Sitelinks["enwiki"].Title}
	str := func(prop string) string {
		for _, cl := range ent.Claims[prop] {
			if cl.Rank == "deprecated" {
				continue
			}
			var v string
			if json.Unmarshal(cl.Mainsnak.Datavalue.Value, &v) == nil && v != "" {
				return v
			}
		}
		return ""
	}
	item := func(prop string) string {
		for _, cl := range ent.Claims[prop] {
			if cl.Rank == "deprecated" {
				continue
			}
			var v struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(cl.Mainsnak.Datavalue.Value, &v) == nil && qidRe.MatchString(v.ID) {
				return v.ID
			}
		}
		return ""
	}
	if m := strings.ToLower(str("P434")); mbidRe.MatchString(m) {
		hit.mbid = m
	}
	country := item("P495")
	if country == "" {
		country = item("P27")
	}
	if country != "" {
		hit.country = c.wikidataLabel(ctx, country, lang)
	}
	return hit, nil
}

func (c *artistInfoClient) wikidataLabel(ctx context.Context, qid, lang string) string {
	var e struct {
		Entities map[string]struct {
			Labels map[string]struct {
				Value string `json:"value"`
			} `json:"labels"`
		} `json:"entities"`
	}
	q := url.Values{"action": {"wbgetentities"}, "format": {"json"}, "ids": {qid}, "props": {"labels"}, "languages": {lang + "|en"}}
	if c.getJSON(ctx, c.wikidataAPI+"?"+q.Encode(), &e) != nil {
		return ""
	}
	ent := e.Entities[qid]
	for _, l := range []string{lang, "en"} {
		if v := ent.Labels[l].Value; v != "" {
			return v
		}
	}
	return ""
}

func (c *artistInfoClient) wikiSummary(ctx context.Context, wiki, title string) (string, string, error) {
	var r struct {
		Type      string `json:"type"`
		Extract   string `json:"extract"`
		Thumbnail struct {
			Source string `json:"source"`
		} `json:"thumbnail"`
		OriginalImage struct {
			Source string `json:"source"`
			Width  int    `json:"width"`
		} `json:"originalimage"`
	}
	u := fmt.Sprintf(c.wikipedia, wiki) + "/api/rest_v1/page/summary/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
	if err := c.getJSON(ctx, u, &r); err != nil {
		return "", "", err
	}
	if r.Type == "disambiguation" {
		return "", "", nil
	}
	img := r.OriginalImage.Source
	if !wikimediaImage(img) {
		img = r.Thumbnail.Source
	} else if r.OriginalImage.Width > 1920 && wikimediaImage(r.Thumbnail.Source) {
		img = wikiThumbRe.ReplaceAllLiteralString(r.Thumbnail.Source, "/1920px-")
	}
	img = wikiThumbRe.ReplaceAllStringFunc(img, func(m string) string {
		// Les très grandes vignettes (3840 px…) sont ramenées à 1920 px.
		if n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(m, "/"), "px-")); n > 1920 {
			return "/1920px-"
		}
		return m
	})
	if !wikimediaImage(img) {
		img = ""
	}
	return strings.TrimSpace(r.Extract), img, nil
}

func wikimediaImage(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Host != "upload.wikimedia.org" && u.Host != "thumb.wikimedia.org") {
		return false
	}
	p := strings.ToLower(u.Path)
	return strings.HasSuffix(p, ".jpg") || strings.HasSuffix(p, ".jpeg") || strings.HasSuffix(p, ".png") || strings.HasSuffix(p, ".webp")
}

// --- MusicBrainz ---

// La cadence est partagée entre les serveurs recréés lors d'un changement de réglages.
var musicBrainzRequests = struct {
	gate chan struct{}
	last time.Time
}{gate: make(chan struct{}, 1)}

// Fiches et discographies partagent la même limite d'une requête par seconde.
func (c *artistInfoClient) mbGet(ctx context.Context, path string, into any) error {
	select {
	case musicBrainzRequests.gate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-musicBrainzRequests.gate }()
	if wait := time.Second - time.Since(musicBrainzRequests.last); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	musicBrainzRequests.last = time.Now()
	return c.getJSON(ctx, c.mb+path, into)
}

func (c *artistInfoClient) mbGenres(ctx context.Context, mbid string) ([]string, error) {
	var r struct {
		Genres []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"genres"`
	}
	if err := c.mbGet(ctx, "/artist/"+mbid+"?inc=genres&fmt=json", &r); err != nil {
		return nil, err
	}
	sort.SliceStable(r.Genres, func(i, j int) bool { return r.Genres[i].Count > r.Genres[j].Count })
	var out []string
	for _, g := range r.Genres {
		if g.Count <= 0 || g.Name == "" {
			continue
		}
		first, width := utf8.DecodeRuneInString(g.Name)
		out = append(out, string(unicode.ToUpper(first))+g.Name[width:])
		if len(out) == 4 {
			break
		}
	}
	return out, nil
}

// relayArtistArt sert l'image de fond de la fiche (Wikimedia seulement).
func (s *Server) relayArtistArt(w http.ResponseWriter, r *http.Request, id int64) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	info := s.plexArtistInfo(r.Context(), id)
	if !wikimediaImage(info.Art) {
		return false
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, info.Art, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", artistInfoUA)
	res, err := s.artistMeta.http.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	const maxArtworkBytes = 32 << 20
	if res.ContentLength > maxArtworkBytes {
		return false
	}
	ct, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	switch ct {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return false
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if res.ContentLength >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, io.LimitReader(res.Body, maxArtworkBytes))
	}
	return true
}
