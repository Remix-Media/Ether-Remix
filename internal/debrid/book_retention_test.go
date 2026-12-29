package debrid

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestBookAdoptsOwnedVideoWithDurableProtection(t *testing.T) {
	for _, pin := range []string{"none", "before", "after", "alias"} {
		t.Run(pin, func(t *testing.T) {
			ctx := t.Context()
			db := store.OpenTest(t)
			var calls, deletes atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch r.Method + " " + r.URL.Path {
				case "GET /jobs/job":
					fmt.Fprint(w, `{"job":{"id":"job","status":"completed","files":[{"id":"f","path":"Movie.mkv","size":100}]}}`)
				case "DELETE /files/job":
					deletes.Add(1)
					fmt.Fprint(w, `{"deleted":true}`)
				default:
					t.Error("unexpected provider request", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			cfg := libnupConfig()
			cfg.Libnup.UsenetRetention = "watched"
			service := func() *Service {
				s := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
				s.libnupIdle = func(_, _ string, run func() error) error { return run() }
				return s
			}
			s := service()
			account := libnupAccount(s.entryByID(cfg.ID).p.(*libnup))
			data := []byte("<nzb>shared</nzb>")
			source := libnupSourceKey("nzb", "", data, "")
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,'job')`, account, source)
			exec(`INSERT INTO libnup_watched(account,remote_id,file_id) VALUES(?,'job','f')`, account)
			const video = `INSERT INTO libnup_jobs(account,release_key,source_key,remote_id,metadata,snapshot,owned,created_at)
				VALUES(?,?,?,'job','{}','{"status":"completed"}',1,?)`
			exec(video, account, "video", source, 1)
			pinned := "video"
			if pin == "alias" {
				pinned = "alias"
				exec(video, account, pinned, source, 2)
			}
			protect := func(enabled bool) {
				t.Helper()
				if err := s.ProtectLibnup(ctx, cfg.ID, pinned, enabled); err != nil {
					t.Fatal(err)
				}
			}
			if pin == "before" || pin == "alias" {
				protect(true)
			}
			const state = `SELECT protected FROM libnup_jobs WHERE account=? AND release_key=?`
			check := func(key string, want int) {
				t.Helper()
				var got int
				if err := db.QueryRowContext(ctx, state, account, key).Scan(&got); err != nil || got != want || calls.Load() != 0 {
					t.Fatalf("%s protection=%d want=%d calls=%d err=%v", key, got, want, calls.Load(), err)
				}
			}
			// A failed receipt must roll back the pin as well as the request.
			refused := errors.New("receipt unavailable")
			if _, err := s.SubmitBook(ctx, "nzb", 100, data, func(*sql.Tx, BookJob) error { return refused }); !errors.Is(err, refused) {
				t.Fatal(err)
			}
			check("video", store.BoolInt(pin == "before"))
			want := 2
			if pin == "before" {
				want = 1
			}
			job, err := s.SubmitBook(ctx, "nzb", 100, data, func(tx *sql.Tx, b BookJob) error {
				var got int
				if err := tx.QueryRowContext(ctx, state, b.Account, "video").Scan(&got); err != nil || got != want {
					return fmt.Errorf("protection before receipt=%d want=%d err=%v", got, want, err)
				}
				return nil
			})
			if err != nil || job.ID != "job" {
				t.Fatalf("adoption: %v %v", job, err)
			}
			// An older release only understands a nonzero protected column.
			s = service()
			s.maintainLibnup(ctx)
			check("video", want)
			active := true
			guardErr := errors.New("unavailable requests database")
			s.SetLibnupBookGuard(func(_ context.Context, acct, id string) (bool, error) {
				if acct != account || id != "job" {
					t.Fatal("wrong transfer")
				}
				return active && guardErr == nil, guardErr
			})
			s.maintainLibnup(ctx)
			check("video", want)
			guardErr = nil
			s.maintainLibnup(ctx)
			check("video", want)
			if pin == "after" {
				protect(true)
			}
			active = false
			s.maintainLibnup(ctx)
			if pin != "none" {
				check(pinned, 1)
				if pin == "alias" {
					check("video", 0)
				}
				protect(false)
				s.maintainLibnup(ctx)
			}
			if deletes.Load() != 1 {
				t.Fatalf("watched job not released after import, deletes=%d", deletes.Load())
			}
		})
	}
}
