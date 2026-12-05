package themes

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// Recherche désactivée : l'indexeur ne cherche plus les titres d'une
// collection ou d'une bibliothèque, même présents ailleurs. Les cibles sont
// celles des priorités (priority.go).

func init() {
	store.Register("pse_themes", 8, `
CREATE TABLE pse_theme_nosearch (
  kind TEXT NOT NULL,
  target TEXT NOT NULL,
  PRIMARY KEY (kind, target)
);`)
}

// Target désigne une collection ou une bibliothèque.
type Target struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// SearchOff liste les cibles dont la recherche est désactivée.
func (s *Service) SearchOff(ctx context.Context) ([]Target, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind,target FROM pse_theme_nosearch ORDER BY kind, target`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Target{}
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.Kind, &t.ID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetSearchOff désactive ou réactive la recherche d'une cible.
func (s *Service) SetSearchOff(ctx context.Context, kind, id string, off bool) error {
	if err := s.checkTarget(ctx, kind, id); err != nil {
		return err
	}
	var err error
	if off {
		_, err = s.db.ExecContext(ctx, `INSERT INTO pse_theme_nosearch(kind,target) VALUES(?,?) ON CONFLICT(kind,target) DO NOTHING`, kind, id)
	} else {
		_, err = s.db.ExecContext(ctx, `DELETE FROM pse_theme_nosearch WHERE kind=? AND target=?`, kind, id)
	}
	return err
}

// ExcludedKeys renvoie les titres à ne pas chercher.
func (s *Service) ExcludedKeys(ctx context.Context) (map[core.RatingKey]bool, error) {
	off, err := s.SearchOff(ctx)
	if err != nil {
		return nil, err
	}
	out := map[core.RatingKey]bool{}
	for _, t := range off {
		var keys []core.RatingKey
		if t.Kind == PriorityEther {
			// Au-delà de la limite des priorités, tous les titres restent exclus.
			if h := s.priorityHooks(); h.EtherAllKeys != nil {
				if keys, err = h.EtherAllKeys(ctx, t.ID); err != nil {
					return nil, err
				}
			}
		} else {
			keys = s.targetKeys(ctx, t.Kind, t.ID)
		}
		for _, k := range keys {
			out[k] = true
		}
	}
	return out, nil
}
