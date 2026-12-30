package catalog

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/tmdb"
)

type personHydrationProbe struct {
	TMDB
	requests int
}

type changedPersonProbe struct{ TMDB }

func (changedPersonProbe) PersonDetails(_ context.Context, id int64) (*tmdb.Person, error) {
	return &tmdb.Person{ID: id, Biography: "Updated"}, nil
}

func TestChangedPersonRefreshesProfileAndCredits(t *testing.T) {
	ctx := t.Context()
	c := newChunkTestCatalog(t)
	c.SetTMDB(changedPersonProbe{})
	for _, id := range []int64{7, 8} {
		c.savePersonMetadata(ctx, id, &tmdb.Person{ID: id, Biography: "Cached"})
	}
	now := c.now()
	c.personWhole = map[int64]time.Time{7: now, 8: now}
	c.personHydrated = map[int64]time.Time{7: now, 8: now}
	if _, err := c.invalidateChangedPeople(ctx, []int64{7}); err != nil {
		t.Fatal(err)
	}
	if c.filmographyStored(7) || !c.personHydrated[7].IsZero() || !c.filmographyStored(8) || c.personHydrated[8].IsZero() {
		t.Fatal("only the changed person's credits should be invalidated")
	}
	c.PersonMetadata(ctx, 7, false)
	c.PersonMetadata(ctx, 8, false)
	c.WaitRefreshes()
	if got := c.PersonMetadata(ctx, 7, true); got.Biography != "Updated" {
		t.Fatalf("changed person: %+v", got)
	}
	if got := c.PersonMetadata(ctx, 8, true); got.Biography != "Cached" {
		t.Fatalf("unchanged person: %+v", got)
	}
}

func (p *personHydrationProbe) PersonCombinedCredits(context.Context, int64) (*tmdb.PersonCombinedCredits, error) {
	p.requests++
	return nil, nil
}

func TestPersonHydrationUsesEightStoredTitles(t *testing.T) {
	ctx := context.Background()
	c := newChunkTestCatalog(t)
	const personID int64 = 777
	probe := &personHydrationProbe{}
	for i := int64(1); i <= 8; i++ {
		title := core.Title{
			Key: core.MovieKey(i), Type: core.TypeMovie, Title: "Film",
			Cast: []core.Person{{TMDB: personID, Name: "Person", Role: "Lead"}, {TMDB: personID, Name: "Person", Role: "Support"}},
		}
		title.IDs.TMDB = i
		if err := c.UpsertTitle(ctx, title, true); err != nil {
			t.Fatal(err)
		}
		if i == 7 {
			c.hydratePersonCredits(ctx, probe, probe, personID, sparsePersonCredits)
			if probe.requests != 1 {
				t.Fatalf("seven distinct credits: %d TMDB requests, want 1", probe.requests)
			}
		}
	}
	c.hydratePersonCredits(ctx, probe, probe, personID, sparsePersonCredits)
	if probe.requests != 1 {
		t.Fatalf("eight distinct credits: %d cumulative TMDB requests, want 1", probe.requests)
	}
}
