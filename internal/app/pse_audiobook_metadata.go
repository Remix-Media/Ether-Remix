package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/pse/audiobookmetadata"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/safefetch"
)

func (a *App) audiobookMetadata() *audiobookmetadata.Service {
	rt := pseRuntimeOf(a)
	rt.bookMetadataOnce.Do(func() {
		rt.bookMetadata = audiobookmetadata.New(a.db, (&safefetch.Guard{}).Client(egress.Client(egress.CapMetadata, 20*time.Second)))
	})
	return rt.bookMetadata
}

type pseLocalBook struct {
	audiobookmetadata.Seed
	Matched *audiobookmetadata.Book `json:"matched,omitempty"`
}

func (a *App) pseLocalBooks(ctx context.Context) ([]pseLocalBook, map[string][]localmedia.File, error) {
	files, err := (&localmedia.Library{DB: a.db}).Files(ctx, "audiobook")
	if err != nil {
		return nil, nil, err
	}
	roots := map[string][]localmedia.File{}
	for _, f := range files {
		roots[f.RootID] = append(roots[f.RootID], f)
	}
	out := []pseLocalBook{}
	members := map[string][]localmedia.File{}
	for root, list := range roots {
		items := localmedia.AudiobookItems(list)
		byFile := map[string]localmedia.File{}
		for _, f := range list {
			byFile["file-"+strconv.FormatInt(f.ID, 10)] = f
		}
		for _, item := range items {
			if item.Level != "part" {
				continue
			}
			members[root+"/"+item.ParentID] = append(members[root+"/"+item.ParentID], byFile[item.ID])
		}
		for _, item := range items {
			if item.Level != "book" {
				continue
			}
			seed := audiobookmetadata.Seed{Root: root, ID: item.ID, Title: item.Title}
			for _, f := range members[root+"/"+item.ID] {
				merge := func(dst *string, value string) {
					value = strings.TrimSpace(value)
					if value == "" {
						return
					}
					if *dst != "" && !strings.EqualFold(*dst, value) {
						seed.Conflicting = true
					}
					*dst = value
				}
				merge(&seed.Author, f.Author)
				merge(&seed.Narrator, f.Narrator)
				merge(&seed.ASIN, audiobookmetadata.NormalizeASIN(f.ASIN))
				seed.Duration += f.Duration
				if f.Duration <= 0 {
					seed.Conflicting = true
				}
				if f.Language != "" && !audiobookmetadata.French(f.Language) {
					seed.Conflicting = true
				}
			}
			saved, e := a.audiobookMetadata().Saved(ctx, root, item.ID)
			if e != nil {
				return nil, nil, e
			}
			out = append(out, pseLocalBook{seed, saved})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, members, nil
}
func (a *App) pseAudiobookMetadataAPI(w http.ResponseWriter, r *http.Request) {
	ctx, actor, admin := a.ownedActor(r)
	if actor <= 0 || !admin {
		http.Error(w, "administrateur requis", 403)
		return
	}
	s := a.audiobookMetadata()
	enabled := pseenv.Get("PSE_AUDIOBOOK_METADATA") == "on"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	var value any
	var err error
	if r.Method == "GET" && r.URL.Path == "/audiobook-metadata/status" {
		stats, e := s.Stats(ctx)
		err = e
		value = map[string]any{"enabled": enabled, "cache": stats, "ttlDays": 7}
	} else if r.Method == "GET" && r.URL.Path == "/audiobook-metadata/local" {
		value, _, err = a.pseLocalBooks(ctx)
	} else if r.Method == "POST" {
		var body struct {
			Root    string `json:"root"`
			ID      string `json:"id"`
			Query   string `json:"query"`
			ASIN    string `json:"asin"`
			Manual  bool   `json:"manual"`
			Refresh bool   `json:"refresh"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
			http.Error(w, "requête invalide", 400)
			return
		}
		if !enabled && r.URL.Path != "/audiobook-metadata/remove" {
			http.Error(w, "activez le fournisseur pour cette opération", 409)
			return
		}
		switch r.URL.Path {
		case "/audiobook-metadata/search":
			value, err = s.Search(ctx, body.Query)
		case "/audiobook-metadata/lookup":
			if body.Refresh {
				value, err = s.Refresh(ctx, body.ASIN)
			} else {
				value, err = s.Lookup(ctx, body.ASIN)
			}
		case "/audiobook-metadata/identify", "/audiobook-metadata/apply", "/audiobook-metadata/remove":
			var books []pseLocalBook
			var files map[string][]localmedia.File
			books, files, err = a.pseLocalBooks(ctx)
			var selected *pseLocalBook
			for i := range books {
				if books[i].Root == body.Root && books[i].ID == body.ID {
					selected = &books[i]
					break
				}
			}
			if err == nil && selected == nil {
				err = errors.New("livre local introuvable")
			}
			if err == nil {
				seed := selected.Seed
				changed := false
				switch r.URL.Path {
				case "/audiobook-metadata/remove":
					err = s.Remove(ctx, seed.Root, seed.ID)
					changed = err == nil
				case "/audiobook-metadata/identify":
					var result audiobookmetadata.Result
					if seed.ASIN != "" {
						result, err = s.Lookup(ctx, seed.ASIN)
					} else {
						result, err = s.Search(ctx, seed.Title+" "+seed.Author)
					}
					if err == nil {
						book, ok := audiobookmetadata.Select(seed, result.Books)
						if !ok {
							value = map[string]any{"applied": false, "reason": "Édition incertaine : choisissez et vérifiez une correspondance manuelle.", "books": result.Books, "stale": result.Stale}
						} else if result.Stale {
							err = errors.New("cache de secours : actualisez le fournisseur avant une nouvelle association")
						} else {
							err = s.Save(ctx, seed, book)
							changed = err == nil
							value = map[string]bool{"applied": err == nil}
						}
					}
				case "/audiobook-metadata/apply":
					if !body.Manual {
						err = errors.New("vérification explicite de l'édition requise")
						break
					}
					var result audiobookmetadata.Result
					result, err = s.Lookup(ctx, body.ASIN)
					if err == nil {
						if result.Stale {
							err = errors.New("cache de secours : fournisseur indisponible")
						} else {
							err = s.Save(ctx, seed, result.Books[0])
							changed = err == nil
							value = map[string]bool{"applied": err == nil}
						}
					}
				}
				if err == nil && changed { // Re-publish only this book and its unchanged local parts, never rescan files.
					root := localmedia.Root{ID: seed.Root, Kind: "audiobook"}
					err = a.db.QueryRowContext(ctx, "SELECT name FROM pse_local_roots WHERE id=?", root.ID).Scan(&root.Name)
					if err == nil {
						err = a.publishLocalAudiobooks(ctx, root, files[seed.Root+"/"+seed.ID])
					}
					if err != nil {
						if selected.Matched != nil {
							_ = s.Save(ctx, seed, *selected.Matched)
						} else {
							_ = s.Remove(ctx, seed.Root, seed.ID)
						}
					}
				}
			}
		default:
			http.NotFound(w, r)
			return
		}
	} else {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		w.WriteHeader(400)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "audiobook_metadata", "message": err.Error()}})
		return
	}
	_ = json.NewEncoder(w).Encode(value)
}

func (a *App) pseEnrichLocalBooks(ctx context.Context, root string, items []core.KindItem) error {
	authors := make(map[string]json.RawMessage)
	for i := range items {
		if items[i].Level != "book" {
			continue
		}
		b, err := a.audiobookMetadata().Saved(ctx, root, items[i].ID)
		if err != nil {
			return err
		}
		if b != nil {
			audiobookmetadata.Overlay(&items[i], *b)
			authors[items[i].ID] = items[i].Fields["authors"]
		}
	}
	// Plex reads the artist from each track. Share the matched credit
	// without replacing the part's local title, duration or identity.
	for i := range items {
		part := &items[i]
		if credit := authors[part.ParentID]; part.Level == "part" && credit != nil {
			if part.Fields == nil {
				part.Fields = map[string]json.RawMessage{}
			}
			part.Fields["authors"] = credit
		}
	}
	return nil
}
