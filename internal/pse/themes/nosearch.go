package themes

import (
	"context"
	"database/sql"
	"strconv"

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
	return s.SetSearchOffs(ctx, []Target{{Kind: kind, ID: id}}, off)
}

// SetSearchOffs applique le même réglage à plusieurs cibles, toutes ou aucune.
func (s *Service) SetSearchOffs(ctx context.Context, targets []Target, off bool) error {
	query := `DELETE FROM pse_theme_nosearch WHERE kind=? AND target=?`
	if off {
		query = `INSERT INTO pse_theme_nosearch(kind,target) VALUES(?,?) ON CONFLICT(kind,target) DO NOTHING`
	}
	return s.applyTargets(ctx, targets, func(tx *sql.Tx, t Target) error {
		_, err := tx.ExecContext(ctx, query, t.Kind, t.ID)
		return err
	})
}

type memberReader interface {
	PSEMembers(ctx context.Context, id string) ([]core.RatingKey, error)
}

// memberKeys est targetKeys avec ses erreurs, pour une collection ou une
// bibliothèque Remix.
func (s *Service) memberKeys(ctx context.Context, t Target) ([]core.RatingKey, error) {
	reader, ok := s.cols.(memberReader)
	if !ok {
		return s.targetKeys(ctx, t.Kind, t.ID), nil
	}
	if t.Kind == PriorityCollection {
		return reader.PSEMembers(ctx, t.ID)
	}
	var out []core.RatingKey
	for _, l := range s.Libraries() {
		if strconv.FormatInt(l.ID, 10) != t.ID {
			continue
		}
		if l.ContentMode == ContentAlko {
			keys, err := s.AlkoKeys(ctx, l.Type)
			if err != nil {
				return nil, err
			}
			out = append(out, keys...)
		}
		for _, c := range l.Collections {
			keys, err := reader.PSEMembers(ctx, c)
			if err != nil {
				return nil, err
			}
			out = append(out, keys...)
		}
	}
	return out, nil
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
		} else if keys, err = s.memberKeys(ctx, t); err != nil {
			return nil, err
		}
		for _, k := range keys {
			out[k] = true
		}
	}
	return out, nil
}
