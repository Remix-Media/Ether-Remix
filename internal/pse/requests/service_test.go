package requests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/store"
)

type round func(*http.Request) (*http.Response, error)

func (f round) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(code int, v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b)))}
}
func fixture(t *testing.T) (*Service, Config) {
	db, e := store.OpenMemory(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	t.Cleanup(pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_KEY": "fixture", "PSE_REQUESTS_URL": "https://192.0.2.1", "PSE_REQUESTS_LINKS": `{"7":{"Remote":2}}`, "PSE_REQUESTS_HOOK": strings.Repeat("x", 32)}))
	return &Service{db: db, wake: make(chan struct{}, 1), search: seerrcatalog.New(db, http.DefaultClient)}, Load()
}
func movie(id int) Request {
	r := Request{ID: id, Type: "movie", Status: 2}
	r.RequestedBy.ID = 2
	r.Media.ID = 77
	r.Media.TMDBID = 123
	r.Media.MediaType = "movie"
	r.Media.Status = 3
	return r
}
func TestMirror(t *testing.T) {
	s, c := fixture(t)
	ctx := t.Context()
	a, b := movie(1), movie(2)
	b.RequestedBy.ID = 3
	for range 2 {
		if e := s.reconcile(ctx, c, []Request{a, b}); e != nil {
			t.Fatal(e)
		}
	}
	if jobs, e := s.jobs(ctx, c, 2); e != nil || len(jobs) != 1 || jobs[0].Request.ID != 1 {
		t.Fatal(jobs, e)
	}
	w := httptest.NewRecorder()
	s.Viewer(w, httptest.NewRequest("GET", "/", nil), 7)
	if w.Code != 200 || strings.Contains(w.Body.String(), "RequestedBy") || strings.Contains(w.Body.String(), "fixture") {
		t.Fatal(w.Code)
	}
	if e := s.reconcile(ctx, c, []Request{b}); e != nil {
		t.Fatal(e)
	}
	if rows, _ := s.jobs(ctx, c, 2); len(rows) != 0 {
		t.Fatal("missing not hidden")
	}
	if rows, _ := s.jobs(ctx, c, 3); len(rows) != 1 {
		t.Fatal("other user affected")
	}
	c.Key = "rotated"
	if rows, _ := s.jobs(ctx, c, 3); len(rows) != 0 {
		t.Fatal("old data exposed")
	}
}
func TestPagesAndPartialFailure(t *testing.T) {
	s, c := fixture(t)
	ctx := t.Context()
	calls := 0
	h := &http.Client{Transport: round(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("X-Api-Key") != c.Key {
			t.Error("missing key")
		}
		id := 1
		if r.URL.Query().Get("skip") == "1" {
			id = 2
			if calls > 2 {
				return response(429, nil), nil
			}
		}
		return response(200, map[string]any{"results": []Request{movie(id)}, "pageInfo": map[string]int{"results": 2}}), nil
	})}
	cl := Client{Config: c, HTTP: h}
	list, e := cl.list(ctx)
	if e != nil || len(list) != 2 {
		t.Fatal(e)
	}
	if e = s.reconcile(ctx, c, list); e != nil {
		t.Fatal(e)
	}
	s.http = h
	if e = s.sync(ctx, c); e == nil {
		t.Fatal("partial success")
	}
	if jobs, _ := s.jobs(ctx, c, 0); len(jobs) != 2 {
		t.Fatal("partial import")
	}
}
func TestConfidence(t *testing.T) {
	_, c := fixture(t)
	a := seerrcatalog.SearchStream{Title: "Alpha.1080p", Source: "a", InfoHash: strings.Repeat("a", 40), Languages: []string{"fr"}}
	b := a
	b.Source = "b"
	b.Title = "Beta.1080p"
	out := seerrcatalog.Result{Streams: []seerrcatalog.SearchStream{a, b}}
	one := assess(c, Evidence{}, out, false, 1)
	if one.Releases != 1 || one.Language != "" || one.Next != 86401 {
		t.Fatal(one)
	}
	if two := assess(c, one, out, false, one.Next); two.Next != 259201 {
		t.Fatal(two)
	}
	out.Streams[1].InfoHash = strings.Repeat("b", 40)
	if got := assess(c, one, out, false, 1); got.Language != "VF" {
		t.Fatal(got)
	}
	if got := assess(c, one, out, true, 1); got.Language != "" {
		t.Fatal("4K")
	}
	for i := range out.Streams {
		out.Streams[i].Languages = []string{"en"}
		out.Streams[i].SubtitleLanguages = []string{"fr"}
	}
	if got := assess(c, one, out, false, 1); got.Language != "VOSTFR" || got.Next < 86400 {
		t.Fatal(got)
	}
}
func TestSharedMovieSearchAndRestart(t *testing.T) {
	s, c := fixture(t)
	ctx := t.Context()
	list := []Request{movie(1), movie(2)}
	s.http = &http.Client{Transport: round(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "request") {
			return response(200, map[string]any{"results": list, "pageInfo": map[string]int{"results": 2}}), nil
		}
		return response(200, map[string]any{"id": 123, "title": "Film", "externalIds": map[string]string{"imdbId": "tt1234567"}, "releaseDate": "2000-01-01"}), nil
	})}
	searches := 0
	s.search.Search = func(ctx context.Context, r core.SearchRequest) ([]core.Release, error) {
		searches++
		var out []core.Release
		for i := range 2 {
			out = append(out, core.Release{Name: fmt.Sprintf("Film.1080p.%d", i), TitleIDs: r.IDs, IndexerID: "index", InfoHash: fmt.Sprintf("%040x", i+1), Info: core.ReleaseInfo{Languages: []string{"fr"}}})
		}
		return out, nil
	}
	for range 2 {
		if err := s.sync(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	jobs, e := s.jobs(ctx, c, 0)
	if e != nil || len(jobs) != 2 || jobs[0].State != "VF" || jobs[1].State != "VF" || searches != 1 {
		t.Fatal(jobs, searches, e)
	}
}
func TestSeriesPartial(t *testing.T) {
	s, c := fixture(t)
	r := movie(1)
	r.Type = "tv"
	r.Media.MediaType = "tv"
	r.Seasons = append(r.Seasons, RequestedSeason{SeasonNumber: 1})
	b := cycle{Client: Client{Config: c, HTTP: &http.Client{Transport: round(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "season") {
			return response(200, map[string]any{"episodes": []any{map[string]any{"seasonNumber": 1, "episodeNumber": 1, "airDate": "2000-01-01"}, map[string]any{"seasonNumber": 1, "episodeNumber": 2, "airDate": "2000-01-02"}, map[string]any{"seasonNumber": 1, "episodeNumber": 3, "airDate": "2099-01-01"}}}), nil
		}
		return response(200, map[string]any{"id": 123, "name": "Series", "externalIds": map[string]string{"imdbId": "tt1234567"}, "seasons": []any{map[string]int{"seasonNumber": 1, "episodeCount": 3}}}), nil
	})}}, search: s.search}
	j := Job{Request: r}
	b.index = Index{{Key: core.ShowKey(123), Season: 1, Episode: 1}: {State: "VF"}}
	if e := b.check(t.Context(), &j, time.Now().Unix()); e != nil || !j.Checks["1/1"].Indexed || j.Total != 2 || j.Ready != 1 || j.State != "partial" {
		t.Fatal(j, e)
	}
}
func TestAuthAndWebhook(t *testing.T) {
	s, c := fixture(t)
	for i := range 3 {
		r := httptest.NewRequest("POST", "/", nil)
		if i > 0 {
			r.Header.Set("Authorization", "Bearer "+c.Hook)
		}
		w := httptest.NewRecorder()
		s.Webhook(w, r)
		if (w.Code == 202) != (i > 0) {
			t.Fatal(w.Code)
		}
	}
	if len(s.wake) != 1 {
		t.Fatal("replay")
	}
	s.http = &http.Client{Transport: round(func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" {
			t.Fatal("wrong actor")
		}
		return response(200, Account{ID: 1}), nil
	})}
	if _, e := s.submit(t.Context(), c, Link{Remote: 2}, Create{Type: "movie", TMDB: 1}); e == nil {
		t.Fatal("accepted admin fallback")
	}
	for _, base := range []string{"http://192.0.2.1", "http://127.0.0.1", "http://169.254.169.254", "http://user@example.invalid", "file:///tmp"} {
		c.Base = base
		if _, e := (Client{Config: c, HTTP: s.http}).me(t.Context()); e == nil {
			t.Fatal(base)
		}
	}
}

func TestMigrationPreviewImportRollback(t *testing.T) {
	s, c := fixture(t)
	ctx := t.Context()
	cfg := pseenv.Snapshot()
	cfg["PSE_SEERRCATALOG"] = "on"
	cfg["PSE_SEERRCATALOG_URL"] = "https://catalog.example"
	cfg["PSE_SEERRCATALOG_TOKEN"] = strings.Repeat("a", 32)
	defer pseenv.Replace(cfg)()
	_, args := seerrcatalog.TrustedSQL("title_key")
	if len(args) != 2 {
		t.Fatal("legacy configuration")
	}
	if _, err := s.db.Exec("INSERT INTO pse_seerrcatalog(media_id,title_key,available,expires,signature,confirmed,fallback) VALUES(1,?,1,0,?,1,1)", core.MovieKey(123), args[0]); err != nil {
		t.Fatal(err)
	}
	a, b := movie(1), movie(2)
	b.Is4k = true
	if e := s.reconcile(ctx, c, []Request{a, b}); e != nil {
		t.Fatal(e)
	}
	var preview struct{ Snapshot string }
	for _, action := range []string{"preview", "import", "rollback"} {
		if action == "rollback" {
			if err := s.reconcile(ctx, c, []Request{b}); err != nil {
				t.Fatal(err)
			}
		}
		w := httptest.NewRecorder()
		s.Admin(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"action":"%s","target":"%s"}`, action, preview.Snapshot))))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		if action == "rollback" {
			if current, err := s.jobs(ctx, c, 0); err != nil || len(current) != 1 {
				t.Fatal("quarantine lost", err)
			}
			if err := s.reconcile(ctx, c, []Request{a, b}); err != nil {
				t.Fatal(err)
			}
		}
		jobs, e := s.jobs(ctx, c, 0)
		if e != nil || len(jobs) != 2 || jobs[0].Migrated || jobs[1].Migrated != (action == "import") {
			t.Fatal(action, jobs, e)
		}
		if action == "preview" {
			if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || preview.Snapshot == "" {
				t.Fatal("preview not bound")
			}
			// A withdrawn legacy confirmation must invalidate the whole preview.
			if _, err := s.db.Exec("UPDATE pse_seerrcatalog SET confirmed=0 WHERE media_id=1"); err != nil {
				t.Fatal(err)
			}
			refused := httptest.NewRecorder()
			s.Admin(refused, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"action":"import","target":"%s"}`, preview.Snapshot))))
			if refused.Code != 409 {
				t.Fatal("withdrawn confirmation imported", refused.Code)
			}
			if _, err := s.db.Exec("UPDATE pse_seerrcatalog SET confirmed=1 WHERE media_id=1"); err != nil {
				t.Fatal(err)
			}
			// The import must atomically reject newly eligible confirmations.
			if err := s.reconcile(ctx, c, []Request{a, b, movie(3)}); err != nil {
				t.Fatal(err)
			}
			for _, token := range []string{"", preview.Snapshot} {
				refused := httptest.NewRecorder()
				s.Admin(refused, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"action":"import","target":"%s"}`, token))))
				if refused.Code != 409 {
					t.Fatal(refused.Code)
				}
				current, err := s.jobs(ctx, c, 0)
				if err != nil || len(current) != 3 || current[0].Migrated || current[2].Migrated {
					t.Fatal("partial import", err)
				}
			}
			if err := s.reconcile(ctx, c, []Request{a, b}); err != nil {
				t.Fatal(err)
			}
		}
		if action == "preview" && (!strings.Contains(w.Body.String(), "VOSTFR") || !strings.Contains(w.Body.String(), "review")) {
			t.Fatal("missing comparison")
		}
	}
	entries, e := seerrcatalog.Load().ConfirmedLanguages(ctx, s.db)
	if e != nil || entries[core.MovieKey(123)] != "VOSTFR" {
		t.Fatal("legacy record lost")
	}
}
func TestCachedAndFuture(t *testing.T) {
	s, c := fixture(t)
	date := "2099-01-01"
	b := cycle{Client: Client{Config: c, HTTP: &http.Client{Transport: round(func(r *http.Request) (*http.Response, error) {
		return response(200, map[string]any{"id": 123, "title": "Film", "externalIds": map[string]string{"imdbId": "tt1234567"}, "releaseDate": date}), nil
	})}}, search: s.search, remaining: 1, cache: map[string]Evidence{}}
	s.search.CachedReferences = func(ctx context.Context, r core.SearchRequest) []core.Release {
		var out []core.Release
		for i := range 2 {
			out = append(out, core.Release{Name: fmt.Sprintf("Film.1080p.%d", i), TitleIDs: r.IDs, IndexerID: "index", InfoHash: fmt.Sprintf("%040x", i+1), Info: core.ReleaseInfo{Languages: []string{"fr"}}})
		}
		return out
	}
	j := Job{Request: movie(1)}
	now := time.Now().Unix()
	if err := b.check(t.Context(), &j, now); err != nil || j.State != "future" || j.Next <= now {
		t.Fatal(j, err)
	}
	date = "2000-01-01"
	cached := s.search.CachedReferences
	s.search.CachedReferences = nil
	s.search.RequestContext = func(ctx context.Context) (context.Context, error) { return ctx, core.ErrBudgetExhausted }
	s.search.Search = func(context.Context, core.SearchRequest) ([]core.Release, error) {
		t.Fatal("disabled provider called")
		return nil, nil
	}
	miss := Job{Request: movie(2)}
	if err := b.check(t.Context(), &miss, now); err != core.ErrBudgetExhausted || !b.cacheOnly || miss.Searches != 0 {
		t.Fatal(err, miss)
	}
	s.search.CachedReferences = cached
	if err := b.check(t.Context(), &j, now); err != nil || j.State != "VF" || j.Cached != 1 || j.Searches != 0 {
		t.Fatal(j, err)
	}
}
func TestRetainedPendingRequestLosesActionsAfterRemoval(t *testing.T) {
	s, c := fixture(t)
	c.Keep = true
	r := movie(17)
	r.Status = 1
	for i, list := range [][]Request{{r}, nil, nil, {r}} {
		if err := s.reconcile(t.Context(), c, list); err != nil {
			t.Fatal(err)
		}
		jobs, err := s.jobs(t.Context(), c, 2)
		if err != nil || len(jobs) != 1 {
			t.Fatal(err, len(jobs))
		}
		removed := i == 1 || i == 2
		if (jobs[0].State == "removed") != removed || (jobs[0].Request.Status == 1) == removed {
			t.Fatal(i, jobs)
		}
	}
}

func TestVerifiedCancellationAndPrivacy(t *testing.T) {
	s, _ := fixture(t)
	cfg := pseenv.Snapshot()
	cfg["PSE_REQUESTS_CREATE"] = "on"
	defer pseenv.Replace(cfg)()
	r := movie(17)
	r.Status = 1
	target := Load().target(7, Link{Remote: 2}, r)
	removed := 0
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/auth/me") {
			if req.Header.Get("X-Api-User") == "2" {
				return response(200, Account{ID: 2, Permissions: 32}), nil
			}
			return response(200, Account{ID: 1}), nil
		}
		if req.Method == "DELETE" {
			if req.Header.Get("X-Api-User") != "2" {
				t.Fatal("wrong actor")
			}
			removed++
			if removed == 2 {
				return nil, io.ErrUnexpectedEOF
			}
			return response(204, nil), nil
		}
		return response(200, r), nil
	})}
	for _, tc := range []struct{ owner, tmdb int64 }{{2, 124}, {3, 123}, {2, 123}} {
		r.RequestedBy.ID, r.Media.TMDBID = tc.owner, tc.tmdb
		w := httptest.NewRecorder()
		s.Viewer(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"cancel":17,"target":"%s"}`, target))), 7)
		if (w.Code == 200) != (tc.owner == 2 && tc.tmdb == 123) {
			t.Fatal(w.Code)
		}
	}
	if removed != 1 {
		t.Fatal(removed)
	}
	select {
	case <-s.wake:
	default:
		t.Fatal("no wake after confirmed cancellation")
	}
	w := httptest.NewRecorder()
	s.Viewer(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"cancel":17,"target":"%s"}`, target))), 7)
	if w.Code != 202 || !strings.Contains(w.Body.String(), "unconfirmed") || removed != 2 || len(s.wake) != 1 {
		t.Fatal(w.Code, removed, len(s.wake))
	}
}

func TestSingleIndexedMovieSkipsSearchAndExpires(t *testing.T) {
	s, c := fixture(t)
	key := core.MovieKey(123)
	idx := Index{{Key: key}: {State: "indexed", Title: "Test"}}
	s.lookup = func(ctx context.Context, keys []core.RatingKey) (Index, error) {
		if len(keys) != 1 || keys[0] != key {
			t.Fatal(keys)
		}
		return idx, nil
	}
	s.http = &http.Client{Transport: round(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/request") {
			return response(200, map[string]any{"results": []Request{movie(1)}, "pageInfo": map[string]int{"results": 1}}), nil
		}
		if len(idx) > 0 {
			t.Fatal(r.URL.Path)
		}
		return response(200, map[string]any{"id": 123, "title": "Test", "externalIds": map[string]string{"imdbId": "tt1234567"}}), nil
	})}
	searches := 0
	s.search.Search = func(context.Context, core.SearchRequest) ([]core.Release, error) { searches++; return nil, nil }
	for range 2 {
		if e := s.sync(t.Context(), c); e != nil {
			t.Fatal(e)
		}
	}
	main, _, e := Keys(t.Context(), s.db)
	if e != nil || len(main) != 1 || main[0] != key || searches != 0 {
		t.Fatal(main, e, searches)
	}
	clear(idx)
	if e := s.sync(t.Context(), c); e != nil {
		t.Fatal(e)
	}
	main, _, e = Keys(t.Context(), s.db)
	if e != nil || len(main) != 0 || searches != 1 {
		t.Fatal(main, e, searches)
	}
}

func TestDispatchClientsAndSettings(t *testing.T) {
	s, _ := fixture(t)
	cfg := pseenv.Snapshot()
	key := strings.Repeat("d", 32)
	cfg["PSE_REQUESTS_DISPATCH"] = key
	defer pseenv.Replace(cfg)()
	h := s.Dispatch(nil)
	call := func(method, path, header, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, DispatchPath+path, strings.NewReader(body))
		if header != "" {
			r.Header.Set("X-Api-Key", header)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("status %d, want %d", w.Code, want)
		}
		return w.Body.String()
	}
	for _, kind := range []string{"radarr", "sonarr"} {
		path := kind + "/api/v3/queue"
		for _, body := range []string{call("GET", path, key, "", 200), call("GET", path+"?apikey="+key, "", "", 200)} {
			if !strings.Contains(body, `"records":[]`) || !strings.Contains(body, `"totalRecords":0`) {
				t.Fatal(body)
			}
		}
		call("GET", path+"?apikey=invalid", key, "", 404)
		call("GET", path+"?apikey=invalid", "", "", 404)
	}
	path := "radarr/api/v3/movie"
	call("POST", path+"?apikey="+key, "", `{"title":"Test","tmdbId":123,"qualityProfileId":1}`, 200)
	cfg["PSE_REQUESTS_MIN"] = "4"
	cfg["PSE_REQUESTS_KEY"] = "new-key"
	defer pseenv.Replace(cfg)()
	call("GET", path+"/123", key, "", 200)
	cfg["PSE_REQUESTS_URL"] = "https://192.0.2.2"
	defer pseenv.Replace(cfg)()
	h = (&Service{db: s.db}).Dispatch(nil)
	call("GET", path, key, "", 404)
	call("POST", path, key, `{"title":"Test","tmdbId":123,"qualityProfileId":1}`, 404)
	rotated := strings.Repeat("e", 32)
	cfg["PSE_REQUESTS_DISPATCH"] = rotated
	defer pseenv.Replace(cfg)()
	call("GET", path, rotated, "", 200)
	call("GET", path+"/123", rotated, "", 404)
}

func TestPortalOnlyAndChangedTargets(t *testing.T) {
	s, c := fixture(t)
	r := movie(19)
	if err := s.reconcile(t.Context(), c, []Request{r}); err != nil {
		t.Fatal(err)
	}
	old := c
	old.Base = "https://192.0.2.2"
	other := r
	other.Media.TMDBID++
	for _, target := range []string{"", old.target(0, Link{}, r), c.target(0, Link{}, other), c.target(0, Link{}, r)} {
		w := httptest.NewRecorder()
		s.Admin(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"action":"retry","id":19,"target":"%s"}`, target))))
		if (w.Code == 200) != (target == c.target(0, Link{}, r)) {
			t.Fatal(w.Code)
		}
	}
	cfg := pseenv.Snapshot()
	cfg["PSE_REQUESTS_ON"] = "off"
	cfg["PSE_REQUESTS_CREATE"] = "on"
	defer pseenv.Replace(cfg)()
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("X-API-User") == "2" {
			return response(200, Account{ID: 2, Permissions: 32}), nil
		}
		return response(200, Account{ID: 1}), nil
	})}
	w := httptest.NewRecorder()
	s.Viewer(w, httptest.NewRequest("GET", "/", nil), 7)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"create":true`) || !strings.Contains(w.Body.String(), `"cards":[]`) || Load().Enabled {
		t.Fatal(w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	s.Viewer(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"mediaType":"movie","mediaId":123,"target":"%s"}`, c.target(7, Link{Remote: 3}, Request{})))), 7)
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
}

func TestUHDAndDuplicateSources(t *testing.T) {
	a := seerrcatalog.SearchStream{Title: "Alpha.2160p", Source: "a", InfoHash: "1", Languages: []string{"fr"}}
	b, d := a, a
	b.Source = "b"
	d.InfoHash = "2"
	d.Title = "Beta.4K"
	for _, streams := range [][]seerrcatalog.SearchStream{{a, b, d}, {b, a, d}} {
		for _, four := range []bool{false, true} {
			got := assess(Config{Minimum: 2, Providers: 2}, Evidence{}, seerrcatalog.Result{Streams: streams}, four, 1)
			if got.Language != "VF" || got.Releases != 2 || got.Providers != 2 {
				t.Fatal(got)
			}
		}
	}
}

func TestEndpointUsesOnlyValidatedAddress(t *testing.T) {
	_, c := fixture(t)
	c.Base = "http://seerr.test:5055"
	var lookups atomic.Int32
	resolve := func(context.Context, string) ([]net.IPAddr, error) {
		ip := "10.0.0.4"
		if lookups.Add(1) > 1 {
			ip = "192.0.2.1"
		}
		return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
	}
	dialed := make(chan string, 2)
	tr := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, _ := net.SplitHostPort(addr)
		if net.ParseIP(host) == nil {
			ips, _ := resolve(ctx, host)
			addr = net.JoinHostPort(ips[0].IP.String(), port)
		}
		dialed <- addr
		return nil, io.EOF
	}}
	client := Client{Config: c, HTTP: &http.Client{Transport: tr}, lookup: resolve}
	if _, err := client.me(t.Context()); err == nil {
		t.Fatal("unexpected success")
	}
	select {
	case addr := <-dialed:
		if addr != "10.0.0.4:5055" || lookups.Load() != 1 {
			t.Fatal(addr, lookups.Load())
		}
	default:
		t.Fatal("no dial")
	}
}

func TestProxyPreservesRouteAndServerName(t *testing.T) {
	proxy, _ := url.Parse("http://proxy.test:3128")
	tr := &http.Transport{Proxy: func(r *http.Request) (*url.URL, error) {
		if r.URL.Hostname() != "seerr.test" {
			t.Fatal("proxy selection lost original host")
		}
		return proxy, nil
	}}
	ips := []net.IPAddr{{IP: net.ParseIP("10.0.0.4")}}
	for _, scheme := range []string{"http", "https"} {
		h := &http.Client{Transport: tr}
		r, _ := http.NewRequest("GET", scheme+"://seerr.test:5055", nil)
		err := pinEndpoint(h, r, ips)
		if scheme == "http" {
			if err == nil {
				t.Fatal("unverified forward proxy target")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		pinned := h.Transport.(*http.Transport)
		p, _ := pinned.Proxy(r)
		if p != proxy || r.URL.Host != "10.0.0.4:5055" || r.Host != "seerr.test:5055" || pinned.TLSClientConfig.ServerName != "seerr.test" {
			t.Fatal("lost route or identity")
		}
	}
}

func TestPortalWriteWithFailedVerification(t *testing.T) {
	for _, on := range []string{"on", "off"} {
		t.Run(on, func(t *testing.T) {
			s, _ := fixture(t)
			cfg := pseenv.Snapshot()
			cfg["PSE_REQUESTS_CREATE"] = "on"
			cfg["PSE_REQUESTS_ON"] = on
			defer pseenv.Replace(cfg)()
			writes := 0
			s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "/auth/me") {
					if req.Header.Get("X-Api-User") == "2" {
						return response(200, Account{ID: 2, Permissions: 32}), nil
					}
					return response(200, Account{ID: 1}), nil
				}
				if req.Method == "POST" {
					writes++
					return response(201, movie(19)), nil
				}
				return response(503, nil), nil
			})}
			w := httptest.NewRecorder()
			s.Viewer(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"mediaType":"movie","mediaId":123,"target":"%s"}`, Load().target(7, Link{Remote: 2}, Request{})))), 7)
			if w.Code != 202 || !strings.Contains(w.Body.String(), `"unconfirmed":true`) || writes != 1 || (len(s.wake) == 1) != (on == "on") {
				t.Fatal(w.Code, writes, len(s.wake))
			}
		})
	}
}

func TestPinnedDialReservesTimeForFallback(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	var calls []string
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	h := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		calls = append(calls, addr)
		if len(calls) == 1 {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return client, ctx.Err()
	}}}
	r, _ := http.NewRequest("GET", "https://seerr.test", nil)
	if err := pinEndpoint(h, r, []net.IPAddr{{IP: net.ParseIP("2001:db8::1")}, {IP: net.ParseIP("192.0.2.1")}}); err != nil {
		t.Fatal(err)
	}
	conn, err := h.Transport.(*http.Transport).DialContext(ctx, "tcp", "seerr.test:443")
	if err != nil || conn != client || len(calls) != 2 || calls[0] != "[2001:db8::1]:443" || calls[1] != "192.0.2.1:443" {
		t.Fatal(calls, err)
	}
}

func TestCachedSubtitlesSurviveBlockedDiscoveryAndUpgrade(t *testing.T) {
	s, c := fixture(t)
	now := time.Now().Unix()
	b := cycle{Client: Client{Config: c, HTTP: &http.Client{Transport: round(func(*http.Request) (*http.Response, error) {
		return response(200, map[string]any{"id": 123, "title": "Film", "externalIds": map[string]string{"imdbId": "tt1234567"}, "releaseDate": "2000-01-01"}), nil
	})}}, search: s.search, remaining: 2}
	releases := func(r core.SearchRequest, info core.ReleaseInfo) []core.Release {
		var list []core.Release
		for i := range 2 {
			list = append(list, core.Release{Name: fmt.Sprintf("Film.%d.1080p", i), TitleIDs: r.IDs, IndexerID: "index", InfoHash: fmt.Sprintf("%040x", i+1), Info: info})
		}
		return list
	}
	s.search.CachedReferences = func(_ context.Context, r core.SearchRequest) []core.Release {
		return releases(r, core.ReleaseInfo{Languages: []string{"en"}, SubtitleLanguages: []string{"fr"}})
	}
	calls := 0
	s.search.Search = func(_ context.Context, r core.SearchRequest) ([]core.Release, error) {
		calls++
		return releases(r, core.ReleaseInfo{Languages: []string{"fr"}}), nil
	}
	s.search.RequestContext = func(ctx context.Context) (context.Context, error) { return ctx, core.ErrBudgetExhausted }
	var j Job
	for i := range 2 {
		b.cache = map[string]Evidence{}
		j = Job{Request: movie(i + 1)}
		if err := b.check(t.Context(), &j, now); err != nil || j.State != "VOSTFR" || j.Next != now+int64(c.Hours)*3600 || j.Cached != 1 || j.Searches != 0 || calls != 0 || !b.cacheOnly {
			t.Fatal(j, err, calls)
		}
	}
	b.cacheOnly = false
	b.cache = map[string]Evidence{}
	s.search.RequestContext = nil
	if err := b.check(t.Context(), &j, j.Next); err != nil || j.State != "VF" || j.Next != 0 || j.Searches != 1 || calls != 1 {
		t.Fatal(j, err, calls)
	}
}

func TestRecreatedRequestDoesNotInheritConfirmation(t *testing.T) {
	s, c := fixture(t)
	r := movie(2)
	r.CreatedAt = "2026-01-01"
	if err := save(t.Context(), s.db, c, Job{Request: r, Manual: true, State: "VF"}); err != nil {
		t.Fatal(err)
	}
	r.CreatedAt = "2026-02-01"
	if err := s.reconcile(t.Context(), c, []Request{r}); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.jobs(t.Context(), c, 2)
	if err != nil || len(jobs) != 1 || jobs[0].Manual || jobs[0].State != "search" {
		t.Fatal("reused confirmation", err)
	}
}

func TestVerifySubmittedSeasons(t *testing.T) {
	s, c := fixture(t)
	r := movie(1)
	r.Type = "tv"
	r.Media.MediaType = "tv"
	r.Seasons = []RequestedSeason{{SeasonNumber: 2}, {SeasonNumber: 1}}
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/auth/me") {
			if req.Header.Get("X-Api-User") == "2" {
				return response(200, Account{ID: 2, Permissions: 32}), nil
			}
			return response(200, Account{ID: 1}), nil
		}
		return response(200, r), nil
	})}
	in := Create{Type: "tv", TMDB: 123, Seasons: []int{1, 2}}
	if _, err := s.submit(t.Context(), c, Link{Remote: 2}, in); err != nil {
		t.Fatal(err)
	}
	r.Seasons = r.Seasons[:1]
	if _, err := s.submit(t.Context(), c, Link{Remote: 2}, in); err != unconfirmed {
		t.Fatal("incomplete seasons reported as confirmed", err)
	}
}

func TestExpiredEpisodeDuringMetadataOutage(t *testing.T) {
	s, c := fixture(t)
	r := movie(7)
	r.Type = "tv"
	r.Media.MediaType = "tv"
	r.Seasons = []RequestedSeason{{SeasonNumber: 1}}
	j := Job{Request: r, Title: "Series", State: "VF", Total: 1, Ready: 1, Next: time.Now().Unix() + 3600, Checks: map[string]Evidence{"1/1": {Indexed: true, Language: "VF"}}}
	if err := save(t.Context(), s.db, c, j); err != nil {
		t.Fatal(err)
	}
	s.lookup = func(context.Context, []core.RatingKey) (Index, error) { return Index{}, nil }
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/request") {
			return response(200, map[string]any{"results": []Request{r}, "pageInfo": map[string]int{"results": 1}}), nil
		}
		return response(503, nil), nil
	})}
	if err := s.sync(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.jobs(t.Context(), c, 2)
	if err != nil || len(jobs) != 1 || jobs[0].State == "VF" || jobs[0].Ready != 0 {
		t.Fatal("expired episode still available", err)
	}
}

func TestPortalEnforcesMediaAndQualityPermissions(t *testing.T) {
	s, c := fixture(t)
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" {
			t.Fatal("request sent without permission")
		}
		if req.Header.Get("X-Api-User") == "2" {
			return response(200, Account{ID: 2, Permissions: 262144}), nil
		}
		return response(200, Account{ID: 1}), nil
	})}
	for _, in := range []Create{{Type: "movie", TMDB: 123, Four: true}, {Type: "tv", TMDB: 123, Seasons: []int{1}}} {
		if _, err := s.submit(t.Context(), c, Link{Remote: 2}, in); err != invalid {
			t.Fatal(err)
		}
	}
}

func TestSeerrNGSelectedEpisodes(t *testing.T) {
	s, c := fixture(t)
	r := movie(19)
	r.Type = "tv"
	r.Media.MediaType = "tv"
	if err := json.Unmarshal([]byte(`{"seasons":[{"seasonNumber":1,"episodeNumbers":[2]},{"seasonNumber":2,"status":3}]}`), &r); err != nil {
		t.Fatal(err)
	}
	b := cycle{Client: Client{Config: c, HTTP: &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/v1/tv/123":
			return response(200, map[string]any{"id": 123, "name": "Series", "status": "Ended", "seasons": []any{map[string]int{"seasonNumber": 1, "episodeCount": 2}}}), nil
		case "/api/v1/tv/123/season/1":
			return response(200, map[string]any{"episodes": []any{map[string]any{"seasonNumber": 1, "episodeNumber": 1, "airDate": "2000-01-01"}, map[string]any{"seasonNumber": 1, "episodeNumber": 2, "airDate": "2000-01-02"}}}), nil
		default:
			t.Fatal("unexpected lookup")
			return nil, invalid
		}
	})}}, search: s.search, remaining: 2, index: Index{{Key: core.ShowKey(123), Season: 1, Episode: 2}: {State: "VF"}}}
	j := Job{Request: r}
	if err := b.check(t.Context(), &j, time.Now().Unix()); err != nil || j.Total != 1 || j.Ready != 1 || j.State != "partial" || len(j.Checks) != 1 {
		t.Fatal("wrong selection", err, j.Total, j.Ready, j.State)
	}
	if err := save(t.Context(), s.db, c, j); err != nil {
		t.Fatal(err)
	}
	old := c.target(0, Link{}, r)
	if err := json.Unmarshal([]byte(`{"seasons":[{"seasonNumber":1,"episodeNumbers":[1]}]}`), &r); err != nil {
		t.Fatal(err)
	}
	if c.target(0, Link{}, r) == old {
		t.Fatal("action reused after selection changed")
	}
	if err := s.reconcile(t.Context(), c, []Request{r}); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.jobs(t.Context(), c, 0)
	if err != nil || len(jobs) != 1 || jobs[0].Ready != 0 {
		t.Fatal("previous episode retained", err)
	}
}

func TestPublishChecksIdentityAndLegacyMode(t *testing.T) {
	s, _ := fixture(t)
	cfg := pseenv.Snapshot()
	cfg["PSE_REQUESTS_PUBLISH"] = "on"
	defer pseenv.Replace(cfg)()
	c := Load()
	r := movie(19)
	r.CreatedAt = "2026-01-01"
	current := r
	writes := 0
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if req.Method == "POST" {
			writes++
			current.Media.Status = 5
			current.Status = 5
			if writes == 1 {
				current.CreatedAt = "2026-01-02"
			}
			return response(200, map[string]int64{"id": r.Media.ID}), nil
		}
		return response(200, current), nil
	})}
	cl := Client{Config: c, HTTP: s.http}
	j := Job{Request: r, State: "VF"}
	cfg["PSE_SEERRCATALOG"] = "on"
	restore := pseenv.Replace(cfg)
	err := cl.publish(t.Context(), &j, "available")
	restore()
	if err == nil || writes != 0 {
		t.Fatal("legacy writer ignored", err, writes)
	}
	if err := cl.publish(t.Context(), &j, "available"); err == nil || j.Request.Status == 5 {
		t.Fatal("replacement confirmed")
	}
	current = r
	if err := cl.publish(t.Context(), &j, "available"); err != nil || j.Request.Status != 5 || writes != 2 {
		t.Fatal("confirmation failed", err, writes)
	}
}
