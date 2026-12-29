package libraries

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/layouts"
)

// AddPortableLayoutHooks lets a layout template create catalogue libraries.
// They are inserted hidden: applying the template publishes them.
func (s *Service) AddPortableLayoutHooks(hooks *layouts.PortableHooks) {
	hooks.LibrariesChanged = s.changed
	hooks.InsertLibrary = func(ctx context.Context, tx *sql.Tx, name string, mediaType core.MediaType, rules []core.LibraryExclusion, fallback string) (int64, error) {
		name = strings.TrimSpace(name)
		slug := slugify(name)
		if name == "" || slug == "" || !SupportsCatalogueKind(mediaType) {
			return 0, fmt.Errorf("%w: library needs a name and a movie or show type", ErrInvalid)
		}
		rules = core.NormalizeLibraryRules(rules)
		if _, err := s.compileCatalogueRules(ctx, rules, fallback); err != nil {
			return 0, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		id, err := nextID(ctx, tx)
		if err != nil {
			return 0, err
		}
		if err := validateLibraryReferences(rules, id); err != nil {
			return 0, err
		}
		key, err := freeKey(ctx, tx, slug)
		if err != nil {
			return 0, err
		}
		_, err = s.insert(ctx, tx, core.Library{
			ID: id, Key: key, Name: name, Source: core.LibraryCatalog, MediaType: mediaType,
			Rules: rules, VisibilityDefault: fallback, Hidden: true, Sort: int(id),
			Present: core.Presentations{Plex: &core.PlexPresentation{Base: string(mediaType)}},
		})
		return int64(id), err
	}
}
