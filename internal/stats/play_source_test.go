package stats

import (
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
	"testing"
	"time"
)

func TestHistoryPreservesOpenedSource(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	svc := New(db, Options{Now: func() time.Time { return now }})
	defer svc.Close(ctx)
	p := &core.PlaySession{ID: "source", UserID: 7, Key: 99, Username: "Sam", TitleName: "Movie", StartedAt: now, BytesServed: 10 << 20, SourceIndexer: "Indexer", Origin: "Real-Debrid"}
	if err := svc.Record(ctx, p, false, ""); err != nil {
		t.Fatal(err)
	}
	// A real source change must survive closing and history reload.
	p.SourceIndexer, p.Origin = "Other indexer", "AllDebrid"
	if err := svc.Record(ctx, p, true, ""); err != nil {
		t.Fatal(err)
	}
	plays, err := svc.History(ctx, now.Add(-time.Hour), now.Add(time.Hour), 7, 10)
	if err != nil || len(plays) != 1 {
		t.Fatalf("history: %+v %v", plays, err)
	}
	if plays[0].SourceIndexer != "Other indexer" || plays[0].Origin != "AllDebrid" {
		t.Fatal(plays[0])
	}
}
