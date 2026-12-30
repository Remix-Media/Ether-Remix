package requests

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/store"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func (s *Service) Webhook(w http.ResponseWriter, r *http.Request) {
	c := Load()
	if r.Method != "POST" || !c.Enabled || len(c.Hook) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+c.Hook)) != 1 {
		http.NotFound(w, r)
		return
	}
	// Untrusted body is deliberately ignored. Only a fresh API read can change state.
	last := s.hook.Load()
	now := time.Now().Unix()
	if now-last >= 30 && s.hook.CompareAndSwap(last, now) {
		s.Wake()
	}
	w.WriteHeader(202)
}

// Numeric IDs can be reused across servers. Bind a displayed action to the
// connector, mapped account and request identity without exposing credentials.
func (c Config) target(viewer int64, link Link, r Request) string {
	data, _ := json.Marshal([]any{c.scope(), c.NG, viewer, link, r.ID, r.RequestedBy.ID, r.CreatedAt, r.Type, r.Media.ID, r.Media.TMDBID, r.Is4k, r.selection()})
	return signedToken(c.Key, "request/"+string(data))
}

type command struct {
	Target string
	Action string
	ID     int
}

func (s *Service) Admin(w http.ResponseWriter, r *http.Request) {
	c := Load()
	ctx := r.Context()
	if r.Method == "GET" && r.URL.Query().Has("requesters") {
		if !c.Enabled {
			reply(w, 409, nil)
			return
		}
		users, err := (Client{Config: c, HTTP: s.http}).requesters(ctx)
		if err != nil || c != Load() {
			reply(w, 502, nil)
			return
		}
		reply(w, 200, users)
		return
	}
	if r.Method == "GET" && r.URL.Query().Has("capabilities") {
		reply(w, 200, map[string]bool{"enabled": c.Enabled || c.Create})
		return
	}
	if r.Method == "GET" {
		jobs, e := s.jobs(ctx, c, 0)
		if e != nil {
			reply(w, 500, nil)
			return
		}
		type entry struct {
			Job
			Target   string
			Editable bool
		}
		entries := make([]entry, 0, len(jobs))
		for _, j := range jobs {
			entries = append(entries, entry{j, c.target(0, Link{}, j.Request), c.Enabled && j.active(c) && !j.Migrated})
		}
		reply(w, 200, map[string]any{"audio": c.AudioEnabled(), "feed": s.scanReport(ctx), "jobs": entries, "running": s.running.Load(), "last": s.last.Load(), "error": s.failed.Load(), "blocked": seerrcatalog.Load().Enabled})
		return
	}
	var cmd command
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&cmd) != nil {
		reply(w, 400, nil)
		return
	}
	switch cmd.Action {
	case "test", "sync", "accept", "undo", "retry", "preview", "import", "rollback":
	default:
		reply(w, 400, nil)
		return
	}
	if cmd.Action == "test" {
		i, e := (Client{Config: c, HTTP: s.http}).probe(ctx)
		if e != nil {
			reply(w, 502, nil)
			return
		}
		reply(w, 200, i)
		return
	}
	if !c.Enabled {
		reply(w, 409, nil)
		return
	}
	if cmd.Action == "sync" {
		s.WakeWatchlists()
		s.Wake()
		reply(w, 202, true)
		return
	}
	if !s.lock.TryLock() {
		reply(w, 409, nil)
		return
	}
	defer s.lock.Unlock()
	if Load() != c {
		reply(w, 409, nil)
		return
	}
	jobs, e := s.readJobs(ctx, c, 0, cmd.Action == "rollback")
	if e != nil {
		reply(w, 500, nil)
		return
	}
	if cmd.Action == "accept" || cmd.Action == "undo" || cmd.Action == "retry" {
		i := slices.IndexFunc(jobs, func(j Job) bool { return j.Request.ID == cmd.ID })
		if i < 0 || jobs[i].Migrated || !jobs[i].active(c) || !same(cmd.Target, c.target(0, Link{}, jobs[i].Request)) {
			reply(w, 409, nil)
			return
		}
		jobs = jobs[i : i+1]
	}
	report := map[int]string{}
	identities := map[int]string{}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		reply(w, 500, nil)
		return
	}
	defer tx.Rollback()
	var legacy map[core.RatingKey]string
	migration := cmd.Action == "preview" || cmd.Action == "import"
	source := seerrcatalog.Load()
	if migration {
		// SQLite keeps the read snapshot until commit. On PostgreSQL prevent
		// concurrent feed replacement between reading and copying confirmations.
		if cmd.Action == "import" && store.DialectOf(s.db) == store.Postgres {
			if _, err := tx.ExecContext(ctx, "LOCK TABLE pse_seerrcatalog IN SHARE MODE"); err != nil {
				reply(w, 500, nil)
				return
			}
		}
		legacy, e = source.ConfirmedLanguages(ctx, tx)
		if e != nil {
			reply(w, 500, nil)
			return
		}
	}
	for _, j := range jobs {
		if !j.active(c) && !(cmd.Action == "rollback" && j.Migrated) {
			continue
		}
		lang := legacy[j.key()]
		switch cmd.Action {
		case "preview", "import":
			if lang == "" {
				continue
			}
			identities[j.Request.ID] = c.target(0, Link{}, j.Request)
			if j.Request.Type != "movie" || j.Request.Is4k || j.Manual || j.Migrated || j.Ready > 0 || lang == "conflict" {
				report[j.Request.ID] = "review"
				continue
			}
			report[j.Request.ID] = lang
			if cmd.Action == "preview" {
				continue
			}
			j.Migrated = true
			j.State = lang
			j.Problem = ""
			j.Next = 0
		case "rollback":
			if !j.Migrated {
				continue
			}
			j.Migrated = false
			j.State = "search"
			j.Next = 1
		case "accept", "retry", "undo":
			if cmd.Action == "accept" {
				if j.Request.Type != "movie" || j.State == "future" || j.Title == "" {
					reply(w, 400, nil)
					return
				}
				j.Indexed = false
				j.Manual = true
				j.State = "VF"
				j.Problem = ""
				j.Next = 0
			} else {
				j.Indexed = false
				j.Manual = false
				j.State = "search"
				j.Next = 1
				j.Checks = nil
				j.Ready = 0
				j.Total = 0
				j.Original = 0
				j.Problem = ""
			}
		default:
			reply(w, 400, nil)
			return
		}
		// An operator action edits classification only. Preserve quarantine
		// when rolling back a confirmation on a temporarily absent request.
		data, err := json.Marshal(j)
		if err != nil {
			reply(w, 500, nil)
			return
		}
		if _, e = tx.ExecContext(ctx, "UPDATE pse_requests SET state=?,data=? WHERE scope=? AND id=?", j.State, string(data), c.scope(), j.Request.ID); e != nil {
			reply(w, 500, nil)
			return
		}
	}
	if migration {
		if source != seerrcatalog.Load() {
			reply(w, 409, nil)
			return
		}
		// Both commands use the same deterministic plan. Reject every staged
		// change if even one reviewed identity or classification has changed.
		plan, err := json.Marshal([]any{c.scope(), source.URL, source.Token, identities, report})
		if err != nil {
			reply(w, 500, nil)
			return
		}
		token := signedToken(c.Key, "migration/"+string(plan))
		if cmd.Action == "preview" {
			reply(w, 200, map[string]any{"snapshot": token, "report": report})
			return
		}
		if !same(cmd.Target, token) {
			reply(w, 409, nil)
			return
		}
	}

	if _, e = tx.ExecContext(ctx, "INSERT INTO pse_request_events(scope,at,id,event) VALUES(?,?,?,?)", c.scope(), time.Now().Unix(), cmd.ID, cmd.Action); e != nil || Load() != c || migration && source != seerrcatalog.Load() || tx.Commit() != nil {
		reply(w, 500, nil)
		return
	}
	s.Wake()
	reply(w, 200, report)
}

type Card struct {
	Target                           string
	Remote                           int
	ID                               int
	Type, Title, Poster, State, Date string
	TMDB                             int64
	Four                             bool
	Seasons                          []int
	Episodes                         map[int][]int
	Ready, Total                     int
	Last, Next                       int64
}
type Create struct {
	Cancel  int    `json:"cancel,omitempty"`
	Query   string `json:"query,omitempty"`
	Type    string `json:"mediaType"`
	TMDB    int64  `json:"mediaId"`
	Four    bool   `json:"is4k"`
	Seasons []int  `json:"seasons,omitempty"`
}

func (s *Service) Viewer(w http.ResponseWriter, r *http.Request, id int64) {
	c := Load()
	l, ok := c.link(id)
	if (!c.Enabled && !c.Create) || !ok {
		reply(w, 404, nil)
		return
	}
	ctx := r.Context()
	if r.Method == "GET" {
		var jobs []Job
		var e error
		if c.Enabled {
			jobs, e = s.jobs(ctx, c, l.Remote)
		}
		if e != nil {
			reply(w, 500, nil)
			return
		}
		cards := []Card{}
		for _, j := range jobs {
			v := j.Request
			cards = append(cards, Card{c.target(id, l, v), v.Status, v.ID, v.Type, j.Title, j.Poster, j.State, v.CreatedAt, v.Media.TMDBID, v.Is4k, j.seasons(), v.selection(), j.Ready, j.Total, j.Last, j.Next})
		}
		var perms int64
		if c.Create {
			_, a, err := s.actor(ctx, c, l)
			if err == nil {
				perms = a.Permissions
			}
		}
		reply(w, 200, map[string]any{"target": c.target(id, l, Request{}), "cards": cards, "create": perms&(2|32|262144|524288|1024|2048|4096) != 0, "permissions": perms, "cancel": perms != 0 && perms&(2|16) == 0 && l.Key == "" && !c.NG})
		return
	}
	var in struct {
		Create
		Target string
	}
	if !c.Create || r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		reply(w, 400, nil)
		return
	}
	if in.Cancel == 0 && !same(in.Target, c.target(id, l, Request{})) {
		reply(w, 409, nil)
		return
	}
	if in.Cancel < 0 {
		reply(w, 400, nil)
		return
	}
	if in.Cancel > 0 || in.Query != "" {
		client, actor, e := s.actor(ctx, c, l)
		if e != nil {
			reply(w, 403, nil)
			return
		}
		if in.Cancel > 0 {
			if actor.Permissions&(2|16) != 0 || l.Key != "" || c.NG {
				reply(w, 403, nil)
				return
			}
			path := fmt.Sprintf("request/%d", in.Cancel)
			var pending Request
			if client.call(ctx, path, nil, &pending) != nil || pending.ID != in.Cancel || pending.RequestedBy.ID != l.Remote || pending.Status != 1 || !same(in.Target, c.target(id, l, pending)) || Load() != c {
				reply(w, 409, nil)
				return
			}
			if err := client.call(ctx, path, cancelPending{}, nil); err != nil {
				if rejected(err) {
					reply(w, 409, nil)
					return
				}
				s.uncertain(w, c)
				return
			}
			s.Wake()
			reply(w, 200, true)
			return
		}
		if len(strings.TrimSpace(in.Query)) < 2 || len(in.Query) > 150 {
			reply(w, 400, nil)
			return
		}
		var page struct {
			Results []struct {
				ID                                                            int64
				Name, Title, MediaType, PosterPath, ReleaseDate, FirstAirDate string
				Adult                                                         bool
			}
		}
		if client.call(ctx, "search?query="+url.QueryEscape(in.Query), nil, &page) != nil {
			reply(w, 403, nil)
			return
		}
		cards := []Card{}
		for _, v := range page.Results {
			if v.Adult || v.ID < 1 || v.MediaType != "movie" && v.MediaType != "tv" {
				continue
			}
			if v.MediaType == "tv" {
				v.Title = v.Name
				v.ReleaseDate = v.FirstAirDate
			}
			if !poster.MatchString(v.PosterPath) {
				v.PosterPath = ""
			}
			cards = append(cards, Card{TMDB: v.ID, Title: v.Title, Type: v.MediaType, Poster: v.PosterPath, Date: v.ReleaseDate})
			if len(cards) == 20 {
				break
			}
		}
		reply(w, 200, map[string]any{"cards": cards})
		return
	}
	if in.TMDB < 1 || in.TMDB >= 1000000000 || len(in.Seasons) > 100 || !(in.Type == "movie" && len(in.Seasons) == 0 || in.Type == "tv" && len(in.Seasons) > 0) {
		reply(w, 400, nil)
		return
	}
	slices.Sort(in.Seasons)
	in.Seasons = slices.Compact(in.Seasons)
	for _, n := range in.Seasons {
		if n < 1 || n > 1000 {
			reply(w, 400, nil)
			return
		}
	}
	if !s.create.TryLock() {
		reply(w, 409, nil)
		return
	}
	defer s.create.Unlock()
	result, e := s.submit(ctx, c, l, in.Create)
	if errors.Is(e, unconfirmed) {
		s.uncertain(w, c)
		return
	}
	if e != nil {
		reply(w, 403, nil)
		return
	}
	s.Wake()
	reply(w, 201, result)
}
func (s *Service) actor(ctx context.Context, c Config, l Link) (Client, Account, error) {
	client := Client{Config: c, HTTP: s.http, Actor: l.Remote}
	if l.Key != "" {
		if l.Key == c.Key || !strings.HasPrefix(l.Key, "sngc_") {
			return Client{}, Account{}, invalid
		}
		client.Key = l.Key
		client.Actor = 0
	} else if c.NG || l.Remote == 1 {
		return Client{}, Account{}, invalid
	}
	a, err := client.me(ctx)
	if err != nil || a.ID != l.Remote || Load() != c {
		return Client{}, Account{}, invalid
	}
	if client.Actor != 0 {
		// If a server ignores X-API-User, the service actor must not pass as a viewer.
		base := client
		base.Actor = 0
		account, err := base.me(ctx)
		if err != nil || account.ID == l.Remote {
			return Client{}, Account{}, invalid
		}
	}
	return client, a, nil
}

func rejected(err error) bool {
	var failure Failure
	return errors.As(err, &failure) && failure.Code >= 400 && failure.Code < 500
}
func (s *Service) uncertain(w http.ResponseWriter, c Config) {
	if c.Enabled {
		s.Wake()
	}
	reply(w, http.StatusAccepted, map[string]bool{"unconfirmed": true})
}

var unconfirmed = errors.New("remote creation unconfirmed")

func (s *Service) submit(ctx context.Context, c Config, l Link, in Create) (int, error) {
	client, actor, err := s.actor(ctx, c, l)
	if err != nil {
		return 0, err
	}
	// Enforce the same media and quality permissions as the portal.
	allowed := int64(2 | 32)
	if in.Four {
		allowed = 2 | 1024
	}
	if in.Type == "tv" {
		if in.Four {
			allowed |= 4096
		} else {
			allowed |= 524288
		}
	} else if in.Four {
		allowed |= 2048
	} else {
		allowed |= 262144
	}
	if actor.Permissions&allowed == 0 {
		return 0, invalid
	}
	var created Request
	if Load() != c {
		return 0, invalid
	}
	if e := client.call(ctx, "request", in, &created); e != nil {
		if rejected(e) {
			return 0, e
		}
		return 0, unconfirmed
	}
	if created.ID <= 0 || created.RequestedBy.ID != l.Remote || created.Media.TMDBID != in.TMDB || created.Type != in.Type || created.Is4k != in.Four {
		return 0, unconfirmed
	}
	var verify Request
	if e := (Client{Config: c, HTTP: s.http}).call(ctx, fmt.Sprintf("request/%d", created.ID), nil, &verify); e != nil || verify.RequestedBy.ID != l.Remote || verify.Media.TMDBID != in.TMDB || verify.ID != created.ID || verify.Is4k != in.Four || verify.Type != in.Type || verify.Media.ID != created.Media.ID || verify.CreatedAt != created.CreatedAt || !slices.Equal((Job{Request: verify}).seasons(), in.Seasons) {
		return 0, unconfirmed
	}
	for _, episodes := range verify.selection() {
		if episodes != nil {
			return 0, unconfirmed
		}
	}
	return created.ID, nil
}
