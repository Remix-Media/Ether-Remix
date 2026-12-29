package debrid

import (
	"context"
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
	"github.com/braedonsaunders/ether/internal/store"
)

func TestADPlaybackOnly(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v4/link/unlock" {
			t.Errorf("unexpected %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"status":"success","data":{"link":"https://cdn.invalid/movie","filesize":100000000}}`)
	}))
	defer srv.Close()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{{ID: "ad", Kind: "alldebrid", Enabled: true, APIKey: testKey}}}, Options{DB: db, ProviderOptions: fastOpts(srv.URL)})
	defer svc.Close()
	idx := NewIndexer(nil, svc)
	r := core.Release{ID: "alko:test", Name: "Movie.mkv", Size: 100000000, Protocol: core.ProtocolHTTP, StreamDebrid: "alldebrid", StreamURL: "https://alldebrid.com/f/verified", StreamOnDemand: true, DebridCached: []string{"alldebrid"}}
	ctx := t.Context()
	play := core.WithExplicitPlay(ctx)
	warm, _ := core.WithSpeculative(play)
	for _, c := range []context.Context{ctx, warm, core.WithOnDemandStreamsForAvailability(play), core.WithIndexerPurpose(play, core.IndexerPurposeDetail), core.WithIndexerPurpose(ctx, core.IndexerPurposePlayback), core.WithoutOnDemandStreams(play)} {
		if _, err := idx.FetchNZB(c, r); !errors.Is(err, core.ErrForegroundOnly) {
			t.Fatalf("file %v", err)
		}
		if _, err := svc.Acquire(c, torrentRelease("movie")); !errors.Is(err, core.ErrForegroundOnly) {
			t.Fatalf("torrent %v", err)
		}
		for _, addon := range []core.Release{{StreamProvider: "AllDebrid"}, {DebridCached: []string{"alldebrid"}}, {DebridUncached: []string{"alldebrid"}}} {
			if _, err := svc.DirectPayload(c, addon); !errors.Is(err, core.ErrForegroundOnly) {
				t.Fatalf("addon %v", err)
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatal("unexpected background requests")
	}
	data, err := idx.FetchNZB(core.WithPlaybackDelivery(ctx), r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = idx.FetchNZB(play, r); err != nil || calls.Load() != 1 {
		t.Fatalf("reuse %v calls %d", err, calls.Load())
	}
	p, err := DecodePayload(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Refresh(warm, p, true); !errors.Is(err, core.ErrForegroundOnly) {
		t.Fatalf("refresh %v", err)
	}
	for range 2 {
		b := svc.adBody(p, io.NopCloser(strings.NewReader("x")))
		if _, err = io.ReadAll(b); err != nil {
			t.Fatal(err)
		}
		b.Close()
	}
	a := svc.Stats()[0].API
	if a.LinksGenerated != 1 || a.LinksUsed != 1 || a.LinksAbandoned != 0 || calls.Load() != 1 {
		t.Fatalf("%+v calls=%d", a, calls.Load())
	}
}

// Signale le moment où le second appel attend le premier.
type adWaitContext struct {
	context.Context
	waiting chan struct{}
}

func (c adWaitContext) Done() <-chan struct{} {
	select {
	case c.waiting <- struct{}{}:
	default:
	}
	return c.Context.Done()
}

func TestADSharedUnlockAndExpiry(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		fmt.Fprint(w, `{"status":"success","data":{"link":"https://cdn.invalid/a"}}`)
	}))
	defer srv.Close()
	clk := newClock()
	opts := fastOpts(srv.URL)
	opts.Now = clk.now
	opts.paces = &accountPaces{}
	one, two := newAllDebrid(testKey, opts), newAllDebrid(testKey, opts)
	ctx := core.WithExplicitPlay(t.Context())
	h := Handle{Link: "https://alldebrid.com/f/a"}
	done := make(chan error, 2)
	go func() { _, err := one.Link(ctx, h); done <- err }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("missing unlock")
	}
	waiting := make(chan struct{}, 1)
	go func() { _, err := two.unlock(adWaitContext{ctx, waiting}, h.Link); done <- err }()
	select {
	case <-waiting:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("second request did not join")
	}
	close(release)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	clk.add(allDebridLinkTTL)
	st := two.pace.apiStats()
	if st.LinksAbandoned != 1 || st.LinksGenerated != 1 || st.LinksUsed != 0 || calls.Load() != 1 {
		t.Fatalf("%+v", st)
	}
}

func TestADPacingAndRefusal(t *testing.T) {
	p := newAllDebrid(testKey, ProviderOptions{})
	now := time.Now()
	if p.pace.reserveADRequest(now) != 0 || p.pace.reserveADRequest(now) != 125*time.Millisecond {
		t.Fatal("add and read must share spacing")
	}
	for _, status := range []int{429, 503} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(status)
		}))
		p = newAllDebrid(testKey, fastOpts(srv.URL))
		_, err := p.Account(t.Context())
		srv.Close()
		if !errors.Is(err, ErrRateLimited) || time.Until(p.pace.retryAt()) < 25*time.Second || p.pace.apiStats().Limited != 1 {
			t.Fatalf("%d: %v %+v", status, err, p.pace.apiStats())
		}
	}
}

func TestADKeepMarkAloneCannotUnlock(t *testing.T) {
	p := newAllDebrid(testKey, fastOpts("http://127.0.0.1:0"))
	ctx := core.WithKeepAdd(t.Context())
	other := newAllDebrid("different", fastOpts("http://127.0.0.1:0"))
	foreign := context.WithValue(ctx, keepTicketKey{}, &keepTicket{pacer: other.pace})
	for _, c := range []context.Context{ctx, foreign, core.WithKeptBackground(t.Context())} {
		_, err := p.Link(c, Handle{TorrentID: "123", Link: "https://alldebrid.com/f/film"})
		if !errors.Is(err, core.ErrForegroundOnly) {
			t.Fatalf("unexpected authorization: %v", err)
		}
	}
}
