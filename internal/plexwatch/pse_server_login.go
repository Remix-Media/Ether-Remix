package plexwatch

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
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

// ErrPMSAddressNotPublished : l'adresse choisie n'est pas une de celles que
// plex.tv publie pour ce serveur.
var ErrPMSAddressNotPublished = errors.New("plexwatch: plex.tv does not publish that address for this server")

const (
	pseLoginTTL   = 15 * time.Minute
	pseProbeLimit = 6 * time.Second
)

type pseLoginSession struct {
	servers map[string]PlexOwnedServer
	expires time.Time
}

type pseLogins struct {
	mu      sync.Mutex
	pending map[string]psePending
	m       map[string]pseLoginSession
}

// StartServerLogin ouvre une connexion plex.tv pour le propriétaire.
func (s *Servers) StartServerLogin(ctx context.Context) (PMSPlexLogin, error) {
	if s.plexTV == nil {
		return PMSPlexLogin{}, ErrPMSInvalid
	}
	return s.pseStartLogin(ctx, 0, 0)
}

// CheckServerLogin interroge la connexion et, une fois validée, renvoie les
// serveurs du compte.
func (s *Servers) CheckServerLogin(ctx context.Context, login string) (PMSServerLogin, error) {
	if s.plexTV == nil {
		return PMSServerLogin{}, ErrPMSInvalid
	}
	account, err := s.pseAccountToken(ctx, login, 0, 0)
	if err != nil || account == "" {
		return PMSServerLogin{}, err
	}
	owned, err := s.plexTV.OwnedServers(ctx, account)
	if err != nil {
		return PMSServerLogin{}, err
	}
	out := PMSServerLogin{Done: true, Session: rand.Text(), Servers: make([]PMSServerChoice, len(owned))}
	servers := map[string]PlexOwnedServer{}
	var wg sync.WaitGroup
	for i, o := range owned {
		// Même forme que l'adresse soumise à l'enregistrement.
		urls := make([]string, 0, len(o.URLs))
		for _, raw := range o.URLs {
			if u, err := parsePMSURL(raw); err == nil {
				urls = append(urls, u.String())
			}
		}
		o.URLs = urls
		servers[o.MachineID] = o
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
	s.logins.m[out.Session] = pseLoginSession{servers: servers, expires: s.now().Add(pseLoginTTL)}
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

// pseLoginToken renvoie le jeton du serveur choisi dans une connexion. Il n'est
// rendu que pour une adresse publiée par plex.tv pour ce serveur, ou déjà
// enregistrée pour lui (savedURL), et qui répond comme lui : /identity seul se
// falsifie, une adresse saisie ne suffit pas.
func (s *Servers) pseLoginToken(ctx context.Context, session, machineID, baseURL, savedURL string) (string, error) {
	s.logins.mu.Lock()
	sess, ok := s.logins.m[session]
	s.logins.mu.Unlock()
	server := sess.servers[machineID]
	if !ok || !s.now().Before(sess.expires) || server.Token == "" {
		return "", ErrPMSLoginExpired
	}
	u, err := parsePMSURL(baseURL)
	if err != nil {
		return "", err
	}
	if u.String() != savedURL && !slices.Contains(server.URLs, u.String()) {
		return "", ErrPMSAddressNotPublished
	}
	if err := s.pseIsServer(ctx, u.String(), machineID); err != nil {
		return "", err
	}
	return server.Token, nil
}

// AddFromLogin ajoute un serveur choisi dans une connexion Plex.
func (s *Servers) AddFromLogin(ctx context.Context, session, machineID, name, baseURL string) (PMSServer, error) {
	token, err := s.pseLoginToken(ctx, session, machineID, baseURL, "")
	if err != nil {
		return PMSServer{}, err
	}
	return s.Add(ctx, name, baseURL, token)
}

// UpdateFromLogin renouvelle l'accès à un serveur déjà lié.
func (s *Servers) UpdateFromLogin(ctx context.Context, id int64, session, machineID, name, baseURL string) (PMSServer, error) {
	row, err := s.loadServer(ctx, id)
	if err != nil {
		return PMSServer{}, err
	}
	if machineID != row.machineID {
		return PMSServer{}, ErrPMSDifferentServer
	}
	token, err := s.pseLoginToken(ctx, session, machineID, baseURL, row.baseURL)
	if err != nil {
		return PMSServer{}, err
	}
	return s.Update(ctx, id, name, baseURL, token)
}
