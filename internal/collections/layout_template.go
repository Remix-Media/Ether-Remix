package collections

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	// PSE-HOOK: modèles de disposition — voir docs/pse/FORK.fr.md
	"github.com/braedonsaunders/ether/internal/pse/layouts"
)

// Explicit allowlist: a presentation template never restores sources, rules,
// ownership, audience or activation. The current spec supplies those.
var layoutFields = []string{"name", "description", "artwork", "rotate", "limit", "sort", "sortDesc", "rankedTop10", "navigationGroup", "navigationOrder", "previewOnFocus", "browseInApps"}

func layoutValue(spec string) (json.RawMessage, error) {
	var sp map[string]json.RawMessage
	if err := json.Unmarshal([]byte(spec), &sp); err != nil {
		return nil, err
	}
	out := map[string]json.RawMessage{}
	for _, key := range layoutFields {
		if v, ok := sp[key]; ok {
			out[key] = v
		}
	}
	return json.Marshal(out)
}

func (s *Service) LayoutTemplatePart() layouts.Part {
	type item struct {
		ID      int64
		Fields  map[string]json.RawMessage
		Targets map[string]json.RawMessage
	}
	read := func(ctx context.Context, q layouts.Querier, key string) (json.RawMessage, error) {
		var spec string
		err := q.QueryRowContext(ctx, `SELECT spec_json FROM collections_specs WHERE id=? AND owner_user_id=0`, key).Scan(&spec)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return layoutValue(spec)
	}
	return layouts.Part{Name: "collections", Selects: []string{layouts.PartCollections}, Read: read,
		Capture: func(ctx context.Context, _ layouts.Options) (json.RawMessage, error) {
			rows, err := s.db.QueryContext(ctx, `SELECT id,spec_json FROM collections_specs WHERE owner_user_id=0 ORDER BY id`)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := []item{}
			for rows.Next() {
				var id int64
				var spec string
				if err := rows.Scan(&id, &spec); err != nil {
					return nil, err
				}
				v, err := layoutValue(spec)
				if err != nil {
					return nil, err
				}
				x := item{ID: id}
				if err := json.Unmarshal(v, &x.Fields); err != nil {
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
			if err := json.Unmarshal(d["collections"], &items); err != nil {
				return err
			}
			missing := 0
			for _, x := range items {
				key := strconv.FormatInt(x.ID, 10)
				cur, err := read(ctx, s.db, key)
				if err != nil {
					return err
				}
				if cur == nil {
					missing++
					continue
				}
				fields := map[string]json.RawMessage{}
				for _, k := range layoutFields {
					if v, ok := x.Fields[k]; ok {
						fields[k] = v
					}
				}
				// Old snapshots stored browse placement under targets.
				if v, ok := x.Targets["collectionsTab"]; ok {
					fields["browseInApps"] = v
				}
				after, err := json.Marshal(fields)
				if err != nil {
					return err
				}
				if string(after) == string(cur) {
					continue
				}
				var before map[string]json.RawMessage
				if err := json.Unmarshal(cur, &before); err != nil {
					return err
				}
				var name, renamed string
				_ = json.Unmarshal(before["name"], &name)
				_ = json.Unmarshal(fields["name"], &renamed)
				change := layouts.Change{Part: layouts.PartCollections, Kind: "changed", Name: name}
				if renamed != name {
					change.Detail = renamed
				}
				plan.Changes = append(plan.Changes, change)
				plan.Items = append(plan.Items, layouts.Item{Key: key, Label: name, After: after})
			}
			if missing > 0 {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("%d collection(s) du modèle n’existent plus : ignorées.", missing))
			}
			return nil
		},
		Write: func(ctx context.Context, q layouts.Querier, key string, raw json.RawMessage) error {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				return err
			}
			var current string
			if err := q.QueryRowContext(ctx, `SELECT spec_json FROM collections_specs WHERE id=? AND owner_user_id=0`, key).Scan(&current); err != nil {
				return fmt.Errorf("collection %s indisponible : %w", key, err)
			}
			var sp map[string]json.RawMessage
			if err := json.Unmarshal([]byte(current), &sp); err != nil {
				return err
			}
			for _, k := range layoutFields {
				delete(sp, k)
				if v, ok := fields[k]; ok {
					sp[k] = v
				}
			}
			b, err := json.Marshal(sp)
			if err != nil {
				return err
			}
			_, err = q.ExecContext(ctx, `UPDATE collections_specs SET `+specDocumentColumns+`,updated_at=?,build_hash='' WHERE id=?`, append(specDocumentArgs(string(b)), time.Now().Unix(), key)...)
			return err
		},
		Changed: func(ctx context.Context, keys []string) {
			s.applyRemote(ctx, nil, true)
			s.notify("index")
			for _, key := range keys {
				if id, err := strconv.ParseInt(key, 10, 64); err == nil {
					s.changed(id)
				}
			}
		},
	}
}
