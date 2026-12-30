package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/plextv"
)

type siloCreditsProbe struct{ *operabilityTranscoder }

func (p siloCreditsProbe) Probe(ctx context.Context, input string) (*core.MediaInfo, error) {
	info, err := p.operabilityTranscoder.Probe(ctx, input)
	if err != nil {
		return nil, err
	}
	info.Duration = 25 * time.Minute
	info.Chapters = []core.Chapter{
		{ID: 1, Title: "Episode", End: 21 * time.Minute},
		{ID: 2, Title: "End Credits", Start: 21 * time.Minute, End: info.Duration},
	}
	return info, nil
}

// An actual Silo stop carries the last sample. The receipt must acknowledge
// the player's position even when watch history records a completed episode.
func TestSiloHTTPStopDuringChapterCredits(t *testing.T) {
	ctx := t.Context()
	a := setupTestAppConfigured(t, true, Options{
		FixtureMedia:      startMedia{newLocalClientsRemoteMedia()},
		FixtureTranscoder: siloCreditsProbe{&operabilityTranscoder{max: 2}},
	}, func(c *config.Config) {
		c.Frontends = map[string]config.Frontend{"silo": {Enabled: true, Settings: map[string]any{"port": float64(0), "discovery": false}}}
		c.Markers = config.Markers{SourceOrder: []string{"chapter"}}
		for i := range c.Quality.Profiles {
			c.Quality.Profiles[i].MinSizeMBPerMin, c.Quality.Profiles[i].MaxSizeMBPerMin = 0, 0
		}
	})
	if err := a.users.SetOwner(ctx, plextv.Account{ID: 42, Username: "owner"}, "test-owner"); err != nil {
		t.Fatal(err)
	}
	w := &startWorld{App: a, t: t, server: httptest.NewServer(a.Handler()), tokens: map[string]string{}, silo: map[core.RatingKey]string{}}
	t.Cleanup(w.server.Close)
	a.frontends.start(ctx, w.server.Listener.Addr())
	t.Cleanup(a.frontends.stop)
	w.viewer = w.owner()
	grants, err := identity.NewGrants(a.db, a.users, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.tokens["silo"], err = grants.Issue(ctx, w.viewer.ID, nil, "silo", core.Device{ID: "dev-silo"})
	if err != nil {
		t.Fatal(err)
	}
	key := core.EpisodeKey(9203, 1, 1)
	w.title(core.ShowKey(key.TMDB()), "Show Drama", "Drama")
	w.title(key, "Pilot Drama", "")
	ep, err := w.catalog.StoredTitle(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	ep.Runtime = 25 * time.Minute
	if err := w.catalog.UpsertTitle(ctx, *ep, true); err != nil {
		t.Fatal(err)
	}
	w.siloPage(key)
	status, body := w.siloPlay(key)
	var start struct {
		SessionID string                                `json:"session_id"`
		Plan      struct{ Stream struct{ URL string } } `json:"playback_plan"`
	}
	if status >= 300 || json.Unmarshal([]byte(body), &start) != nil || start.SessionID == "" || start.Plan.Stream.URL == "" {
		t.Fatalf("Silo start: status=%d, session=%v, stream=%v", status, start.SessionID != "", start.Plan.Stream.URL != "")
	}
	headers := w.siloHeaders()
	headers["Range"] = "bytes=0-1023"
	if code, _ := w.call(http.MethodGet, "/silo"+start.Plan.Stream.URL, "", headers); code >= 300 {
		t.Fatalf("Silo stream: %d", code)
	}
	path := "/silo/api/v2/playback/" + start.SessionID
	sample := fmt.Sprintf(`{"installation_id":%q,"sequence":1,"position":1300,"is_paused":false}`, w.siloID)
	if code, body := w.call(http.MethodPost, path+"/progress", sample, w.siloHeaders()); code != http.StatusOK {
		t.Fatalf("Silo progress: %d %s", code, body)
	}
	if ws, err := a.state.Get(ctx, w.viewer.ID, key); err != nil || ws.ViewCount != 0 || ws.ViewOffset != 1300*time.Second {
		t.Fatalf("still playing: %+v, %v", ws, err)
	}
	stop := fmt.Sprintf(`{"installation_id":%q,"stop_id":"credits","sequence":2,"position":1301,"is_paused":false}`, w.siloID)
	status, body = w.call(http.MethodDelete, path, stop, w.siloHeaders())
	var receipt struct {
		Outcome  string
		Accepted struct{ Position int }
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &receipt) != nil || receipt.Outcome != "stopped" || receipt.Accepted.Position != 1301 {
		t.Fatalf("Silo stop: %d %s", status, body)
	}
	if ws, err := a.state.Get(ctx, w.viewer.ID, key); err != nil || ws.ViewCount != 1 || ws.ViewOffset != 0 || ws.CurrentResume() {
		t.Fatalf("stopped in closing credits: %+v, %v", ws, err)
	}
}
