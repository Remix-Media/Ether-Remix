package debrid

import (
	"context"
	"strings"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
)

// AcquireCachedAlbum conserve la sélection des pistes de Remix et enregistre
// les ajouts comme les autres essais de lecture. Seul le service décide si
// une création prouvée peut être retirée sans interrompre une autre lecture.
func (s *Service) AcquireCachedAlbum(ctx context.Context, account config.DebridProvider, req AcquireRequest) (*Acquired, error) {
	e := s.entryByID(account.ID)
	if e == nil || !req.CachedOnly || req.Private {
		return nil, core.ErrNotAvailable
	}
	cfg := e.config()
	if cfg.Kind != account.Kind || cfg.APIKey != account.APIKey {
		return nil, core.ErrNotAvailable
	}
	if err := e.acquire(ctx); err != nil {
		return nil, err
	}
	defer e.release()
	hash := strings.ToLower(req.InfoHash)
	if hash == "" {
		return nil, core.ErrNotAvailable
	}
	req.MayRemove = s.mayRemove(cfg.ID)
	req.RemoveUncached = req.RemoveUncached && s.Config().RemoveUncached
	req.claims = s.claimScope(e, hash, false, true)
	if s.db != nil && s.clusterNode() != nil {
		ctx = context.WithValue(ctx, keepGuardKey{}, &keepGuard{db: s.db, provider: cfg.ID, hash: hash, log: s.log})
	}
	if req.TorrentID == "" {
		if err := e.addsPaused(s.now()); err != nil {
			return nil, err
		}
		id, release, err := s.claimAdd(ctx, e, hash)
		if err != nil {
			return nil, err
		}
		defer release()
		req.TorrentID = id
	} else {
		release, err := s.claimReuse(ctx, e, hash)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	s.takeUp(e.accountFP(), req.TorrentID)
	acq, err := e.p.Acquire(ctx, req)
	req.claims.settle(acq, err)
	return acq, err
}
