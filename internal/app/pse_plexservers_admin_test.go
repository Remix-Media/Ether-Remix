package app

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/plexwatch"
)

// Sans ces méthodes, les routes « Se connecter avec Plex » ne sont pas montées.
func TestPlexServersAdminExposesPlexLogin(t *testing.T) {
	var adapter any = plexServersAdmin{}
	if _, ok := adapter.(interface {
		StartPlexLogin(context.Context, int64, int64) (plexwatch.PMSPlexLogin, error)
		FinishPlexLogin(context.Context, int64, int64, string) (bool, error)
		StartServerLogin(context.Context) (plexwatch.PMSPlexLogin, error)
		CheckServerLogin(context.Context, string) (plexwatch.PMSServerLogin, error)
		AddFromLogin(context.Context, string, string, string, string) (plexwatch.PMSServer, error)
		UpdateFromLogin(context.Context, int64, string, string, string, string) (plexwatch.PMSServer, error)
	}); !ok {
		t.Fatal("the console adapter does not expose Plex sign-in")
	}
}
