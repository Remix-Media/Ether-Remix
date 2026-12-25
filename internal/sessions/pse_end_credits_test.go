package sessions

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/state"
	"github.com/braedonsaunders/ether/internal/store"
)

func creditsAt(start, end int) frontend.Marker {
	return frontend.Marker{Type: "credits", Start: time.Duration(start) * time.Second, End: time.Duration(end) * time.Second}
}

// A 1500 s episode reaches 90 % at 1350 s; its credits start at 1260 s.
func TestSiloEpisodeLeftDuringClosingCreditsIsWatched(t *testing.T) {
	credits := []frontend.Marker{creditsAt(1260, 1500)}
	for _, tc := range []struct {
		name     string
		item     core.RatingKey
		markers  []frontend.Marker
		position float64
		stop     bool
		watched  bool
	}{
		{"left during the credits", core.EpisodeKey(7, 1, 1), credits, 1300, true, true},
		{"left before the credits", core.EpisodeKey(7, 1, 1), credits, 1200, true, false},
		{"still playing", core.EpisodeKey(7, 1, 1), credits, 1300, false, false},
		{"credits unknown", core.EpisodeKey(7, 1, 1), nil, 1300, true, false},
		{"credits unknown past 90 %", core.EpisodeKey(7, 1, 1), nil, 1400, true, true},
		{"credits early in the file", core.EpisodeKey(7, 1, 1), []frontend.Marker{creditsAt(100, 160)}, 1300, true, false},
		{"movie", core.MovieKey(7), credits, 1300, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := store.OpenTest(t)
			progress := &sampleProgress{State: state.New(db, state.Options{})}
			active := func(_ context.Context, id int64) (*core.Viewer, error) { return &core.Viewer{ID: id}, nil }
			events := NewEventBus(nil, active)
			defer events.Close()
			playback := &fakePlayback{sessions: map[string]*core.PlaySession{}, limit: 2}
			b, err := NewBroker(BrokerDeps{SurfacePolicy: testSessionPolicy, DB: db, Events: events, Playback: playback, Progress: progress, ActiveViewer: active,
				CanPlay: func(*core.Viewer, bool, time.Time) bool { return true }, BitrateLimit: func(*core.Viewer) int { return 0 },
				OnTimeline: func(*core.Viewer, core.RatingKey, time.Duration, time.Duration, string) {},
				Lookup: func(_ context.Context, _ *core.Viewer, _ core.Device, k core.RatingKey) (*core.Title, error) {
					return &core.Title{Key: k}, nil
				},
				CreditsMarkers: func(context.Context, core.RatingKey, core.MediaInfo) []frontend.Marker { return tc.markers }})
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close(ctx)
			const install = "11111111-1111-4111-8111-111111111111"
			viewer, device := &core.Viewer{ID: 1}, core.Device{ID: "tv"}
			plan, err := b.Plan(ctx, frontend.PlanRequest{Viewer: viewer, Device: device, Protocol: "silo", Item: tc.item, Intent: frontend.PlayIntent{ClientSessionID: install, Options: core.DecideOptions{DirectPlay: true}}})
			if err != nil {
				t.Fatal(err)
			}
			session, err := b.Open(ctx, frontend.OpenRequest{Viewer: viewer, Device: device, Protocol: "silo", PlanID: plan.ID})
			if err != nil {
				t.Fatal(err)
			}
			playback.mu.Lock()
			for _, p := range playback.sessions {
				p.Info.Duration, p.Info.Estimated = 1500*time.Second, false
			}
			playback.mu.Unlock()
			access := frontend.SessionAccess{Viewer: viewer, Device: device, Protocol: "silo"}
			sample := frontend.ProgressSample{InstallationID: install, Sequence: 1, PositionSeconds: tc.position, Stop: tc.stop}
			if got, err := b.ReportSample(ctx, access, session.ID, sample); err != nil || got != frontend.ReportApplied {
				t.Fatalf("report %s %v", got, err)
			}
			ws, err := progress.Get(ctx, 1, tc.item)
			if err != nil {
				t.Fatal(err)
			}
			if watched := ws.ViewCount == 1 && ws.ViewOffset == 0; watched != tc.watched {
				t.Fatalf("watched=%v, want %v (%+v)", watched, tc.watched, ws)
			}
			if !tc.watched && ws.ViewOffset != time.Duration(tc.position)*time.Second {
				t.Fatalf("resume point %v", ws.ViewOffset)
			}
		})
	}
}

func TestEndCreditsStartKeepsAMidCreditsScene(t *testing.T) {
	const length = 1500 * time.Second
	if start, ok := endCreditsStart([]frontend.Marker{creditsAt(1200, 1250), creditsAt(1300, 1500)}, length); !ok || start != 1300*time.Second {
		t.Fatalf("scene between two ranges: %v %v", start, ok)
	}
	if start, ok := endCreditsStart([]frontend.Marker{creditsAt(1200, 1250), creditsAt(1251, 1500)}, length); !ok || start != 1200*time.Second {
		t.Fatalf("touching ranges: %v %v", start, ok)
	}
	if _, ok := endCreditsStart([]frontend.Marker{creditsAt(100, 200)}, 200*time.Second); ok {
		t.Fatal("credits before the tail finish the episode")
	}
}
