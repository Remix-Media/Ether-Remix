package requests

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_requests", 10, `
CREATE TABLE pse_seerr_watchlists (
 scope TEXT NOT NULL, owner INTEGER NOT NULL, last_sync INTEGER NOT NULL DEFAULT 0,
 problem TEXT NOT NULL DEFAULT '', hidden INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(scope,owner)
);
CREATE TABLE pse_seerr_watchlist_items (
 scope TEXT NOT NULL, owner INTEGER NOT NULL, title_key INTEGER NOT NULL, position INTEGER NOT NULL,
 PRIMARY KEY(scope,owner,position)
);`)
	store.Register("pse_requests", 11, `ALTER TABLE pse_seerr_watchlists ADD COLUMN revision TEXT NOT NULL DEFAULT '';`)
}

// Bind cached titles to the credential as well as the endpoint. A library
// stores only the public server fingerprint, never the API key or this scope.
func (c Config) watchlistScope() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.Base+"\x00"+c.Key)))
}

func (r Requester) matchesWatchlist(c Config) bool {
	return c.Enabled && c.Base != "" && c.Key != "" && r.ID > 0 && r.ID <= 1_000_000_000 && r.Server == c.dispatchScope()
}

func (r Requester) WatchlistConfigured() bool { return r.matchesWatchlist(Load()) }

type WatchlistStatus struct {
	LastSync int64  `json:"lastSync"`
	Error    string `json:"error,omitempty"`
}

func (r Requester) WatchlistStatus(ctx context.Context, db *sql.DB) WatchlistStatus {
	c := Load()
	var v WatchlistStatus
	if !r.matchesWatchlist(c) {
		return WatchlistStatus{Error: "configuration"}
	}
	err := db.QueryRowContext(ctx, "SELECT last_sync,problem FROM pse_seerr_watchlists WHERE scope=? AND owner=?", c.watchlistScope(), r.ID).Scan(&v.LastSync, &v.Error)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		v.Error = "storage"
	}
	return v
}

// WatchlistKeys never contacts SeerrNG on a viewer request. Keep unknown TMDB
// IDs in the mirror so that they can appear when local metadata arrives.
func (r Requester) WatchlistKeys(ctx context.Context, db *sql.DB, typ string) ([]core.RatingKey, error) {
	c := Load()
	if !r.matchesWatchlist(c) {
		return nil, nil
	}
	q := `SELECT w.title_key FROM pse_seerr_watchlist_items w JOIN catalog_titles t ON t.key=w.title_key
 JOIN pse_seerr_watchlists s ON s.scope=w.scope AND s.owner=w.owner
 WHERE w.scope=? AND w.owner=? AND s.hidden=0 AND t.type IN ('movie','show')`
	args := []any{c.watchlistScope(), r.ID}
	if typ != "mixed" {
		q += " AND t.type=?"
		args = append(args, typ)
	}
	rows, err := db.QueryContext(ctx, q+" ORDER BY w.position", args...)
	if err != nil {
		return nil, err
	}
	keys, err := watchlistRows(rows)
	if err != nil {
		return nil, err
	}
	if c != Load() {
		return nil, invalid
	}
	return keys, nil
}

func watchlistRows(rows *sql.Rows) ([]core.RatingKey, error) {
	defer rows.Close()
	var keys []core.RatingKey
	for rows.Next() {
		var k core.RatingKey
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

func (s *Service) readWatchlist(ctx context.Context, c Config, r Requester) ([]core.RatingKey, error) {
	if !r.matchesWatchlist(c) || s.http == nil {
		return nil, invalid
	}
	client := Client{Config: c, HTTP: s.http}
	// Disabled accounts must stop granting access even when an admin key
	// can still read their saved titles.
	var user Account
	if err := client.call(ctx, fmt.Sprintf("user/%d", r.ID), nil, &user); err != nil {
		return nil, err
	}
	if user.ID != r.ID || user.Disabled {
		return nil, Failure{Code: http.StatusForbidden}
	}
	return client.Watchlist(ctx, int(r.ID))
}

// PreviewWatchlist also works before the first library has been saved.
// Apply the same catalogue intersection without changing the saved snapshot.
func (s *Service) PreviewWatchlist(ctx context.Context, r Requester, typ string) ([]core.RatingKey, error) {
	c := Load()
	keys, err := s.readWatchlist(ctx, c, r)
	if err != nil {
		return nil, err
	}
	var known []core.RatingKey
	for batch := range store.Chunks(keys, 200) {
		args := make([]any, 0, len(batch)+1)
		for _, k := range batch {
			args = append(args, int64(k))
		}
		q := "SELECT key FROM catalog_titles WHERE type IN ('movie','show') AND key IN (" + store.Placeholders(len(batch)) + ")"
		if typ != "mixed" {
			q += " AND type=?"
			args = append(args, typ)
		}
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		found, err := watchlistRows(rows)
		if err != nil {
			return nil, err
		}
		known = append(known, found...)
	}
	if c != Load() {
		return nil, invalid
	}
	return known, nil
}

func watchlistLockKey(scope string, owner int64) string {
	return fmt.Sprintf("seerr/watchlist/%s/%d", scope, owner)
}

// Snapshot the revision before contacting SeerrNG. A random revision also
// distinguishes a re-created mirror from a previously pruned one.
func (s *Service) watchlistRevision(ctx context.Context, c Config, r Requester) (string, error) {
	var revision string
	err := s.db.QueryRowContext(ctx, "SELECT revision FROM pse_seerr_watchlists WHERE scope=? AND owner=?", c.watchlistScope(), r.ID).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return revision, err
}

// Save one account atomically, including a confirmed empty list. A temporary
// failure does not replace a complete snapshot. If access may have changed,
// hide the snapshot until a subsequent complete read succeeds.
func (s *Service) saveWatchlist(ctx context.Context, c Config, r Requester, seen string, keys []core.RatingKey, readErr error) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	scope := c.watchlistScope()
	// Serialize the local revision check and write, including the first
	// insert. The HTTP request runs outside the transaction.
	if err := store.LockKey(ctx, store.DialectOf(s.db), tx, watchlistLockKey(scope, r.ID)); err != nil {
		return false, err
	}
	var hidden int
	var current string
	err = tx.QueryRowContext(ctx, "SELECT hidden,revision FROM pse_seerr_watchlists WHERE scope=? AND owner=?", scope, r.ID).Scan(&hidden, &current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	changed := false
	if readErr != nil {
		problem := "sync"
		deny := false
		var f Failure
		if errors.As(readErr, &f) {
			problem = f.Error()
			switch f.Code {
			case 401, 403, 404, 410:
				deny = true
			}
		} else if errors.Is(readErr, errWatchlistIncomplete) {
			deny = true
			problem = "incomplete"
		}
		// Even a repeated denial invalidates every read already in flight.
		if deny {
			changed = hidden == 0
			hidden, current = 1, rand.Text()
		} else if seen != current {
			return false, nil
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO pse_seerr_watchlists(scope,owner,problem,hidden,revision) VALUES(?,?,?,?,?)
 ON CONFLICT(scope,owner) DO UPDATE SET problem=excluded.problem,hidden=excluded.hidden,revision=excluded.revision`, scope, r.ID, problem, hidden, current)
	} else {
		if seen != current {
			return false, nil
		}
		rows, e := tx.QueryContext(ctx, "SELECT title_key FROM pse_seerr_watchlist_items WHERE scope=? AND owner=? ORDER BY position", scope, r.ID)
		if e != nil {
			return false, e
		}
		old, e := watchlistRows(rows)
		if e != nil {
			return false, e
		}
		same := slices.Equal(keys, old)
		changed = hidden != 0 || !same
		if !same {
			if _, err = tx.ExecContext(ctx, "DELETE FROM pse_seerr_watchlist_items WHERE scope=? AND owner=?", scope, r.ID); err != nil {
				return false, err
			}
			pos := 0
			for batch := range store.Chunks(keys, 200) {
				args := make([]any, 0, len(batch)*4)
				for _, k := range batch {
					args = append(args, scope, r.ID, int64(k), pos)
					pos++
				}
				_, err = tx.ExecContext(ctx, "INSERT INTO pse_seerr_watchlist_items(scope,owner,title_key,position) VALUES "+strings.TrimSuffix(strings.Repeat("(?,?,?,?),", len(batch)), ","), args...)
				if err != nil {
					return false, err
				}
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO pse_seerr_watchlists(scope,owner,last_sync,revision) VALUES(?,?,?,?)
 ON CONFLICT(scope,owner) DO UPDATE SET last_sync=excluded.last_sync,problem='',hidden=0,revision=excluded.revision`, scope, r.ID, time.Now().Unix(), rand.Text())
	}
	if err != nil {
		return false, err
	}
	if c != Load() {
		return false, invalid
	}
	return changed, tx.Commit()
}
