package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"net/http"
	"reflect"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_requests", 1, `
CREATE TABLE pse_requests(scope TEXT NOT NULL,id INTEGER NOT NULL,owner INTEGER NOT NULL,title_key INTEGER NOT NULL,missing INTEGER DEFAULT 0,state TEXT NOT NULL,data TEXT NOT NULL,PRIMARY KEY(scope,id));
CREATE INDEX pse_requests_owner ON pse_requests(scope,owner,missing);
CREATE INDEX pse_requests_title ON pse_requests(scope,state,missing,title_key);
CREATE TABLE pse_request_events(scope TEXT,at INTEGER,id INTEGER,event TEXT);
`)
	store.RegisterMoveRowID("pse_request_events", "pse_requests", 1)
}

type Service struct {
	sourceSignature func() string
	verifyPlex      func(context.Context, string) bool
	plexLock        sync.Mutex
	plexDigest      [32]byte
	plexExpiry      time.Time
	plexAllowed     bool
	jfSeed          atomic.Value
	feedDone        chan struct{}
	feedOverflow    atomic.Int64
	feedError       atomic.Bool
	lookup          Lookup
	notify          func(context.Context, string, string) error
	create          sync.Mutex
	db              *sql.DB
	search          *seerrcatalog.Service
	http            *http.Client
	wake            chan struct{}
	watchWake       chan struct{}
	watchNext       Requester // owned by the single watchlist worker
	cancel          context.CancelFunc
	done            chan struct{}
	lock            sync.Mutex
	hook            atomic.Int64
	running         atomic.Bool
	last            atomic.Int64
	failed          atomic.Value
	retry           atomic.Int64
}

func Start(db *sql.DB, search *seerrcatalog.Service, h *http.Client, lookup Lookup, sourceSignature func() string, verifyPlex func(context.Context, string) bool, notify func(context.Context, string, string) error) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{sourceSignature: sourceSignature, verifyPlex: verifyPlex, feedDone: make(chan struct{}), lookup: lookup, notify: notify, db: db, search: search, http: h, wake: make(chan struct{}, 1), cancel: cancel, done: make(chan struct{})}
	s.watchWake = make(chan struct{}, 1)
	go s.runFeed(ctx)
	go func() {
		defer close(s.done)
		timer := time.NewTimer(0)
		defer timer.Stop()
		failures := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			case <-timer.C:
			}
			c := Load()
			delay := time.Duration(c.Minutes) * time.Minute
			if c.Enabled && time.Now().Unix() >= s.retry.Load() {
				s.running.Store(true)
				run, stop := context.WithTimeout(ctx, 10*time.Minute)
				err := s.sync(run, c)
				stop()
				s.running.Store(false)
				if err != nil {
					failures = min(6, failures+1)
					delay = min(6*time.Hour, delay<<failures)
					msg := "storage"
					if errors.Is(err, invalid) || errors.Is(err, unsafe) {
						msg = err.Error()
					}
					if f, ok := err.(Failure); ok {
						delay = max(delay, time.Duration(f.Retry)*time.Second)
						msg = f.Error()
					} else if msg == "storage" {
						msg = "sync"
					}
					s.failed.Store(msg)
					s.retry.Store(time.Now().Add(delay).Unix())
				} else {
					failures = 0
					s.failed.Store("")
					s.last.Store(time.Now().Unix())
				}
			}
			timer.Reset(max(delay, time.Until(time.Unix(s.retry.Load(), 0))))
		}
	}()
	return s
}
func (s *Service) Close() { s.cancel(); <-s.done; <-s.feedDone }
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Service) jobs(ctx context.Context, c Config, user int64) ([]Job, error) {
	return s.readJobs(ctx, c, user, false)
}
func (s *Service) readJobs(ctx context.Context, c Config, user int64, includeMissing bool) ([]Job, error) {
	q := "SELECT data FROM pse_requests WHERE scope=?"
	if !includeMissing {
		q += " AND missing=0"
	}
	args := []any{c.scope()}
	if user > 0 {
		q += " AND owner=?"
		args = append(args, user)
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []Job{}
	for rows.Next() {
		var j Job
		var data string
		if rows.Scan(&data) != nil || json.Unmarshal([]byte(data), &j) != nil {
			return nil, invalid
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func save(ctx context.Context, db executor, c Config, j Job) error {
	data, e := json.Marshal(j)
	if e != nil {
		return e
	}
	_, e = db.ExecContext(ctx, `INSERT INTO pse_requests(scope,id,owner,title_key,state,data) VALUES(?,?,?,?,?,?) ON CONFLICT(scope,id) DO UPDATE SET owner=excluded.owner,title_key=excluded.title_key,state=excluded.state,data=excluded.data,missing=0 WHERE pse_requests.data!=excluded.data OR pse_requests.missing!=0`, c.scope(), j.Request.ID, j.Request.RequestedBy.ID, j.key(), j.State, string(data))
	return e
}
func (r Request) sameIdentity(other Request) bool {
	return r.ID == other.ID && r.CreatedAt == other.CreatedAt && r.RequestedBy.ID == other.RequestedBy.ID &&
		r.Type == other.Type && r.Media.ID == other.Media.ID && r.Media.TMDBID == other.Media.TMDBID &&
		r.Is4k == other.Is4k && reflect.DeepEqual(r.selection(), other.selection())
}

func (s *Service) reconcile(ctx context.Context, c Config, list []Request) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, "SELECT id,data,missing FROM pse_requests WHERE scope=?", c.scope())
	if e != nil {
		return e
	}
	old := map[int]Job{}
	missing := map[int]int{}
	for rows.Next() {
		var id, m int
		var data string
		var j Job
		if rows.Scan(&id, &data, &m) != nil || json.Unmarshal([]byte(data), &j) != nil {
			rows.Close()
			return invalid
		}
		old[id] = j
		missing[id] = m
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	for _, r := range list {
		j := Job{Request: r, State: "search"}
		if c.Approved && !j.active(c) {
			continue
		}
		prev, ok := old[r.ID]
		delete(old, r.ID)
		if ok && reflect.DeepEqual(prev.Request, r) && missing[r.ID] == 0 && !(r.Status == 4 && prev.active(c) == (prev.State == "failed")) {
			continue
		}
		if ok && prev.Request.sameIdentity(r) && prev.active(c) && j.active(c) && prev.State != "failed" {
			j = prev
			j.Request = r
		}
		if !j.active(c) {
			j.State = map[int]string{1: "pending", 3: "declined", 4: "failed"}[r.Status]
		}
		if e = save(ctx, tx, c, j); e != nil {
			return e
		}
	}
	// Quarantine absent rows. Never erase a title, file or other association.
	if !c.Keep || c.Approved {
		for id := range old {
			if missing[id] == 0 {
				if _, e = tx.ExecContext(ctx, "UPDATE pse_requests SET missing=1 WHERE scope=? AND id=?", c.scope(), id); e != nil {
					return e
				}
			}
		}
	} else {
		// Retain history without offering actions on vanished pending requests.
		for id, j := range old {
			if missing[id] == 0 && j.Request.Status == 1 {
				j.State = "removed"
				j.Request.Status = 0
				if err := save(ctx, tx, c, j); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}
func (s *Service) sync(ctx context.Context, c Config) error {
	b := cycle{Client: Client{Config: c, HTTP: s.http}, search: s.search, remaining: c.Batch, cache: map[string]Evidence{}}
	list, e := b.list(ctx)
	if e != nil {
		return e
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	if Load() != c {
		return invalid
	}
	if e = s.reconcile(ctx, c, list); e != nil {
		return e
	}
	jobs, e := s.jobs(ctx, c, 0)
	if e != nil {
		return e
	}
	b.index, e = s.observations(ctx, jobs, c)
	if e != nil {
		return e
	}
	sort.SliceStable(jobs, func(a, b int) bool { return jobs[a].Next < jobs[b].Next })
	now := time.Now().Unix()
	for _, j := range jobs {
		if !j.active(c) || j.Manual || j.Migrated || j.Problem != "" {
			continue
		}
		for k, ev := range j.Checks {
			if !ev.Indexed && ev.Language == "VF" && ev.Checked > 0 && len(b.cache) < 10000 {
				b.cache[fmt.Sprintf("%d/%s/%t", j.key(), k, j.Request.Is4k)] = ev
			}
		}
	}
	budget := c.Batch * 3
	alerts := 5
	for _, j := range jobs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if Load() != c {
			return invalid
		}
		was, priorState, priorProblem := j.Indexed, j.State, j.Problem
		hit := b.applyIndex(&j, now)
		if !hit && was {
			j.State = "search"
			j.Indexed = false
			j.Next = 1
			j.Ready = 0
			j.Original = 0
			j.Checks = nil
			j.Problem = ""
		}
		expired := b.updateEpisodeProofs(&j, now)
		if expired || hit != was || j.State != priorState || priorProblem != j.Problem {
			if e = save(ctx, s.db, c, j); e != nil {
				return e
			}
		}
		if budget <= 0 {
			continue
		}
		due := j.Title == "" || j.active(c) && !j.Manual && !j.Migrated && (j.Next > 0 && j.Next <= now || j.State == "search" && j.Last == 0)
		if j.Next > now && j.Problem != "" {
			continue
		}
		changed := false
		if !hit && due && (j.Next <= now || j.Title == "") {
			if b.remaining == 0 {
				continue
			}
			budget--
			j.Problem = ""
			prior := j
			if err := b.check(ctx, &j, now); err != nil {
				if f, ok := err.(Failure); ok && f.Code == 429 {
					return err
				}
				j.Total = prior.Total
				j.Ready = prior.Ready
				j.Original = prior.Original
				if errors.Is(err, core.ErrBudgetExhausted) {
					j.Problem = "budget / playback"
					j.Next = now + int64(c.Minutes)*60
					if e = save(ctx, s.db, c, j); e != nil {
						return e
					}
					continue
				}
				j.Problem = "metadata / sources"
				j.Next = now + 3600
			}
			changed = true
		}
		if c.Publish && !seerrcatalog.Load().Enabled && j.active(c) && !j.Migrated && j.Problem == "" && j.Request.remoteStatus() != 5 && j.Request.Status != 5 {
			status := ""
			if j.State == "VF" || j.State == "indexed" || j.State == "VOSTFR" && c.VOST {
				status = "available"
			} else if j.State == "partial" && j.Request.remoteStatus() != 4 && (j.Ready > j.Original || c.VOST) {
				status = "partial"
			}
			if status != "" {
				budget--
				if err := b.publish(ctx, &j, status); err != nil {
					if f, ok := err.(Failure); ok && f.Code == 429 {
						return err
					}
					j.Problem = "status"
					j.Next = now + 3600
				}
				changed = true
			}
		}
		if j.Problem == "" && c.Notify && s.notify != nil && alerts > 0 && (j.State == "VF" || j.State == "VOSTFR" || j.State == "indexed") && !j.Migrated && j.Notified != j.State {
			alerts--
			if s.notify(ctx, fmt.Sprintf("request/%s/%d/%s", c.scope(), j.Request.ID, j.State), fmt.Sprintf("#%d · %s", j.Request.ID, j.State)) == nil {
				j.Notified = j.State
				changed = true
			}
		}
		if changed {
			if e = save(ctx, s.db, c, j); e != nil {
				return e
			}
		}
	}
	if s.search.Changed != nil {
		s.search.Changed()
	}
	return nil
}
func (c Client) publish(ctx context.Context, j *Job, status string) error {
	r := j.Request
	path := fmt.Sprintf("request/%d", r.ID)
	var current Request
	if e := c.call(ctx, path, nil, &current); e != nil {
		return e
	}
	if !reflect.DeepEqual(current, r) || Load() != c.Config || seerrcatalog.Load().Enabled {
		return invalid
	}
	seasons := []map[string]int{}
	if status == "available" {
		for _, sn := range j.seasons() {
			seasons = append(seasons, map[string]int{"seasonNumber": sn})
		}
	}
	var response struct{ ID int64 }
	if e := c.call(ctx, fmt.Sprintf("media/%d/%s", r.Media.ID, status), map[string]any{"is4k": r.Is4k, "seasons": seasons}, &response); e != nil {
		return e
	}
	var after Request
	if e := c.call(ctx, path, nil, &after); e != nil {
		return e
	}
	if response.ID != r.Media.ID || !r.sameIdentity(after) || status == "available" && (after.remoteStatus() != 5 || after.Status != 5) || status == "partial" && after.remoteStatus() != 4 {
		return invalid
	}
	j.Request = after
	return nil
}

// VisibleSQL only extends the main library with verified primary-language
// evidence after opt-in. It never grants access to a stream.
func VisibleSQL(key string, fallback bool) (string, []any) {
	c := Load()
	if !c.Enabled {
		return "", nil
	}
	states := "('VF')"
	if fallback {
		states = "('VF','VOSTFR','indexed','partial')"
	}
	return " OR " + key + " IN (SELECT title_key FROM pse_requests WHERE scope=? AND missing=0 AND state IN " + states + ")", []any{c.scope()}
}

// Keys feeds the shared library independently of remote write permission.
func Keys(ctx context.Context, db *sql.DB) (vf, sub []core.RatingKey, err error) {
	c := Load()
	if !c.Enabled {
		return
	}
	rows, err := db.QueryContext(ctx, "SELECT title_key,MAX(CASE WHEN state='VOSTFR' THEN 0 ELSE 1 END) FROM pse_requests WHERE scope=? AND missing=0 AND state IN ('VF','VOSTFR','indexed','partial') GROUP BY title_key ORDER BY MAX(id) DESC", c.scope())
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key core.RatingKey
		var french bool
		if err = rows.Scan(&key, &french); err != nil {
			return nil, nil, err
		}
		if french {
			vf = append(vf, key)
		} else {
			sub = append(sub, key)
		}
	}
	return vf, sub, rows.Err()
}
