package plex

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

type audiobookExperience struct{ *kindExperience }

func (e *audiobookExperience) PublishedViews(context.Context) ([]frontend.View, error) {
	return []frontend.View{{ID: "7", LibraryID: 7, Name: "Livres audio", Type: core.TypeMovie, Virtual: true, KindKey: "audiobooks", PluginID: "ether.books", Native: plexBaseArtist}}, nil
}
func audiobookTitle(key int64, role core.MediaRole) core.Title {
	return core.Title{Key: core.PluginKey(key), Type: core.TypeMovie, Title: "Le Messie de Dune", LibraryID: 7, MediaClass: core.MediaClassAudiobook, MediaRole: role, KindLevel: "audiobook", Runtime: 10 * time.Hour}
}
func (e *audiobookExperience) LibraryItems(context.Context, *frontend.Viewer, frontend.Device, string, frontend.ItemQuery) (core.Page, error) {
	title := audiobookTitle(101, core.MediaRoleAudiobook)
	title.ChildCount = 1
	return core.Page{Items: []core.Title{title}, Total: 1}, nil
}
func (e *audiobookExperience) Item(_ context.Context, req frontend.ItemRequest) (frontend.ItemDetail, error) {
	role := core.MediaRoleAudiobook
	id := int64(101)
	if req.Key == core.PluginKey(102) {
		role = core.MediaRolePart
		id = 102
	}
	return frontend.ItemDetail{Title: audiobookTitle(id, role)}, nil
}
func (e *audiobookExperience) Children(context.Context, *frontend.Viewer, frontend.Device, core.RatingKey, frontend.ItemQuery) (core.Page, error) {
	part := audiobookTitle(102, core.MediaRolePart)
	part.ParentKey = core.PluginKey(101)
	part.ParentTitle = "Le Messie de Dune"
	part.Title = "Chapitre 1"
	part.ItemIndex = 1
	return core.Page{Items: []core.Title{part}, Total: 1}, nil
}
func TestAudiobookPlexLibraryAndPlayableParts(t *testing.T) {
	srv := newTestServer(testServerDeps{Experience: &audiobookExperience{newKindExperience()}})
	section := findDirectory(t, serveSections(t, srv, &ownerUser), "Livres audio")
	if section == nil || section["type"] != "artist" {
		t.Fatalf("audiobook section = %v", section)
	}
	key := core.PluginKey(101).String()
	response := serveKindRoute(t, srv, srv.handleChildren, "/library/metadata/"+key+"/children", map[string]string{"key": key}, &ownerUser)
	parts := decodeMetadata(t, response.Body.Bytes())
	if len(parts) != 1 || parts[0]["type"] != "track" || parts[0]["title"] != "Chapitre 1" {
		t.Fatalf("parts = %s", response.Body.String())
	}
	if _, ok := parts[0]["Media"]; !ok {
		t.Fatalf("part has no playable media: %v", parts[0])
	}
	for _, role := range []core.MediaRole{core.MediaRoleAudiobook, core.MediaRolePart, core.MediaRoleTrack} {
		title := audiobookTitle(101, role)
		want := "album"
		if role != core.MediaRoleAudiobook {
			want = "track"
		}
		if got := srv.plexTypeFor(t.Context(), &title); got != want {
			t.Errorf("role %s = %s, want %s", role, got, want)
		}
	}
}

type privateAudiobookExperience struct{ *audiobookExperience }

func (e *privateAudiobookExperience) PublishedViews(ctx context.Context) ([]frontend.View, error) {
	if core.CatalogViewerID(ctx) != ownerUser.ID {
		return []frontend.View{}, nil
	}
	return e.audiobookExperience.PublishedViews(ctx)
}

func TestPrivateAudiobookHomeAndPlaylist(t *testing.T) {
	srv := newTestServer(testServerDeps{Experience: &privateAudiobookExperience{&audiobookExperience{newKindExperience()}}})
	const uri = "/library/sections/7/all?type=10"
	if ids := srv.allowedSectionIDs(t.Context(), &ownerUser, []int{7}); len(ids) != 1 || ids[0] != 7 {
		t.Errorf("missing owner-only library on Home: %v", ids)
	}
	if _, err := srv.smartSectionURI(&ownerUser, uri); err != nil {
		t.Errorf("missing owner-only library when creating a playlist: %v", err)
	}
	guest := &core.User{ID: 2}
	if len(srv.allowedSectionIDs(t.Context(), guest, []int{7})) != 0 {
		t.Fatal("private books visible to guest on Home")
	}
	if _, err := srv.smartSectionURI(guest, uri); err == nil {
		t.Fatal("private books visible to guest in playlists")
	}
}
