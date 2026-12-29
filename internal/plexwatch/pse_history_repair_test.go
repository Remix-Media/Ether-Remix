package plexwatch

import (
	"github.com/braedonsaunders/ether/internal/core"
	"testing"
	"time"
)

func repairFixture(t *testing.T) (*pmsHarness, *fakePMS, int64) {
	h := newPMSHarness(t)
	f, srv := h.server("repair", 100, 2)
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: 8, Interval: 5}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []int64{1, 2} {
		p, err := h.svc.loadPair(h.ctx, srv.ID, a, 0)
		if err != nil {
			t.Fatal(err)
		}
		for n, key := range []core.RatingKey{movieA, movieB, episodeE} {
			if err := h.svc.applyPMSWatch(h.ctx, p, key, []int64{101, 102, 111}[n], h.clock.Now().Add(-time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
	}
	return h, f, srv.ID
}
func TestRepairHistory(t *testing.T) {
	h, f, id := repairFixture(t)
	f.view(2, 102, h.clock.Now())
	run := func(action string, ids ...string) []RepairItem {
		t.Helper()
		rows, err := h.svc.RepairHistory(h.ctx, id, 2, RepairRequest{User: 8, Action: action, Confirm: "8", Selected: ids})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	count := func(user int64, key core.RatingKey, want int) {
		t.Helper()
		ws, err := h.st.Get(h.ctx, user, key)
		if err != nil || ws.ViewCount != want {
			t.Fatalf("watch %+v %v", ws, err)
		}
		for _, table := range []string{"state_history", "state_history_events", "state_lifetime_events"} {
			var n int
			if err := h.svc.db.QueryRow("SELECT count(*) FROM "+table+" WHERE user_id=? AND rating_key=?", user, key).Scan(&n); err != nil || n != want {
				t.Fatalf("%s %d %v", table, n, err)
			}
		}
	}
	list := run("preview")
	if len(list) != 2 || list[0].key != movieA || list[1].key != episodeE {
		t.Fatalf("%+v", list)
	}
	count(8, episodeE, 1)
	run("apply", list[1].ID)
	count(8, episodeE, 0)
	count(7, episodeE, 1)
	count(8, movieA, 1)
	count(8, movieB, 1)
	b := run("backups")
	if len(b) != 1 || b[0].Saved == 0 {
		t.Fatal(b)
	}
	run("restore", b[0].ID)
	count(8, episodeE, 1)
	if len(run("backups")) != 0 {
		t.Fatal("restore repeated")
	}
}

func TestRepairRejectsStaleOrPartialSelection(t *testing.T) {
	h, f, id := repairFixture(t)
	r := RepairRequest{User: 8, Action: "preview"}
	list, err := h.svc.RepairHistory(h.ctx, id, 2, r)
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	r.Action = "apply"
	r.Selected = []string{list[0].ID}
	reject := func() {
		t.Helper()
		if _, err := h.svc.RepairHistory(h.ctx, id, 2, r); err == nil {
			t.Fatal("accepted unsafe request")
		}
		var n int
		if err := h.svc.db.QueryRow("SELECT COUNT(*) FROM pse_history_backup").Scan(&n); err != nil || n != 0 {
			t.Fatal(n, err)
		}
	}
	reject()
	r.Confirm = "8"
	r.Selected = append(r.Selected, list[1].ID)
	f.view(2, 102, h.clock.Now())
	reject()
	r.Selected = r.Selected[:1]
	if _, err := h.svc.db.Exec("UPDATE state_watch SET view_offset_ns=5000000000,version=version+1 WHERE user_id=8 AND rating_key=?", movieA); err != nil {
		t.Fatal(err)
	}
	reject()
	r.User = 7
	r.Confirm = "7"
	reject()
}

func TestRepairBackupFailureAndNewPlayback(t *testing.T) {
	h, _, id := repairFixture(t)
	run := func(action string, ids ...string) ([]RepairItem, error) {
		return h.svc.RepairHistory(h.ctx, id, 2, RepairRequest{User: 8, Action: action, Confirm: "8", Selected: ids})
	}
	list, err := run("preview")
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	// The second backup for this viewer must fail after the first edit.
	// A temporary uniqueness rule exercises the same rollback on both databases.
	if _, err = h.svc.db.Exec(`CREATE UNIQUE INDEX fail_backup ON pse_history_backup(user_id)`); err != nil {
		t.Fatal(err)
	}
	if _, err = run("apply", list[0].ID, list[1].ID); err == nil {
		t.Fatal("missing rollback")
	}
	var saved int
	if err := h.svc.db.QueryRow(`SELECT COUNT(*) FROM pse_history_backup`).Scan(&saved); err != nil || saved != 0 {
		t.Fatalf("partial backup after rollback: count=%d err=%v", saved, err)
	}
	if _, err = h.svc.db.Exec(`DROP INDEX fail_backup`); err != nil {
		t.Fatal(err)
	}
	if rows, err := run("preview"); err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	if _, err = run("apply", list[0].ID); err != nil {
		t.Fatal(err)
	}
	backups, err := run("backups")
	if err != nil || len(backups) != 1 {
		t.Fatal(backups, err)
	}
	h.clock.Add(time.Hour)
	if err = h.st.Progress(h.ctx, 8, movieA, 20*time.Minute, time.Hour, "paused"); err != nil {
		t.Fatal(err)
	}
	if _, err = run("restore", backups[0].ID); err == nil {
		t.Fatal("overwrote a newer play")
	}
	ws, err := h.st.Get(h.ctx, 8, movieA)
	if err != nil || ws.ViewOffset != 20*time.Minute {
		t.Fatal(ws, err)
	}
}

func TestRepairReadsAllPagesAndFailsClosed(t *testing.T) {
	h, f, id := repairFixture(t)
	for n := range pmsHistoryPage {
		f.view(2, 102, h.clock.Now().Add(time.Duration(n)*time.Second))
	}
	f.view(2, 101, h.clock.Now().Add(time.Hour))
	r := RepairRequest{Action: "preview", User: 8}
	items, err := h.svc.RepairHistory(h.ctx, id, 2, r)
	if err != nil || len(items) != 1 || items[0].key != episodeE {
		t.Fatal(items, err)
	}
	f.mu.Lock()
	f.limitFor = 1
	f.mu.Unlock()
	if _, err = h.svc.RepairHistory(h.ctx, id, 2, r); err == nil {
		t.Fatal("accepted unavailable history")
	}
}

func TestRepairExpiredLeaseAndOtherServer(t *testing.T) {
	h, _, id := repairFixture(t)
	run := func(action string, ids ...string) ([]RepairItem, error) {
		return h.svc.RepairHistory(h.ctx, id, 2, RepairRequest{User: 8, Action: action, Confirm: "8", Selected: ids})
	}
	if _, err := h.svc.db.Exec("UPDATE plexwatch_pms_viewer SET lease=? WHERE user_id=8", h.clock.Now().Add(time.Minute).UnixNano()); err != nil {
		t.Fatal(err)
	}
	if _, err := run("preview"); err != ErrRepairBusy {
		t.Fatal(err)
	}
	h.clock.Add(2 * time.Minute)
	items, err := run("preview")
	if err != nil || len(items) != 3 {
		t.Fatal(items, err)
	}
	if _, err = run("apply", items[0].ID); err != nil {
		t.Fatal(err)
	}
	backups, err := run("backups")
	if err != nil || len(backups) != 1 {
		t.Fatal(backups, err)
	}
	_, other := h.server("other", 200, 0)
	if _, err = h.svc.db.Exec("INSERT INTO plexwatch_pms_viewer(server_id,account_id,user_id,direction) VALUES(?,2,8,1)", other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = run("restore", backups[0].ID); err != ErrRepairBusy {
		t.Fatal(err)
	}
	if _, err = h.svc.db.Exec("UPDATE plexwatch_pms_viewer SET direction=0 WHERE server_id=?", other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = run("restore", backups[0].ID); err != nil {
		t.Fatal(err)
	}
}
