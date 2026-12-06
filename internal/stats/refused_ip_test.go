package stats

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestRefusedEgressIPSurvivesHistory(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	svc := New(db, Options{Now: func() time.Time { return now }})
	message := "alldebrid: NO_SERVER : IP vue par le domaine API AllDebrid 203.0.113.42 (route MediaFlow, sonde 2026-12-06T14:00:00Z): Servers are not allowed"
	p := &core.PlaySession{ID: "refused", UserID: 1, ClientID: "client", Key: core.MovieKey(1), StartedAt: now, Client: core.ClientCaps{ClientIP: "192.0.2.10"}, Experience: &core.PlayExperience{Requested: true, RequestedAt: now, StartFailure: message}}
	if err = svc.Record(ctx, p, true, message); err != nil {
		t.Fatal(err)
	}
	history, err := svc.History(ctx, now.Add(-time.Second), now.Add(time.Second), 1, 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("history: %+v %v", history, err)
	}
	if !strings.Contains(history[0].Error, "IP vue par le domaine API AllDebrid 203.0.113.42") || !strings.Contains(history[0].Error, "route MediaFlow") {
		t.Fatalf("diagnostic lost: %s", history[0].Error)
	}
	if history[0].IP == nil || *history[0].IP != "192.0.2.10" {
		t.Fatal("client IP confused with egress")
	}
}
