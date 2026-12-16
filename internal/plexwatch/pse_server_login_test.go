package plexwatch

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPMSServerLogin(t *testing.T) {
	var withToken atomic.Int32
	identity := func(machine string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Plex-Token") != "" {
				withToken.Add(1)
			}
			w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"` + machine + `"}}`))
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	mine, other := identity("mine"), identity("other")
	h := newPMSHarness(t)
	tv := &fakePlexTV{owned: []PlexOwnedServer{{MachineID: "mine", Name: "Salon", Token: "owner-token", URLs: []string{other.URL, mine.URL}}}}
	h.svc.plexTV = tv

	if got, err := h.svc.CheckServerLogin(h.ctx, 7, "code"); err != nil || got.Done {
		t.Fatalf("pending: %+v, %v", got, err)
	}
	tv.accountToken = "account"
	got, err := h.svc.CheckServerLogin(h.ctx, 7, "code")
	if err != nil || !got.Done || len(got.Servers) != 1 || got.Servers[0].URL != mine.URL {
		t.Fatalf("%+v, %v", got, err)
	}
	if token, err := h.svc.ServerLoginToken(h.ctx, got.Session, "mine", mine.URL); err != nil || token != "owner-token" {
		t.Fatalf("own address: %q, %v", token, err)
	}
	if token, err := h.svc.ServerLoginToken(h.ctx, got.Session, "mine", other.URL); !errors.Is(err, ErrPMSDifferentServer) || token != "" {
		t.Fatalf("another server's address: %q, %v", token, err)
	}
	if _, err := h.svc.ServerLoginToken(h.ctx, "unknown", "mine", mine.URL); !errors.Is(err, ErrPMSLoginExpired) {
		t.Fatalf("unknown session: %v", err)
	}
	h.clock.Add(pseLoginTTL + time.Minute)
	if _, err := h.svc.ServerLoginToken(h.ctx, got.Session, "mine", mine.URL); !errors.Is(err, ErrPMSLoginExpired) {
		t.Fatalf("expired session: %v", err)
	}
	if withToken.Load() != 0 {
		t.Fatal("a token was sent while looking for the server's address")
	}
}
