package pseenv

import (
	"context"
	"github.com/braedonsaunders/ether/internal/core"
	"strings"
)

// Passive keeps scheduled imports independent of release searches.
func Passive() bool {
	switch strings.ToLower(strings.TrimSpace(Get("PSE_INDEXER_PASSIVE"))) {
	case "on", "true", "1", "yes", "oui":
		return true
	}
	return false
}

// PassiveWork preserves viewer playback and explicit administrative actions.
func PassiveWork(ctx context.Context) bool {
	return Passive() && backgroundWork(ctx)
}

func backgroundWork(ctx context.Context) bool {
	if core.IsBackgroundAnalysis(ctx) || core.IsUnattendedSearch(ctx) || core.IsSpeculative(ctx) || core.IsBackgroundCheck(ctx) || core.PSEAvailabilityCheck(ctx) {
		return true
	}
	if core.IsReleaseHealthCheck(ctx) || core.ExplicitPlay(ctx) || core.IsPlaybackDelivery(ctx) {
		return false
	}
	switch core.IndexerPurpose(ctx) {
	case core.IndexerPurposeWarmup, core.IndexerPurposeAvailability, core.IndexerPurposeDetail, core.IndexerPurposeFeed:
		return true
	case core.IndexerPurposeRescue:
		return !core.PlaybackIntent(ctx)
	}
	return false
}

// Staged separates metadata discovery from playback-only providers.
func Staged() bool { return strings.EqualFold(strings.TrimSpace(Get("PSE_INDEXER_STAGED")), "on") }

// ProtectedWork also applies when title searches are enabled. Only actual
// playback may cross the boundary from an observation to a debrid operation.
func ProtectedWork(ctx context.Context) bool {
	return (Passive() || Staged()) && backgroundWork(ctx)
}

// Separate opt-in: the staged indexer must not silently change media delivery.
func StreamFirst() bool { return strings.EqualFold(strings.TrimSpace(Get("PSE_STREAM_FIRST")), "on") }
