package themes

import (
	"context"
	"reflect"
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

// SetWatchlistPreview is wired once before serving the console. Only an
// explicit preview may contact SeerrNG here. Viewer requests use the mirror.
func (s *Service) SetWatchlistPreview(fn func(context.Context, requests.Requester, string) ([]core.RatingKey, error)) {
	s.watchlistPreview = fn
}

// Wake the importer when bindings change, independently of other library edits.
func (s *Service) SetWatchlistWake(wake func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchlistWake = wake
}

// WatchlistAccounts returns only account identifiers. The worker rechecks
// them before committing a network response, without copying unrelated rules.
func (s *Service) WatchlistAccounts() []requests.Requester {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return watchlistAccounts(s.libs)
}

func watchlistAccounts(libs []Library) []requests.Requester {
	var out []requests.Requester
	for _, l := range libs {
		if l.ContentMode == ContentSeerrWatchlist && l.Visibility != nil && l.Visibility.Watchlist != nil {
			out = append(out, *l.Visibility.Watchlist)
		}
	}
	return out
}

// A legacy writer can change the mode while leaving the account in the saved
// policy. Never fall back to unfiltered collections in that inconsistent state.
func (l Library) watchlistBound() bool {
	return l.ContentMode == ContentSeerrWatchlist || l.Visibility != nil && l.Visibility.Watchlist != nil
}

func (l Library) validateContent() error {
	if !validContentMode(l.ContentMode) {
		return invalid("mode de contenu inconnu")
	}
	if _, err := compileVisibility(l.Visibility); err != nil {
		return invalid("règles de visibilité : %v", err)
	}
	if l.ContentMode != ContentSeerrWatchlist {
		if l.Visibility != nil && l.Visibility.Watchlist != nil {
			return invalid("compte de suivi réservé au mode liste de suivi SeerrNG")
		}
		return nil
	}
	if len(l.Collections) != 0 || len(l.SourceIDs) != 0 || l.Preset != "" {
		return invalid("une liste de suivi SeerrNG ne peut pas contenir de collection, de source ou de modèle")
	}
	if l.Visibility == nil || l.Visibility.Watchlist == nil || !l.Visibility.Watchlist.WatchlistConfigured() {
		return invalid("choisissez un compte de suivi du serveur SeerrNG actif")
	}
	return nil
}

// Never inherit an implicit "all" when switching to a personal list. An
// existing list may be hidden by selecting no viewers or renamed by a client
// omitting the sharing policy for the same account.
func (l Library) validateWatchlistSharing(saved Library) error {
	if l.ContentMode != ContentSeerrWatchlist {
		return nil
	}
	if saved.ContentMode == ContentSeerrWatchlist {
		if l.Users != nil || (l.Visibility != nil && saved.Visibility != nil &&
			reflect.DeepEqual(l.Visibility.Watchlist, saved.Visibility.Watchlist)) {
			return nil
		}
	} else if l.Users != nil && (l.Users.All || len(l.Users.IDs) > 0) {
		return nil
	}
	return invalid("choisissez les spectateurs de la liste de suivi SeerrNG")
}

// Frontends may still hold a section descriptor after an edit or a deletion.
// Do not use an old authorization to read a newly assigned account, or vice versa.
func (s *Service) currentWatchlist(l Library) bool {
	if l.ContentMode != ContentSeerrWatchlist || l.Users == nil || l.Visibility == nil ||
		l.Visibility.Watchlist == nil || l.Visibility.Requester != nil || !l.Visibility.Watchlist.WatchlistConfigured() {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, current := range s.libs {
		if current.ID == l.ID {
			return current.ContentMode == l.ContentMode && current.Type == l.Type &&
				current.AllLanguages == l.AllLanguages && len(current.Collections) == 0 && current.Preset == "" &&
				current.Users != nil && current.Users.All == l.Users.All && slices.Equal(current.Users.IDs, l.Users.IDs) &&
				reflect.DeepEqual(current.Visibility, l.Visibility)
		}
	}
	return false
}

// WatchlistKeys returns the locally recognized, visible members of a saved
// list, in SeerrNG order, for scoped quality and indexing settings.
func (s *Service) WatchlistKeys(ctx context.Context, l Library) ([]core.RatingKey, error) {
	return s.watchlistKeys(ctx, l, l.Type)
}

func (s *Service) watchlistKeys(ctx context.Context, l Library, typ string) ([]core.RatingKey, error) {
	if !s.currentWatchlist(l) {
		return nil, nil
	}
	keys, err := l.Visibility.Watchlist.WatchlistKeys(ctx, s.db, typ)
	if err != nil {
		return nil, err
	}
	return s.filterKeys(ctx, keys, l.Visibility)
}
