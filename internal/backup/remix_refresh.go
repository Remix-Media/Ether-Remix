package backup

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

const refreshMigration = "remix_backup_inventory"

var errRefreshSuperseded = errors.New("another node already completed the backup refresh or changed its destination")

func init() {
	// Older PostgreSQL bundles could omit the Remix tables. Ask for one
	// normal maintenance pass on installations with a previous snapshot.
	// Do not change the stored schedule or turn disabled backups back on.
	store.RegisterAfterVersion(refreshMigration, 1, "backup", 5)
	store.Register(refreshMigration, 1, "SELECT 1;")
	store.RegisterDialect(refreshMigration, 1, store.Postgres, `
        ALTER TABLE backup_settings ADD COLUMN remix_refresh_at BIGINT NOT NULL DEFAULT 0;
        UPDATE backup_settings SET remix_refresh_at=FLOOR(EXTRACT(EPOCH FROM CURRENT_TIMESTAMP))::BIGINT
        WHERE id=1 AND last_run>0;`)
	store.RegisterLocalColumn("backup_settings", "remix_refresh_at")

	// The replacement snapshot itself contains the pre-publication marker.
	// It belongs to the source installation, never to a restored server.
	store.RegisterRestore(refreshMigration, func(ctx context.Context, _ *sql.Tx) (func(context.Context, *sql.Tx) error, error) {
		if store.RestoreDialect(ctx) != store.Postgres || store.RestoreSourceVersion(ctx, refreshMigration) == 0 {
			return nil, nil
		}
		return func(ctx context.Context, tx *sql.Tx) error {
			if !store.RestoreImportedTable(ctx, "backup_settings") {
				return nil
			}
			_, err := tx.ExecContext(ctx, `UPDATE backup_settings SET remix_refresh_at=0 WHERE id=1 AND remix_refresh_at<>0`)
			return err
		}, nil
	})
}

// NextDue preserves the original deadline if the ordinary backup is overdue.
func (v Settings) NextDue() time.Time {
	due := time.Unix(v.LastRun, 0).Add(time.Duration(v.IntervalHours) * time.Hour)
	if v.RemixRefreshAt > 0 && v.RemixRefreshAt < due.Unix() {
		return time.Unix(v.RemixRefreshAt, 0)
	}
	return due
}
