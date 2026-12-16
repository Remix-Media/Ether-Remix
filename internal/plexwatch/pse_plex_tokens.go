package plexwatch

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// Jetons des personnes d'un serveur Plex lié. Personne ne les saisit : ils
// viennent de plex.tv, soit par les partages du propriétaire (comme Tautulli),
// soit par une connexion « Se connecter avec Plex » de la personne elle-même.

// PlexTV est ce dont la synchronisation a besoin côté plex.tv.
type PlexTV interface {
	// ShareTokens : jeton d'accès à ce serveur de chaque compte à qui il est
	// partagé, par identifiant de compte plex.tv.
	ShareTokens(ctx context.Context, ownerToken, machineID string) (map[int64]string, error)
	CreatePIN(ctx context.Context) (id int64, code, url string, err error)
	// CheckPIN renvoie "" tant que la personne n'a pas validé, et
	// core.ErrNotFound quand le code a expiré.
	CheckPIN(ctx context.Context, id int64, code string) (accountToken string, err error)
	AccountID(ctx context.Context, accountToken string) (int64, error)
	// ServerToken renvoie core.ErrNotFound si le compte n'a pas accès au serveur.
	ServerToken(ctx context.Context, accountToken, machineID string) (string, error)
}

var (
	ErrPMSWrongAccount = errors.New("plexwatch: that Plex sign-in is another account")
	ErrPMSNoAccess     = errors.New("plexwatch: that Plex account has no access to this server")
	ErrPMSLoginExpired = errors.New("plexwatch: that Plex sign-in expired")
	errPMSNoShare      = errors.New("plexwatch: plex.tv lists no share of this server for this person")
	errPMSPlexTV       = errors.New("plexwatch: plex.tv could not list this server's shares")
)

const (
	pseShareTTL     = 10 * time.Minute
	pseShareRetry   = time.Minute
	pseShareTimeout = 10 * time.Second
	// pseVerifiedToken précède, dans la valeur scellée, un jeton issu d'une
	// connexion Plex. Un jeton saisi ne peut pas contenir de saut de ligne.
	pseVerifiedToken = "plex-verified\n"
)

type pseShareEntry struct {
	tokens  map[int64]string
	err     error
	expires time.Time
}

type pseShares struct {
	mu sync.Mutex
	m  map[string]pseShareEntry
}

// pseShareToken renvoie le jeton de partage de accountID, "" s'il n'y en a pas.
// Un partage retiré cesse d'être servi au plus tard après pseShareTTL. Un
// échec de plex.tv n'est jamais pris pour une absence de partage.
func (s *Servers) pseShareToken(ctx context.Context, machineID, ownerToken string, accountID int64) (string, error) {
	if s.plexTV == nil || machineID == "" || ownerToken == "" || accountID <= 1 {
		return "", nil
	}
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	key := machineID + "\x00" + ownerToken
	e, ok := s.shares.m[key]
	if !ok || !s.now().Before(e.expires) {
		c, cancel := context.WithTimeout(ctx, pseShareTimeout)
		tokens, err := s.plexTV.ShareTokens(c, ownerToken, machineID)
		cancel()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		e = pseShareEntry{tokens: tokens, expires: s.now().Add(pseShareTTL)}
		if err != nil {
			e = pseShareEntry{err: fmt.Errorf("%w: %v", errPMSPlexTV, err), expires: s.now().Add(pseShareRetry)}
		}
		if s.shares.m == nil {
			s.shares.m = map[string]pseShareEntry{}
		}
		s.shares.m[key] = e
	}
	if e.err != nil {
		return "", e.err
	}
	tok := e.tokens[accountID]
	if tok == ownerToken {
		return "", nil
	}
	return tok, nil
}

func (s *Servers) pseHasShare(ctx context.Context, row pmsServerRow, accountID int64) bool {
	owner, err := s.open(row.token, row.machineID)
	if err != nil {
		return false
	}
	tok, err := s.pseShareToken(ctx, row.machineID, owner, accountID)
	return err == nil && tok != ""
}

// pseOpenAccountToken ouvre le jeton enregistré d'une association. verified :
// il vient d'une connexion Plex dont le compte a été contrôlé.
func (s *Servers) pseOpenAccountToken(stored, machineID string, accountID int64) (token string, verified bool, err error) {
	if token, err = s.open(stored, machineID, "account", strconv.FormatInt(accountID, 10)); err != nil {
		return "", false, err
	}
	token, verified = strings.CutPrefix(token, pseVerifiedToken)
	return token, verified, nil
}

// pseResolveShareToken donne à la passe le jeton de partage de la personne
// quand un envoi ou un import complet en a besoin et qu'aucun jeton n'est
// enregistré. Sans jeton, la lecture de l'historique continue et stop est vrai.
func (s *Servers) pseResolveShareToken(ctx context.Context, p *pmsPair) (stop bool, err error) {
	if s.plexTV == nil || p.owner || p.writeToken != "" || (p.direction&pmsSend == 0 && p.inBackfill == pmsBackfillIdle) {
		return false, nil
	}
	tok, terr := s.pseShareToken(ctx, p.machineID, p.serverToken, p.accountID)
	if terr == nil && tok != "" {
		p.writeToken = tok
		return false, nil
	}
	if terr == nil {
		if err := s.pseCancelBackfills(ctx, p); err != nil {
			return true, err
		}
	}
	if p.direction&pmsReceive != 0 && p.inBackfill == pmsBackfillIdle {
		if err := s.pull(ctx, p); err != nil {
			return true, err
		}
		p.pulled = true
	}
	if terr != nil {
		return true, terr
	}
	return true, errPMSNoShare
}

// pseCancelBackfills abandonne les imports et envois complets d'une personne
// qui n'est plus dans les partages. Un import commencé a ramené le curseur au
// début : la lecture incrémentale repart de maintenant.
func (s *Servers) pseCancelBackfills(ctx context.Context, p *pmsPair) error {
	if p.inBackfill == pmsBackfillIdle && p.outBackfill == pmsBackfillIdle {
		return nil
	}
	cursor, skip := p.inCursor, p.inSkip
	if p.inBackfill != pmsBackfillIdle && p.inBackfill != pmsBackfillQueued {
		cursor, skip = s.now().Add(-5*time.Minute).Unix(), 0
	}
	res, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms_viewer SET in_backfill=0,out_backfill=0,in_cursor=?,in_skip=?
		WHERE server_id=? AND account_id=? AND lease=? AND token=''`, cursor, skip, p.serverID, p.accountID, p.lease)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		p.direction = 0
		return err
	}
	p.inCursor, p.inSkip = cursor, skip
	p.inBackfill, p.outBackfill = pmsBackfillIdle, pmsBackfillIdle
	return nil
}

// PMSPlexLogin est une connexion « Se connecter avec Plex » en attente.
type PMSPlexLogin struct {
	PIN  int64  `json:"pin"`
	Code string `json:"code"`
	URL  string `json:"url"`
}

func (s *Servers) pseLoginTarget(ctx context.Context, id, accountID int64) (pmsServerRow, error) {
	row, err := s.loadServer(ctx, id)
	if err != nil {
		return row, err
	}
	if s.plexTV == nil || accountID <= 1 {
		return row, ErrPMSInvalid
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM plexwatch_pms_viewer WHERE server_id=? AND account_id=? AND owner=0`, id, accountID).Scan(&n); err != nil {
		return row, err
	}
	if n == 0 {
		return row, core.ErrNotFound
	}
	return row, nil
}

// StartPlexLogin ouvre une connexion plex.tv pour une association existante.
func (s *Servers) StartPlexLogin(ctx context.Context, id, accountID int64) (PMSPlexLogin, error) {
	if _, err := s.pseLoginTarget(ctx, id, accountID); err != nil {
		return PMSPlexLogin{}, err
	}
	pin, code, url, err := s.plexTV.CreatePIN(ctx)
	if err != nil {
		return PMSPlexLogin{}, err
	}
	return PMSPlexLogin{PIN: pin, Code: code, URL: url}, nil
}

// FinishPlexLogin interroge la connexion. Une fois validée par le compte
// associé, seul son jeton pour ce serveur est conservé, scellé ; le jeton de
// compte est oublié. done est faux tant que la personne n'a pas validé.
func (s *Servers) FinishPlexLogin(ctx context.Context, id, accountID, pin int64, code string) (done bool, err error) {
	row, err := s.pseLoginTarget(ctx, id, accountID)
	if err != nil {
		return false, err
	}
	if pin <= 0 || code == "" || len(code) > 512 {
		return false, ErrPMSInvalid
	}
	account, err := s.plexTV.CheckPIN(ctx, pin, code)
	if errors.Is(err, core.ErrNotFound) {
		return false, ErrPMSLoginExpired
	}
	if err != nil || account == "" {
		return false, err
	}
	who, err := s.plexTV.AccountID(ctx, account)
	if err != nil {
		return false, err
	}
	if who != accountID {
		return false, ErrPMSWrongAccount
	}
	token, err := s.plexTV.ServerToken(ctx, account, row.machineID)
	if errors.Is(err, core.ErrNotFound) || (err == nil && token == "") {
		return false, ErrPMSNoAccess
	}
	if err != nil {
		return false, err
	}
	sealed, err := s.seal(pseVerifiedToken+token, row.machineID, "account", strconv.FormatInt(accountID, 10))
	if err != nil {
		return false, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE plexwatch_pms_viewer SET token=?,problem='',failures=0,next_allowed=0,next_run=?
		WHERE server_id=? AND account_id=? AND owner=0`, sealed, s.now().UnixNano(), id, accountID)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, errors.Join(err, core.ErrNotFound)
	}
	s.signal()
	return true, nil
}
