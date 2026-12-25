package sessions

import (
	"context"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

// endCreditsTail bounds where an episode's closing credits can start: its last
// 450 seconds, or its last 40 % when it is shorter. Silo applies the same limit
// (MarkerTimeline.endCreditsStart), so credits placed earlier in the file never
// finish an episode.
const endCreditsTail = 450 * time.Second

// endCreditsStart is where the closing credits of an episode begin. Credits
// that touch count as one range; a scene between two ranges is still part of
// the episode.
func endCreditsStart(markers []frontend.Marker, duration time.Duration) (time.Duration, bool) {
	if duration <= 0 {
		return 0, false
	}
	start := time.Duration(-1)
	for _, m := range markers {
		if m.Type == "credits" && m.Start >= 0 && m.Start < duration && m.End > m.Start && m.Start > start {
			start = m.Start
		}
	}
	if start < 0 {
		return 0, false
	}
	for joined := true; joined; {
		joined = false
		for _, m := range markers {
			if m.Type == "credits" && m.Start >= 0 && m.Start < start && m.End >= start-time.Second {
				start, joined = m.Start, true
			}
		}
	}
	return start, start >= duration-min(endCreditsTail, duration*2/5)
}

// watchedPosition is the position a report leaves in the watch state. An
// episode left in Silo during its closing credits is over, as Silo's series
// page already treats it, so it is recorded at its end. Without known credits
// the position stays as reported and the 90 % rule decides alone.
func (b *Broker) watchedPosition(ctx context.Context, s *brokerSession, t frontend.Timeline) time.Duration {
	if s.public.Protocol != "silo" || t.State != "stopped" || t.SourceError || t.DecoderError || s.public.Item.Kind() != core.KindEpisode ||
		b.deps.CreditsMarkers == nil || core.ReachedWatchedThreshold(t.Position, t.Duration) {
		return t.Position
	}
	source, ok := b.deps.Playback.Session(s.playID)
	if !ok || source == nil || source.Info.Estimated {
		return t.Position
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	start, known := endCreditsStart(b.deps.CreditsMarkers(ctx, source.Key, source.Info), t.Duration)
	if !known || t.Position < start {
		return t.Position
	}
	return t.Duration
}
