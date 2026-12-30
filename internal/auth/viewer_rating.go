package auth

import (
	"context"
	"database/sql"
	"strings"

	"github.com/braedonsaunders/ether/internal/contentrating"
	"github.com/braedonsaunders/ether/internal/core"
)

// SetViewerMaxRating changes only the content ceiling without overwriting other viewer settings.
func (s *Service) SetViewerMaxRating(ctx context.Context, id int64, rating string) error {
	return s.setViewerMaxRating(ctx, id, rating, 1, nil)
}

// SetManagedViewerMaxRating updates the rating of an active non-owner after
// the caller has authorized management of that viewer.
func (s *Service) SetManagedViewerMaxRating(ctx context.Context, id int64, current, rating string) error {
	return s.setViewerMaxRating(ctx, id, rating, 0, &current)
}

func (s *Service) setViewerMaxRating(ctx context.Context, id int64, rating string, owner int, expected *string) error {
	if err := s.writeViewerRating(ctx, s.db, id, rating, owner, expected); err != nil {
		return err
	}
	return s.publishViewerRating(ctx, id, rating, "owner")
}

// StageManagedViewerRating returns the cache and event publication to run
// only after the transaction containing the policy change commits.
func (s *Service) StageManagedViewerRating(ctx context.Context, tx *sql.Tx, id int64, current, rating, actor string) (func() error, error) {
	if err := s.writeViewerRating(ctx, tx, id, rating, 0, &current); err != nil {
		return nil, err
	}
	return func() error { return s.publishViewerRating(ctx, id, rating, actor) }, nil
}

type ratingWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s *Service) writeViewerRating(ctx context.Context, db ratingWriter, id int64, rating string, owner int, expected *string) error {
	rating = strings.ToUpper(strings.TrimSpace(rating))
	if rating != "" && int(contentrating.LevelOf(rating)) == 0 {
		return core.ErrNotAvailable
	}
	query := `UPDATE auth_users SET max_content_rating=?,updated_at=? WHERE id=? AND active=1 AND is_owner=?`
	args := []any{rating, s.o.Now().Unix(), id, owner}
	if expected != nil {
		query += ` AND max_content_rating=?`
		args = append(args, *expected)
	}
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return core.ErrUnauthorized
	}
	return nil
}

func (s *Service) publishViewerRating(ctx context.Context, id int64, rating, actor string) error {
	rating = strings.ToUpper(strings.TrimSpace(rating))
	s.accessChanged()
	if err := s.reload(ctx); err != nil {
		return err
	}
	s.notify("")
	var name string
	var streamLimit int
	var libs []core.LibraryID
	if u, e := s.User(ctx, id); e == nil && u != nil {
		name = u.Username
		if name == "" {
			name = u.Title
		}
		streamLimit = u.StreamLimit
		libs = u.AllowedLibraries
	}
	s.emitViewerEvent(ViewerEvent{
		Kind:             "access_changed",
		ViewerID:         id,
		Username:         name,
		StreamLimit:      streamLimit,
		MaxContentRating: rating,
		AllowedLibraries: libs,
		Actor:            actor,
	})
	return nil
}
