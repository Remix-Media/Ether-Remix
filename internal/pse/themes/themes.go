// Package themes gère les bibliothèques à thème de PSE : des bibliothèques
// Plex supplémentaires (Services, Studios, Animes, Concerts…) dont chaque
// rangée est une collection d'Ether. L'onglet Bibliothèque montre tous les
// titres des rangées, l'onglet Recommandé une rangée par collection. Rien
// n'est téléchargé : les titres restent ceux du catalogue d'Ether, lus en
// streaming. Voir docs/pse/FORK.fr.md.
package themes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_themes", 1, `
CREATE TABLE pse_theme_libraries (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  type TEXT NOT NULL,
  collections TEXT NOT NULL DEFAULT '[]',
  position INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL DEFAULT 0
);`)
	// Exceptions de langue : bibliothèques « toutes langues » (concerts…)
	// et collections dont les titres échappent au filtre de langue.
	store.Register("pse_themes", 2, `
ALTER TABLE pse_theme_libraries ADD COLUMN all_languages INTEGER NOT NULL DEFAULT 0;
CREATE TABLE pse_theme_langfree (
  collection_id TEXT PRIMARY KEY,
  position INTEGER NOT NULL DEFAULT 0
);`)
}

func init() {
	store.Register("pse_themes", 5, `ALTER TABLE pse_theme_libraries ADD COLUMN users_json TEXT NOT NULL DEFAULT '"all"';`)
	store.Register("pse_themes", 4, `ALTER TABLE pse_theme_libraries ADD COLUMN preset_id TEXT NOT NULL DEFAULT '';
UPDATE pse_theme_libraries SET preset_id='anime' WHERE lower(trim(name)) IN ('anime','animes');`)
}

// MaxLibraries borne le nombre de bibliothèques (sections 5101 à 5199).
const MaxLibraries = frontend.PSEThemeShowOffset - 1

// Types de bibliothèque.
const (
	TypeMovie = "movie"
	TypeShow  = "show"
	TypeMixed = "mixed" // Films & séries : deux bibliothèques dans Plex
)

// Library est une bibliothèque à thème.
type Library struct {
	ContentMode string `json:"contentMode,omitempty"` // collections, alko ou seerrWatchlist

	Visibility *VisibilityPolicy `json:"visibility,omitempty"`

	SourceIDs []string `json:"sourceIds,omitempty"` // optional sources added by the console

	Users *core.UserTargets `json:"users,omitempty"` // nil preserves legacy all-user access

	Preset      string   `json:"preset,omitempty"` // modèle d’origine, conservé après renommage
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`        // movie, show ou mixed
	Collections []string `json:"collections"` // collections d'Ether, dans l'ordre des rangées
	Position    int      `json:"position"`
	// AllLanguages : ses titres échappent au filtre de langue du catalogue
	// (concerts, spectacles…), dans cette bibliothèque seulement : sans VF,
	// ils n'apparaissent ni dans Films, ni dans Séries, ni sur l'accueil.
	AllLanguages bool `json:"allLanguages"`
}

// Section renvoie le numéro de section Plex de la bibliothèque.
func (l Library) Section() int { return frontend.PSEThemeSectionBase + int(l.ID) }

// ShowSection renvoie la section Plex de la moitié Séries d'une
// bibliothèque « Films & séries ».
func (l Library) ShowSection() int { return l.Section() + frontend.PSEThemeShowOffset }

// Plex classe chaque bibliothèque comme Films ou Séries : une bibliothèque
// « Films & séries » y apparaît en deux parties.
const (
	movieSuffix = " · Films"
	showSuffix  = " · Séries"
)

// ErrInvalid signale une saisie refusée.
var ErrInvalid = errors.New("bibliothèque invalide")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w : %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Collections donne accès aux collections d'Ether.
type Collections interface {
	ListSpecs(ctx context.Context) ([]core.CollectionSpec, error)
	PSEKeys(ctx context.Context, id string, user *core.User) []core.RatingKey
}

const maxLibraryCollections = 60

// Service garde les bibliothèques en mémoire et sert le serveur Plex.
type Service struct {
	watchlistWake    func()
	watchlistPreview func(context.Context, requests.Requester, string) ([]core.RatingKey, error)
	sourceChoices    func(context.Context) ([]SourceChoice, error)
	sectionsInUse    func(context.Context, *sql.Tx) ([]core.LibraryID, error)

	db   *sql.DB
	cols Collections

	mu      sync.RWMutex
	libs    []Library
	free    []string                  // collections exemptées du filtre de langue
	titles  map[string]string         // nom des collections
	types   map[string]string         // type des collections (movie, show, mixed)
	keys    map[string]core.RatingKey // clé Plex des collections
	hooks   PriorityHooks
	public  map[string]bool
	private map[string][]string
}

// New charge les bibliothèques enregistrées.
func New(ctx context.Context, db *sql.DB, cols Collections) (*Service, error) {
	s := &Service{db: db, cols: cols, titles: map[string]string{}, types: map[string]string{}}
	return s, s.Reload(ctx)
}

// SetSectionReservations reserves sections referenced by saved viewer limits,
// including deleted themes. The app wires this before publishing the service.
func (s *Service) SetSectionReservations(read func(context.Context, *sql.Tx) ([]core.LibraryID, error)) {
	s.sectionsInUse = read
}

// Reload relit les bibliothèques et le nom des collections.
func (s *Service) Reload(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, type, collections, position, all_languages, preset_id, users_json, visibility_json, content_mode FROM pse_theme_libraries ORDER BY position, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var libs []Library
	for rows.Next() {
		var l Library
		var raw, users, visibility string
		var all int
		if err := rows.Scan(&l.ID, &l.Name, &l.Type, &raw, &l.Position, &all, &l.Preset, &users, &visibility, &l.ContentMode); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(visibility), &l.Visibility); err != nil {
			return err
		}
		l.Users = new(core.UserTargets)
		if err := json.Unmarshal([]byte(users), l.Users); err != nil {
			return err
		}
		l.AllLanguages = all != 0
		if err := json.Unmarshal([]byte(raw), &l.Collections); err != nil {
			return err
		}
		libs = append(libs, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	free, err := s.loadFree(ctx)
	if err != nil {
		return err
	}
	private := map[string][]string{}
	public := map[string]bool{}
	titles, types, keys := map[string]string{}, map[string]string{}, map[string]core.RatingKey{}
	if s.cols != nil {
		// Une erreur garde l'état précédent : des listes vides ouvriraient les
		// dossiers privés et perdraient les associations.
		specs, err := s.cols.ListSpecs(ctx)
		if err != nil {
			return err
		}
		{
			for _, sp := range specs {
				titles[sp.ID], types[sp.ID] = sp.Name, sp.MediaType
				if strings.HasPrefix(sp.TemplateID, "remix-local-") {
					private[sp.ID] = append(private[sp.ID], "local:"+strings.TrimPrefix(sp.TemplateID, "remix-local-"))
				}
				for _, src := range sp.Sources {
					if src.Kind == "localFiles" {
						private[sp.ID] = append(private[sp.ID], "local:"+src.Label)
					} else {
						public[sp.ID] = true
					}
				}
				if k, err := core.ParseRatingKey(sp.RatingKey); err == nil {
					keys[sp.ID] = k
				}
			}
		}
	}
	s.mu.Lock()
	wake := s.watchlistWake
	rebind := wake != nil && !slices.Equal(watchlistAccounts(s.libs), watchlistAccounts(libs))
	s.libs, s.free, s.titles, s.types, s.keys = libs, free, titles, types, keys
	s.private = private
	s.public = public
	s.mu.Unlock()
	frontend.BumpPSEThemesGeneration()
	if rebind {
		wake()
	}
	return nil
}

// Libraries renvoie une copie des bibliothèques.
func (s *Service) Libraries() []Library {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Library, len(s.libs))
	for i, l := range s.libs {
		l.Collections = append([]string{}, l.Collections...)
		l.Visibility = cloneVisibility(l.Visibility)
		if l.Users != nil {
			p := *l.Users
			p.IDs = append([]int64(nil), p.IDs...)
			l.Users = &p
		}
		out[i] = l
	}
	return out
}

// Themes implémente frontend.PSEThemes.
func (s *Service) Themes() []frontend.PSETheme {
	return s.themes(true)
}

func (s *Service) themes(availability bool) []frontend.PSETheme {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]frontend.PSETheme, 0, len(s.libs))
	for _, l := range s.libs {
		// Background discovery keeps using recommendations, including titles
		// not yet present in the accepted Alkodiques snapshot.
		if !availability && l.ContentMode == ContentAlko {
			l.ContentMode = ContentCollections
		}
		if !availability && l.Visibility != nil && l.ContentMode != ContentSeerrWatchlist {
			l.Visibility = cloneVisibility(l.Visibility)
			l.Visibility.Availability = ""
		}
		switch l.Type {
		case TypeMixed:
			// Une partie par type, chacune avec les collections de son
			// type (ou mixtes) ; une partie sans rangée n'apparaît pas.
			for _, th := range []frontend.PSETheme{
				s.theme(l, l.Section(), l.Name+movieSuffix, core.TypeMovie, true),
				s.theme(l, l.ShowSection(), l.Name+showSuffix, core.TypeShow, true),
			} {
				if len(th.Rows) > 0 || th.LibraryKeys != nil {
					out = append(out, th)
				}
			}
		case TypeShow:
			out = append(out, s.theme(l, l.Section(), l.Name, core.TypeShow, false))
		default:
			out = append(out, s.theme(l, l.Section(), l.Name, core.TypeMovie, false))
		}
	}
	return out
}

// theme décrit une bibliothèque Plex ; filter ne garde que les collections
// du type (ou mixtes).
func (s *Service) theme(l Library, section int, title string, typ core.MediaType, filter bool) frontend.PSETheme {
	th := frontend.PSETheme{Section: section, Title: title, LibraryTitle: l.Name, Type: typ, AllLanguages: l.AllLanguages}
	if l.watchlistBound() {
		th.Watchlist = true
		th.HideSourceCollections = true
		th.DynamicGrants = true
		th.VisibleTo = func(u *core.User) bool {
			return s.currentWatchlist(l) && l.Users.Includes(u)
		}
		th.LibraryKeys = func(ctx context.Context) []core.RatingKey {
			keys, _ := s.watchlistKeys(ctx, l, string(typ))
			return keys
		}
		return th
	}
	if l.ContentMode == ContentAlko {
		th.LibraryKeys = func(ctx context.Context) []core.RatingKey {
			keys, _ := s.AlkoKeys(ctx, string(typ))
			return keys
		}
		l.Visibility = alkoVisibility(l.Visibility)
	}
	if l.Visibility != nil {
		policy := cloneVisibility(l.Visibility)
		th.HideSourceCollections = policy.Requester != nil
		th.DynamicGrants = policy.Requester != nil
		th.FilterKeys = func(ctx context.Context, keys []core.RatingKey) []core.RatingKey {
			out, err := s.filterKeys(ctx, keys, policy)
			if err != nil {
				return nil
			}
			return out
		}
	}
	policy := core.AllUsers()
	if l.Users != nil {
		policy = *l.Users
		policy.IDs = append([]int64(nil), policy.IDs...)
	}
	public := l.ContentMode == ContentAlko
	roots := []string{}
	for _, id := range l.Collections {
		if filter && s.types[id] != "" && s.types[id] != "mixed" && s.types[id] != string(typ) {
			continue
		}
		if s.public[id] || len(s.private[id]) == 0 {
			public = true
		}
		roots = append(roots, s.private[id]...)
	}
	th.VisibleTo = func(u *core.User) bool {
		if !policy.Includes(u) {
			return false
		}
		if public {
			return true
		}
		if u == nil {
			return false
		}
		for _, root := range roots {
			if mediaaccess.Allowed(context.Background(), s.db, root, u.ID) {
				return true
			}
		}
		return false
	}

	for _, c := range l.Collections {
		if ct := s.types[c]; filter && ct != "" && ct != "mixed" && ct != string(typ) {
			continue
		}
		name := s.titles[c]
		if name == "" {
			name = l.Name
		}
		th.Rows = append(th.Rows, frontend.PSEThemeRow{ID: c, Title: name, Key: s.keys[c], LangFree: l.AllLanguages || s.isFree(c)})
	}
	return th
}

// RowKeys implémente frontend.PSEThemes.
func (s *Service) RowKeys(ctx context.Context, row string, user *core.User) []core.RatingKey {
	if s.cols == nil {
		return nil
	}
	return s.cols.PSEKeys(ctx, row, user)
}

// AllKeys renvoie les titres de toutes les bibliothèques d'un type, pour
// que l'indexeur cherche leurs sources en priorité.
func (s *Service) AllKeys(ctx context.Context, typ core.MediaType) []core.RatingKey {
	seen := map[core.RatingKey]bool{}
	var out []core.RatingKey
	// Availability must not prevent the indexer from finding a first source.
	for _, th := range s.themes(false) {
		if th.Type != typ {
			continue
		}
		for _, k := range frontend.PSEThemeKeys(ctx, s, th, nil) {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

func (s *Service) clean(ctx context.Context, l Library) (Library, error) {
	if l.ContentMode == "" {
		l.ContentMode = ContentCollections
	}
	if err := l.validateContent(); err != nil {
		return l, err
	}
	l.Visibility = cloneVisibility(l.Visibility)
	if l.Users != nil {
		for _, id := range l.Users.IDs {
			if id <= 0 {
				return l, invalid("spectateur invalide")
			}
		}
	}
	l.Name = strings.TrimSpace(l.Name)
	if l.Preset != "" {
		if _, ok := presetByID(l.Preset); !ok {
			return l, invalid("modèle inconnu")
		}
	}
	if l.Name == "" || utf8.RuneCountInString(l.Name) > 60 {
		return l, invalid("nom vide ou trop long (60 caractères au plus)")
	}
	if l.Type != TypeMovie && l.Type != TypeShow && l.Type != TypeMixed {
		return l, invalid("type « movie », « show » ou « mixed » attendu")
	}
	if l.ContentMode == ContentSeerrWatchlist {
		l.Collections = []string{}
		return l, nil
	}
	var err error
	l, err = s.attachSources(ctx, l)
	if err != nil {
		return l, err
	}
	seen := map[string]bool{}
	cols := []string{}
	for _, c := range l.Collections {
		c = strings.TrimSpace(c)
		if c != "" && !seen[c] {
			seen[c] = true
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 && l.ContentMode != ContentAlko {
		return l, invalid("choisissez au moins une collection")
	}
	if len(cols) > maxLibraryCollections {
		return l, invalid("60 collections au plus par bibliothèque")
	}
	if s.cols != nil {
		specs, err := s.cols.ListSpecs(ctx)
		if err != nil {
			return l, err
		}
		known := map[string]bool{}
		for _, sp := range specs {
			known[sp.ID] = true
		}
		for _, c := range cols {
			if !known[c] {
				return l, invalid("collection %s introuvable", c)
			}
		}
	}
	l.Collections = cols
	return l, nil
}

// Create ajoute une bibliothèque en fin de liste.
func (s *Service) Create(ctx context.Context, l Library) (Library, error) {
	if err := l.validateWatchlistSharing(Library{}); err != nil {
		return l, err
	}
	l, err := s.clean(ctx, l)
	if err != nil {
		return l, err
	}
	used := map[int64]bool{}
	pos := 0
	for _, x := range s.Libraries() {
		used[x.ID] = true
		pos = max(pos, x.Position+1)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return l, err
	}
	defer tx.Rollback()
	if s.sectionsInUse != nil {
		sections, err := s.sectionsInUse(ctx, tx)
		if err != nil {
			return l, err
		}
		for _, section := range frontend.NormalizeAllowedLibraries(sections) {
			if id := int64(section) - frontend.PSEThemeSectionBase; id > 0 && id <= MaxLibraries {
				used[id] = true
			}
		}
	}
	l.ID = 0
	for id := int64(1); id <= MaxLibraries; id++ {
		if !used[id] {
			l.ID = id
			break
		}
	}
	if l.ID == 0 {
		return l, invalid("%d bibliothèques au plus", MaxLibraries)
	}
	l.Position = pos
	raw, _ := json.Marshal(l.Collections)
	users := `"all"`
	if l.Users != nil {
		b, _ := json.Marshal(l.Users)
		users = string(b)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO pse_theme_libraries(id, name, type, collections, position, created_at, all_languages, preset_id, users_json, visibility_json, content_mode) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.ID, l.Name, l.Type, string(raw), l.Position, time.Now().Unix(), boolInt(l.AllLanguages), l.Preset, users, visibilityJSON(l.Visibility), l.ContentMode); err != nil {
		return l, err
	}
	if err := tx.Commit(); err != nil {
		return l, err
	}
	return l, s.Reload(ctx)
}

// Update remplace le nom, le type et les rangées d'une bibliothèque.
func (s *Service) Update(ctx context.Context, l Library) (Library, error) {
	// Older clients can rename a library without resetting its content mode.
	for _, saved := range s.Libraries() {
		if saved.ID != l.ID {
			continue
		}
		if l.ContentMode == "" {
			l.ContentMode = saved.ContentMode
			if l.ContentMode == ContentSeerrWatchlist && l.Visibility == nil {
				l.Visibility = saved.Visibility
			}
		}
		if saved.ContentMode == ContentSeerrWatchlist && l.ContentMode != ContentSeerrWatchlist && l.Visibility == nil && saved.Visibility != nil {
			l.Visibility = saved.Visibility
			l.Visibility.Watchlist = nil
		}
		if err := l.validateWatchlistSharing(saved); err != nil {
			return l, err
		}
		break
	}
	l, err := s.clean(ctx, l)
	if err != nil {
		return l, err
	}
	raw, _ := json.Marshal(l.Collections)
	users := `"all"`
	if l.Users != nil {
		b, _ := json.Marshal(l.Users)
		users = string(b)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE pse_theme_libraries SET name=?, type=?, collections=?, all_languages=?,
		users_json=CASE WHEN ?=1 THEN ? ELSE users_json END, visibility_json=CASE WHEN ?=1 THEN ? ELSE visibility_json END,
		preset_id=CASE WHEN ?=1 THEN '' ELSE preset_id END, content_mode=? WHERE id=?`,
		l.Name, l.Type, string(raw), boolInt(l.AllLanguages), l.Users != nil, users, l.Visibility != nil, visibilityJSON(l.Visibility),
		l.ContentMode == ContentSeerrWatchlist, l.ContentMode, l.ID)
	if err != nil {
		return l, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return l, core.ErrNotFound
	}
	return l, s.Reload(ctx)
}

// Delete retire une bibliothèque ; ses collections restent.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM pse_theme_libraries WHERE id=?`, id); err != nil {
		return err
	}
	if err := forgetLibraryPriority(ctx, s.db, id); err != nil {
		return err
	}
	return s.Reload(ctx)
}

// Move déplace une bibliothèque d'un cran (dir -1 ou +1).
func (s *Service) Move(ctx context.Context, id int64, dir int) error {
	libs := s.Libraries()
	sort.SliceStable(libs, func(i, j int) bool { return libs[i].Position < libs[j].Position })
	i := -1
	for k, l := range libs {
		if l.ID == id {
			i = k
		}
	}
	j := i + dir
	if i < 0 || j < 0 || j >= len(libs) {
		return nil
	}
	libs[i], libs[j] = libs[j], libs[i]
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, l := range libs {
		if _, err := tx.ExecContext(ctx, `UPDATE pse_theme_libraries SET position=? WHERE id=?`, k, l.ID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.Reload(ctx)
}

// ShowPresetCollections affiche dans l'onglet Collections de Plex les
// collections créées par les modèles avant qu'elles n'y apparaissent par
// défaut.
func (s *Service) ShowPresetCollections(ctx context.Context, ed Editor) error {
	if s.cols == nil || ed == nil {
		return nil
	}
	specs, err := s.cols.ListSpecs(ctx)
	if err != nil {
		return err
	}
	changed := false
	for _, sp := range specs {
		if sp.Description != presetDescription || sp.BrowseInApps {
			continue
		}
		sp.BrowseInApps = true
		if _, err := ed.UpdateSpec(ctx, sp.ID, sp); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		return s.Reload(ctx)
	}
	return nil
}
