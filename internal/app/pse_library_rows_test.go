package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/personalize"
)

// Un profil limité à une bibliothèque à règles voit les rangées de collection
// réduites à ses titres, sans que la collection elle-même lui soit ouverte.
func TestRemixCollectionRowsForRuleLibraries(t *testing.T) {
	a := setupTestAppOwner(t)
	ctx := core.WithLiveApp(t.Context(), "vela")
	title := func(id int64, lang, rating string) core.Title {
		return core.Title{Key: core.MovieKey(id), IDs: core.IDs{TMDB: id}, Type: core.TypeMovie, Title: fmt.Sprintf("Titre %d", id), Language: lang, ContentRating: rating,
			Year: 2000, Released: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), HomeReleased: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
			Runtime: 90 * time.Minute, VoteCount: 6000, Rating: 8, PosterPath: "/poster.jpg", BackdropPath: "/backdrop.jpg"}
	}
	titles := []core.Title{
		title(1, "fr", "G"), title(2, "fr", "G"), title(3, "fr", "G"), title(4, "fr", "G"),
		title(5, "en", "G"), title(6, "fr", "R"),
		title(7, "en", "G"), title(8, "en", "G"), title(9, "en", "G"), title(10, "en", "G"),
	}
	for _, ti := range titles {
		if err := a.catalog.UpsertTitle(ctx, ti, true); err != nil {
			t.Fatal(err)
		}
	}
	var rules []core.LibraryExclusion
	if err := json.Unmarshal([]byte(`[{"name":"Sans EN","mediaType":"movie","match":"all","rules":[{"field":"language","op":"is","value":"en"}]}]`), &rules); err != nil {
		t.Fatal(err)
	}
	lib, err := a.libraries.Create(ctx, "Films famille", core.TypeMovie, rules, "show", core.Presentations{Vela: &core.VelaPresentation{Type: "movies"}, Plex: &core.PlexPresentation{Base: "movie"}})
	if err != nil {
		t.Fatal(err)
	}
	local, err := identity.NewLocal(a.db)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := local.CreateViewerPasswordless(ctx, "enfants")
	if err != nil {
		t.Fatal(err)
	}
	ids, _ := json.Marshal([]core.LibraryID{lib.ID})
	if _, err = a.db.ExecContext(ctx, "UPDATE auth_users SET allowed_libraries=?,restricted=1,max_content_rating='PG' WHERE id=?", string(ids), uid); err != nil {
		t.Fatal(err)
	}
	if err := a.users.RefreshViewers(ctx); err != nil {
		t.Fatal(err)
	}
	kid, err := a.users.PolicyUser(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	collection := func(name string, ids ...int64) core.CollectionSpec {
		var keys []string
		for _, id := range ids {
			keys = append(keys, core.MovieKey(id).String())
		}
		spec, err := a.collections.CreateSpec(ctx, core.CollectionSpec{Name: name, MediaType: "movie", Sources: []core.CollectionSource{{Kind: "titles", Keys: keys}}, BrowseInApps: true})
		if err != nil {
			t.Fatal(err)
		}
		return *spec
	}
	mixed := collection("Mélangée", 5, 6, 1, 2, 3, 4)
	outside := collection("Hors bibliothèque", 7, 8, 9, 10)
	audience := core.Audience{Mode: core.AudienceEveryone}
	var rows []core.Row
	for n, spec := range []core.CollectionSpec{mixed, outside} {
		rows = append(rows, core.Row{Name: spec.Name, Source: core.RowSource{Kind: personalize.SourceCollection, Params: map[string]string{"collection": spec.ID}}, Placement: core.RowPlacement{Mode: core.PlacementPinned, Position: n + 1, Audience: audience}})
	}
	key := core.LibraryPage(lib.ID, "recommended")
	if _, err := a.personalize.SavePage(ctx, core.RowPage{Key: key, Rows: rows}); err != nil {
		t.Fatal(err)
	}
	if err := a.personalize.Rebuild(ctx, kid); err != nil {
		t.Fatal(err)
	}
	preview, err := a.personalize.PreviewPage(ctx, kid, key, core.PagePreviewRequest{Count: 12})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]int64{}
	for _, row := range preview.Rows {
		t.Logf("%s hidden=%v %s items=%d", row.Title, row.Hidden || row.Ghost, row.HiddenReason, len(row.Items))
		if row.Hidden || row.Ghost {
			continue
		}
		for _, item := range row.Items {
			got[row.Title] = append(got[row.Title], item.Key.TMDB())
		}
		slices.Sort(got[row.Title])
	}
	if want := []int64{1, 2, 3, 4}; !slices.Equal(got["Mélangée"], want) {
		t.Errorf("rangée mélangée = %v, want %v", got["Mélangée"], want)
	}
	if len(got["Hors bibliothèque"]) != 0 {
		t.Errorf("rangée hors bibliothèque servie : %v", got["Hors bibliothèque"])
	}
	for _, protocol := range []core.Protocol{"plex", "vela"} {
		svc, err := a.newSurfaceExperience(protocol)
		if err != nil {
			t.Fatal(err)
		}
		served, err := svc.Rows(core.WithLiveApp(t.Context(), string(protocol)), frontend.RowRequest{Viewer: kid, Device: core.Device{ID: "tv"}, Placement: frontend.PlacementLibrary, ViewID: fmt.Sprint(lib.ID), Tab: "recommended", Limit: 24})
		if err != nil {
			t.Fatalf("%s : %v", protocol, err)
		}
		seen := map[string][]int64{}
		for _, row := range served {
			for _, entry := range row.Entries {
				if entry.Title != nil {
					seen[row.Title] = append(seen[row.Title], entry.Title.Key.TMDB())
				}
			}
			slices.Sort(seen[row.Title])
		}
		if want := []int64{1, 2, 3, 4}; !slices.Equal(seen["Mélangée"], want) {
			t.Errorf("%s : rangée mélangée = %v, want %v", protocol, seen["Mélangée"], want)
		}
		if len(seen["Hors bibliothèque"]) != 0 {
			t.Errorf("%s : rangée hors bibliothèque servie : %v", protocol, seen["Hors bibliothèque"])
		}
	}
	vis := experienceVisibility(a.safety, a.catalog.CachedGet, nil, nil, serverLibraries(a.spikeLibrary != nil))
	vis.CustomLibrary = a.customLibraryGrant("")
	for _, spec := range []core.CollectionSpec{mixed, outside} {
		id := spec.ID
		var n int64
		if _, err := fmt.Sscan(id, &n); err != nil {
			t.Fatal(err)
		}
		if vis.CollectionAllowed(kid, &core.Collection{Key: core.SmartKey(n), Type: core.TypeMovie}) {
			t.Errorf("la carte de %q est ouverte", spec.Name)
		}
	}
}
