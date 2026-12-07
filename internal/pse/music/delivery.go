package music

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"time"
)

type musicDeliveryContextKey struct{}
type deliveryKey struct {
	identity string
	track    int64
}
type musicDelivery struct {
	Source, Debrid string
	expires        time.Time
}

func musicIdentity(viewer int64, protocol, client string) string {
	return fmt.Sprintf("music-%x", sha256.Sum256([]byte(fmt.Sprintf("%d/%s/%s", viewer, protocol, client))))
}
func withMusicRequest(r *http.Request, viewer int64, protocol string) context.Context {
	client, _, _ := musicClient(r, protocol)
	return context.WithValue(withMusicViewer(r.Context(), viewer), musicDeliveryContextKey{}, musicIdentity(viewer, protocol, client))
}

// Keep only labels from successfully opened streams, scoped to viewer, client
// and track. Nothing is inferred from configuration or a previous listener.
func (s *Server) rememberDelivery(ctx context.Context, track int64, st Stream) {
	if s.o.Library == nil {
		return
	}
	identity, _ := ctx.Value(musicDeliveryContextKey{}).(string)
	if identity == "" {
		return
	}
	l := s.o.Library
	l.deliveryMu.Lock()
	defer l.deliveryMu.Unlock()
	now := l.now()
	if l.deliveries == nil {
		l.deliveries = map[deliveryKey]musicDelivery{}
	}
	for key, d := range l.deliveries {
		if !now.Before(d.expires) {
			delete(l.deliveries, key)
		}
	}
	if len(l.deliveries) >= 2048 { // Bounded even if clients never scrobble.
		var oldest deliveryKey
		var expires time.Time
		for key, d := range l.deliveries {
			if expires.IsZero() || d.expires.Before(expires) {
				oldest, expires = key, d.expires
			}
		}
		delete(l.deliveries, oldest)
	}
	source := st.Source
	if source == "" {
		source = st.Provider
	}
	l.deliveries[deliveryKey{identity, track}] = musicDelivery{Source: source, Debrid: st.Debrid, expires: now.Add(6 * time.Hour)}
}
func (l *Library) delivery(identity string, track int64) musicDelivery {
	if l == nil || identity == "" {
		return musicDelivery{}
	}
	l.deliveryMu.Lock()
	defer l.deliveryMu.Unlock()
	key := deliveryKey{identity, track}
	d := l.deliveries[key]
	if !l.now().Before(d.expires) {
		delete(l.deliveries, key)
		return musicDelivery{}
	}
	return d
}
