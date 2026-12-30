package backup

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

func markRemixRefresh(t *testing.T, s *Service, now time.Time) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), `UPDATE backup_settings SET last_run=?,remix_refresh_at=? WHERE id=1`,
		now.Add(-time.Hour).Unix(), now.Unix()); err != nil {
		t.Fatal(err)
	}
}

func TestRemixBackupRefreshManual(t *testing.T) {
	if os.Getenv(store.TestPostgresEnv) == "" {
		t.Skip("set " + store.TestPostgresEnv + " to run PostgreSQL tests")
	}
	ctx := t.Context()
	s := standalone(t)
	defer s.Close()
	v, err := s.Settings(ctx)
	if err != nil || v.LastRun != 0 || v.RemixRefreshAt != 0 {
		t.Fatalf("fresh installation: %+v, err=%v", v, err)
	}
	v.IntervalHours = 0
	if err := s.Configure(ctx, v); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	markRemixRefresh(t, s, now)
	if ran, err := s.runScheduled(ctx, now, &retryState{}); err != nil || ran {
		t.Fatalf("disabled schedule ran=%v, err=%v", ran, err)
	}
	v, err = s.Settings(ctx)
	if err != nil || v.RemixRefreshAt != now.Unix() || v.LastRun != now.Add(-time.Hour).Unix() {
		t.Fatalf("disabled schedule changed the request: %+v, err=%v", v, err)
	}
	manual, err := s.Create(ctx)
	if err != nil {
		t.Fatal(err)
	}
	v, err = s.Settings(ctx)
	if err != nil || v.IntervalHours != 0 || v.RemixRefreshAt != 0 || v.LastRun <= now.Add(-time.Hour).Unix() {
		t.Fatalf("manual backup: %+v, err=%v", v, err)
	}
	v.IntervalHours = 24
	if err := s.Configure(ctx, v); err != nil {
		t.Fatal(err)
	}
	if ran, err := s.runScheduled(ctx, time.Now(), &retryState{}); err != nil || ran {
		t.Fatalf("resumed schedule ran=%v, err=%v", ran, err)
	}
	if files, err := s.List(); err != nil || len(files) != 1 || files[0].Name != manual.Name {
		t.Fatalf("manual backup files: %+v, err=%v", files, err)
	}
}

func TestRemixBackupRefreshShared(t *testing.T) {
	if os.Getenv(store.TestPostgresEnv) == "" {
		t.Skip("set " + store.TestPostgresEnv + " to run PostgreSQL tests")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	a, b := clusterNodes(t)
	dir := t.TempDir()
	if err := a.Configure(ctx, Settings{IntervalHours: 24, Retain: 2, SharedDir: dir, SkipVault: true}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	markRemixRefresh(t, a, now)

	// Hold the publication lock until both leaders have read the pending request.
	unlock, err := store.SessionLock(ctx, a.db, backupLocationLock(*a.clusterNode(), dir, true))
	if err != nil || unlock == nil {
		t.Fatalf("refresh lock unavailable: %v", err)
	}
	nodes := []*Service{a, b}
	var workers sync.WaitGroup
	var ran [2]bool
	for i, s := range nodes {
		job, stats := store.WithQueryStats(ctx)
		workers.Go(func() {
			ok, err := s.runScheduled(job, now, &retryState{})
			if err != nil {
				t.Errorf("leader %d: %v", i, err)
			}
			ran[i] = ok
		})
		for stats.Rows() == 0 && ctx.Err() == nil {
			time.Sleep(time.Millisecond)
		}
	}
	unlock()
	workers.Wait()
	if ran[0] == ran[1] {
		t.Fatalf("expected one refresh, ran=%v", ran)
	}
	if ran[1] {
		a, b = b, a
	}
	files, err := listArchives(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("shared archives: %+v, err=%v", files, err)
	}
	list, err := b.Snapshots(ctx)
	if err != nil || len(list) != 1 || list[0].Name != files[0].Name || !list[0].Shared || list[0].NodeID != a.clusterNode().ID {
		t.Fatalf("other leader's view: %+v, err=%v", list, err)
	}
	if ran, err := b.runScheduled(ctx, now.Add(25*time.Hour), &retryState{}); err != nil || !ran {
		t.Fatalf("next scheduled backup ran=%v, err=%v", ran, err)
	}
	list, err = a.Snapshots(ctx)
	if err != nil || len(list) != 2 || list[0].NodeID != b.clusterNode().ID || !list[0].Shared {
		t.Fatalf("after handover: %+v, err=%v", list, err)
	}
}

// A manual snapshot includes On Air assets even if scheduled copies omit
// them. A competing leader completing the refresh cannot replace that request.
func TestRemixBackupManualDuringRefresh(t *testing.T) {
	if os.Getenv(store.TestPostgresEnv) == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	a, b := clusterNodes(t)
	dir := t.TempDir()
	if err := a.Configure(ctx, Settings{IntervalHours: 24, Retain: 2, SharedDir: dir, SkipOnAirMedia: true, SkipVault: true}); err != nil {
		t.Fatal(err)
	}
	markRemixRefresh(t, a, time.Now())
	started, release := make(chan struct{}), make(chan struct{})
	a.SetOnAirMedia(OnAirMedia{List: func(ctx context.Context, _ *sql.DB) ([]string, error) {
		close(started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, nil
		}
	}})
	b.SetOnAirMedia(OnAirMedia{})
	result := make(chan error, 1)
	go func() { _, err := a.Create(ctx); result <- err }()
	select {
	case <-started:
	case err := <-result:
		t.Fatalf("manual request never reached media capture: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	ran, err := b.runScheduled(ctx, time.Now(), &retryState{})
	close(release)
	if manual := <-result; manual != nil || err != nil || !ran {
		t.Fatalf("manual=%v scheduled=%v ran=%v", manual, err, ran)
	}
	snaps, err := a.Snapshots(ctx)
	if err != nil || len(snaps) != 2 {
		t.Fatalf("snapshots=%+v err=%v", snaps, err)
	}
	for _, snap := range snaps {
		staged, err := a.StageSnapshot(ctx, snap.Name)
		if err != nil || staged.OnAirSkipped != (snap.NodeID == b.clusterNode().ID) {
			t.Fatalf("wrong media policy: %+v %v", staged, err)
		}
	}
}

func TestRemixBackupBeforeResetStaysLocal(t *testing.T) {
	if os.Getenv(store.TestPostgresEnv) == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := t.Context()
	a, _ := clusterNodes(t)
	shared := t.TempDir()
	if err := a.Configure(ctx, Settings{IntervalHours: 24, Retain: 1, SharedDir: shared}); err != nil {
		t.Fatal(err)
	}
	markRemixRefresh(t, a, time.Now())
	snap, err := a.createFreshSnapshot(ctx)
	if err != nil || snap.Shared {
		t.Fatalf("reset snapshot=%+v %v", snap, err)
	}
	local, err := a.List()
	if err != nil || len(local) != 1 || local[0].Name != snap.Name {
		t.Fatalf("local snapshots=%+v %v", local, err)
	}
	if files, err := listArchives(shared); err != nil || len(files) != 0 {
		t.Fatalf("shared snapshots=%+v %v", files, err)
	}
}
