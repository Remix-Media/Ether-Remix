package collections

import (
	"context"
	"database/sql"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/layouts"
)

// PSE-HOOK: validation, insertion transactionnelle et construction des recettes portables — voir docs/pse/FORK.fr.md
func (s *Service) AddPortableLayoutHooks(hooks *layouts.PortableHooks) {
	hooks.ValidateCollection = func(sp *core.CollectionSpec) error {
		Normalize(sp)
		return s.validate(sp)
	}
	hooks.InsertCollection = func(ctx context.Context, tx *sql.Tx, sp core.CollectionSpec) (int64, error) {
		if err := hooks.ValidateCollection(&sp); err != nil {
			return 0, err
		}
		return s.insertSpecTx(ctx, tx, sp, 0)
	}
	hooks.BuildCollections = func(ctx context.Context, ids []int64) {
		s.forgetRowMemo(ctx)
		s.notify("index")
		s.background.Start(func(parent context.Context) {
			for _, id := range ids {
				bctx, cancel := context.WithTimeout(parent, 2*time.Minute)
				_, _ = s.Rebuild(bctx, idString(id))
				cancel()
			}
		})
	}
}
