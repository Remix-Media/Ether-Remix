package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/libraries"
	"github.com/braedonsaunders/ether/internal/plugins"
)

type audiobookSearchRuntime struct {
	searches atomic.Int32
	resolves atomic.Int32
}

func (f *audiobookSearchRuntime) Close() error { return nil }
func (f *audiobookSearchRuntime) Call(_ context.Context, req plugins.Request) (plugins.Response, error) {
	if strings.HasSuffix(req.Path, "/search") {
		f.searches.Add(1)
		return plugins.Response{Status: 200, Body: json.RawMessage(`{"items":[{"id":"fr-book","level":"book","title":"Voyage français","playable":true}]}`)}, nil
	}
	if strings.HasSuffix(req.Path, "/resolve") {
		f.resolves.Add(1)
	}
	return plugins.Response{Status: 200, Body: json.RawMessage(`{"status":"ok","items":[]}`)}, nil
}

func TestAudiobookConsoleSearchDiscoversMetadataWithoutResolving(t *testing.T) {
	a := setupTestApp(t, true)
	ctx := t.Context()
	local, err := identity.NewLocal(a.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = local.CreateOwner(ctx, "owner-audio", "password-1234"); err != nil {
		t.Fatal(err)
	}
	if err = a.users.RefreshViewers(ctx); err != nil {
		t.Fatal(err)
	}
	rt := &audiobookSearchRuntime{}
	a.pluginsRT.mgr.RegisterRuntime("hosted", func(plugins.Installed) (plugins.Runtime, error) { return rt, nil })
	decl := plugins.MediaKindMeta{Key: "audiobooks", Label: "Audiobooks", Media: "audiobook", Library: plugins.KindLibraryDecl{Name: "Audiobooks"}, Levels: []plugins.KindLevel{{Key: "book", Label: "Book", Playable: true}}, Sync: plugins.KindSyncDecl{Mode: plugins.KindSyncPush}, Browse: plugins.KindBrowseDecl{Search: true, LiveSearch: true}}
	raw, _ := json.Marshal(map[string]any{"id": "test.audio.search", "version": "1.0.0", "name": "Audio test", "ether": map[string]any{"protocol": 1, "kind": "content", "summary": "Audio test", "runtime": map[string]any{"kind": "hosted", "entry": "dist/plugin.js"}, "capabilities": []string{"catalog_provider"}, "contributes": map[string]any{"mediaKinds": []plugins.MediaKindMeta{decl}}}})
	prev, err := a.pluginsRT.mgr.PreviewInstall(ctx, plugins.Source{Kind: "studio", Manifest: raw, Files: map[string][]byte{"dist/plugin.js": []byte(`function handle(){return {status:200,body:{status:"ok"}}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.pluginsRT.mgr.Install(ctx, prev, plugins.InstallOptions{AcceptAddedPermissions: true}); err != nil {
		t.Fatal(err)
	}
	lib, err := a.libraries.UpsertPluginLibrary(ctx, "test.audio.search", "audiobooks", libraries.PluginLibraryDecl{Name: "Audiobooks"})
	if err != nil {
		t.Fatal(err)
	}
	c := &librariesConsole{app: a}
	items, _, err := c.services()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = items.UpsertKind(ctx, "test.audio.search", lib.ID, decl, false); err != nil {
		t.Fatal(err)
	}
	call := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c.handler().ServeHTTP(w, httptest.NewRequest("POST", "/"+strconv.FormatInt(int64(lib.ID), 10)+"/items?"+query, nil))
		return w
	}
	if w := call("q=Vo"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if rt.searches.Load() != 0 {
		t.Fatal("short prefix triggered discovery")
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		w := call("q=Voyage")
		if w.Code != 200 {
			t.Fatalf("search %d %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "Voyage français") {
			break
		}
		if !strings.Contains(w.Body.String(), `"catalogueLoading":true`) {
			t.Fatalf("background discovery not exposed to polling UI: %s", w.Body.String())
		}
		if time.Now().After(deadline) {
			t.Fatalf("discovery not imported: %s searches=%d", w.Body.String(), rt.searches.Load())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if rt.resolves.Load() != 0 {
		t.Fatal("metadata search resolved audio")
	}
	page, err := items.KindItems(ctx, "test.audio.search", "audiobooks", "", 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].Key <= core.RatingKey(core.PluginKeyOffset) {
		t.Fatalf("catalogue: %+v %v", page, err)
	}
}
