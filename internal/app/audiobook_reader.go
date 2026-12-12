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

	"github.com/braedonsaunders/ether/internal/audiobook"
	"github.com/braedonsaunders/ether/internal/auth"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/kindstream"
	"github.com/braedonsaunders/ether/internal/pluginitems"
	"github.com/braedonsaunders/ether/internal/plugins/frontendadapter"
	"github.com/braedonsaunders/ether/internal/transcode"
)

type audiobookPart struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
}
type audiobookChapter struct {
	Title string  `json:"title"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Header-only authentication keeps credentials out of stream URLs. Actual media
// uses Ether's existing short-lived, viewer/item/part-scoped ticket endpoint.
func (a *App) audiobookReaderHandler(grants *identity.Grants) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token := strings.TrimSpace(r.Header.Get("X-Plex-Token"))
		if token == "" {
			token = strings.TrimSpace(r.Header.Get("X-Ether-Admin-Token"))
		}
		if token == "" {
			token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		var viewer *core.Viewer
		var err error
		if grants != nil && core.IsGrantCredential(token) {
			viewer, err = grants.Resolve(r.Context(), "owner", token)
			if err != nil {
				viewer, err = grants.Resolve(r.Context(), "viewer-portal", token)
			}
		} else if a.users != nil && auth.IsOwnerSession(token) {
			viewer, err = a.users.OwnerSession(r.Context(), token)
		} else if a.users != nil && token != "" {
			viewer, err = a.users.Authenticate(r.Context(), token)
		}
		if err != nil || viewer == nil {
			libError(w, 401, "Sign in required")
			return
		}
		r = r.WithContext(core.WithCatalogViewer(r.Context(), viewer))
		if r.Method != "GET" && r.Header.Get("X-Ether-Request") != "1" {
			libError(w, 403, "Request header required")
			return
		}
		if a.pluginsRT == nil || a.pluginsRT.kindResolver == nil || a.pluginsRT.adapterTickets == nil {
			libError(w, 503, "Audiobook sources unavailable")
			return
		}
		ref, err := core.ParseItemRef(r.URL.Query().Get("ref"))
		if err != nil {
			libError(w, 400, "Invalid book")
			return
		}
		item, lib, err := a.pluginsRT.pluginitems.GetByRef(r.Context(), ref)
		if err != nil {
			libError(w, 404, "Book not found")
			return
		}
		// Local book containers open their children in the library browser. A
		// leaf drawer still reads and saves the whole book's multipart state.
		if strings.HasPrefix(ref.Plugin(), "remix.localbooks.") && item.ParentID != "" {
			ref = core.NewItemRef(ref.Plugin(), ref.Kind(), item.ParentID)
			item, lib, err = a.pluginsRT.pluginitems.GetByRef(r.Context(), ref)
			if err != nil {
				libError(w, 404, "Book not found")
				return
			}
		}
		piv, mediaErr := a.pluginsRT.kindCatalog.Item(r.Context(), item.Key)
		if mediaErr != nil || piv.Title.MediaClass != core.MediaClassAudiobook {
			libError(w, 400, "An audiobook is required")
			return
		}
		// Recheck viewer library/content rights on every operation, including state.
		parts, err := a.pluginsRT.kindResolver.KindParts(r.Context(), viewer, item.Key)
		if err != nil {
			libError(w, 403, "Book access denied")
			return
		}
		leaves := []frontend.KindLeaf{}
		if len(parts) == 0 && !item.Playable {
			leaves, err = a.pluginsRT.kindResolver.KindLeaves(r.Context(), viewer, item.Key)
			if err != nil || len(leaves) == 0 || len(leaves) > 500 {
				libError(w, 404, "No playable parts")
				return
			}
			sort.SliceStable(leaves, func(i, j int) bool { return leaves[i].Index < leaves[j].Index })
			for i, leaf := range leaves {
				parts = append(parts, frontend.KindPart{Index: i, Name: leaf.Title, Duration: leaf.Duration})
			}
		}
		store := audiobook.Store{DB: a.db}
		switch r.URL.Path {
		case "/book":
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			state, err := store.Get(r.Context(), viewer.ID, ref.String())
			if err != nil {
				libError(w, 500, "Cannot read progress")
				return
			}
			out := make([]audiobookPart, 0, len(parts))
			for _, p := range parts {
				out = append(out, audiobookPart{p.Name, p.Duration.Seconds()})
			}
			if len(out) == 0 {
				out = append(out, audiobookPart{Name: item.Title})
			}
			libJSON(w, 200, map[string]any{"title": item.Title, "ref": ref.String(), "parts": out, "state": state, "chapters": core.ExtractKindItemChaptersFromItem(item)})
		case "/state":
			if r.Method != "PUT" {
				w.WriteHeader(405)
				return
			}
			var next audiobook.State
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&next) != nil {
				libError(w, 400, "Invalid state")
				return
			}
			count := len(parts)
			if count == 0 {
				count = 1
			}
			if next.Part >= count {
				libError(w, 400, "Invalid part")
				return
			}
			for _, b := range next.Bookmarks {
				if b.Part >= count {
					libError(w, 400, "Invalid bookmark part")
					return
				}
			}
			durations := make([]float64, len(parts))
			for i, p := range parts {
				durations[i] = p.Duration.Seconds()
			}
			if global, ok := audiobook.GlobalPosition(durations, next.Part, next.Position); ok {
				next.GlobalPosition = global
			} else {
				next.GlobalPosition = 0
			}
			saved, err := store.Save(r.Context(), viewer.ID, ref.String(), next)
			if errors.Is(err, audiobook.ErrConflict) {
				libError(w, 409, "Progress changed on another device; reload before resuming")
				return
			}
			if errors.Is(err, audiobook.ErrInvalid) {
				libError(w, 400, "Invalid state")
				return
			}
			if err != nil {
				libError(w, 500, "Cannot save progress")
				return
			}
			if a.state != nil {
				total := 0.0
				known := len(durations) > 0
				for _, d := range durations {
					if d <= 0 {
						known = false
					}
					total += d
				}
				if known {
					_ = a.state.Progress(r.Context(), viewer.ID, item.Key, time.Duration(saved.GlobalPosition*float64(time.Second)), time.Duration(total*float64(time.Second)), "paused")
				}
			}
			libJSON(w, 200, saved)
		case "/prepare":
			if r.Method != "POST" {
				w.WriteHeader(405)
				return
			}
			part, err := strconv.Atoi(r.URL.Query().Get("part"))
			if err != nil || part < 0 || part >= max(1, len(parts)) {
				libError(w, 400, "Invalid part")
				return
			}
			var idx *int
			if len(parts) > 0 {
				idx = &part
			}
			streamRef := ref.String()
			streamKey := item.Key
			if len(leaves) > 0 {
				streamKey = leaves[part].Key
				idx = nil
				refs, e := a.pluginsRT.kindResolver.RefsForKeys(r.Context(), viewer, []core.RatingKey{streamKey})
				if e != nil || refs[streamKey] == "" {
					libError(w, 404, "Part not found")
					return
				}
				streamRef = refs[streamKey].String()
			}
			chapters := []audiobookChapter{}
			if len(parts) <= 1 {
				for _, ch := range core.ExtractKindItemChaptersFromItem(item) {
					chapters = append(chapters, audiobookChapter{ch.Title, ch.Start.Seconds(), ch.End.Seconds()})
				}
			}
			// Probe only on explicit playback preparation; native MP4/M4B atom reads
			// are bounded, use the existing resolver/proxy and do not download the book.
			if r.URL.Query().Get("chapters") == "1" && len(chapters) == 0 {
				probeCtx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
				defer cancel()
				var media *frontend.KindMedia
				var e error
				if idx == nil && a.isLocalAudiobook(probeCtx, streamKey) {
					media, e = a.openLocalAudiobook(probeCtx, viewer, streamKey)
				} else if idx == nil {
					media, e = a.pluginsRT.kindResolver.OpenKind(probeCtx, viewer, streamKey, nil)
				} else {
					media, e = a.pluginsRT.kindResolver.OpenKindPart(probeCtx, viewer, streamKey, part, nil)
				}
				if e == nil {
					info, probeErr := transcode.ProbeAudioHeader(probeCtx, media, media.Size, kindstream.DefaultDurationProbeBudget)
					if probeErr == nil && info != nil {
						for _, ch := range info.Chapters {
							chapters = append(chapters, audiobookChapter{ch.Title, ch.Start.Seconds(), ch.End.Seconds()})
						}
					}
					media.Close()
				}
			}
			url, err := a.pluginsRT.adapterTickets.StreamURL(frontendadapter.StreamGrant{ViewerID: viewer.ID, ItemID: streamRef, Adapter: ref.Plugin(), PartIndex: idx})
			if err != nil {
				libError(w, 503, "Cannot prepare stream")
				return
			}
			libJSON(w, 200, map[string]any{"url": url, "chapters": chapters})
		case "/recommendations":
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			page, err := a.pluginsRT.pluginitems.Browse(r.Context(), pluginitems.BrowseQuery{LibraryID: lib, Level: item.Level, Limit: 100, NoTotal: true, ViewerID: viewer.ID})
			if err != nil {
				libError(w, 500, "Cannot read recommendations")
				return
			}
			type suggestion struct {
				Ref   string `json:"ref"`
				Title string `json:"title"`
				Score int    `json:"score"`
			}
			profiles := []core.KindItem{item}
			if recent, e := store.Recent(r.Context(), viewer.ID); e == nil {
				for _, rawRef := range recent {
					historyRef, e := core.ParseItemRef(rawRef)
					if e != nil || historyRef == item.Ref {
						continue
					}
					prior, priorLib, e := a.pluginsRT.pluginitems.GetByRef(r.Context(), historyRef)
					if e != nil || priorLib != lib {
						continue
					}
					if _, e = a.pluginsRT.kindResolver.KindParts(r.Context(), viewer, prior.Key); e == nil {
						profiles = append(profiles, prior)
					}
				}
			}
			out := []suggestion{}
			for _, candidate := range page.Items {
				if candidate.Ref == item.Ref {
					continue
				}
				score := 0
				for _, field := range []string{"authors", "narrators", "genres"} {
					sourceWords := []string{}
					for _, profile := range profiles {
						sourceWords = append(sourceWords, audioCredits(profile.Fields[field])...)
					}
					for _, word := range audioCredits(candidate.Fields[field]) {
						for _, known := range sourceWords {
							if word == known {
								score++
								break
							}
						}
					}
				}
				if score == 0 {
					continue
				}
				if _, e := a.pluginsRT.kindResolver.KindParts(r.Context(), viewer, candidate.Key); e != nil {
					continue
				}
				prior, e := store.Get(r.Context(), viewer.ID, candidate.Ref.String())
				if e == nil && prior.Updated > 0 {
					score--
				}
				if score > 0 {
					out = append(out, suggestion{candidate.Ref.String(), candidate.Title, score})
				}
			}
			sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
			if len(out) > 8 {
				out = out[:8]
			}
			libJSON(w, 200, out)
		default:
			w.WriteHeader(404)
		}
	})
}
func audioCredits(raw json.RawMessage) []string {
	var values []any
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	out := []string{}
	for _, v := range values {
		switch x := v.(type) {
		case string:
			out = append(out, strings.ToLower(x))
		case map[string]any:
			if name, ok := x["name"].(string); ok {
				out = append(out, strings.ToLower(name))
			}
		}
	}
	return out
}
