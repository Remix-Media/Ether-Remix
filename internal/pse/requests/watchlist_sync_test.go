package requests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func watchlistFixture(t *testing.T) (*Service, Config, Requester, Requester) {
	t.Helper()
	s, c := fixture(t)
	ctx := t.Context()
	if _, err := s.db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS pse_theme_libraries(content_mode TEXT,visibility_json TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS catalog_titles(key BIGINT PRIMARY KEY,type TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO catalog_titles(key,type) VALUES(?,'movie'),(?,'movie'),(?,'show')", core.MovieKey(1), core.MovieKey(2), core.ShowKey(1)); err != nil {
		t.Fatal(err)
	}
	return s, c, Requester{ID: 1, Server: c.dispatchScope()}, Requester{ID: 2, Server: c.dispatchScope()}
}

func TestWatchlistMirrorAndPreview(t *testing.T) {
	s, c, a, b := watchlistFixture(t)
	ctx := t.Context()
	mode := 200
	var read []int
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("X-Api-Key") != c.Key {
			t.Fatal("unexpected write or credentials")
		}
		path := strings.TrimPrefix(req.URL.Path, "/api/v1/user/")
		id, err := strconv.Atoi(strings.TrimSuffix(path, "/watchlist"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(path, "/watchlist") {
			return response(200, Account{ID: int64(id), Disabled: id == 1 && mode == 403}), nil
		}
		read = append(read, id)
		results := []any{map[string]any{"tmdbId": 1, "mediaType": "movie"}}
		if id == 1 {
			if mode >= 400 {
				return response(mode, nil), nil
			}
			results = append(results, map[string]any{"tmdbId": 2, "mediaType": "movie"}, map[string]any{"tmdbId": 1, "mediaType": "tv"}, map[string]any{"tmdbId": 8, "mediaType": "movie"})
			if mode == 204 {
				results = []any{}
			}
		}
		total := len(results)
		if id == 1 && mode == 206 {
			total++
		}
		return response(200, map[string]any{"totalPages": 1, "page": 1, "totalResults": total, "results": results}), nil
	})}
	want := []core.RatingKey{core.MovieKey(1), core.MovieKey(2), core.ShowKey(1)}
	check := func(r Requester, expected []core.RatingKey) {
		t.Helper()
		got, err := r.WatchlistKeys(ctx, s.db, "mixed")
		if err != nil || !slices.Equal(got, expected) {
			t.Fatalf("owner %d got %v want %v err %v", r.ID, got, expected, err)
		}
	}
	preview, err := s.PreviewWatchlist(ctx, a, "movie")
	if err != nil || len(preview) != 2 {
		t.Fatal(preview, err)
	}
	check(a, nil)
	if a.WatchlistStatus(ctx, s.db).LastSync != 0 {
		t.Fatal("preview was persisted")
	}
	sources := []Requester{a, b, a, {ID: 2, Server: strings.Repeat("a", 64)}}
	changes := 0
	sync := func(failure bool) {
		t.Helper()
		read = nil
		delay, err := s.syncWatchlists(ctx, c, func() []Requester { return sources }, func() { changes++ })
		if (err != nil) != failure || (delay > 0) != (mode == 429) {
			t.Fatalf("mode %d: %s %v", mode, delay, err)
		}
	}
	sync(false)
	if !slices.Equal(read, []int{1, 2}) || changes != 2 {
		t.Fatal(read, changes)
	}
	check(a, want)
	check(b, want[:1])
	sync(false)
	if changes != 2 {
		t.Fatal("unchanged list invalidated grants")
	}
	if status := a.WatchlistStatus(ctx, s.db); status.Error != "" || status.LastSync == 0 {
		t.Fatal(status)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO catalog_titles(key,type) VALUES(?,'movie')", core.MovieKey(8)); err != nil {
		t.Fatal(err)
	}
	want = append(want, core.MovieKey(8))
	check(a, want)
	for _, code := range []int{503, 429, 206, 503, 403, 404} {
		mode = code
		sync(true)
		if a.WatchlistStatus(ctx, s.db).Error == "" {
			t.Fatal("missing failure status")
		}
		if code == 429 && len(read) != 1 {
			t.Fatal("continued after rate limit")
		}
		if changes == 2 {
			check(a, want)
		} else {
			check(a, nil)
		}
		check(b, want[:1])
	}
	if changes != 3 {
		t.Fatal("restricted list not hidden", changes)
	}
	mode = 200
	sync(false)
	check(a, want)
	mode = 204
	sync(false)
	check(a, nil)
	check(b, want[:1])
	sources = nil
	sync(false)
	check(b, nil)
	if len(read) > 0 || b.WatchlistStatus(ctx, s.db).LastSync != 0 {
		t.Fatal("orphaned watchlist")
	}
}

func TestWatchlistScopeAndConcurrentEdit(t *testing.T) {
	s, c, a, _ := watchlistFixture(t)
	ctx := t.Context()
	keys := []core.RatingKey{core.MovieKey(1)}
	for i := int64(10); i <= 416; i++ {
		keys = append(keys, core.MovieKey(i))
	}
	if changed, err := s.saveWatchlist(ctx, c, a, "", keys, nil); err != nil || !changed {
		t.Fatal(changed, err)
	}
	for _, env := range []map[string]string{
		{"PSE_REQUESTS_ON": "off", "PSE_REQUESTS_KEY": c.Key, "PSE_REQUESTS_URL": c.Base},
		{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_KEY": "other", "PSE_REQUESTS_URL": c.Base},
		{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_KEY": c.Key, "PSE_REQUESTS_URL": c.Base + "/other"},
	} {
		restore := pseenv.Replace(env)
		got, err := a.WatchlistKeys(ctx, s.db, "movie")
		restore()
		if err != nil || len(got) > 0 {
			t.Fatal(got, err)
		}
	}
	// A removed binding must not publish the stale response.
	active := []Requester{a}
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/watchlist") {
			active = nil
			return response(200, map[string]any{"page": 1, "totalPages": 1, "totalResults": 0, "results": []any{}}), nil
		}
		return response(200, Account{ID: 1}), nil
	})}
	_, err := s.syncWatchlists(ctx, c, func() []Requester { return active }, func() { t.Fatal("stale response committed") })
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM pse_seerr_watchlist_items").Scan(&count); err != nil || count != len(keys) {
		t.Fatal(count, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.saveWatchlist(canceled, c, a, "", nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestWatchlistConfigChangedDuringRead(t *testing.T) {
	s, c, a, _ := watchlistFixture(t)
	ctx := t.Context()
	if _, err := s.saveWatchlist(ctx, c, a, "", []core.RatingKey{core.MovieKey(1)}, nil); err != nil {
		t.Fatal(err)
	}
	// Hold the only connection until WatchlistKeys has captured its config.
	s.db.SetMaxOpenConns(1)
	conn, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	waiting := s.db.Stats().WaitCount
	done := make(chan error, 1)
	go func() {
		_, err := a.WatchlistKeys(ctx, s.db, "movie")
		done <- err
	}()
	deadline := time.Now().Add(3 * time.Second)
	for s.db.Stats().WaitCount == waiting {
		if time.Now().After(deadline) {
			t.Fatal("watchlist read did not wait for the connection")
		}
		time.Sleep(time.Millisecond)
	}
	env := pseenv.Snapshot()
	env["PSE_REQUESTS_MINUTES"] = strconv.Itoa(c.Minutes%1440 + 1)
	restore := pseenv.Replace(env)
	defer restore()
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, invalid) {
		t.Fatalf("configuration change treated as a successful read: %v", err)
	}
}

func TestWatchlistWorkerStartup(t *testing.T) {
	s, _, a, _ := watchlistFixture(t)
	s.watchWake = make(chan struct{}, 1)
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/watchlist") {
			return response(200, map[string]any{"page": 1, "totalPages": 1, "totalResults": 1, "results": []any{map[string]any{"mediaType": "movie", "tmdbId": 1}}}), nil
		}
		return response(200, Account{ID: 1}), nil
	})}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	signal := make(chan string, 2)
	go func() {
		defer close(done)
		s.RunWatchlists(ctx, func() []Requester { return []Requester{a} }, func() { signal <- "changed" }, func(err error) { signal <- fmt.Sprint(err) })
	}()
	select {
	case msg := <-signal:
		if msg != "changed" {
			t.Fatal(msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no initial sync")
	}
}

func TestWatchlistPruneReselectedAccount(t *testing.T) {
	s, c, a, b := watchlistFixture(t)
	ctx := t.Context()
	want := []core.RatingKey{core.MovieKey(1)}
	if _, err := s.saveWatchlist(ctx, c, a, "", want, nil); err != nil {
		t.Fatal(err)
	}
	owners := []int64{b.ID} // captured while a had no library
	visibility := fmt.Sprintf(`{"watchlist":{"id":%d,"server":"%s"}}`, a.ID, a.Server)
	if _, err := s.db.ExecContext(ctx, "INSERT INTO pse_theme_libraries(content_mode,visibility_json) VALUES('seerrWatchlist',?)", visibility); err != nil {
		t.Fatal(err)
	}
	if pruned, err := s.pruneWatchlists(ctx, c, owners); err != nil || pruned {
		t.Fatal("stale prune", pruned, err)
	}
	keys, err := a.WatchlistKeys(ctx, s.db, "movie")
	if err != nil || !slices.Equal(keys, want) || a.WatchlistStatus(ctx, s.db).LastSync == 0 {
		t.Fatal("lost reselected mirror", keys, err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM pse_theme_libraries"); err != nil {
		t.Fatal(err)
	}
	if pruned, err := s.pruneWatchlists(ctx, c, owners); err != nil || !pruned {
		t.Fatal("orphan was not pruned", pruned, err)
	}
}

func TestWatchlistInterruptedPassResumesWithNextAccount(t *testing.T) {
	s, c, a, b := watchlistFixture(t)
	var cancel context.CancelFunc
	selected := func() []Requester { return []Requester{a, b} }
	var reads []int64
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/v1/user/1":
			reads = append(reads, 1)
			return response(200, Account{ID: 1}), nil
		case "/api/v1/user/1/watchlist":
			cancel()
			return nil, req.Context().Err()
		case "/api/v1/user/2":
			reads = append(reads, 2)
			return response(200, Account{ID: 2}), nil
		case "/api/v1/user/2/watchlist":
			return response(200, map[string]any{"page": 1, "totalPages": 1, "totalResults": 1, "results": []any{map[string]any{"mediaType": "movie", "tmdbId": 2}}}), nil
		default:
			t.Fatal("unexpected request", req.URL.Path)
			return nil, invalid
		}
	})}
	for range 2 {
		ctx, stop := context.WithCancel(t.Context())
		cancel = stop
		_, err := s.syncWatchlists(ctx, c, selected, func() {})
		stop()
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	if !slices.Equal(reads, []int64{1, 2, 1}) {
		t.Fatal(reads)
	}
	if keys, err := b.WatchlistKeys(t.Context(), s.db, "movie"); err != nil || !slices.Equal(keys, []core.RatingKey{core.MovieKey(2)}) {
		t.Fatal(keys, err)
	}
}

func TestWatchlistRateLimitResumesWithNextAccount(t *testing.T) {
	s, c, a, b := watchlistFixture(t)
	ctx := t.Context()
	var reads []int64
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/v1/user/1":
			reads = append(reads, 1)
			resp := response(429, nil)
			resp.Header = http.Header{"Retry-After": {"120"}}
			return resp, nil
		case "/api/v1/user/2":
			reads = append(reads, 2)
			return response(200, Account{ID: 2}), nil
		case "/api/v1/user/2/watchlist":
			return response(200, map[string]any{"page": 1, "totalPages": 1, "totalResults": 1, "results": []any{map[string]any{"mediaType": "movie", "tmdbId": 2}}}), nil
		default:
			t.Fatal("unexpected request", req.URL.Path)
			return nil, invalid
		}
	})}
	for _, want := range [][]int64{{1}, {2, 1}, {2, 1}} {
		reads = nil
		delay, err := s.syncWatchlists(ctx, c, func() []Requester { return []Requester{a, b} }, func() {})
		if err == nil || delay != 120*time.Second || !slices.Equal(reads, want) {
			t.Fatal(reads, delay, err)
		}
	}
	if keys, err := b.WatchlistKeys(ctx, s.db, "movie"); err != nil || !slices.Equal(keys, []core.RatingKey{core.MovieKey(2)}) {
		t.Fatal(keys, err)
	}
}

func TestWatchlistConcurrentDenial(t *testing.T) {
	s, c, a, _ := watchlistFixture(t)
	if store.DialectOf(s.db) != store.Postgres {
		t.Skip("requires concurrent PostgreSQL transactions")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	keys := []core.RatingKey{core.MovieKey(1)}
	if _, err := s.saveWatchlist(ctx, c, a, "", keys, nil); err != nil {
		t.Fatal(err)
	}
	seen, err := s.watchlistRevision(ctx, c, a)
	if err != nil {
		t.Fatal(err)
	}
	// Hold a denial open until a second node tries to save a temporary error.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	scope := c.watchlistScope()
	if err := store.LockKey(ctx, store.Postgres, tx, watchlistLockKey(scope, a.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE pse_seerr_watchlists SET hidden=1,revision='denied' WHERE scope=? AND owner=?", scope, a.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.saveWatchlist(ctx, c, a, seen, nil, Failure{Code: http.StatusServiceUnavailable})
		done <- err
	}()
	for {
		var blocked bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM pg_locks WHERE NOT granted
			AND pg_backend_pid()=ANY(pg_blocking_pids(pid)))`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case err := <-done:
			t.Fatal("save did not wait for the denial", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got, err := a.WatchlistKeys(ctx, s.db, "movie"); err != nil || len(got) != 0 {
		t.Fatal("temporary error exposed a denied watchlist", got, err)
	}
	if changed, err := s.saveWatchlist(ctx, c, a, "denied", keys, nil); err != nil || !changed {
		t.Fatal("complete read did not restore the list", changed, err)
	}
}

func TestWatchlistStaleSuccessAfterDenial(t *testing.T) {
	s, c, a, _ := watchlistFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	selected := func() []Requester { return []Requester{a} }
	deny := true
	s.http = &http.Client{Transport: round(func(req *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(req.URL.Path, "/watchlist") {
			return response(200, Account{ID: a.ID}), nil
		}
		if deny {
			// A second node commits a denial while this response is in flight.
			if _, err := s.saveWatchlist(ctx, c, a, "", nil, Failure{Code: http.StatusForbidden}); err != nil {
				return nil, err
			}
		}
		return response(200, map[string]any{"page": 1, "totalPages": 1, "totalResults": 1, "results": []any{map[string]any{"mediaType": "movie", "tmdbId": 1}}}), nil
	})}
	changes := 0
	sync := func() {
		t.Helper()
		if _, err := s.syncWatchlists(ctx, c, selected, func() { changes++ }); err != nil {
			t.Fatal(err)
		}
	}
	// A repeated denial must invalidate the read even when already hidden.
	for range 2 {
		sync()
		if got, err := a.WatchlistKeys(ctx, s.db, "movie"); err != nil || len(got) != 0 || changes != 0 {
			t.Fatal("stale response exposed a denied list", got, changes, err)
		}
		if status := a.WatchlistStatus(ctx, s.db); status.Error == "" || status.LastSync != 0 {
			t.Fatal("stale response replaced the denial", status)
		}
	}
	deny = false
	sync()
	if got, err := a.WatchlistKeys(ctx, s.db, "movie"); err != nil || !slices.Equal(got, []core.RatingKey{core.MovieKey(1)}) || changes != 1 {
		t.Fatal("fresh read did not restore the list", got, changes, err)
	}
}
