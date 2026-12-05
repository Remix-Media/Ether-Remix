package subtitles

// Addic7ed deliberately uses an existing browser session: its interactive
// login has a CAPTCHA. Only account pages and the requested season are read;
// nothing is downloaded while searching. Cookies never enter candidate URLs.
import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/retryafter"
	"golang.org/x/text/unicode/norm"
)

const addic7edBaseURL = "https://www.addic7ed.com"

var (
	addicShowPath     = regexp.MustCompile(`^/?show/([1-9][0-9]*)$`)
	addicDownloadPath = regexp.MustCompile(`^/(?:updated|original)/[0-9]+/[0-9]+/[0-9]+$`)
	addicDigits       = regexp.MustCompile(`^[1-9][0-9]*$`)
	errAddicSession   = errors.New("Addic7ed: session expired or rejected; sign in in your browser and replace the session cookie")
	errAddicQuota     = errors.New("Addic7ed: download limit reached; try again after the account quota resets")
)

type addicShow struct{ name, id string }
type addicSeason struct {
	candidates []Candidate
	expires    time.Time
}
type addic7edState struct {
	shows                                  []addicShow
	showsUntil, sessionUntil, blockedUntil time.Time
	nextRequest                            time.Time
	seasons                                map[string]addicSeason
}

func (s *Service) addic7edEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addic7ed.Enabled && strings.TrimSpace(s.addic7ed.Cookie) != "" && s.dir != ""
}
func (s *Service) UpdateAddic7ed(cfg config.Addic7ed) {
	s.addicMu.Lock()
	defer s.addicMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg != s.addic7ed {
		s.addicState = addic7edState{}
		clear(s.negative)
	}
	s.addic7ed = cfg
}

func addicCookie(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 16384 || strings.ContainsAny(raw, "\r\n") {
		return "", errors.New("Addic7ed: enter the Cookie request header from your signed-in browser")
	}
	req := &http.Request{Header: http.Header{"Cookie": {raw}}}
	cookies := req.Cookies()
	if len(cookies) == 0 {
		return "", errors.New("Addic7ed: invalid session cookie")
	}
	// Re-serialize valid cookies so attributes or malformed input cannot become headers.
	var parts []string
	for _, c := range cookies {
		parts = append(parts, c.String())
	}
	return strings.Join(parts, "; "), nil
}

// Called under addicMu. Use the existing transport (including configured proxy)
// but isolate its jar and prohibit sending account credentials to another origin.
func (s *Service) addicFetch(ctx context.Context, path, referer string) ([]byte, error) {
	if s.now().Before(s.addicState.blockedUntil) {
		return nil, errAddicQuota
	}
	s.mu.Lock()
	raw := s.addic7ed.Cookie
	s.mu.Unlock()
	cookie, err := addicCookie(raw)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return nil, errors.New("Addic7ed: invalid path")
	}
	if wait := s.addicState.nextRequest.Sub(s.now()); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	s.addicState.nextRequest = s.now().Add(time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.addicBase+path, nil)
	if err != nil {
		return nil, errors.New("Addic7ed: invalid request")
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Remix-Media/1.0 (Addic7ed subtitle integration)")
	req.Header.Set("Accept", "text/html,application/x-subrip,text/plain;q=0.9")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Referer", s.addicBase+referer)
	hc := *s.http
	hc.Jar = nil
	if hc.Timeout == 0 || hc.Timeout > 15*time.Second {
		hc.Timeout = 15 * time.Second
	}
	hc.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || r.URL.Scheme != req.URL.Scheme || r.URL.Host != req.URL.Host {
			return errors.New("Addic7ed: redirect rejected")
		}
		return nil
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, errors.New("Addic7ed: connection failed")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		s.addicState.sessionUntil = time.Time{}
		return nil, errAddicSession
	case http.StatusTooManyRequests:
		delay, ok := retryafter.Parse(resp.Header.Get("Retry-After"), s.now(), 24*time.Hour)
		if !ok {
			delay = 15 * time.Minute
		}
		s.addicState.blockedUntil = s.now().Add(delay)
		return nil, errors.New("Addic7ed: rate limit reached; try again later")
	default:
		return nil, fmt.Errorf("Addic7ed: HTTP %d", resp.StatusCode)
	}
	// The catalogue is larger than a subtitle; both remain bounded.
	limit := int64(8 << 20)
	if addicDownloadPath.MatchString(req.URL.Path) {
		limit = maxSubtitleBytes
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, errors.New("Addic7ed: response unreadable or too large")
	}
	return body, nil
}
func addicDocument(body []byte) (*goquery.Document, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("Addic7ed: invalid page")
	}
	return doc, nil
}
func (s *Service) addicSession(ctx context.Context) error {
	if s.now().Before(s.addicState.sessionUntil) {
		return nil
	}
	body, err := s.addicFetch(ctx, "/", "/")
	if err != nil {
		return err
	}
	doc, err := addicDocument(body)
	if err != nil {
		return err
	}
	// A login link, CAPTCHA, or error page is never considered a valid account.
	if doc.Find(`a[href="/logout.php"],a[href="logout.php"]`).Length() == 0 {
		return errAddicSession
	}
	s.addicState.sessionUntil = s.now().Add(15 * time.Minute)
	return nil
}

func addicName(raw string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(raw)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func parseAddicShows(body []byte) ([]addicShow, error) {
	doc, err := addicDocument(body)
	if err != nil {
		return nil, err
	}
	var out []addicShow
	seen := map[string]bool{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		path, _ := a.Attr("href")
		m := addicShowPath.FindStringSubmatch(path)
		if len(m) == 2 && !seen[m[1]] {
			out = append(out, addicShow{strings.TrimSpace(a.Text()), m[1]})
			seen[m[1]] = true
		}
	})
	if len(out) == 0 {
		return nil, errors.New("Addic7ed: show catalogue unavailable")
	}
	return out, nil
}

// Prefer exact title/year aliases and refuse ambiguous identities instead of
// silently picking a reboot or the first similarly named show in the catalogue.
func pickAddicShow(shows []addicShow, title *core.Title) string {
	aliases := []string{title.ShowTitle, title.ShowEnglishTitle, title.ShowOriginalTitle}
	countries := map[string]bool{}
	for _, country := range title.Countries {
		switch strings.ToUpper(strings.TrimSpace(country)) {
		case "US", "USA", "UNITED STATES", "UNITED STATES OF AMERICA":
			countries["US"] = true
		case "GB", "UK", "UNITED KINGDOM":
			countries["UK"] = true
		case "AU", "AUSTRALIA":
			countries["AU"] = true
		case "CA", "CANADA":
			countries["CA"] = true
		case "NZ", "NEW ZEALAND":
			countries["NZ"] = true
		}
	}
	matches, dated, regional := map[string]bool{}, map[string]bool{}, map[string]bool{}
	hasRegionalVariant := false
	for _, show := range shows {
		for _, name := range aliases {
			if name == "" {
				continue
			}
			if addicName(show.name) == addicName(name) {
				matches[show.id] = true
			}
			if title.ShowYear > 0 && addicName(show.name) == addicName(fmt.Sprintf("%s (%d)", name, title.ShowYear)) {
				dated[show.id] = true
			}
			for _, country := range []string{"US", "UK", "AU", "CA", "NZ"} {
				if addicName(show.name) == addicName(name+" ("+country+")") {
					hasRegionalVariant = true
					if countries[country] {
						regional[show.id] = true
					}
				}
			}
		}
	}
	for _, set := range []map[string]bool{dated, regional} {
		if len(set) > 1 {
			return ""
		}
		for id := range set {
			return id
		}
	}
	// An unqualified exact title is unsafe when e.g. both Shameless and
	// Shameless (US) exist and the catalogue supplied no origin-country hint.
	if hasRegionalVariant && len(countries) == 0 {
		return ""
	}
	if len(matches) == 1 {
		for id := range matches {
			return id
		}
	}
	return ""
}

func addicLanguage(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "portuguese (brazilian)", "brazilian portuguese":
		return "pt-BR"
	case "chinese (simplified)":
		return "zh-CN"
	case "chinese (traditional)":
		return "zh-TW"
	}
	return searchLanguage(raw)
}

func parseAddicSeason(body []byte, base, show string, season, episode int) ([]Candidate, error) {
	doc, err := addicDocument(body)
	if err != nil {
		return nil, err
	}
	// AJAX pages omit the account navigation, but must contain the season table.
	if doc.Find("form[name=loginform],.g-recaptcha").Length() > 0 {
		return nil, errAddicSession
	}
	if doc.Find("tr.completed,tr.incomplete").Length() == 0 && doc.Find("form[name=multidl]").Length() == 0 {
		return nil, errors.New("Addic7ed: season page unavailable")
	}
	var out []Candidate
	seen := map[string]bool{}
	doc.Find("tr.completed").Each(func(_ int, row *goquery.Selection) {
		cells := row.ChildrenFiltered("td")
		if cells.Length() < 10 {
			return
		}
		sn, _ := strconv.Atoi(strings.TrimSpace(cells.Eq(0).Text()))
		ep, _ := strconv.Atoi(strings.TrimSpace(cells.Eq(1).Text()))
		if sn != season || ep != episode {
			return
		}
		lang := addicLanguage(strings.TrimSpace(cells.Eq(3).Text()))
		if lang == "" {
			return
		}
		path := ""
		row.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
			href, _ := a.Attr("href")
			if addicDownloadPath.MatchString(href) {
				path = href
			}
		})
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		release := strings.TrimSpace(cells.Eq(4).Text())
		if strings.Contains(strings.ToUpper(release), "FOR TRANSLATION") {
			return
		}
		out = append(out, Candidate{
			FileID: subdlFileID("addic7ed:" + path), FileName: fmt.Sprintf("S%02dE%02d.%s.srt", sn, ep, release),
			Language: lang, Release: release, HearingImp: strings.TrimSpace(cells.Eq(6).Text()) != "",
			Provider: "Addic7ed", ProviderID: config.SubtitleProviderAddic7ed,
			DownloadURL: base + path + "#" + show,
		})
	})
	return out, nil
}

func (s *Service) searchAddic7ed(ctx context.Context, title *core.Title, lang string) ([]Candidate, error) {
	if title == nil || title.Type != core.TypeEpisode {
		return nil, nil
	}
	season, episode := title.Season, title.Episode
	if title.Key.Kind() == core.KindEpisode && episode == 0 {
		season, episode = title.Key.Season(), title.Key.Episode()
	}
	if season < 0 || episode < 1 {
		return nil, nil
	}
	// Episode metadata does not carry its show's origin country. Read the
	// already mirrored parent only; never fetch TMDB on the subtitle path.
	if s.addicShowLookup != nil {
		key := title.ShowKey
		if key == 0 && title.Key.Kind() == core.KindEpisode {
			key = core.ShowKey(title.Key.TMDB())
		}
		if key != 0 {
			if parent, err := s.addicShowLookup(ctx, key); err == nil && parent != nil && parent.Key == key && parent.Type == core.TypeShow {
				enriched := *title
				if len(parent.Countries) > 0 {
					enriched.Countries = parent.Countries
				}
				if enriched.ShowTitle == "" {
					enriched.ShowTitle = parent.Title
				}
				if enriched.ShowOriginalTitle == "" {
					enriched.ShowOriginalTitle = parent.OriginalTitle
				}
				if enriched.ShowEnglishTitle == "" {
					enriched.ShowEnglishTitle = parent.EnglishTitle
				}
				if enriched.ShowYear == 0 {
					enriched.ShowYear = parent.Year
				}
				title = &enriched
			}
		}
	}
	s.addicMu.Lock()
	defer s.addicMu.Unlock()
	if err := s.addicSession(ctx); err != nil {
		return nil, err
	}
	if !s.now().Before(s.addicState.showsUntil) {
		body, err := s.addicFetch(ctx, "/shows.php", "/")
		if err != nil {
			return nil, err
		}
		shows, err := parseAddicShows(body)
		if err != nil {
			return nil, err
		}
		s.addicState.shows = shows
		s.addicState.showsUntil = s.now().Add(24 * time.Hour)
	}
	show := pickAddicShow(s.addicState.shows, title)
	if show == "" {
		return nil, nil
	}
	key := fmt.Sprintf("%s:%d:%d", show, season, episode)
	cached, ok := s.addicState.seasons[key]
	if !ok || !s.now().Before(cached.expires) {
		q := url.Values{"show": {show}, "season": {strconv.Itoa(season)}, "langs": {""}, "hd": {"0"}, "hi": {"0"}}
		body, err := s.addicFetch(ctx, "/ajax_loadShow.php?"+q.Encode(), "/show/"+show)
		if err != nil {
			return nil, err
		}
		cands, err := parseAddicSeason(body, s.addicBase, show, season, episode)
		if err != nil {
			if errors.Is(err, errAddicSession) {
				s.addicState.sessionUntil = time.Time{}
			}
			return nil, err
		}
		if len(s.addicState.seasons) >= 32 {
			clear(s.addicState.seasons)
		}
		if s.addicState.seasons == nil {
			s.addicState.seasons = map[string]addicSeason{}
		}
		cached = addicSeason{cands, s.now().Add(15 * time.Minute)}
		s.addicState.seasons[key] = cached
	}
	var out []Candidate
	for _, c := range cached.candidates {
		if matchesSearchLanguages(lang, c.Language) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Service) downloadAddic7ed(ctx context.Context, c Candidate) ([]byte, error) {
	if !s.addic7edEnabled() {
		return nil, errors.New("Addic7ed is disabled")
	}
	u, err := url.Parse(c.DownloadURL)
	base, _ := url.Parse(s.addicBase)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil || u.RawQuery != "" || !addicDownloadPath.MatchString(u.Path) || !addicDigits.MatchString(u.Fragment) {
		return nil, errors.New("Addic7ed: invalid subtitle selection")
	}
	s.addicMu.Lock()
	defer s.addicMu.Unlock()
	if err := s.addicSession(ctx); err != nil {
		return nil, err
	}
	body, err := s.addicFetch(ctx, u.Path, "/show/"+u.Fragment)
	if err != nil {
		return nil, err
	}
	lower := strings.ToLower(string(bytes.TrimSpace(body)))
	if strings.Contains(lower, "<html") || strings.Contains(lower, "<!doctype") || strings.Contains(lower, "<body") {
		if strings.Contains(lower, "download limit") || (strings.Contains(lower, "daily") && strings.Contains(lower, "limit")) {
			s.addicState.blockedUntil = s.now().Add(24 * time.Hour)
			return nil, errAddicQuota
		}
		s.addicState.sessionUntil = time.Time{}
		return nil, errAddicSession
	}
	// Do not cache HTML fragments, JSON errors or a successful status with no SRT.
	if _, _, err := NormalizeLang(body, c.Language); err != nil {
		return nil, errors.New("Addic7ed: response is not a subtitle")
	}
	return body, nil
}

// TestAddic7ed validates the session with one account page, without a download.
func TestAddic7ed(ctx context.Context, cfg config.Addic7ed) error {
	s := New(Options{Addic7ed: cfg})
	return s.addicSession(ctx)
}
