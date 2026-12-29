package store

import (
	"context"
	"database/sql"
	"testing"
)

func TestRegisterApplyByDialectRejectsNilBeforeBinding(t *testing.T) {
	const component = "apply_by_dialect_nil"
	regMu.Lock()
	orig := append([]migration(nil), migrations...)
	regMu.Unlock()
	t.Cleanup(func() {
		regMu.Lock()
		migrations = orig
		regMu.Unlock()
	})
	Register(component, 1, "SELECT 1;")
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("nil callback was registered")
			}
		}()
		RegisterApplyByDialect(component, 1, nil)
	}()
	// Neither dialect should have a callback installed by the failed call.
	RegisterApplyByDialect(component, 1, func(context.Context, *sql.Tx, Dialect) error { return nil })
}
