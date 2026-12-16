package plexwatch

import (
	"context"
	"crypto/rand"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// « Se connecter avec Plex » pour ajouter ou renouveler un serveur lié : le
// propriétaire se connecte sur plex.tv et choisit un de ses serveurs. Les
// jetons restent ici ; la console ne reçoit qu'un identifiant de session.

// PlexOwnedServer est un serveur que possède le compte plex.tv connecté.
type PlexOwnedServer struct {
	MachineID string
	Name      string
	Token     string
	URLs      []string
}

// PMSServerChoice est un serveur proposé à la console, sans jeton.
type PMSServerChoice struct {
	MachineID string `json:"machineId"`
	Name      string `json:"name"`
	// URL est la première adresse publiée qui répond depuis Ether, "" sinon.
	URL string `json:"url"`
}

// PMSServerLogin est l'état d'une connexion du propriétaire.
type PMSServerLogin struct {
	Done    bool              `json:"done"`
	Session string            `json:"session,omitempty"`
	Servers []PMSServerChoice `json:"servers,omitempty"`
}

const (
	pseLoginTTL   = 15 * time.Minute
	pseProbeLimit = 6 * time.Second
)

type pseLoginSession struct {
	tokens  map[string]string
	expires time.Time
}

type pseLogins struct {
	mu sync.Mutex
	m  map[string]pseLoginSession
}

// StartServerLogin ouvre une connexion plex.tv pour le propriétaire.
func (s *Servers) StartServerLogin(ctx context.Context) (PMSPlexLogin, error) {
	if s.plexTV == nil {
		return PMSPlexLogin{}, ErrPMSInvalid
	}
	pin, code, url, err := s.plexTV.CreatePIN(ctx)
	if err != nil {
		return PMSPlexLogin{}, err
	}
	return PMSPlexLogin{PIN: pin, Code: code, URL: url}, nil
}

// CheckServerLogin interroge la connexion et, une fois validée, renvoie les
// serveurs du compte.
func (s *Servers) CheckServerLogin(ctx context.Context, pin int64, code string) (PMSServerLogin, error) {
	if s.plexTV == nil || pin <= 0 || code == "" || len(code) > 512 {
		return PMSServerLogin{}, ErrPMSInvalid
	}
	account, err := s.plexTV.CheckPIN(ctx, pin, code)
	if errors.Is(err, core.ErrNotFound) {
		return PMSServerLogin{}, ErrPMSLoginExpired
	}
	if err != nil || account == "" {
		return PMSServerLogin{}, err
	}
	owned, err := s.plexTV.OwnedServers(ctx, account)
	if err != nil {
		return PMSServerLogin{}, err
	}
	out := PMSServerLogin{Done: true, Session: rand.Text(), Servers: make([]PMSServerChoice, len(owned))}
	tokens := map[string]string{}
	var wg sync.WaitGroup
	for i, o := range owned {
		tokens[o.MachineID] = o.Token
		out.Servers[i] = PMSServerChoice{MachineID: o.MachineID, Name: o.Name}
		wg.Add(1)
		go func() {
			defer wg.Done()
			out.Servers[i].URL = s.pseReachableURL(ctx, o)
		}()
	}
	wg.Wait()
	sort.SliceStable(out.Servers, func(i, j int) bool {
		return strings.ToLower(out.Servers[i].Name) < strings.ToLower(out.Servers[j].Name)
	})
	s.logins.mu.Lock()
	defer s.logins.mu.Unlock()
	if s.logins.m == nil {
		s.logins.m = map[string]pseLoginSession{}
	}
	for id, sess := range s.logins.m {
		if !s.now().Before(sess.expires) {
			delete(s.logins.m, id)
		}
	}
	s.logins.m[out.Session] = pseLoginSession{tokens: tokens, expires: s.now().Add(pseLoginTTL)}
	return out, nil
}

// pseReachableURL essaie sans jeton les adresses publiées par plex.tv, dans
// leur ordre de préférence, et ne retient que celles qui répondent comme ce
// serveur.
func (s *Servers) pseReachableURL(ctx context.Context, o PlexOwnedServer) string {
	ctx, cancel := context.WithTimeout(ctx, pseProbeLimit)
	defer cancel()
	found := make([]bool, len(o.URLs))
	var wg sync.WaitGroup
	for i, u := range o.URLs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			found[i] = s.pseIsServer(ctx, u, o.MachineID) == nil
		}()
	}
	wg.Wait()
	for i, ok := range found {
		if ok {
			return o.URLs[i]
		}
	}
	return ""
}

// pseIsServer vérifie, sans jeton, que baseURL répond comme le serveur machineID.
func (s *Servers) pseIsServer(ctx context.Context, baseURL, machineID string) error {
	c, err := s.clientFor(baseURL)
	if err != nil {
		return err
	}
	got, _, err := c.identity(ctx, "")
	if err != nil {
		return c.pseMapError(ctx, err)
	}
	if got != machineID {
		return ErrPMSDifferentServer
	}
	return nil
}

// ServerLoginToken renvoie le jeton du serveur choisi dans une connexion. Il
// n'est rendu que si baseURL répond comme ce serveur : le jeton ne part jamais
// vers une autre adresse.
func (s *Servers) ServerLoginToken(ctx context.Context, session, machineID, baseURL string) (string, error) {
	s.logins.mu.Lock()
	sess, ok := s.logins.m[session]
	s.logins.mu.Unlock()
	token := sess.tokens[machineID]
	if !ok || !s.now().Before(sess.expires) || token == "" {
		return "", ErrPMSLoginExpired
	}
	if err := s.pseIsServer(ctx, baseURL, machineID); err != nil {
		return "", err
	}
	return token, nil
}
