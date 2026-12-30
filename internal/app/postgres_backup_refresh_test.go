package app

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/backup"
	"github.com/braedonsaunders/ether/internal/cluster"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/store"
)

// Exercise the application scheduler and a real PostgreSQL archive. The
// previous successful snapshot would normally delay the next one by a year.
func TestPostgresRemixBackupRefresh(t *testing.T) {
	ctx := t.Context()
	opts := store.Options{URL: moveTarget(t), Logger: quietLog()}
	before := store.WithMigrationCeiling(ctx, map[string]int{"remix_backup_inventory": 0})
	old, _, err := store.OpenWith(before, opts)
	if err != nil {
		t.Fatal(err)
	}
	last := time.Now().Add(-time.Hour).Unix()
	if _, err := old.ExecContext(ctx, `UPDATE backup_settings SET interval_hours=8760,retain=1,last_run=? WHERE id=1`, last); err != nil {
		old.Close()
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `INSERT INTO pse_settings(k,v) VALUES ('remix','kept');
        INSERT INTO pse_request_events(scope,at,id,event) VALUES ('local',1,42,'saved')`); err != nil {
		old.Close()
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	open := func(o store.Options) *sql.DB {
		t.Helper()
		db, _, err := store.OpenWith(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open(opts)
	dir := t.TempDir()
	cfg, err := config.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cfg.Close()
	if err := cfg.Update(func(c *config.Config) error {
		c.Updates.MaintenanceStart, c.Updates.MaintenanceEnd = "00:00", "00:00"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "backups")
	s := backup.New(db, cfg.Path(), dest, 7)
	defer s.Close()
	settings := func() backup.Settings {
		t.Helper()
		v, err := s.Settings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := settings()
	if v.RemixRefreshAt == 0 || v.LastRun != last || v.IntervalHours != 8760 || v.Retain != 1 {
		t.Fatalf("upgrade changed the schedule or missed the refresh: %+v", v)
	}
	a := &App{db: db, cfg: cfg, backups: s, log: quietLog(), cluster: cluster.NewSolo(cluster.Local{}, nil)}
	now := time.Now().Add(time.Second)
	task := maintenanceTask{id: "backup", interval: 8760 * time.Hour, allowBusy: true}
	rows, err := a.maintenanceRows(ctx, []maintenanceTask{task}, now)
	if err != nil || rows[0].NextRun == nil || rows[0].due.After(now) ||
		!task.due(now, rows[0].due, cfg.Read().Updates, 0, 0) || task.due(now, rows[0].due, cfg.Read().Updates, 1, 1) {
		t.Fatalf("wrong maintenance or playback decision: %+v %v", rows, err)
	}

	// A failed attempt leaves the request pending. No new archive is
	// created until the retry deadline, even in an open window.
	if err := os.WriteFile(dest, []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	var attempts backup.ScheduledAttempts
	retry, err := s.RunScheduled(ctx, now, &attempts)
	if err == nil || !retry.After(now) || settings() != v {
		t.Fatalf("retry %v %v", retry, err)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dest, 0700); err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(dest, "ether-20000101.tar.gz")
	if err := os.WriteFile(previous, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunScheduled(ctx, now, &attempts); err != nil || settings() != v {
		t.Fatalf("retry too soon: %v", err)
	}
	if _, err := s.RunScheduled(ctx, retry, &attempts); err != nil {
		t.Fatal(err)
	}
	if got := settings(); got.RemixRefreshAt != 0 || got.LastRun <= last || got.IntervalHours != 8760 {
		t.Fatalf("after refresh: %+v", got)
	}
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunScheduled(ctx, retry.Add(time.Hour), &attempts); err != nil {
		t.Fatal(err)
	}
	snaps, err := s.List()
	if err != nil || len(snaps) != 2 || snaps[1].Name != filepath.Base(previous) {
		t.Fatalf("snapshots: %+v %v", snaps, err)
	}
	staged, err := s.StageSnapshot(ctx, snaps[0].Name)
	if err != nil || !staged.Logical || staged.RemixIncomplete {
		t.Fatalf("staging: %+v %v", staged, err)
	}
	dump, err := os.ReadFile(filepath.Join(staged.Path, backup.LogicalDumpFile))
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Fields(store.PostgresTransferRemixTables)
	for _, name := range names {
		if !bytes.Contains(dump, []byte(`{"table":"`+name+`",`)) {
			t.Errorf("missing table section %s in the replacement backup", name)
		}
	}
	t.Logf("checked %d Remix tables in the published snapshot", len(names))
	restored := open(store.Options{URL: moveTarget(t), Logger: quietLog()})
	if ok, err := backup.ImportPending(ctx, restored, staged.Path); err != nil || !ok {
		t.Fatalf("import: %v %v", ok, err)
	}
	var count int
	if err := restored.QueryRowContext(ctx, `SELECT COUNT(*) FROM pse_settings WHERE k='remix' AND v='kept'
        AND EXISTS(SELECT 1 FROM pse_request_events WHERE event='saved')
        AND EXISTS(SELECT 1 FROM backup_settings WHERE remix_refresh_at=0)`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("restored data or marker: %d %v", count, err)
	}
	// Normal retention resumes on the following backup.
	if _, err := s.Create(ctx); err != nil {
		t.Fatal(err)
	}
	if snaps, err := s.List(); err != nil || len(snaps) != 1 {
		t.Fatalf("retention: %+v %v", snaps, err)
	}
}
