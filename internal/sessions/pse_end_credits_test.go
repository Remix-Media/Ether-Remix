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
		{"left as credits start", core.EpisodeKey(7, 1, 1), credits, 1260, true, true},
		{"mid-credits scene", core.EpisodeKey(7, 1, 1), []frontend.Marker{creditsAt(1200, 1250), creditsAt(1300, 1500)}, 1260, true, false},
		{"early stop", core.EpisodeKey(7, 1, 1), credits, 500, true, false},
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
			var reported time.Duration
			b, err := NewBroker(BrokerDeps{SurfacePolicy: testSessionPolicy, DB: db, Events: events, Playback: playback, Progress: progress, ActiveViewer: active,
				CanPlay: func(*core.Viewer, bool, time.Time) bool { return true }, BitrateLimit: func(*core.Viewer) int { return 0 },
				OnTimeline: func(_ *core.Viewer, _ core.RatingKey, position, _ time.Duration, _ string) { reported = position },
				Lookup: func(_ context.Context, _ *core.Viewer, _ core.Device, k core.RatingKey) (*core.Title, error) {
					return &core.Title{Key: k}, nil
				},
				CreditsMarkers: func(ctx context.Context, key core.RatingKey, info core.MediaInfo) []frontend.Marker {
					if !tc.stop || tc.item.Kind() != core.KindEpisode || tc.position < 1050 || tc.position >= 1350 {
						t.Fatal("looked up credits outside the completion window")
					}
					if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > time.Second || key != tc.item || info.Duration != 1500*time.Second {
						t.Fatalf("unexpected marker request: %v %v %v", deadline, key, info.Duration)
					}
					return tc.markers
				}})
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
			if reported != time.Duration(tc.position)*time.Second {
				t.Fatalf("timeline lost actual playhead: %v", reported)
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

func TestEndCreditsWindowBoundaries(t *testing.T) {
	for _, tc := range []struct{ duration, earliest int }{
		{200, 120},   // 40% of a short episode
		{1500, 1050}, // 450 seconds
	} {
		duration := time.Duration(tc.duration) * time.Second
		for _, offset := range []int{-1, 0} {
			start := tc.earliest + offset
			_, ok := endCreditsStart([]frontend.Marker{creditsAt(start, tc.duration)}, duration)
			if ok != (offset == 0) {
				t.Errorf("duration %d, start %d: allowed=%v", tc.duration, start, ok)
			}
		}
	}
}

func TestSiloCreditsIgnoreUnreliableStops(t *testing.T) {
	b := &Broker{deps: BrokerDeps{CreditsMarkers: func(context.Context, core.RatingKey, core.MediaInfo) []frontend.Marker {
		t.Fatal("unexpected credits lookup")
		return nil
	}}}
	for _, tc := range []struct {
		protocol                                                          frontend.Protocol
		sourceError, decoderError, estimated, durationEstimated, unmapped bool
	}{
		{protocol: "plex"},
		{protocol: "silo", sourceError: true},
		{protocol: "silo", decoderError: true},
		{protocol: "silo", estimated: true},
		{protocol: "silo", durationEstimated: true},
		{protocol: "silo", unmapped: true},
	} {
		s := &brokerSession{public: frontend.Session{Protocol: tc.protocol, Item: core.EpisodeKey(7, 1, 1), ViewerID: 1}}
		source := &core.PlaySession{Key: s.public.Item, UserID: 1, Info: core.MediaInfo{Duration: 1500 * time.Second, Estimated: tc.estimated, DurationEstimated: tc.durationEstimated, UnmappedEpisodeTimeline: tc.unmapped}}
		stop := frontend.Timeline{State: "stopped", Position: 1300 * time.Second, Duration: source.Info.Duration, SourceError: tc.sourceError, DecoderError: tc.decoderError}
		if got := b.watchedPosition(t.Context(), s, source, stop); got != stop.Position {
			t.Fatalf("%+v: %v", tc, got)
		}
	}
}
