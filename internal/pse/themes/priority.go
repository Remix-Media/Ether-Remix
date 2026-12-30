package themes

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// Priorité de recherche de releases, choisie par collection ou bibliothèque
// dans la console : 0 normale, 1 prioritaire, 2 maximale. Le titre garde le
// niveau le plus haut parmi ses collections et bibliothèques.

func init() {
	store.Register("pse_themes", 3, `
CREATE TABLE pse_theme_priority (
  kind TEXT NOT NULL,
  target TEXT NOT NULL,
  level INTEGER NOT NULL,
  PRIMARY KEY (kind, target)
);`)
}

// Cibles d'une priorité.
const (
	PriorityCollection = "collection"
	PriorityLibrary    = "library"
	// PriorityEther : bibliothèque Ether « toutes langues » (ses numéros
	// sont distincts de ceux des bibliothèques Remix).
	PriorityEther = "ether"
)

// MaxPriorityLevel est le niveau le plus haut.
const MaxPriorityLevel = 2

// Priority est une priorité enregistrée.
type Priority struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Level  int    `json:"level"`
	Titles int    `json:"titles"`
}

// targetKeys utilise les mêmes membres pour les priorités, la recherche
// immédiate et les exclusions. Ces dernières lisent les collections entières.
func (s *Service) targetKeys(ctx context.Context, t Target, reader memberReader) ([]core.RatingKey, error) {
	if t.Kind == PriorityEther {
		keys, _ := s.etherKeys(ctx, t.ID)
		return keys, nil
	}
	collection := func(id string) ([]core.RatingKey, error) {
		if reader != nil {
			return reader.PSEMembers(ctx, id)
		}
		return s.RowKeys(ctx, id, nil), nil
	}
	if t.Kind == PriorityCollection {
		return collection(t.ID)
	}
	var out []core.RatingKey
	for _, l := range s.Libraries() {
		if strconv.FormatInt(l.ID, 10) != t.ID {
			continue
		}
		if l.watchlistBound() {
			return s.WatchlistKeys(ctx, l)
		}
		if l.ContentMode == ContentAlko {
			keys, err := s.AlkoKeys(ctx, l.Type)
			if err != nil {
				return nil, err
			}
			out = append(out, keys...)
		}
		for _, c := range l.Collections {
			keys, err := collection(c)
			if err != nil {
				return nil, err
			}
			out = append(out, keys...)
		}
	}
	return out, nil
}

func (s *Service) etherKeys(ctx context.Context, id string) ([]core.RatingKey, bool) {
	if h := s.priorityHooks(); h.EtherKeys != nil {
		return h.EtherKeys(ctx, id)
	}
	return nil, false
}

// PruneEtherPriorities efface les priorités et recherches désactivées des
// bibliothèques Ether qui n'ont plus l'option.
func (s *Service) PruneEtherPriorities(ctx context.Context, keep func(id string) bool) error {
	ps, err := s.loadPriorities(ctx)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if p.Kind == PriorityEther && !keep(p.ID) {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM pse_theme_priority WHERE kind=? AND target=?`, p.Kind, p.ID); err != nil {
				return err
			}
		}
	}
	off, err := s.SearchOff(ctx)
	if err != nil {
		return err
	}
	for _, t := range off {
		if t.Kind == PriorityEther && !keep(t.ID) {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM pse_theme_nosearch WHERE kind=? AND target=?`, t.Kind, t.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) loadPriorities(ctx context.Context) ([]Priority, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind,target,level FROM pse_theme_priority ORDER BY level DESC, kind, target`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Priority{}
	for rows.Next() {
		var p Priority
		if err := rows.Scan(&p.Kind, &p.ID, &p.Level); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Priorities renvoie les priorités avec leur nombre de titres, et le nombre
// total de titres prioritaires distincts.
func (s *Service) Priorities(ctx context.Context) ([]Priority, int, error) {
	ps, err := s.loadPriorities(ctx)
	if err != nil {
		return nil, 0, err
	}
	seen := map[core.RatingKey]bool{}
	for i := range ps {
		keys, err := s.targetKeys(ctx, Target{Kind: ps[i].Kind, ID: ps[i].ID}, nil)
		if err != nil {
			return nil, 0, err
		}
		ps[i].Titles = len(keys)
		for _, k := range keys {
			seen[k] = true
		}
	}
	return ps, len(seen), nil
}

// PriorityLevels renvoie le niveau de chaque titre priorisé d'un type.
func (s *Service) PriorityLevels(ctx context.Context, typ core.MediaType) map[core.RatingKey]int {
	ps, err := s.loadPriorities(ctx)
	if err != nil {
		return nil
	}
	want := core.KindMovie
	if typ == core.TypeShow {
		want = core.KindShow
	}
	out := map[core.RatingKey]int{}
	for _, p := range ps {
		keys, _ := s.targetKeys(ctx, Target{Kind: p.Kind, ID: p.ID}, nil)
		for _, k := range keys {
			if k.Kind() == want && p.Level > out[k] {
				out[k] = p.Level
			}
		}
	}
	return out
}

// maxTargets borne une action groupée.
const maxTargets = 1000

func (s *Service) checkTarget(ctx context.Context, kind, id string) error {
	return s.checkTargets(ctx, []Target{{Kind: kind, ID: id}})
}

// checkTargets valide toutes les cibles avant d'agir ; les listes ne sont
// lues qu'une fois.
func (s *Service) checkTargets(ctx context.Context, targets []Target) error {
	if len(targets) == 0 {
		return invalid("aucune cible")
	}
	if len(targets) > maxTargets {
		return invalid("%d cibles au plus par action", maxTargets)
	}
	var collections, libraries map[string]bool
	for _, t := range targets {
		switch t.Kind {
		case PriorityCollection:
			if collections == nil {
				if s.cols == nil {
					return invalid("collections indisponibles")
				}
				specs, err := s.cols.ListSpecs(ctx)
				if err != nil {
					return err
				}
				collections = map[string]bool{}
				for _, sp := range specs {
					if sp.OwnerUserID == 0 {
						collections[sp.ID] = true
					}
				}
			}
			if !collections[t.ID] {
				return invalid("collection %s introuvable", t.ID)
			}
		case PriorityLibrary:
			if libraries == nil {
				libraries = map[string]bool{}
				for _, l := range s.Libraries() {
					libraries[strconv.FormatInt(l.ID, 10)] = true
				}
			}
			if !libraries[t.ID] {
				return invalid("bibliothèque %s introuvable", t.ID)
			}
		case PriorityEther:
			if !s.etherOn(ctx, t.ID) {
				return invalid("bibliothèque %s sans « toutes langues »", t.ID)
			}
		default:
			return invalid("cible « collection », « library » ou « ether » attendue")
		}
	}
	return nil
}

// etherOn évite de lire les titres pour une simple vérification.
func (s *Service) etherOn(ctx context.Context, id string) bool {
	if h := s.priorityHooks(); h.EtherOn != nil {
		return h.EtherOn(id)
	}
	_, ok := s.etherKeys(ctx, id)
	return ok
}

// applyTargets écrit pour toutes les cibles dans une seule transaction.
func (s *Service) applyTargets(ctx context.Context, targets []Target, write func(*sql.Tx, Target) error) error {
	if err := s.checkTargets(ctx, targets); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range targets {
		if err := write(tx, t); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetPriority enregistre le niveau d'une cible ; le niveau 0 l'efface.
func (s *Service) SetPriority(ctx context.Context, kind, id string, level int) error {
	return s.SetPriorities(ctx, []Target{{Kind: kind, ID: id}}, level)
}

// SetPriorities applique un niveau à plusieurs cibles, toutes ou aucune.
func (s *Service) SetPriorities(ctx context.Context, targets []Target, level int) error {
	if level < 0 || level > MaxPriorityLevel {
		return invalid("niveau de 0 à %d attendu", MaxPriorityLevel)
	}
	return s.applyTargets(ctx, targets, func(tx *sql.Tx, t Target) error {
		var err error
		if level == 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM pse_theme_priority WHERE kind=? AND target=?`, t.Kind, t.ID)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO pse_theme_priority(kind,target,level) VALUES(?,?,?) ON CONFLICT(kind,target) DO UPDATE SET level=excluded.level`, t.Kind, t.ID, level)
		}
		return err
	})
}

// SearchKeys renvoie les titres des cibles, sans doublon, pour
// « Chercher maintenant ».
func (s *Service) SearchKeys(ctx context.Context, targets ...Target) ([]core.RatingKey, error) {
	if err := s.checkTargets(ctx, targets); err != nil {
		return nil, err
	}
	var out []core.RatingKey
	seen := map[core.RatingKey]bool{}
	for _, t := range targets {
		keys, err := s.targetKeys(ctx, t, nil)
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out, nil
}

func forgetLibraryPriority(ctx context.Context, db *sql.DB, id int64) error {
	if _, err := db.ExecContext(ctx, `DELETE FROM pse_theme_nosearch WHERE kind=? AND target=?`, PriorityLibrary, strconv.FormatInt(id, 10)); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM pse_theme_priority WHERE kind=? AND target=?`, PriorityLibrary, strconv.FormatInt(id, 10))
	return err
}

// PriorityHooks relie l'API à l'indexeur.
type PriorityHooks struct {
	Search  func(context.Context, []core.RatingKey) (int, error)
	Changed func()
	Max     int
	// EtherKeys donne les titres d'une bibliothèque Ether « toutes
	// langues » ; false si elle n'a pas l'option.
	EtherKeys func(context.Context, string) ([]core.RatingKey, bool)
	// EtherOn dit si une bibliothèque Ether a l'option ; facultatif.
	EtherOn func(string) bool
	// EtherAllKeys donne tous les titres, sans limite de nombre.
	EtherAllKeys func(context.Context, string) ([]core.RatingKey, error)
}

// SetPriorityHooks enregistre les liens vers l'indexeur.
func (s *Service) SetPriorityHooks(h PriorityHooks) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hooks = h
}

func (s *Service) priorityHooks() PriorityHooks {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hooks
}
