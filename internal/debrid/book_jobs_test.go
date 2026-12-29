package debrid

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestBookLostReservationCommitReply(t *testing.T) {
	var adds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
			return
		}
		adds.Add(1)
		http.Error(w, "unexpected call", http.StatusBadRequest)
	}))
	defer server.Close()
	for _, mode := range []string{"new", "receipt unavailable", "reused"} {
		t.Run(mode, func(t *testing.T) {
			db := store.OpenTest(t)
			s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
			defer s.Close()
			ctx := t.Context()
			data := []byte("book")
			if mode == "reused" {
				account := libnupAccount(s.libnupEntries("nzb")[0].p.(*libnup))
				source := libnupSourceKey("nzb", "", data, "")
				if _, err := db.Exec(`INSERT INTO libnup_submissions(account,source_key,book_token,remote_id) VALUES(?,?,'original','known')`, account, source); err != nil {
					t.Fatal(err)
				}
			}
			// Commit both records, then drop the acknowledgement before the POST.
			lostReply := func(ctx context.Context, entries []*entry, e *entry, source string, play libnupPlayback, prepare func(*sql.Tx, string, bool) (string, error)) (*entry, string, error) {
				selected, id, err := s.reserveLibnup(ctx, entries, e, source, play, prepare)
				if err == nil {
					err = io.ErrUnexpectedEOF
				}
				return selected, id, err
			}
			if _, err := db.Exec(`CREATE TABLE book_receipt (token TEXT PRIMARY KEY, refused INTEGER NOT NULL)`); err != nil {
				t.Fatal(err)
			}
			var pending BookJob
			prepare := func(tx *sql.Tx, b BookJob) error {
				if tx != nil {
					pending = b
					_, err := tx.Exec(`INSERT INTO book_receipt(token, refused) VALUES(?,0)`, b.Token)
					return err
				}
				if !b.Refused || b.Token == "" || b.Token != pending.Token || mode == "reused" {
					t.Fatal("invalid cleanup marker")
				}
				if mode == "receipt unavailable" {
					return io.ErrClosedPipe
				}
				_, err := db.Exec(`UPDATE book_receipt SET refused=1 WHERE token=?`, b.Token)
				return err
			}
			b, err := s.submitBook(ctx, "nzb", 10, data, prepare, lostReply)
			if !errors.Is(err, io.ErrUnexpectedEOF) || pending.Token == "" || adds.Load() != 0 {
				t.Fatal("did not lose the local commit response before POST", err)
			}
			var refused int
			if err := db.QueryRow(`SELECT refused FROM book_receipt WHERE token=?`, pending.Token).Scan(&refused); err != nil {
				t.Fatal(err)
			}
			var id string
			lookup := db.QueryRow(`SELECT remote_id FROM libnup_submissions WHERE account=? AND source_key=? AND book_token=?`, pending.Account, pending.SourceKey, pending.Token).Scan(&id)
			if mode == "new" {
				if !errors.Is(err, core.ErrNotSubmitted) || !errors.Is(lookup, sql.ErrNoRows) || refused != 1 {
					t.Fatal("request retryable while its source remained reserved", err, lookup)
				}
				return
			}
			if lookup != nil || !errors.Is(err, core.ErrSubmissionUncertain) || errors.Is(err, core.ErrNotSubmitted) || b.Token != pending.Token || refused != 0 {
				t.Fatal("lost the pending receipt or returned to review prematurely", err, lookup)
			}
			if mode == "reused" {
				if b.Refused || id != "known" || b.Token != "original" {
					t.Fatal("accepted operation treated as refused")
				}
				return
			}
			if !b.Refused || !errors.Is(err, io.ErrClosedPipe) || s.ReleaseRefusedBook(ctx, b) != nil {
				t.Fatal("could not resume cleanup with the saved acknowledgement", err)
			}
		})
	}
}

func TestLibnupLegacyNZBPackWithPartialLocator(t *testing.T) {
	var reads, adds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobs/old":
			reads.Add(1)
			fmt.Fprint(w, `{"job":{"id":"old","status":"queued"}}`)
		case "/jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		default:
			adds.Add(1)
			http.Error(w, "unexpected call", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	for _, r := range []core.Release{
		{ID: "pack", NZBURL: "https://example.invalid/pack"},
		{ID: "pack", IndexerID: "indexer"},
		{ID: "pack"},
		{NZBURL: "https://example.invalid/pack"},
	} {
		t.Run(r.IndexerID+"-"+r.ID+"-"+fmt.Sprint(r.NZBURL != ""), func(t *testing.T) {
			s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL}})
			defer s.Close()
			r.Protocol = core.ProtocolUsenet
			r.Target = &core.ReleaseTarget{Season: 1, Episode: 1}
			source := fmt.Sprintf("%x", sha256.Sum256([]byte(r.IndexerID+"\x00"+r.ID+"\x00"+r.NZBURL+"\x00")))
			account := libnupAccount(s.active()[0].p.(*libnup))
			if _, err := s.db.Exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,'old')`, account, source); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(`INSERT INTO libnup_jobs(account,release_key,source_key,remote_id,metadata,snapshot,created_at) VALUES(?,?,?,'old','{}','{}',1)`, account, payloadKey(r), source); err != nil {
				t.Fatal(err)
			}
			r.Target.Episode = 2
			before := reads.Load()
			fetch := func(context.Context, core.Release) ([]byte, error) { return []byte("descriptor"), nil }
			if _, err := s.acquireLibnup(t.Context(), r, fetch); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 0 || reads.Load() != before+1 {
				t.Fatal("episode 2 did not reuse the original pack", err)
			}
		})
	}
}

func TestBookUncertainSourceDoesNotMaskConfirmedReuse(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "unexpected call", http.StatusBadRequest)
	}))
	defer server.Close()
	s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{
		DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()},
	})
	defer s.Close()
	ctx := t.Context()
	data := []byte("same descriptor")
	source := libnupSourceKey("nzb", "", data, "")
	// Receipts from an unconfigured account cannot grant access, or
	// authorize a new submission, regardless of acknowledgement status.
	if _, err := s.db.Exec(`INSERT INTO libnup_submissions(account,source_key) VALUES('retired',?)`, source); err != nil {
		t.Fatal(err)
	}
	prepared := 0
	prepare := func(*sql.Tx, BookJob) error { prepared++; return nil }
	if _, err := s.SubmitBook(ctx, "nzb", 10, data, prepare); !errors.Is(err, core.ErrSubmissionUncertain) || prepared != 0 || calls.Load() != 0 {
		t.Fatal("unconfirmed book source was not fenced", err, prepared, calls.Load())
	}
	accepted := []byte("accepted elsewhere")
	if _, err := s.db.Exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES('retired',?,'old')`, libnupSourceKey("nzb", "", accepted, "")); err != nil {
		t.Fatal(err)
	}
	job, err := s.SubmitBook(ctx, "nzb", 10, accepted, prepare)
	if !errors.Is(err, core.ErrSubmissionUncertain) || errors.Is(err, core.ErrDownloadQueued) || job != (BookJob{}) || prepared != 0 || calls.Load() != 0 {
		t.Fatal("inaccessible receipt was used or resubmitted", err, prepared, calls.Load())
	}
	// Old installations may also hold a confirmed job under the active
	// account. A read-only follow is safe and must not consume storage.
	account := libnupAccount(s.libnupEntries("nzb")[0].p.(*libnup))
	if _, err := s.db.Exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,'known')`, account, source); err != nil {
		t.Fatal(err)
	}
	job, err = s.SubmitBook(ctx, "nzb", 10, data, prepare)
	if err != nil || job.ID != "known" || job.Account != account || prepared != 1 || calls.Load() != 0 {
		t.Fatal("confirmed book not reused", err, prepared, calls.Load())
	}
}

func TestLibnupFollowCannotTurnIntoFreshAdd(t *testing.T) {
	s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t)})
	defer s.Close()
	ctx := t.Context()
	entries := s.libnupEntries("nzb")
	account := libnupAccount(entries[0].p.(*libnup))
	const source = "same-source"
	if _, err := s.db.Exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,'known')`, account, source); err != nil {
		t.Fatal(err)
	}
	// Simulate a cleanup between account selection and reservation.
	_, _, err := s.reserveLibnup(ctx, entries, entries[0], source, libnupPlayback{}, func(tx *sql.Tx, selected string, existing bool) (string, error) {
		if !existing || selected != account {
			t.Fatal("expected to follow the existing job")
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM libnup_submissions WHERE account=? AND source_key=?`, selected, source)
		return "", err
	})
	if !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("a disappearing receipt authorized a new add", err)
	}
	var id string
	if err := s.db.QueryRow(`SELECT remote_id FROM libnup_submissions WHERE account=? AND source_key=?`, account, source).Scan(&id); err != nil || id != "known" {
		t.Fatal("replacement was not rolled back", err)
	}
}

func TestBookStoragePreflightTriesOtherAccounts(t *testing.T) {
	for _, tc := range []struct {
		first, next string
		wantErr     error
	}{
		{"auth", "ok", nil},
		{"transport", "ok", nil},
		{"full", "ok", nil},
		{"auth", "full", ErrAuth},
		{"full", "transport", ErrTransport},
		{"auth", "post full", ErrAuth},
		{"post full", "ok", nil},
		{"post full", "transport", ErrTransport},
		{"post full", "post full", ErrStorageFull},
		{"post full", "full", ErrStorageFull},
		{"auth", "transport", ErrAuth},
		{"full", "full", ErrStorageFull},
	} {
		t.Run(tc.first+"-"+tc.next, func(t *testing.T) {
			a, b := libnupConfig(), libnupConfig()
			b.ID, b.APIKey, b.Priority = "ln-2", "second", a.Priority+1
			var reads, adds atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				second := r.Header.Get("Authorization") == "Bearer "+b.APIKey
				mode := tc.first
				if second {
					mode = tc.next
				}
				switch r.Method + " " + r.URL.Path {
				case "GET /user":
					reads.Add(1)
					switch mode {
					case "auth":
						w.WriteHeader(http.StatusUnauthorized)
					case "transport":
						w.Header().Set("Content-Length", "100")
						fmt.Fprint(w, "{") // premature EOF
					case "full":
						fmt.Fprint(w, `{"storage":{"total":100,"used":100}}`)
					default:
						fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
					}
				case "POST /add":
					adds.Add(1)
					if !second && mode != "post full" {
						t.Error("added despite failed storage check")
					}
					if mode == "post full" {
						w.WriteHeader(http.StatusInsufficientStorage)
						fmt.Fprint(w, `{"error":{"code":"STORAGE_FULL"}}`)
						return
					}
					fmt.Fprint(w, `{"job":{"id":"accepted","status":"queued"}}`)
				default:
					t.Error("unexpected request", r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			s := NewService(config.Debrid{Providers: []config.DebridProvider{a, b}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL}})
			defer s.Close()
			data := []byte("d4:infod6:lengthi12e4:name8:test.mkvee")
			job, err := s.SubmitBook(t.Context(), "torrent", 12, data, func(*sql.Tx, BookJob) error { return nil })
			if reads.Load() != 2 || !errors.Is(err, tc.wantErr) || errors.Is(err, ErrStorageFull) != (tc.wantErr == ErrStorageFull) {
				t.Fatal("wrong preflight result", err, reads.Load())
			}
			var rows int
			if dbErr := s.db.QueryRow("SELECT COUNT(*) FROM libnup_submissions").Scan(&rows); dbErr != nil {
				t.Fatal(dbErr)
			}
			var wantAdds int32
			if tc.first == "post full" {
				wantAdds++
			}
			if err == nil {
				if job.Account != libnupAccount(s.entryByID(b.ID).p.(*libnup)) || job.ID != "accepted" || adds.Load() != wantAdds+1 || rows != 1 {
					t.Fatal("healthy account was not used exactly once")
				}
				return
			}
			if !errors.Is(err, core.ErrNotSubmitted) || errors.Is(err, core.ErrSubmissionUncertain) || tc.wantErr == ErrStorageFull && job.InfoHash == "" {
				t.Fatal("wrong preflight classification", err)
			}
			if tc.next == "post full" {
				wantAdds++
			}
			if rows != 0 || adds.Load() != wantAdds {
				t.Fatal("unexpected add or leaked claim", err, rows, adds.Load())
			}
		})
	}
}

func TestBookFailedPreflightReconcilesConcurrentReceipt(t *testing.T) {
	a, b := libnupConfig(), libnupConfig()
	b.ID, b.APIKey, b.Priority = "ln-2", "second", a.Priority+1
	data := []byte("book")
	source := libnupSourceKey("nzb", "", data, "")
	db := store.OpenTest(t)
	account := libnupAccount(newLibnup(b, ProviderOptions{}))
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) != 1 || r.URL.Path != "/user" || r.Header.Get("Authorization") != "Bearer "+a.APIKey {
			t.Error("unexpected request", r.URL.Path)
		}
		if _, err := db.Exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,'accepted')`, account, source); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	s := NewService(config.Debrid{Providers: []config.DebridProvider{a, b}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
	defer s.Close()
	prepare := func(*sql.Tx, BookJob) error { return nil }
	for i := range 2 {
		if i == 1 {
			// A stale, unconfirmed receipt on the paused account cannot authorize
			// a fresh add, nor can it hide the accepted job on the healthy one.
			if _, err := db.Exec(`INSERT INTO libnup_submissions(account,source_key) VALUES(?,?)`, libnupAccount(s.entryByID(a.ID).p.(*libnup)), source); err != nil {
				t.Fatal(err)
			}
		}
		job, err := s.SubmitBook(t.Context(), "nzb", 12, data, prepare)
		if err != nil || job.Account != account || job.ID != "accepted" || calls.Load() != 1 {
			t.Fatal("missed the accepted receipt on the healthy account", err, calls.Load())
		}
	}
}

func TestBookSkipsOnlyUnclaimedPausedAccount(t *testing.T) {
	first, next := libnupConfig(), libnupConfig()
	next.ID, next.APIKey, next.Priority = "ln-2", "second", first.Priority+1
	var adds, reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+next.APIKey {
			t.Error("contacted paused account")
		}
		switch r.URL.Path {
		case "/user":
			reads.Add(1)
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
		case "/add":
			adds.Add(1)
			fmt.Fprint(w, `{"job":{"id":"accepted","status":"queued"}}`)
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer srv.Close()
	s := NewService(config.Debrid{Providers: []config.DebridProvider{first, next}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
	paused := s.entryByID(first.ID)
	s.observe(paused, ErrAuth)
	calls := 0
	prepare := func(*sql.Tx, BookJob) error { calls++; return nil }
	for range 2 {
		b, err := s.SubmitBook(t.Context(), "nzb", 10, []byte("new"), prepare)
		if err != nil || b.ID != "accepted" || b.Account != libnupAccount(s.entryByID(next.ID).p.(*libnup)) {
			t.Fatal("healthy account not selected", err)
		}
	}
	source := libnupSourceKey("nzb", "", []byte("existing"), "")
	if _, err := s.db.Exec("INSERT INTO libnup_submissions(account,source_key) VALUES(?,?)", libnupAccount(paused.p.(*libnup)), source); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SubmitBook(t.Context(), "nzb", 10, []byte("existing"), prepare); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("uncertain submission was not fenced", err)
	}
	if calls != 2 || reads.Load() != 1 || adds.Load() != 1 {
		t.Fatalf("claims=%d reads=%d adds=%d", calls, reads.Load(), adds.Load())
	}
}

func TestBookRefusedCleanupBindsOnlyOriginalAttempt(t *testing.T) {
	var adds atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
		case "/add":
			adds.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer srv.Close()
	db := store.OpenTest(t)
	makeService := func() *Service {
		return NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
	}
	trigger := `CREATE TRIGGER reject_cleanup BEFORE DELETE ON libnup_submissions BEGIN SELECT RAISE(FAIL,'unavailable'); END`
	drop := "DROP TRIGGER reject_cleanup"
	if store.DialectOf(db) == store.Postgres {
		trigger = `CREATE FUNCTION reject_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'unavailable'; END; $$;
			CREATE TRIGGER reject_cleanup BEFORE DELETE ON libnup_submissions FOR EACH ROW EXECUTE FUNCTION reject_cleanup()`
		drop += " ON libnup_submissions; DROP FUNCTION reject_cleanup()"
	}
	if _, err := db.Exec(trigger); err != nil {
		t.Fatal(err)
	}
	var pending BookJob
	submit := func() (BookJob, error) {
		return makeService().SubmitBook(t.Context(), "nzb", 10, []byte("book"), func(_ *sql.Tx, b BookJob) error { pending = b; return nil })
	}
	b, err := submit()
	if !errors.Is(err, core.ErrSubmissionUncertain) || errors.Is(err, core.ErrNotSubmitted) || !b.Refused || b.Token == "" || b.Token != pending.Token || b.Account == "" || b.SourceKey == "" {
		t.Fatal("refusal not recoverable", err)
	}
	if _, err := submit(); !errors.Is(err, core.ErrSubmissionUncertain) || adds.Load() != 1 {
		t.Fatal("resubmitted before cleanup", err)
	}
	if _, err := db.Exec(drop); err != nil {
		t.Fatal(err)
	}
	s := makeService()
	if err := s.ReleaseRefusedBook(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO libnup_submissions(account,source_key,book_token) VALUES(?,?,'new')`, b.Account, b.SourceKey); err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRefusedBook(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	var token string
	if err := db.QueryRow("SELECT book_token FROM libnup_submissions").Scan(&token); err != nil || token != "new" {
		t.Fatal("stale cleanup removed a later submission", err)
	}
	if _, err := db.Exec("UPDATE libnup_submissions SET remote_id='confirmed', book_token=?", b.Token); err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRefusedBook(t.Context(), b); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("accepted operation treated as refused", err)
	}
}

func TestBookSubmissionStorageFallback(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on", "PSE_INDEXER_STAGED": "on"})()
	for _, tc := range []struct {
		name, protocol     string
		total, used        int
		code               int
		msg                string
		full, add, success bool
	}{
		{"ebook", "torrent", 100, 5, 200, "", false, true, true},
		{"narrated", "nzb", 100, 5, 200, "", false, true, true},
		{"no space", "torrent", 100, 95, 200, "", true, false, false},
		{"storage refusal", "torrent", 0, 0, 507, "STORAGE_FULL", true, false, false},
		{"unknown", "torrent", 0, 0, 200, "", false, false, false},
		{"quota", "torrent", 100, 5, 507, "QUOTA_EXCEEDED", false, true, false},
		{"changed", "torrent", 100, 5, 507, "STORAGE_FULL", true, true, false},
		{"timeout", "torrent", 100, 5, 504, "TIMEOUT", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var adds, reads atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					reads.Add(1)
					if tc.name == "storage refusal" {
						w.WriteHeader(tc.code)
						fmt.Fprintf(w, `{"error":{"code":"%s"}}`, tc.msg)
						return
					}
					fmt.Fprintf(w, `{"storage":{"total":%d,"used":%d}}`, tc.total, tc.used)
				case "/add":
					adds.Add(1)
					if r.URL.Query().Get("type") != tc.protocol {
						t.Error("wrong type")
					}
					w.WriteHeader(tc.code)
					if tc.code != 200 {
						fmt.Fprintf(w, `{"error":{"code":"%s"}}`, tc.msg)
					} else {
						fmt.Fprint(w, `{"job":{"id":"saved","status":"queued"}}`)
					}
				default:
					t.Error("unexpected request")
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
			data := []byte("d4:infod6:lengthi12e4:name8:test.mkvee")
			prepare := func(*sql.Tx, BookJob) error { return nil }
			cfg := s.Config()
			cfg.CachedOnly = true
			s.UpdateConfig(cfg)
			if _, err := s.SubmitBook(t.Context(), tc.protocol, 10, data, prepare); !errors.Is(err, core.ErrDownloadRefused) || s.CanSubmitLibnup(tc.protocol) || reads.Load() != 0 || adds.Load() != 0 {
				t.Fatal("cached-only service allowed book submission")
			}
			cfg.CachedOnly = false
			s.UpdateConfig(cfg)
			if _, err := s.SubmitBook(core.WithUnattendedSearch(t.Context()), tc.protocol, 10, data, prepare); err == nil || reads.Load() != 0 {
				t.Fatal("background submission")
			}
			e := s.active()[0]
			if tc.success {
				s.observe(e, ErrTransport)
				s.observe(e, ErrTransport)
			}
			job, err := s.SubmitBook(t.Context(), tc.protocol, 10, data, prepare)
			if tc.full && !tc.add && (job.SourceKey == "" || job.InfoHash == "") {
				t.Fatal("missing source for fallback after storage check")
			}
			if errors.Is(err, ErrStorageFull) != tc.full || (adds.Load() == 1) != tc.add || (err == nil && job.ID == "saved") != tc.success || reads.Load() != 1 {
				t.Fatalf("reads=%d adds=%d err=%v", reads.Load(), adds.Load(), err)
			}
			if tc.success {
				s.observe(e, ErrTransport)
				if err := e.blocked(s.now()); err != nil {
					t.Fatal("failures separated by a successful add paused the account", err)
				}
			}
		})
	}
}

func TestBookProviderPauses(t *testing.T) {
	for _, tc := range []struct {
		name, failure string
		wantCalls     int32
	}{
		{"recovery", "/check", 1},
		{"job", "/jobs/123", 1},
		{"link", "/dl/f", 2},
		{"pause during job", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var pause func()
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch r.URL.Path {
				case tc.failure:
					w.WriteHeader(http.StatusUnauthorized)
				case "/jobs/123":
					if tc.failure == "" {
						pause()
					}
					fmt.Fprint(w, `{"job":{"id":"123","status":"completed","files":[{"id":"f","name":"title.m4b","size":4}]}}`)
				default:
					t.Errorf("unexpected call %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			opts := Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: "http://" + srv.Listener.Addr().String()}}
			s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, opts)
			e := s.active()[0]
			pause = func() { s.observe(e, ErrAuth) }
			srv.Start()
			b := BookJob{Account: libnupAccount(e.p.(*libnup)), SourceKey: "book", Protocol: "torrent", InfoHash: strings.Repeat("a", 40)}
			if _, err := s.db.ExecContext(t.Context(), `INSERT INTO libnup_submissions(account,source_key) VALUES(?,?)`, b.Account, b.SourceKey); err != nil {
				t.Fatal(err)
			}
			if tc.failure == "/check" {
				for range 2 {
					if _, err := s.RecoverBook(t.Context(), b); !errors.Is(err, ErrAuth) {
						t.Fatal("missing recovery pause", err)
					}
				}
			}
			b.ID = "123"
			if err := s.RecordBookID(t.Context(), b); err != nil {
				t.Fatal(err)
			}
			b.ID = ""
			for range 2 {
				if _, _, _, err := s.OpenBook(t.Context(), b, true); !errors.Is(err, ErrAuth) {
					t.Fatal("missing open pause", err)
				}
			}
			if got, err := s.RecoverBook(t.Context(), b); err != nil || got.ID != "123" {
				t.Fatal("pause prevented local recovery", err)
			}
			if calls.Load() != tc.wantCalls {
				t.Fatalf("got %d provider calls, want %d", calls.Load(), tc.wantCalls)
			}
		})
	}
}

func TestOpenBookRejectsMultipleMatchesEvenWithoutFileID(t *testing.T) {
	for _, audio := range []bool{false, true} {
		name := "book.epub"
		if audio {
			name = "book.m4b"
		}
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/jobs/123" {
					t.Errorf("ambiguous book reached file selection: %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				fmt.Fprintf(w, `{"job":{"id":"123","status":"completed","files":[{"name":"first-%s","size":4},{"id":"f","name":"second-%s","size":5}]}}`, name, name)
			}))
			defer srv.Close()
			s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
			defer s.Close()
			b := BookJob{Account: libnupAccount(s.active()[0].p.(*libnup)), Protocol: "nzb", ID: "123"}
			if _, _, _, err := s.OpenBook(t.Context(), b, audio); !errors.Is(err, core.ErrWrongContent) {
				t.Fatal("expected ambiguous content", err)
			}
		})
	}
}

func TestOpenBookLocalFailureDoesNotPauseProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs/queued" {
			t.Errorf("unexpected call %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"job":{"id":"replaced","status":"completed"}}`)
	}))
	defer srv.Close()
	s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
	e := s.active()[0]
	b := BookJob{Account: libnupAccount(e.p.(*libnup)), ID: "queued", Protocol: "torrent"}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, _, _, err := s.OpenBook(t.Context(), b, true); !errors.Is(err, core.ErrSubmissionUncertain) {
			t.Fatal("expected ID persistence error", err)
		}
	}
	if err := e.blocked(s.now()); err != nil {
		t.Fatal("local persistence failure paused the account", err)
	}
}

func TestOpenBookKeepsMetadataTimeoutOffTransfer(t *testing.T) {
	client := &http.Client{Timeout: 20 * time.Second}
	client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/jobs/123":
			body = `{"job":{"id":"123","status":"completed","files":[{"id":"f","name":"title.m4b","size":4}]}}`
		case "/dl/f":
			body = fmt.Sprintf(`{"url":"https://example.invalid/book","expires_at":%q,"size":4}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
		case "/book":
			deadline, ok := r.Context().Deadline()
			if !ok || time.Until(deadline) < time.Hour || r.Header.Get("Authorization") != "" {
				t.Error("wrong transfer timeout or credentials")
			}
			body = "book"
		default:
			t.Fatal("unexpected route", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Header: make(http.Header)}, nil
	})
	cfg := libnupConfig()
	opts := ProviderOptions{BaseURL: "https://api.invalid", HTTPClient: client}
	s := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, Options{ProviderOptions: opts})
	job := BookJob{ID: "123", Account: libnupAccount(newLibnup(cfg, opts)), Protocol: "torrent"}
	f, _, n, err := s.OpenBook(t.Context(), job, true)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if n != 4 || client.Timeout != 20*time.Second {
		t.Fatal(n, client.Timeout)
	}
}

func TestBookAndPlaybackShareLibnupReservation(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	for _, protocol := range []string{"torrent", "nzb"} {
		t.Run(protocol, func(t *testing.T) {
			data := []byte("d4:infod6:lengthi12e4:name8:test.mkvee")
			if protocol == "nzb" {
				data = []byte("<nzb>test</nzb>")
			}
			var adds atomic.Int32
			started, release := make(chan struct{}), make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
				case "/add":
					if adds.Add(1) == 1 {
						close(started)
						select {
						case <-release:
						case <-r.Context().Done():
							return
						}
					}
					fmt.Fprint(w, `{"job":{"id":"remote","status":"queued"}}`)
				case "/jobs/remote":
					fmt.Fprint(w, `{"job":{"id":"remote","status":"queued"}}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			}))
			defer srv.Close()
			opts := Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: srv.URL}}
			cfg := config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}
			s := NewService(cfg, opts)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			done := make(chan error, 1)
			prepare := func(*sql.Tx, BookJob) error { return nil }
			if _, err := s.SubmitBook(ctx, protocol, 12, data, func(*sql.Tx, BookJob) error { return errors.New("receipt unavailable") }); !errors.Is(err, core.ErrNotSubmitted) || adds.Load() != 0 {
				t.Fatal(err)
			}
			go func() { _, err := s.SubmitBook(ctx, protocol, 12, data, prepare); done <- err }()
			select {
			case <-started:
			case err := <-done:
				t.Fatal(err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			var pending BookJob
			_, err := s.SubmitBook(ctx, protocol, 12, data, func(_ *sql.Tx, b BookJob) error { pending = b; return nil })
			close(release)
			if !errors.Is(err, core.ErrSubmissionUncertain) {
				t.Fatal("second confirmation", err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			s = NewService(cfg, opts)
			recovered, err := s.RecoverBook(ctx, pending)
			if err != nil || recovered.ID != "remote" {
				t.Fatal("recovery", err)
			}
			job, err := s.SubmitBook(ctx, protocol, 12, data, prepare)
			if err != nil || job != recovered {
				t.Fatal("reuse", err)
			}
			rel := core.Release{ID: "playback", Name: "test", Size: 12, Protocol: core.ProtocolTorrent, InfoHash: job.InfoHash}
			if protocol == "nzb" {
				rel.Protocol = core.ProtocolUsenet
			}
			_, err = s.acquireLibnup(ctx, rel, func(context.Context, core.Release) ([]byte, error) { return data, nil })
			if !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
				t.Fatalf("playback err=%v adds=%d", err, adds.Load())
			}
		})
	}
}

func TestBookSubmissionLostResponse(t *testing.T) {
	var adds atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
		case "/add":
			adds.Add(1)
			fmt.Fprint(w, "{")
		case "/check":
			fmt.Fprint(w, `{"results":[{"found":true,"job":{"id":"accepted"}}]}`)
		default:
			t.Error("unexpected request")
		}
	}))
	defer srv.Close()
	s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
	for _, protocol := range []string{"torrent", "nzb"} {
		var pending BookJob
		for range 2 {
			_, err := s.SubmitBook(t.Context(), protocol, 12, []byte("d4:infod6:lengthi12e4:name8:test.mkvee"), func(_ *sql.Tx, b BookJob) error { pending = b; return nil })
			if !errors.Is(err, core.ErrSubmissionUncertain) {
				t.Fatal(err)
			}
		}
		job, err := s.RecoverBook(t.Context(), pending)
		if protocol == "torrent" && (err != nil || job.ID != "accepted") || protocol == "nzb" && !errors.Is(err, core.ErrSubmissionUncertain) {
			t.Fatal(protocol, err)
		}
	}
	if adds.Load() != 2 {
		t.Fatal("repeated add", adds.Load())
	}
}

// Playback may reserve the same source while storage is being checked.
// Neither a full /user response nor an explicit 507 permits a second send.
func TestBookReusesTransferFoundDuringStorageCheck(t *testing.T) {
	for _, status := range []int{200, 507} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			db := store.OpenTest(t)
			data := []byte("d4:infod6:lengthi12e4:name8:test.mkvee")
			defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
			var reads, adds atomic.Int32
			var s *Service
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					if reads.Add(1) > 1 {
						fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
						return
					}
					rel := core.Release{ID: "playback", Name: "test", Size: 12, Protocol: core.ProtocolTorrent, NZBURL: "descriptor"}
					_, err := s.acquireLibnup(r.Context(), rel, func(context.Context, core.Release) ([]byte, error) { return data, nil })
					if !errors.Is(err, core.ErrDownloadQueued) {
						t.Error("playback", err)
					}
					w.WriteHeader(status)
					if status == 507 {
						fmt.Fprint(w, `{"error":{"code":"STORAGE_FULL"}}`)
						return
					}
					fmt.Fprint(w, `{"storage":{"total":100,"used":100}}`)
				case "/jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "/add":
					adds.Add(1)
					fmt.Fprint(w, `{"job":{"id":"playing","status":"queued"}}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			}))
			defer srv.Close()
			s = NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: "http://" + srv.Listener.Addr().String()}})
			srv.Start()
			claims := 0
			job, err := s.SubmitBook(t.Context(), "torrent", 12, data, func(*sql.Tx, BookJob) error { claims++; return nil })
			if err != nil || job.ID != "playing" || claims != 1 || adds.Load() != 1 {
				t.Fatalf("id=%s claims=%d err=%v", job.ID, claims, err)
			}
			if status == 507 && !errors.Is(s.active()[0].blocked(s.now()), ErrQuotaExceeded) {
				t.Fatal("provider pause lost")
			}
		})
	}
}
