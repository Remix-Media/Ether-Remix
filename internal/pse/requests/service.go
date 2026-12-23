package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
}

type Service struct {
	create  sync.Mutex
	db      *sql.DB
	search  *seerrcatalog.Service
	http    *http.Client
	wake    chan struct{}
	cancel  context.CancelFunc
	done    chan struct{}
	lock    sync.Mutex
	hook    atomic.Int64
	running atomic.Bool
	last    atomic.Int64
	failed  atomic.Value
	retry   atomic.Int64
}

func Start(db *sql.DB, search *seerrcatalog.Service, h *http.Client) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{db: db, search: search, http: h, wake: make(chan struct{}, 1), cancel: cancel, done: make(chan struct{})}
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
func (s *Service) Close() { s.cancel(); <-s.done }
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Service) jobs(ctx context.Context, c Config, user int64) ([]Job, error) {
	q := "SELECT data FROM pse_requests WHERE scope=? AND missing=0"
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
	_, e = db.ExecContext(ctx, `INSERT INTO pse_requests(scope,id,owner,title_key,state,data) VALUES(?,?,?,?,?,?) ON CONFLICT(scope,id) DO UPDATE SET owner=excluded.owner,title_key=excluded.title_key,state=excluded.state,data=excluded.data,missing=0 WHERE data!=excluded.data OR missing!=0`, c.scope(), j.Request.ID, j.Request.RequestedBy.ID, j.key(), j.State, string(data))
	return e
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
		if ok && prev.Request.Media.ID == r.Media.ID && prev.Request.Media.TMDBID == r.Media.TMDBID && prev.Request.Type == r.Type && prev.Request.Is4k == r.Is4k && prev.Request.RequestedBy.ID == r.RequestedBy.ID && reflect.DeepEqual(prev.seasons(), j.seasons()) && prev.active(c) && j.active(c) && prev.State != "failed" {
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
	if !c.Keep {
		for id := range old {
			if missing[id] == 0 {
				if _, e = tx.ExecContext(ctx, "UPDATE pse_requests SET missing=1 WHERE scope=? AND id=?", c.scope(), id); e != nil {
					return e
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
	sort.SliceStable(jobs, func(a, b int) bool { return jobs[a].Next < jobs[b].Next })
	now := time.Now().Unix()
	budget := c.Batch * 3
	for _, j := range jobs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if Load() != c {
			return invalid
		}
		if budget <= 0 {
			break
		}
		due := j.Title == "" || j.active(c) && !j.Manual && !j.Migrated && (j.Next > 0 && j.Next <= now || j.State == "search" && j.Last == 0)
		if j.Next > now && j.Problem != "" {
			continue
		}
		changed := false
		if due && b.remaining > 0 {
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
				j.Problem = "metadata / sources"
				j.Next = now + 3600
			}
			changed = true
		}
		if c.Publish && !seerrcatalog.Load().Enabled && j.active(c) && !j.Migrated && j.Problem == "" && j.Request.remoteStatus() != 5 && j.Request.Status != 5 {
			status := ""
			if j.State == "VF" || j.State == "VOSTFR" && c.VOST {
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
	if response.ID != r.Media.ID || after.ID != r.ID || after.Media.ID != r.Media.ID || after.Is4k != r.Is4k || after.RequestedBy.ID != r.RequestedBy.ID || status == "available" && (after.remoteStatus() != 5 || after.Status != 5) || status == "partial" && after.remoteStatus() != 4 {
		return invalid
	}
	j.Request = after
	return nil
}

// VisibleSQL only extends the main library with verified primary-language
// evidence after opt-in. It never grants access to a stream.
func VisibleSQL(key string) (string, []any) {
	c := Load()
	if !c.Enabled || !c.Publish || seerrcatalog.Load().Enabled {
		return "", nil
	}
	return " OR " + key + " IN (SELECT title_key FROM pse_requests WHERE scope=? AND missing=0 AND state='VF')", []any{c.scope()}
}
