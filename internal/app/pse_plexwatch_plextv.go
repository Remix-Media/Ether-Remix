package app

import (
	"context"
	"sort"
	"strings"

	"github.com/braedonsaunders/ether/internal/plextv"
	"github.com/braedonsaunders/ether/internal/plexwatch"
)

// pseServerPlexTV branche la synchronisation des serveurs Plex liés sur plex.tv.
type pseServerPlexTV struct{ c *plextv.Client }

func newPSEServerPlexTV(a *App, clientID string) (*pseServerPlexTV, error) {
	id := plextv.AppIdentity(*a.cfg.Get(), "")
	id.ClientIdentifier = clientID
	c, err := plextv.New(plextv.Options{BaseURL: parityPlexTVBaseURL(), HTTPClient: a.opts.plextvHTTP, Identity: id, Logger: a.log})
	if err != nil {
		return nil, err
	}
	return &pseServerPlexTV{c}, nil
}

func (p *pseServerPlexTV) ShareTokens(ctx context.Context, ownerToken, machineID string) (map[int64]string, error) {
	id := p.c.Identity()
	id.ClientIdentifier = machineID
	shares, err := p.c.WithIdentity(id).SharedServers(ctx, ownerToken)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(shares))
	for _, f := range shares {
		if !f.Pending {
			out[f.PlexID] = f.Token
		}
	}
	return out, nil
}

func (p *pseServerPlexTV) CreatePIN(ctx context.Context) (int64, string, string, error) {
	pin, err := p.c.CreatePIN(ctx)
	if err != nil {
		return 0, "", "", err
	}
	return pin.ID, pin.Code, p.c.AuthURL(pin, ""), nil
}

func (p *pseServerPlexTV) CheckPIN(ctx context.Context, id int64, code string) (string, error) {
	pin, err := p.c.CheckPIN(ctx, id, code)
	if err != nil {
		return "", err
	}
	return pin.AuthToken, nil
}

func (p *pseServerPlexTV) AccountID(ctx context.Context, accountToken string) (int64, error) {
	a, err := p.c.User(ctx, accountToken)
	if err != nil {
		return 0, err
	}
	return a.ID, nil
}

func (p *pseServerPlexTV) ServerToken(ctx context.Context, accountToken, machineID string) (string, error) {
	r, err := p.c.FindServer(ctx, accountToken, machineID)
	if err != nil {
		return "", err
	}
	return r.AccessToken, nil
}

func (p *pseServerPlexTV) OwnedServers(ctx context.Context, accountToken string) ([]plexwatch.PlexOwnedServer, error) {
	rs, err := p.c.Resources(ctx, accountToken)
	if err != nil {
		return nil, err
	}
	var out []plexwatch.PlexOwnedServer
	for _, r := range rs {
		if !r.Owned || !r.ProvidesServer() || r.ClientIdentifier == "" || r.AccessToken == "" {
			continue
		}
		conns := make([]plextv.ResourceConnection, 0, len(r.Connections))
		for _, c := range r.Connections {
			if !c.Relay && c.URI != "" {
				conns = append(conns, c)
			}
		}
		// Un domaine choisi par le propriétaire d'abord, puis l'accès distant,
		// puis le réseau local.
		rank := func(c plextv.ResourceConnection) int {
			switch {
			case c.Local:
				return 2
			case strings.Contains(c.URI, ".plex.direct"):
				return 1
			default:
				return 0
			}
		}
		sort.SliceStable(conns, func(i, j int) bool { return rank(conns[i]) < rank(conns[j]) })
		server := plexwatch.PlexOwnedServer{MachineID: r.ClientIdentifier, Name: r.Name, Token: r.AccessToken}
		for _, c := range conns[:min(len(conns), 12)] {
			server.URLs = append(server.URLs, strings.TrimRight(c.URI, "/"))
		}
		out = append(out, server)
	}
	return out, nil
}
