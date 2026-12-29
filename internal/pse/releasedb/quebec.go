package releasedb

import (
	"context"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/trashrules"
	"github.com/braedonsaunders/ether/internal/store"
)

// La règle et le compte sont publiés ensemble, y compris pendant une
// reconstruction. Seuls les films dont le sort dépend du catalogue sont indexés.
func init() {
	store.Register("pse_releases", 17, `
ALTER TABLE pse_playable ADD COLUMN vfq_rule INTEGER NOT NULL DEFAULT 0;
CREATE INDEX pse_playable_vfq ON pse_playable(title_key) WHERE vfq_rule<>0;
`)
}

type quebecRule int

const (
	noQuebecRule quebecRule = iota
	originalOnly
	originalOrRelease
)

// quebecProof : à partir de ce nombre de versions nommées VFQ, les versions qui
// ne précisent pas leur français ne suffisent plus à garder le film.
const quebecProof = 3

func wantsQuebec(languages []string) bool {
	return slices.ContainsFunc(languages, func(l string) bool { return canonicalLanguage(l) == "vfq" })
}

// quebecRule détermine quelles exceptions vérifier si le seul doublage connu est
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
func (s *Store) quebecRule(ctx context.Context, key core.RatingKey, f Filter, rs []Release) (quebecRule, error) {
	if key.Kind() != core.KindMovie {
		return noQuebecRule, nil
	}
	if f.MinHeight > 0 || f.MaxHeight > 0 || len(f.VideoCodecs) > 0 || f.CachedOnly {
		var err error
		if rs, err = s.Releases(ctx, key, Filter{}); err != nil {
			return noQuebecRule, err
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
			return noQuebecRule, nil
		case contains(r.Languages, "vfq"), trashrules.Quebec(r.Name):
			quebec[name] = true
		case contains(r.Languages, "french"), contains(r.Languages, "multi"):
			unstated[name] = true
		}
	}
	if len(quebec) == 0 || len(quebec) < quebecProof && len(quebec) <= len(unstated) {
		return noQuebecRule, nil
	}
	if len(unstated) == 0 {
		return originalOnly, nil
	}
	return originalOrRelease, nil
}

// La même condition sert au premier calcul et à la maintenance. Une sortie
// française ne suffit que si une version FRENCH ou MULTi reste ambiguë.
const quebecExemptSQL = `(
	EXISTS (SELECT 1 FROM catalog_titles t WHERE t.key=p.title_key AND LOWER(t.language)='fr')
	OR (p.vfq_rule=? AND EXISTS (
		SELECT 1 FROM catalog_home_release_dates d
		WHERE d.key=p.title_key AND d.country='FR' AND d.released_ts<=?
	))
)`

func (s *Store) quebecExempt(ctx context.Context, key core.RatingKey, rule quebecRule) (bool, error) {
	var exempt bool
	err := s.db.QueryRowContext(ctx, `SELECT `+quebecExemptSQL+`
		FROM (SELECT CAST(? AS BIGINT) AS title_key, CAST(? AS INTEGER) AS vfq_rule) p`,
		originalOrRelease, s.now().Unix(), int64(key), rule).Scan(&exempt)
	return exempt, err
}

// Les candidats ont au moins une release admissible avant le filtre VFQ.
// Un compte positif indique donc une exception lors du dernier calcul.
func (s *Store) quebecChanged(ctx context.Context) ([]core.RatingKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.title_key FROM pse_playable p
		WHERE p.vfq_rule<>0 AND (p.releases>0) <> `+quebecExemptSQL, originalOrRelease, s.now().Unix())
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

// watchQuebec ne consulte que la base locale. La maintenance habituelle
// assure déjà ce contrôle quand l'indexeur tourne.
func (s *Service) watchQuebec(ctx context.Context) {
	for sleepCtx(ctx, maintainEvery) {
		p := Playable()
		if !p.Enabled || !p.HideQuebec {
			continue
		}
		keys, err := s.st.quebecChanged(ctx)
		if err == nil && len(keys) > 0 {
			err = s.st.RefreshPlayableBatch(ctx, keys, p)
			if err == nil {
				s.refreshRisk(ctx)
			}
		}
		if err != nil && ctx.Err() == nil {
			s.d.Logger.Warn("pse VFQ refresh failed", "err", err)
		}
	}
}
