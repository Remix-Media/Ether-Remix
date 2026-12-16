package themes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/braedonsaunders/ether/internal/pse/layouts"
)

// LayoutTemplatePart carries the names and order of theme libraries. Their
// collections decide what a profile may watch, so they stay current along
// with sharing, language policy and accounts.
func (s *Service) LayoutTemplatePart() layouts.Part {
	type value struct {
		Name     string
		Position int
	}
	type item struct {
		ID       int64
		Name     string
		Position int
	}
	read := func(ctx context.Context, q layouts.Querier, key string) (json.RawMessage, error) {
		var v value
		err := q.QueryRowContext(ctx, `SELECT name,position FROM pse_theme_libraries WHERE id=?`, key).Scan(&v.Name, &v.Position)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
	return layouts.Part{Name: "themeLibraries", Selects: []string{layouts.PartLibraries}, Read: read,
		Capture: func(ctx context.Context, _ layouts.Options) (json.RawMessage, error) {
			rows, err := s.db.QueryContext(ctx, `SELECT id,name,position FROM pse_theme_libraries ORDER BY position,id`)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := []item{}
			for rows.Next() {
				var x item
				if err := rows.Scan(&x.ID, &x.Name, &x.Position); err != nil {
					return nil, err
				}
				out = append(out, x)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			return json.Marshal(out)
		},
		Plan: func(ctx context.Context, d map[string]json.RawMessage, _ layouts.Options, plan *layouts.Plan) error {
			var items []item
			if err := json.Unmarshal(d["themeLibraries"], &items); err != nil {
				return err
			}
			for _, x := range items {
				key := strconv.FormatInt(x.ID, 10)
				raw, err := read(ctx, s.db, key)
				if err != nil {
					return err
				}
				if raw == nil {
					plan.Warnings = append(plan.Warnings, fmt.Sprintf("Bibliothèque « %s » introuvable : ignorée.", x.Name))
					continue
				}
				var cur value
				if err := json.Unmarshal(raw, &cur); err != nil {
					return err
				}
				next := value{Name: x.Name, Position: x.Position}
				if next == cur {
					continue
				}
				after, err := json.Marshal(next)
				if err != nil {
					return err
				}
				change := layouts.Change{Part: layouts.PartLibraries, Kind: "moved", Name: cur.Name}
				if next.Name != cur.Name {
					change.Kind, change.Detail = "changed", next.Name
				}
				plan.Changes = append(plan.Changes, change)
				plan.Items = append(plan.Items, layouts.Item{Key: key, Label: cur.Name, After: after})
			}
			return nil
		},
		Write: func(ctx context.Context, q layouts.Querier, key string, raw json.RawMessage) error {
			var v value
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			_, err := q.ExecContext(ctx, `UPDATE pse_theme_libraries SET name=?,position=? WHERE id=?`, v.Name, v.Position, key)
			return err
		},
		Changed: func(ctx context.Context, _ []string) { _ = s.Reload(ctx) },
	}
}
