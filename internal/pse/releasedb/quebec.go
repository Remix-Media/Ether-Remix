package releasedb

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/trashrules"
	"github.com/braedonsaunders/ether/internal/store"
)

// pse_quebec_hidden retient les films masqués : leur compte dépend aussi de la
// langue d'origine et de la sortie en France, qui changent sans nouvelle release.
func init() {
	store.Register("pse_quebec_hidden", 1, "CREATE TABLE pse_quebec_hidden(title_key INTEGER PRIMARY KEY);")
	store.RegisterDialect("pse_quebec_hidden", 1, store.Postgres, "CREATE TABLE pse_quebec_hidden(title_key BIGINT PRIMARY KEY);")
}

// quebecProof : à partir de ce nombre de versions nommées VFQ, les versions qui
// ne précisent pas leur français ne suffisent plus à garder le film.
const quebecProof = 3

func wantsQuebec(languages []string) bool {
	return slices.ContainsFunc(languages, func(l string) bool { return canonicalLanguage(l) == "vfq" })
}

// quebecOnly indique si le seul doublage français connu d'un film est
// québécois. Une FRENCH ou une MULTi ne dit pas de quel français il s'agit :
// sans aucune version nommée VFF, VFI, VF2 ou TRUEFRENCH, elle est tenue pour
// québécoise quand au moins quebecProof versions sont nommées VFQ, ou quand
// celles-ci sont les plus nombreuses. Une sortie numérique, physique ou TV en
// France lui rend le bénéfice du doute.
//
// Une série n'est jamais jugée : ses MULTi ont le plus souvent la VF d'une
// diffusion française. Un film tourné en français non plus.
//
// Le doublage se juge sur toutes les versions connues, même celles que la
// définition, le codec ou le cache demandés écartent du compte.
func (s *Store) quebecOnly(ctx context.Context, key core.RatingKey, f Filter, rs []Release) (bool, error) {
	if key.Kind() != core.KindMovie {
		return false, nil
	}
	if f.MinHeight > 0 || f.MaxHeight > 0 || len(f.VideoCodecs) > 0 || f.CachedOnly {
		var err error
		if rs, err = s.Releases(ctx, key, Filter{}); err != nil {
			return false, err
		}
	}
	now := s.now()
	quebec, unstated := map[string]bool{}, map[string]bool{}
	for _, r := range rs {
		if !counts(r, now) {
			continue
		}
		name := strings.ToLower(r.Name)
		switch {
		case contains(r.Languages, "vff"), contains(r.Languages, "vfi"), trashrules.France(r.Name):
			return false, nil
		case contains(r.Languages, "vfq"), trashrules.Quebec(r.Name):
			quebec[name] = true
		case contains(r.Languages, "french"), contains(r.Languages, "multi"):
			unstated[name] = true
		}
	}
	if len(quebec) == 0 || len(quebec) < quebecProof && len(quebec) <= len(unstated) {
		return false, nil
	}
	var original string
	err := s.db.QueryRowContext(ctx, `SELECT language FROM catalog_titles WHERE key=?`, int64(key)).Scan(&original)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if strings.EqualFold(original, "fr") {
		return false, nil
	}
	if len(unstated) == 0 {
		return true, nil
	}
	var released bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM catalog_home_release_dates WHERE key=? AND country='FR' AND released_ts<=?)`, int64(key), now.Unix()).Scan(&released)
	return !released && err == nil, err
}

// quebecCleared liste les films masqués que leur langue d'origine ou une sortie
// en France, apprise ou atteinte depuis, dispense désormais.
func (s *Store) quebecCleared(ctx context.Context) ([]core.RatingKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT h.title_key FROM pse_quebec_hidden h
 WHERE EXISTS(SELECT 1 FROM catalog_titles t WHERE t.key=h.title_key AND LOWER(t.language)='fr')
 OR EXISTS(SELECT 1 FROM catalog_home_release_dates d WHERE d.key=h.title_key AND d.country='FR' AND d.released_ts<=?)`, s.now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []core.RatingKey
	for rows.Next() {
		var k int64
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, core.RatingKey(k))
	}
	return keys, rows.Err()
}
