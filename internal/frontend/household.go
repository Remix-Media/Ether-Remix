package frontend

import (
	"context"
	"time"
)

// HouseholdMember is one profile of a signed-in viewer's household.
type HouseholdMember struct {
	Viewer      *Viewer
	PINRequired bool
}

// HouseholdIdentity lets one signed-in viewer use the other profiles of its
// viewer groups under the rules of the Vela profile switcher. A profile that
// must have a PIN and has none is not offered to the group.
type HouseholdIdentity interface {
	// HouseholdMembers lists the viewer first, then the profiles it may open.
	// It is empty when this server does not switch profiles.
	HouseholdMembers(ctx context.Context, viewer int64) ([]HouseholdMember, error)
	// HouseholdViewer returns target when anchor may open it now, otherwise
	// ErrNotFound. A target with a PIN needs the approval OpenHouseholdProfile
	// gave for that PIN, otherwise ErrProfilePINRequired. Both viewers must
	// still have access at their sign-in provider.
	HouseholdViewer(ctx context.Context, anchor, target int64, approval string) (*Viewer, error)
	// OpenHouseholdProfile checks target's PIN with the switcher's attempt
	// budget and returns an approval that every server of a cluster accepts
	// until expires, the PIN changes or anchor may no longer open target.
	OpenHouseholdProfile(ctx context.Context, anchor, target int64, pin, device string) (approval string, expires time.Time, err error)
	// HouseholdPhoto returns a member's profile photo when tag is its current tag.
	HouseholdPhoto(ctx context.Context, target int64, tag string) ([]byte, error)
	// RenameHouseholdProfile sets target's display name. A viewer renames
	// itself; only the owner renames another member.
	RenameHouseholdProfile(ctx context.Context, actor *Viewer, target int64, name string) error
}

// A Silo image request carries the account credential even when a different
// profile is selected. The image service must check this choice independently.
type householdArtworkKey struct{}
type householdArtwork struct {
	anchor, target int64
	approval       string
}

func WithHouseholdArtwork(ctx context.Context, anchor, target int64, approval string) context.Context {
	return context.WithValue(ctx, householdArtworkKey{}, householdArtwork{anchor, target, approval})
}

func HouseholdArtwork(ctx context.Context) (anchor, target int64, approval string, ok bool) {
	choice, ok := ctx.Value(householdArtworkKey{}).(householdArtwork)
	return choice.anchor, choice.target, choice.approval, ok
}
