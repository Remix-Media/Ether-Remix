package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/pse/audiobookmetadata"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestLocalAudiobookCataloguePlaybackAndPrivacy(t *testing.T) {
	a := setupTestApp(t, true)
	local, err := identity.NewLocal(a.db)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := local.CreateViewer(t.Context(), "book-owner", "password-1234")
	if err != nil {
		t.Fatal(err)
	}
	other, err := local.CreateViewer(t.Context(), "book-other", "password-5678")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.users.RefreshViewers(t.Context()); err != nil {
		t.Fatal(err)
	}
	viewer := &core.User{ID: owner}
	ctx := core.WithCatalogViewer(t.Context(), viewer)
	dir := t.TempDir()
	if err = os.Mkdir(filepath.Join(dir, "Un livre"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"chapitre 10.mp3", "chapitre 2.mp3", "chapitre 1.m4b"} {
		if err = os.WriteFile(filepath.Join(dir, "Un livre", name), []byte("spoken audio"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	l := &localmedia.Library{DB: a.db, Publish: a.publishLocalMedia, Probe: func(context.Context, *os.File, string) (localmedia.File, error) {
		return localmedia.File{Duration: 120, MIME: "audio/mp4", Author: "Local tag"}, nil
	}}
	if err = l.Add(ctx, localmedia.Root{Name: "Livres audio", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	if err = l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	roots, err := l.Roots(ctx)
	if err != nil || len(roots) != 1 {
		t.Fatalf("roots %v %v", roots, err)
	}
	plugin := localmedia.AudiobookPluginID(roots[0].ID)
	page, err := a.pluginsRT.pluginitems.KindItems(ctx, plugin, "audiobooks", "", 100)
	if err != nil || len(page.Items) != 4 {
		t.Fatalf("items %+v %v", page, err)
	}
	var leaf core.KindItem
	for _, item := range page.Items {
		if item.Level == "part" && item.Index == 1 {
			leaf = item
		}
	}
	grants, err := identity.NewGrants(a.db, a.users, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		id      int64
		allowed bool
	}{{owner, true}, {other, false}} {
		credential, e := grants.Issue(t.Context(), check.id, nil, "viewer-portal", core.Device{ID: "reader-local"})
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("GET", "/book?ref="+url.QueryEscape(leaf.Ref.String()), nil)
		req.Header.Set("Authorization", "Bearer "+credential)
		response := httptest.NewRecorder()
		a.audiobookReaderHandler(grants).ServeHTTP(response, req)
		if check.allowed {
			if response.Code != 200 || !strings.Contains(response.Body.String(), `"ref":"pk:`+plugin+`:audiobooks:book-`) || !strings.Contains(response.Body.String(), "chapitre 10") {
				t.Fatalf("local book reader: %d %s", response.Code, response.Body)
			}
			req = httptest.NewRequest("POST", "/prepare?part=0&ref="+url.QueryEscape(leaf.Ref.String()), nil)
			req.Header.Set("Authorization", "Bearer "+credential)
			req.Header.Set("X-Ether-Request", "1")
			response = httptest.NewRecorder()
			a.audiobookReaderHandler(grants).ServeHTTP(response, req)
			var prepared struct {
				URL string `json:"url"`
			}
			if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &prepared) != nil {
				t.Fatalf("local prepare: %d %s", response.Code, response.Body)
			}
			stream := httptest.NewRecorder()
			a.adapterMediaHandler().ServeHTTP(stream, httptest.NewRequest("GET", prepared.URL, nil))
			if stream.Code != 200 || stream.Body.String() != "spoken audio" {
				t.Fatalf("local ticket stream: %d %s", stream.Code, stream.Body)
			}
		} else if response.Code == 200 {
			t.Fatal("reader leaked private local book")
		}
	}
	if leaf.Title != "chapitre 1" {
		t.Fatalf("first chapter %+v", leaf)
	}
	item, err := a.pluginsRT.kindCatalog.Item(ctx, leaf.Key)
	if err != nil {
		t.Fatal(err)
	}
	if !a.pluginsRT.kindCatalog.IsPluginLibraryActive(ctx, item.Library) {
		t.Fatal("owner library hidden")
	}
	restorePath := pseenv.Replace(map[string]string{"PSE_AUDIOBOOK_LOCAL": "off"})
	if _, err := a.pluginPlayableTitle(ctx, a.pluginsRT.kindCatalog, viewer, leaf.Key); err == nil {
		restorePath()
		t.Fatal("disabled local path authorized through plugin playback")
	}
	restorePath()
	if _, err := a.pluginPlayableTitle(ctx, a.pluginsRT.kindCatalog, viewer, leaf.Key); err != nil {
		t.Fatalf("reenabled local path: %v", err)
	}
	denied := core.WithCatalogViewer(t.Context(), &core.User{ID: other})
	if a.pluginsRT.kindCatalog.IsPluginLibraryActive(denied, item.Library) {
		t.Fatal("private library exposed")
	}
	for _, protocol := range []core.Protocol{"plex", "jellyfin"} {
		exp, err := a.newSurfaceExperience(protocol)
		if err != nil {
			t.Fatal(err)
		}
		views, err := exp.Views(ctx, viewer)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, v := range views {
			if v.PluginID == plugin {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s owner views missing audiobook", protocol)
		}
		views, err = exp.Views(denied, &core.User{ID: other})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range views {
			if v.PluginID == plugin {
				t.Fatalf("%s private view exposed", protocol)
			}
		}
	}
	if _, err = a.openLocalAudiobook(denied, &core.User{ID: other}, leaf.Key); err == nil {
		t.Fatal("private audio exposed")
	}
	media, err := a.openLocalAudiobook(ctx, viewer, leaf.Key)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, media.Size)
	if _, err = media.ReadAt(data, 0); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	media.Close()
	if string(data) != "spoken audio" {
		t.Fatal("wrong source")
	}
	in, err := a.kindSourceFunc()(ctx, viewer, leaf.Key)
	if err != nil {
		t.Fatal(err)
	}
	source, err := in.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	source.Close()
	if a.pluginsRT.kindCatalog.SkipResume(ctx, leaf.Key) {
		t.Fatal("spoken audio lost resume")
	}
	var book core.KindItem
	for _, it := range page.Items {
		if it.Level == "book" {
			book = it
		}
	}
	metadata := audiobookmetadata.Book{ASIN: "B00YN5VOVM", Title: "Titre enrichi", Authors: []audiobookmetadata.Person{{Name: "Auteur"}}, Narrators: []audiobookmetadata.Person{{Name: "Narrateur"}}, Language: "french", Region: "fr", Duration: 6, Format: "unabridged"}
	if err = a.audiobookMetadata().Save(ctx, audiobookmetadata.Seed{Root: roots[0].ID, ID: book.ID}, metadata); err != nil {
		t.Fatal(err)
	}
	if err = l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	enriched, _, err := a.pluginsRT.pluginitems.GetByExternal(ctx, plugin, "audiobooks", book.ID)
	if err != nil || enriched.Key != book.Key || enriched.Title != "Titre enrichi" {
		t.Fatal("enrichment changed identity or failed", err)
	}
	for _, part := range page.Items {
		if part.Level != "part" {
			continue
		}
		got, _, err := a.pluginsRT.pluginitems.GetByExternal(ctx, plugin, "audiobooks", part.ID)
		if err != nil || got.Key != part.Key || got.Title != part.Title || string(got.Fields["authors"]) != string(enriched.Fields["authors"]) {
			t.Errorf("part %s did not retain its identity and inherit the matched authors: %v", part.ID, err)
		}
	}
	if _, err = a.openLocalAudiobook(denied, &core.User{ID: other}, leaf.Key); err == nil {
		t.Fatal("enrichment changed sharing")
	}
	if err = a.audiobookMetadata().Remove(ctx, roots[0].ID, book.ID); err != nil {
		t.Fatal(err)
	}
	if err = l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	restored, _, err := a.pluginsRT.pluginitems.GetByExternal(ctx, plugin, "audiobooks", book.ID)
	if err != nil || restored.Key != book.Key || restored.Title != book.Title {
		t.Fatal("manual reset did not restore local metadata", err)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "Un livre", "chapitre 1.m4b")); err != nil || string(raw) != "spoken audio" {
		t.Fatal("file changed")
	}
	again, _, err := a.pluginsRT.pluginitems.GetByExternal(ctx, plugin, "audiobooks", leaf.ID)
	if err != nil || again.Key != leaf.Key || string(again.Fields["authors"]) != string(leaf.Fields["authors"]) {
		t.Fatal("reset changed progress key or did not restore local authors", err)
	}
}
