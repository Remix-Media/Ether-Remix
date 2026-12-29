package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestStreamFirstTitleFencesLibnup(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	for _, source := range []string{"torrent", "usenet"} {
		for _, ambiguous := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/ambiguous=%t", source, ambiguous), func(t *testing.T) {
				var adds, reads atomic.Int32
				var ready, storageError atomic.Bool
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/user":
						fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
					case "/jobs":
						fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
					case "/add":
						adds.Add(1)
						if ambiguous {
							fmt.Fprint(w, "{")
							return
						}
						fmt.Fprint(w, `{"job":{"id":"job","status":"queued"}}`)
					case "/jobs/job":
						reads.Add(1)
						if storageError.Load() {
							w.WriteHeader(http.StatusInsufficientStorage)
							fmt.Fprint(w, `{"error":{"code":"STORAGE_FULL"}}`)
							return
						}
						if ready.Load() {
							fmt.Fprint(w, `{"job":{"id":"job","status":"completed","files":[{"id":"f","path":"Movie.mkv","size":1000000000}]}}`)
							return
						}
						fmt.Fprint(w, `{"job":{"id":"job","status":"downloading"}}`)
					default:
						t.Errorf("unexpected request %s", r.URL.Path)
						w.WriteHeader(404)
					}
				}))
				defer server.Close()
				svc := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{
					DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()},
				})
				defer svc.Close()
				ix := NewIndexer(&fakeInner{}, svc)
				play := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
				torrent := core.Release{ID: "first", Name: "Movie", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat("a", 40), QueueTitleKey: 9, Size: 12}
				nzb := core.Release{ID: "nzb", Name: "Movie", Protocol: core.ProtocolUsenet, NZBURL: "https://example.invalid", QueueTitleKey: 9, Size: 12}
				enqueue := func(rel core.Release) ([]byte, error) {
					if rel.Protocol == core.ProtocolTorrent {
						return ix.QueueDownload(core.WithQuickSource(play, "torrent", nil), rel)
					}
					return ix.QueueUsenet(core.WithQuickSource(play, "usenet", nil), rel)
				}
				first, other := torrent, nzb
				if source == "usenet" {
					first, other = other, first
				}
				want := core.ErrDownloadQueued
				if ambiguous {
					want = core.ErrSubmissionUncertain
				}
				if _, err := enqueue(first); !errors.Is(err, want) {
					t.Fatalf("first: %v", err)
				}
				second := torrent
				second.ID, second.InfoHash = "second", strings.Repeat("b", 40)
				for _, rel := range []core.Release{other, second, first} {
					_, err := enqueue(rel)
					if adds.Load() != 1 || (!errors.Is(err, want) && !(rel.Protocol == core.ProtocolUsenet && source == "torrent" && errors.Is(err, core.ErrNotSubmitted))) {
						t.Fatalf("retry %s: %v, adds %d", rel.ID, err, adds.Load())
					}
				}
				// Neither a new edition nor a protocol switch may submit again
				// before the first job has even been read after a restart.
				restarted := NewService(svc.Config(), Options{
					DB: svc.db, ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()},
				})
				defer restarted.Close()
				ix = NewIndexer(&fakeInner{}, restarted)
				matches := ix.QueuedSelection(9)
				if matches == nil || !matches(first) || matches(second) || matches(other) {
					t.Fatal("restart did not restore the original selection")
				}
				for _, rel := range []core.Release{second, other} {
					_, err := enqueue(rel)
					if adds.Load() != 1 || (!errors.Is(err, want) && !(rel.Protocol == core.ProtocolUsenet && source == "torrent" && errors.Is(err, core.ErrNotSubmitted))) {
						t.Fatalf("reordered retry %s: %v, adds %d", rel.ID, err, adds.Load())
					}
				}
				if !ambiguous {
					// A 507 during its status read cannot trigger another add.
					storageError.Store(true)
					if _, err := enqueue(first); !errors.Is(err, core.ErrSubmissionUncertain) || !errors.Is(err, ErrStorageFull) || adds.Load() != 1 {
						t.Fatalf("status failure after restart: %v, adds %d", err, adds.Load())
					}
					if _, err := enqueue(second); !errors.Is(err, core.ErrSubmissionUncertain) {
						t.Fatalf("other edition before confirmation: %v", err)
					}
					storageError.Store(false)
					// Confirming the original job also settles the title for other editions.
					for _, rel := range []core.Release{first, second} {
						_, err := enqueue(rel)
						if !errors.Is(err, core.ErrDownloadQueued) || errors.Is(err, core.ErrSubmissionUncertain) || adds.Load() != 1 || reads.Load() != 3 {
							t.Fatalf("confirmed queue for %s: %v, adds %d, reads %d", rel.ID, err, adds.Load(), reads.Load())
						}
					}
					ready.Store(true)
					payload, err := enqueue(first)
					if err != nil || len(payload) == 0 || adds.Load() != 1 || reads.Load() != 4 {
						t.Fatalf("read-only resume: %v, adds %d, reads %d", err, adds.Load(), reads.Load())
					}
					if _, _, ok := restarted.queuedFor(first); ok || ix.QueuedSelection(9) != nil {
						t.Fatal("completed title still reserved")
					}
				}
			})
		}
	}
}

func TestLibnupLegacyTitleRestoredAndReleasedByPoll(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	for _, status := range []string{"failed", "completed"} {
		t.Run(status, func(t *testing.T) {
			var adds, original, duplicate atomic.Int32
			var terminal atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
				case "/jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "/add":
					adds.Add(1)
					fmt.Fprint(w, `{"job":{"id":"second","status":"queued"}}`)
				case "/jobs/original":
					original.Add(1)
					if r.Header.Get("Authorization") != "Bearer owner" {
						t.Error("followed the reserved job under a different account")
					}
					if terminal.Load() {
						fmt.Fprintf(w, `{"job":{"id":"original","status":"%s","files":[{"id":"f","path":"Movie.mkv","size":1000000000}]}}`, status)
						return
					}
					fmt.Fprint(w, `{"job":{"id":"original","status":"downloading"}}`)
				case "/jobs/duplicate":
					duplicate.Add(1)
					fmt.Fprint(w, `{"job":{"id":"duplicate","status":"failed"}}`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			db := store.OpenTest(t)
			open := func(providers ...config.DebridProvider) *Indexer {
				s := NewService(config.Debrid{Providers: providers}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()}})
				t.Cleanup(s.Close)
				return NewIndexer(&fakeInner{}, s)
			}
			owner, other := libnupConfig(), libnupConfig()
			owner.ID, owner.APIKey, owner.Priority = "owner", "owner", 2
			other.ID, other.APIKey, other.Priority = "other", "other", 1
			first := core.Release{ID: "edition", Name: "Movie", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat("a", 40), Size: 12}
			meta, err := json.Marshal(first)
			if err != nil {
				t.Fatal(err)
			}
			// Pre-migration metadata has no queue title. Only the matching
			// playback supplies it, and there is no need to re-submit.
			insert := func(cfg config.DebridProvider, id string) {
				account := libnupAccount(&libnup{cfg: cfg})
				if _, err := db.Exec(`INSERT INTO libnup_jobs(account,release_key,source_key,remote_id,metadata,snapshot,created_at)
					VALUES(?,?,?,?,?,'{"status":"queued"}',1)`, account, payloadKey(first), libnupSourceKey("torrent", first.InfoHash, nil, ""), id, string(meta)); err != nil {
					t.Fatal(err)
				}
			}
			insert(owner, "original")
			ctx := core.WithQuickSource(core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback), "torrent", nil)
			first.QueueTitleKey = 77
			second := first
			second.ID, second.InfoHash = "alternate", strings.Repeat("b", 40)
			before := open(owner)
			if before.QueuedSelection(77) != nil {
				t.Fatal("an old row has no known title before playback")
			}
			if _, err := before.QueueDownload(ctx, first); !errors.Is(err, core.ErrDownloadQueued) || original.Load() != 1 {
				t.Fatal("exact legacy job not followed", err)
			}
			insert(other, "duplicate")
			after := open(other, owner)
			if match := after.QueuedSelection(77); match == nil || !match(first) || match(second) {
				t.Fatal("title missing on next restart")
			}
			if _, err := after.QueueDownload(ctx, second); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 0 {
				t.Fatal("alternate edition submitted after restart", err)
			}
			if _, err := open(other).QueueDownload(ctx, first); !errors.Is(err, core.ErrSubmissionUncertain) {
				t.Fatal("missing account must not authorize another account", err)
			}
			for range 2 {
				if _, err := after.QueueDownload(ctx, first); !errors.Is(err, core.ErrDownloadQueued) {
					t.Fatal("wrong job after account reorder", err)
				}
			}
			if original.Load() != 3 || duplicate.Load() != 0 || adds.Load() != 0 {
				t.Fatal("incorrect account or resubmission", original.Load(), duplicate.Load(), adds.Load())
			}
			after.svc.pollLibnup(ctx)
			if _, _, found := after.svc.queuedFor(first); !found || duplicate.Load() != 1 {
				t.Fatal("finishing a duplicate evicted the owner's reservation")
			}
			terminal.Store(true)
			after.svc.pollLibnup(ctx)
			if _, _, found := after.svc.queuedFor(first); found || after.QueuedSelection(77) != nil {
				t.Fatal("terminal poll retained a reservation")
			}
			if _, err := after.QueueDownload(ctx, second); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
				t.Fatal("new edition still blocked after terminal poll", err)
			}
		})
	}
}

func TestLibnupUncertainSourceSurvivesAccountRotation(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var adds, checks atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /user":
			checks.Add(1)
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
		case "GET /jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "POST /add":
			if adds.Add(1) == 1 {
				fmt.Fprint(w, "{") // the provider may already have accepted the pack
				return
			}
			fmt.Fprint(w, `{"job":{"id":"second","status":"queued"}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	db := store.OpenTest(t)
	open := func(providers ...config.DebridProvider) *Indexer {
		s := NewService(config.Debrid{Providers: providers}, Options{DB: db, ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()}})
		t.Cleanup(s.Close)
		return NewIndexer(&fakeInner{}, s)
	}
	cfg := libnupConfig()
	before := open(cfg)
	ctx := core.WithQuickSource(core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback), "torrent", nil)
	first := core.Release{ID: "pack", Name: "Show", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat("a", 40), QueueTitleKey: 10, Target: &core.ReleaseTarget{Season: 1, Episode: 1}, Size: 12}
	if _, err := before.QueueDownload(ctx, first); !errors.Is(err, core.ErrSubmissionUncertain) || adds.Load() != 1 {
		t.Fatal("expected one ambiguous submission", err, adds.Load())
	}
	// A second episode has a different title and playback key but the exact
	// same torrent source. Neither new credentials nor a restart clear it.
	next := first
	next.QueueTitleKey, next.Target = 11, &core.ReleaseTarget{Season: 1, Episode: 2}
	cfg.APIKey = "rotated"
	after := open(cfg)
	if _, err := after.QueueDownload(ctx, next); !errors.Is(err, core.ErrSubmissionUncertain) || adds.Load() != 1 || checks.Load() != 1 {
		t.Fatalf("ambiguous pack submitted again after rotation: %v, adds=%d checks=%d", err, adds.Load(), checks.Load())
	}
	// A definite refusal on the original account frees the source without
	// leaving a second reservation in memory or in the persistent queue.
	owner := libnupAccount(before.svc.libnupEntries("torrent")[0].p.(*libnup))
	if err := before.svc.releaseLibnup(ctx, owner, payloadKey(first), libnupSourceKey("torrent", first.InfoHash, nil, "")); err != nil {
		t.Fatal(err)
	}
	if _, err := after.QueueDownload(ctx, next); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 2 {
		t.Fatal("the released pack is still blocked", err, adds.Load())
	}
}

func TestLibnupUnconfirmedSourceIndex(t *testing.T) {
	db := store.OpenTest(t)
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	postgres := store.DialectOf(db) == store.Postgres
	prefix := "EXPLAIN QUERY PLAN "
	if postgres {
		// The empty test schema would otherwise favor a sequential scan.
		if _, err := tx.ExecContext(ctx, "SET LOCAL enable_seqscan=off"); err != nil {
			t.Fatal(err)
		}
		prefix = "EXPLAIN "
	}
	rows, err := tx.QueryContext(ctx, prefix+`SELECT EXISTS (SELECT 1 FROM libnup_submissions WHERE source_key=? AND remote_id='')`, "source")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if postgres {
			err = rows.Scan(&line)
		} else {
			var id, parent, unused int
			err = rows.Scan(&id, &parent, &unused, &line)
		}
		if err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line)
	}
	if err := rows.Err(); err != nil || !strings.Contains(plan.String(), "libnup_submissions_unconfirmed_source") {
		t.Fatal("missing source index in query plan", plan.String(), err)
	}
}

func TestCanPlayNZBRequiresDatabase(t *testing.T) {
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{})
	defer svc.Close()
	if !svc.CanDownloadNZB() || svc.CanPlayNZB() {
		t.Fatal("NZB playback must require durable storage even on a writable account")
	}
}

func TestStreamFirstNoImplicitLibnup(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(400) }))
	defer server.Close()
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()}})
	defer svc.Close()
	ix := NewIndexer(&fakeInner{}, svc)
	play := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	nzb := core.Release{ID: "nzb", Name: "Movie", Protocol: core.ProtocolUsenet, NZBURL: "https://example.invalid", QueueTitleKey: 9, Size: 12}
	link := core.Release{ID: "link", Protocol: core.ProtocolHTTP, StreamDebrid: "libnup", StreamURL: "https://example.invalid"}
	if data, err := ix.FetchNZB(core.WithoutDownloadQueue(play), nzb); err != nil || string(data) != "<nzb/>" {
		t.Errorf("NZB: %q, %v", data, err)
	}
	if _, err := ix.FetchNZB(core.WithoutDownloadQueue(play), link); err == nil {
		t.Error("submitted link")
	}
	torrent := core.Release{ID: "torrent", Name: "Movie", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat("a", 40), QueueTitleKey: 9, Size: 12}
	ctx := core.WithQuickSource(play, "torrent", nil)
	if _, err := ix.FetchNZB(ctx, torrent); !errors.Is(err, core.ErrNotCached) {
		t.Errorf("no local client prevented Libnup queue: %v", err)
	}
	torrent.Category = 3000
	if _, err := ix.QueueDownload(ctx, torrent); !errors.Is(err, core.ErrDownloadRefused) {
		t.Errorf("music: %v", err)
	}
	nzb.Category = 3000
	if _, err := ix.QueueUsenet(core.WithQuickSource(play, "usenet", nil), nzb); !errors.Is(err, core.ErrNotAvailable) {
		t.Errorf("music NZB: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("implicit Libnup calls: %d", calls.Load())
	}
}

func TestStreamFirstMagnetLengthBeforeReservation(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var calls, adds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.Method + " " + r.URL.Path {
		case "GET /user":
			fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
		case "GET /jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "POST /add":
			adds.Add(1)
			fmt.Fprint(w, "{")
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{
		DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()},
	})
	defer svc.Close()
	ix := NewIndexer(&fakeInner{}, svc)
	play := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	ctx := core.WithQuickSource(play, "torrent", nil)
	rel := core.Release{ID: "magnet", Name: "Movie", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat("a", 40), QueueTitleKey: 9, Size: 12}
	prefix := bareMagnet(rel.InfoHash) + "&dn="
	rel.MagnetURL = prefix + strings.Repeat("b", 4097-len(prefix))
	if _, err := ix.QueueDownload(ctx, rel); !errors.Is(err, core.ErrNotSubmitted) || !errors.Is(err, core.ErrReleaseRejected) || errors.Is(err, core.ErrSubmissionUncertain) {
		t.Errorf("oversized magnet: %v", err)
	}
	var rows int
	if err := svc.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM libnup_submissions) + (SELECT COUNT(*) FROM libnup_jobs)`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if _, _, held := svc.queuedFor(rel); held || rows != 0 || calls.Load() != 0 {
		t.Fatalf("local refusal left a claim: held=%v rows=%d requests=%d", held, rows, calls.Load())
	}
	// At the limit the POST goes through. A malformed response must still
	// prevent a second POST, even for this same title and hash.
	rel.MagnetURL = rel.MagnetURL[:4096]
	for range 2 {
		if _, err := ix.QueueDownload(ctx, rel); !errors.Is(err, core.ErrSubmissionUncertain) || adds.Load() != 1 {
			t.Fatalf("ambiguous response: %v, adds=%d", err, adds.Load())
		}
	}
}

type streamNZBInner struct {
	fakeInner
	err error
}

func (i *streamNZBInner) FetchNZB(ctx context.Context, r core.Release) ([]byte, error) {
	if i.err != nil {
		return nil, i.err
	}
	return i.fakeInner.FetchNZB(ctx, r)
}

func TestStreamFirstNZBResumesAfterAvailableOnly(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var adds, reads atomic.Int32
	var ready atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "POST /add":
			adds.Add(1)
			fmt.Fprint(w, `{"job":{"id":"tracked","status":"queued"}}`)
		case "GET /jobs/tracked":
			reads.Add(1)
			if ready.Load() {
				fmt.Fprint(w, `{"job":{"id":"tracked","status":"completed","files":[{"id":"f","path":"Movie.mkv","size":1000000000}]}}`)
				return
			}
			fmt.Fprint(w, `{"job":{"id":"tracked","status":"downloading"}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	opts := Options{DB: store.OpenTest(t), ProviderOptions: ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()}}
	cfg := config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}
	svc := NewService(cfg, opts)
	defer svc.Close()
	inner := &inventoryInner{}
	ix := NewIndexer(inner, svc)
	ix.SetUsenetReady(func() bool { return false })
	play := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	ctx := core.WithQuickSource(play, "usenet", nil)
	rel := core.Release{ID: "nzb", IndexerID: "news", Name: "Movie", Protocol: core.ProtocolUsenet, NZBURL: "https://example.invalid", QueueTitleKey: 9, Size: 12}
	if _, err := ix.QueueUsenet(ctx, rel); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal(err)
	}
	cfg.Providers[0].Libnup.AvailableOnly = true
	svc.UpdateConfig(cfg)
	if err := ix.MissingSources(); err != nil {
		t.Errorf("read-only Usenet source lost: %v", err)
	}
	if _, err := ix.QueueUsenet(ctx, rel); !errors.Is(err, core.ErrDownloadQueued) || reads.Load() != 1 {
		t.Errorf("live claim: %v, reads=%d", err, reads.Load())
	}

	// No in-memory claims survive a restart. Only the exact saved job may be read.
	restarted := NewService(cfg, opts)
	defer restarted.Close()
	ix = NewIndexer(inner, restarted)
	ix.SetUsenetReady(func() bool { return false })
	other := rel
	other.ID = "not-tracked"
	if _, err := ix.QueueUsenet(ctx, other); !errors.Is(err, core.ErrNotAvailable) {
		t.Fatalf("new release under available-only: %v", err)
	}
	if _, err := ix.QueueUsenet(ctx, rel); !errors.Is(err, core.ErrDownloadQueued) || reads.Load() != 2 {
		t.Errorf("durable claim: %v, reads=%d", err, reads.Load())
	}
	ready.Store(true)
	raw, err := ix.FetchNZB(core.WithoutDownloadQueue(ctx), rel)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := DecodePayload(raw); err != nil || p.TorrentID != "tracked" || p.SourceProtocol != "nzb" {
		t.Fatalf("read-only resume: %+v %v", p, err)
	}
	if _, _, held := restarted.queuedFor(rel); held {
		t.Fatal("completed title still reserved")
	}
	if _, err := ix.FetchNZB(core.WithQuickSource(play, "addons", nil), rel); err == nil {
		t.Fatal("resumed NZB outside the Usenet stage")
	}
	if _, err := ix.FetchNZB(core.WithUnattendedSearch(ctx), rel); err == nil {
		t.Fatal("resumed NZB in unattended work")
	}
	other = rel
	other.IndexerID = "another"
	if _, err := ix.FetchNZB(ctx, other); err == nil {
		t.Fatal("resumed another indexer's release")
	}
	restarted.observe(restarted.active()[0], ErrAuth)
	if _, err := ix.FetchNZB(ctx, rel); !errors.Is(err, ErrAuth) {
		t.Fatalf("paused account: %v", err)
	}
	cfg.Providers[0].APIKey = "changed"
	restarted.UpdateConfig(cfg)
	if _, err := ix.FetchNZB(ctx, rel); err == nil {
		t.Fatal("resumed another account's job")
	}
	if adds.Load() != 1 || reads.Load() != 3 || inner.fetched.Load() != 1 {
		t.Fatalf("adds=%d, reads=%d, grabs=%d", adds.Load(), reads.Load(), inner.fetched.Load())
	}

	for _, mode := range []string{"normal", "no-queue", "available-only"} {
		t.Run("NNTP-ready/"+mode, func(t *testing.T) {
			provider := libnupConfig()
			provider.Libnup.AvailableOnly = mode == "available-only"
			s := NewService(config.Debrid{Providers: []config.DebridProvider{provider}}, opts)
			defer s.Close()
			descriptors := &streamNZBInner{}
			indexer := NewIndexer(descriptors, s)
			indexer.SetUsenetReady(func() bool { return true })
			playback := ctx
			if mode == "no-queue" {
				playback = core.WithoutDownloadQueue(playback)
			}
			before := reads.Load()
			for _, release := range []core.Release{other, rel} {
				if raw, err := indexer.FetchNZB(playback, release); err != nil || string(raw) != "<nzb/>" {
					t.Fatalf("native NNTP lost priority: %q, %v", raw, err)
				}
			}
			checked := rel
			checked.Target = &core.ReleaseTarget{}
			rejected := errors.New("descriptor failed policy")
			restricted := WithOriginalUsenetCheck(playback, func(context.Context, core.Release, []byte) error { return rejected })
			if _, err := indexer.FetchNZB(restricted, checked); !errors.Is(err, rejected) {
				t.Fatalf("bypassed descriptor check: %v", err)
			}
			for _, denied := range []error{context.Canceled, core.ErrUnauthorized, core.ErrPlaybackContentPolicy, core.ErrWrongContent} {
				descriptors.err = denied
				if _, err := indexer.FetchNZB(playback, rel); !errors.Is(err, denied) {
					t.Fatalf("bypassed %v: %v", denied, err)
				}
			}
			expired := errors.New("expired descriptor")
			descriptors.err = expired
			if _, err := indexer.FetchNZB(playback, other); !errors.Is(err, expired) {
				t.Fatalf("wrong indexer or lost descriptor error: %v", err)
			}
			if _, err := indexer.FetchNZB(core.WithQuickSource(play, "addons", nil), rel); !errors.Is(err, expired) {
				t.Fatalf("outside Usenet stage: %v", err)
			}
			if raw, err := indexer.FetchNZB(playback, rel); err != nil {
				t.Fatal(err)
			} else if p, err := DecodePayload(raw); err != nil || p.TorrentID != "tracked" || p.SourceProtocol != "nzb" {
				t.Fatalf("expired descriptor resume: %+v %v", p, err)
			}
			if adds.Load() != 1 || reads.Load() != before+1 {
				t.Fatalf("unexpected calls: adds=%d reads=%d", adds.Load(), reads.Load()-before)
			}
		})
	}
}

func TestStreamFirstAddonRescueSkipsDebrid(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	h, hinter := newFinishHarness(t)
	ix := NewIndexer(&gatherInner{final: []core.Release{hintRelease("rescue", 1)}}, h.svc)
	ctx := core.WithQuickSource(purposeCtx(t), "addons", nil)
	if _, err := ix.SearchRescue(ctx, finishReq); err != nil {
		t.Fatal(err)
	}
	h.svc.WaitSearchCacheHints()
	if len(hinter.searchCalls()) != 0 {
		t.Fatal("addon rescue looked up debrid before its own stage")
	}
}
