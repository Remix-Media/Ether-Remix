package themes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

const watchlistBase = "https://seerrng.example.invalid"

func watchlistLibrary(owner int64, typ string) Library {
	return Library{
		Name: fmt.Sprintf("Suivi %d", owner), ContentMode: ContentSeerrWatchlist, Type: typ,
		Users: &core.UserTargets{IDs: []int64{17}},
		Visibility: &VisibilityPolicy{Default: "show", Watchlist: &requests.Requester{
			ID: owner, Server: fmt.Sprintf("%x", sha256.Sum256([]byte(watchlistBase))),
		}},
	}
}

func watchlistFixture(t *testing.T) (*Service, *fakeCols) {
	t.Helper()
	t.Cleanup(pseenv.Replace(map[string]string{
		"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": watchlistBase, "PSE_REQUESTS_KEY": "fixture",
	}))
	s, cols := newTest(t)
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles(key BIGINT PRIMARY KEY,type TEXT,year INTEGER)`); err != nil {
		t.Fatal(err)
	}
	a, b, c, show := core.MovieKey(1), core.MovieKey(2), core.MovieKey(3), core.ShowKey(4)
	if _, err := s.db.Exec(`INSERT INTO catalog_titles(key,type,year) VALUES
		(?,'movie',1990),(?,'movie',2020),(?,'movie',2010),(?,'show',2022)`, a, b, c, show); err != nil {
		t.Fatal(err)
	}
	scope := fmt.Sprintf("%x", sha256.Sum256([]byte(watchlistBase+"\x00fixture")))
	for owner, keys := range map[int][]core.RatingKey{7: {b, show, a, core.MovieKey(8)}, 8: {c, b}} {
		if _, err := s.db.Exec(`INSERT INTO pse_seerr_watchlists(scope,owner,last_sync) VALUES(?,?,1)`, scope, owner); err != nil {
			t.Fatal(err)
		}
		for i, k := range keys {
			if _, err := s.db.Exec(`INSERT INTO pse_seerr_watchlist_items(scope,owner,title_key,position) VALUES(?,?,?,?)`, scope, owner, k, i); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s, cols
}

func TestWatchlistResyncOnRebinding(t *testing.T) {
	s, _ := watchlistFixture(t)
	ctx := t.Context()
	wakes := 0
	s.SetWatchlistWake(func() {
		wakes++
		if len(s.WatchlistAccounts()) > 1 {
			t.Fatal("unexpected binding")
		}
	})
	l, err := s.Create(ctx, watchlistLibrary(7, TypeMovie))
	if err != nil || wakes != 1 {
		t.Fatal(wakes, err)
	}
	l.Name = "Films"
	if _, err := s.Update(ctx, l); err != nil || wakes != 1 {
		t.Fatal("renaming should not refresh accounts", wakes, err)
	}
	l.Visibility.Watchlist.ID = 8
	if _, err := s.Update(ctx, l); err != nil || wakes != 2 || s.WatchlistAccounts()[0].ID != 8 {
		t.Fatal(wakes, err)
	}
	if err := s.Delete(ctx, l.ID); err != nil || wakes != 3 || len(s.WatchlistAccounts()) != 0 {
		t.Fatal(wakes, err)
	}
}

func TestWatchlistProfileAndDynamicGrants(t *testing.T) {
	s, cols := watchlistFixture(t)
	ctx := t.Context()
	for _, l := range []Library{watchlistLibrary(7, TypeMixed), watchlistLibrary(8, TypeMovie)} {
		if _, err := s.Create(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if len(cols.created) != 0 || s.Libraries()[0].Visibility.Rules == nil {
		t.Fatal("expected independent libraries and a non-null editor rule list")
	}
	parts := s.Themes()
	if len(parts) != 3 || parts[0].Section != 5101 || parts[1].Section != 5201 || parts[2].Section != 5102 {
		t.Fatal(parts)
	}
	a, b, c, show := core.MovieKey(1), core.MovieKey(2), core.MovieKey(3), core.ShowKey(4)
	viewer := &core.User{ID: 17, AllowedLibraries: []core.LibraryID{5101}}
	other := &core.User{ID: 18, AllowedLibraries: []core.LibraryID{5101}}
	for i, want := range [][]core.RatingKey{{b, a}, {show}, {c, b}} {
		th := parts[i]
		if len(th.Rows) != 0 || !th.HideSourceCollections || !th.DynamicGrants || !th.VisibleTo(viewer) || th.VisibleTo(other) || th.VisibleTo(nil) {
			t.Fatalf("unexpected sharing of section %d", th.Section)
		}
		if got := frontend.PSEThemeKeys(ctx, s, th, viewer); !slices.Equal(got, want) {
			t.Fatalf("section %d got %v, want %v", th.Section, got, want)
		}
		if got := frontend.PSEThemeKeys(ctx, s, th, other); len(got) != 0 {
			t.Fatal("account exposed to an unauthorized viewer", got)
		}
		if got := frontend.PSEThemeRowKeys(ctx, s, th, "1", viewer); len(got) != 0 {
			t.Fatal("unrelated collection accepted", got)
		}
	}
	previous := frontend.CurrentPSEThemes()
	frontend.SetPSEThemes(s)
	defer frontend.SetPSEThemes(previous)
	if !frontend.PSEThemeGrant(viewer, &core.Title{Key: a}) || !frontend.PSEThemeGrant(viewer, &core.Title{ShowKey: show}) ||
		frontend.PSEThemeGrant(viewer, &core.Title{Key: c}) || frontend.PSEThemeGrant(other, &core.Title{Key: b}) {
		t.Fatal("incorrect viewer or account grants")
	}
	if _, err := s.db.Exec("DELETE FROM pse_seerr_watchlist_items WHERE owner=7 AND title_key=?", b); err != nil {
		t.Fatal(err)
	}
	if frontend.PSEThemeGrant(viewer, &core.Title{Key: b}) {
		t.Fatal("removed title still granted through the other watchlist")
	}
	if _, err := s.db.Exec("UPDATE pse_seerr_watchlists SET hidden=1 WHERE owner=7"); err != nil {
		t.Fatal(err)
	}
	if frontend.PSEThemeGrant(viewer, &core.Title{Key: a}) || len(parts[0].LibraryKeys(ctx)) != 0 || len(parts[2].LibraryKeys(ctx)) != 2 {
		t.Fatal("hidden account affected the wrong list")
	}
	if _, err := s.db.Exec("UPDATE pse_seerr_watchlists SET hidden=0 WHERE owner=7"); err != nil {
		t.Fatal(err)
	}
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": watchlistBase + "/new", "PSE_REQUESTS_KEY": "fixture"})()
	if parts[0].VisibleTo(viewer) || len(parts[0].LibraryKeys(ctx)) != 0 || frontend.PSEThemeGrant(viewer, &core.Title{Key: a}) {
		t.Fatal("server change left the original list accessible")
	}
}

func TestWatchlistEditingAndModeChanges(t *testing.T) {
	s, _ := watchlistFixture(t)
	ctx := t.Context()
	original, err := s.Create(ctx, Library{Name: "Collection", Type: TypeMixed, Collections: []string{"1"}, Preset: "anime"})
	if err != nil {
		t.Fatal(err)
	}
	next := watchlistLibrary(7, TypeMixed)
	next.ID, next.Users = original.ID, nil
	if _, err := s.Update(ctx, next); !errors.Is(err, ErrInvalid) {
		t.Fatal("inherited implicit sharing", err)
	}
	all := core.AllUsers()
	next.Users = &all
	if _, err := s.Update(ctx, next); err != nil {
		t.Fatal(err)
	}
	if l := s.Libraries()[0]; l.Preset != "" || len(l.Collections) != 0 || !l.Users.All {
		t.Fatal(l)
	}
	if _, err := s.Update(ctx, Library{ID: original.ID, Name: "Renamed", Type: TypeMixed}); err != nil {
		t.Fatal(err)
	}
	old := s.Themes()[0]
	if !old.VisibleTo(&core.User{ID: 18}) || len(old.LibraryKeys(ctx)) != 2 {
		t.Fatal("legacy rename lost the list")
	}
	next = watchlistLibrary(8, TypeMovie)
	next.ID, next.Users = original.ID, nil
	if _, err := s.Update(ctx, next); !errors.Is(err, ErrInvalid) {
		t.Fatal("changed the account without selecting viewers", err)
	}
	next.Users = &core.UserTargets{IDs: []int64{18}}
	if _, err := s.Update(ctx, next); err != nil {
		t.Fatal(err)
	}
	if old.VisibleTo(&core.User{ID: 18}) || len(old.LibraryKeys(ctx)) != 0 {
		t.Fatal("old section still grants access")
	}
	if th := s.Themes(); len(th) != 1 || th[0].VisibleTo(&core.User{ID: 17}) ||
		!slices.Equal(th[0].LibraryKeys(ctx), []core.RatingKey{core.MovieKey(3), core.MovieKey(2)}) {
		t.Fatal(th)
	}
	next.Type = TypeShow
	if _, err := s.Update(ctx, next); err != nil {
		t.Fatal(err)
	}
	if th := s.Themes(); len(th) != 1 || th[0].Type != core.TypeShow || len(th[0].LibraryKeys(ctx)) != 0 {
		t.Fatal("movies in a show-only library")
	}
	next.ContentMode, next.Visibility, next.Collections = ContentCollections, nil, []string{"1"}
	if _, err := s.Update(ctx, next); err != nil {
		t.Fatal(err)
	}
	if l := s.Libraries()[0]; l.Visibility != nil && l.Visibility.Watchlist != nil || s.Themes()[0].LibraryKeys != nil {
		t.Fatal("watchlist survived a mode change")
	}
}

func TestWatchlistDoesNotFallBackToCollections(t *testing.T) {
	s, _ := watchlistFixture(t)
	ctx := t.Context()
	l := watchlistLibrary(7, TypeMovie)
	l.AllLanguages = true
	if _, err := s.Create(ctx, l); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE pse_theme_libraries SET content_mode='collections', collections='["1"]'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	th := s.Themes()[0]
	if th.VisibleTo(&core.User{ID: 17}) || len(th.Rows) != 0 || len(s.AllKeys(ctx, core.TypeMovie)) != 0 ||
		len(s.ExemptKeys(ctx)) != 0 || s.LangFreeCollection("1") {
		t.Fatal("inconsistent mode granted access to an unrelated collection")
	}
}

func TestWatchlistIndexingAndRules(t *testing.T) {
	s, _ := watchlistFixture(t)
	ctx := t.Context()
	s.cols = nil // an independent library does not need a collection service
	l := watchlistLibrary(7, TypeMixed)
	l.Visibility.Rules, l.AllLanguages = yearPolicy().Rules, true
	l, err := s.Create(ctx, l)
	if err != nil {
		t.Fatal(err)
	}
	want := []core.RatingKey{core.MovieKey(2), core.ShowKey(4)}
	if got, err := s.WatchlistKeys(ctx, l); err != nil || !slices.Equal(got, want) {
		t.Fatal(got, err)
	}
	if got := s.ExemptKeys(ctx); !slices.Equal(got, want) {
		t.Fatal("language exemptions", got)
	}
	for i, typ := range []core.MediaType{core.TypeMovie, core.TypeShow} {
		if got := s.AllKeys(ctx, typ); !slices.Equal(got, want[i:i+1]) {
			t.Fatal("discovery", got)
		}
	}
	target := Target{Kind: PriorityLibrary, ID: strconv.FormatInt(l.ID, 10)}
	if err := s.SetPriority(ctx, target.Kind, target.ID, 2); err != nil {
		t.Fatal(err)
	}
	if levels := s.PriorityLevels(ctx, core.TypeMovie); len(levels) != 1 || levels[want[0]] != 2 {
		t.Fatal(levels)
	}
	if got, err := s.SearchKeys(ctx, target); err != nil || !slices.Equal(got, want) {
		t.Fatal(got, err)
	}
	if err := s.SetSearchOff(ctx, target.Kind, target.ID, true); err != nil {
		t.Fatal(err)
	}
	if off, err := s.ExcludedKeys(ctx); err != nil || len(off) != 2 || !off[want[0]] || !off[want[1]] {
		t.Fatal(off, err)
	}
	old := s.Themes()[0]
	if err := s.Delete(ctx, l.ID); err != nil {
		t.Fatal(err)
	}
	if len(old.LibraryKeys(ctx)) != 0 || len(s.ExemptKeys(ctx)) != 0 || len(s.PriorityLevels(ctx, core.TypeMovie)) != 0 {
		t.Fatal("deleted list remained active")
	}
	if off, err := s.SearchOff(ctx); err != nil || len(off) != 0 {
		t.Fatal(off, err)
	}
}

func TestWatchlistPreviewAndValidation(t *testing.T) {
	s, cols := watchlistFixture(t)
	h := s.Handler(cols, nil)
	post := func(path string, l Library) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, bytes.NewReader(body)))
		return w
	}
	const preview = "/visibility/preview"
	draft := watchlistLibrary(7, TypeMixed)
	draft.Visibility.Rules = yearPolicy().Rules
	if w := post(preview, draft); w.Code != 503 {
		t.Fatal(w.Code, w.Body)
	}
	calls := 0
	s.SetWatchlistPreview(func(_ context.Context, r requests.Requester, typ string) ([]core.RatingKey, error) {
		calls++
		if r != *draft.Visibility.Watchlist || typ != TypeMixed {
			t.Fatal(r, typ)
		}
		return []core.RatingKey{core.MovieKey(1), core.ShowKey(4)}, nil
	})
	for name, mutate := range map[string]func(*Library){
		"missing":      func(l *Library) { l.Visibility = nil },
		"empty":        func(l *Library) { l.Visibility.Watchlist = nil },
		"zero":         func(l *Library) { l.Visibility.Watchlist.ID = 0 },
		"wrong server": func(l *Library) { l.Visibility.Watchlist.Server = strings.Repeat("a", 64) },
		"requester":    func(l *Library) { l.Visibility.Requester = l.Visibility.Watchlist },
		"collection":   func(l *Library) { l.Collections = []string{"1"} },
		"source":       func(l *Library) { l.SourceIDs = []string{"indexer:x"} },
		"preset":       func(l *Library) { l.Preset = "anime" },
		"alko":         func(l *Library) { l.ContentMode = ContentAlko },
		"legacy":       func(l *Library) { l.ContentMode, l.Collections = "", []string{"1"} },
	} {
		l := watchlistLibrary(7, TypeMixed)
		mutate(&l)
		for _, path := range []string{preview, "/"} {
			if w := post(path, l); w.Code != 400 {
				t.Fatalf("%s %s: %d %s", name, path, w.Code, w.Body)
			}
		}
	}
	for _, users := range []*core.UserTargets{nil, {}, {IDs: []int64{-1}}} {
		draft.Users = users
		if w := post("/", draft); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	draft.Users = nil
	emptyChoice := fmt.Sprintf(`{"name":"Suivi","type":"movie","contentMode":"seerrWatchlist","visibility":%s,"users":""}`, visibilityJSON(draft.Visibility))
	empty := httptest.NewRecorder()
	h.ServeHTTP(empty, httptest.NewRequest("POST", "/", strings.NewReader(emptyChoice)))
	if empty.Code != 400 {
		t.Fatal("empty sharing treated as all viewers", empty.Code)
	}
	w := post(preview, draft)
	var result struct{ Total, Visible, Hidden int }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != 2 || result.Visible != 1 || result.Hidden != 1 || calls != 1 {
		t.Fatal(w.Code, w.Body, calls)
	}
	s.SetWatchlistPreview(func(context.Context, requests.Requester, string) ([]core.RatingKey, error) {
		return nil, errors.New("private upstream error")
	})
	if w := post(preview, draft); w.Code != 502 || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Code, w.Body)
	}
	if len(s.Libraries()) != 0 || len(cols.created) != 0 {
		t.Fatal("preview or invalid input wrote a draft")
	}
	all := core.AllUsers()
	draft.Users = &all
	if w := post("/", draft); w.Code != 200 || !strings.Contains(w.Body.String(), `"users":"all"`) {
		t.Fatal("explicit sharing rejected", w.Code, w.Body)
	}
	draft.Users = &core.UserTargets{}
	body, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("PUT", "/1", bytes.NewReader(body)))
	if w.Code != 200 || s.Themes()[0].VisibleTo(&core.User{ID: 17}) {
		t.Fatal("could not hide an existing list", w.Code, w.Body)
	}
}
