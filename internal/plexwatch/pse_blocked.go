package plexwatch

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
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

// pseBlocks tient la pause par serveur, en mémoire : next_allowed appartient à
// chaque association (et aux 429), une passe déjà en vol le réécrirait. Après
// un redémarrage, le premier essai redétecte le blocage.
type pseBlocks struct {
	mu    sync.Mutex
	until map[int64]int64
}

func (s *Servers) pseIsBlocked(serverID int64) bool {
	s.blocks.mu.Lock()
	defer s.blocks.mu.Unlock()
	return s.blocks.until[serverID] > s.now().UnixNano()
}

// pseBlockServer met en pause tout le serveur (c'est l'adresse d'Ether qui est
// refusée) et l'affiche sur les associations qui n'attendent pas déjà.
func (s *Servers) pseBlockServer(ctx context.Context, serverID int64, problem string, until int64) error {
	if problem != "blocked" {
		return nil
	}
	s.blocks.mu.Lock()
	if s.blocks.until == nil {
		s.blocks.until = map[int64]int64{}
	}
	s.blocks.until[serverID] = max(s.blocks.until[serverID], until)
	s.blocks.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms_viewer SET problem='blocked' WHERE server_id=? AND direction<>0 AND next_allowed<=?`,
		serverID, s.now().UnixNano())
	return err
}

// pseUnblockServer laisse « Synchroniser maintenant » réessayer tout de suite.
// Seule la pause de blocage est levée : next_allowed (429) n'est pas touché.
func (s *Servers) pseUnblockServer(serverID int64) {
	s.blocks.mu.Lock()
	delete(s.blocks.until, serverID)
	s.blocks.mu.Unlock()
}

// pseSkipBlocked exclut les serveurs en pause de la sélection des associations
// échues, avant son LIMIT : ils ne doivent pas affamer les autres serveurs.
func (s *Servers) pseSkipBlocked() string {
	s.blocks.mu.Lock()
	defer s.blocks.mu.Unlock()
	var ids []string
	now := s.now().UnixNano()
	for id, until := range s.blocks.until {
		if until > now {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return " AND server_id NOT IN (" + strings.Join(ids, ",") + ")"
}
