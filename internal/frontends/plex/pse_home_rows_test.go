package plex

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/experience"
)

type pseSlowRecommender struct {
	*fakeRecommender
	n       atomic.Int64
	release chan struct{}
}

func (c *pseSlowRecommender) HomeHubs(ctx context.Context, _ *core.User, _ int) ([]core.Hub, error) {
	c.n.Add(1)
	select {
	case <-c.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return []core.Hub{{ID: "home.a", Title: "A"}, {ID: "home.b", Title: "B"}, {ID: "home.c", Title: "C"}}, nil
}

func pseHomeRowsFixture(t *testing.T, rev *atomic.Pointer[experience.HomeRevision]) (*Server, *pseSlowRecommender) {
	t.Helper()
	var rec *pseSlowRecommender
	f := newFixture(func(d *testServerDeps) {
		rec = &pseSlowRecommender{fakeRecommender: d.Recommender.(*fakeRecommender), release: make(chan struct{})}
		d.Recommender = rec
		d.HomeCache = &testHomeCache{Revision: func(context.Context, *core.User) (experience.HomeRevision, error) {
			return *rev.Load(), nil
		}}
	})
	t.Cleanup(func() { _ = f.srv.Close() })
	return f.srv, rec
}

func TestPSEHomeRowsShareOneBuild(t *testing.T) {
	var rev atomic.Pointer[experience.HomeRevision]
	rev.Store(&experience.HomeRevision{})
	s, rec := pseHomeRowsFixture(t, &rev)
	u := ownerUser
	pr := &Request{User: &u}
	var wg sync.WaitGroup
	for _, id := range []string{"home.a", "home.b", "home.c", "home.a", "home.b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if h, ok := s.pseRecommendHomeRow(context.Background(), pr, id, 200); !ok || h.ID != id {
				t.Errorf("row %s: got %q, %v", id, h.ID, ok)
			}
		}()
	}
	time.Sleep(100 * time.Millisecond)
	close(rec.release)
	wg.Wait()
	s.pseRecommendHomeRow(context.Background(), pr, "home.c", 200)
	if n := rec.n.Load(); n != 1 {
		t.Fatalf("%d builds, want 1", n)
	}
}

func TestPSEHomeRowsInvalidation(t *testing.T) {
	var rev atomic.Pointer[experience.HomeRevision]
	rev.Store(&experience.HomeRevision{})
	s, rec := pseHomeRowsFixture(t, &rev)
	close(rec.release)
	owner := ownerUser
	kid := core.User{ID: 3, MaxContentRating: "PG"}
	check := func(what string, u core.User, want int64) {
		t.Helper()
		s.pseRecommendHomeRow(context.Background(), &Request{User: &u}, "home.a", 200)
		if n := rec.n.Load(); n != want {
			t.Fatalf("%s: %d builds, want %d", what, n, want)
		}
	}
	check("first", owner, 1)
	check("cached", owner, 1)
	// Historique et « Pas intéressé » changent la révision du spectateur.
	rev.Store(&experience.HomeRevision{Viewer: "watched"})
	check("history", owner, 2)
	rev.Store(&experience.HomeRevision{Viewer: "watched|dismissed"})
	check("not interested", owner, 3)
	check("other viewer", kid, 4)
	stricter := kid
	stricter.MaxContentRating = "G"
	check("profile restriction", stricter, 5)
	rev.Store(&experience.HomeRevision{Viewer: "watched|dismissed", Policy: 1})
	check("policy of a restricted viewer", stricter, 6)
}

func TestPSEHomeRowsSurviveClientCancel(t *testing.T) {
	var rev atomic.Pointer[experience.HomeRevision]
	rev.Store(&experience.HomeRevision{})
	s, rec := pseHomeRowsFixture(t, &rev)
	u := ownerUser
	pr := &Request{User: &u}
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan bool)
	go func() {
		_, ok := s.pseRecommendHomeRow(ctx, pr, "home.a", 200)
		first <- ok
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	if <-first {
		t.Fatal("a cancelled caller got a row")
	}
	close(rec.release)
	if _, ok := s.pseRecommendHomeRow(context.Background(), pr, "home.b", 200); !ok {
		t.Fatal("the shared build was lost with its first caller")
	}
	if n := rec.n.Load(); n != 1 {
		t.Fatalf("%d builds, want 1", n)
	}
}
