package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/identity"
)

func TestRemixCustomLibrariesOnly(t *testing.T) {
	a := setupTestApp(t, true)
	ctx := core.WithLiveApp(t.Context(), "vela")
	day := time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC)
	movie := core.Title{Key: core.MovieKey(12001), Type: core.TypeMovie, Title: "Allowed", ContentRating: "G", Language: "fr", Released: day, HomeReleased: day}
	outside := movie
	outside.Key = core.MovieKey(12002)
	outside.Language = "en"
	outside.Title = "Outside"
	mature := movie
	mature.Key = core.MovieKey(12003)
	mature.ContentRating = "R"
	mature.Title = "Restricted"
	show := movie
	show.Key = core.ShowKey(12004)
	show.Type = core.TypeShow
	show.Title = "Series"
	ep := movie
	ep.Key = core.EpisodeKey(12004, 1, 1)
	ep.Type = core.TypeEpisode
	ep.ShowKey = show.Key
	ep.Title = "Episode"
	ep.Season = 1
	ep.Episode = 1
	for _, ti := range []core.Title{movie, outside, mature, show, ep} {
		if err := a.catalog.UpsertTitle(ctx, ti, true); err != nil {
			t.Fatal(err)
		}
	}
	var rules []core.LibraryExclusion
	if err := json.Unmarshal([]byte(`[{"name":"Exclude EN","mediaType":"movie","match":"all","rules":[{"field":"language","op":"is","value":"en"}]}]`), &rules); err != nil {
		t.Fatal(err)
	}
	movies, err := a.libraries.Create(ctx, "Films famille", core.TypeMovie, rules, "show", core.Presentations{Vela: &core.VelaPresentation{Type: "movies"}, Stremio: &core.StremioPresentation{Type: "movie"}})
	if err != nil {
		t.Fatal(err)
	}
	shows, err := a.libraries.Create(ctx, "Series famille", core.TypeShow, nil, "show", core.Presentations{Vela: &core.VelaPresentation{Type: "shows"}, Stremio: &core.StremioPresentation{Type: "series"}})
	if err != nil {
		t.Fatal(err)
	}
	local, err := identity.NewLocal(a.db)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := local.CreateViewerPasswordless(ctx, "custom-kid")
	if err != nil {
		t.Fatal(err)
	}
	ids, _ := json.Marshal([]core.LibraryID{movies.ID, shows.ID})
	if _, err = a.db.ExecContext(ctx, "UPDATE auth_users SET allowed_libraries=?,restricted=1,max_content_rating='PG' WHERE id=?", string(ids), uid); err != nil {
		t.Fatal(err)
	}
	kid, err := a.users.PolicyUser(ctx, uid)
	if err != nil || len(kid.AllowedLibraries) != 2 || kid.IsOwner {
		t.Fatalf("restricted profile could not be loaded: %v", err)
	}
	vis := experienceVisibility(a.safety, a.catalog.CachedGet, nil, nil, serverLibraries(a.spikeLibrary != nil))
	vis.CustomLibrary = a.customLibraryGrant("vela")
	for _, tc := range []struct {
		ti   core.Title
		want bool
	}{{movie, true}, {outside, false}, {mature, false}, {show, true}, {ep, true}} {
		ti := tc.ti
		if got := vis.Playable(ctx, kid, &ti); got != tc.want {
			t.Errorf("%s visibility=%v", ti.Title, got)
		}
		if got := a.discoveryPersonal.FilterContinue(ctx, kid, []core.Title{ti}); (len(got) == 1) != tc.want {
			t.Errorf("%s continue=%d", ti.Title, len(got))
		}
		if _, err := a.admissionSessionTitle(ctx, kid, ti.Key, vis, true); (err == nil) != tc.want {
			t.Errorf("%s playback err=%v", ti.Title, err)
		}
	}
	for _, p := range []core.Protocol{"vela", "stremio"} {
		svc, err := a.newSurfaceExperience(p)
		if err != nil {
			t.Fatal(err)
		}
		views, err := svc.Views(ctx, kid)
		if err != nil || len(views) != 2 {
			t.Errorf("%s views=%d %v", p, len(views), err)
		}
		if _, err := svc.(*surfaceExperience).AuthorizeArtwork(ctx, kid, core.Device{}, movie.Key); err != nil {
			t.Errorf("%s poster: %v", p, err)
		}
		if _, err := svc.(*surfaceExperience).AuthorizeArtwork(ctx, kid, core.Device{}, outside.Key); err == nil {
			t.Errorf("%s outside poster", p)
		}
	}
	filtered := vis
	filtered.SectionFor = func(core.MediaType) (int, bool) { return int(movies.ID), true }
	if filtered.Playable(ctx, kid, &outside) {
		t.Error("custom library mistaken for a full section")
	}
	collection, err := a.libraries.CreateCollection(ctx, "Selected", 311, core.TypeMovie, core.Presentations{Vela: &core.VelaPresentation{Type: "movies"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.ExecContext(ctx, "INSERT INTO collections_members(spec_id,pos,key,shared) VALUES(311,0,?,1)", movie.Key); err != nil {
		t.Fatal(err)
	}
	limited := *kid
	limited.AllowedLibraries = []core.LibraryID{collection.ID}
	if !vis.CollectionAllowed(&limited, &core.Collection{Key: core.SmartKey(311), Type: core.TypeMovie}) || vis.CollectionAllowed(&limited, &core.Collection{Key: core.SmartKey(312), Type: core.TypeMovie}) {
		t.Error("wrong collection access")
	}
	if !vis.Playable(ctx, &limited, &movie) || vis.Playable(ctx, &limited, &outside) {
		t.Error("wrong collection membership")
	}
	if err := a.libraries.SetPresent(ctx, collection.ID, core.Presentations{Stremio: &core.StremioPresentation{Type: "movie"}}); err != nil {
		t.Fatal(err)
	}
	if vis.Playable(ctx, &limited, &movie) || !a.customLibraryGrant("stremio")(ctx, &limited, &movie) {
		t.Error("wrong publication")
	}
	if err := a.libraries.SetHidden(ctx, movies.ID, true); err != nil {
		t.Fatal(err)
	}
	if vis.Playable(ctx, kid, &movie) {
		t.Error("hidden movie library")
	}
	if _, err := a.admissionSessionTitle(ctx, kid, movie.Key, vis, true); err == nil {
		t.Error("hidden movie playback")
	}
}
