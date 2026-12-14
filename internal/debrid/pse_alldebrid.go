package debrid

import (
	"context"
	"crypto/sha256"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// Un but "playback" seul peut aussi désigner une recherche de disponibilité
// Stremio. Exiger une action du lecteur ou la livraison effective du flux.
func adPlayback(ctx context.Context) bool {
	return (core.ExplicitPlay(ctx) || core.IsPlaybackDelivery(ctx)) &&
		!core.IsSpeculative(ctx) && !core.PSEAvailabilityCheck(ctx) &&
		core.OnDemandStreamsAllowed(ctx) && !isAnalysisRead(ctx)
}

// Les addons Stremio indiquent aussi le service via leurs marqueurs AD+ et AD⬇.
func adStream(r core.Release) bool {
	return strings.EqualFold(r.StreamProvider, "alldebrid") || r.StreamDebrid == "alldebrid" ||
		slices.Contains(r.DebridCached, "alldebrid") || slices.Contains(r.DebridUncached, "alldebrid")
}

type adFlight struct {
	done   chan struct{}
	result DirectLink
	err    error
}

// Partagé par les instances du même compte. Le stockage normal des payloads
// assure la réutilisation après la requête, y compris sa marge d'expiration.
func (p *allDebrid) unlock(ctx context.Context, link string) (DirectLink, error) {
	a := p.pace
	key := sha256.Sum256([]byte(link))
	a.mu.Lock()
	if f := a.adFlights[key]; f != nil {
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return DirectLink{}, ctx.Err()
		case <-f.done:
			return f.result, f.err
		}
	}
	if a.adFlights == nil {
		a.adFlights = make(map[[32]byte]*adFlight)
	}
	f := &adFlight{done: make(chan struct{})}
	a.adFlights[key] = f
	a.mu.Unlock()
	f.result, f.err = p.generate(ctx, link)
	a.mu.Lock()
	if f.err == nil {
		a.expireAD(p.opts.Now())
		if a.adPending == nil {
			a.adPending = make(map[[32]byte]time.Time)
		}
		id := sha256.Sum256([]byte(f.result.URL))
		if _, ok := a.adPending[id]; ok {
			a.api.LinksAbandoned++
		}
		a.adPending[id] = f.result.Expires
		a.api.LinksGenerated++
	}
	delete(a.adFlights, key)
	close(f.done)
	a.mu.Unlock()
	return f.result, f.err
}

// Sous le verrou du compte. Seule l'empreinte du lien reste en mémoire.
func (a *accountPacer) expireAD(now time.Time) {
	for id, until := range a.adPending {
		if !now.Before(until) {
			delete(a.adPending, id)
			a.api.LinksAbandoned++
		}
	}
}

type adBody struct {
	io.ReadCloser
	account *accountPacer
	id      [32]byte
}

func (b *adBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if n > 0 && b.account != nil {
		a := b.account
		b.account = nil
		a.mu.Lock()
		if until, ok := a.adPending[b.id]; ok && a.now().Before(until) {
			delete(a.adPending, b.id)
			a.api.LinksUsed++
		}
		a.mu.Unlock()
	}
	return n, err
}

func (s *Service) adBody(p Payload, body io.ReadCloser) io.ReadCloser {
	if p.Kind == "alldebrid" && s != nil {
		if e := s.entryByID(p.Provider); e != nil && e.api != nil {
			return &adBody{body, e.api, sha256.Sum256([]byte(p.URL))}
		}
	}
	return body
}

// WithAccountPacing partage les plafonds et compteurs avec les lecteurs audio.
func (s *Service) WithAccountPacing(opts ProviderOptions) ProviderOptions {
	opts.paces = s.opts.ProviderOptions.paces
	return opts
}

// AllDebridTracker rattache les octets audio au compte qui a émis le lien.
func AllDebridTracker(provider Provider, url string) func(io.ReadCloser) io.ReadCloser {
	p, ok := provider.(*allDebrid)
	if !ok {
		return nil
	}
	id := sha256.Sum256([]byte(url))
	a := p.pace
	return func(body io.ReadCloser) io.ReadCloser { return &adBody{body, a, id} }
}
