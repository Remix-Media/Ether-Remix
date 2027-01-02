package releasedb

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

// Les petits lots de titres et les collections doivent accéder directement
// aux clés sans relire toute la table des titres lisibles.
func TestPlayableSetMatchesCorrelatedPredicate(t *testing.T) {
	db := store.OpenTest(t)
	ctx := context.Background()
	for _, q := range []string{
		`CREATE TABLE candidate_titles(key INTEGER PRIMARY KEY)`,
		`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<100000) INSERT INTO candidate_titles SELECT x FROM n`,
		`INSERT INTO pse_playable(title_key,releases,any_lang) SELECT key, key%7, 4 FROM candidate_titles WHERE key%100=0`,
		`INSERT INTO pse_lang_exempt(title_key) SELECT key FROM candidate_titles WHERE key%300=0`,
		`INSERT INTO pse_index_titles(title_key,media_type) SELECT key,'movie' FROM candidate_titles WHERE key%2=0`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, pending := range []bool{false, true} {
		p := NewPlayable(2, "", pending)
		fast, args := p.PlayableSQL(db, "t.key", true)
		old := "(t.key IN (SELECT pp.title_key FROM pse_playable pp WHERE pp.releases>=? OR (pp.any_lang>=? AND " + LangExemptSQL("pp.title_key") + "))"
		if pending {
			old += " OR NOT EXISTS (SELECT 1 FROM pse_index_titles pi WHERE pi.title_key=t.key)"
		}
		old += ")"
		// The old IN predicate has only the two thresholds. The current
		// query also checks other sources that are empty in this fixture.
		oldArgs := []any{p.ShowMin(), p.ShowMin()}
		for _, q := range []struct {
			predicate string
			params    []any
		}{{fast, args}, {old, oldArgs}} {
			var n int
			start := time.Now()
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM candidate_titles t WHERE "+q.predicate, q.params...).Scan(&n); err != nil {
				t.Fatal(err)
			}
			t.Logf("pending=%v new=%v count=%d duration=%v", pending, q.predicate == fast, n, time.Since(start))
		}
		var difference int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM candidate_titles t WHERE ("+fast+") != ("+old+")", append(args, oldArgs...)...).Scan(&difference); err != nil || difference != 0 {
			t.Fatalf("different membership: %d %v", difference, err)
		}
		if !pending && store.DialectOf(db) == store.SQLite {
			rows, err := db.QueryContext(ctx, "EXPLAIN QUERY PLAN SELECT COUNT(*) FROM candidate_titles t WHERE t.key IN (1,2,3) AND "+fast, args...)
			if err != nil {
				t.Fatal(err)
			}
			plan := ""
			for rows.Next() {
				var a, b, c int
				var detail string
				if err := rows.Scan(&a, &b, &c, &detail); err != nil {
					t.Fatal(err)
				}
				plan += detail + "\n"
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(plan, "SCAN ") || !strings.Contains(plan, "SEARCH pp USING INTEGER PRIMARY KEY") {
				t.Fatal(fmt.Sprintf("la table des titres lisibles est relue en entier :\n%s", plan))
			}
			t.Log(plan)
		}
	}
}
