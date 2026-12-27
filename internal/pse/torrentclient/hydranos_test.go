package torrentclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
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

func TestGuardedAddBindsEngineAndRefundsRefusal(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var compatible atomic.Bool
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
			w.Write([]byte("[]"))
		case "/api/v2/torrents/add":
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
	if err = q.AddBook(t.Context(), []byte("file"), "books", "VPN1", hashA); err != nil || adds.Load() != 2 {
		t.Fatal(err, adds.Load())
	}
}
