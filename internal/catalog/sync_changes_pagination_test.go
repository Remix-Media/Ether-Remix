package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/tmdb"
)

type limitedChangesFeed struct {
	day      time.Time
	rejected int
	limit    int
	later    bool
	failure  error
}

func (s *limitedChangesFeed) Changes(_ context.Context, tv bool, start, end time.Time, page int) (*tmdb.Paged[tmdb.ChangedID], error) {
	total := 1
	if start.Equal(s.day) {
		total = 1005
	}
	if start.After(s.day) {
		s.later = true
	}
	if page > s.limit {
		if s.failure != nil {
			return nil, s.failure
		}
		s.rejected++
		return nil, &tmdb.HTTPError{StatusCode: 400, StatusMsg: "Invalid page: Pages start at 1 and max at 500. They are expected to be an integer."}
	}
	return &tmdb.Paged[tmdb.ChangedID]{Page: page, TotalPages: total, Results: []tmdb.ChangedID{{ID: 90000000 + int64(page)}}}, nil
}

func TestChangesResumeRejectedPage(t *testing.T) {
	ctx := context.Background()
	c := universeCatalog(t, newUniverse(), config.Catalog{}, false)
	day, _ := time.Parse(time.DateOnly, "2026-12-20")
	today := day.AddDate(0, 0, 2)
	s := &limitedChangesFeed{day: day, limit: 1000}
	if err := c.setMeta(ctx, changesKey(false), day.Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}
	run := func() error { return c.syncChangesType(ctx, s, false, today) }
	if err := run(); err != nil {
		t.Fatal(err)
	}
	state := c.getMeta(ctx, changesStateKey(false))
	var saved changesState
	if err := json.Unmarshal([]byte(state), &saved); err != nil || saved.Next == nil || saved.Next.Page != 1001 {
		t.Fatalf("checkpoint: %s", state)
	}
	for _, failure := range []error{&tmdb.HTTPError{StatusCode: 400, StatusMsg: "Invalid date"}, &tmdb.HTTPError{StatusCode: 503, StatusMsg: "Invalid page: Pages start at 1 and max at 500."}, context.Canceled} {
		s.failure = failure
		if err := run(); !errors.Is(err, failure) || c.getMeta(ctx, changesStateKey(false)) != state {
			t.Fatalf("lost failure or checkpoint: %v", err)
		}
	}
	s.failure = nil
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if !s.later || s.rejected != 1 || c.getMeta(ctx, changesStateKey(false)) != "{}" || c.getMeta(ctx, changesKey(false)) != today.Format(time.DateOnly) {
		t.Fatal("did not advance past rejected page")
	}
}

func TestChangesSingleDayLimit(t *testing.T) {
	c := universeCatalog(t, newUniverse(), config.Catalog{}, false)
	day := c.now().UTC().Truncate(24 * time.Hour)
	for _, limit := range []int{499, 500, 700} {
		s := &limitedChangesFeed{day: day, limit: limit}
		ids, next, _, err := c.changedIDs(context.Background(), s, true, day, day, nil)
		if limit < changesPageLimit {
			if err == nil {
				t.Fatal("unexpected rejection ignored")
			}
			continue
		}
		if err != nil || next != nil || len(ids) != limit || ids[limit-1] != 90000000+int64(limit) {
			t.Fatalf("limit %d: ids=%d next=%v err=%v", limit, len(ids), next, err)
		}
	}
}

type splitChangesFeed struct{}

func (splitChangesFeed) Changes(_ context.Context, _ bool, start, end time.Time, page int) (*tmdb.Paged[tmdb.ChangedID], error) {
	if page != 1 {
		return nil, errors.New("expected a smaller window")
	}
	total := 1
	if start.Before(end) {
		total = 501
	}
	return &tmdb.Paged[tmdb.ChangedID]{Page: page, TotalPages: total, Results: []tmdb.ChangedID{{ID: start.Unix()}}}, nil
}

func TestChangesSplitBeforeLimit(t *testing.T) {
	c := universeCatalog(t, newUniverse(), config.Catalog{}, false)
	today := c.now().UTC().Truncate(24 * time.Hour)
	yesterday := today.AddDate(0, 0, -1)
	ids, next, _, err := c.changedIDs(context.Background(), splitChangesFeed{}, false, yesterday, today, nil)
	if err != nil || next != nil || len(ids) != 2 || ids[0] != yesterday.Unix() || ids[1] != today.Unix() {
		t.Fatalf("ids=%v next=%v err=%v", ids, next, err)
	}
}
