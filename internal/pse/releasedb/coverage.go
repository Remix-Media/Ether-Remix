package releasedb

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/animecatalog"
)

// Coverage counts the browsable catalogue before the Alkodiques-only filter.
// Anime is a subset of movies and shows, never a third set to add to them.
type Coverage struct {
	Movie TitleCoverage `json:"movie"`
	Show  ShowCoverage  `json:"show"`
	Anime TitleCoverage `json:"anime"`
}

type TitleCoverage struct {
	Titles int `json:"titles"`
	Alko   int `json:"alko"`
}

type ShowCoverage struct {
	TitleCoverage
	Complete        int `json:"complete"`
	Unknown         int `json:"unknown"`
	MissingEpisodes int `json:"missingEpisodes"`
}

// Coverage compares the last published snapshot with local catalogue rows.
// A count alone cannot show whether specials or duplicate releases replaced
// missing episodes. Match each regular episode by key, and leave the result
// unknown when the catalogue is incomplete, undated or still includes future
// episodes. No provider, catalogue refresh or encrypted payload is needed.
func (s *Store) Coverage(ctx context.Context) (Coverage, error) {
	const query = `WITH checked AS (
  SELECT s.key,
    SUM(CASE WHEN EXISTS (
      SELECT 1 FROM pse_release_library l WHERE l.title_key=e.key AND l.release_id LIKE ?
    ) THEN 0 ELSE 1 END) AS missing
  FROM pse_alko_titles a
  JOIN catalog_titles s ON s.key=a.title_key AND s.type='show' AND s.browsable=1
  JOIN catalog_titles e ON e.show_key=s.key AND e.type='episode'
    AND e.season BETWEEN 1 AND 999 AND e.episode BETWEEN 1 AND 9999
    AND e.key=4000000000000000+(s.key-2000000000000000)*10000000+e.season*10000+e.episode
  WHERE s.key BETWEEN 2000000000000000 AND 2000000099999999 AND s.leaf_count>0
  GROUP BY s.key,s.leaf_count
  HAVING COUNT(*)=s.leaf_count AND MIN(e.release_known)=1 AND MAX(e.released_ts)<=?
)
SELECT c.type, CASE WHEN ` + animecatalog.Predicate + ` THEN 1 ELSE 0 END,
  COUNT(*), COUNT(a.title_key), COUNT(ch.missing),
  SUM(CASE WHEN ch.missing=0 THEN 1 ELSE 0 END), COALESCE(SUM(ch.missing),0)
FROM catalog_titles c
LEFT JOIN pse_alko_titles a ON a.title_key=c.key
LEFT JOIN checked ch ON ch.key=c.key
WHERE c.type IN ('movie','show') AND c.browsable=1 AND c.key<9000000000000000
GROUP BY 1,2`
	rows, err := s.db.QueryContext(ctx, query, core.VerifiedFileIDPrefix+"%", s.now().Unix())
	if err != nil {
		return Coverage{}, err
	}
	defer rows.Close()
	var out Coverage
	for rows.Next() {
		var typ string
		var anime, titles, alko, checked, complete, missing int
		if err := rows.Scan(&typ, &anime, &titles, &alko, &checked, &complete, &missing); err != nil {
			return Coverage{}, err
		}
		c := &out.Movie
		if typ == "show" {
			c = &out.Show.TitleCoverage
			out.Show.Complete += complete
			out.Show.Unknown += alko - checked
			out.Show.MissingEpisodes += missing
		}
		c.Titles += titles
		c.Alko += alko
		if anime == 1 {
			out.Anime.Titles += titles
			out.Anime.Alko += alko
		}
	}
	return out, rows.Err()
}
