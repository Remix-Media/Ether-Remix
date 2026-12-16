package layouts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

const portableFormat = "ether-remix-layout"
const portableLimit = 1024 * 1024

type PortableHooks struct {
	Sources            map[string]core.RowSourceInfo
	ValidateCollection func(*core.CollectionSpec) error
	LegacyPages        func(context.Context, json.RawMessage, map[string]json.RawMessage) (json.RawMessage, error)
	InsertCollection   func(context.Context, *sql.Tx, core.CollectionSpec) (int64, error)
	BuildCollections   func(context.Context, []int64)
	InsertLibrary      func(context.Context, *sql.Tx, string, core.MediaType, []core.LibraryExclusion, string) (int64, error)
	LibrariesChanged   func()
}

type portableFile struct {
	Format      string                 `json:"format"`
	Version     int                    `json:"version"`
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Parts       []string               `json:"parts"`
	References  []reference            `json:"references"`
	Pages       []portablePage         `json:"pages,omitempty"`
	Libraries   []portableOrder        `json:"libraries,omitempty"`
	Collections []portablePresentation `json:"collections,omitempty"`
	Warnings    []string               `json:"warnings,omitempty"`
}

type reference struct {
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Producer string  `json:"producer,omitempty"`
	Recipe   *recipe `json:"recipe,omitempty"`
	// Builtin is the server's own Films or Séries library, whatever its name.
	Builtin bool           `json:"builtin,omitempty"`
	Library *libraryRecipe `json:"library,omitempty"`
}

type portableOrder struct {
	Ref      int    `json:"ref"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

type portablePresentation struct {
	Ref          int                    `json:"ref"`
	Name         string                 `json:"name,omitempty"`
	Presentation collectionPresentation `json:"presentation"`
}

type portablePage struct {
	Library       int              `json:"library,omitempty"`
	Tab           string           `json:"tab,omitempty"`
	TabLabel      string           `json:"tabLabel,omitempty"`
	ListOrder     bool             `json:"listOrder,omitempty"`
	OnlyFixed     *bool            `json:"onlyFixed,omitempty"`
	Tuning        *core.PageTuning `json:"tuning,omitempty"`
	SkipHome      *bool            `json:"skipHome,omitempty"`
	Rows          []core.Row       `json:"rows"`
	ExcludedPicks []portablePick   `json:"excludedPicks,omitempty"`
	// Audiences reserves rows to the kids profile or to everyone but it.
	Audiences     map[string]string `json:"audiences,omitempty"`
	KidsOnlyFixed bool              `json:"kidsOnlyFixed,omitempty"`
}

type portablePick struct {
	Hub    string         `json:"hub"`
	Source core.RowSource `json:"source"`
}

type localReference struct {
	kind, name, typ, publicID string
	id                        int64
	tabs                      []core.LibraryTab
	spec                      core.CollectionSpec
	builtin                   bool
	library                   *libraryRecipe
}

func (l localReference) key() string { return strconv.FormatInt(l.id, 10) }

func portableInventory(ctx context.Context, q Querier) ([]localReference, error) {
	out := []localReference{}
	for _, source := range []struct{ kind, query string }{
		{"library", "SELECT id,name,media_type,tabs FROM libraries WHERE deleted=0 AND source<>'plugin' ORDER BY id"},
		{"theme", "SELECT id,name,type,'' FROM pse_theme_libraries ORDER BY id"},
		{"collection", "SELECT id,slug,'',spec_json FROM collections_specs WHERE owner_user_id=0 ORDER BY id"},
	} {
		rows, err := q.QueryContext(ctx, source.query)
		if err != nil {
			return nil, err
		}
		err = func() error {
			defer rows.Close()
			for rows.Next() {
				l := localReference{kind: source.kind}
				var raw string
				if err := rows.Scan(&l.id, &l.name, &l.typ, &raw); err != nil {
					return err
				}
				l.publicID = l.key()
				switch l.kind {
				case "collection":
					if l.name != "" {
						l.publicID = l.name
					}
					if err := json.Unmarshal([]byte(raw), &l.spec); err != nil {
						return err
					}
					l.name, l.typ = l.spec.Name, l.spec.MediaType
				case "library":
					l.typ = core.NormalizeRuleMediaType(l.typ)
					if raw != "" {
						if err := json.Unmarshal([]byte(raw), &l.tabs); err != nil {
							return err
						}
					}
					if len(l.tabs) == 0 {
						l.tabs = core.DefaultCatalogueTabs()
					}
				}
				out = append(out, l)
			}
			return rows.Err()
		}()
		if err != nil {
			return nil, err
		}
	}
	return out, describeLibraries(ctx, q, out)
}

func (l localReference) matches(r reference) bool {
	if r.Builtin && l.builtin && l.kind == r.Kind && l.typ == r.Type {
		return true
	}
	return l.kind == r.Kind && l.typ == r.Type && (r.Producer == "" || l.producer() == r.Producer) && strings.EqualFold(strings.TrimSpace(l.name), strings.TrimSpace(r.Name))
}

type candidate struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type match struct {
	Ref        int         `json:"ref"`
	Kind       string      `json:"kind"`
	Name       string      `json:"name"`
	Type       string      `json:"type"`
	State      string      `json:"state"`
	Candidates []candidate `json:"candidates"`
	CanCreate  bool        `json:"canCreate"`
	ScopeRefs  []int       `json:"scopeRefs,omitempty"`
}

func matches(f portableFile, inventory []localReference) []match {
	out := make([]match, len(f.References))
	for i, r := range f.References {
		m := match{Ref: i + 1, Kind: r.Kind, Name: r.Name, Type: r.Type, State: "absent", Candidates: []candidate{}}
		for _, l := range inventory {
			if l.matches(r) {
				m.Candidates = append(m.Candidates, candidate{l.key(), l.name})
			}
		}
		switch len(m.Candidates) {
		case 0:
			m.CanCreate = r.Recipe != nil || r.Library != nil
		case 1:
			m.State = "found"
		default:
			m.State = "ambiguous"
		}
		out[i] = m
	}
	for i, m := range out {
		if !m.CanCreate || f.References[i].Recipe == nil {
			continue
		}
		for _, scope := range f.References[i].Recipe.Scope {
			if raw, ok := strings.CutPrefix(scope, "library:"); ok {
				ref, _ := strconv.Atoi(raw)
				out[i].ScopeRefs = append(out[i].ScopeRefs, ref)
				if out[ref-1].State == "absent" && !out[ref-1].CanCreate {
					out[i].CanCreate = false
					break
				}
			}
		}
	}
	return out
}

var privateText = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://|www\.|\b(?:data|mailto|magnet|file|https?|ftp):|[[:alnum:]._%+-]+@[[:alnum:].-]+\.[a-z]{2,}|\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b|\b(?:password|passwd|secret|token|api[_-]?key)\s*[:=]|\bbearer\s+|\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:com|net|org|io|fr|local)(?:\b|/))`)

func safeText(s string, maxLength int) bool {
	return len(s) <= maxLength && !strings.ContainsRune(s, 0) && !privateText.MatchString(s)
}

func cleanText(s string, maxLength int) string {
	if safeText(s, maxLength) {
		return s
	}
	return ""
}

func decodeStrict(r io.Reader, dst any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("un seul document JSON est attendu")
	}
	return nil
}

func (s *Service) portableRoutes(mux *http.ServeMux, hooks PortableHooks) {
	mux.HandleFunc("GET /{id}/export", func(w http.ResponseWriter, r *http.Request) {
		kid, _ := strconv.ParseInt(r.URL.Query().Get("kid"), 10, 64)
		f, err := s.exportPortable(r.Context(), r.PathValue("id"), kid, hooks)
		if err != nil {
			reply(w, nil, err)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="ether-remix-layout.json"`)
		reply(w, f, nil)
	})
	mux.HandleFunc("POST /import/analyze", func(w http.ResponseWriter, r *http.Request) {
		var f portableFile
		if err := decodeStrict(http.MaxBytesReader(w, r.Body, portableLimit), &f); err != nil {
			reply(w, nil, err)
			return
		}
		if err := f.validate(hooks); err != nil {
			reply(w, nil, err)
			return
		}
		local, err := portableInventory(r.Context(), s.db)
		reply(w, struct {
			Name       string   `json:"name"`
			References []match  `json:"references"`
			Warnings   []string `json:"warnings"`
			Kids       bool     `json:"kids"`
		}{f.Name, matches(f, local), f.Warnings, f.hasAudiences()}, err)
	})
	mux.HandleFunc("POST /import", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			File    portableFile   `json:"file"`
			Name    string         `json:"name"`
			Choices map[int]string `json:"choices"`
			Kid     int64          `json:"kid"`
		}
		if err := decodeStrict(http.MaxBytesReader(w, r.Body, portableLimit+32*1024), &b); err != nil {
			reply(w, nil, err)
			return
		}
		result, err := s.importPortable(r.Context(), b.File, b.Name, b.Choices, b.Kid, hooks)
		reply(w, result, err)
	})
}

type importResult struct {
	Entry    Entry    `json:"entry"`
	Warnings []string `json:"warnings"`
}

func (s *Service) importPortable(ctx context.Context, f portableFile, name string, choices map[int]string, kid int64, hooks PortableHooks) (importResult, error) {
	if err := f.validate(hooks); err != nil {
		return importResult{}, err
	}
	name, err := validName(name)
	if err != nil {
		return importResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return importResult{}, err
	}
	defer tx.Rollback()
	if kid != 0 {
		if _, err := kidLibraries(ctx, tx, kid); err != nil {
			return importResult{}, err
		}
	}
	local, err := portableInventory(ctx, tx)
	if err != nil {
		return importResult{}, err
	}
	resolved := make(map[int]localReference, len(f.References))
	var create []int
	for i, choice := range choices {
		if i < 1 || i > len(f.References) || choice == "" {
			return importResult{}, errors.New("correspondance invalide")
		}
	}
	for _, m := range matches(f, local) {
		choice := choices[m.Ref]
		if choice == "skip" {
			continue
		}
		if choice == "" && len(m.Candidates) == 1 {
			choice = m.Candidates[0].ID
		}
		if choice == "" && m.State == "absent" {
			continue
		}
		if choice == "create" && m.CanCreate {
			create = append(create, m.Ref)
			continue
		}
		r := f.References[m.Ref-1]
		pos := slices.IndexFunc(local, func(l localReference) bool { return l.key() == choice && l.matches(r) })
		if pos < 0 {
			return importResult{}, fmt.Errorf("correspondance à revoir pour « %s »", m.Name)
		}
		resolved[m.Ref] = local[pos]
	}
	created, err := createLibraries(ctx, tx, f, create, resolved, hooks)
	if err != nil {
		return importResult{}, err
	}
	earlier, err := importedLibraries(ctx, tx)
	if err != nil {
		return importResult{}, err
	}
	for i := range f.References {
		if l, ok := resolved[i+1]; ok && l.kind == "library" && earlier[l.id] && !slices.Contains(created, l.id) {
			created = append(created, l.id)
		}
	}
	var built []int64
	for _, i := range create {
		r := f.References[i-1]
		if r.Kind != "collection" {
			continue
		}
		sp, err := r.Recipe.spec(r.Name, r.Type, resolved)
		if err != nil {
			return importResult{}, fmt.Errorf("« %s » : %w", r.Name, err)
		}
		if hooks.InsertCollection == nil {
			return importResult{}, errors.New("création de collection indisponible")
		}
		id, err := hooks.InsertCollection(ctx, tx, sp)
		if err != nil {
			return importResult{}, err
		}
		resolved[i] = localReference{id: id, publicID: strconv.FormatInt(id, 10), kind: r.Kind, name: r.Name, typ: r.Type, spec: sp}
		built = append(built, id)
	}
	d, warnings, err := f.document(resolved, kid, hooks)
	if err != nil {
		return importResult{}, err
	}
	if kid > 0 {
		warnings = append(warnings, kidNotes(f, resolved)...)
	}
	if len(created) > 0 {
		if d["created"], err = json.Marshal(created); err != nil {
			return importResult{}, err
		}
	}
	id, err := s.Insert(ctx, tx, name, d)
	if err != nil {
		return importResult{}, err
	}
	var entry Entry
	entry.ID, entry.Name, entry.Parts = id, name, s.available(d)
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM pse_layouts_templates WHERE id=?`, id).Scan(&entry.CreatedAt); err != nil {
		return importResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return importResult{}, err
	}
	if len(created) > 0 && hooks.LibrariesChanged != nil {
		hooks.LibrariesChanged()
	}
	if len(built) > 0 && hooks.BuildCollections != nil {
		hooks.BuildCollections(context.WithoutCancel(ctx), built)
	}
	return importResult{entry, warnings}, nil
}
