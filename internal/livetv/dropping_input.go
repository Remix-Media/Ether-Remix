package livetv

import (
	"slices"
	"time"
)

const (
	// DefaultInputDropLimit is how many times a provider may cut the stream
	// being watched within inputDropWindow before the channel's next input is
	// tried.
	DefaultInputDropLimit = 4

	inputDropWindow = 10 * time.Second
	// A dropping input still carries media. Bound the total time away
	// from it while trying alternatives on a single-slot provider.
	dropBackupBudget = 4 * time.Second

	whyInputDropping = "input keeps dropping, backup available"
)

// inputDropLimit is the effective limit. A negative setting means the input
// is only left once it stalls or fails.
func (s *Service) inputDropLimit() int {
	n := 0
	if s.o.InputDropLimit != nil {
		n = s.o.InputDropLimit()
	}
	if n == 0 {
		n = DefaultInputDropLimit
	}
	return min(max(n, 0), 20)
}

// keepsDropping reports an input whose provider ends each connection soon after
// it opened. tapFailAfter misses it: every connection can bring seconds of media
// at once, from another moment each time, so none of them counts as failed.
func (s *Service) keepsDropping(h UpstreamHealth) bool {
	limit := s.inputDropLimit()
	return limit > 0 && h.recentDrops >= limit
}

// noteDropLocked records that the provider's connection had to be replaced.
func (t *upstreamTap) noteDropLocked(now time.Time) {
	t.drops = append(slices.DeleteFunc(t.drops, func(at time.Time) bool { return now.Sub(at) >= inputDropWindow }), now)
}

func (t *upstreamTap) recentDropsLocked(now time.Time) int {
	n := 0
	for _, at := range t.drops {
		if now.Sub(at) < inputDropWindow {
			n++
		}
	}
	return n
}
