package app

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/plugins"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
)

func (a *App) localAudiobookLibraryAllowed(ctx context.Context, lib core.Library) bool {
	if !strings.HasPrefix(lib.PluginID, localmedia.AudiobookPluginPrefix) {
		return true
	}
	root := strings.TrimPrefix(lib.PluginID, localmedia.AudiobookPluginPrefix)
	return mediaaccess.Allowed(ctx, a.db, "local:"+root, core.CatalogViewerID(ctx))
}

// A server-managed content declaration reuses the normal library, client and
// progress pipeline. Its hosted code has no network or filesystem permission;
// only the host can bind scanned files to playable item keys.
func localAudiobookManifest(root localmedia.Root) []byte {
	raw, _ := json.Marshal(map[string]any{
		"id": localmedia.AudiobookPluginID(root.ID), "version": "1.2.0", "name": root.Name,
		"ether": map[string]any{"protocol": 1, "kind": "content", "summary": "Livres audio locaux",
			"runtime":      map[string]any{"kind": "hosted", "entry": "dist/plugin.js"},
			"capabilities": []string{"catalog_provider", "kind_resolver"},
			"contributes": map[string]any{"mediaKinds": []any{map[string]any{
				"key": "audiobooks", "label": "Livres audio", "media": "audiobook",
				"library": map[string]any{"name": root.Name},
				"levels":  []any{map[string]any{"key": "book", "label": "Livre", "role": "audiobook", "container": true}, map[string]any{"key": "part", "label": "Partie", "role": "track", "playable": true}},
				"fields":  pseAudiobookFields(),
				"browse":  map[string]any{"facets": []string{"authors"}},
				"sync":    map[string]any{"mode": "push"},
			}}},
		},
	})
	return raw
}

func (a *App) publishLocalAudiobooks(ctx context.Context, root localmedia.Root, files []localmedia.File) error {
	rt := a.pluginsRT
	if rt == nil || rt.mgr == nil || rt.pluginitems == nil {
		return errors.New("catalogue de plugins indisponible")
	}
	id := localmedia.AudiobookPluginID(root.ID)
	if record, err := rt.mgr.Get(ctx, id); errors.Is(err, plugins.ErrNotFound) || (err == nil && (record.Version == "1.0.0" || record.Version == "1.1.0")) {
		preview, err := rt.mgr.PreviewInstall(ctx, plugins.Source{Kind: "studio", Manifest: localAudiobookManifest(root), Files: map[string][]byte{"dist/plugin.js": []byte(`globalThis.handle = function(req) { return {status:200,headers:{"Content-Type":"application/json"},body:req.path.includes("resolve") ? {sources:[]} : {items:[],status:"ok"}}; };`)}})
		if err != nil {
			return err
		}
		if _, err = rt.mgr.Install(ctx, preview, plugins.InstallOptions{AcceptAddedPermissions: true}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	items := localmedia.AudiobookItems(files)
	if err := a.pseEnrichLocalBooks(ctx, root.ID, items); err != nil {
		return err
	}
	for start := 0; start < len(items); start += 100 {
		end := min(start+100, len(items))
		if _, err := rt.pluginitems.KindUpsert(ctx, id, "audiobooks", items[start:end]); err != nil {
			return err
		}
	}
	// Store the host-owned key binding separately from untrusted plugin hints.
	for _, f := range files {
		item, _, err := rt.pluginitems.GetByExternal(ctx, id, "audiobooks", "file-"+strconv.FormatInt(f.ID, 10))
		if err != nil {
			return err
		}
		if _, err = a.db.ExecContext(ctx, "UPDATE pse_local_files SET title_key=? WHERE id=? AND root_id=? AND kind='audiobook'", item.Key, f.ID, root.ID); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) isLocalAudiobook(ctx context.Context, key core.RatingKey) bool {
	var n int
	return a.db != nil && a.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pse_local_files WHERE title_key=? AND kind='audiobook'", key).Scan(&n) == nil && n > 0
}

func (a *App) openLocalAudiobook(ctx context.Context, viewer *core.Viewer, key core.RatingKey) (*frontend.KindMedia, error) {
	if viewer == nil || a.pluginsRT == nil {
		return nil, core.ErrNotFound
	}
	// Enforce both regular library policies and per-folder sharing at every open.
	ctx = core.WithCatalogViewer(ctx, viewer)
	if _, err := a.pluginPlayableTitle(ctx, a.pluginsRT.kindCatalog, viewer, key); err != nil {
		return nil, err
	}
	var id int64
	if err := a.db.QueryRowContext(ctx, "SELECT id FROM pse_local_files WHERE title_key=? AND kind='audiobook' AND "+mediaaccess.Predicate("'local:'||root_id", viewer.ID), key).Scan(&id); err != nil {
		return nil, core.ErrNotFound
	}
	file, meta, err := (&localmedia.Library{DB: a.db}).Open(ctx, id)
	if err != nil {
		return nil, err
	}
	source := &localmedia.Source{File: file, Meta: meta, ID: "remix-local-book:" + strconv.FormatInt(id, 10)}
	return &frontend.KindMedia{ReaderAt: source, Closer: source, MediaSource: source, Size: meta.Size, MIME: meta.MIME, Name: meta.Name, Duration: time.Duration(meta.Duration) * time.Second, Release: core.Release{ID: source.ID, Name: meta.Name, Size: meta.Size, Indexer: "Livres audio locaux"}}, nil
}

func pseAudiobookFields() []any {
	fields := []any{map[string]any{"key": "durationSec", "type": "duration", "label": "Durée"}}
	for _, f := range []struct{ key, kind, label string }{{"asin", "string", "ASIN"}, {"authors", "people", "Auteurs"}, {"narrators", "people", "Narrateurs"}, {"language", "string", "Langue"}, {"publisher", "string", "Éditeur"}, {"genres", "strings", "Genres"}, {"series", "string", "Série"}, {"series_position", "string", "Tome"}} {
		fields = append(fields, map[string]any{"key": f.key, "type": f.kind, "label": f.label})
	}
	return fields
}
