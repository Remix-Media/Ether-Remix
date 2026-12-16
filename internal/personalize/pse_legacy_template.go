package personalize

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
)

// Pre-pages snapshots kept collection row placements in a separate part.
// Convert both parts together, retaining the current collection audience.
func (e *Engine) prepareLegacyTemplate(ctx context.Context, raw json.RawMessage, parts map[string]json.RawMessage) (json.RawMessage, error) {
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(raw, &shape); err != nil {
		return nil, err
	}
	if _, ok := shape["pages"]; ok {
		return raw, nil
	}
	var items []struct {
		ID      int64
		Fields  map[string]json.RawMessage
		Targets struct {
			HomeRow    bool `json:"homeRow"`
			SectionRow bool `json:"sectionRow"`
			Schedule   *struct {
				core.Schedule
				StartDate string   `json:"startDate"`
				EndDate   string   `json:"endDate"`
				Devices   []string `json:"devices"`
			} `json:"schedule"`
		}
	}
	if len(parts["collections"]) > 0 {
		if err := json.Unmarshal(parts["collections"], &items); err != nil {
			return nil, err
		}
	}
	var placements []LegacyCollectionPlacement
	for _, item := range items {
		var slug, specJSON string
		if err := e.store.db.QueryRowContext(ctx, `SELECT slug,spec_json FROM collections_specs WHERE id=?`, item.ID).Scan(&slug, &specJSON); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue // deleted since the snapshot
			}
			return nil, err
		}
		var sp core.CollectionSpec
		if err := json.Unmarshal([]byte(specJSON), &sp); err != nil {
			return nil, err
		}
		if b, ok := item.Fields["enabled"]; ok {
			var enabled bool
			if err := json.Unmarshal(b, &enabled); err != nil {
				return nil, err
			}
			sp.Disabled = core.CollectionDisabled(!enabled)
		}
		id := slug
		if id == "" {
			id = fmt.Sprint(item.ID)
		}
		p := LegacyCollectionPlacement{ID: id, MediaType: sp.MediaType, Enabled: !bool(sp.Disabled), HomeRow: item.Targets.HomeRow, SectionRow: item.Targets.SectionRow}
		if sp.Users != nil && !sp.Users.All {
			p.Viewers = append([]int64{}, sp.Users.IDs...)
		}
		if sc := item.Targets.Schedule; sc != nil {
			p.When = &sc.Schedule
			if sc.StartDate != "" || sc.EndDate != "" {
				p.When.Dates = []core.DateRange{{From: sc.StartDate, To: sc.EndDate}}
			}
		}
		placements = append(placements, p)
	}
	pages, err := e.convertLegacyLayout(ctx, string(raw), placements)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Pages []core.RowPage `json:"pages"`
	}{pages})
}
