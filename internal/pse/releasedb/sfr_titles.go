package releasedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/sfrapi"
	"github.com/braedonsaunders/ether/internal/store"
)

// Résumés par titre fournis par une source qui ne copie pas ses releases
// (StreamFusion par son API). Une ligne par titre et par source : de quoi
// décider de la visibilité d'un titre (filtre français, catalogue lisible)
// sans état par release. La lecture, elle, interroge la source en direct.

func init() {
	// Composant à part : sa variante PostgreSQL ne garde pas WITHOUT ROWID.
	const cols = `
  title_key INTEGER NOT NULL,
  source_id TEXT NOT NULL,
  releases INTEGER NOT NULL DEFAULT 0,
  fr INTEGER NOT NULL DEFAULT 0,
  multi INTEGER NOT NULL DEFAULT 0,
  vostfr INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(title_key, source_id)`
	store.Register("pse_source_titles", 1, "CREATE TABLE pse_source_titles("+cols+"\n) WITHOUT ROWID;")
	store.RegisterDialect("pse_source_titles", 1, store.Postgres, "CREATE TABLE pse_source_titles("+cols+"\n);")
	// SQLite stocke déjà les clés sur 64 bits. La variante PostgreSQL de
	// la v1 utilisait INTEGER (32 bits), insuffisant pour les RatingKey.
	store.Register("pse_source_titles", 2, "SELECT 1;")
	store.RegisterDialect("pse_source_titles", 2, store.Postgres,
		"ALTER TABLE pse_source_titles ALTER COLUMN title_key TYPE BIGINT;")
	store.Register("pse_source_titles", 3, `
ALTER TABLE pse_source_titles ADD COLUMN selection_filter TEXT NOT NULL DEFAULT '';
ALTER TABLE pse_source_titles ADD COLUMN selection_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE pse_source_titles ADD COLUMN selection_until BIGINT NOT NULL DEFAULT 0;`)
}

// SourceTitle résume ce qu'une source annonce pour un titre.
type SourceTitle struct {
	Key                         core.RatingKey
	Releases, FR, Multi, VOSTFR int
	SelectionFilter             string
	SelectionCount              int
	SelectionUntil              int64
}

// ReplaceSourceTitles aligne les résumés d'une source sur rows : ajoute,
// met à jour et retire seulement ce qui diffère, sans toucher aux autres
// sources. Renvoie le nombre de lignes écrites ou retirées.
func (s *Store) ReplaceSourceTitles(ctx context.Context, source string, rows []SourceTitle) (int, error) {
	old := map[core.RatingKey]SourceTitle{}
	cur, err := s.db.QueryContext(ctx, `SELECT title_key,releases,fr,multi,vostfr,selection_filter,selection_count,selection_until
FROM pse_source_titles WHERE source_id=?`, source)
	if err != nil {
		return 0, err
	}
	for cur.Next() {
		var t SourceTitle
		var k int64
		if err := cur.Scan(&k, &t.Releases, &t.FR, &t.Multi, &t.VOSTFR, &t.SelectionFilter, &t.SelectionCount, &t.SelectionUntil); err != nil {
			cur.Close()
			return 0, err
		}
		t.Key = core.RatingKey(k)
		old[t.Key] = t
	}
	cur.Close()
	if err := cur.Err(); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, t := range rows {
		if o, ok := old[t.Key]; ok {
			delete(old, t.Key)
			if o == t {
				continue
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO pse_source_titles(title_key,source_id,releases,fr,multi,vostfr,selection_filter,selection_count,selection_until)
VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(title_key,source_id) DO UPDATE SET
releases=excluded.releases,fr=excluded.fr,multi=excluded.multi,vostfr=excluded.vostfr,
selection_filter=excluded.selection_filter,selection_count=excluded.selection_count,selection_until=excluded.selection_until`,
			int64(t.Key), source, t.Releases, t.FR, t.Multi, t.VOSTFR, t.SelectionFilter, t.SelectionCount, t.SelectionUntil); err != nil {
			return 0, err
		}
		n++
	}
	for k := range old {
		if _, err := tx.ExecContext(ctx, `DELETE FROM pse_source_titles WHERE title_key=? AND source_id=?`, int64(k), source); err != nil {
			return 0, err
		}
		n++
	}
	return n, tx.Commit()
}

// ClearSourceTitles retire tous les résumés d'une source.
func (s *Store) ClearSourceTitles(ctx context.Context, source string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pse_source_titles WHERE source_id=?`, source)
	return err
}

// CountSourceTitles compte les titres résumés pour une source.
func (s *Store) CountSourceTitles(ctx context.Context, source string) (n int, releases int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(releases),0) FROM pse_source_titles WHERE source_id=?`, source).Scan(&n, &releases)
	return
}

// sourceTitleColumns traduit des étiquettes de langue en colonnes du
// résumé. Les étiquettes que le résumé ne sait pas exprimer (VFQ, VFF,
// anglais…) sont ignorées ; ok est faux quand aucune ne reste, et le
// résumé ne compte alors pas.
func sourceTitleColumns(langs []string) (cols []string, ok bool) {
	seen := map[string]bool{}
	for _, l := range langs {
		var c string
		switch strings.ToLower(strings.TrimSpace(l)) {
		case "french", "fr", "vf":
			c = "fr"
		case "multi":
			c = "multi"
		case "vostfr", "subfrench":
			c = "vostfr"
		default:
			continue // étiquette que le résumé ne sait pas exprimer : ignorée (le filtre est un OU)
		}
		if !seen[c] {
			seen[c] = true
			cols = append(cols, c)
		}
	}
	return cols, len(cols) > 0
}

// SourceTitlesLangSQL renvoie la condition « une source résumée annonce une
// release dans une de ces langues pour ce titre ». Vide si une langue ne
// s'exprime pas dans le résumé.
func SourceTitlesLangSQL(keyCol string, langs []string) string {
	cols, ok := sourceTitleColumns(langs)
	if !ok {
		return ""
	}
	var or []string
	for _, c := range cols {
		or = append(or, "st."+c+">0")
	}
	return "EXISTS (SELECT 1 FROM pse_source_titles st WHERE st.title_key=" + keyCol + " AND (" + strings.Join(or, " OR ") + "))"
}

func (f Filter) technical() bool {
	return f.MinHeight > 0 || f.MaxHeight > 0 || len(f.VideoCodecs) > 0 || f.CachedOnly
}

// Le même filtre canonique identifie le compteur à la synchronisation et
// à la lecture. Le seuil varie indépendamment du nombre de versions.
func sfrTitleSelection(f Filter) (*sfrapi.FiltresTitres, string) {
	langs, ok := sourceTitleColumns(f.Languages)
	// Plusieurs langues peuvent partager une même empreinte. Seul le serveur
	// peut compter exactement leur union, même sans autre critère.
	if !f.technical() && len(langs) < 2 {
		return nil, ""
	}
	if f.MinHeight > 9999 || f.MaxHeight > 9999 || (f.MaxHeight > 0 && f.MinHeight > f.MaxHeight) {
		return nil, ""
	}
	if len(f.Languages) > 0 && !ok {
		return nil, ""
	}
	var codecs []string
	for _, v := range f.VideoCodecs {
		switch v {
		case "h264", "hevc", "av1":
			codecs = append(codecs, v)
		}
	}
	if len(f.VideoCodecs) > 0 && len(codecs) == 0 {
		return nil, ""
	}
	slices.Sort(langs)
	slices.Sort(codecs)
	req := &sfrapi.FiltresTitres{
		HauteurMin: max(0, f.MinHeight), HauteurMax: max(0, f.MaxHeight),
		Langues: langs, Codecs: slices.Compact(codecs), EnCache: f.CachedOnly,
	}
	key, _ := json.Marshal(req)
	return req, string(key)
}

// Le catalogue et le marquage des titres risqués doivent retenir le même
// décompte. Sans sélection, les langues peuvent se recouper, donc on ne
// retient que le plus grand compteur, jamais leur somme.
func sourceTitleCountSQL(db *sql.DB, f Filter) (string, []any) {
	fallback := ""
	if !f.technical() {
		if len(f.Languages) == 0 {
			return "st.releases", nil
		}
		cols, ok := sourceTitleColumns(f.Languages)
		if !ok {
			return "", nil
		}
		if len(cols) == 1 {
			return "st." + cols[0], nil
		}
		fn := "MAX"
		if store.DialectOf(db) == store.Postgres {
			fn = "GREATEST"
		}
		fallback = fn + "(st." + strings.Join(cols, ",st.") + ")"
	}
	// Un profil de qualité peut être activé après la synchronisation. Les
	// compteurs calculés pour le filtre simple ne prouvent rien sur ce profil.
	if quality.Active(db) {
		return fallback, nil
	}
	_, key := sfrTitleSelection(f)
	if key == "" {
		return fallback, nil
	}
	if fallback == "" {
		fallback = "0"
	}
	cond := "st.selection_filter=?"
	args := []any{key}
	if f.CachedOnly {
		cond += " AND st.selection_until>?"
		args = append(args, time.Now().Unix())
	}
	return "CASE WHEN " + cond + " THEN st.selection_count ELSE " + fallback + " END", args
}

func sourceTitlesPlayableSQL(db *sql.DB, keyCol string, f Filter, min int) (string, []any) {
	count, args := sourceTitleCountSQL(db, f)
	if count == "" {
		return "", nil
	}
	return "EXISTS (SELECT 1 FROM pse_source_titles st WHERE st.title_key=" + keyCol + " AND " + count + ">=?)", append(args, min)
}
