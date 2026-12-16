package plexwatch

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestPMSAccountTokenMustBelongToTheAccount(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["owner-other-device"] = 1
	f.tokens["someone-else"] = 3
	f.tokens["kid"] = 2
	f.tokens["someone-silent"] = 4
	f.view(3, 102, h.clock.Now())
	f.view(2, 111, h.clock.Now())
	for _, token := range []string{"owner-accounts", "owner-other-device", "someone-else", "someone-silent"} {
		_, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5, Token: &token})
		if !errors.Is(err, ErrPMSTokenMismatch) || !errors.Is(err, ErrPMSNeedsToken) {
			t.Fatalf("token %q: err = %v", token, err)
		}
	}
	token := "kid"
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5, Token: &token}); err != nil {
		t.Fatalf("the person's own token was refused: %v", err)
	}
}

// Une association enregistrée avant le contrôle ne doit plus rien importer du
// compte propriétaire, ni rien y écrire.
func TestPMSExistingMismatchedTokenIsStopped(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	f.view(2, 111, h.clock.Now())
	token := "kid"
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5, Token: &token}); err != nil {
		t.Fatal(err)
	}
	sealed, err := h.svc.seal("owner-accounts", "accounts", "account", strconv.Itoa(2))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.db.Exec(`UPDATE plexwatch_pms_viewer SET token=?`, sealed); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.stateLocked(1, 101).ViewCount = 1
	f.mu.Unlock()
	if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 2); err != nil {
		t.Fatal(err)
	}
	h.pass()
	if h.localWatched(movieA) {
		t.Fatal("the owner's watched library was imported for another viewer")
	}
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil || len(got.Viewers) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	v := got.Viewers[0]
	if v.Direction != pmsReceive || v.InBackfill.Running || v.Problem != "account_token" {
		t.Fatalf("mapping not stopped: %+v", v)
	}
	f.takeWrites()
	if err := h.st.Scrobble(h.ctx, pmsViewer, movieB); err != nil {
		t.Fatal(err)
	}
	h.clock.Add(24 * 60 * 60 * 1e9)
	h.pass()
	if w := f.takeWrites(); len(w) != 0 || f.watched(1, 102) {
		t.Fatalf("the viewer's watch was written to the owner's account: %v", w)
	}
}

func TestPMSOwnerMappingRefusesSomeoneElsesToken(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	f.tokens["owner-other-device"] = 1
	f.view(2, 111, h.clock.Now())
	token := "kid"
	in := PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5, Token: &token}
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 1, in); !errors.Is(err, ErrPMSTokenMismatch) {
		t.Fatalf("err = %v", err)
	}
	token = "owner-other-device"
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 1, in); err != nil {
		t.Fatalf("the owner's own token was refused: %v", err)
	}
}

func TestPMSGuardKeepsATokenReplacedDuringTheCheck(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	f.view(2, 111, h.clock.Now())
	token := "kid"
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5, Token: &token}); err != nil {
		t.Fatal(err)
	}
	p, err := h.svc.loadPair(h.ctx, srv.ID, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.tokens["owner-other-device"] = 1
	p.writeToken = "owner-other-device"
	// Le jeton enregistré est remplacé après son chargement par la passe.
	if _, err := h.svc.db.Exec(`UPDATE plexwatch_pms_viewer SET token='replaced'`); err != nil {
		t.Fatal(err)
	}
	p.inBackfill, p.inCursor = pmsBackfillRunning, 1
	if stop, err := h.svc.pseGuardAccountToken(h.ctx, p); err != nil || !stop || p.direction != 0 || p.inCursor != 1 {
		t.Fatalf("stop = %v, err = %v, direction = %d, cursor = %d", stop, err, p.direction, p.inCursor)
	}
	var direction int
	if err := h.svc.db.QueryRow(`SELECT direction FROM plexwatch_pms_viewer WHERE account_id=2`).Scan(&direction); err != nil || direction != 3 {
		t.Fatalf("direction = %d, %v", direction, err)
	}
}

func TestPMSGuardCancelsAStartedFullImport(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	f.view(2, 101, h.clock.Now().Add(-30*24*time.Hour)) // ancienne lecture
	token := "kid"
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: pmsReceive, Interval: 5, Token: &token}); err != nil {
		t.Fatal(err)
	}
	sealed, err := h.svc.seal("owner-accounts", "accounts", "account", "2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.db.Exec(`UPDATE plexwatch_pms_viewer SET token=?,in_backfill=?,in_cursor=1,in_skip=0,next_run=0,next_allowed=0`, sealed, pmsBackfillRunning); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		h.pass()
		h.clock.Add(24 * time.Hour)
	}
	if h.localWatched(movieA) {
		t.Fatal("the cancelled full import was finished by the incremental read")
	}
}
