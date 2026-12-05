package subtitles

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
)

const addicTestCookie = "wikisubtitlesuser=fixture-user; wikisubtitlespass=fixture-session"
const addicTestSRT = "1\n00:00:01,000 --> 00:00:02,000\nBonjour\n"

func addicTestTitle() *core.Title {
	return &core.Title{Key: core.EpisodeKey(10, 3, 1), Type: core.TypeEpisode, ShowTitle: "Test Show", ShowYear: 2020, Season: 3, Episode: 1}
}
func addicTestService(t *testing.T, handler http.HandlerFunc) *Service {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	var clock atomic.Int64
	return New(Options{CacheDir: t.TempDir(), Addic7ed: config.Addic7ed{Enabled: true, Cookie: addicTestCookie}, Addic7edURL: srv.URL, HTTPClient: srv.Client(), Now: func() time.Time { return time.Unix(1_800_000_000+clock.Add(2), 0) }})
}
func TestAddic7edSearchPickCache(t *testing.T) {
	fixture, err := os.ReadFile("testdata/addic7ed/season.html")
	if err != nil {
		t.Fatal(err)
	}
	var downloads, requests atomic.Int64
	svc := addicTestService(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Cookie") != addicTestCookie {
			t.Error("account cookie missing")
		}
		if strings.Contains(r.URL.String(), "fixture-session") {
			t.Error("cookie in URL")
		}
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<a href="/logout.php">Logout</a>`)
		case "/shows.php":
			fmt.Fprint(w, `<a href="/show/100">Test Show (2020)</a><a href="/show/101">Test Show (2024)</a>`)
		case "/ajax_loadShow.php":
			if r.URL.Query().Get("show") != "100" || r.URL.Query().Get("season") != "3" {
				t.Error("wrong season request")
			}
			w.Write(fixture)
		case "/updated/8/100/0":
			downloads.Add(1)
			if !strings.HasSuffix(r.Referer(), "/show/100") {
				t.Error("missing download referer")
			}
			fmt.Fprint(w, addicTestSRT)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(404)
		}
	})
	title := addicTestTitle()
	ctx := context.Background()
	got, err := svc.SearchOnDemand(ctx, title, "fr", "NF.WEBRip.TEST")
	if err != nil || len(got) != 1 {
		t.Fatalf("search: %+v %v", got, err)
	}
	if downloads.Load() != 0 || requests.Load() != 3 {
		t.Fatalf("listing downloaded a file or made unexpected requests: %d / %d", downloads.Load(), requests.Load())
	}
	if got[0].Provider != "Addic7ed" || got[0].Language != "fr" || got[0].HearingImp {
		t.Fatal(got)
	}
	en, err := svc.SearchOnDemand(ctx, title, "en", "NF.WEBRip.TEST")
	if err != nil || len(en) != 1 || !en[0].HearingImp || en[0].FileID == got[0].FileID || requests.Load() != 3 {
		t.Fatalf("language cache: %+v %v requests=%d", en, err, requests.Load())
	}
	for range 2 {
		if _, err := svc.DownloadOnDemand(ctx, title, got[0].FileID); err != nil {
			t.Fatal(err)
		}
	}
	if downloads.Load() != 1 {
		t.Fatalf("subtitle cache missed: downloads=%d", downloads.Load())
	}
	svc.UpdateAddic7ed(config.Addic7ed{})
	if svc.Enabled() {
		t.Fatal("disabled provider is enabled")
	}
	if _, err := svc.downloadAddic7ed(ctx, got[0]); err == nil {
		t.Fatal("disabled download accepted")
	}
}
func TestAddic7edSessionErrorsAndBounds(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"expired", `<form name="loginform">Login</form>`, 200},
		{"captcha", `<div class="g-recaptcha"></div>`, 200},
		{"nginx", `<html>The page is temporarily unavailable</html>`, 200},
		{"forbidden", "", 403}, {"unavailable", "", 503}, {"large", strings.Repeat("x", (8<<20)+1), 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := addicTestService(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) })
			_, err := svc.searchAddic7ed(context.Background(), addicTestTitle(), "fr")
			if err == nil || strings.Contains(err.Error(), "fixture-session") {
				t.Fatalf("expected safe error, got %v", err)
			}
		})
	}
}
func TestAddic7edRejectsRedirectAndForeignDownload(t *testing.T) {
	var foreign atomic.Int64
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { foreign.Add(1) }))
	defer dest.Close()
	svc := addicTestService(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, dest.URL, 302) })
	if err := svc.addicSession(context.Background()); err == nil {
		t.Fatal("redirect accepted")
	}
	if foreign.Load() != 0 {
		t.Fatal("credentials could reach another origin")
	}
	for _, u := range []string{dest.URL + "/updated/8/100/0#100", svc.addicBase + "/logout.php#100", svc.addicBase + "/updated/8/100/0?token=x#100"} {
		if _, err := svc.downloadAddic7ed(context.Background(), Candidate{DownloadURL: u}); err == nil {
			t.Fatal("unsafe selection accepted")
		}
	}
}
func TestAddic7edQuotaAndRateLimit(t *testing.T) {
	for _, status := range []int{200, 429} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var downloads atomic.Int64
			svc := addicTestService(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					fmt.Fprint(w, `<a href="/logout.php">Logout</a>`)
					return
				}
				downloads.Add(1)
				w.Header().Set("Retry-After", "600")
				w.WriteHeader(status)
				fmt.Fprint(w, `<html>Daily download limit reached</html>`)
			})
			cand := Candidate{DownloadURL: svc.addicBase + "/updated/8/100/0#100", Language: "fr"}
			for range 2 {
				if _, err := svc.downloadAddic7ed(context.Background(), cand); err == nil {
					t.Fatal("quota response accepted")
				}
			}
			if downloads.Load() != 1 {
				t.Fatalf("cooldown ignored: %d", downloads.Load())
			}
			svc.UpdateAddic7ed(config.Addic7ed{Enabled: true, Cookie: "session=replaced"})
			if !svc.addicState.blockedUntil.IsZero() || !svc.addicState.sessionUntil.IsZero() {
				t.Fatal("new session inherited stale state")
			}
		})
	}
}
func TestAddic7edNonSubtitlesAndBadCookies(t *testing.T) {
	for _, body := range []string{`<div>Login required</div>`, `{"error":"auth"}`, "", "garbage"} {
		svc := addicTestService(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				fmt.Fprint(w, `<a href="/logout.php">Logout</a>`)
			} else {
				fmt.Fprint(w, body)
			}
		})
		if _, err := svc.downloadAddic7ed(context.Background(), Candidate{DownloadURL: svc.addicBase + "/updated/8/100/0#100", Language: "fr"}); err == nil {
			t.Fatalf("non-subtitle accepted: %s", body)
		}
	}
	for _, raw := range []string{"", "Cookie: invalid", "x=y\r\nInjected: yes", strings.Repeat("x", 16385)} {
		if _, err := addicCookie(raw); err == nil {
			t.Fatal("bad cookie accepted")
		}
	}
}
func TestAddic7edTitleMatchingAndFilms(t *testing.T) {
	title := addicTestTitle()
	shows := []addicShow{{"Test Show (2024)", "2"}, {"Test Show (2020)", "1"}}
	if pickAddicShow(shows, title) != "1" {
		t.Fatal("wrong reboot selected")
	}
	title.ShowYear = 0
	if pickAddicShow(shows, title) != "" {
		t.Fatal("ambiguous year accepted")
	}
	if pickAddicShow([]addicShow{{"Test Show", "1"}, {"Test Show", "2"}}, title) != "" {
		t.Fatal("ambiguous title accepted")
	}
	title.ShowTitle = "Shameless"
	title.Countries = []string{"US"}
	if pickAddicShow([]addicShow{{"Shameless", "293"}, {"Shameless (US)", "1277"}}, title) != "1277" {
		t.Fatal("wrong regional version selected")
	}
	title.Countries = nil
	if pickAddicShow([]addicShow{{"Shameless", "293"}, {"Shameless (US)", "1277"}}, title) != "" {
		t.Fatal("ambiguous regional version accepted")
	}
	svc := New(Options{Addic7ed: config.Addic7ed{Enabled: true, Cookie: addicTestCookie}})
	if got, err := svc.searchAddic7ed(context.Background(), &core.Title{Type: core.TypeMovie}, "fr"); err != nil || len(got) != 0 {
		t.Fatal("movie search not skipped")
	}
	for _, name := range []string{"French", "English", "Portuguese (Brazilian)"} {
		if addicLanguage(name) == "" {
			t.Errorf("unmapped language %s", name)
		}
	}
}

func TestAddic7edUsesCachedParentCountry(t *testing.T) {
	fixture, err := os.ReadFile("testdata/addic7ed/season.html")
	if err != nil {
		t.Fatal(err)
	}
	svc := addicTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<a href="/logout.php">Logout</a>`)
		case "/shows.php":
			fmt.Fprint(w, `<a href="/show/293">Shameless</a><a href="/show/1277">Shameless (US)</a>`)
		case "/ajax_loadShow.php":
			if r.URL.Query().Get("show") != "1277" {
				t.Error("selected another country's series")
			}
			w.Write(fixture)
		default:
			w.WriteHeader(404)
		}
	})
	var calls int
	svc.addicShowLookup = func(_ context.Context, key core.RatingKey) (*core.Title, error) {
		calls++
		if key != core.ShowKey(10) {
			t.Fatal("wrong parent key")
		}
		return &core.Title{Key: key, Type: core.TypeShow, Title: "Shameless", Countries: []string{"US"}, Year: 2011}, nil
	}
	title := addicTestTitle()
	title.ShowTitle = "Shameless"
	title.ShowYear = 2011
	cands, err := svc.searchAddic7ed(context.Background(), title, "fr")
	if err != nil || len(cands) != 1 || calls != 1 {
		t.Fatalf("parent lookup: candidates=%d calls=%d err=%v", len(cands), calls, err)
	}
	if len(title.Countries) != 0 {
		t.Fatal("mutated shared episode metadata")
	}
}
