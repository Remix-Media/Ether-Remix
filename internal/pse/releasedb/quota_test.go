package releasedb

import (
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestProwlarrReleaseSearchRequiresPermissionAndQuota(t *testing.T) {
	for _, staged := range []string{"on", "off"} {
		func() {
			defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": staged})()
			cfg := config.Config{Indexers: []config.Indexer{{ID: "prowlarr-one", Enabled: true, DailyLimit: 500}, {ID: "prowlarr-two", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 400, WindowHours: 24}}}}
			s := &Service{d: Deps{Config: func() config.Config { return cfg }, Settings: Settings{Enabled: true, Daily: 10}}}
			for _, ids := range [][]string{nil, {"__none__"}, {"prowlarr-one"}, {"other"}} {
				s.d.Settings.Sources = ids
				if rows := s.sources(); len(rows) != 0 {
					t.Fatal(staged, ids, rows)
				}
			}
			s.d.Settings.Sources = []string{"prowlarr-one"}
			for _, test := range []struct{ q, h, want int }{{0, 24, 0}, {10, 1, 0}, {19, 24, 0}, {20, 1, 1}, {100, 0, 0}, {100, 1, 5}, {400, 24, 10}} {
				cfg.Indexers[0].ProwlarrImport = &config.IndexerImport{QueryLimit: test.q, WindowHours: test.h}
				rows := s.sources()
				if test.want == 0 && len(rows) != 0 || test.want != 0 && (len(rows) != 1 || rows[0].id != "prowlarr-one" || rows[0].limit != test.want) {
					t.Fatal(test, rows)
				}
			}
			cfg.Prowlarr.Disabled = true
			if len(s.sources()) != 0 {
				t.Fatal("disabled Prowlarr")
			}
		}()
	}
}

func TestIndexRefundMidnight(t *testing.T) {
	e := newFreshEnv(t)
	e.now = time.Date(2026, 12, 25, 23, 59, 59, 0, time.UTC)
	src := source{id: "a", name: "A", limit: 1}
	ctx := e.s.budgetContext(e.ctx, src)
	settle, err := core.ReserveBackground(ctx, "hit", "a", 1)
	if err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(2 * time.Second)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { settle(0) })
	}
	wg.Wait()
	var old, newDay int
	for day, v := range map[string]*int{"2026-12-25": &old, "2026-12-26": &newDay} {
		if err := e.s.Store().db.QueryRowContext(e.ctx, "SELECT COALESCE(SUM(hits),0) FROM pse_index_budget WHERE source_id=? AND day=?", "a", day).Scan(v); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("never sent request crossing midnight. previous budget spent=%d, new day spent=%d", old, newDay)
	if old != 0 || newDay != 0 {
		t.Fatalf("refund on incorrect UTC day")
	}
	if err := core.SpendBackground(ctx, "hit", "a", 1); err != nil {
		t.Fatal(err)
	}
	if err := core.SpendBackground(ctx, "hit", "a", 1); err != core.ErrBudgetExhausted {
		t.Fatal("day exceeded", err)
	}
}

func TestSharedIndexBudgetLastUnit(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	var db *sql.DB
	if os.Getenv(store.TestPostgresEnv) != "" {
		db = store.OpenTest(t)
	} else {
		// In-memory SQLite uses one connection and serializes the whole test.
		var err error
		db, err = store.Open(ctx, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
	}
	db.SetMaxOpenConns(4)
	st := NewStore(db)
	day := now.UTC().Format(time.DateOnly)
	if _, err := db.ExecContext(ctx, "INSERT INTO pse_index_budget(day,source_id,hits) VALUES(?,?,-1)", day, "a"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, -1, 4, 2} {
		ok, err := st.spend(ctx, "a", n, 3, now)
		if err != nil || ok != (n == 2) {
			t.Fatalf("spend(%d) = %v, %v", n, ok, err)
		}
	}
	const attempts = 8
	start := make(chan struct{})
	accepted := make(chan bool, attempts)
	for range attempts {
		go func() {
			<-start
			ok, err := st.spend(ctx, "a", 1, 3, now)
			if err != nil {
				t.Errorf("last unit: %v", err)
			}
			accepted <- ok
		}()
	}
	close(start)
	count := 0
	for range attempts {
		if <-accepted {
			count++
		}
	}
	var hits int
	err := db.QueryRowContext(ctx, "SELECT hits FROM pse_index_budget WHERE day=? AND source_id=?", day, "a").Scan(&hits)
	if err != nil || count != 1 || hits != 3 {
		t.Fatalf("accepted=%d hits=%d error=%v", count, hits, err)
	}
}
