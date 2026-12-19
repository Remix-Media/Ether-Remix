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
