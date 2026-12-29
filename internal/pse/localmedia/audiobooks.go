package localmedia

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

const AudiobookPluginPrefix = "remix.localbooks."

func AudiobookPluginID(root string) string { return AudiobookPluginPrefix + root }

// AudiobookItems groups multipart files by directory, never just by album tag.
// Files directly in the root are individual books. Stable path-derived IDs
// preserve progress across scans and metadata changes.
func AudiobookItems(files []File) []core.KindItem {
	groups := map[string][]File{}
	for _, f := range files {
		dir := filepath.Dir(f.Path)
		if dir == "." {
			dir = f.Path
		}
		groups[dir] = append(groups[dir], f)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := []core.KindItem{}
	for _, dir := range keys {
		parts := groups[dir]
		sort.Slice(parts, func(i, j int) bool {
			a, b := parts[i], parts[j]
			if a.Disc != b.Disc {
				return a.Disc < b.Disc
			}
			if a.Number != b.Number {
				return a.Number < b.Number
			}
			return naturalLess(a.Path, b.Path)
		})
		id := "book-" + strconv.FormatInt(ID("audiobook", dir, 0), 10)
		title := parts[0].Album
		if filepath.Dir(parts[0].Path) == "." {
			title = parts[0].Name
		}
		if title == "" {
			title = filepath.Base(dir)
		}
		duration := 0
		author := strings.TrimSpace(parts[0].Author)
		for _, f := range parts {
			duration += f.Duration
			if !strings.EqualFold(author, strings.TrimSpace(f.Author)) {
				author = ""
			}
		}
		rawDuration, _ := json.Marshal(duration)
		fields := map[string]json.RawMessage{"durationSec": rawDuration}
		if author != "" {
			fields["authors"], _ = json.Marshal([]map[string]string{{"name": author}})
		}
		out = append(out, core.KindItem{ID: id, Level: "book", Title: title, ChildCount: len(parts), Fields: fields})
		for i, f := range parts {
			dur, _ := json.Marshal(f.Duration)
			part := map[string]json.RawMessage{"durationSec": dur}
			if authors := fields["authors"]; authors != nil {
				part["authors"] = authors
			}
			out = append(out, core.KindItem{ID: "file-" + strconv.FormatInt(f.ID, 10), ParentID: id, Level: "part", Index: i + 1, Title: f.Name, Playable: true, Fields: part})
		}
	}
	return out
}

// Compare digit runs numerically so chapter 2 precedes chapter 10 even without tags.
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for len(a) > 0 && len(b) > 0 {
		if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			i, j := 0, 0
			for i < len(a) && a[i] >= '0' && a[i] <= '9' {
				i++
			}
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			x, y := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(x) != len(y) {
				return len(x) < len(y)
			}
			if x != y {
				return x < y
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}
