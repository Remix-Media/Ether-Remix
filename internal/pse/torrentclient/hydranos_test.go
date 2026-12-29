package torrentclient

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestHydranosKeyAndOperations(t *testing.T) {
	f := &fakeQB{torrents: []map[string]any{{"hash": hashA, "name": "Film", "category": "remix", "progress": 1.0, "state": "stalledUP", "save_path": "/downloads", "tags": "remix-xseed"}}}
	handler := f.handler(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.Query().Get("apikey") != "" || r.URL.User != nil {
			t.Error("clé dans un emplacement incorrect")
		}
		if r.Header.Get("X-Api-Key") != "hydra-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/qb/api/v2/auth/login" {
			t.Error("login inutile avec clé")
		}
		if r.URL.Path == "/qb/api/v2/app/defaultSavePath" {
			_, _ = w.Write([]byte("/downloads"))
			return
		}
		r.AddCookie(&http.Cookie{Name: "SID", Value: "ok"})
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c := ClientConf{N: 2, Kind: "hydranos", URL: srv.URL + "/qb", Key: "hydra-test"}
	q, err := c.NewClient(srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if q.Kind() != "hydranos" || c.Label() != "Client 2 (Hydranos)" {
		t.Fatal("identité Hydranos perdue")
	}
	ctx := t.Context()
	if _, err = q.Version(ctx); err != nil {
		t.Fatal(err)
	}
	if err = q.Add(ctx, AddOptions{Magnet: "magnet:?xt=urn:btih:" + hashA, Category: "remix", SavePath: "/downloads", Ratio: 2, SeedTime: 72 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	if got := f.added[0]; got.Get("ratioLimit") != "2.00" || got.Get("seedingTimeLimit") != "4320" || got.Get("category") != "remix" {
		t.Fatalf("limites perdues: %v", got)
	}
	tr, err := q.Get(ctx, hashA)
	if err != nil || tr == nil || !tr.Done || !tr.Notified {
		t.Fatalf("torrent: %v %v", tr, err)
	}
	files, err := q.Files(ctx, *tr)
	if err != nil || len(files) != 2 || files[0].Path != "/downloads/Film.2024/Film.2024.mkv" {
		t.Fatalf("fichiers: %v %v", files, err)
	}
	if ts, err := q.List(ctx, "remix"); err != nil || len(ts) != 1 {
		t.Fatalf("liste: %v %v", ts, err)
	}
	if ts, err := q.Lookup(ctx, []string{hashA}); err != nil || len(ts) != 1 {
		t.Fatalf("recherche: %v %v", ts, err)
	}
	if err = q.MarkNotified(ctx, hashA); err != nil {
		t.Fatal(err)
	}
	if dir, err := q.DefaultDir(ctx); err != nil || dir != "/downloads" {
		t.Fatalf("dossier: %s %v", dir, err)
	}
	bad, _ := NewHydranos(srv.URL+"/qb", "wrong", srv.Client())
	if _, err = bad.Version(ctx); !errors.Is(err, ErrAuth) {
		t.Fatalf("auth: %v", err)
	}
}

func TestHydranosSessionAndSettings(t *testing.T) {
	f := &fakeQB{}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	u, _ := url.Parse(srv.URL + "/qb")
	u.User = url.UserPassword("admin", "secret")
	for n := 1; n <= MaxClients; n++ {
		t.Setenv(prefix(n)+"CLIENT", "hydranos")
		t.Setenv(prefix(n)+"URL", u.String())
		t.Setenv(prefix(n)+"KEY", "")
		c, ok := loadClient(n)
		if !ok || c.Kind != "hydranos" {
			t.Fatalf("client %d: %+v", n, c)
		}
		q, err := c.NewClient(srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = q.Version(t.Context()); err != nil {
			t.Fatal(err)
		}
		f.mu.Lock()
		f.expire = true
		f.mu.Unlock()
		if _, err = q.Version(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if f.logins != 6 {
		t.Fatalf("sessions: %d", f.logins)
	}
}

func TestHydranosDoesNotForwardKeyAcrossOrigins(t *testing.T) {
	reached := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer source.Close()
	q, _ := NewHydranos(source.URL, "private-key", source.Client())
	if _, err := q.Version(t.Context()); err == nil {
		t.Fatal("redirection acceptée")
	}
	if reached {
		t.Fatal("clé transférée vers une autre origine")
	}
}

func TestHydranosRejectsDirectFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status":
			w.Write([]byte(`{"version":"4.10.0"}`))
		case "/api/categories":
			w.Write([]byte(`[{"name":"Remix Ebooks","targets":["VPN1"]},{"name":"Direct","targets":["hoard"]}]`))
		case "/api/engines":
			w.Write([]byte(`[{"id":"VPN1","bind_interface":"hgvpn1","listening":true}]`))
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	defer server.Close()
	q, err := NewHydranos(server.URL, "test", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if q.VerifyTarget(t.Context(), "Remix Ebooks", "VPN1") != nil || q.VerifyTarget(t.Context(), "Direct", "VPN1") == nil || q.VerifyTarget(t.Context(), "Unknown", "VPN1") == nil {
		t.Fatal("engine selection")
	}
}

func TestHydranosExistingCopyRequiresVPN1(t *testing.T) {
	for _, tc := range []struct {
		name, copies string
		verified     bool
	}{
		{"VPN1", `[{"engine":"VPN1"}]`, true},
		{"direct", `[{"engine":"hoard"}]`, false},
		{"also direct", `[{"engine":"VPN1"},{"engine":"hoard"}]`, false},
		{"absent", `[]`, false},
		{"different hash", `[{"engine":"VPN1"}]`, false},
		{"missing API", "", false},
		{"partial", `[{"engine":"VPN1"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Header.Get("X-Api-Key") != "fixture" {
					t.Error("expected authenticated read only")
				}
				switch r.URL.Path {
				case "/api/status":
					fmt.Fprint(w, `{"version":"4.10.0"}`)
				case "/api/categories":
					fmt.Fprint(w, `[{"name":"books","targets":["VPN1"]}]`)
				case "/api/engines":
					fmt.Fprint(w, `[{"id":"VPN1","bind_interface":"hgvpn1","listening":true}]`)
				case "/api/v2/torrents/info":
					fmt.Fprintf(w, `[{"hash":%q,"category":"books","progress":0.2}]`, hashA)
				case "/api/torrents/" + hashA + "/limits":
					if r.URL.RawQuery != "" {
						t.Error("filter would hide copies on other engines")
					}
					if tc.copies == "" {
						http.NotFound(w, r)
						return
					}
					h := hashA
					if tc.name == "different hash" {
						h = "a" + hashA[1:]
					}
					fmt.Fprintf(w, `{"info_hash":%q,"copies":%s}`, h, tc.copies)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			q, err := NewHydranos(server.URL, "fixture", server.Client())
			if err != nil {
				t.Fatal(err)
			}
			if err := q.AddBook(t.Context(), []byte("book"), "books", "VPN1", hashA); (err == nil) != tc.verified {
				t.Errorf("existing book: %v", err)
			}
			p := &Provider{Settings: Settings{Category: "books"}, Slots: []*Slot{{Client: q}}}
			found, err := p.FindStorageFallback(t.Context(), hashA, q.fallbackTarget("books"))
			if found != tc.verified || (found && err != nil) {
				t.Errorf("video receipt: found=%v err=%v", found, err)
			}
		})
	}
}

func TestGuardedAddBindsEngineAndRefundsRefusal(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var compatible, visible, direct atomic.Bool
	var adds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status":
			if !compatible.Load() {
				w.Write([]byte(`{"version":"4.9.2"}`))
			} else {
				w.Write([]byte(`{"version":"4.10.0"}`))
			}
		case "/api/categories":
			w.Write([]byte(`[{"name":"books","targets":["VPN1"]}]`))
		case "/api/engines":
			w.Write([]byte(`[{"id":"VPN1","bind_interface":"hgvpn1","listening":true}]`))
		case "/api/v2/torrents/info":
			if visible.Load() {
				fmt.Fprintf(w, `[{"hash":%q,"category":"books"}]`, hashA)
			} else {
				w.Write([]byte("[]"))
			}
		case "/api/torrents/" + hashA + "/limits":
			engine := "VPN1"
			if direct.Load() {
				engine = "hoard"
			}
			fmt.Fprintf(w, `{"info_hash":%q,"copies":[{"engine":%q}]}`, hashA, engine)
		case "/api/v2/torrents/add":
			visible.Store(true)
			if r.ParseMultipartForm(1<<20) != nil || r.FormValue("engine") != "VPN1" || r.FormValue("category") != "books" {
				t.Error("missing engine or category")
			}
			adds.Add(1)
			w.Write([]byte("Ok."))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	q, err := NewHydranos(server.URL, "test", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{Settings: Settings{MaxPerDay: 1, Category: "books"}, Slots: []*Slot{{Client: &fakeClient{}, freeAt: time.Now()}, {Client: q, freeAt: time.Now()}}}
	if err = p.add(t.Context(), hashA, "magnet", false); !errors.Is(err, core.ErrDownloadRefused) || p.added != 0 || len(p.addedSet) != 0 || adds.Load() != 0 {
		t.Fatal(err, p.added, adds.Load())
	}
	compatible.Store(true)
	if err = p.add(t.Context(), hashA, "magnet", false); !errors.Is(err, core.ErrDownloadQueued) || p.added != 1 || adds.Load() != 1 {
		t.Fatal(err, p.added, adds.Load())
	}
	visible.Store(false)
	if err = q.AddBook(t.Context(), []byte("file"), "books", "VPN1", hashA); err != nil || adds.Load() != 2 {
		t.Fatal(err, adds.Load())
	}
	visible.Store(false)
	direct.Store(true)
	if err = q.AddBook(t.Context(), []byte("file"), "books", "VPN1", hashA); !errors.Is(err, core.ErrSubmissionUncertain) || adds.Load() != 3 {
		t.Fatal("duplicate reported as success", err, adds.Load())
	}
}

func TestGuardedAddRefundsOnlyBeforeClientCall(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	db := store.OpenTest(t)
	var checks, adds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			fmt.Fprint(w, `{"storage":{"total":100,"used":100}}`)
		case "/api/v2/torrents/info":
			fmt.Fprint(w, "[]")
		case "/api/status":
			fmt.Fprint(w, `{"version":"4.10.0"}`)
		case "/api/categories":
			fmt.Fprint(w, `[{"name":"books","targets":["VPN1"]}]`)
		case "/api/engines":
			// A second node takes the title after the storage refusal but
			// before the local client can submit. Only the first job has an ID.
			if title := checks.Add(1); title <= 2 {
				key := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("title|%d", title))))
				remote := ""
				if title == 1 {
					remote = "queued"
				}
				if _, err := db.Exec(`INSERT INTO libnup_jobs(account,release_key,title_key,remote_id,metadata,snapshot,created_at)
					VALUES('other',?,?,?,'{}','{}',1)`, key, key, remote); err != nil {
					t.Error(err)
				}
			}
			fmt.Fprint(w, `[{"id":"VPN1","bind_interface":"hgvpn1","listening":true}]`)
		case "/api/v2/torrents/add":
			adds.Add(1)
			w.WriteHeader(http.StatusBadGateway)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	q, err := NewHydranos(server.URL, "fixture", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{Settings: Settings{Download: true, MaxPerDay: 1, Category: "books"}, Slots: []*Slot{{Client: q, freeAt: time.Now()}}}
	cfg := config.DebridProvider{ID: "ln", Kind: "libnup", APIKey: "fixture", Enabled: true, Libnup: config.LibnupOptions{Torrent: true}}
	svc := debrid.NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, debrid.Options{
		DB: db, ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()},
	})
	defer svc.Close()
	svc.RegisterPluginProvider(ProviderID, "Hydranos", p)
	indexer := debrid.NewIndexer(&debrid.Indexer{}, svc)
	play := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	ctx := core.WithQuickSource(play, "torrent", nil)
	for i, tc := range []struct {
		want error
		cost int
	}{
		{core.ErrDownloadQueued, 0},
		{core.ErrSubmissionUncertain, 0},
		{core.ErrSubmissionUncertain, 1},
	} {
		rel := core.Release{ID: fmt.Sprint(i), QueueTitleKey: core.RatingKey(i + 1), Protocol: core.ProtocolTorrent, InfoHash: fmt.Sprintf("%040x", i+1), Size: 12}
		_, err := indexer.QueueDownload(ctx, rel)
		if !errors.Is(err, tc.want) || p.added != tc.cost || len(p.addedSet) != tc.cost || int(adds.Load()) != tc.cost {
			t.Fatalf("title %d: error=%v quota=%d hashes=%d posts=%d", i+1, err, p.added, len(p.addedSet), adds.Load())
		}
	}
}

func TestStorageFallbackFollowsLaterVerifiedSlot(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	db := store.OpenTest(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			fmt.Fprint(w, `{"storage":{"total":100,"used":100}}`)
		case "/api/v2/torrents/info":
			fmt.Fprintf(w, `[{"hash":"%s","category":"books","progress":0.2,"state":"downloading"}]`, hashA)
		case "/api/status":
			fmt.Fprint(w, `{"version":"4.10.0"}`)
		case "/api/categories":
			fmt.Fprint(w, `[{"name":"books","targets":["VPN1"]}]`)
		case "/api/engines":
			fmt.Fprintf(w, `[{"id":"VPN1","bind_interface":"hgvpn1","listening":%t}]`, r.Header.Get("X-Api-Key") != "offline")
		case "/api/torrents/" + hashA + "/limits":
			engine := "hoard"
			if r.Header.Get("X-Api-Key") == "ready" {
				engine = "VPN1"
			}
			fmt.Fprintf(w, `{"info_hash":%q,"copies":[{"engine":%q}]}`, hashA, engine)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	p := &Provider{Settings: Settings{Download: true, Category: "books"}}
	var target string
	for _, key := range []string{"offline", "direct", "ready"} {
		q, err := NewHydranos(server.URL, key, server.Client())
		if err != nil {
			t.Fatal(err)
		}
		p.Slots = append(p.Slots, &Slot{Client: q})
		target = q.fallbackTarget(p.Settings.Category)
	}
	cfg := config.DebridProvider{ID: "ln", Kind: "libnup", APIKey: "fixture", Enabled: true, Libnup: config.LibnupOptions{Torrent: true}}
	svc := debrid.NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, debrid.Options{
		DB: db, ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()},
	})
	defer svc.Close()
	svc.RegisterPluginProvider(ProviderID, "Hydranos", p)
	indexer := debrid.NewIndexer(&debrid.Indexer{}, svc)
	play := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	ctx := core.WithQuickSource(play, "torrent", nil)
	rel := core.Release{ID: "book", QueueTitleKey: 1, Protocol: core.ProtocolTorrent, InfoHash: hashA, Size: 12}
	if _, err := indexer.QueueDownload(ctx, rel); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatalf("pending on second client: %v", err)
	}
	var saved string
	if err := db.QueryRow("SELECT destination FROM debrid_storage_fallbacks WHERE info_hash=? AND confirmed_until>0", hashA).Scan(&saved); err != nil || saved != target || p.added != 0 {
		t.Fatalf("pending torrent receipt: err=%v target matches=%v quota=%d", err, saved == target, p.added)
	}
}

func TestHydranosCancellationBeforeDispatch(t *testing.T) {
	for _, stage := range []string{"before", "dial", "received"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				posts.Add(1)
				cancel()
				w.WriteHeader(http.StatusBadGateway)
			}))
			defer server.Close()
			client := server.Client()
			switch stage {
			case "before":
				cancel()
			case "dial":
				client.Transport = &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
					cancel()
					return nil, context.Canceled
				}}
			}
			q, err := NewHydranos(server.URL, "key", client)
			if err != nil {
				t.Fatal(err)
			}
			err = q.addGuarded(ctx, url.Values{"engine": {"VPN1"}, "category": {"books"}}, []byte("book"))
			if stage == "received" {
				if posts.Load() != 1 || !errors.Is(err, core.ErrSubmissionUncertain) || errors.Is(err, core.ErrNotSubmitted) {
					t.Fatalf("lost response: posts=%d err=%v", posts.Load(), err)
				}
			} else if posts.Load() != 0 || !errors.Is(err, core.ErrNotSubmitted) || !errors.Is(err, context.Canceled) || errors.Is(err, core.ErrSubmissionUncertain) {
				t.Fatalf("pre-dispatch: posts=%d err=%v", posts.Load(), err)
			}
		})
	}
}
