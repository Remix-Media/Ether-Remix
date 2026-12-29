package debrid

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func libnupConfig() config.DebridProvider {
	return config.DebridProvider{ID: "ln", Kind: "libnup", APIKey: "private-key", Enabled: true, Libnup: config.LibnupOptions{Torrent: true, Usenet: true, DDL: true}}
}

func TestLibnupConfirmedSourceSurvivesAccountRotation(t *testing.T) {
	for _, protocol := range []string{core.ProtocolTorrent, core.ProtocolUsenet} {
		t.Run(libnupProtocol(core.Release{Protocol: protocol}), func(t *testing.T) {
			original := libnupConfig()
			rotated := original
			rotated.APIKey = "rotated"
			var adds, reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /user":
					fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
				case "GET /jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "POST /add":
					fmt.Fprintf(w, `{"job":{"id":"job-%d","status":"queued"}}`, adds.Add(1))
				case "GET /jobs/job-1":
					if r.Header.Get("Authorization") != "Bearer "+original.APIKey {
						t.Error("followed a receipt on another account")
					}
					reads.Add(1)
					fmt.Fprint(w, `{"job":{"id":"job-1","status":"queued"}}`)
				default:
					t.Error("unexpected request", r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			db := store.OpenTest(t)
			open := func(c config.DebridProvider) *Service {
				s := NewService(config.Debrid{Providers: []config.DebridProvider{c}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
				t.Cleanup(s.Close)
				return s
			}
			r := core.Release{ID: "pack", Protocol: protocol, Size: 12, Target: &core.ReleaseTarget{Season: 1, Episode: 1}}
			if protocol == core.ProtocolTorrent {
				r.InfoHash = strings.Repeat("a", 40)
			}
			fetch := func(_ context.Context, r core.Release) ([]byte, error) { return []byte(r.ID), nil }
			if _, err := open(original).acquireLibnup(t.Context(), r, fetch); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
				t.Fatal("original submission was not accepted", err)
			}
			r.Target.Episode = 2
			next := open(rotated)
			if _, err := next.acquireLibnup(t.Context(), r, fetch); !errors.Is(err, core.ErrSubmissionUncertain) || !errors.Is(err, errTransferClaimed) || adds.Load() != 1 || reads.Load() != 0 {
				t.Fatal("reused or resubmitted a source belonging to the previous account", err, adds.Load(), reads.Load())
			}
			other := r
			other.ID = "other"
			if protocol == core.ProtocolTorrent {
				other.InfoHash = strings.Repeat("b", 40)
			}
			if _, err := next.acquireLibnup(t.Context(), other, fetch); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 2 {
				t.Fatal("unrelated source was blocked on new account", err)
			}
			if _, err := open(original).acquireLibnup(t.Context(), r, fetch); !errors.Is(err, core.ErrDownloadQueued) || reads.Load() != 1 || adds.Load() != 2 {
				t.Fatal("original receipt not followed after restoring the key", err)
			}
		})
	}
}

func TestLibnupLegacyNZBSourcePreservesExactIdentity(t *testing.T) {
	for _, id := range []string{"", "old"} {
		t.Run(fmt.Sprintf("confirmed=%t", id != ""), func(t *testing.T) {
			var adds, reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /jobs/old":
					reads.Add(1)
					fmt.Fprint(w, `{"job":{"id":"old","status":"queued"}}`)
				case "GET /jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "POST /add":
					adds.Add(1)
					fmt.Fprint(w, `{"job":{"id":"new","status":"queued"}}`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
				}
			}))
			defer server.Close()
			s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL}})
			defer s.Close()
			r := core.Release{ID: "pack", IndexerID: "indexer", NZBURL: "https://example.invalid/pack", Protocol: core.ProtocolUsenet, Target: &core.ReleaseTarget{Season: 1, Episode: 2}}
			source := fmt.Sprintf("%x", sha256.Sum256([]byte("indexer\x00pack\x00https://example.invalid/pack\x00")))
			account := libnupAccount(s.active()[0].p.(*libnup))
			if _, err := s.db.Exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,?)`, account, source, id); err != nil {
				t.Fatal(err)
			}
			fetch := func(_ context.Context, r core.Release) ([]byte, error) { return []byte("descriptor-" + r.ID), nil }
			want, lookups := core.ErrSubmissionUncertain, int32(0)
			if id != "" {
				want, lookups = core.ErrDownloadQueued, 1
			}
			if _, err := s.acquireLibnup(t.Context(), r, fetch); !errors.Is(err, want) || adds.Load() != 0 || reads.Load() != lookups {
				t.Fatalf("legacy transfer missed: %v, adds=%d reads=%d", err, adds.Load(), reads.Load())
			}
			r.ID, r.NZBURL = "unrelated", "https://example.invalid/other"
			if _, err := s.acquireLibnup(t.Context(), r, fetch); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
				t.Fatalf("unrelated NZB blocked: %v, adds=%d", err, adds.Load())
			}
		})
	}
}

func TestLibnupBearerUploadAndLimits(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer private-key" {
			t.Error("missing bearer")
		}
		if r.URL.Query().Get("apikey") != "" {
			t.Error("key in URL")
		}
		if r.URL.Path == "/add" {
			raw, _ := io.ReadAll(r.Body)
			if string(raw) != "nzb-file" || r.Header.Get("Content-Type") != "application/x-nzb" || r.URL.Query().Get("type") != "nzb" {
				t.Error("wrong file upload")
			}
			fmt.Fprint(w, `{"job":{"id":"job","status":"queued"}}`)
			return
		}
		http.Error(w, "unexpected", 400)
	}))
	defer server.Close()
	p := newLibnup(libnupConfig(), ProviderOptions{BaseURL: server.URL})
	if _, err := p.add(context.Background(), "nzb", []byte("nzb-file"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.add(context.Background(), "torrent", make([]byte, (2<<20)+1), ""); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatal("oversize was sent")
	}
	if _, err := p.CheckCached(context.Background(), []string{"hash"}); !errors.Is(err, ErrUnsupported) {
		t.Fatal("account availability reported as global cache")
	}
}
func TestLibnupErrorClassificationAndRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		want   error
	}{{401, "INVALID_KEY", ErrAuth}, {403, "SCOPE_INSUFFICIENT", ErrAuth}, {507, "STORAGE_FULL", ErrQuotaExceeded}, {429, "RATE_LIMITED", ErrRateLimited}, {413, "FILE_TOO_LARGE", ErrTooLarge}, {429, "RATE_LIMITED", ErrRateLimited}} {
		t.Run(tc.code+fmt.Sprint(tc.status), func(t *testing.T) {
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "30")
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"error":{"code":%q,"message":"private-key https://indexer/?apikey=secret"}}`, tc.code)
			}))
			defer s.Close()
			p := newLibnup(libnupConfig(), ProviderOptions{BaseURL: s.URL})
			_, err := p.user(context.Background())
			if !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
			if strings.Contains(err.Error(), "private-key") || strings.Contains(err.Error(), "secret") {
				t.Fatal("secret in error")
			}
			if tc.status == 429 {
				var rate *rateLimitError
				if !errors.As(err, &rate) || rate.retryAfter != 30*time.Second {
					t.Fatal(err)
				}
				_, _ = p.user(context.Background())
				if calls.Load() != 1 {
					t.Fatal("ignored retry-after")
				}
			}
		})
	}
}
func TestLibnupDoesNotRedirectBearer(t *testing.T) {
	var leaked atomic.Bool
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
	defer foreign.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, foreign.URL, 302) }))
	defer origin.Close()
	p := newLibnup(libnupConfig(), ProviderOptions{BaseURL: origin.URL})
	if _, err := p.user(context.Background()); err == nil {
		t.Fatal("redirect accepted")
	}
	if leaked.Load() {
		t.Fatal("followed foreign redirect")
	}
}
func TestLibnupSignedLinkRenewal(t *testing.T) {
	var count atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := count.Add(1)
		fmt.Fprintf(w, `{"url":"https://cdn.libnup.com/file?signature=%d","expires_at":%q,"size":100}`, n, time.Now().Add(24*time.Hour).UTC().Format(time.RFC3339))
	}))
	defer s.Close()
	p := newLibnup(libnupConfig(), ProviderOptions{BaseURL: s.URL})
	a, e := p.Link(context.Background(), Handle{FileID: "f"})
	if e != nil {
		t.Fatal(e)
	}
	b, e := p.Link(context.Background(), Handle{FileID: "f"})
	if e != nil || a.URL == b.URL || a.Expires.IsZero() {
		t.Fatal("link was not renewed")
	}
}
func TestLibnupTerminalPollCannotReattachTitleDuringPlayback(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/jobs/original" {
			t.Error("unexpected request", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch reads.Add(1) {
		case 1:
			fmt.Fprint(w, `{"job":{"id":"original","status":"completed"}}`)
		case 2:
			fmt.Fprint(w, `{"job":{"id":"original","status":"completed","files":[{"id":"f","path":"Movie.mkv","size":1000000000}]}}`)
		case 3:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Error("finished job still polled")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	cfg := libnupConfig()
	cfg.Libnup.Playback, cfg.Libnup.StremioSourceID = "stremio", "fixture"
	db := store.OpenTest(t)
	s := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
	defer s.Close()
	ix := NewIndexer(&fakeInner{}, s)
	ctx := core.WithQuickSource(core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback), "torrent", nil)
	r := core.Release{ID: "edition", Name: "Movie", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat("a", 40), Size: 12, QueueTitleKey: 77}
	meta, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	account := libnupAccount(s.active()[0].p.(*libnup))
	title := fallbackTitle(queueKey(r))
	if _, err := db.Exec(`INSERT INTO libnup_jobs(account,release_key,source_key,title_key,remote_id,metadata,snapshot,created_at)
		VALUES(?,?,?,?,'original',?,'{"status":"queued"}',1)`, account, payloadKey(r), libnupSourceKey("torrent", r.InfoHash, nil, ""), title, string(meta)); err != nil {
		t.Fatal(err)
	}
	// Re-enter the actual playback path after the poll persisted the sanitized
	// snapshot and before resolving the URL allows it to store the file ID.
	s.SetLibnupStremio(func(_ context.Context, _ config.DebridProvider, _ core.Release, f File) (Payload, error) {
		if _, err := ix.QueueDownload(ctx, r); !errors.Is(err, core.ErrSubmissionUncertain) {
			t.Fatal("expected a transient follow failure", err)
		}
		return Payload{Size: f.Size}, nil
	})
	s.pollLibnup(ctx)
	if ix.QueuedSelection(77) == nil {
		t.Fatal("completion without a file list released the title")
	}
	s.pollLibnup(ctx)
	s.pollLibnup(ctx)
	var owner, file, snapshot string
	if err := db.QueryRow(`SELECT title_key,file_id,snapshot FROM libnup_jobs WHERE account=? AND release_key=?`, account, payloadKey(r)).Scan(&owner, &file, &snapshot); err != nil {
		t.Fatal(err)
	}
	if reads.Load() != 3 || file != "f" || owner != "" || ix.QueuedSelection(77) != nil || strings.Contains(snapshot, "Movie.mkv") {
		t.Fatalf("completed job still held the title or exposed file names: reads=%d file=%t durable=%t memory=%t", reads.Load(), file != "", owner != "", ix.QueuedSelection(77) != nil)
	}
}

func TestLibnupDownloadsBeforePayloadFlush(t *testing.T) {
	db := store.OpenTest(t)
	cfg := libnupConfig()
	s := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, Options{DB: db})
	defer s.Close()
	account := libnupAccount(s.active()[0].p.(*libnup))
	if _, err := db.Exec(`INSERT INTO libnup_jobs(account,release_key,remote_id,metadata,snapshot,created_at)
		VALUES(?,'movie','final','{}','{"id":"final","status":"completed"}',1)`, account); err != nil {
		t.Fatal(err)
	}
	payload := Payload{Key: "movie", Provider: cfg.ID, Kind: config.DebridLibnup, InfoHash: strings.Repeat("a", 40), TorrentID: "final", FileID: "f", Path: "Movie.mkv", Size: 12, PlaybackMode: "native"}
	// Hold the writer at the interval between enqueue and SQL commit.
	pending := &payloadWrite{db: db, raw: string(payload.Encode()), at: time.Now().Unix()}
	s.verdictWriter.payloads = map[string]*payloadWrite{"movie": pending}
	check := func(want string) {
		t.Helper()
		rows, err := s.LibnupDownloads(t.Context(), cfg.ID)
		if err != nil || len(rows) != 1 || rows[0].File != want {
			t.Fatalf("download view: got %+v, want file %q, err=%v", rows, want, err)
		}
	}
	check(payload.Path)
	// Reusing the release key cannot expose another job's file.
	other := payload
	other.TorrentID, other.Path = "other", "Other.mkv"
	pending.raw = string(other.Encode())
	check("")
	if _, err := db.Exec(`INSERT INTO debrid_payloads(release_key,payload,updated_at) VALUES('movie',?,1)`, string(payload.Encode())); err != nil {
		t.Fatal(err)
	}
	check(payload.Path)
	pending.raw, pending.provider, pending.torrentID = "", cfg.ID, payload.TorrentID
	check("")
}

func TestLibnupPersistentQueueConcurrentAndRestart(t *testing.T) {
	db := store.OpenTest(t)
	ctx := context.Background()
	cfg := libnupConfig()
	var adds atomic.Int32
	var completed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "/add":
			adds.Add(1)
			fmt.Fprint(w, `{"job":{"id":"initial","type":"nzb","status":"queued"}}`)
		case "/jobs/initial", "/jobs/final":
			if !completed.Load() {
				fmt.Fprint(w, `{"job":{"id":"final","type":"nzb","status":"downloading","progress":35,"speed":1000,"eta":20}}`)
			} else {
				fmt.Fprint(w, `{"job":{"id":"final","type":"nzb","status":"completed","size":1000000000,"files":[{"id":"f1","name":"Movie.mkv","path":"Movie.mkv","size":1000000000}]}}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	opts := Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}}
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, opts)
	defer svc.Close()
	release := core.Release{ID: "r", Name: "Movie.2024", Indexer: "Prowlarr", IndexerID: "idx", NZBURL: "https://indexer/?apikey=source-secret", Protocol: core.ProtocolUsenet}
	fetch := func(context.Context, core.Release) ([]byte, error) { return []byte("nzb"), nil }
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _, _ = svc.acquireLibnup(ctx, release, fetch) })
	}
	wg.Wait()
	if adds.Load() != 1 {
		t.Fatalf("adds %d", adds.Load())
	}
	completed.Store(true)
	restarted := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, opts)
	defer restarted.Close()
	restarted.pollLibnup(ctx)
	raw, err := restarted.acquireLibnup(ctx, release, fetch)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := DecodePayload(raw)
	if err != nil || payload.TorrentID != "final" || payload.FileID != "f1" {
		t.Fatalf("payload %+v: %v", payload, err)
	}
	var metadata, snapshot string
	if err = db.QueryRow(`SELECT metadata,snapshot FROM libnup_jobs`).Scan(&metadata, &snapshot); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(metadata+snapshot, "source-secret") {
		t.Fatal("indexer credential persisted")
	}
	jobs, err := restarted.LibnupDownloads(ctx, cfg.ID)
	if err != nil || len(jobs) != 1 || jobs[0].Job.Status != "completed" || jobs[0].File != payload.Path || jobs[0].PlaybackMode != "native" {
		t.Fatalf("jobs %+v %v", jobs, err)
	}
	if err = restarted.ProtectLibnup(ctx, cfg.ID, jobs[0].Key, true); err != nil {
		t.Fatal(err)
	}
	cfg.APIKey = "other-account"
	other := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, opts)
	defer other.Close()
	jobs, err = other.LibnupDownloads(ctx, cfg.ID)
	if err != nil || len(jobs) != 0 {
		t.Fatal("cross-account jobs exposed")
	}
}
func TestLibnupAmbiguousAddNeverResubmitted(t *testing.T) {
	var adds atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/jobs" {
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
			return
		}
		if r.URL.Path == "/add" {
			adds.Add(1)
			fmt.Fprint(w, `{`)
			return
		}
		http.NotFound(w, r)
	}))
	defer s.Close()
	db := store.OpenTest(t)
	cfg := libnupConfig()
	opts := Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: s.URL}}
	r := core.Release{ID: "r", Name: "Release", NZBURL: "https://indexer/file", Protocol: core.ProtocolUsenet}
	fetch := func(context.Context, core.Release) ([]byte, error) { return []byte("nzb"), nil }
	for range 2 {
		svc := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, opts)
		if _, err := svc.acquireLibnup(context.Background(), r, fetch); err == nil || errors.Is(err, core.ErrNotSubmitted) {
			t.Fatal("expected ambiguous failure")
		}
	}
	if adds.Load() != 1 {
		t.Fatal("ambiguous job added twice")
	}
}
func TestLibnupCompletionRequiresActualViewing(t *testing.T) {
	p := &core.PlaySession{Resolution: &core.Resolution{}, Info: core.MediaInfo{Duration: time.Hour}, Watched: 59 * time.Minute, PlayedTo: 59 * time.Minute}
	if !completeLibnupViewing(p) {
		t.Fatal("full viewing rejected")
	}
	p.Watched = time.Minute
	if completeLibnupViewing(p) {
		t.Fatal("seek accepted")
	}
	p.Watched = time.Hour
	p.Info.Estimated = true
	if completeLibnupViewing(p) {
		t.Fatal("estimated duration accepted")
	}
	p.Info.Estimated = false
	p.Failovers = 1
	if completeLibnupViewing(p) {
		t.Fatal("ambiguous source accepted")
	}
}
func TestLibnupRetentionProtectsPacksAndPins(t *testing.T) {
	db := store.OpenTest(t)
	cfg := libnupConfig()
	var deletes atomic.Int32
	var pack atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			deletes.Add(1)
			fmt.Fprint(w, `{"deleted":true}`)
			return
		}
		j := LibnupJob{ID: "job", Status: "completed", Files: []libnupFile{{ID: "f", Path: "Movie.mkv", Size: 100}}}
		if pack.Load() {
			j.Files = append(j.Files, libnupFile{ID: "f2", Path: "Episode2.mkv", Size: 100})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"job": j})
	}))
	defer server.Close()
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
	p := svc.entryByID("ln").p.(*libnup)
	account := libnupAccount(p)
	svc.libnupIdle = func(_, _ string, fn func() error) error { return fn() }
	_, err := db.Exec(`INSERT INTO libnup_jobs(account,release_key,remote_id,metadata,snapshot,protected,created_at) VALUES(?,'k','job','{}','{}',1,1)`, account)
	if err != nil {
		t.Fatal(err)
	}
	c := libnupCandidate{id: "job", protocol: "torrent"}
	if svc.libnupDelete(context.Background(), p, c, "storage_fifo") == nil {
		t.Fatal("pin deleted")
	}
	_, _ = db.Exec(`UPDATE libnup_jobs SET protected=0,owned=1`)
	pack.Store(true)
	if svc.libnupDelete(context.Background(), p, c, "storage_fifo") == nil {
		t.Fatal("pack deleted")
	}
	pack.Store(false)
	if svc.libnupDelete(context.Background(), p, c, "watched") == nil {
		t.Fatal("unwatched deleted")
	}
	svc.libnupIdle = func(_, _ string, fn func() error) error { return ErrUnsupported }
	if svc.libnupDelete(context.Background(), p, c, "storage_fifo") == nil {
		t.Fatal("active deleted")
	}
	if deletes.Load() != 0 {
		t.Fatal("unsafe deletion sent")
	}
	svc.libnupIdle = func(_, _ string, fn func() error) error { return fn() }
	_, _ = db.Exec(`UPDATE libnup_jobs SET owned=0`)
	if svc.libnupDelete(context.Background(), p, c, "storage_fifo") == nil {
		t.Fatal("preexisting item deleted")
	}
	_, _ = db.Exec(`UPDATE libnup_jobs SET owned=1`)
	_, _ = db.Exec(`INSERT INTO libnup_watched(account,remote_id,file_id) VALUES(?,'job','f')`, account)
	active := true
	svc.SetLibnupBookGuard(func(_ context.Context, acct, id string) (bool, error) {
		if acct != account || id != c.id {
			t.Fatal("wrong transfer")
		}
		return active, nil
	})
	for _, reason := range []string{"storage_fifo", "watched"} {
		if err := svc.libnupDelete(t.Context(), p, c, reason); !errors.Is(err, ErrUnsupported) || deletes.Load() != 0 {
			t.Fatal("deleted active book", reason, err)
		}
	}
	active = false
	if err = svc.libnupDelete(context.Background(), p, c, "watched"); err != nil {
		t.Fatal(err)
	}
	if deletes.Load() != 1 {
		t.Fatal("confirmed watched file was not deleted")
	}
	var logged int
	if err = db.QueryRow(`SELECT COUNT(*) FROM libnup_deletions WHERE reason='watched'`).Scan(&logged); err != nil || logged != 1 {
		t.Fatal("deletion not audited")
	}
}

func TestLibnupFIFODeletesStrictMinimumInAgeOrder(t *testing.T) {
	db := store.OpenTest(t)
	cfg := libnupConfig()
	cfg.Libnup.TorrentRetention = "fifo"
	used := int64(300)
	var deleted []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			fmt.Fprintf(w, `{"storage":{"used":%d,"total":350}}`, used)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/jobs/") {
			id := strings.TrimPrefix(r.URL.Path, "/jobs/")
			fmt.Fprintf(w, `{"job":{"id":%q,"status":"completed","files":[{"id":"f","path":"Movie.mkv","size":100}]}}`, id)
			return
		}
		if r.Method == "DELETE" {
			deleted = append(deleted, strings.TrimPrefix(r.URL.Path, "/files/"))
			used -= 100
			fmt.Fprint(w, `{"deleted":true}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
	p := svc.entryByID("ln").p.(*libnup)
	svc.libnupIdle = func(_, _ string, fn func() error) error { return fn() }
	for i, id := range []string{"oldest", "middle", "newest"} {
		meta, _ := json.Marshal(core.Release{ID: id, Name: id, Protocol: core.ProtocolTorrent})
		snap, _ := json.Marshal(LibnupJob{ID: id, Status: "completed", Size: 100})
		_, err := db.Exec(`INSERT INTO libnup_jobs(account,release_key,remote_id,metadata,snapshot,owned,created_at) VALUES(?,?,?,?,?,1,?)`, libnupAccount(p), id, id, string(meta), string(snap), i+1)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.libnupSpace(context.Background(), p, 180); err != nil {
		t.Fatal(err)
	}
	if strings.Join(deleted, ",") != "oldest,middle" {
		t.Fatalf("FIFO removed %v", deleted)
	}
	if err := svc.libnupSpace(context.Background(), p, 0); err != nil || len(deleted) != 2 {
		t.Fatal("unknown size caused deletion")
	}
}
func TestLibnupTorrentAndMagnetUploads(t *testing.T) {
	for _, file := range []bool{false, true} {
		t.Run(fmt.Sprint(file), func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				if file {
					if r.Header.Get("Content-Type") != "application/x-bittorrent" || string(raw) != "torrent" {
						t.Error("torrent not uploaded")
					}
				} else {
					var v map[string]string
					_ = json.Unmarshal(raw, &v)
					if !strings.HasPrefix(v["link"], "magnet:") || v["type"] != "torrent" {
						t.Error("invalid magnet submission")
					}
				}
				fmt.Fprint(w, `{"job":{"id":"j","status":"queued"}}`)
			}))
			defer s.Close()
			p := newLibnup(libnupConfig(), ProviderOptions{BaseURL: s.URL})
			var data []byte
			if file {
				data = []byte("torrent")
			}
			if _, err := p.add(context.Background(), "torrent", data, "magnet:?xt=urn:btih:0123456789012345678901234567890123456789"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLibnupInventoryFailurePrecedesSubmission(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs" {
			t.Errorf("unexpected submission: %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL}})
	r := core.Release{ID: "inventory", Name: "Release", Protocol: core.ProtocolUsenet}
	_, err := svc.acquireLibnup(t.Context(), r, func(context.Context, core.Release) ([]byte, error) { return []byte("nzb"), nil })
	if !errors.Is(err, core.ErrNotSubmitted) {
		t.Fatalf("missing preflight evidence %v", err)
	}
}

func TestLibnupCancelledPreflightReleasesBothReservations(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	for _, path := range []string{"/user", "/jobs"} {
		t.Run(path, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var adds atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == path && ctx.Err() == nil {
					cancel()
					<-r.Context().Done()
					return
				}
				switch r.URL.Path {
				case "/user":
					fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
				case "/jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "/add":
					adds.Add(1)
					fmt.Fprint(w, `{"job":{"id":"1","status":"queued"}}`)
				default:
					t.Error(r.URL.Path)
				}
			}))
			defer server.Close()
			db := store.OpenTest(t)
			svc := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}})
			rel := core.Release{ID: "test", InfoHash: strings.Repeat("c", 40), Name: "test", Protocol: core.ProtocolTorrent, Size: 12}
			if _, err := svc.acquireLibnup(ctx, rel, nil); !errors.Is(err, core.ErrNotSubmitted) || ctx.Err() == nil || adds.Load() != 0 {
				t.Fatal(err, ctx.Err(), adds.Load())
			}
			var left int
			if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM libnup_jobs)+(SELECT COUNT(*) FROM libnup_submissions)`).Scan(&left); err != nil || left != 0 {
				t.Fatal("reservations remain", left, err)
			}
			if _, err := svc.acquireLibnup(t.Context(), rel, nil); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
				t.Fatal(err, adds.Load())
			}
		})
	}
}

func TestLibnupNativeUploadRequiresIndexerPayload(t *testing.T) {
	// Native private uploads are an explicit Libnup option. Even a release
	// with in-memory metadata must use the original indexer in that case.
	data := []byte("d4:infod6:lengthi12e4:name8:test.mkv7:privatei1eee")
	meta, err := newznab.ParseTorrent(data)
	if err != nil || !meta.Private {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "/add":
			raw, err := io.ReadAll(r.Body)
			if err != nil || string(raw) != string(data) {
				t.Error("wrong descriptor")
			}
			fmt.Fprint(w, `{"job":{"id":"1","status":"queued"}}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL}})
	rel := core.Release{ID: "native", Name: "test", NZBURL: "https://indexer.invalid/descriptor", Private: true, InfoHash: meta.InfoHash, Protocol: core.ProtocolTorrent, Size: 12}
	rel.SetTorrentSource("", []byte("untrusted"))
	fetched := false
	_, err = svc.acquireLibnup(t.Context(), rel, func(context.Context, core.Release) ([]byte, error) { fetched = true; return data, nil })
	if !errors.Is(err, core.ErrDownloadQueued) || !fetched {
		t.Fatal(err, fetched)
	}
}

func TestLibnupPlaybackAcknowledgementSurvivesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var adds int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var reply string
		switch r.URL.Path {
		case "/jobs":
			reply = `{"jobs":[{"id":"final"}],"has_more":false}`
		case "/add":
			adds++
			reply = `{"job":{"id":"first","status":"queued"}}`
			cancel() // the player stopped just as the provider acknowledged the add
		case "/jobs/first":
			reply = `{"job":{"id":"final","status":"downloading"}}`
		case "/jobs/final":
			reply = `{"job":{"id":"final","status":"queued"}}`
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: make(http.Header)}, nil
	})}
	cfg := config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}
	opts := Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{HTTPClient: client, BaseURL: "https://test.invalid"}}
	r := core.Release{ID: "first", Name: "Release", Protocol: core.ProtocolUsenet}
	fetch := func(context.Context, core.Release) ([]byte, error) { return []byte("same descriptor"), nil }
	_, err := NewService(cfg, opts).acquireLibnup(ctx, r, fetch)
	if !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatalf("add accepted but not queued: %v", err)
	}
	s := NewService(cfg, opts)
	s.pollLibnup(t.Context())
	var owned int
	if err := opts.DB.QueryRow(`SELECT owned FROM libnup_jobs WHERE remote_id='final'`).Scan(&owned); err != nil || owned != 0 {
		t.Errorf("final ID was present before submission, automatic deletion must be disabled: owned=%d err=%v", owned, err)
	}
	book, err := s.SubmitBook(t.Context(), "nzb", 10, []byte("same descriptor"), func(*sql.Tx, BookJob) error { return nil })
	if err != nil || book.ID != "final" || adds != 1 {
		t.Fatalf("reused id=%q err=%v adds=%d", book.ID, err, adds)
	}
}

func TestLibnupBookUsesCurrentJobID(t *testing.T) {
	var old int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/jobs/initial":
			old++
		case "/jobs/final":
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"job":{"id":"final","status":"downloading"}}`)), Header: make(http.Header)}, nil
	})}
	cfg := libnupConfig()
	opts := Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: "https://test.invalid", HTTPClient: client}}
	b := BookJob{Account: libnupAccount(newLibnup(cfg, opts.ProviderOptions)), ID: "initial", Protocol: "torrent", SourceKey: "source"}
	if _, err := opts.DB.Exec("INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,?)", b.Account, b.SourceKey, b.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, opts)
		if _, _, _, err := s.OpenBook(t.Context(), b, true); !errors.Is(err, core.ErrDownloadQueued) {
			t.Fatal(err)
		}
	}
	if old != 1 {
		t.Fatalf("initial ID polled %d times", old)
	}
}

func TestLibnupReorderedAccountsFollowOriginal(t *testing.T) {
	a, b := libnupConfig(), libnupConfig()
	b.ID, b.APIKey = "ln-2", "second"
	var adds, reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+a.APIKey {
			t.Error("wrong account")
		}
		switch r.URL.Path {
		case "/jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "/user":
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
		case "/add":
			adds.Add(1)
			fmt.Fprint(w, `{"job":{"id":"durable","status":"queued"}}`)
		case "/jobs/durable":
			reads.Add(1)
			fmt.Fprint(w, `{"job":{"id":"durable","status":"downloading"}}`)
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer srv.Close()
	opts := Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: srv.URL}}
	s := NewService(config.Debrid{Providers: []config.DebridProvider{a}}, opts)
	r := core.Release{ID: "first", Name: "Release", Protocol: core.ProtocolUsenet}
	fetch := func(context.Context, core.Release) ([]byte, error) { return []byte("nzb"), nil }
	for _, id := range []string{"first", "first", "alias"} {
		r.ID = id
		if _, err := s.acquireLibnup(t.Context(), r, fetch); !errors.Is(err, core.ErrDownloadQueued) {
			t.Fatal(err)
		}
		s = NewService(config.Debrid{Providers: []config.DebridProvider{b, a}}, opts)
	}
	paused := s.entryByID(b.ID)
	paused.mu.Lock()
	paused.state, paused.until = "auth_failed", time.Now().Add(time.Hour)
	paused.mu.Unlock()
	job, err := s.SubmitBook(t.Context(), "nzb", 10, []byte("nzb"), func(*sql.Tx, BookJob) error { return nil })
	if err != nil || job.Account != libnupAccount(newLibnup(a, opts.ProviderOptions)) || adds.Load() != 1 || reads.Load() != 2 {
		t.Fatalf("adds=%d reads=%d err=%v", adds.Load(), reads.Load(), err)
	}
}

func TestLibnupBookRespectsCooldown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("contacted blocked account") }))
	defer srv.Close()
	s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
	e := s.entryByID("ln")
	e.mu.Lock()
	e.state, e.until = "auth_failed", time.Now().Add(time.Hour)
	e.mu.Unlock()
	_, err := s.SubmitBook(t.Context(), "nzb", 10, []byte("nzb"), func(*sql.Tx, BookJob) error { t.Fatal("reserved blocked account"); return nil })
	if !errors.Is(err, ErrAuth) || !errors.Is(err, core.ErrNotSubmitted) {
		t.Fatal(err)
	}
}

func TestLibnupOppositeAccountOrders(t *testing.T) {
	a, b := libnupConfig(), libnupConfig()
	b.ID, b.APIKey = "ln-2", "second"
	var adds atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+a.APIKey {
			t.Error("wrong account")
		}
		switch r.URL.Path {
		case "/jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "/user":
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
		case "/add":
			adds.Add(1)
			fmt.Fprint(w, `{"job":{"id":"durable","status":"queued"}}`)
		case "/jobs/durable":
			fmt.Fprint(w, `{"job":{"id":"durable","status":"downloading"}}`)
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer srv.Close()
	// Independent readers must see the old account snapshot while the
	// writer is still in prepare. An in-memory test DB has one connection.
	db, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	opts := Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: srv.URL}}
	books := NewService(config.Debrid{Providers: []config.DebridProvider{a, b}}, opts)
	video := NewService(config.Debrid{Providers: []config.DebridProvider{b, a}}, opts)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	held, resume := make(chan struct{}), make(chan struct{})
	bookDone, videoDone := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := books.SubmitBook(ctx, "nzb", 10, []byte("nzb"), func(*sql.Tx, BookJob) error {
			close(held)
			select {
			case <-resume:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		bookDone <- err
	}()
	select {
	case <-held:
	case err := <-bookDone:
		t.Fatalf("no reservation %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	r := core.Release{ID: "first", Name: "Release", Protocol: core.ProtocolUsenet}
	started := make(chan struct{})
	var once sync.Once
	fetch := func(context.Context, core.Release) ([]byte, error) {
		once.Do(func() { close(started) })
		return []byte("nzb"), nil
	}
	go func() {
		_, err := video.acquireLibnup(ctx, r, fetch)
		videoDone <- err
	}()
	select {
	case <-started:
	case err := <-videoDone:
		t.Fatalf("video failed before fetching: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(resume)
	if err := <-bookDone; err != nil {
		t.Fatal(err)
	}
	if err := <-videoDone; !errors.Is(err, core.ErrSubmissionUncertain) && !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal(err)
	}
	if _, err := video.acquireLibnup(ctx, r, fetch); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
		t.Fatalf("adds=%d err=%v", adds.Load(), err)
	}
}

// A fresh reader on the same database sees the exact state a restart
// would observe during /user. Only actual submissions need reconciliation.
func TestLibnupBookPreflightHasNoDurableClaim(t *testing.T) {
	for _, protocol := range []string{"nzb", "torrent"} {
		t.Run(protocol, func(t *testing.T) {
			db, err := store.Open(t.Context(), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var reads, adds, prepared atomic.Int32
			readCount := func() int {
				var n int
				if err := db.QueryRow("SELECT COUNT(*) FROM libnup_submissions").Scan(&n); err != nil {
					t.Error(err)
				}
				return n
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					if readCount() != 0 || prepared.Load() != 0 {
						t.Error("unsent transfer fenced before capacity check")
					}
					if reads.Add(1) == 1 {
						http.Error(w, "unavailable", http.StatusBadGateway)
						return
					}
					fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
				case "/add":
					if readCount() != 1 || prepared.Load() != 1 {
						t.Error("missing reservation at submission")
					}
					adds.Add(1)
					fmt.Fprint(w, `{"job":{"id":"accepted","status":"queued"}}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			}))
			defer server.Close()
			opts := Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL}}
			cfg := config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}
			submit := func() (BookJob, error) {
				return NewService(cfg, opts).SubmitBook(t.Context(), protocol, 12, []byte("d4:infod6:lengthi12e4:name8:test.mkvee"), func(_ *sql.Tx, _ BookJob) error { prepared.Add(1); return nil })
			}
			if _, err := submit(); !errors.Is(err, core.ErrNotSubmitted) || readCount() != 0 || prepared.Load() != 0 {
				t.Fatal("failed preflight kept a reservation", err)
			}
			if job, err := submit(); err != nil || job.ID != "accepted" {
				t.Fatal("retry after preflight", err)
			}
			if job, err := submit(); err != nil || job.ID != "accepted" || reads.Load() != 2 || adds.Load() != 1 {
				t.Fatalf("reuse: %v checks=%d adds=%d", err, reads.Load(), adds.Load())
			}
		})
	}
}
