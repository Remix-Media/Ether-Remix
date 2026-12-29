package store

import (
	"context"
	"database/sql"
)

// RegisterRemixApply supplies the dialect to repairs of overlapping migration
// numbers in published Ether and Remix databases.
func RegisterRemixApply(component string, version int, fn func(context.Context, *sql.Tx, Dialect) error) {
	RegisterSQLiteApply(component, version, func(ctx context.Context, tx *sql.Tx) error { return fn(ctx, tx, SQLite) })
	RegisterPostgresApply(component, version, func(ctx context.Context, tx *sql.Tx) error { return fn(ctx, tx, Postgres) })
}

// MigrationHasColumn asks catalog metadata with a fixed one-column result. A
// SELECT * would be prepared and cached by the PostgreSQL driver, and the
// cached plan fails when the next step adds or removes a column.
func MigrationHasColumn(ctx context.Context, tx *sql.Tx, dialect Dialect, table, column string) (bool, error) {
	query := `SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`
	if dialect == Postgres {
		query = `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name=? AND column_name=?`
	}
	var n int
	if err := tx.QueryRowContext(ctx, query, table, column).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}
