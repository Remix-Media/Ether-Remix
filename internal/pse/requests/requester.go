package requests

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

// Requester identifies a Seerr account on one server, independently of the Remix viewer.
type Requester struct {
	ID     int64  `json:"id"`
	Server string `json:"server"`
}
type requesterOption struct {
	Requester
	Name string `json:"name"`
}

func displayName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if strings.Contains(name, "@") || len([]rune(name)) > 60 {
		return ""
	}
	return name
}

// Filter keeps the collection's order. It cannot grant membership or enable a source.
func (r Requester) Filter(ctx context.Context, db *sql.DB, keys []core.RatingKey) ([]core.RatingKey, error) {
	c := Load()
	if r.ID <= 0 || !c.Enabled || c.Base == "" || r.Server != c.dispatchScope() {
		return []core.RatingKey{}, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT title_key FROM pse_requests WHERE scope=? AND owner=? AND missing=0 AND state IN ('VF','VOSTFR','indexed','partial')`, c.scope(), r.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[core.RatingKey]bool{}
	for rows.Next() {
		var k core.RatingKey
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		seen[k] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]core.RatingKey, 0, len(keys))
	for _, k := range keys {
		if seen[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

// DroppedNeedle receives album IDs without a user. Suggest a label only when the
// complete SeerrNG list identifies one requester. Never use it to pick a viewer.
func (s *Service) AlbumRequester(ctx context.Context, c Config, item Audio) string {
	if !c.AudioEnabled() || item.Kind != "music" {
		return ""
	}
	group, release, ok := strings.Cut(item.Source, "/")
	if !ok || !mbid.MatchString(group) {
		return ""
	}
	client := Client{Config: c, HTTP: s.http}
	var owner int64
	var label string
	seen := map[int]bool{}
	total := -1
	for {
		var page struct {
			PageInfo struct{ Results *int }
			Results  []struct {
				ID, Status       int
				Type, VariantKey string
				Media            struct{ MbID, MusicServiceType string }
				RequestedBy      struct {
					ID          int64
					DisplayName string
				}
			}
		}
		if err := client.call(ctx, fmt.Sprintf("request?mediaType=music&take=50&skip=%d", len(seen)), nil, &page); err != nil || page.PageInfo.Results == nil || page.Results == nil {
			return ""
		}
		n := *page.PageInfo.Results
		if n < 0 || n > 50000 || total >= 0 && total != n || len(page.Results) > 50 {
			return ""
		}
		total = n
		for _, r := range page.Results {
			if r.ID <= 0 || seen[r.ID] {
				return ""
			}
			seen[r.ID] = true
			if r.Type != "music" || (r.Status != 2 && r.Status != 5) || !strings.EqualFold(r.Media.MbID, group) || (r.VariantKey != "" && !strings.EqualFold(r.VariantKey, release)) || (r.Media.MusicServiceType != "" && r.Media.MusicServiceType != "droppedneedle") {
				continue
			}
			if r.RequestedBy.ID <= 0 || (owner != 0 && owner != r.RequestedBy.ID) {
				return ""
			}
			owner = r.RequestedBy.ID
			label = strings.TrimSpace(fmt.Sprintf("%s #%d", displayName(r.RequestedBy.DisplayName), owner))
		}
		if len(seen) == total && Load() == c {
			return label
		}
		if len(seen) >= total || len(page.Results) == 0 {
			return ""
		}
	}
}
