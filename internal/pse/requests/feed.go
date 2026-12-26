package requests

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_requests", 3, `
CREATE TABLE pse_scan_sizes(section INTEGER PRIMARY KEY,n INTEGER NOT NULL);
INSERT INTO pse_scan_sizes VALUES(1,0),(2,0);
CREATE TABLE pse_scan_titles(k INTEGER PRIMARY KEY,section INTEGER NOT NULL,changed INTEGER NOT NULL,recheck INTEGER NOT NULL,data TEXT NOT NULL);
CREATE INDEX pse_scan_updates ON pse_scan_titles(section,changed,k);
CREATE INDEX pse_scan_due ON pse_scan_titles(recheck,k);
CREATE TABLE pse_scan_cursor(id INTEGER PRIMARY KEY,stamp INTEGER NOT NULL,k INTEGER NOT NULL,ready INTEGER NOT NULL);
`)
	store.Register("pse_requests", 7, `
ALTER TABLE pse_scan_cursor ADD COLUMN sources TEXT NOT NULL DEFAULT '';
ALTER TABLE pse_scan_cursor ADD COLUMN rescan INTEGER NOT NULL DEFAULT 0;`)
}

type episode struct{ S, E, Mask int }
type entry struct {
	Title    string
	Mask     int
	Episodes []episode
}
type cursor struct {
	Stamp, Key int64
	Ready      int
	Sources    string
	Rescan     bool
}

func (s *Service) scanCursor(ctx context.Context) (cursor, error) {
	var c cursor
	err := s.db.QueryRowContext(ctx, "SELECT stamp,k,ready,sources,rescan FROM pse_scan_cursor WHERE id=1").Scan(&c.Stamp, &c.Key, &c.Ready, &c.Sources, &c.Rescan)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return c, err
}

// Keep a compact snapshot. Read the existing (last_seen,title_key) index in
// bounded pages. Leave the current second open for concurrent writers.
func (s *Service) advance(ctx context.Context, now int64) (int, error) {
	c, err := s.scanCursor(ctx)
	wasReady := c.Ready == 1
	if err != nil {
		return 0, err
	}
	const batch = 80
	var rows *sql.Rows
	// Source selection can change without any new sightings. Revisit keys
	// in bounded batches, preserving the existing view and the Jellyfin queue.
	if s.sourceSignature != nil {
		if signature := s.sourceSignature(); signature != c.Sources {
			c.Sources = signature
			c.Rescan = wasReady
			c.Key = 0
			c.Stamp = now - 1
		}
	}
	bootstrap := !wasReady || c.Rescan
	if bootstrap {
		// Bootstrap once per title, even when it has thousands of sightings.
		if c.Stamp == 0 {
			c.Stamp = now - 1
		}
		rows, err = s.db.QueryContext(ctx, `SELECT DISTINCT title_key FROM pse_releases WHERE title_key>? ORDER BY title_key LIMIT ?`, c.Key, batch)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT DISTINCT last_seen,title_key FROM pse_releases WHERE (last_seen,title_key)>(?,?) AND last_seen<? ORDER BY last_seen,title_key LIMIT ?`, c.Stamp, c.Key, now, batch)
	}
	if err != nil {
		return 0, err
	}
	keys := map[core.RatingKey]bool{}
	n := 0
	for rows.Next() {
		if bootstrap {
			err = rows.Scan(&c.Key)
		} else {
			err = rows.Scan(&c.Stamp, &c.Key)
		}
		if err != nil {
			rows.Close()
			return 0, err
		}
		n++
		k := core.RatingKey(c.Key)
		if k.Kind() == core.KindEpisode {
			k = core.ShowKey(k.TMDB())
		}
		if k.TMDB() > 0 && (k.Kind() == core.KindMovie || k.Kind() == core.KindShow) {
			keys[k] = true
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return 0, rows.Err()
	}
	// Catch removals, source changes and age-outs without scanning the catalog.
	due, err := s.db.QueryContext(ctx, "SELECT k FROM pse_scan_titles WHERE recheck<=? ORDER BY recheck,k LIMIT 20", now)
	if err != nil {
		return 0, err
	}
	for due.Next() {
		var k core.RatingKey
		if err = due.Scan(&k); err != nil {
			due.Close()
			return 0, err
		}
		keys[k] = true
	}
	due.Close()
	if due.Err() != nil {
		return 0, due.Err()
	}
	if n == 0 && len(keys) == 0 && !bootstrap {
		return 0, nil
	}
	if n < batch && bootstrap {
		c.Rescan = false
		c.Key = 0
		c.Ready = 1
	}
	ids := make([]core.RatingKey, 0, len(keys))
	for key := range keys {
		ids = append(ids, key)
	}
	idx, err := s.lookup(ctx, ids)
	if err != nil {
		return 0, err
	}
	values := map[core.RatingKey]*entry{}
	for coord, hit := range idx {
		if coord.UHD {
			continue
		}
		v := values[coord.Key]
		if v == nil {
			v = &entry{Title: hit.Title}
			values[coord.Key] = v
		}
		mask := 1
		if hit.FourK {
			mask = 2
			if hit.Standard {
				mask = 3
			}
		}
		if coord.Key.Kind() == core.KindMovie {
			v.Mask = mask
		} else {
			v.Episodes = append(v.Episodes, episode{coord.Season, coord.Episode, mask})
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Keep membership stable across changes. SeerrNG caps each Plex library
	// at 100,000 items. Maintain the page totals without a count per request.
	sizes, err := sectionSizes(ctx, tx)
	if err != nil {
		return 0, err
	}
	dirty := map[int]bool{}
	// Both scanners advance the same cursor. Keep changes for a previously
	// paired Jellyfin scanner even while Plex consumes the projection.
	queue := wasReady && jellySecret() != ""
	if wasReady && !queue {
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pse_jf_identity WHERE id=1)").Scan(&queue); err != nil {
			return 0, err
		}
	}

	for _, key := range ids {
		var section int
		var previous string
		e := tx.QueryRowContext(ctx, "SELECT section,data FROM pse_scan_titles WHERE k=?", int64(key)).Scan(&section, &previous)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return 0, e
		}
		v := values[key]
		if v == nil {
			if section == 0 {
				continue
			}
			if _, err = tx.ExecContext(ctx, "DELETE FROM pse_jf_pending WHERE k=?", int64(key)); err != nil {
				return 0, err
			}
			sizes[section]--
			dirty[section] = true
			if _, err = tx.ExecContext(ctx, "DELETE FROM pse_scan_titles WHERE k=?", int64(key)); err != nil {
				return 0, err
			}
			continue
		}
		if section == 0 {
			section = 1
			if key.Kind() == core.KindShow {
				section = 2
			}
			for sizes[section] >= 50000 {
				section += 2
			}
			sizes[section]++
			dirty[section] = true
		}
		if key.Kind() == core.KindShow {
			sort.Slice(v.Episodes, func(i, j int) bool { a, b := v.Episodes[i], v.Episodes[j]; return a.S < b.S || a.S == b.S && a.E < b.E })
		}
		data, err := json.Marshal(v)
		if err != nil {
			return 0, err
		}
		if queue && previous != string(data) {
			if _, err = tx.ExecContext(ctx, "DELETE FROM pse_jf_pending WHERE k=?", int64(key)); err != nil {
				return 0, err
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO pse_jf_pending(k,section) VALUES(?,?)", int64(key), section); err != nil {
				return 0, err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO pse_scan_titles(k,section,changed,recheck,data) VALUES(?,?,?,?,?)
 ON CONFLICT(k) DO UPDATE SET changed=CASE WHEN pse_scan_titles.data<>excluded.data THEN excluded.changed ELSE pse_scan_titles.changed END,recheck=excluded.recheck,data=excluded.data`, int64(key), section, now, now+86400, string(data))
		if err != nil {
			return 0, err
		}
	}
	for id := range dirty {
		if _, err = tx.ExecContext(ctx, "INSERT INTO pse_scan_sizes VALUES(?,?) ON CONFLICT(section) DO UPDATE SET n=excluded.n", id, sizes[id]); err != nil {
			return 0, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO pse_scan_cursor(id,stamp,k,ready,sources,rescan) VALUES(1,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET stamp=excluded.stamp,k=excluded.k,ready=excluded.ready,sources=excluded.sources,rescan=excluded.rescan`, c.Stamp, c.Key, c.Ready, c.Sources, c.Rescan)
	if err != nil {
		return 0, err
	}
	return n + len(ids), tx.Commit()
}

func sectionSizes(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[int]int, error) {
	rows, err := q.QueryContext(ctx, "SELECT section,n FROM pse_scan_sizes")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sizes := map[int]int{}
	for rows.Next() {
		var id, n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		sizes[id] = n
	}
	return sizes, rows.Err()
}
func feedDigest() []byte {
	if scanMode() != "plex" || pseenv.Get("PSE_REQUESTS_PLEX_SHA256") == "" || !Load().Enabled {
		return nil
	}
	sum, err := hex.DecodeString(strings.TrimSpace(pseenv.Get("PSE_REQUESTS_PLEX_SHA256")))
	if err != nil || len(sum) != sha256.Size {
		return nil
	}
	return sum
}
func (s *Service) runFeed(ctx context.Context) {
	defer close(s.feedDone)
	delay := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = 15 * time.Second
		if s.lookup == nil || (feedDigest() == nil && jellySecret() == "") {
			continue
		}
		tick, cancel := context.WithTimeout(ctx, 10*time.Second)
		n, err := s.advance(tick, time.Now().Unix())
		cancel()
		s.feedError.Store(err != nil)
		if err == nil && n > 0 {
			delay = 500 * time.Millisecond
		}
	}
}

type object = map[string]any

func media(mask int) []object {
	out := []object{}
	if mask&1 != 0 {
		out = append(out, object{"videoResolution": "standard"})
	}
	if mask&2 != 0 {
		out = append(out, object{"videoResolution": "4k"})
	}
	return out
}
func item(key core.RatingKey, v entry, stamp int64, section int) object {
	typ := "movie"
	if key.Kind() == core.KindShow {
		typ = "show"
	}
	guid := fmt.Sprintf("tmdb://%d", key.TMDB())
	title := v.Title
	if title == "" {
		title = guid
	}
	return object{"type": typ, "librarySectionID": strconv.Itoa(section), "ratingKey": key.String(), "title": title, "guid": guid, "Guid": []object{{"id": guid}}, "addedAt": stamp, "updatedAt": stamp, "Media": media(v.Mask)}
}
func episodeItem(key core.RatingKey, ep episode, stamp int64) object {
	return object{"type": "episode", "ratingKey": core.EpisodeKey(key.TMDB(), ep.S, ep.E).String(), "index": ep.E, "parentIndex": ep.S, "parentRatingKey": core.SeasonKey(key.TMDB(), ep.S).String(), "grandparentRatingKey": key.String(), "addedAt": stamp, "Media": media(ep.Mask)}
}

func (s *Service) page(r *http.Request, section int) (object, error) {
	start, _ := strconv.Atoi(r.Header.Get("X-Plex-Container-Start"))
	size, _ := strconv.Atoi(r.Header.Get("X-Plex-Container-Size"))
	if start < 0 || size < 0 {
		return nil, invalid
	}
	if size == 0 {
		size = 50
	}
	size = min(size, 500)
	q := r.URL.Query()
	since := int64(0)
	if q.Has("addedAt>>") {
		v, e := strconv.ParseInt(q.Get("addedAt>>"), 10, 64)
		if e != nil || v < 0 {
			return nil, invalid
		}
		since = v
	}
	ctx := r.Context()
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT n FROM pse_scan_sizes WHERE section=?", section).Scan(&total); err != nil {
		return nil, err
	}
	limit := size
	if since > 0 {
		limit++
	}
	rows, err := s.db.QueryContext(ctx, "SELECT k,changed,data FROM pse_scan_titles WHERE section=? AND changed>=? ORDER BY changed DESC,k DESC LIMIT ? OFFSET ?", section, since, limit, start)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []object{}
	for rows.Next() {
		var key core.RatingKey
		var stamp int64
		var data string
		var v entry
		if err := rows.Scan(&key, &stamp, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			return nil, err
		}
		if section%2 == 0 && q.Get("type") == "4" {
			if len(v.Episodes) == 0 {
				return nil, invalid
			}
			items = append(items, episodeItem(key, v.Episodes[0], stamp))
		} else {
			items = append(items, item(key, v, stamp, section))
		}
	}
	if since > 0 {
		if len(items) > size {
			items = items[:size]
			s.feedOverflow.Store(time.Now().Unix())
		}
		total = len(items)
	}
	return object{"totalSize": total, "offset": start, "size": len(items), "Metadata": items}, rows.Err()
}
func (s *Service) metadata(r *http.Request, path string) (object, error) {
	raw, children := strings.CutSuffix(path, "/children")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, invalid
	}
	key := core.RatingKey(id)
	sn := 0
	if children {
		if key.Kind() != core.KindSeason {
			return nil, invalid
		}
		sn = key.Season()
		key = core.ShowKey(key.TMDB())
	}
	var data string
	var stamp int64
	var section int
	var v entry
	if err = s.db.QueryRowContext(r.Context(), "SELECT changed,data,section FROM pse_scan_titles WHERE k=?", int64(key)).Scan(&stamp, &data, &section); err != nil {
		return nil, err
	}
	if err = json.Unmarshal([]byte(data), &v); err != nil {
		return nil, err
	}
	items := []object{}
	last := -1
	for _, ep := range v.Episodes {
		if children {
			if ep.S == sn {
				items = append(items, episodeItem(key, ep, stamp))
			}
			continue
		}
		if ep.S != last {
			last = ep.S
			items = append(items, object{"type": "season", "index": last, "ratingKey": core.SeasonKey(key.TMDB(), last).String()})
		}
	}
	if !children {
		m := item(key, v, stamp, section)
		m["Children"] = object{"size": len(items), "Metadata": items}
		items = []object{m}
	}
	return object{"size": len(items), "Metadata": items}, nil
}

// Only the paired scanner sees the read-only projection. All other traffic
// follows Remix's normal authentication and library routing.
func (s *Service) ServeScanner(w http.ResponseWriter, r *http.Request) bool {
	product := r.Header.Get("X-Plex-Product")
	if r.Method != "GET" || product != "Seerr" && product != "SeerrNG" {
		return false
	}
	digest := feedDigest()
	if digest == nil {
		return false
	}
	token := r.Header.Get("X-Plex-Token")
	sum := sha256.Sum256([]byte(token))
	if token == "" || subtle.ConstantTimeCompare(digest, sum[:]) != 1 || !s.plexValid(r.Context(), token, sum) {
		http.NotFound(w, r)
		return true
	}
	var out object
	var err error
	path := r.URL.Path
	switch path {
	case "/":
		out = object{"machineIdentifier": "remix-seerr-" + hex.EncodeToString(sum[:6]), "friendlyName": "Remix Index"}
	case "/library/sections":
		sizes, e := sectionSizes(r.Context(), s.db)
		if e != nil {
			reply(w, 503, nil)
			return true
		}
		dirs := []object{}
		for id := 1; id <= 2*len(sizes); id++ {
			if _, ok := sizes[id]; !ok {
				continue
			}
			typ, title := "movie", "Films"
			if id%2 == 0 {
				typ, title = "show", "Séries"
			}
			if id > 2 {
				title += fmt.Sprintf(" %d", (id+1)/2)
			}
			dirs = append(dirs, object{"key": strconv.Itoa(id), "title": "Index Remix - " + title, "type": typ, "agent": "tv.plex.agents." + typ})
		}
		out = object{"size": len(dirs), "Directory": dirs}
	default:
		c, e := s.scanCursor(r.Context())
		if e != nil || c.Ready == 0 || s.feedError.Load() {
			reply(w, 503, nil)
			return true
		}
		switch {
		case strings.HasPrefix(path, "/library/sections/") && strings.HasSuffix(path, "/all"):
			id, e := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(path, "/library/sections/"), "/all"))
			if e != nil || id < 1 {
				err = invalid
			} else {
				out, err = s.page(r, id)
			}
		case strings.HasPrefix(path, "/library/metadata/"):
			out, err = s.metadata(r, strings.TrimPrefix(path, "/library/metadata/"))
		default:
			err = invalid
		}
	}
	if err == invalid || errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
	} else if err != nil {
		reply(w, 503, nil)
	} else {
		reply(w, 200, object{"MediaContainer": out})
	}
	return true
}

// Serialize refreshes across scanner pages and retain only the paired digest.
func (s *Service) plexValid(ctx context.Context, token string, sum [32]byte) bool {
	s.plexLock.Lock()
	defer s.plexLock.Unlock()
	if s.plexDigest == sum && time.Now().Before(s.plexExpiry) {
		return s.plexAllowed
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	s.plexDigest = sum
	s.plexAllowed = s.verifyPlex != nil && s.verifyPlex(ctx, token) && ctx.Err() == nil
	ttl := time.Minute
	if !s.plexAllowed {
		ttl = 5 * time.Second
	}
	s.plexExpiry = time.Now().Add(ttl)
	return s.plexAllowed
}

func (s *Service) scanReport(ctx context.Context) object {
	mode := scanMode()
	if mode == "off" || mode == "plex" && !Load().Enabled {
		return nil
	}
	if feedDigest() == nil && jellySecret() == "" {
		return object{"state": "invalid", "mode": mode}
	}
	c, err := s.scanCursor(ctx)
	sizes, e := sectionSizes(ctx, s.db)
	if err != nil || e != nil || s.feedError.Load() {
		return object{"state": "error"}
	}
	count := 0
	for _, n := range sizes {
		count += n
	}
	state := "building"
	if c.Ready == 1 && !c.Rescan {
		state = "ready"
	}
	report := object{"state": state, "titles": count, "sections": len(sizes), "mode": mode}
	if mode == "jellyfin" {
		var pending int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pse_jf_pending").Scan(&pending); err != nil {
			return object{"state": "error"}
		}
		report["pending"] = pending
	} else {
		report["overflow"] = s.feedOverflow.Load()
	}
	return report
}
