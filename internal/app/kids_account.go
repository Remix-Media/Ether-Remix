package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/contentrating"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/safety"
)

const (
	kidsStateKids = "kids"
	kidsStateOff  = "off"
)

type kidsStatus struct {
	State string `json:"state"`
	Age   string `json:"age"`
}

var errKidsOwner = errors.New("the owner cannot be a kids account")

func (a *App) kidsStatusOf(ctx context.Context, id int64) (*core.User, safety.Policy, kidsStatus, error) {
	u, err := a.users.ActiveUser(ctx, id)
	if err != nil {
		return nil, safety.Policy{}, kidsStatus{}, err
	}
	if u == nil {
		return nil, safety.Policy{}, kidsStatus{}, core.ErrNotFound
	}
	p := a.safety.Get(id)
	status := kidsStatus{State: kidsStateOff, Age: safety.NormalizeKidsAge(p.KidsAge)}
	if p.KidProfile && !u.IsOwner {
		status.State = kidsStateKids
	}
	return u, p, status, nil
}

func (a *App) enableKids(ctx context.Context, id int64, age, timezone string) ([]string, error) {
	u, err := a.users.ActiveUser(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, core.ErrNotFound
	}
	if u.IsOwner {
		return nil, errKidsOwner
	}
	return a.editKids(ctx, u, age, timezone, "owner", nil)
}

// The profile flag, age defaults and rating must move together. A parent
// cannot change the rating if another node has turned Kids off.
func (a *App) editKids(ctx context.Context, u *core.User, age, timezone, actor string, parent *parentEdit) ([]string, error) {
	var changes []string
	var publish func() error
	err := a.safety.PatchTx(ctx, u.ID, func(tx *sql.Tx, p *safety.Policy) error {
		if parent != nil && !p.KidProfile {
			return core.ErrNotFound
		}
		rating := u.MaxContentRating
		if parent == nil || parent.fields["kidsAge"] && age != safety.NormalizeKidsAge(p.KidsAge) {
			if age == "" {
				age = p.KidsAge
			}
			age = safety.NormalizeKidsAge(age)
			rating = safety.KidsRating(rating, p.KidsAge, age)
			previous, warnings := p.KidsAge, p.LimitWarnings
			changes = safety.ApplyKidsDefaults(p, previous, age)
			p.LimitWarnings = warnings
			p.KidProfile = true
			if p.Timezone == "" && strings.TrimSpace(timezone) != "" {
				if _, err := time.LoadLocation(timezone); err == nil {
					p.Timezone = timezone
				}
			}
		}
		if parent != nil {
			if err := parent.apply(p); err != nil {
				return err
			}
			if parent.rating != "" && contentrating.LevelOf(rating) != contentrating.LevelOf(parent.rating) {
				rating = parent.rating
			}
		}
		if rating != u.MaxContentRating {
			var err error
			publish, err = a.users.StageManagedViewerRating(ctx, tx, u.ID, u.MaxContentRating, rating, actor)
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if publish != nil {
		if err := publish(); err != nil {
			return nil, err
		}
		changes = append(changes, "rating")
	}
	return changes, nil
}

func (a *App) disableKids(ctx context.Context, id int64, undo bool) ([]string, error) {
	u, p, _, err := a.kidsStatusOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.IsOwner {
		return nil, errKidsOwner
	}
	var changes []string
	if undo && p.KidProfile {
		changes = safety.ClearKidsDefaults(&p, p.KidsAge)
	}
	p.KidProfile = false
	return changes, a.safety.Put(ctx, id, p)
}
