package app

import (
	"context"

	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/pse/themes"
)

func (a *App) startSeerrWatchlists(s *requests.Service, th *themes.Service) {
	if th == nil {
		return
	}
	th.SetWatchlistPreview(s.PreviewWatchlist)
	th.SetWatchlistWake(s.WakeWatchlists)
	a.workers.Start(func(ctx context.Context) {
		s.RunWatchlists(ctx, th.WatchlistAccounts, func() {
			frontend.BumpPSEThemesGeneration()
			a.pseLangExemptChanged()
		}, func(err error) {
			a.log.Warn("synchronisation des listes de suivi SeerrNG", "err", err)
		})
	})
}
