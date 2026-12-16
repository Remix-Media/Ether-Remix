package debrid

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/events"
)

func TestForegroundOnlyRefusalIsNotAnAccountFailure(t *testing.T) {
	bus, rec := events.NewTestBus(t)
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{{ID: "ad-1", Kind: config.DebridAllDebrid, APIKey: "k", Enabled: true}}}, Options{Events: bus})
	account := svc.entryByID("ad-1")
	svc.emitAcquisitionFailures(context.Background(), core.Release{Name: "a"}, "", []acquisitionFailure{
		{account: account, err: core.ErrForegroundOnly},
		{account: account, err: errors.New("panne réelle")},
	})
	// Le bus est ordonné : le premier événement reçu doit être la vraie panne.
	ev := rec.WaitFor(t, events.EventProviderDebridFailed, time.Second)
	got, err := events.DecodePayload[events.ProviderDebridFailedPayload](ev)
	if err != nil {
		t.Fatal(err)
	}
	if got.Error != "panne réelle" {
		t.Fatalf("premier échec signalé : %q", got.Error)
	}
}
