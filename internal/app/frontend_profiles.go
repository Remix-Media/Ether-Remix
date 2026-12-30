package app

import (
	"context"
	"slices"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

func (s surfaceIdentity) ProfileSwitchingAvailable() bool {
	return s.surface == "vela" && !s.policy.ExternalIdentity && s.grants != nil && s.grants.ProfileSwitchingAvailable()
}

func (s surfaceIdentity) Profiles(ctx context.Context, credential string, d frontend.Device) (frontend.Profile, []frontend.Profile, error) {
	if !s.ProfileSwitchingAvailable() {
		return frontend.Profile{}, nil, core.ErrUnauthorized
	}
	return s.grants.Profiles(ctx, credential, d)
}

func (s surfaceIdentity) SwitchProfile(ctx context.Context, req frontend.ProfileSwitchRequest) (frontend.ProfileSwitchResult, error) {
	if !s.ProfileSwitchingAvailable() {
		return frontend.ProfileSwitchResult{}, core.ErrUnauthorized
	}
	return s.grants.SwitchProfile(ctx, req)
}

func (s surfaceIdentity) ProfileCredentialCanSignIn(ctx context.Context, access string, d frontend.Device) (bool, error) {
	if !s.ProfileSwitchingAvailable() {
		return true, nil
	}
	return s.grants.ProfileCredentialCanSignIn(ctx, access, d)
}

func (s surfaceIdentity) WatchProfileRevocation(scope string) (<-chan struct{}, func()) {
	if !s.ProfileSwitchingAvailable() {
		return nil, func() {}
	}
	return s.grants.WatchProfileRevocation(scope)
}

// householdAvailable applies the profile switcher's conditions: an outside
// service that owns identity also decides who is watching.
func (s surfaceIdentity) householdAvailable() bool {
	return !s.policy.ExternalIdentity && s.grants != nil && s.grants.ProfileSwitchingAvailable()
}

func (s surfaceIdentity) HouseholdMembers(ctx context.Context, viewer int64) ([]frontend.HouseholdMember, error) {
	if !s.householdAvailable() {
		return nil, nil
	}
	return s.grants.HouseholdMembers(ctx, viewer)
}

func (s surfaceIdentity) HouseholdViewer(ctx context.Context, anchor, target int64, approval string) (*core.Viewer, error) {
	if !s.householdAvailable() {
		return nil, core.ErrNotFound
	}
	return s.grants.HouseholdViewer(ctx, anchor, target, approval)
}

func (s surfaceIdentity) OpenHouseholdProfile(ctx context.Context, anchor, target int64, pin, device string) (string, time.Time, error) {
	if !s.householdAvailable() {
		return "", time.Time{}, core.ErrNotFound
	}
	return s.grants.OpenHouseholdProfile(ctx, anchor, target, pin, device)
}

func (s surfaceIdentity) HouseholdPhoto(ctx context.Context, target int64, tag string) ([]byte, error) {
	if s.app == nil || s.app.users == nil {
		return nil, core.ErrNotFound
	}
	return s.app.users.ProfilePhoto(ctx, target, tag)
}

func (s surfaceIdentity) RenameHouseholdProfile(ctx context.Context, actor *core.Viewer, target int64, name string) error {
	if s.app == nil || s.app.users == nil || s.grants == nil || actor == nil {
		return core.ErrUnauthorized
	}
	if actor.ID != target {
		current, err := s.app.users.ActiveUser(ctx, actor.ID)
		if err != nil || !frontend.MaySetViewerRating(actor, current) {
			return frontend.ErrForbidden
		}
	}
	members, err := s.HouseholdMembers(ctx, actor.ID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(members, func(m frontend.HouseholdMember) bool { return m.Viewer.ID == target })
	if at < 0 {
		return core.ErrNotFound
	}
	viewer := members[at].Viewer
	// Write the name that is shown: one chosen in the console hides the other.
	if viewer.CustomName != "" {
		return s.app.users.SetDisplayName(ctx, target, name)
	}
	return s.app.users.SetProfileDetails(ctx, target, &name, nil)
}
