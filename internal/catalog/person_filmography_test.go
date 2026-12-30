package catalog_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// A person's page shows every row at once: the first read of a person nobody
// opened before already holds the films and the series, from one lookup.
func TestPersonPageFirstReadHoldsTheWholeFilmography(t *testing.T) {
	var lookups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/combined_credits") {
			_, _ = w.Write([]byte(`{"id":7,"name":"Person","biography":"A life."}`))
			return
		}
		lookups.Add(1)
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"id":7,"cast":[
			{"id":601,"media_type":"movie","title":"Film","release_date":"2020-01-01","popularity":50,"vote_average":8,"vote_count":5000,"original_language":"en"},
			{"id":602,"media_type":"tv","name":"Series","first_air_date":"2021-01-01","popularity":50,"vote_average":8,"vote_count":5000,"original_language":"en"}],"crew":[]}`))
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv)
	read := func(ctx context.Context, typ core.MediaType) int {
		page, err := c.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: typ, Person: 7}})
		if err != nil {
			t.Error(err)
		}
		return len(page.Items)
	}
	whole := core.WithWholeFilmography(context.Background())
	var wg sync.WaitGroup
	for _, typ := range []core.MediaType{core.TypeMovie, core.TypeShow} {
		wg.Go(func() {
			if n := read(whole, typ); n != 1 {
				t.Errorf("first read of %s: %d titles, want 1", typ, n)
			}
		})
	}
	wg.Wait()
	// The profile completes the same filmography, once a day.
	c.PersonMetadata(context.Background(), 7, false)
	c.WaitRefreshes()
	read(whole, core.TypeMovie)
	if n := lookups.Load(); n != 1 {
		t.Fatalf("%d filmography lookups, want 1", n)
	}
}

// Other pages list a person's titles without waiting for the provider.
func TestOtherBrowsesDoNotWaitForTheFilmography(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write([]byte(`{"cast":[],"crew":[]}`))
	}))
	defer srv.Close()
	defer close(release)
	c := newTestCatalog(t, srv)
	start := time.Now()
	if _, err := c.Browse(context.Background(), core.BrowseQuery{Filter: core.Filter{Type: core.TypeMovie, Person: 7}}); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("browse waited %s", took)
	}
}
