package plexwatch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// ErrPMSTokenMismatch : il n'est pas établi que le jeton est celui du compte
// associé. Enveloppe ErrPMSNeedsToken pour que la console affiche « il faut le
// jeton de cette personne ».
var ErrPMSTokenMismatch = fmt.Errorf("plexwatch: this token is not known to belong to this account: %w", ErrPMSNeedsToken)

// pseCheckAccountToken exige une preuve que token est celui du compte associé.
// L'état « vu » d'une bibliothèque et les scrobbles appartiennent au compte du
// jeton, pas à accountID.
//   - compte propriétaire : le jeton doit être administrateur du serveur ;
//   - autre compte : le jeton ne doit pas être administrateur, et l'historique
//     qu'il voit (limité par Plex à son propre compte) doit contenir au moins
//     une lecture, toutes de ce compte.
//
// Un jeton refusé par le serveur renvoie ErrPMSToken.
func pseCheckAccountToken(ctx context.Context, c *pmsClient, owner bool, serverToken, token string, accountID int64) error {
	if token == serverToken {
		if owner {
			return nil
		}
		return ErrPMSTokenMismatch
	}
	_, err := c.ownerAccount(ctx, token)
	admin := err == nil
	if err != nil && !errors.Is(err, ErrPMSNotOwner) && !errors.Is(err, ErrPMSToken) {
		return err
	}
	if owner && admin {
		return nil
	}
	if admin {
		return ErrPMSTokenMismatch
	}
	q := url.Values{}
	q.Set("sort", "viewedAt:desc")
	q.Set("X-Plex-Container-Start", "0")
	q.Set("X-Plex-Container-Size", "200")
	var out pmsContainer
	if err := c.get(ctx, "/status/sessions/history/all", q, token, &out); err != nil {
		var st *StatusError
		if errors.As(err, &st) {
			switch st.Status {
			case http.StatusUnauthorized:
				return ErrPMSToken
			case http.StatusForbidden:
				if c.pseBlocked(ctx) {
					return err
				}
				return ErrPMSTokenMismatch
			}
		}
		return err
	}
	if owner || len(out.MediaContainer.Metadata) == 0 {
		return ErrPMSTokenMismatch
	}
	for _, h := range out.MediaContainer.Metadata {
		if int64(h.AccountID) != accountID {
			return ErrPMSTokenMismatch
		}
	}
	return nil
}

// pseGuardAccountToken contrôle une association avant toute utilisation de son
// jeton (envoi ou import complet). Sans preuve que le jeton est le bon, l'envoi
// et les imports complets sont coupés ; la lecture de l'historique, filtrée par
// compte avec le jeton du serveur, continue. stop signale que la passe ne doit
// pas utiliser le jeton.
func (s *Servers) pseGuardAccountToken(ctx context.Context, p *pmsPair) (stop bool, err error) {
	if p.writeToken == "" || (p.direction&pmsSend == 0 && p.inBackfill == pmsBackfillIdle) {
		return false, nil
	}
	// Sans jeton enregistré (propriétaire ou partage plex.tv), ou avec un jeton
	// issu d'une connexion Plex au compte contrôlé, il n'y a rien à prouver.
	if p.sealedToken == "" || p.verified {
		return false, nil
	}
	err = pseCheckAccountToken(ctx, p.client, p.owner, p.serverToken, p.writeToken, p.accountID)
	switch {
	case err == nil:
		return false, nil
	case errors.Is(err, ErrPMSToken):
		// Jeton révoqué : rien n'est coupé, un nouveau jeton suffira.
		return true, nil
	case !errors.Is(err, ErrPMSTokenMismatch):
		return false, err
	}
	// token=? : un jeton remplacé pendant le contrôle ne doit pas être puni.
	// Un import complet déjà commencé a ramené le curseur au début : il repart
	// de maintenant, sinon la lecture incrémentale terminerait l'import coupé.
	restart := s.now().Add(-5 * time.Minute).Unix()
	res, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms_viewer SET direction=direction&?,token='',out_backfill=0,
		in_cursor=CASE WHEN in_backfill NOT IN (?,?) THEN ? ELSE in_cursor END,
		in_skip=CASE WHEN in_backfill NOT IN (?,?) THEN 0 ELSE in_skip END,
		in_backfill=0
		WHERE server_id=? AND account_id=? AND lease=? AND token=?`, pmsReceive,
		pmsBackfillIdle, pmsBackfillQueued, restart, pmsBackfillIdle, pmsBackfillQueued,
		p.serverID, p.accountID, p.lease, p.sealedToken)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		// Jeton remplacé depuis le chargement : cette passe est périmée et
		// ne doit ni lire, ni envoyer, ni enregistrer de curseur.
		p.direction = 0
		return true, err
	}
	if p.inBackfill != pmsBackfillIdle && p.inBackfill != pmsBackfillQueued {
		p.inCursor, p.inSkip = restart, 0
	}
	p.direction &= pmsReceive
	p.inBackfill, p.outBackfill = pmsBackfillIdle, pmsBackfillIdle
	return true, nil
}
