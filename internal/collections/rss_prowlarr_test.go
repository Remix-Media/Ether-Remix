package collections_test

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestRSSCollectionSharesProwlarrLimits(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "off", "PSE_INDEXER_PASSIVE": "off"})()
	for _, tc := range []struct {
		name    string
		queries int
		pause   bool
	}{
		{"rolling feed and grab limits", 20, false},  // 5% leaves one unattended query.
		{"imported source paused by 429", 100, true}, // Spare capacity, only the pause can stop the feed.
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits, grabs atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/5/download.nzb" {
					grabs.Add(1)
					fmt.Fprint(w, `<nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"><file poster="fixture" date="1" subject="fixture"><groups><group>alt.test</group></groups><segments><segment bytes="10" number="1">fixture@example.test</segment></segments></file></nzb>`)
					return
				}
				if hits.Add(1) == 1 && tc.pause {
					w.Header().Set("Retry-After", "600")
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				fmt.Fprint(w, `<rss xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel><item><title>Space.Saga.1977.FRENCH.1080p</title><newznab:attr name="tmdbid" value="101"/></item></channel></rss>`)
			}))
			defer srv.Close()

			e := newEnv(t)
			db := e.db.(*sql.DB)
			imported := config.Indexer{ID: "prowlarr-test-5", Name: "Imported feed", Enabled: true, URL: srv.URL + "/5",
				ProwlarrImport: &config.IndexerImport{QueryLimit: tc.queries, GrabLimit: 1, WindowHours: 1}}
			m := newznab.NewManager(db, []config.Indexer{imported}, newznab.Options{ProwlarrURL: srv.URL})
			defer m.Close()
			svc, err := collections.New(db, e.cat, nil, collections.WithRSSIndexers(m))
			if err != nil {
				t.Fatal(err)
			}
			raw := imported.URL + "/api?t=search&apikey=fixture"
			sp := spec("Prowlarr RSS", "movie", []core.CollectionSource{{Kind: "rss", URL: raw}})
			sp.Refresh = "hourly"
			created, err := svc.CreateSpecDeferred(e.ctx, sp)
			if err != nil {
				t.Fatal(err)
			}
			if tc.pause {
				if _, err = m.Clients()[0].ReadRSS(e.ctx); err == nil {
					t.Fatal("expected 429 on the imported indexer")
				}
			} else {
				built, err := svc.Rebuild(e.ctx, created.ID)
				if err != nil || built.ItemCount != 1 {
					t.Fatalf("first collection refresh: %+v, %v", built, err)
				}
			}
			if _, err = svc.Rebuild(e.ctx, created.ID); err == nil || hits.Load() != 1 {
				t.Fatalf("RSS refresh bypassed shared limit: hits=%d error=%v", hits.Load(), err)
			}
			id := collections.RSSSourceID(raw)
			client := svc.RSSClient(e.ctx, id)
			if client == nil {
				t.Fatal("missing RSS origin")
			}
			rel := core.Release{ID: "retained", IndexerID: id, Name: "Fixture.2024", Protocol: core.ProtocolUsenet, NZBURL: imported.URL + "/download.nzb"}
			if !tc.pause {
				if _, err = client.FetchNZB(e.ctx, rel); err != nil {
					t.Fatalf("feed query consumed grab allowance: %v", err)
				}
				rel.ID = "another"
				rel.IndexerID = imported.ID
				client = m.Clients()[0]
			}
			if _, err = client.FetchNZB(e.ctx, rel); err == nil {
				t.Fatal("grab bypassed shared limit or cooldown")
			}
			expectedGrabs := 0
			if !tc.pause {
				expectedGrabs = 1
			}
			report, err := m.Usage(e.ctx)
			if err != nil {
				t.Fatal(err)
			}
			window := report.Indexers[0].ProwlarrWindow
			if window == nil || window.Queries != 1 || window.BackgroundQueries != 1 || window.Grabs != expectedGrabs || int(grabs.Load()) != expectedGrabs {
				t.Fatalf("unexpected shared counters: %+v, HTTP grabs=%d", window, grabs.Load())
			}
		})
	}
}
