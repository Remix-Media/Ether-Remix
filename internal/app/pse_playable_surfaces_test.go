package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/personalize"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
)

// Parcourt les écrans Plex, Jellyfin, Emby et Stremio comme une application, avec « lisible uniquement » :
// aucun titre sans fichier connu ne doit apparaître.
func TestPlayableOnlyHidesUnreadableTitlesOnAppScreens(t *testing.T) {
	a := setupTestAppOwner(t)
	t.Cleanup(releasedb.OverridePlayable(releasedb.NewPlayable(1, "", false)))
	ctx := t.Context()
	day := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	var keys []string
	for i := int64(1); i <= 60; i++ {
		// Les titres sans fichier sont les plus populaires et les plus récents :
		// ils passeraient en tête de toute rangée qui oublie le filtre.
		hidden := i <= 30
		name := fmt.Sprintf("VISIBLE-%02d", i)
		if hidden {
			name = fmt.Sprintf("MASQUE-%02d", i)
		}
		released := day.AddDate(0, 0, int(61-i))
		title := core.Title{Key: core.MovieKey(i), IDs: core.IDs{TMDB: i}, Type: core.TypeMovie, Title: name, Language: "fr",
			Genres: []string{"Opera"}, Studios: []string{"Studio Test"}, Year: released.Year(), Released: released, HomeReleased: released,
			Runtime: 90 * time.Minute, VoteCount: 6000, Rating: 8, Popularity: float64(100 - i), PosterPath: "/p.jpg", BackdropPath: "/b.jpg", Summary: "Résumé"}
		if err := a.catalog.UpsertTitle(ctx, title, true); err != nil {
			t.Fatal(err)
		}
		if !hidden {
			if _, err := a.db.ExecContext(ctx, "INSERT INTO pse_playable(title_key,releases,any_lang,vfq_rule) VALUES(?,?,?,0)", int64(title.Key), 2, 2); err != nil {
				t.Fatal(err)
			}
		}
		keys = append(keys, title.Key.String())
	}
	a.catalog.PSEListsChanged()

	collection := func(sp core.CollectionSpec) core.CollectionSpec {
		sp.MediaType, sp.BrowseInApps = "movie", true
		created, err := a.collections.CreateSpec(ctx, sp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.collections.Rebuild(ctx, created.ID); err != nil {
			t.Fatal(err)
		}
		return *created
	}
	catalogSource := []core.CollectionSource{{Kind: "catalog"}}
	rule := func(field, op, value string) []core.CollectionRule {
		return []core.CollectionRule{{Field: field, Op: op, Value: json.RawMessage(value)}}
	}
	specs := []core.CollectionSpec{
		collection(core.CollectionSpec{Name: "Enregistrée", Sources: catalogSource, Rules: rule("genre", "in", `["Opera"]`), Match: "all", Sort: "popularity", SortDesc: true, Refresh: "daily", LocalOnly: true}),
		collection(core.CollectionSpec{Name: "Genre", Sources: catalogSource, Rules: rule("genre", "is", `"Opera"`), Match: "all", Sort: "popularity", SortDesc: true, Refresh: "daily", LocalOnly: true}),
		collection(core.CollectionSpec{Name: "Liste", Sources: []core.CollectionSource{{Kind: "titles", Keys: keys}}, Sort: "source", Refresh: "daily"}),
		collection(core.CollectionSpec{Name: "Limitée", Sources: catalogSource, Rules: rule("genre", "in", `["Opera"]`), Match: "all", Sort: "popularity", SortDesc: true, Refresh: "daily", Limit: 40}),
		collection(core.CollectionSpec{Name: "En direct", Sources: catalogSource, Rules: rule("genre", "in", `["Opera"]`), Match: "all", Sort: "released", SortDesc: true, Refresh: "live"}),
	}
	audience := core.Audience{Mode: core.AudienceEveryone}
	var rows []core.Row
	for n, sp := range specs {
		rows = append(rows, core.Row{Name: sp.Name, Source: core.RowSource{Kind: personalize.SourceCollection, Params: map[string]string{"collection": sp.ID}}, Placement: core.RowPlacement{Mode: core.PlacementPinned, Position: n + 1, Audience: audience}})
	}
	for _, page := range []core.PageKey{"home", core.LibraryPage(core.LibraryMovies, "recommended")} {
		if _, err := a.personalize.SavePage(ctx, core.RowPage{Key: page, Rows: rows}); err != nil {
			t.Fatal(err)
		}
	}
	owner, err := a.users.PolicyUser(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.personalize.Rebuild(ctx, owner); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(a.Handler())
	t.Cleanup(server.Close)
	// La recherche, la liste à regarder et la reprise de lecture restent
	// complètes par choix (docs/pse/FEATURES.fr.md) : hors parcours.
	skip := []string{"search", "continueWatching", "onDeck", "/thumb", "/art", "/composite", "watchlist"}
	queue := []string{"/hubs", "/hubs/promoted", "/hubs/home/recentlyAdded", "/library/sections", "/library/collections",
		"/library/sections/1/all", "/library/sections/1/recentlyAdded", "/library/sections/1/newest", "/library/sections/1/collections",
		"/library/sections/1/recommended", "/hubs/sections/1", "/hubs/sections/1/promoted", "/playlists"}
	seen := map[string]bool{}
	leaks := map[string]int{}
	shown := 0
	var walk func(any, func(string, string))
	walk = func(v any, visit func(string, string)) {
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				if s, ok := item.(string); ok {
					visit(k, s)
				} else {
					walk(item, visit)
				}
			}
		case []any:
			for _, item := range x {
				walk(item, visit)
			}
		}
	}
	for len(queue) > 0 && len(seen) < 600 {
		path := queue[0]
		queue = queue[1:]
		if seen[path] {
			continue
		}
		seen[path] = true
		req, _ := http.NewRequest("GET", server.URL+path, nil)
		req.Header.Set("X-Plex-Token", "test-owner")
		req.Header.Set("Accept", "application/json")
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body any
		err = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if res.StatusCode != 200 || err != nil {
			t.Logf("non lu : %d %s", res.StatusCode, path)
			continue
		}
		walk(body, func(field, value string) {
			if field == "title" && strings.HasPrefix(value, "MASQUE-") {
				leaks[path]++
			}
			if field == "title" && strings.HasPrefix(value, "VISIBLE-") {
				shown++
			}
			if field != "key" && field != "hubKey" || !strings.HasPrefix(value, "/library/") && !strings.HasPrefix(value, "/hubs/") {
				return
			}
			for _, part := range skip {
				if strings.Contains(value, part) {
					return
				}
			}
			queue = append(queue, value)
			// La fiche d'un titre affiché propose des titres proches.
			if strings.HasPrefix(value, "/library/metadata/") && strings.Count(value, "/") == 3 {
				queue = append(queue, value+"/related", value+"/similar")
			}
		})
	}
	var paths []string
	for path, n := range leaks {
		paths = append(paths, fmt.Sprintf("%s (%d)", path, n))
	}
	sort.Strings(paths)
	t.Logf("%d écrans lus, %d titres lisibles vus", len(seen), shown)
	if shown == 0 {
		t.Fatal("le parcours n'a vu aucun titre")
	}
	for _, surface := range []string{"jellyfin", "emby"} {
		paths = append(paths, mediaBrowserLeaks(t, a, surface)...)
	}
	paths = append(paths, stremioLeaks(t, a, server)...)
	if len(paths) > 0 {
		t.Fatalf("%d écrans montrent des titres sans fichier :\n%s", len(paths), strings.Join(paths, "\n"))
	}
}

// namedTitles compte, dans une réponse, les titres sans fichier et les autres.
func namedTitles(v any) (hidden, visible int) {
	switch x := v.(type) {
	case map[string]any:
		for k, item := range x {
			if s, ok := item.(string); ok && (k == "Name" || k == "name" || k == "title") {
				if strings.HasPrefix(s, "MASQUE-") {
					hidden++
				} else if strings.HasPrefix(s, "VISIBLE-") {
					visible++
				}
				continue
			}
			h, n := namedTitles(item)
			hidden, visible = hidden+h, visible+n
		}
	case []any:
		for _, item := range x {
			h, n := namedTitles(item)
			hidden, visible = hidden+h, visible+n
		}
	}
	return hidden, visible
}

// itemIDs renvoie les identifiants des dossiers (bibliothèques, collections)
// et ceux des films d'une réponse Jellyfin ou Emby.
func itemIDs(v any, folders, movies map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		id, _ := x["Id"].(string)
		switch x["Type"] {
		case "CollectionFolder", "UserView", "BoxSet", "Folder":
			folders[id] = true
		case "Movie":
			movies[id] = true
		}
		for _, item := range x {
			itemIDs(item, folders, movies)
		}
	case []any:
		for _, item := range x {
			itemIDs(item, folders, movies)
		}
	}
}

func mediaBrowserLeaks(t *testing.T, a *App, surface string) []string {
	t.Helper()
	ctx := t.Context()
	local, err := identity.NewLocal(a.db)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := a.users.Owner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_ = local.Create(ctx, owner.ID, "parcours", "password-1234") // déjà créé au second passage
	inst, err := a.frontends.registry.Mount(ctx, core.Protocol(surface))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.frontends.registry.Unmount(t.Context(), core.Protocol(surface)) })
	call := func(method, path, body, token string) (int, []byte) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/"+surface+path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.20:1234"
		r.Header.Set("Authorization", `MediaBrowser Client="TV", DeviceId="tv", Token="`+token+`"`)
		if method == "POST" {
			r.URL.Path = path
		}
		inst.Handler().ServeHTTP(w, r)
		return w.Code, w.Body.Bytes()
	}
	code, data := call("POST", "/Users/AuthenticateByName", `{"Username":"parcours","Pw":"password-1234"}`, "")
	var login struct {
		AccessToken string
		User        struct {
			ID string `json:"Id"`
		}
	}
	if code != 200 || json.Unmarshal(data, &login) != nil {
		t.Fatalf("%s connexion : %d %s", surface, code, data)
	}
	uid := login.User.ID
	queue := []string{"/UserViews?userId=" + uid, "/Users/" + uid + "/Views",
		"/Users/" + uid + "/Items?Recursive=true&IncludeItemTypes=Movie&Limit=200",
		"/Users/" + uid + "/Items?Recursive=true&IncludeItemTypes=BoxSet&Limit=200",
		"/Users/" + uid + "/Items/Latest?limit=50",
		"/Items/Suggestions?userId=" + uid + "&type=Movie&limit=50",
		"/Movies/Recommendations?userId=" + uid + "&itemLimit=50"}
	seen := map[string]bool{}
	var leaks []string
	shown := 0
	for len(queue) > 0 && len(seen) < 300 {
		path := queue[0]
		queue = queue[1:]
		if seen[path] {
			continue
		}
		seen[path] = true
		code, data := call("GET", path, "", login.AccessToken)
		var body any
		if code != 200 || json.Unmarshal(data, &body) != nil {
			t.Logf("%s non lu : %d %s", surface, code, path)
			continue
		}
		hidden, visible := namedTitles(body)
		shown += visible
		if hidden > 0 {
			leaks = append(leaks, fmt.Sprintf("%s %s (%d)", surface, path, hidden))
		}
		folders, movies := map[string]bool{}, map[string]bool{}
		itemIDs(body, folders, movies)
		for id := range folders {
			queue = append(queue, "/Users/"+uid+"/Items?ParentId="+id+"&Limit=200", "/Users/"+uid+"/Items/Latest?ParentId="+id+"&limit=50",
				"/Items/Suggestions?userId="+uid+"&ParentId="+id+"&limit=50", "/Movies/Recommendations?userId="+uid+"&ParentId="+id+"&itemLimit=50")
		}
		for id := range movies {
			if len(seen) < 100 {
				queue = append(queue, "/Items/"+id+"/Similar?userId="+uid+"&limit=50")
			}
		}
	}
	t.Logf("%s : %d écrans lus, %d titres lisibles vus", surface, len(seen), shown)
	if shown == 0 {
		t.Fatalf("%s : le parcours n'a vu aucun titre", surface)
	}
	sort.Strings(leaks)
	return leaks
}

func stremioLeaks(t *testing.T, a *App, server *httptest.Server) []string {
	t.Helper()
	ctx := t.Context()
	a.frontends.start(ctx, server.Listener.Addr())
	owner, err := a.users.Owner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	grants, err := identity.NewGrants(a.db, a.users, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := grants.Issue(ctx, owner.ID, nil, "stremio", core.Device{ID: "parcours"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.frontends.control.Toggle(ctx, "stremio", true); err != nil {
		t.Fatal(err)
	}
	get := func(path string) any {
		res, err := server.Client().Get(server.URL + "/stremio/" + token + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var body any
		if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&body) != nil {
			t.Logf("stremio non lu : %d %s", res.StatusCode, path)
		}
		return body
	}
	manifest, _ := get("/manifest.json").(map[string]any)
	catalogs, _ := manifest["catalogs"].([]any)
	var leaks []string
	shown := 0
	for _, c := range catalogs {
		entry, _ := c.(map[string]any)
		typ, _ := entry["type"].(string)
		id, _ := entry["id"].(string)
		hidden, visible := namedTitles(get("/catalog/" + typ + "/" + url.PathEscape(id) + ".json"))
		shown += visible
		if hidden > 0 {
			leaks = append(leaks, fmt.Sprintf("stremio %s/%s (%d)", typ, id, hidden))
		}
	}
	t.Logf("stremio : %d catalogues lus, %d titres lisibles vus", len(catalogs), shown)
	if shown == 0 {
		t.Fatal("stremio : le parcours n'a vu aucun titre")
	}
	return leaks
}
