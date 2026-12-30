package store

import (
	"context"
	"database/sql"
)

// RegisterApplyByDialect binds a migration that needs the dialect inside
// the transaction. A *sql.Tx does not expose its driver.
func RegisterApplyByDialect(component string, version int, fn func(context.Context, *sql.Tx, Dialect) error) {
	if fn == nil {
		panic("store: RegisterApplyByDialect requires a function")
	}
	RegisterSQLiteApply(component, version, func(ctx context.Context, tx *sql.Tx) error { return fn(ctx, tx, SQLite) })
	RegisterPostgresApply(component, version, func(ctx context.Context, tx *sql.Tx) error { return fn(ctx, tx, Postgres) })
}

// TableHasColumn queries schema metadata with a fixed result shape. Reusing
// a prepared SELECT * after ALTER TABLE would invalidate its result type on
// PostgreSQL, including between migrations in the same transaction.
func TableHasColumn(ctx context.Context, tx *sql.Tx, dialect Dialect, table, column string) (bool, error) {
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

const moveRowIDColumn = "remix_sqlite_rowid"

// Populated during package initialization, alongside the table migrations.
var moveRowIDTables = make(map[string]bool)

// RegisterMoveRowID lets a keyless history table retain duplicate rows during
// live copy and journal replay. Native PostgreSQL inserts leave the copy key
// NULL. SQLite keeps its original schema, including the implicit rowid.
func RegisterMoveRowID(table, component string, createdAt int) {
	migration := "remix_move_" + table
	RegisterAfterVersion(migration, 1, component, createdAt)
	Register(migration, 1, "SELECT 1;")
	RegisterDialect(migration, 1, Postgres, "ALTER TABLE "+quoteIdent(table)+" ADD COLUMN "+moveRowIDColumn+" BIGINT;")
	RegisterLocalColumn(table, moveRowIDColumn)
	moveRowIDTables[table] = true
}
