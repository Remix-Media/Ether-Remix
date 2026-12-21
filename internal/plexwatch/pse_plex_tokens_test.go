package plexwatch

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

type fakePlexTV struct {
	shares       map[int64]string
	shareErr     error
	accountToken string
	accountID    int64
	serverToken  string
	owned        []PlexOwnedServer
}

func (f *fakePlexTV) OwnedServers(context.Context, string) ([]PlexOwnedServer, error) {
	return f.owned, nil
}

func (f *fakePlexTV) ShareTokens(context.Context, string, string) (map[int64]string, error) {
	return f.shares, f.shareErr
}
func (f *fakePlexTV) CreatePIN(context.Context) (int64, string, string, error) {
	return 7, "code", "https://app.plex.tv/auth", nil
}
func (f *fakePlexTV) CheckPIN(context.Context, int64, string) (string, error) {
	return f.accountToken, nil
}
func (f *fakePlexTV) AccountID(context.Context, string) (int64, error) { return f.accountID, nil }
func (f *fakePlexTV) ServerToken(context.Context, string, string) (string, error) {
	if f.serverToken == "" {
		return "", core.ErrNotFound
	}
	return f.serverToken, nil
}

func TestPMSShareTokenNeedsNoInput(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	tv := &fakePlexTV{shares: map[int64]string{2: "kid"}}
	h.svc.plexTV = tv
	got, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5})
	if err != nil {
		t.Fatalf("sending to a shared person needs no token: %v", err)
	}
	if v := got.Viewers[0]; v.TokenSource != "auto" || !v.CanSend {
		t.Fatalf("%+v", v)
	}
	f.mu.Lock()
	f.stateLocked(2, 101).ViewCount = 1
	f.mu.Unlock()
	if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 2); err != nil {
		t.Fatal(err)
	}
	h.pass()
	if !h.localWatched(movieA) {
		t.Fatal("the person's watched library was not imported with their share token")
	}
}

func TestPMSRemovedShareStopsSending(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	tv := &fakePlexTV{shares: map[int64]string{2: "kid"}}
	h.svc.plexTV = tv
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5}); err != nil {
		t.Fatal(err)
	}
	h.pass()
	tv.shares = map[int64]string{}
	h.clock.Add(pseShareTTL + time.Hour)
	f.takeWrites()
	if err := h.st.Scrobble(h.ctx, pmsViewer, movieB); err != nil {
		t.Fatal(err)
	}
	h.clock.Add(time.Hour)
	h.pass()
	if w := f.takeWrites(); len(w) != 0 {
		t.Fatalf("written without a share: %v", w)
	}
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil || got.Viewers[0].Problem != "no_share" || got.Viewers[0].Direction != 3 {
		t.Fatalf("%+v, %v", got.Viewers, err)
	}
}

func TestPMSPlexTVFailureIsNotAMissingShare(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	tv := &fakePlexTV{shares: map[int64]string{2: "kid"}}
	h.svc.plexTV = tv
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5}); err != nil {
		t.Fatal(err)
	}
	tv.shareErr = errors.New("502")
	h.clock.Add(pseShareTTL + time.Hour)
	h.pass()
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil || got.Viewers[0].Problem != "plex_tv" {
		t.Fatalf("%+v, %v", got.Viewers, err)
	}
}

func TestPMSPlexLoginAcceptsOnlyTheMappedAccount(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	tv := &fakePlexTV{}
	h.svc.plexTV = tv
	if _, err := h.svc.StartPlexLogin(h.ctx, srv.ID, 2); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("login before the match is saved: %v", err)
	}
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 2, Interval: 5}); err != nil {
		t.Fatal(err)
	}
	login, err := h.svc.StartPlexLogin(h.ctx, srv.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.FinishPlexLogin(h.ctx, srv.ID, 2, "unknown"); !errors.Is(err, ErrPMSLoginExpired) {
		t.Fatalf("unknown login: %v", err)
	}
	if done, err := h.svc.FinishPlexLogin(h.ctx, srv.ID, 2, login.ID); done || err != nil {
		t.Fatalf("pending: %v %v", done, err)
	}
	tv.accountToken, tv.accountID, tv.serverToken = "account", 3, "kid"
	if _, err := h.svc.FinishPlexLogin(h.ctx, srv.ID, 2, login.ID); !errors.Is(err, ErrPMSWrongAccount) {
		t.Fatalf("another account: %v", err)
	}
	tv.accountID, tv.serverToken = 2, ""
	if _, err := h.svc.FinishPlexLogin(h.ctx, srv.ID, 2, login.ID); !errors.Is(err, ErrPMSNoAccess) {
		t.Fatalf("no access: %v", err)
	}
	tv.serverToken = "kid"
	if done, err := h.svc.FinishPlexLogin(h.ctx, srv.ID, 2, login.ID); !done || err != nil {
		t.Fatalf("own account: %v %v", done, err)
	}
	// Aucun historique visible : le jeton reste valable, son compte est prouvé.
	got, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5})
	if err != nil || got.Viewers[0].TokenSource != "saved" {
		t.Fatalf("%+v, %v", got.Viewers, err)
	}
	h.clock.Add(time.Hour)
	h.pass()
	got, err = h.svc.Server(h.ctx, srv.ID)
	if err != nil || got.Viewers[0].Direction != 3 || got.Viewers[0].Problem != "" {
		t.Fatalf("a verified token was stopped: %+v, %v", got.Viewers, err)
	}
}

func TestPMSRecoversAnUnreachableSavedAddress(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, pmsReceive)
	f.view(1, 101, h.clock.Now())
	tls := httptest.NewTLSServer(f)
	t.Cleanup(tls.Close)
	h.svc.http = tls.Client()
	stale := "http://127.0.0.1:1"
	if _, err := h.svc.db.Exec(`UPDATE plexwatch_pms SET base_url=? WHERE id=?`, stale, srv.ID); err != nil {
		t.Fatal(err)
	}
	h.svc.plexTV = &fakePlexTV{owned: []PlexOwnedServer{{
		MachineID: "accounts",
		Name:      "accounts",
		URLs:      []string{stale, srv.URL, tls.URL},
	}}}

	h.pass()
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != tls.URL || got.Problem != "" {
		t.Fatalf("Plex address was not recovered: %+v", got)
	}
	if !h.localWatched(movieA) {
		t.Fatal("the sync did not resume after recovering the Plex address")
	}
}

func TestPMSBlockedAddressPausesTheWholeServer(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	for account, viewer := range map[int64]int64{1: pmsViewer, 2: pmsViewer + 1} {
		if _, err := h.svc.MapAccount(h.ctx, srv.ID, account, PMSMappingInput{UserID: viewer, Direction: 2, Interval: 5}); err != nil {
			t.Fatal(err)
		}
	}
	f.mu.Lock()
	f.blocked = true
	f.requests = nil
	f.mu.Unlock()
	h.clock.Add(time.Hour)
	h.pass()
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range got.Viewers {
		if v.Problem != "blocked" {
			t.Fatalf("%+v", v)
		}
	}
	f.mu.Lock()
	n := len(f.requests)
	f.mu.Unlock()
	if n > 2 {
		t.Fatalf("%d requests sent to a server that refuses Ether's address", n)
	}
	if _, err := h.svc.Accounts(h.ctx, srv.ID); !errors.Is(err, ErrPMSBlocked) {
		t.Fatalf("accounts: %v", err)
	}
	f.mu.Lock()
	f.blocked = false
	f.mu.Unlock()
	got, err = h.svc.SyncNow(h.ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range got.Viewers {
		if v.Problem != "" {
			t.Fatalf("sync now did not retry after the block was lifted: %+v", v)
		}
	}
}

// Un bannissement de l'adresse d'Ether ne prouve rien sur le jeton.
func TestPMSBlockedAddressKeepsASavedToken(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid"] = 2
	f.view(2, 111, h.clock.Now())
	token := "kid"
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 3, Interval: 5, Token: &token}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.blocked = true
	f.mu.Unlock()
	h.clock.Add(time.Hour)
	h.pass()
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v := got.Viewers[0]; v.TokenSource != "saved" || v.Direction != 3 || v.Problem != "blocked" {
		t.Fatalf("%+v", v)
	}
}

func TestPMSShareRemovedDuringAFullImport(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.view(2, 101, h.clock.Now().Add(-time.Hour)) // lecture faite pendant l'import
	h.svc.plexTV = &fakePlexTV{shares: map[int64]string{}}
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 2, Interval: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.db.Exec(`UPDATE plexwatch_pms_viewer SET in_backfill=?,in_cursor=?,next_run=0,next_allowed=0`, pmsBackfillLibrary, h.clock.Now().Add(-2*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	h.pass()
	var backfill int
	if err := h.svc.db.QueryRow(`SELECT in_backfill FROM plexwatch_pms_viewer`).Scan(&backfill); err != nil {
		t.Fatal(err)
	}
	if backfill != pmsBackfillIdle || !h.localWatched(movieA) {
		t.Fatalf("incremental history did not resume from its cursor: backfill=%d", backfill)
	}
}

func TestPMSPlexLoginSurvivesAConcurrentMappingSave(t *testing.T) {
	h := newPMSHarness(t)
	_, srv := h.server("accounts", 100, 0)
	h.svc.plexTV = &fakePlexTV{accountToken: "account", accountID: 2, serverToken: "kid"}
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 2, Interval: 5}); err != nil {
		t.Fatal(err)
	}
	sealed, err := h.svc.seal(pseVerifiedToken+"kid", "accounts", "account", "2")
	if err != nil {
		t.Fatal(err)
	}
	// La connexion est validée après la lecture de l'association par MapAccount,
	// avant son écriture.
	h.svc.now = func() time.Time {
		_, _ = h.svc.db.Exec(`UPDATE plexwatch_pms_viewer SET token=? WHERE token=''`, sealed)
		return h.clock.Now()
	}
	got, err := h.svc.MapAccount(h.ctx, srv.ID, 2, PMSMappingInput{UserID: pmsViewer, Direction: 2, Interval: 10})
	if err != nil || got.Viewers[0].TokenSource != "saved" {
		t.Fatalf("the sign-in was overwritten: %+v, %v", got.Viewers, err)
	}
}
