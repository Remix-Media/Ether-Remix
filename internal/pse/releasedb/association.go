package releasedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_releases", 14, `CREATE TABLE IF NOT EXISTS pse_releases_quarantine AS SELECT *, '' AS association_reason FROM pse_releases WHERE 0;`)
	store.RegisterDialect("pse_releases", 14, store.Postgres, `CREATE TABLE IF NOT EXISTS pse_releases_quarantine AS SELECT *, '' AS association_reason FROM pse_releases WHERE FALSE;`)
	store.Register("pse_release_library", 5, `CREATE TABLE IF NOT EXISTS pse_release_library_quarantine AS SELECT *, '' AS association_reason FROM pse_release_library WHERE 0;`)
	store.RegisterDialect("pse_release_library", 5, store.Postgres, `CREATE TABLE IF NOT EXISTS pse_release_library_quarantine AS SELECT *, '' AS association_reason FROM pse_release_library WHERE FALSE;`)
	store.RegisterMoveRowID("pse_releases_quarantine", "pse_releases", 14)
	store.RegisterMoveRowID("pse_release_library_quarantine", "pse_release_library", 5)
	store.Register("pse_association_audit", 1, `CREATE TABLE IF NOT EXISTS pse_association_audit(version INTEGER PRIMARY KEY,checked INTEGER NOT NULL,quarantined INTEGER NOT NULL);`)
}

const AssociationAuditVersion = 2

// AssociationRequests uses only local catalogue facts, never remote searches.
func AssociationRequests(ctx context.Context, db *sql.DB) (map[core.RatingKey]core.SearchRequest, error) {
	return AssociationRequestsFor(ctx, db, nil)
}

func AssociationRequestsFor(ctx context.Context, db *sql.DB, keys []core.RatingKey) (map[core.RatingKey]core.SearchRequest, error) {
	if len(keys) <= 500 {
		return associationRequestsBatch(ctx, db, keys)
	}
	out := map[core.RatingKey]core.SearchRequest{}
	for batch := range store.Chunks(keys, 500) {
		requests, err := associationRequestsBatch(ctx, db, batch)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, requests)
	}
	return out, nil
}

func associationRequestsBatch(ctx context.Context, db *sql.DB, keys []core.RatingKey) (map[core.RatingKey]core.SearchRequest, error) {
	out := map[core.RatingKey]core.SearchRequest{}
	where := ""
	args := make([]any, len(keys))
	if keys != nil {
		where = " AND key IN (" + store.Placeholders(len(keys)) + ")"
		for i, k := range keys {
			args[i] = k
		}
	}
	rows, err := db.QueryContext(ctx, `SELECT key,type,tmdb_id,imdb,tvdb,title,original_title,english_title,year,language FROM catalog_titles WHERE type IN ('movie','show')`+where, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k core.RatingKey
		var q core.SearchRequest
		var lang string
		if err = rows.Scan(&k, &q.Type, &q.IDs.TMDB, &q.IDs.IMDB, &q.IDs.TVDB, &q.Title, &q.OriginalTitle, &q.EnglishTitle, &q.Year, &lang); err != nil {
			break
		}
		q.Anime = lang == "ja"
		out[k] = q
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = db.QueryContext(ctx, `SELECT key,title FROM catalog_alt_titles WHERE 1=1`+where, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k core.RatingKey
		var name string
		if err = rows.Scan(&k, &name); err != nil {
			break
		}
		if q, ok := out[k]; ok {
			q.AlternativeTitles = append(q.AlternativeTitles, name)
			out[k] = q
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err == nil {
		for key, q := range out {
			out[key] = CheckSeriesIdentity(ctx, db, q)
		}
	}
	return out, err
}
func AssociationRequest(all map[core.RatingKey]core.SearchRequest, key core.RatingKey, season, episode int) (core.SearchRequest, bool) {
	if key.Kind() == core.KindEpisode {
		season, episode = key.Season(), key.Episode()
		key = core.ShowKey(key.TMDB())
	}
	q, ok := all[key]
	if q.Type == core.TypeShow && episode > 0 {
		q.Type = core.TypeEpisode
		q.Season = season
		q.Episode = episode
		if season == 1 {
			q.AbsoluteEpisode = episode
		}
	}
	return q, ok
}

type AssociationAudit struct {
	Checked     int                       `json:"checked"`
	Quarantined int                       `json:"quarantined"`
	Sources     map[string]map[string]int `json:"sources"`
}

// Use each table's primary key so quarantining rows never shifts the next page.
type associationRow struct {
	title      core.RatingKey
	source, id string
}

func associationBatch(ctx context.Context, db *sql.DB, table string, after *associationRow) (*sql.Rows, error) {
	var args []any
	var query string
	if table == "pse_releases" {
		query = `SELECT id,title_key,season,episode,source_id,source_name,protocol,name FROM pse_releases`
		if after != nil {
			query += " WHERE id>?"
			args = []any{after.id}
		}
		query += " ORDER BY id LIMIT 500"
	} else {
		query = `SELECT release_id,title_key,0,0,source_id,'','',payload FROM pse_release_library`
		if after != nil {
			query += " WHERE (title_key,source_id,release_id)>(?,?,?)"
			args = []any{after.title, after.source, after.id}
		}
		query += " ORDER BY title_key,source_id,release_id LIMIT 500"
	}
	return db.QueryContext(ctx, query, args...)
}

func restoreStableExpiry(ctx context.Context, db *sql.DB, stable []associationRow) error {
	// Bound the number of parameters while updating many references at once.
	for batch := range store.Chunks(stable, 300) {
		args := make([]any, 1, 1+3*len(batch))
		args[0] = StableReferenceExpiry
		for _, row := range batch {
			args = append(args, row.title, row.source, row.id)
		}
		values := strings.TrimSuffix(strings.Repeat("(CAST(? AS BIGINT),?,?),", len(batch)), ",")
		if _, err := db.ExecContext(ctx, `UPDATE pse_release_library SET expires=? WHERE (title_key,source_id,release_id) IN (VALUES `+values+`)`, args...); err != nil {
			return err
		}
	}
	return nil
}

func quarantineAssociation(ctx context.Context, tx *sql.Tx, dialect store.Dialect, table string, row associationRow, reason string) error {
	where := " WHERE id=?"
	args := []any{reason, row.id}
	if table == "pse_release_library" {
		where = " WHERE title_key=? AND source_id=? AND release_id=?"
		args = []any{reason, row.title, row.source, row.id}
	}
	query := `INSERT INTO ` + table + `_quarantine SELECT *,? FROM ` + table + where + store.ForUpdate(dialect)
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if copied, err := result.RowsAffected(); err != nil {
		return err
	} else if copied != 1 {
		return fmt.Errorf("association audit: expected one row in %s, copied %d", table, copied)
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM `+table+where, args[1:]...)
	return err
}

// AuditAssociations can run read-only. Applying preserves every excluded row in
// a private quarantine table; no descriptor or private URL enters the report.
// Call with indexing stopped. Batches bound write transactions and memory.
func AuditAssociations(ctx context.Context, db *sql.DB, open func(string) (string, error), apply bool) (AssociationAudit, error) {
	// Coordinate cache invalidation with a full playable rebuild.
	if apply {
		unlock, err := NewStore(db).lockPlayable(ctx)
		if err != nil {
			return AssociationAudit{}, err
		}
		defer unlock()
		if v, ok := playableBuilds.Load(db); ok {
			v.(*playableBuild).invalidated = true
		}
	}
	report := AssociationAudit{Sources: map[string]map[string]int{}}
	dialect := store.DialectOf(db)
	requests, err := AssociationRequests(ctx, db)
	if err != nil {
		return report, err
	}
	if apply {
		schema := referenceBackfillSchema
		if dialect == store.Postgres {
			schema = store.TranslateDDL(schema)
		}
		if _, err = db.ExecContext(ctx, schema); err != nil {
			return report, err
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO pse_reference_backfill(title_key) SELECT title_key FROM pse_releases UNION SELECT title_key FROM pse_index_titles UNION SELECT title_key FROM pse_release_library WHERE TRUE ON CONFLICT(title_key) DO NOTHING`); err != nil {
			return report, err
		}
	}
	for _, table := range []string{"pse_release_library", "pse_releases"} {
		if apply {
			if _, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+table+`_quarantine AS SELECT *, '' AS association_reason FROM `+table+` WHERE FALSE`); err != nil {
				return report, err
			}
		}
		var after *associationRow
		for {
			rows, e := associationBatch(ctx, db, table, after)
			if e != nil {
				return report, e
			}
			type rejected struct {
				associationRow
				reason string
			}
			var bad []rejected
			var stable []associationRow
			n := 0
			var row associationRow
			for rows.Next() {
				var season, episode int
				var label, protocol, raw string
				if e = rows.Scan(&row.id, &row.title, &season, &episode, &row.source, &label, &protocol, &raw); e != nil {
					break
				}
				n++
				report.Checked++
				q, known := AssociationRequest(requests, row.title, season, episode)
				rel := core.Release{Name: raw}
				reason := ""
				if table == "pse_release_library" {
					plain, x := open(raw)
					if x != nil {
						reason = "unreadable_descriptor"
					} else if json.Unmarshal([]byte(plain), &rel) != nil {
						reason = "invalid_descriptor"
					}
					label = rel.Indexer
				} else if row.source == SFRSourceID && protocol == core.ProtocolTorrent && q.Type == core.TypeShow && season == 1 && episode == 0 {
					info := releaseparse.Parse(raw)
					if !sfrSeasonOnePackName(raw, info) {
						reason = "episode_conflict"
					} else if sfrPackSeriesConfirmed(q, raw, info) {
						// The importer matched the SFR TMDB to this catalogue key.
						// Metadata rows retain the key, without the reported TMDB.
						rel.TitleIDs.TMDB = q.IDs.TMDB
					}
				}
				if reason == "" {
					if !known {
						reason = "missing_catalogue"
					} else {
						reason = releaseparse.AssociationReason(q, rel)
						if reason == "" && table == "pse_release_library" {
							reason = releaseparse.ReferenceReason(rel)
						}
					}
				}
				if label == "" {
					label = row.source
				}
				group := table + ":" + label
				if report.Sources[group] == nil {
					report.Sources[group] = map[string]int{}
				}
				status := reason
				if status == "" {
					status = "confirmed"
					if table == "pse_release_library" && releaseparse.StableReference(rel) {
						stable = append(stable, row)
					}
				}
				report.Sources[group][status]++
				if reason != "" {
					report.Quarantined++
					bad = append(bad, rejected{row, reason})
				}
			}
			if e == nil {
				e = rows.Err()
			}
			rows.Close()
			if e != nil {
				return report, e
			}
			if apply && len(stable) > 0 {
				if e = restoreStableExpiry(ctx, db, stable); e != nil {
					return report, e
				}
			}
			if apply && len(bad) > 0 {
				tx, e := db.BeginTx(ctx, nil)
				if e != nil {
					return report, e
				}
				for _, b := range bad {
					if e = quarantineAssociation(ctx, tx, dialect, table, b.associationRow, b.reason); e != nil {
						break
					}
				}
				if e != nil {
					tx.Rollback()
					return report, e
				}
				if e = tx.Commit(); e != nil {
					return report, e
				}
			}
			if n == 0 {
				break
			}
			after = &row
		}
	}
	if apply {
		// Old positive visibility evidence must be evaluated under the new rule.
		query := store.SQLiteOnly + `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)`
		if dialect == store.Postgres {
			query = `SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=current_schema() AND table_name=?)`
		}
		for _, table := range []string{"resolver_availability", "availability_gate"} {
			var exists bool
			if e := db.QueryRowContext(ctx, query, table).Scan(&exists); e != nil {
				return report, e
			}
			if exists {
				if _, e := db.ExecContext(ctx, `DELETE FROM `+table); e != nil {
					return report, e
				}
			}
		}
		// Derived availability must be rebuilt from the remaining confirmed rows.
		if _, err = db.ExecContext(ctx, `DELETE FROM pse_playable; DELETE FROM pse_state WHERE k='playable_signature'; UPDATE pse_index_titles SET found=(SELECT COUNT(*) FROM pse_releases r WHERE r.title_key=pse_index_titles.title_key)`); err != nil {
			return report, err
		}
		var totalQuarantined int
		if err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM pse_releases_quarantine)+(SELECT COUNT(*) FROM pse_release_library_quarantine)`).Scan(&totalQuarantined); err != nil {
			return report, err
		}
		if _, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS pse_association_audit(version BIGINT PRIMARY KEY,checked BIGINT NOT NULL,quarantined BIGINT NOT NULL)`); err != nil {
			return report, err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO pse_association_audit(version,checked,quarantined) VALUES(?,?,?) ON CONFLICT(version) DO NOTHING`, AssociationAuditVersion, report.Checked+totalQuarantined-report.Quarantined, totalQuarantined)
		if err != nil {
			return report, fmt.Errorf("record association audit: %w", err)
		}
	}
	return report, nil
}
