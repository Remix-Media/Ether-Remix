package plexwatch

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// ErrPMSBlocked : le serveur, ou ce qui est devant lui (reverse proxy,
// pare-feu, CrowdSec), refuse l'adresse d'Ether, quel que soit le jeton.
var ErrPMSBlocked = errors.New("plexwatch: the server refuses connections from Ether's address")

// pseBlockedWait espace les essais : insister entretient un bannissement.
const pseBlockedWait = 30 * time.Minute

// pseBlocked : /identity ne demande aucun jeton, un 403 y vise donc l'appelant.
func (c *pmsClient) pseBlocked(ctx context.Context) bool {
	var st *StatusError
	return errors.As(c.get(ctx, "/identity", nil, "", nil), &st) && st.Status == http.StatusForbidden
}

func (c *pmsClient) pseMapError(ctx context.Context, err error) error {
	var st *StatusError
	if errors.As(err, &st) && st.Status == http.StatusForbidden && c.pseBlocked(ctx) {
		return ErrPMSBlocked
	}
	return mapPMSError(err)
}

// pseClassify précise le problème d'une passe en échec.
func pseClassify(ctx context.Context, p *pmsPair, err error, problem string, delay time.Duration) (string, time.Duration) {
	switch {
	case errors.Is(err, errPMSNoShare):
		return "no_share", delay
	case errors.Is(err, errPMSPlexTV):
		return "plex_tv", delay
	case problem == "forbidden" && p.client != nil && p.client.pseBlocked(ctx):
		return "blocked", max(delay, pseBlockedWait)
	}
	return problem, delay
}

// pseBlockServer étend le blocage à toutes les associations du serveur et à
// son inventaire : c'est l'adresse d'Ether qui est refusée.
func (s *Servers) pseBlockServer(ctx context.Context, serverID int64, problem string, until int64) error {
	if problem != "blocked" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms_viewer SET problem='blocked',next_allowed=CASE WHEN next_allowed<? THEN ? ELSE next_allowed END WHERE server_id=? AND direction<>0`,
		until, until, serverID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms SET held_next_allowed=CASE WHEN held_next_allowed<? THEN ? ELSE held_next_allowed END WHERE id=?`, until, until, serverID)
	return err
}

// pseUnblockServer laisse « Synchroniser maintenant » réessayer tout de suite.
func (s *Servers) pseUnblockServer(ctx context.Context, serverID int64) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms_viewer SET next_allowed=0 WHERE server_id=? AND problem='blocked'`, serverID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms SET held_next_allowed=0 WHERE id=? AND EXISTS(SELECT 1 FROM plexwatch_pms_viewer WHERE server_id=? AND problem='blocked')`, serverID, serverID)
	return err
}
