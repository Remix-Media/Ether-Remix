package app

import (
	"context"

	"github.com/braedonsaunders/ether/internal/plexwatch"
)

// « Se connecter avec Plex » côté console. plexServersAdmin masque
// *plexwatch.Servers : seules ces méthodes, qui ne rendent aucun jeton, passent.

func (p plexServersAdmin) StartPlexLogin(ctx context.Context, id, accountID int64) (plexwatch.PMSPlexLogin, error) {
	return p.svc.StartPlexLogin(ctx, id, accountID)
}
func (p plexServersAdmin) FinishPlexLogin(ctx context.Context, id, accountID int64, login string) (bool, error) {
	return p.svc.FinishPlexLogin(ctx, id, accountID, login)
}
func (p plexServersAdmin) StartServerLogin(ctx context.Context) (plexwatch.PMSPlexLogin, error) {
	return p.svc.StartServerLogin(ctx)
}
func (p plexServersAdmin) CheckServerLogin(ctx context.Context, login string) (plexwatch.PMSServerLogin, error) {
	return p.svc.CheckServerLogin(ctx, login)
}
func (p plexServersAdmin) AddFromLogin(ctx context.Context, session, machineID, name, baseURL string) (plexwatch.PMSServer, error) {
	return p.svc.AddFromLogin(ctx, session, machineID, name, baseURL)
}
func (p plexServersAdmin) UpdateFromLogin(ctx context.Context, id int64, session, machineID, name, baseURL string) (plexwatch.PMSServer, error) {
	srv, err := p.svc.UpdateFromLogin(ctx, id, session, machineID, name, baseURL)
	p.app.invalidateUploadLinks()
	return srv, err
}
