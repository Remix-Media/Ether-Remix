package requests

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

const JellyPath = "/api/integrations/seerr/jellyfin"
const jellyUser = "remix-index"

func init() {
	store.Register("pse_requests", 4, `
 CREATE TABLE pse_jf_identity(id INTEGER PRIMARY KEY,seed TEXT NOT NULL);
 CREATE TABLE pse_jf_pending(seq INTEGER PRIMARY KEY AUTOINCREMENT,k INTEGER NOT NULL UNIQUE,section INTEGER NOT NULL,offered INTEGER NOT NULL DEFAULT 0);
 CREATE INDEX pse_jf_order ON pse_jf_pending(section,offered,seq);`)
	store.Register("pse_requests", 6, `ALTER TABLE pse_jf_pending ADD COLUMN delivered TEXT NOT NULL DEFAULT '{}';`)
}

// Empty preserves the existing digest-based configuration on upgrade.
func scanMode() string {
	switch v := pseenv.Get("PSE_REQUESTS_SCANNER"); v {
	case "plex", "jellyfin":
		return v
	case "", "auto":
		if pseenv.Get("PSE_REQUESTS_PLEX_SHA256") != "" {
			return "plex"
		}
	}
	return "off"
}

func jellySecret() string {
	if scanMode() != "jellyfin" {
		return ""
	}
	v := pseenv.Get("PSE_REQUESTS_JELLYFIN_SECRET")
	c := Load()
	if len(v) < 32 || v == c.Key || v == c.Hook || v == pseenv.Get("PSE_REQUESTS_DISPATCH") {
		return ""
	}
	return v
}
func signedToken(secret, kind string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte("remix-index/v1/" + kind))
	return hex.EncodeToString(h.Sum(nil))
}

var jellyAuth = regexp.MustCompile(`(?i)(?:^|,|\s)\s*Token="([0-9a-f]{64})"`)

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func jellyID(k core.RatingKey) string { return fmt.Sprintf("%032x", int64(k)) }
func jellyKey(s string) (core.RatingKey, error) {
	if len(s) != 32 {
		return 0, invalid
	}
	n, e := strconv.ParseInt(s, 16, 64)
	if e != nil || n < 1 {
		return 0, invalid
	}
	return core.RatingKey(n), nil
}
func jellyList(items []object, total, start int) object {
	return object{"Items": items, "TotalRecordCount": total, "StartIndex": start}
}

// A password rotation invalidates credentials without changing the owner ID.
func (s *Service) jellyIdentity(ctx context.Context) (string, error) {
	if id, ok := s.jfSeed.Load().(string); ok {
		return id, nil
	}
	var seed string
	err := s.db.QueryRowContext(ctx, "SELECT seed FROM pse_jf_identity WHERE id=1").Scan(&seed)
	if errors.Is(err, sql.ErrNoRows) {
		var random [32]byte
		if _, err = rand.Read(random[:]); err != nil {
			return "", err
		}
		if _, err = s.db.ExecContext(ctx, "INSERT INTO pse_jf_identity VALUES(1,?) ON CONFLICT(id) DO NOTHING", hex.EncodeToString(random[:])); err != nil {
			return "", err
		}
		err = s.db.QueryRowContext(ctx, "SELECT seed FROM pse_jf_identity WHERE id=1").Scan(&seed)
	}
	if err == nil {
		s.jfSeed.Store(seed)
	}
	return seed, err
}

// This endpoint has its own identity and credentials. It never authenticates
// against the host's viewer accounts or forwards an operation to Jellyfin.
func (s *Service) Jellyfin(w http.ResponseWriter, r *http.Request) {
	secret := jellySecret()
	if secret == "" {
		http.NotFound(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, JellyPath)
	seed, err := s.jellyIdentity(r.Context())
	if err != nil {
		reply(w, 503, nil)
		return
	}
	server := signedToken(seed, "server")[:32]
	uid := signedToken(seed, "user")[:32]
	info := object{"Id": server, "ServerName": "Remix Index", "Version": "10.10.7", "ProductName": "Jellyfin", "StartupWizardCompleted": true}
	user := object{"Id": uid, "ServerId": server, "Name": jellyUser, "ServerName": "Remix Index", "Configuration": object{"GroupedFolders": []string{}}, "Policy": object{"IsAdministrator": true, "IsDisabled": false, "EnableMediaPlayback": false}}
	login, api := signedToken(secret, "session/"+seed), signedToken(secret, "scanner/"+seed)
	if r.Method == "GET" && path == "/System/Info/Public" {
		reply(w, 200, info)
		return
	}
	if r.Method == "POST" && path == "/Users/AuthenticateByName" {
		var a struct{ Username, Pw string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&a) != nil || a.Username != jellyUser || !same(a.Pw, secret) {
			reply(w, 401, nil)
			return
		}
		reply(w, 200, object{"User": user, "ServerId": server, "AccessToken": login})
		return
	}
	token := ""
	if m := jellyAuth.FindStringSubmatch(r.Header.Get("Authorization")); m != nil {
		token = m[1]
	}
	owner := same(token, login)
	if !owner && !same(token, api) {
		reply(w, 401, nil)
		return
	}
	if path == "/Auth/Keys" {
		if !owner {
			http.NotFound(w, r)
			return
		}
		if r.Method == "POST" && r.URL.Query().Get("App") == "Seerr" {
			w.WriteHeader(204)
			return
		}
		if r.Method == "GET" {
			reply(w, 200, jellyList([]object{{"AppName": "Seerr", "AccessToken": api}}, 1, 0))
			return
		}
	}
	if r.Method != "GET" {
		http.NotFound(w, r)
		return
	}
	switch path {
	case "/System/Info":
		reply(w, 200, info)
		return
	case "/Users":
		reply(w, 200, []object{user})
		return
	case "/Users/Me", "/Users/" + uid:
		reply(w, 200, user)
		return
	case "/Library/MediaFolders", "/Users/Me/Views", "/Users/" + uid + "/Views":
		sizes, err := sectionSizes(r.Context(), s.db)
		if err != nil {
			reply(w, 503, nil)
			return
		}
		folders := []object{}
		for id := 1; id <= len(sizes)*2; id++ {
			if _, ok := sizes[id]; !ok {
				continue
			}
			title, typ := "Films", "movies"
			if id%2 == 0 {
				title, typ = "Séries", "tvshows"
			}
			if id > 2 {
				title += fmt.Sprintf(" %d", (id+1)/2)
			}
			folders = append(folders, object{"Id": jellyID(core.RatingKey(id)), "Name": "Index Remix - " + title, "CollectionType": typ, "Type": "CollectionFolder", "IsFolder": true})
		}
		reply(w, 200, jellyList(folders, len(folders), 0))
		return
	}
	c, e := s.scanCursor(r.Context())
	if e != nil || c.Ready == 0 || s.feedError.Load() {
		reply(w, 503, nil)
		return
	}
	q := url.Values{}
	for name, v := range r.URL.Query() {
		q[strings.ToLower(name)] = v
	}
	if user := q.Get("userid"); user != "" && user != uid && user != "Me" {
		http.NotFound(w, r)
		return
	}
	var result any
	var ack jellyAck
	switch {
	case strings.HasPrefix(path, "/Users/"+uid+"/Items/"):
		id := strings.TrimPrefix(path, "/Users/"+uid+"/Items/")
		result, ack, e = s.jellyDetail(r.Context(), id, "", q)
		if e == nil {
			items := result.(object)["Items"].([]object)
			if len(items) != 1 {
				e = invalid
			} else {
				result = items[0]
			}
		}
	case path == "/Items" && strings.EqualFold(q.Get("includeitemtypes"), "Episode"):
		result, ack, e = s.jellyDetail(r.Context(), q.Get("parentid"), "Episodes", q)
	case path == "/Items" && q.Get("ids") == "" || path == "/Items/Latest":
		result, e = s.jellyPage(r.Context(), q, path == "/Items/Latest")
	case path == "/Items":
		result, ack, e = s.jellyDetail(r.Context(), q.Get("ids"), "", q)
	case strings.HasPrefix(path, "/Shows/"):
		id, kind, _ := strings.Cut(strings.TrimPrefix(path, "/Shows/"), "/")
		if kind != "Seasons" && kind != "Episodes" {
			e = invalid
		} else {
			result, ack, e = s.jellyDetail(r.Context(), id, kind, q)
		}
	default:
		e = invalid
	}
	if e == invalid || errors.Is(e, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if e != nil {
		reply(w, 503, nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	// A series detail has no episode data. Keep its revision pending until
	// all season responses have been written successfully.
	if err := json.NewEncoder(w).Encode(result); err == nil && ack.seq > 0 {
		s.delivered(r.Context(), ack)
	}
}

type jellyAck struct {
	seq      int64
	season   string
	required map[string]bool
}

// Failed writes leave the revision eligible for a later scan. Sequence numbers
// prevent a late response from acknowledging a newer revision of the same title.
func (s *Service) delivered(ctx context.Context, a jellyAck) {
	if a.season == "" || len(a.required) == 1 {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM pse_jf_pending WHERE seq=?", a.seq)
		return
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	var raw string
	var seen map[string]bool
	if tx.QueryRowContext(ctx, "SELECT delivered FROM pse_jf_pending WHERE seq=?", a.seq).Scan(&raw) != nil || json.Unmarshal([]byte(raw), &seen) != nil || seen == nil || seen[a.season] {
		return
	}
	seen[a.season] = true
	// Ignore older acknowledgements for optional seasons.
	complete := true
	for season := range a.required {
		if !seen[season] {
			complete = false
			break
		}
	}
	if complete {
		_, err = tx.ExecContext(ctx, "DELETE FROM pse_jf_pending WHERE seq=?", a.seq)
	} else {
		data, _ := json.Marshal(seen)
		_, err = tx.ExecContext(ctx, "UPDATE pse_jf_pending SET delivered=? WHERE seq=?", string(data), a.seq)
	}
	if err == nil {
		_ = tx.Commit()
	}
}

func jellyBasic(k core.RatingKey, title string, stamp int64) object {
	typ := "Movie"
	if k.Kind() == core.KindShow {
		typ = "Series"
	}
	if title == "" {
		title = fmt.Sprintf("TMDB %d", k.TMDB())
	}
	return object{"Id": jellyID(k), "Type": typ, "Name": title, "IsFolder": typ == "Series", "DateCreated": time.Unix(stamp, 0).UTC().Format(time.RFC3339), "ProviderIds": object{"Tmdb": strconv.FormatInt(k.TMDB(), 10)}}
}

func jellyQuality(m object, mask int) {
	streams := []object{}
	for _, v := range []struct{ flag, width, height int }{{1, 1920, 1080}, {2, 3840, 2160}} {
		if mask&v.flag == 0 {
			continue
		}
		m["Width"], m["Height"] = v.width, v.height
		streams = append(streams, object{"MediaStreams": []object{{"Type": "Video", "Width": v.width, "Height": v.height}}})
	}
	m["MediaSources"] = streams
}

func (s *Service) jellyDetail(ctx context.Context, id, kind string, q url.Values) (any, jellyAck, error) {
	k, e := jellyKey(id)
	if e != nil {
		return nil, jellyAck{}, e
	}
	var data string
	var stamp, seq int64
	e = s.db.QueryRowContext(ctx, `SELECT t.data,t.changed,COALESCE(p.seq,0) FROM pse_scan_titles t LEFT JOIN pse_jf_pending p ON t.k=p.k WHERE t.k=?`, int64(k)).Scan(&data, &stamp, &seq)
	if errors.Is(e, sql.ErrNoRows) && kind == "" {
		return jellyList([]object{}, 0, 0), jellyAck{}, nil
	}
	if e != nil {
		return nil, jellyAck{}, e
	}
	var v entry
	if e = json.Unmarshal([]byte(data), &v); e != nil {
		return nil, jellyAck{}, e
	}
	if kind == "" {
		m := jellyBasic(k, v.Title, stamp)
		if v.Mask != 0 {
			jellyQuality(m, v.Mask)
		}
		if k.Kind() != core.KindMovie {
			seq = 0
		}
		return jellyList([]object{m}, 1, 0), jellyAck{seq: seq}, nil
	}
	if k.Kind() != core.KindShow {
		return nil, jellyAck{}, invalid
	}
	list := []object{}
	seasons := map[string]bool{}
	for _, ep := range v.Episodes {
		season := jellyID(core.SeasonKey(k.TMDB(), ep.S))
		first := !seasons[season]
		seasons[season] = true
		if kind == "Seasons" {
			if !first {
				continue
			}
			list = append(list, object{"Name": fmt.Sprintf("Season %d", ep.S), "Id": season, "SeriesId": id, "Type": "Season", "IndexNumber": ep.S})
		} else if q.Get("seasonid") == "" || q.Get("seasonid") == season {
			m := object{"Id": jellyID(core.EpisodeKey(k.TMDB(), ep.S, ep.E)), "Name": fmt.Sprintf("S%02dE%02d", ep.S, ep.E), "Type": "Episode", "SeriesId": id, "SeasonId": season, "ParentIndexNumber": ep.S, "IndexNumber": ep.E}
			jellyQuality(m, ep.Mask)
			list = append(list, m)
		}
	}
	ack := jellyAck{}
	if kind == "Episodes" && len(list) > 0 {
		// Seerr and SeerrNG skip specials by default. Keep S00 browsable,
		// but do not make a regular series wait for an optional season.
		if len(seasons) > 1 {
			delete(seasons, jellyID(core.SeasonKey(k.TMDB(), 0)))
		}
		season := q.Get("seasonid")
		if season == "" || seasons[season] {
			ack = jellyAck{seq, season, seasons}
		}
	}
	return jellyList(list, len(list), 0), ack, nil
}

func (s *Service) jellyPage(ctx context.Context, q url.Values, recent bool) (any, error) {
	section, e := jellyKey(q.Get("parentid"))
	if e != nil {
		return nil, e
	}
	var total int
	if e = s.db.QueryRowContext(ctx, "SELECT n FROM pse_scan_sizes WHERE section=?", int64(section)).Scan(&total); e != nil {
		return nil, e
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	start, _ := strconv.Atoi(q.Get("startindex"))
	if limit < 0 || start < 0 {
		return nil, invalid
	}
	if limit == 0 || limit > 50000 {
		limit = 50000
	}
	var rows *sql.Rows
	if recent {
		rows, e = s.db.QueryContext(ctx, `SELECT t.k,t.changed,t.data,p.seq FROM pse_jf_pending p JOIN pse_scan_titles t ON t.k=p.k WHERE p.section=? ORDER BY p.offered,p.seq LIMIT ?`, int64(section), min(12, limit))
	} else {
		rows, e = s.db.QueryContext(ctx, `SELECT k,changed,data,0 FROM pse_scan_titles WHERE section=? ORDER BY changed DESC,k DESC LIMIT ? OFFSET ?`, int64(section), limit, start)
	}
	if e != nil {
		return nil, e
	}
	items := []object{}
	args := []any{}
	for rows.Next() {
		var k core.RatingKey
		var stamp, seq int64
		var data string
		var v struct{ Title string }
		if e = rows.Scan(&k, &stamp, &data, &seq); e != nil {
			rows.Close()
			return nil, e
		}
		if e = json.Unmarshal([]byte(data), &v); e != nil {
			rows.Close()
			return nil, e
		}
		items = append(items, jellyBasic(k, v.Title, stamp))
		if seq > 0 {
			args = append(args, seq)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	if recent {
		if len(args) > 0 {
			_, e = s.db.ExecContext(ctx, "UPDATE pse_jf_pending SET offered=offered+1 WHERE seq IN ("+store.Placeholders(len(args))+")", args...)
		}
		return items, e
	}
	return jellyList(items, total, start), nil
}
