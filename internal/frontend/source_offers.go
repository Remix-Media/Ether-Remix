package frontend

import (
	"context"
	"strings"
	"time"
)

// SourceOfferTarget contains one exact scoped selector, never an upstream ID.
// A resolved detail selector also carries its immutable source revision.
type SourceOfferTarget struct {
	Item          RatingKey
	VersionHandle string
	// ListedRelease binds a version slot to the release shown when issued.
	ListedRelease string
	DetailSource  string
	ETag          string
	// EstimatedAudio lists the audio languages shown for an unprobed version,
	// comma-separated in the order shown (EstimatedAudioLanguages). A client's
	// audio position on this offer indexes this list, never the file's tracks.
	// It is a string so targets stay comparable.
	EstimatedAudio string `json:",omitempty"`
}

// AudioLanguageAt returns the language shown at a zero-based position of an
// unprobed version's audio list, or "" when the position names none.
func (t SourceOfferTarget) AudioLanguageAt(position int) string {
	if languages := strings.Split(t.EstimatedAudio, ","); position >= 0 && position < len(languages) {
		return languages[position]
	}
	return ""
}

type SourceOffer struct {
	ID        string
	ExpiresAt time.Time
	Target    SourceOfferTarget
}

// SourceOffers maps scoped selectors to bounded, expiring numeric protocol IDs.
// IDs are never credentials and must be resolved under current viewer policy.
type SourceOffers interface {
	Issue(context.Context, VersionScope, SourceOfferTarget) (SourceOffer, error)
	IssueBatch(context.Context, VersionScope, []SourceOfferTarget) ([]SourceOffer, error)
	Resolve(context.Context, VersionScope, string) (SourceOffer, error)
	Revoke(context.Context, VersionScope, string) error
}
