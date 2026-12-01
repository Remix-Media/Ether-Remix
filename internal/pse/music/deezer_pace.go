package music

import (
	"context"
	"errors"
	"sync"
	"time"
)

var errDeezerQuota = errors.New("music: quota Deezer atteint ; patientez une minute avant de réessayer")

// Une cadence commune au catalogue, aux clients et aux imports : plusieurs
// instances DeezerSource partagent la même IP de sortie. Aucun retry en boucle.
var deezerRequests = &deezerPace{gap: 150 * time.Millisecond}

type deezerPace struct {
	mu            sync.Mutex
	next, blocked time.Time
	gap           time.Duration
}

func (p *deezerPace) cooldown() {
	p.mu.Lock()
	p.blocked = time.Now().Add(time.Minute)
	p.mu.Unlock()
}
func (p *deezerPace) wait(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.mu.Lock()
		now := time.Now()
		if now.Before(p.blocked) {
			p.mu.Unlock()
			return errDeezerQuota
		}
		delay := p.next.Sub(now)
		if delay <= 0 {
			p.next = now.Add(p.gap)
			p.mu.Unlock()
			return nil
		}
		p.mu.Unlock()
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
