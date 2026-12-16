package app

import (
	"context"

	"github.com/braedonsaunders/ether/internal/plextv"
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
