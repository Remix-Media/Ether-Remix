package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/auth"
	"github.com/braedonsaunders/ether/internal/cluster"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/problems"
	"github.com/braedonsaunders/ether/internal/state"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestRemixPlacedVODWork(t *testing.T) {
	for _, unattended := range []bool{false, true} {
		for _, speculative := range []bool{false, true} {
			ctx := core.WithIndexerPurpose(t.Context(), core.IndexerPurposeWarmup)
			if unattended {
				ctx = core.WithUnattendedSearch(ctx)
			}
			if speculative {
				ctx, _ = core.WithSpeculative(ctx)
			}
			encoded, err := json.Marshal(placedVODSearch{placedVODWork: vodWork(ctx)})
			if err != nil {
				t.Fatal(err)
			}
			var in placedVODSearch
			var legacy struct{ Purpose string }
			if json.Unmarshal(encoded, &in) != nil || json.Unmarshal(encoded, &legacy) != nil || legacy.Purpose != core.IndexerPurposeWarmup {
				t.Fatal(string(encoded))
			}
			if got := vodWork(in.withContext(context.Background())); got != vodWork(ctx) {
				t.Fatalf("work changed: %+v", got)
			}
		}
	}
}

func TestRemixEmptyCachePath(t *testing.T) {
	t.Chdir(t.TempDir())
	var cfg config.Config
	cfg.Cache.Dir = "   "
	new(App).validateExtraScoped(cfg, []string{"cache"})
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected cache probe: %v %v", entries, err)
	}
}

func TestRemixFirstCatalogueDue(t *testing.T) {
	cfg := config.Updates{MaintenanceStart: "02:00", MaintenanceEnd: "05:00"}
	at := func(day, hour int) time.Time { return time.Date(2026, 1, day, hour, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		now, want time.Time
		interval  time.Duration
	}{
		{at(1, 14), at(2, 2), 24 * time.Hour}, {at(1, 3), at(1, 5), 24 * time.Hour}, {at(1, 14), at(3, 14), 48 * time.Hour},
	} {
		if got := firstCatalogueDue(tc.now, tc.interval, cfg); !got.Equal(tc.want) {
			t.Errorf("due %v, want %v", got, tc.want)
		}
	}
}

func TestRemixCalendarSources(t *testing.T) {
	var c config.Config
	count := 0
	changed := calendarSourceListener(c.Catalog, func() { count++ })
	c.Catalog.HideFranchiseCollections = true
	changed(c)
	c.Catalog.TMDBDisabled = true
	changed(c)
	changed(c)
	if count != 1 {
		t.Errorf("woke %d times", count)
	}
}

func TestRemixKidsRatingAndActor(t *testing.T) {
	a := setupTestApp(t, true)
	ctx := t.Context()
	makeViewer := func(name string) int64 {
		var id int64
		if err := a.db.QueryRowContext(ctx, `INSERT INTO auth_users(username,title,active,origin,created_at,updated_at) VALUES(?,?,1,'local',1,1) RETURNING id`, name, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	parent, kid := makeViewer("RemixParent"), makeViewer("RemixChild")
	if err := a.users.RefreshViewers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.enableKids(ctx, kid, "family", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.safety.SetParents(ctx, kid, []int64{parent}, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	events := make(chan auth.ViewerEvent, 4)
	a.users.SetOnViewerEvent(func(ev auth.ViewerEvent) {
		if ev.ViewerID == kid && ev.Kind == "access_changed" {
			events <- ev
		}
	})
	portal := myKidsPortal{a: a}
	fields := map[string]json.RawMessage{"kidsAge": json.RawMessage(`"teens"`)}
	if _, err := portal.SaveKidPolicy(ctx, parent, kid, fields); err != nil {
		t.Fatal(err)
	}
	checkActor := func() {
		t.Helper()
		select {
		case ev := <-events:
			if ev.Actor != "RemixParent" {
				t.Errorf("actor = %s", ev.Actor)
			}
		case <-time.After(time.Second):
			t.Fatal("no rating event")
		}
	}
	checkActor()
	fields = map[string]json.RawMessage{"maxContentRating": json.RawMessage(`"G"`)}
	if _, err := portal.SaveKidPolicy(ctx, parent, kid, fields); err != nil {
		t.Fatal(err)
	}
	checkActor()
	snapshot, _, err := a.parentKid(ctx, parent, kid)
	if err != nil {
		t.Fatal(err)
	}
	// Force policy validation to fail after the rating was staged.
	bad := parentEdit{rating: "PG", fields: map[string]bool{"dailyMinutesSchoolDay": true}}
	bad.body.DailyMinutesSchoolDay = -1
	if _, err := a.editKids(ctx, snapshot, "", "", "RemixParent", &bad); err == nil {
		t.Fatal("invalid daily limit accepted")
	}
	select {
	case e := <-events:
		t.Fatalf("rolled-back event: %s", e.Actor)
	default:
	}
	if _, err := a.disableKids(ctx, kid, false); err != nil {
		t.Fatal(err)
	}
	requested := parentEdit{rating: "PG"}
	if _, err := a.editKids(ctx, snapshot, "", "", "RemixParent", &requested); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("stale edit: %v", err)
	}
	var rating string
	if err := a.db.QueryRowContext(ctx, `SELECT max_content_rating FROM auth_users WHERE id=?`, kid).Scan(&rating); err != nil || rating != "G" {
		t.Fatalf("rating after refusal %q: %v", rating, err)
	}
}

// Every method except Mode panics, including a network-backed Self call.
type soloWithoutAddresses struct{ cluster.Cluster }

func (soloWithoutAddresses) Mode() string { return cluster.ModeSolo }

func TestRemixConversionWithoutAddressProbe(t *testing.T) {
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer cfg.Close()
	a := &App{cfg: cfg, cluster: soloWithoutAddresses{}}
	if got := a.videoConversionOffReason(&core.User{}); !strings.Contains(got, "this server has no working converter") {
		t.Fatalf("reason %q", got)
	}
}

func TestRemixWaitingSavesRecoveryOnRestart(t *testing.T) {
	ctx := t.Context()
	db := store.OpenTest(t)
	const id = "waiting_saves_aside"
	svc := problems.New(problems.Options{DB: db})
	svc.Report(ctx, problems.Occurrence{Type: problems.TypeHealth, Subject: problems.Subject{Kind: "component", ID: id, Name: id}})
	check := func(want bool) {
		t.Helper()
		if open, err := svc.OpenWith(ctx, problems.TypeHealth, id, nil); err != nil || open != want {
			t.Fatalf("problem open %v, want %v: %v", open, want, err)
		}
	}
	check(true)
	a := &App{db: db, opts: Options{DataDir: t.TempDir()}, state: state.New(db, state.Options{PendingSQLite: true}), log: quietLog()}
	defer a.state.Close(context.WithoutCancel(ctx))
	a.replayNotebook(ctx)
	check(false)
}
