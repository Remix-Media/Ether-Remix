package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/plugins"
	"github.com/braedonsaunders/ether/internal/pse/audiobookmetadata"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
)

func TestLocalBookPlexHTTP(t *testing.T) {
	a := setupTestAppOwner(t)
	ctx := t.Context()
	u, err := a.users.Authenticate(ctx, "test-owner")
	if err != nil {
		t.Fatal(err)
	}
	ctx = core.WithCatalogViewer(ctx, u)
	dir := t.TempDir()
	file := filepath.Join(dir, "Volume.m4b")
	const chapters = 2
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("requires ffmpeg")
	}
	meta := filepath.Join(dir, "chapters.txt")
	if err = os.WriteFile(meta, []byte(";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=1000\ntitle=First\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=1000\nEND=2000\ntitle=Second\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, e := exec.CommandContext(ctx, ff, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=330:duration=2", "-i", meta, "-map_metadata", "1", "-map_chapters", "1", "-c:a", "aac", "-y", file).CombinedOutput(); e != nil {
		t.Fatalf("fixture %v %s", e, out)
	}
	l := &localmedia.Library{DB: a.db, Publish: a.publishLocalMedia, Probe: func(context.Context, *os.File, string) (localmedia.File, error) {
		return localmedia.File{Duration: 2, MIME: "audio/mp4", Author: "Local tag"}, nil
	}}
	if err = l.Add(ctx, localmedia.Root{Name: "Spoken fixture", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	roots, err := l.Roots(ctx)
	if err != nil || len(roots) != 1 {
		t.Fatalf("roots: %d %v", len(roots), err)
	}
	// Existing libraries declared the authors field but no browse facet.
	// A scan must upgrade that manifest before Plex can expose the artist.
	var legacy plugins.Manifest
	if err := json.Unmarshal(localAudiobookManifest(roots[0]), &legacy); err != nil {
		t.Fatal(err)
	}
	legacy.Version = "1.1.0"
	legacy.Ether.Contributes.MediaKinds[0].Browse.Facets = nil
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := a.pluginsRT.mgr.PreviewInstall(ctx, plugins.Source{Kind: "studio", Manifest: raw,
		Files: map[string][]byte{"dist/plugin.js": []byte(`function handle() { return {status:200,body:{status:"ok"}}; }`)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.pluginsRT.mgr.Install(ctx, preview, plugins.InstallOptions{AcceptAddedPermissions: true}); err != nil {
		t.Fatal(err)
	}
	if err = l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := a.pluginsRT.pluginitems.KindItems(ctx, localmedia.AudiobookPluginID(roots[0].ID), "audiobooks", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var book, leaf core.KindItem
	for _, i := range page.Items {
		if i.Level == "book" {
			book = i
		} else {
			leaf = i
		}
	}
	if book.Key == 0 || leaf.Key == 0 {
		t.Fatal("missing items")
	}
	match := audiobookmetadata.Book{
		ASIN: "B00YN5VOVM", Title: "Titre enrichi", Authors: []audiobookmetadata.Person{{Name: "Auteur corrigé"}},
		Language: "french", Region: "fr", Duration: 1, Format: "unabridged",
	}
	if err := a.audiobookMetadata().Save(ctx, audiobookmetadata.Seed{Root: roots[0].ID, ID: book.ID}, match); err != nil {
		t.Fatal(err)
	}
	if err := l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(a.Handler())
	defer server.Close()
	a.frontends.start(ctx, server.Listener.Addr())
	defer a.frontends.stop()
	get := func(method, path, rng string) (int, []byte) {
		req, e := http.NewRequestWithContext(ctx, method, server.URL+path, nil)
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Plex-Token", "test-owner")
		req.Header.Set("X-Ether-Request", "1")
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if e != nil {
			t.Fatal(e)
		}
		t.Log(method, strings.Split(path, "?")[0], resp.StatusCode, len(b))
		return resp.StatusCode, b
	}
	_, b := get("POST", "/ether/api/audiobook-reader/prepare?part=0&chapters=1&ref="+url.QueryEscape(book.Ref.String()), "")
	var read struct {
		Chapters []struct {
			Title      string
			Start, End float64
		}
	}
	if err = json.Unmarshal(b, &read); err != nil || len(read.Chapters) != chapters || read.Chapters[1].Start <= 0 {
		t.Errorf("chapters %d/%d, %v", len(read.Chapters), chapters, err)
	}
	_, b = get("GET", "/library/sections", "")
	if !strings.Contains(string(b), "Spoken fixture") {
		t.Error("private section missing for owner")
	}
	status, b := get("GET", fmt.Sprintf("/library/metadata/%d/children", book.Key), "")
	var mc struct {
		MediaContainer struct {
			Metadata []struct {
				GrandparentTitle string
				Media            []struct{ Part []struct{ Key string } }
			}
		}
	}
	if status != 200 || json.Unmarshal(b, &mc) != nil || len(mc.MediaContainer.Metadata) != 1 || len(mc.MediaContainer.Metadata[0].Media) == 0 || len(mc.MediaContainer.Metadata[0].Media[0].Part) == 0 {
		t.Fatalf("missing parts, status %d", status)
	}
	if got := mc.MediaContainer.Metadata[0].GrandparentTitle; got != match.Authors[0].Name {
		t.Errorf("Plex track credits %q instead of the matched author", got)
	}
	status, _ = get("GET", fmt.Sprintf("/library/metadata/%d", leaf.Key), "")
	if status != 200 {
		t.Error("leaf unavailable")
	}

	part := mc.MediaContainer.Metadata[0].Media[0].Part[0].Key
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	for _, pos := range []int64{0, st.Size() / 2, st.Size() - 2048} {
		code, data := get("GET", part, fmt.Sprintf("bytes=%d-%d", pos, pos+2047))
		want := make([]byte, 2048)
		if _, err = f.ReadAt(want, pos); err != nil || code != 206 || !bytes.Equal(want, data) {
			t.Errorf("invalid range at %d: %d %v", pos, code, err)
		}
	}
}
