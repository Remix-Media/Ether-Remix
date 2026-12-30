package sessions

import (
	"context"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

// Silo bounds closing credits to the last 450 seconds, or 40 % of a shorter episode.
func endCreditsWindow(duration time.Duration) time.Duration {
	return duration - min(450*time.Second, duration*2/5)
}

// The marker service returns ranges sorted by start time. Only extend the
// final credits across touching ranges, never across a mid-credits scene.
func endCreditsStart(markers []frontend.Marker, duration time.Duration) (time.Duration, bool) {
	start := time.Duration(-1)
	for i := len(markers) - 1; i >= 0; i-- {
		m := markers[i]
		if m.Type != "credits" || m.Start < 0 || m.End <= m.Start || m.End > duration {
			continue
		}
		if start < 0 || m.End >= start-time.Second {
			start = m.Start
		}
	}
	return start, duration > 0 && start >= endCreditsWindow(duration)
}

// Only the watch state receives the end position. Keep the actual playhead
// for the sample receipt, timeline events and playback telemetry.
func (b *Broker) watchedPosition(ctx context.Context, s *brokerSession, source *core.PlaySession, t frontend.Timeline) time.Duration {
	if s.public.Protocol != "silo" || t.State != "stopped" || t.SourceError || t.DecoderError ||
		s.public.Item.Kind() != core.KindEpisode || b.deps.CreditsMarkers == nil ||
		t.Duration <= 0 || t.Position < endCreditsWindow(t.Duration) || core.ReachedWatchedThreshold(t.Position, t.Duration) ||
		source.UserID != s.public.ViewerID || source.Key != s.public.Item || source.Info.Estimated ||
		source.Info.DurationEstimated || source.Info.UnmappedEpisodeTimeline || source.Info.Duration != t.Duration {
		return t.Position
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	start, known := endCreditsStart(b.deps.CreditsMarkers(ctx, source.Key, source.Info), t.Duration)
	if ctx.Err() != nil || !known || t.Position < start {
		return t.Position
	}
	return t.Duration
}
