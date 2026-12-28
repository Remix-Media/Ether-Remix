package releasedb

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/trashrules"
)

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
func (s *Store) quebecOnly(ctx context.Context, key core.RatingKey, rs []Release) (bool, error) {
	if key.Kind() != core.KindMovie {
		return false, nil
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
