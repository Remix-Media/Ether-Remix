package releasedb

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/store"
)

// Exercise the actual release store, scanner worker and Jellyfin routes together.
// Reopen the worker on the same database without updating last_seen.
func TestJellyfinRechecksReactivatedReleaseSource(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS catalog_titles(key BIGINT PRIMARY KEY,title TEXT)"); err != nil {
		t.Fatal(err)
	}
	secret := strings.Repeat("x", 40)
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "off", "PSE_REQUESTS_SCANNER": "jellyfin", "PSE_REQUESTS_JELLYFIN_SECRET": secret})()
	cfg := config.Config{Indexers: []config.Indexer{{ID: "source"}}}
	indexer := New(Deps{DB: db, Config: func() config.Config { return cfg }})
	if err := indexer.Store().Save(ctx, []Release{{ID: "release", TitleKey: core.MovieKey(123), Type: core.TypeMovie, SourceID: "source", Height: 1080}}, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	var token string
	for _, enabled := range []bool{false, true, false} {
		cfg.Indexers[0].Enabled = enabled
		func() {
			svc := requests.Start(db, nil, nil, indexer.RequestIndex, indexer.RequestSources, nil, nil)
			defer svc.Close()
			if token == "" {
				w := httptest.NewRecorder()
				svc.Jellyfin(w, httptest.NewRequest("POST", requests.JellyPath+"/Users/AuthenticateByName", strings.NewReader(fmt.Sprintf(`{"Username":"remix-index","Pw":"%s"}`, secret))))
				var auth struct{ AccessToken string }
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &auth) != nil || auth.AccessToken == "" {
					t.Fatal("login failed", w.Code)
				}
				token = auth.AccessToken
			}
			deadline := time.Now().Add(4 * time.Second)
			for {
				w := httptest.NewRecorder()
				req := httptest.NewRequest("GET", requests.JellyPath+"/Items?ParentId=00000000000000000000000000000001", nil)
				req.Header.Set("Authorization", `MediaBrowser Token="`+token+`"`)
				svc.Jellyfin(w, req)
				if w.Code == 200 && strings.Contains(w.Body.String(), `"Tmdb":"123"`) == enabled {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("enabled=%t HTTP %d: %s", enabled, w.Code, w.Body)
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
	}
}
