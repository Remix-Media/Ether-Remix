package debrid

import (
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPassivePreventsAccountRequests(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_PASSIVE": "on"})()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"status":"success","data":{"magnets":[]}}`)
	}))
	defer srv.Close()
	p := newAllDebrid(testKey, fastOpts(srv.URL))
	for _, purpose := range []string{core.IndexerPurposeAvailability, core.IndexerPurposeDetail, core.IndexerPurposeWarmup, core.IndexerPurposeFeed} {
		if _, err := p.loadList(core.WithIndexerPurpose(t.Context(), purpose)); err == nil {
			t.Fatalf("allowed %s", purpose)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("background network request")
	}
	if _, err := p.loadList(core.WithExplicitPlay(t.Context())); err != nil || calls.Load() != 1 {
		t.Fatalf("play: %v, calls=%d", err, calls.Load())
	}
}

func TestPassiveManualHealthCheck(t *testing.T) {
	for _, value := range []string{"1", " true ", "YES", "oui", "ON"} {
		restore := pseenv.Replace(map[string]string{"PSE_INDEXER_PASSIVE": value})
		manual := core.WithReleaseHealthCheck(t.Context())
		ok := pseenv.Passive() && !pseenv.ProtectedWork(manual) && pseenv.ProtectedWork(core.WithUnattendedSearch(manual))
		restore()
		if !ok {
			t.Errorf("unexpected health policy for %q", value)
		}
	}
}

func TestRemoteOnlyRefreshSkipsReplacedProvider(t *testing.T) {
	h := newHarness(t, 1<<20, "realdebrid", "torbox")
	h.cacheEverywhere(testHash)
	b, err := h.svc.Acquire(core.WithQuickSource(t.Context(), "debrid", nil), torrentRelease("r"))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := DecodePayload(b)
	if !p.DebridOnly || p.Provider != "realdebrid-0" {
		t.Fatal("unexpected initial provider")
	}
	e := h.svc.entryByID(p.Provider)
	e.p = &localFake{fakeProvider: h.provs[p.Provider]}
	out, err := h.svc.Refresh(t.Context(), p, true)
	if err != nil || !out.DebridOnly || out.Provider != "torbox-1" {
		t.Fatalf("provider=%s remoteOnly=%v err=%v", out.Provider, out.DebridOnly, err)
	}
}

func TestStagedPreventsDebrid(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer srv.Close()
	p := newAllDebrid(testKey, fastOpts(srv.URL))
	if _, err := p.loadList(core.WithUnattendedSearch(t.Context())); err == nil || calls.Load() != 0 {
		t.Fatal("debrid during indexing")
	}
}

func TestBookStorageCapacity(t *testing.T) {
	for _, tc := range []struct {
		total, used, size, margin int64
		want                      error
	}{
		{100, 50, 40, 10, nil},
		{100, 50, 41, 10, ErrStorageFull},
		{100, 80, 1, 10, nil},
		{100, 90, 1, 10, ErrStorageFull},
		{0, 0, 1, 0, core.ErrDownloadRefused},
		{100, 80, 0, 10, core.ErrDownloadRefused},
	} {
		if got := checkStorage(tc.total, tc.used, tc.size, tc.margin); got != tc.want {
			t.Errorf("checkStorage(%d, %d, %d, %d) = %v, want %v", tc.total, tc.used, tc.size, tc.margin, got, tc.want)
		}
	}
}
