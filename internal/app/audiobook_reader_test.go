package app

import (
	"context"
	"encoding/json"
	"github.com/braedonsaunders/ether/internal/audiobook"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/libraries"
	"github.com/braedonsaunders/ether/internal/plextv"
	"github.com/braedonsaunders/ether/internal/plugins"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAudiobookReaderRequiresHeaderAuthentication(t *testing.T) {
	a := setupTestApp(t, true)
	h := a.audiobookReaderHandler(nil)
	for _, path := range []string{"/book?ref=private", "/book?token=owner-token&ref=private", "/state?ref=private"} {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: "token", Value: "owner-token"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	ctx := context.Background()
	if e := a.users.SetOwner(ctx, plextv.Account{ID: 42, Username: "owner"}, "owner-token"); e != nil {
		t.Fatal(e)
	}
	token, _, e := a.users.IssueOwnerSession(ctx, "owner-token")
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("PUT", "/state?ref=private", strings.NewReader("{}"))
	r.Header.Set("X-Ether-Admin-Token", token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("CSRF guard: %d %s", w.Code, w.Body.String())
	}
}

func TestAudiobookReaderMultipartStateAndTicket(t *testing.T) {
	a := setupTestApp(t, true)
	ctx := t.Context()
	a.pluginsRT.mgr.RegisterRuntime("hosted", func(plugins.Installed) (plugins.Runtime, error) { return &fakeBookMatchRuntime{}, nil })
	decl := plugins.MediaKindMeta{Key: "audiobooks", Label: "Audiobooks", Media: "audiobook", Library: plugins.KindLibraryDecl{Name: "Audiobooks"}, Levels: []plugins.KindLevel{{Key: "audiobook", Label: "Audiobook", Playable: true}}, Sync: plugins.KindSyncDecl{Mode: plugins.KindSyncPush}}
	manifest, _ := json.Marshal(map[string]any{"id": "reader.test", "version": "1.0.0", "name": "Reader test", "ether": map[string]any{"protocol": 1, "kind": "content", "summary": "Test audiobook", "runtime": map[string]any{"kind": "hosted", "entry": "dist/plugin.js"}, "capabilities": []string{"catalog_provider", "kind_resolver"}, "contributes": map[string]any{"mediaKinds": []plugins.MediaKindMeta{decl}}}})
	preview, err := a.pluginsRT.mgr.PreviewInstall(ctx, plugins.Source{Kind: "studio", Manifest: manifest, Files: map[string][]byte{"dist/plugin.js": []byte(`function handle(){return {status:200,body:{status:"ok"}}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.pluginsRT.mgr.Install(ctx, preview, plugins.InstallOptions{AcceptAddedPermissions: true}); err != nil {
		t.Fatal(err)
	}
	lib, err := a.libraries.UpsertPluginLibrary(ctx, "reader.test", "audiobooks", libraries.PluginLibraryDecl{Name: "Audiobooks"})
	if err != nil {
		t.Fatal(err)
	}
	items := a.pluginsRT.pluginitems
	if _, err = items.UpsertKind(ctx, "reader.test", lib.ID, decl, false); err != nil {
		t.Fatal(err)
	}
	if _, err = items.UpsertItems(ctx, "reader.test", "audiobooks", []core.KindItem{{ID: "fr-en", Level: "audiobook", Title: "Test FR EN", Playable: true, Hints: json.RawMessage(`{"parts":[{"name":"FR","durationSec":60},{"name":"EN","durationSec":120}]}`)}}); err != nil {
		t.Fatal(err)
	}
	if err = a.users.SetOwner(ctx, plextv.Account{ID: 42, Username: "owner"}, "owner-token"); err != nil {
		t.Fatal(err)
	}
	token, _, err := a.users.IssueOwnerSession(ctx, "owner-token")
	if err != nil {
		t.Fatal(err)
	}
	ref := core.NewItemRef("reader.test", "audiobooks", "fr-en").String()
	h := a.audiobookReaderHandler(nil)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path+"?ref="+url.QueryEscape(ref), strings.NewReader(body))
		r.Header.Set("X-Ether-Admin-Token", token)
		r.Header.Set("X-Ether-Request", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := call("GET", "/book", "")
	if w.Code != 200 {
		t.Fatalf("book: %d %s", w.Code, w.Body)
	}
	var book struct {
		Parts []audiobookPart
		State audiobook.State
	}
	if err = json.Unmarshal(w.Body.Bytes(), &book); err != nil || len(book.Parts) != 2 {
		t.Fatalf("multipart: %s %v", w.Body, err)
	}
	next := audiobook.State{Revision: 0, Part: 1, Position: 7, Speed: 1.5, Bookmarks: []audiobook.Bookmark{{ID: "test", Name: "FR", Part: 0, Position: 4}}}
	raw, _ := json.Marshal(next)
	w = call("PUT", "/state", string(raw))
	if w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	var saved audiobook.State
	if err = json.Unmarshal(w.Body.Bytes(), &saved); err != nil || saved.GlobalPosition != 67 {
		t.Fatalf("global position: %s %v", w.Body, err)
	}
	w = call("PUT", "/state", string(raw))
	if w.Code != 409 {
		t.Fatalf("stale second device: %d %s", w.Code, w.Body)
	}
	w = call("GET", "/book", "")
	if !strings.Contains(w.Body.String(), `"part":1`) || !strings.Contains(w.Body.String(), `"speed":1.5`) {
		t.Fatalf("resume: %s", w.Body)
	}
	r := httptest.NewRequest("POST", "/prepare?ref="+url.QueryEscape(ref)+"&part=1", nil)
	r.Header.Set("X-Ether-Admin-Token", token)
	r.Header.Set("X-Ether-Request", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"url":`) {
		t.Fatalf("ticket: %d %s", w.Code, w.Body)
	}
	var prepared struct {
		URL string `json:"url"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &prepared); err != nil {
		t.Fatal(err)
	}
	grant, err := a.pluginsRT.adapterTickets.Redeem(strings.TrimPrefix(prepared.URL, "/ether/v1/kind-media/"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = a.adapterItemAccess(ctx, grant.Adapter, grant.ViewerID, grant.ItemID, grant.PartIndex); err != nil {
		t.Fatalf("ticket cannot access its own media: %v", err)
	}
	if grant.PartIndex == nil || *grant.PartIndex != 1 {
		t.Fatal("ticket lost part scope")
	}
	if err = a.libraries.Delete(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}
	w = call("GET", "/book", "")
	if w.Code == 200 {
		t.Fatal("deleted library still readable")
	}
	if err = a.users.RevokeOwnerSession(ctx, token); err != nil {
		t.Fatal(err)
	}
	w = call("GET", "/book", "")
	if w.Code != 401 {
		t.Fatalf("revoked session: %d", w.Code)
	}

}
