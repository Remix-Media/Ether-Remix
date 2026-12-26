package requests

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_requests", 5, `CREATE TABLE pse_dispatch_keys(digest TEXT PRIMARY KEY,scope TEXT NOT NULL);`)
	store.Register("pse_requests", 2, `CREATE TABLE pse_request_dispatch(scope TEXT NOT NULL,kind TEXT NOT NULL,external_id INTEGER NOT NULL,data TEXT NOT NULL,PRIMARY KEY(scope,kind,external_id));`)
}

type Catalog interface {
	Get(context.Context, core.RatingKey) (*core.Title, error)
	ByExternalIDForType(context.Context, string, string, core.MediaType) (*core.Title, error)
	Children(context.Context, core.RatingKey) ([]core.Title, error)
}
type season struct {
	Number    int  `json:"seasonNumber"`
	Monitored bool `json:"monitored"`
}
type record struct {
	ID        int64    `json:"id,omitempty"`
	TMDB      int64    `json:"tmdbId"`
	TVDB      int64    `json:"tvdbId,omitempty"`
	Title     string   `json:"title"`
	Year      int      `json:"year"`
	Monitored bool     `json:"monitored"`
	Profile   int      `json:"qualityProfileId"`
	Seasons   []season `json:"seasons,omitempty"`
	Tags      []int    `json:"tags"`
	HasFile   bool     `json:"hasFile"`
}

// Monitoring belongs to the configured endpoint across policy and API key changes.
func (c Config) dispatchScope() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.Base)))
}

// Environment changes can bypass console validation. A dispatch credential
// already used for one server must never authorize another, even after restart.
func (s *Service) dispatchAllowed(ctx context.Context, c Config, key string) bool {
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
	var bound string
	err := s.db.QueryRowContext(ctx, "SELECT scope FROM pse_dispatch_keys WHERE digest=?", digest).Scan(&bound)
	if err == sql.ErrNoRows {
		err = s.db.QueryRowContext(ctx, `INSERT INTO pse_dispatch_keys(digest,scope) VALUES(?,?)
         ON CONFLICT(digest) DO UPDATE SET scope=pse_dispatch_keys.scope RETURNING scope`, digest, c.dispatchScope()).Scan(&bound)
	}
	return err == nil && bound == c.dispatchScope()
}

const DispatchPath = "/api/integrations/seerr/dispatch/"

// Dispatch acknowledges monitoring only. Neither a POST nor a monitored season
// constitutes evidence. The authenticated request list is the sole work queue.
func (s *Service) Dispatch(cat Catalog) http.Handler {
	slots := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := Load()
		if strings.HasPrefix(r.URL.Path, DispatchPath+"droppedneedle/") || strings.HasPrefix(r.URL.Path, DispatchPath+"bookorbit/") {
			s.audioDispatch(w, r, c, slots)
			return
		}
		key := pseenv.Get("PSE_REQUESTS_DISPATCH")
		// Seerr uses a query parameter and SeerrNG can use a header.
		headers, params := r.Header.Values("X-Api-Key"), r.URL.Query()["apikey"]
		credentials := append(headers, params...)
		if !c.Enabled || c.Base == "" || len(key) < 32 || key == c.Key || key == c.Hook || len(credentials) != 1 || !same(key, credentials[0]) {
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
		kind, path, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, DispatchPath), "/api/v3/")
		path = strings.ToLower(path)
		if !ok || kind != "radarr" && kind != "sonarr" {
			http.NotFound(w, r)
			return
		}
		root, version, name := "movie", "5.0.0.0", "Radarr"
		if kind == "sonarr" {
			root, version, name = "series", "4.0.0.0", "Sonarr"
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if !s.dispatchAllowed(ctx, c, key) || Load() != c || pseenv.Get("PSE_REQUESTS_DISPATCH") != key {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" {
			switch path {
			case "system/status":
				reply(w, 200, map[string]any{"appName": name, "version": version, "instanceName": "Remix"})
				return
			case "rootfolder":
				reply(w, 200, []any{map[string]any{"id": 1, "path": "/requests", "accessible": true}})
				return
			case "qualityprofile":
				reply(w, 200, []any{map[string]any{"id": 1, "name": "Remix", "items": []any{}}})
				return
			case "queue":
				reply(w, 200, map[string]any{"records": []any{}, "totalRecords": 0, "page": 1, "pageSize": 10})
				return
			case "tag", "history", "episode", "languageprofile":
				reply(w, 200, []any{})
				return
			case root:
				rows, e := s.db.QueryContext(ctx, "SELECT data FROM pse_request_dispatch WHERE scope=? AND kind=? LIMIT 5000", c.dispatchScope(), kind)
				if e != nil {
					reply(w, 500, nil)
					return
				}
				defer rows.Close()
				list := []record{}
				for rows.Next() {
					var data string
					var item record
					if rows.Scan(&data) != nil || json.Unmarshal([]byte(data), &item) != nil {
						reply(w, 500, nil)
						return
					}
					list = append(list, item)
				}
				if rows.Err() != nil {
					reply(w, 500, nil)
					return
				}
				reply(w, 200, list)
				return
			}
			idstr := strings.TrimPrefix(path, root+"/")
			source := "tmdb"
			lookup := path == root+"/lookup"
			if lookup {
				source, idstr, _ = strings.Cut(r.URL.Query().Get("term"), ":")
			} else if kind == "sonarr" {
				source = "tvdb"
			}
			id, e := strconv.ParseInt(idstr, 10, 32)
			if e != nil || id <= 0 || !strings.HasPrefix(path, root+"/") || source != "tmdb" && !(source == "tvdb" && kind == "sonarr") {
				reply(w, 400, nil)
				return
			}
			var item record
			var data string
			if lookup {
				var title *core.Title
				if source == "tvdb" {
					title, e = cat.ByExternalIDForType(ctx, "tvdb", idstr, core.TypeShow)
				} else if kind == "sonarr" {
					title, e = cat.Get(ctx, core.ShowKey(id))
				} else {
					title, e = cat.Get(ctx, core.MovieKey(id))
				}
				if e != nil || title == nil || title.IDs.TMDB <= 0 || source == "tvdb" && title.IDs.TVDB != id || source == "tmdb" && title.IDs.TMDB != id {
					reply(w, 200, []any{})
					return
				}
				item = record{Title: title.Title, Year: title.Year, TMDB: title.IDs.TMDB, Profile: 1, Tags: []int{}}
				if kind == "sonarr" {
					id = title.IDs.TVDB
					item.TVDB = id
					children, err := cat.Children(ctx, title.Key)
					if err != nil || id <= 0 || len(children) == 0 {
						reply(w, 200, []any{})
						return
					}
					for _, child := range children {
						item.Seasons = append(item.Seasons, season{Number: child.Season})
					}
				}
			}
			err := s.db.QueryRowContext(ctx, "SELECT data FROM pse_request_dispatch WHERE scope=? AND kind=? AND external_id=?", c.dispatchScope(), kind, id).Scan(&data)
			if err == nil {
				var prev record
				if json.Unmarshal([]byte(data), &prev) != nil || lookup && prev.TMDB != item.TMDB {
					reply(w, 409, nil)
					return
				}
				if !lookup {
					item = prev
				} else {
					item.ID = id
					item.Monitored = prev.Monitored
					for i, v := range item.Seasons {
						for _, p := range prev.Seasons {
							if p.Number == v.Number {
								item.Seasons[i].Monitored = p.Monitored
							}
						}
					}
				}
			} else if !lookup {
				http.NotFound(w, r)
				return
			}
			if lookup {
				reply(w, 200, []record{item})
			} else {
				reply(w, 200, item)
			}
			return
		}
		if path == "command" && r.Method == "POST" {
			s.Wake()
			reply(w, 201, map[string]any{"id": 1, "status": "queued"})
			return
		}
		if (path != root && !strings.HasPrefix(path, root+"/")) || r.Method != "POST" && r.Method != "PUT" {
			http.NotFound(w, r)
			return
		}
		var item record
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&item) != nil || item.Title == "" || len(item.Title) > 500 || len(item.Seasons) > 500 || item.Profile != 1 {
			reply(w, 400, nil)
			return
		}
		id := item.TMDB
		if kind == "sonarr" {
			id = item.TVDB
			title, e := cat.ByExternalIDForType(ctx, "tvdb", strconv.FormatInt(id, 10), core.TypeShow)
			if e != nil || title == nil || title.IDs.TVDB != id || title.IDs.TMDB <= 0 || item.TMDB != 0 && title.IDs.TMDB != item.TMDB {
				reply(w, 409, nil)
				return
			}
			item.TMDB = title.IDs.TMDB
		}
		if id <= 0 || id > 2147483647 || item.ID != 0 && item.ID != id || path != root && path != root+"/"+strconv.FormatInt(id, 10) {
			reply(w, 400, nil)
			return
		}
		item.ID = id
		item.HasFile = false
		item.Tags = []int{}
		data, _ := json.Marshal(item)
		_, err := s.db.ExecContext(ctx, "INSERT INTO pse_request_dispatch(scope,kind,external_id,data) VALUES(?,?,?,?) ON CONFLICT(scope,kind,external_id) DO UPDATE SET data=excluded.data", c.dispatchScope(), kind, id, string(data))
		if err != nil {
			reply(w, 500, nil)
			return
		}
		s.Wake()
		reply(w, 200, item)
	})
}
