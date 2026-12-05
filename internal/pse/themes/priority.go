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

// targetKeys renvoie les titres d'une cible.
func (s *Service) targetKeys(ctx context.Context, kind, id string) []core.RatingKey {
	if kind == PriorityEther {
		keys, _ := s.etherKeys(ctx, id)
		return keys
	}
	if s.cols == nil {
		return nil
	}
	if kind == PriorityCollection {
		return s.cols.PSEKeys(ctx, id, nil)
	}
	var out []core.RatingKey
	for _, l := range s.Libraries() {
		if strconv.FormatInt(l.ID, 10) != id {
			continue
		}
		if l.ContentMode == ContentAlko {
			keys, _ := s.AlkoKeys(ctx, l.Type)
			out = append(out, keys...)
		}
		for _, c := range l.Collections {
			out = append(out, s.cols.PSEKeys(ctx, c, nil)...)
		}
	}
	return out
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
		keys := s.targetKeys(ctx, ps[i].Kind, ps[i].ID)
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
		for _, k := range s.targetKeys(ctx, p.Kind, p.ID) {
			if k.Kind() == want && p.Level > out[k] {
				out[k] = p.Level
			}
		}
	}
	return out
}

func (s *Service) checkTarget(ctx context.Context, kind, id string) error {
	switch kind {
	case PriorityCollection:
		if s.cols == nil {
			return invalid("collections indisponibles")
		}
		specs, err := s.cols.ListSpecs(ctx)
		if err != nil {
			return err
		}
		for _, sp := range specs {
			if sp.ID == id && sp.OwnerUserID == 0 {
				return nil
			}
		}
		return invalid("collection %s introuvable", id)
	case PriorityLibrary:
		for _, l := range s.Libraries() {
			if strconv.FormatInt(l.ID, 10) == id {
				return nil
			}
		}
		return invalid("bibliothèque %s introuvable", id)
	case PriorityEther:
		if _, ok := s.etherKeys(ctx, id); ok {
			return nil
		}
		return invalid("bibliothèque %s sans « toutes langues »", id)
	}
	return invalid("cible « collection », « library » ou « ether » attendue")
}

// checkTargets valide toutes les cibles d'une action groupée avant d'agir.
func (s *Service) checkTargets(ctx context.Context, targets []Target) error {
	if len(targets) == 0 {
		return invalid("aucune cible")
	}
	for _, t := range targets {
		if err := s.checkTarget(ctx, t.Kind, t.ID); err != nil {
			return err
		}
	}
	return nil
}

// SetPriority enregistre le niveau d'une cible ; le niveau 0 l'efface.
func (s *Service) SetPriority(ctx context.Context, kind, id string, level int) error {
	if level < 0 || level > MaxPriorityLevel {
		return invalid("niveau de 0 à %d attendu", MaxPriorityLevel)
	}
	if err := s.checkTarget(ctx, kind, id); err != nil {
		return err
	}
	var err error
	if level == 0 {
		_, err = s.db.ExecContext(ctx, `DELETE FROM pse_theme_priority WHERE kind=? AND target=?`, kind, id)
	} else {
		_, err = s.db.ExecContext(ctx, `INSERT INTO pse_theme_priority(kind,target,level) VALUES(?,?,?) ON CONFLICT(kind,target) DO UPDATE SET level=excluded.level`, kind, id, level)
	}
	return err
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
		for _, k := range s.targetKeys(ctx, t.Kind, t.ID) {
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
