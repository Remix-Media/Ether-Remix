package plex

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/frontend"
)

// Un client Plex demande chaque rangée de l'Accueil par son propre appel à
// /hubs/items : sans partage, chacun recompose tout l'Accueil. Les appels d'un
// même spectateur partagent ici un seul calcul, gardé peu de temps — voir
// docs/pse/FORK.fr.md.
const (
	pseHomeRowsTTL        = time.Minute
	pseHomeRowsTimeout    = 30 * time.Second
	pseHomeRowsMaxEntries = 128
)

type pseHomeRowsKey struct {
	s   *Server
	key string
}

type pseHomeRowsEntry struct {
	done    chan struct{}
	hubs    []frontend.Hub
	err     error
	expires time.Time // zéro tant que le calcul est en cours
}

var (
	pseHomeRowsMu sync.Mutex
	pseHomeRows   = map[pseHomeRowsKey]*pseHomeRowsEntry{}
)

// pseRecommendHomeRow renvoie la rangée id de l'Accueil du spectateur.
func (s *Server) pseRecommendHomeRow(ctx context.Context, pr *Request, id string, count int) (frontend.Hub, bool) {
	hubs, err := s.pseRecommendHome(ctx, pr, count)
	if err != nil {
		return frontend.Hub{}, false
	}
	for _, h := range hubs {
		if h.ID == id {
			// Le rendu modifie les éléments en place : copie propre à l'appel.
			h.Items = slices.Clone(h.Items)
			return h, true
		}
	}
	return frontend.Hub{}, false
}

func (s *Server) liveSessionOnClient(pr *Request) bool {
	if s.playback() == nil || pr.ClientID == "" {
		return false
	}
	for _, ps := range s.playback().Sessions() {
		if ps != nil && ps.UserID == pr.User.ID && ps.ClientID == pr.ClientID {
			return true
		}
	}
	return false
}

func (s *Server) pseRecommendHome(ctx context.Context, pr *Request, count int) ([]frontend.Hub, error) {
	hc := s.hubContext(pr, 0)
	if pr.User == nil || s.liveSessionOnClient(pr) {
		return s.recommendHome(ctx, pr, hc, count)
	}
	rev, ok, err := s.homeRevision(ctx, pr.User)
	if !ok || err != nil {
		// Sans révision du spectateur, rien ne signalerait un changement de droits.
		return s.recommendHome(ctx, pr, hc, count)
	}
	// L'empreinte « hard » porte les droits, l'état de lecture, les masquages, la
	// disposition et les réglages ; shelfScopeHash porte le client.
	hard, _ := s.homeStamps(ctx, pr, rev, "hubs")
	k := pseHomeRowsKey{s, hard.authorization + "|" + s.shelfScopeHash(pr, rev) + "|" + hc.Bucket() + "|" + strconv.Itoa(hc.Now.Hour()) + "|" + strconv.Itoa(count)}

	pseHomeRowsMu.Lock()
	now := s.now()
	e := pseHomeRows[k]
	if e == nil || !e.expires.IsZero() && !now.Before(e.expires) {
		for ok, old := range pseHomeRows {
			if !old.expires.IsZero() && (!now.Before(old.expires) || len(pseHomeRows) >= pseHomeRowsMaxEntries) {
				delete(pseHomeRows, ok)
			}
		}
		e = &pseHomeRowsEntry{done: make(chan struct{})}
		pseHomeRows[k] = e
		go s.pseBuildHomeRows(ctx, pr, hc, count, k, e)
	}
	pseHomeRowsMu.Unlock()

	select {
	case <-e.done:
		return e.hubs, e.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) pseBuildHomeRows(ctx context.Context, pr *Request, hc frontend.HubContext, count int, k pseHomeRowsKey, e *pseHomeRowsEntry) {
	// Le calcul sert plusieurs appels : l'abandon de celui qui l'a lancé ne
	// doit pas l'interrompre.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), pseHomeRowsTimeout)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			s.log.Error("home rows", "panic", p)
			e.hubs, e.err = nil, context.Canceled
		}
		pseHomeRowsMu.Lock()
		// Une erreur ou un Accueil pas encore prêt ne se garde pas.
		if e.err != nil || work.Err() != nil || !hasRecommendedRows(e.hubs) {
			if pseHomeRows[k] == e {
				delete(pseHomeRows, k)
			}
		}
		e.expires = s.now().Add(pseHomeRowsTTL)
		pseHomeRowsMu.Unlock()
		close(e.done)
	}()
	e.hubs, e.err = s.recommendHome(work, pr, hc, count)
}

func hasRecommendedRows(hubs []frontend.Hub) bool {
	for _, h := range hubs {
		if h.ID != "home.continue" {
			return true
		}
	}
	return false
}
