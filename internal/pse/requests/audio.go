package requests

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_requests", 8, `
CREATE TABLE pse_request_audio(scope TEXT NOT NULL,id INTEGER NOT NULL,digest TEXT NOT NULL,kind TEXT NOT NULL,title TEXT NOT NULL,creator TEXT NOT NULL,source TEXT NOT NULL,state TEXT NOT NULL,receipt TEXT NOT NULL,revision TEXT NOT NULL,epub TEXT,created INTEGER NOT NULL,PRIMARY KEY(scope,id),UNIQUE(scope,digest),UNIQUE(scope,epub));
CREATE INDEX pse_request_audio_pending ON pse_request_audio(scope,state,created);
`)
	store.Register("pse_requests", 9, `CREATE INDEX pse_request_audio_transfer ON pse_request_audio(epub,state);`)
}

var audioKey = regexp.MustCompile("^bok_[A-Za-z0-9]{49}$")
var mbid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func (c Config) AudioEnabled() bool {
	k := pseenv.Get("PSE_REQUESTS_AUDIO_KEY")
	return c.Enabled && c.Base != "" && c.Key != "" && audioKey.MatchString(k) && k != c.Key && k != c.Hook && k != pseenv.Get("PSE_REQUESTS_DISPATCH") && k != pseenv.Get("PSE_REQUESTS_JELLYFIN_SECRET")
}

// Audio receipts are private to the owner. Neither protocol supplies a Remix viewer.
type Audio struct {
	ID                                  int64
	Kind, Title, Creator, Source, State string
	Receipt                             string `json:"-"`
	Revision                            string `json:"-"`
}

const audioColumns = "id,kind,title,creator,source,state,receipt,revision"

func readAudio(row interface{ Scan(...any) error }) (Audio, error) {
	var a Audio
	err := row.Scan(&a.ID, &a.Kind, &a.Title, &a.Creator, &a.Source, &a.State, &a.Receipt, &a.Revision)
	return a, err
}

func (s *Service) AudioList(ctx context.Context, c Config, state string) ([]Audio, error) {
	if !c.AudioEnabled() {
		return nil, invalid
	}
	q := "SELECT " + audioColumns + " FROM pse_request_audio WHERE scope=?"
	args := []any{c.dispatchScope()}
	if state != "" {
		q += " AND state=?"
		args = append(args, state)
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY created DESC,id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Audio{}
	for rows.Next() {
		a, err := readAudio(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Service) AudioItem(ctx context.Context, c Config, id int64) (Audio, error) {
	if !c.AudioEnabled() {
		return Audio{}, invalid
	}
	return readAudio(s.db.QueryRowContext(ctx, "SELECT "+audioColumns+" FROM pse_request_audio WHERE scope=? AND id=?", c.dispatchScope(), id))
}

// ReserveTransfer uses the same scoped uniqueness constraint as EbookRequest.
// Two BookOrbit IDs can select the same descriptor. Keep the claim while
// switching from Libnup to Hydranos, including across a lost reply or restart.
func (s *Service) ReserveTransfer(ctx context.Context, tx *sql.Tx, c Config, a Audio, source, receipt string) error {
	if tx == nil || (a.State != "review" && a.State != "uncertain") || (a.Kind != "ebook" && a.Kind != "audiobook") || source == "" || receipt == "" || Load() != c || !c.AudioEnabled() {
		return invalid
	}
	q := `UPDATE pse_request_audio SET state='uncertain',receipt=?,epub=?
		WHERE scope=? AND id=? AND state=?`
	args := []any{receipt, "direct/" + source, c.dispatchScope(), a.ID, a.State}
	if a.State == "uncertain" {
		// Move only this exact Libnup intent following a confirmed refusal.
		// Never replace a different source or a concurrently reconciled job.
		q += " AND receipt=? AND epub=?"
		args = append(args, a.Receipt, "direct/"+source)
	}
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return invalid
	}
	return nil
}

// Save the reservation before a non-repeatable operation. An interrupted write
// is displayed for inspection and never automatically sent a second time.
func (s *Service) MoveAudio(ctx context.Context, c Config, a Audio, state, receipt, revision string) error {
	if (a.State == "review" || a.State == "waiting" || a.State == "acquiring" || a.State == "importing" || a.State == "stream") && (Load() != c || !c.AudioEnabled()) {
		return invalid
	}
	release := a.Kind == "ebook" && (state == "review" || state == "cancelled")
	if !release && state != "waiting" {
		return s.moveAudio(ctx, nil, c, a, state, receipt, revision)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	lock := store.ForUpdate(store.DialectOf(s.db))
	if release {
		var key sql.NullString
		if err := tx.QueryRowContext(ctx, "SELECT epub FROM pse_request_audio WHERE scope=? AND id=?"+lock, c.dispatchScope(), a.ID).Scan(&key); err != nil {
			return err
		}
		if key.Valid && !strings.HasPrefix(key.String, "direct/") {
			if _, err := tx.ExecContext(ctx, `UPDATE pse_request_audio SET state='review',receipt='',revision=''
				WHERE scope=? AND kind='ebook' AND state='linked' AND (revision || '/' || receipt)=?`, c.dispatchScope(), key.String); err != nil {
				return err
			}
		}
	} else {
		// No row exists to lock on first subscription. Serialize competing
		// claims before the unique constraint, then hold the owner row until
		// the link is visible to a concurrent refusal.
		key := revision + "/" + receipt
		if err := store.LockKey(ctx, store.DialectOf(s.db), tx, "seerr/epub/"+c.dispatchScope()+"/"+key); err != nil {
			return err
		}
		var existing int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM pse_request_audio WHERE scope=? AND epub=?
			AND state IN ('waiting','uncertain','conversion')`+lock, c.dispatchScope(), key).Scan(&existing)
		if err == nil && existing != a.ID {
			state = "linked"
		} else if err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	if err := s.moveAudio(ctx, tx, c, a, state, receipt, revision); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) moveAudio(ctx context.Context, tx *sql.Tx, c Config, a Audio, state, receipt, revision string) error {
	q := "UPDATE pse_request_audio SET state=?,receipt=?,revision=?"
	args := []any{state, receipt, revision}
	if state == "review" {
		q += ",epub=NULL"
	}
	if state == "local" || state == "conversion" {
		// Once a direct transfer has finished, another edition/voice may be
		// requested. Keep the EbookRequest subscription key for linked rows.
		q += ",epub=CASE WHEN epub LIKE 'direct/%' THEN NULL ELSE epub END"
	}
	if state == "cancelled" {
		q += ",digest=?,epub=NULL"
		args = append(args, fmt.Sprintf("cancelled/%d", a.ID))
	}
	// Two different BookOrbit identifiers can resolve to the very same EPUB.
	// Claim the account, voice and file together before allowing automatic work.
	if state == "waiting" {
		q += ",epub=?"
		args = append(args, revision+"/"+receipt)
	}
	args = append(args, c.dispatchScope(), a.ID, a.State)
	q += " WHERE scope=? AND id=? AND state=?"
	if a.Kind == "ebook" && (a.State == "waiting" || a.State == "acquiring") {
		// A refusal allows a new file or voice under the same request ID.
		// Bind late transfer errors and cancellations to the original attempt too.
		q += " AND receipt=? AND revision=?"
		args = append(args, a.Receipt, a.Revision)
	}
	if a.State == "uncertain" {
		// A stale poll must not acknowledge an earlier provider after
		// a preflight refusal switched the request to another destination.
		q += " AND receipt=?"
		args = append(args, a.Receipt)
		if strings.HasPrefix(a.Revision, "piper/") {
			q += " AND revision=?"
			args = append(args, a.Revision)
		}
	}
	exec := s.db.ExecContext
	if tx != nil {
		exec = tx.ExecContext
	}
	result, err := exec(ctx, q, args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return invalid
	}
	return nil
}

func acceptAudio(ctx context.Context, tx *sql.Tx, c Config, a Audio) (Audio, error) {
	// Keep a stable receipt across retries and API key rotations. A cancelled
	// subscription may be requested again under a fresh identifier.
	// SeerrNG persists BookOrbit IDs as signed 32-bit integers.
	identity, _ := json.Marshal([]string{a.Kind, a.Source, strings.ToLower(a.Title), strings.ToLower(a.Creator)})
	digest := fmt.Sprintf("%x", sha256.Sum256(identity))
	scope := c.dispatchScope()
	for range 3 {
		n, err := rand.Int(rand.Reader, big.NewInt(2147483647))
		if err != nil {
			return a, err
		}
		id := n.Int64() + 1
		_, err = tx.ExecContext(ctx, `INSERT INTO pse_request_audio(scope,id,digest,kind,title,creator,source,state,receipt,revision,created) VALUES(?,?,?,?,?,?,?,'review','','',?) ON CONFLICT DO NOTHING`, scope, id, digest, a.Kind, a.Title, a.Creator, a.Source, time.Now().Unix())
		if err != nil {
			return a, err
		}
		item, err := readAudio(tx.QueryRowContext(ctx, "SELECT "+audioColumns+" FROM pse_request_audio WHERE scope=? AND digest=?", scope, digest))
		if err != sql.ErrNoRows {
			return item, err
		}
	}
	return a, invalid
}

func (a Audio) book() map[string]any {
	status := "approved"
	switch a.State {
	case "review":
		status = "pending"
	case "uncertain":
		status = "needs_review"
	case "cancelled":
		status = "cancelled"
	case "waiting", "requested", "acquiring", "importing":
		status = "searching"
	}
	return map[string]any{"id": a.ID, "userId": 1, "mediaKind": a.Kind, "status": status, "matchedBookId": nil, "subscribers": []any{map[string]int{"userId": 1}}}
}

func (s *Service) audioDispatch(w http.ResponseWriter, r *http.Request, c Config, slots chan struct{}) {
	key := pseenv.Get("PSE_REQUESTS_AUDIO_KEY")
	path := strings.TrimPrefix(r.URL.Path, DispatchPath)
	music := strings.HasPrefix(path, "droppedneedle/api/v3/")
	header, want := "Authorization", "Bearer "+key
	if music {
		header, want = "X-Api-Key", key
	}
	if !c.AudioEnabled() || len(r.Header.Values(header)) != 1 || !same(r.Header.Get(header), want) || (!music && !strings.HasPrefix(path, "bookorbit/api/v1/")) {
		http.NotFound(w, r)
		return
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		reply(w, 429, nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if !s.dispatchAllowed(ctx, c, key) || Load() != c || key != pseenv.Get("PSE_REQUESTS_AUDIO_KEY") {
		http.NotFound(w, r)
		return
	}
	const books = "bookorbit/api/v1/book-requests/"
	switch r.Method + " " + path {
	case "GET droppedneedle/api/v3/version", "GET bookorbit/api/v1/app-info":
		reply(w, 200, map[string]string{"version": "Remix"})
		return
	case "GET droppedneedle/api/v3/library/stats":
		reply(w, 200, map[string]int{})
		return
	case "GET droppedneedle/api/v3/library/albums", "GET droppedneedle/api/v3/requests/history", "POST bookorbit/api/v1/books/query":
		reply(w, 200, map[string]any{"items": []any{}, "total": 0})
		return
	case "GET droppedneedle/api/v3/requests/active":
		list, err := s.AudioList(ctx, c, "review")
		if err != nil {
			reply(w, 500, nil)
			return
		}
		items := []any{}
		for _, a := range list {
			if a.Kind == "music" {
				items = append(items, map[string]any{"musicbrainz_id": strings.Split(a.Source, "/")[0], "album_title": a.Title, "artist_name": a.Creator, "status": "queued", "task_id": strconv.FormatInt(a.ID, 10)})
			}
		}
		reply(w, 200, map[string]any{"items": items})
		return
	case "GET bookorbit/api/v1/auth/me":
		reply(w, 200, map[string]any{"id": 1, "permissions": []string{"book_request_access"}})
		return
	case "POST " + books + "availability":
		reply(w, 200, []any{})
		return
	case "POST droppedneedle/api/v3/requests/albums", "POST bookorbit/api/v1/book-requests", "POST " + books + "pairs":
	default:
		if music && r.Method == "DELETE" && strings.HasPrefix(path, "droppedneedle/api/v3/requests/active/") {
			id := strings.TrimPrefix(path, "droppedneedle/api/v3/requests/active/")
			if !mbid.MatchString(id) {
				http.NotFound(w, r)
				return
			}
			list, err := s.AudioList(ctx, c, "review")
			if err != nil {
				reply(w, 500, nil)
				return
			}
			var match Audio
			for _, item := range list {
				if item.Kind == "music" && strings.HasPrefix(item.Source, id+"/") {
					if match.ID != 0 {
						reply(w, 409, nil)
						return
					}
					match = item
				}
			}
			if match.ID == 0 {
				http.NotFound(w, r)
				return
			}
			if s.MoveAudio(ctx, c, match, "cancelled", "", "") != nil {
				reply(w, 409, nil)
				return
			}
			reply(w, 200, map[string]bool{"ok": true})
			return
		}
		if !strings.HasPrefix(path, books) {
			http.NotFound(w, r)
			return
		}
		number, action, _ := strings.Cut(strings.TrimPrefix(path, books), "/")
		id, err := strconv.ParseInt(number, 10, 64)
		if err != nil || id < 1 {
			http.NotFound(w, r)
			return
		}
		a, err := s.AudioItem(ctx, c, id)
		if err != nil || a.Kind == "music" {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" && action == "" {
			reply(w, 200, a.book())
			return
		}
		if r.Method == "POST" && action == "cancel" || r.Method == "DELETE" && action == "subscription" {
			if a.State != "review" {
				reply(w, 409, nil)
				return
			}
			if s.MoveAudio(ctx, c, a, "cancelled", "", "") != nil {
				reply(w, 409, nil)
				return
			}
			reply(w, 200, map[string]bool{"ok": true})
			return
		}
		http.NotFound(w, r)
		return
	}
	var in struct {
		Album, Artist, Title, MediaKind, ProviderKey, ProviderID, ISBN13 string
		Authors                                                          []string
		MBID                                                             string `json:"musicbrainz_id"`
		Release                                                          string `json:"release_mbid"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&in) != nil {
		reply(w, 400, nil)
		return
	}
	a := Audio{Title: in.Title, Creator: strings.Join(in.Authors, ", "), Source: strings.Join([]string{in.ProviderKey, in.ProviderID, in.ISBN13}, "/")}
	kinds := []string{in.MediaKind}
	pair := path == books+"pairs"
	if music {
		in.MBID = strings.ToLower(in.MBID)
		in.Release = strings.ToLower(in.Release)
		if !mbid.MatchString(in.MBID) || in.Release != "" && !mbid.MatchString(in.Release) {
			reply(w, 400, nil)
			return
		}
		a = Audio{Title: in.Album, Creator: in.Artist, Source: in.MBID + "/" + in.Release}
		kinds = []string{"music"}
	} else if pair {
		kinds = []string{"ebook", "audiobook"}
	} else if in.MediaKind != "ebook" && in.MediaKind != "audiobook" {
		reply(w, 400, nil)
		return
	}
	a.Title = strings.Join(strings.Fields(a.Title), " ")
	a.Creator = strings.Join(strings.Fields(a.Creator), " ")
	if a.Title == "" || a.Creator == "" || len(a.Title) > 200 || len(a.Creator) > 200 || len(a.Source) > 300 || strings.ContainsRune(a.Source+a.Title+a.Creator, 0) {
		reply(w, 422, nil)
		return
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		reply(w, 500, nil)
		return
	}
	defer tx.Rollback()
	result := map[string]any{}
	for _, kind := range kinds {
		a.Kind = kind
		item, err := acceptAudio(ctx, tx, c, a)
		if err != nil {
			reply(w, 500, nil)
			return
		}
		if music {
			result = map[string]any{"success": true, "musicbrainz_id": in.MBID, "status": "queued", "task_id": strconv.FormatInt(item.ID, 10)}
		} else {
			entry := map[string]any{"request": item.book(), "subscribed": true}
			if pair {
				result[kind] = entry
			} else {
				result = entry
			}
		}
	}
	if err = tx.Commit(); err != nil {
		reply(w, 500, nil)
		return
	}
	reply(w, 200, result)
}
