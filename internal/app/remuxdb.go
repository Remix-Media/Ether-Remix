package app

import (
	"path/filepath"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/remuxdb"
)

// newRemuxDB starts the RemuxDB lookups behind version details. They stay
// idle until the owner turns remuxdb.enabled on.
func (a *App) newRemuxDB() *remuxdb.Service {
	var dir string
	if a.opts.DataDir != "" {
		dir = filepath.Join(a.opts.DataDir, "cache", "remuxdb")
	}
	svc := remuxdb.New(remuxdb.Options{
		CacheDir: dir,
		Config:   func() config.RemuxDB { return a.cfg.Read().RemuxDB },
		OnUpdate: func() {
			if a.resolver != nil {
				a.resolver.RefreshDetailVariants()
			}
		},
	})
	a.closers = append(a.closers, svc.Close)
	return svc
}
