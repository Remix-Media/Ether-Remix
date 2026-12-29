package submaker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

const english = "1\n00:00:01,000 --> 00:00:03,000\nGood morning.\n\n2\n00:00:04,000 --> 00:00:06,000\nSee you soon.\n"
const french = "1\n00:00:01,000 --> 00:00:03,000\nBonjour.\n\n2\n00:00:04,000 --> 00:00:06,000\nÀ bientôt.\n"

func fixture(t *testing.T, bad bool) (*Service, core.SearchRequest, core.Release, *atomic.Int32) {
	t.Helper()
	calls := &atomic.Int32{}
	name := "Example.Movie.2024.1080p.WEB-DL.x264-GROUP"
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/subtitles/"):
			if !strings.Contains(r.URL.Path, "filename=") {
				t.Error("missing filename")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"subtitles": []any{map[string]string{"id": "source", "lang": "eng", "label": name + ".srt / Other.Release.1080p-GROUP • fixture", "url": server.URL + "/addon/private/v1.4.97/subtitle/source/eng.srt"}}})
		case r.URL.Path == "/addon/private/v1.4.97/subtitle/source/eng.srt":
			fmt.Fprint(w, english)
		case r.URL.Path == "/api/translate-file":
			calls.Add(1)
			var input map[string]any
			_ = json.NewDecoder(r.Body).Decode(&input)
			if input["configStr"] != "private" {
				t.Error("missing private config")
			}
			if bad {
				fmt.Fprint(w, "\n[TRANSLATION_ERROR]\nquota")
			} else {
				fmt.Fprint(w, "\n"+french)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	restore := pseenv.Replace(map[string]string{"PSE_SUBMAKER": "on", "PSE_SUBMAKER_MANIFEST": server.URL + "/addon/private/manifest.json", "PSE_SUBMAKER_DAILY": "2"})
	t.Cleanup(restore)
	s := New(store.OpenTest(t), server.Client())
	t.Cleanup(s.Close)
	s.scopes.Global = true
	req := core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 10, IMDB: "tt1234567"}, Title: "Example Movie"}
	rel := core.Release{Name: name, InfoHash: strings.Repeat("a", 40)}
	return s, req, rel, calls
}
func await(t *testing.T, s *Service, req core.SearchRequest, rel core.Release) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		_ = s.DB.QueryRow("SELECT state FROM remix_submaker_jobs WHERE id=?", fingerprint(Load(), req, rel)).Scan(&state)
		if state == "ready" || state == "failed" {
			return state
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("worker did not finish")
	return ""
}
func TestTranslationCachedReleaseBoundAndNoSecret(t *testing.T) {
	s, req, rel, calls := fixture(t, false)
	if p, pending := s.Ensure(context.Background(), req, rel); p != nil || !pending {
		t.Fatal("must queue")
	}
	for i := 0; i < 10; i++ {
		s.Ensure(context.Background(), req, rel)
	}
	if await(t, s, req, rel) != "ready" {
		t.Fatal("not ready")
	}
	p, pending := s.Ensure(context.Background(), req, rel)
	if pending || p == nil || !p.Translated || !strings.Contains(p.SRT, "Bonjour") {
		t.Fatalf("invalid proof %+v", p)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "private") || calls.Load() != 1 {
		t.Fatal("token leak or duplicate translation")
	}
	rel.InfoHash = strings.Repeat("b", 40)
	if s.Cached(req, rel) != nil {
		t.Fatal("wrong release binding")
	}
	req.Type = core.TypeEpisode
	req.Season = 1
	req.Episode = 2
	if s.Cached(req, rel) != nil {
		t.Fatal("wrong episode")
	}
}
func TestFailedTranslationNeverReadyAndBudget(t *testing.T) {
	s, req, rel, calls := fixture(t, true)
	s.Ensure(context.Background(), req, rel)
	if await(t, s, req, rel) != "failed" {
		t.Fatal("error became ready")
	}
	if p, pending := s.Ensure(context.Background(), req, rel); p != nil || pending {
		t.Fatal("failed work retried immediately")
	}
	_, _ = s.DB.Exec("UPDATE remix_submaker_jobs SET updated=0")
	s.Ensure(context.Background(), req, rel)
	await(t, s, req, rel)
	_, _ = s.DB.Exec("UPDATE remix_submaker_jobs SET updated=0")
	s.Ensure(context.Background(), req, rel)
	if calls.Load() != 2 {
		t.Fatal("retry budget not respected")
	}
}
func TestScopePrecedenceAndDisabled(t *testing.T) {
	s, req, rel, calls := fixture(t, false)
	s.scopes = Scopes{Global: true, Rules: []Rule{{"library", "1", false}, {"collection", "2", true}}}
	s.Match = func(_ context.Context, r Rule, _ core.RatingKey) bool { return true }
	if !s.Allowed(context.Background(), req) {
		t.Fatal("collection must win")
	}
	s.scopes.Rules = s.scopes.Rules[:1]
	if s.Allowed(context.Background(), req) {
		t.Fatal("library disabled")
	}
	s.Ensure(context.Background(), req, rel)
	if calls.Load() != 0 {
		t.Fatal("disabled scope called provider")
	}
}
func TestStrictSubtitleAndEndpointValidation(t *testing.T) {
	if _, e := ValidSRT([]byte("<html>Error</html>")); e == nil {
		t.Fatal("HTML accepted")
	}
	if SameTiming(english, strings.ReplaceAll(french, "00:00:04", "00:00:05")) {
		t.Fatal("retiming accepted")
	}
	for _, u := range []string{"https://example/configure", "https://u:p@example/addon/token/manifest.json", "https://example/addon/token/manifest.json?key=secret"} {
		if _, _, e := Endpoint(u); e == nil {
			t.Fatal("bad manifest accepted")
		}
	}
	if Canonical("Example.Movie.1080p-GROUP.mkv") != Canonical("Example.Movie.1080p-GROUP.srt • provider") {
		t.Fatal("matching stem rejected")
	}
	if Canonical("Show.S01E01.1080p") == Canonical("Show.S01E02.1080p") {
		t.Fatal("episode mismatch")
	}
}

func TestProviderPathsAndExactAliases(t *testing.T) {
	for _, p := range []string{"/addon/token/subtitle/id/fr.srt", "/addon/token/v1.4.97/subtitle/id/fr.srt"} {
		if !subtitlePath(p, "token") {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"/addon/other/subtitle/id/fr.srt", "/addon/token/admin/id/fr.srt", "/addon/token/../subtitle/id/fr.srt"} {
		if subtitlePath(p, "token") {
			t.Fatal(p)
		}
	}
	if !matchesRelease("Movie.1080p-A / Movie.720p-B • provider", "Movie.720p-B.mkv") {
		t.Fatal("exact alias rejected")
	}
	if matchesRelease("Movie.1080p-A / Movie.720p-B • provider", "Movie.720p-C") {
		t.Fatal("wrong group accepted")
	}
}

func TestSubtitleSuffix(t *testing.T) {
	if !matchesRelease("Example.2020.WEB-DL-GROUP.en.sdh.srt", "Example.2020.WEB-DL-GROUP.mkv") || matchesRelease("Example.2020.WEB-DL-OTHER.fr.srt", "Example.2020.WEB-DL-GROUP.mkv") {
		t.Fatal("incorrect alias match")
	}
}

func TestGroupAndTitleAreNotSubtitleMetadata(t *testing.T) {
	if !matchesRelease("Example.2020.WEB-DL-HI.en.srt", "Example.2020.WEB-DL-HI.mkv") || matchesRelease("Example.2020.WEB-DL-HI.en.srt", "Example.2020.WEB-DL.mkv") {
		t.Fatal("HI release group")
	}
	if frenchMetadata("The.French.Dispatch.2021.1080p.WEB-DL.DDP5.1-GRP") || !frenchMetadata("The.French.Dispatch.2021.VOSTFR.1080p.WEB-DL-GRP") {
		t.Fatal("French tag boundary")
	}
}

func TestFrenchReleaseGroup(t *testing.T) {
	const stem = "Example.Movie.2024.1080p.WEB-DL.x264"
	for _, tail := range []string{"-FRENCH", "-French.mkv", "-FRENCH[tracker]"} {
		if frenchMetadata(stem + tail) {
			t.Errorf("mistook group %q for language metadata", tail)
		}
	}
	for _, tail := range []string{".FRENCH", "[FRENCH]", " - FRENCH", "-VOSTFR", "-VF", "-FR.mkv", ".FRENCH-FRENCH", ".VOSTFR-FRENCH", "-GRP.FRENCH"} {
		if !frenchMetadata(stem + tail) {
			t.Errorf("lost language tag in %q", tail)
		}
	}
	s, req, rel, _ := fixture(t, false)
	s.Close() // Inspect the queued job without contacting the fixture.
	rel.Name = stem + "-FRENCH"
	rel.Info = releaseparse.Parse(rel.Name)
	if !s.AllowFrenchFallback(t.Context(), req, rel) {
		t.Error("release group alone blocked the French fallback")
	}
	if _, queued := s.Ensure(t.Context(), req, rel); !queued {
		t.Error("release group alone blocked subtitles")
	}
}

func TestFrenchMetadataOutsideTitle(t *testing.T) {
	if !frenchMetadata("FRENCH.Example.Movie.2024.1080p", "Example Movie") ||
		frenchMetadata("FRENCH.KISS.1995.1080p", "French Kiss") ||
		frenchMetadata("French.Kiss.1995.1080p • [French]") {
		t.Fatal("French prefix or provider label confused with a title")
	}
	for name, want := range map[string]bool{
		"[VOSTFR] The.French.Dispatch.2021.1080p.WEB-DL": true,
		"[FRENCH] Example.Movie.2024.1080p.WEB-DL":       true,
		"VOSTFR.Example.Movie.2024.1080p.WEB-DL":         true,
		"VF.Example.Movie.2024.1080p.WEB-DL":             true,
		"FR.Example.Movie.2024.1080p.WEB-DL":             true,
		"[FR] French.Kiss.1995.1080p.WEB-DL":             true,
		"VOSTFR.The.French.Show.S01E02.1080p.WEB-DL":     true,
		"The.French.Show.S01E02.VOSTFR.1080p.WEB-DL":     true,
		"The.French.Show.S01E02.1080p.WEB-DL":            false,
		"The.French.Dispatch.2021.1080p.WEB-DL":          false,
		"French.Kiss.1995.1080p.WEB-DL":                  false,
		"[GROUP] French.Kiss.1995.1080p.WEB-DL":          false,
	} {
		if got := frenchMetadata(name); got != want {
			t.Errorf("%s: got %t, want %t", name, got, want)
		}
	}
}

func TestSubmakerSkipsFrenchReleaseMetadata(t *testing.T) {
	s, req, rel, _ := fixture(t, false)
	for _, name := range []string{"Example.Movie.2024.VOST", "Example.Movie.2024.STFR", "Example.Movie.2024.VOSTFR",
		"VOSTFR.Example.Movie.2024", "[FR] Example.Movie.2024", "FRENCH.Example.Movie.2024"} {
		tagged := rel
		tagged.Name = name + ".1080p.WEB-DL-GROUP"
		if s.AllowFrenchFallback(t.Context(), req, tagged) {
			t.Errorf("allowed transcription of %q", name)
		}
		if proof, queued := s.Ensure(t.Context(), req, tagged); proof != nil || queued {
			t.Errorf("queued %q", name)
		}
	}
	for _, lang := range []string{"french", "fr_CA", "fra", "fre"} {
		rel.Info.SubtitleLanguages = []string{lang}
		if proof, queued := s.Ensure(t.Context(), req, rel); proof != nil || queued {
			t.Errorf("queued a release with subtitles in %q", lang)
		}
	}
	var attempts int
	if err := s.DB.QueryRow("SELECT COALESCE(SUM(attempts),0) FROM remix_submaker_budget").Scan(&attempts); err != nil || attempts != 0 {
		t.Errorf("spent budget on a release with French subtitles: %d %v", attempts, err)
	}
}

func TestFrenchFallbackRequiresSubmakerMiss(t *testing.T) {
	s, req, rel, _ := fixture(t, false)
	ctx := t.Context()
	if !s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("no job should permit transcription")
	}
	for _, state := range []string{"queued", "running", "ready", "failed", "interrupted", "cancelled"} {
		if _, err := s.DB.ExecContext(ctx, "INSERT INTO remix_submaker_jobs(id,title_key,release_name,state,language,updated,created) VALUES(?,?,?,?,'fr',1,1) ON CONFLICT(id) DO UPDATE SET state=excluded.state", fingerprint(Load(), req, rel), Key(req), rel.Name, state); err != nil {
			t.Fatal(err)
		}
		want := state == "failed" || state == "interrupted" || state == "cancelled"
		if s.AllowFrenchFallback(ctx, req, rel) != want {
			t.Errorf("incorrect fallback for %s", state)
		}
	}
	rel.Info.Languages = []string{"french"}
	if s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("transcription despite French audio")
	}
	rel.Info.Languages = nil
	rel.Name = "Example.Movie.2024.VOSTFR.1080p.WEB-DL-GROUP"
	if s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("transcription despite French release tag")
	}
	rel.Name = "The.French.Dispatch.2021.1080p.WEB-DL-GROUP"
	if !s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("mistook title for language tag")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if s.AllowFrenchFallback(cancelled, req, rel) {
		t.Fatal("transcription despite failed database read")
	}
	s.scopes.Global = false
	if s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("transcription outside enabled scope")
	}
}

func TestFrenchFallbackIgnoresOtherSubmakerTargets(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_SUBMAKER": "on", "PSE_SUBMAKER_TARGET": "de"})()
	s := &Service{DB: store.OpenTest(t), scopes: Scopes{Global: true}}
	ctx := t.Context()
	req := core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}}
	rel := core.Release{Name: "Example.Movie.2025.1080p.WEB-DL"}
	cfg := Load()
	for _, state := range []string{"queued", "running", "ready"} {
		if _, err := s.DB.ExecContext(ctx, "INSERT INTO remix_submaker_jobs(id,title_key,release_name,state,language,updated,created) VALUES(?,?,?,?,?,1,1) ON CONFLICT(id) DO UPDATE SET state=excluded.state", fingerprint(cfg, req, rel), Key(req), rel.Name, state, cfg.Target); err != nil {
			t.Fatal(err)
		}
		if !s.AllowFrenchFallback(ctx, req, rel) {
			t.Errorf("German job in state %s blocked French transcription", state)
		}
	}
	cfg.Target = "fr"
	if _, err := s.DB.ExecContext(ctx, "INSERT INTO remix_submaker_jobs(id,title_key,release_name,state,language,updated,created) VALUES(?,?,?,'running','fr',1,1)", fingerprint(cfg, req, rel), Key(req), rel.Name); err != nil {
		t.Fatal(err)
	}
	if s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("ignored a French job after switching to German")
	}
	if _, err := s.DB.ExecContext(ctx, "UPDATE remix_submaker_jobs SET state='failed' WHERE language='fr'"); err != nil {
		t.Fatal(err)
	}
	if !s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("German track blocked fallback after the French job failed")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if s.AllowFrenchFallback(cancelled, req, rel) {
		t.Fatal("transcription despite failed database read")
	}
	rel.Info.SubtitleLanguages = []string{"fr-CA"}
	if s.AllowFrenchFallback(ctx, req, rel) {
		t.Fatal("transcription despite existing French subtitles")
	}
}

func TestSubmakerPreservesRegionalLanguageDistinctions(t *testing.T) {
	for _, tc := range []struct {
		target, track string
		match         bool
	}{
		{"zh-tw", "zh-cn", false},
		{"zh-cn", "zh-Hant", false},
		{"zh-tw", "zh-Hans", false},
		{"zh-tw", "zh-Hant", true},
		{"zh-tw", "zh", true},
		{"zh", "chinese", true},
		{"pt-pt", "pt-br", false},
		{"pt-br", "portuguese-brazil", true},
		{"fr", "french", true},
		{"fr", "VFF", true},
		{"fr", "VFQ", true},
		{"fr", "french-canada", true},
	} {
		if got := hasLanguage(tc.target, []string{tc.track}); got != tc.match {
			t.Errorf("hasLanguage(%q, %q) = %t, want %t", tc.target, tc.track, got, tc.match)
		}
	}
}

func TestSubmakerJobReservation(t *testing.T) {
	db := store.OpenTest(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	w := work{id: "one", req: core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}}, rel: core.Release{Name: "Test.Movie.1080p"}, cfg: Settings{Target: "fr", Daily: 2}}
	s := &Service{DB: db}
	check := func(attempts, jobs int) {
		t.Helper()
		var a, j int
		err := db.QueryRowContext(ctx, `SELECT (SELECT COALESCE(sum(attempts),0) FROM remix_submaker_budget), (SELECT COUNT(*) FROM remix_submaker_jobs)`).Scan(&a, &j)
		if err != nil || a != attempts || j != jobs {
			t.Fatalf("attempts=%d jobs=%d, want %d/%d: %v", a, j, attempts, jobs, err)
		}
	}
	if ok, err := s.reserveJob(ctx, w, now); err != nil || !ok {
		t.Fatal(ok, err)
	}
	// A second service raced the initial read, even after the job became ready.
	for _, state := range []string{"queued", "running", "ready", "failed"} {
		if _, err := db.ExecContext(ctx, "UPDATE remix_submaker_jobs SET state=?", state); err != nil {
			t.Fatal(err)
		}
		if ok, err := s.reserveJob(ctx, w, now); err != nil || ok {
			t.Fatalf("%s: %v %v", state, ok, err)
		}
		check(1, 1)
	}
	if _, err := db.ExecContext(ctx, "CREATE UNIQUE INDEX reject_same_title ON remix_submaker_jobs(title_key)"); err != nil {
		t.Fatal(err)
	}
	w.id = "two"
	if ok, err := s.reserveJob(ctx, w, now); err == nil || ok {
		t.Fatalf("expected job insertion failure: %v %v", ok, err)
	}
	check(1, 1)
	if _, err := db.ExecContext(ctx, "DROP INDEX reject_same_title"); err != nil {
		t.Fatal(err)
	}
	const competitors = 6
	results := make(chan bool, competitors)
	start := make(chan struct{})
	for i := range competitors {
		go func(job work) {
			<-start
			job.id = fmt.Sprint(i)
			ok, err := (&Service{DB: db}).reserveJob(ctx, job, now)
			if err != nil {
				t.Errorf("budget: %v", err)
			}
			results <- ok
		}(w)
	}
	close(start)
	var n int
	for range competitors {
		if <-results {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("accepted %d attempts for the last unit", n)
	}
	check(2, 2)
	if ok, err := s.reserveJob(ctx, w, now.Add(24*time.Hour)); err != nil || !ok {
		t.Fatal(ok, err)
	}
	check(3, 3)
}
