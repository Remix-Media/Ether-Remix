// Package audiobook owns per-viewer audiobook playback state, independently of
// source plugins and external clients. It has no background workers.
package audiobook

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.RegisterViewerTable("audiobook", "audiobook_state", "user_id", store.ViewerMergeMove, "book")
	store.Register("audiobook", 1, `CREATE TABLE audiobook_state(user_id INTEGER NOT NULL, book TEXT NOT NULL, revision INTEGER NOT NULL, state TEXT NOT NULL, updated INTEGER NOT NULL, PRIMARY KEY(user_id,book));`)
}

var ErrConflict = errors.New("audiobook state changed on another device")
var ErrInvalid = errors.New("invalid audiobook state")

type Bookmark struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Part     int     `json:"part"`
	Position float64 `json:"position"`
}
type State struct {
	Revision       int64      `json:"revision"`
	Part           int        `json:"part"`
	Position       float64    `json:"position"`
	GlobalPosition float64    `json:"globalPosition"`
	Speed          float64    `json:"speed"`
	Updated        int64      `json:"updated"`
	Bookmarks      []Bookmark `json:"bookmarks"`
}
type Store struct{ DB *sql.DB }

func (s Store) Get(ctx context.Context, user int64, book string) (State, error) {
	result := State{Speed: 1, Bookmarks: []Bookmark{}}
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT state FROM audiobook_state WHERE user_id=? AND book=?`, user, book).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	err = json.Unmarshal([]byte(raw), &result)
	return result, err
}
func validNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= 31536000
}
func (s Store) Save(ctx context.Context, user int64, book string, next State) (State, error) {
	if user <= 0 || len(book) == 0 || len(book) > 512 || next.Part < 0 || next.Part > 499 || !validNumber(next.Position) || !validNumber(next.GlobalPosition) || next.Speed < 0.5 || next.Speed > 3 || math.IsNaN(next.Speed) || len(next.Bookmarks) > 200 {
		return next, ErrInvalid
	}
	seen := map[string]bool{}
	for _, b := range next.Bookmarks {
		if b.ID == "" || len(b.ID) > 80 || len(b.Name) > 200 || b.Part < 0 || b.Part > 499 || !validNumber(b.Position) || seen[b.ID] {
			return next, ErrInvalid
		}
		seen[b.ID] = true
	}
	previous := next.Revision
	next.Revision++
	next.Updated = time.Now().UnixMilli()
	raw, err := json.Marshal(next)
	if err != nil {
		return next, err
	}
	var res sql.Result
	if previous == 0 {
		res, err = s.DB.ExecContext(ctx, `INSERT INTO audiobook_state(user_id,book,revision,state,updated) VALUES(?,?,?,?,?) ON CONFLICT(user_id,book) DO NOTHING`, user, book, next.Revision, string(raw), next.Updated)
	} else {
		res, err = s.DB.ExecContext(ctx, `UPDATE audiobook_state SET revision=?,state=?,updated=? WHERE user_id=? AND book=? AND revision=?`, next.Revision, string(raw), next.Updated, user, book, previous)
	}
	if err != nil {
		return next, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return next, err
	}
	if n != 1 {
		return next, ErrConflict
	}
	return next, nil
}

// GlobalPosition is exact only when preceding part durations are known. Callers
// retain part+offset as the authoritative resume location regardless.
func GlobalPosition(durations []float64, part int, position float64) (float64, bool) {
	if part < 0 || part >= len(durations) || !validNumber(position) {
		return 0, false
	}
	total := position
	for _, d := range durations[:part] {
		if d <= 0 || !validNumber(d) {
			return 0, false
		}
		total += d
	}
	return total, true
}

func (s Store) Recent(ctx context.Context, user int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT book FROM audiobook_state WHERE user_id=? ORDER BY updated DESC LIMIT 12`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var ref string
		if err = rows.Scan(&ref); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}
