package layouts

// Partage d'une configuration complète : bibliothèques à créer, rangées
// réservées aux enfants ou aux adultes, et modèles fournis avec l'application.

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

const (
	audienceKids   = "kids"
	audienceAdults = "adults"
)

// libraryRecipe is what another server needs to create a catalogue library.
type libraryRecipe struct {
	VisibilityDefault string                `json:"visibilityDefault,omitempty"`
	Rules             []portableLibraryRule `json:"rules,omitempty"`
	// Kids marks a library the exporter opened to their kids profile.
	Kids bool `json:"kids,omitempty"`
}

type portableLibraryRule struct {
	Name      string         `json:"name,omitempty"`
	Action    string         `json:"action,omitempty"`
	MediaType string         `json:"mediaType"`
	Match     string         `json:"match"`
	Scope     string         `json:"scope,omitempty"`
	Rules     []portableRule `json:"rules"`
}

func (r libraryRecipe) valid(typ string) bool {
	if (typ != "movie" && typ != "show") || len(r.Rules) > 50 ||
		!slices.Contains([]string{"", "show", "hide"}, r.VisibilityDefault) {
		return false
	}
	for _, rule := range r.Rules {
		if !safeText(rule.Name, 160) || len(rule.Rules) > 50 ||
			!slices.Contains([]string{"", "show", "hide"}, rule.Action) ||
			!slices.Contains([]string{"movie", "show", "mixed"}, rule.MediaType) ||
			!slices.Contains([]string{"all", "any"}, rule.Match) ||
			!slices.Contains([]string{"", core.VisibilityEverywhere, core.VisibilityDiscovery, core.VisibilityLibrary}, rule.Scope) ||
			slices.ContainsFunc(rule.Rules, func(x portableRule) bool { return !x.valid() }) {
			return false
		}
	}
	return true
}

func (r libraryRecipe) rules() []core.LibraryExclusion {
	out := make([]core.LibraryExclusion, 0, len(r.Rules))
	for _, rule := range r.Rules {
		x := core.LibraryExclusion{Name: rule.Name, Action: rule.Action, MediaType: rule.MediaType, Match: rule.Match, Scope: rule.Scope}
		for _, c := range rule.Rules {
			x.Rules = append(x.Rules, core.CollectionRule{Field: c.Field, Op: c.Op, Value: c.Value})
		}
		out = append(out, x)
	}
	return out
}

// exportLibraryRecipe returns nil when the library cannot be recreated as is.
func exportLibraryRecipe(rawRules, visibility string) *libraryRecipe {
	var rules []core.LibraryExclusion
	if json.Unmarshal([]byte(rawRules), &rules) != nil || len(rules) == 0 {
		return nil
	}
	r := &libraryRecipe{VisibilityDefault: visibility}
	for _, rule := range rules {
		x := portableLibraryRule{Name: cleanText(rule.Name, 160), Action: rule.Action, MediaType: rule.MediaType, Match: rule.Match, Scope: rule.Scope, Rules: []portableRule{}}
		for _, c := range rule.Rules {
			x.Rules = append(x.Rules, portableRule{c.Field, c.Op, c.Value})
		}
		r.Rules = append(r.Rules, x)
	}
	return r
}

func builtinLibraryID(typ string) int64 {
	switch typ {
	case "movie":
		return 1
	case "show":
		return 2
	}
	return 0
}

// describeLibraries adds to the inventory how each catalogue library can travel.
func describeLibraries(ctx context.Context, q Querier, inventory []localReference) error {
	rows, err := q.QueryContext(ctx, `SELECT id,rules,visibility_default FROM libraries WHERE deleted=0 AND source='catalogue'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var rules, visibility string
		if err := rows.Scan(&id, &rules, &visibility); err != nil {
			return err
		}
		for i := range inventory {
			l := &inventory[i]
			if l.kind != "library" || l.id != id {
				continue
			}
			if id == builtinLibraryID(l.typ) {
				l.builtin = true
			} else if recipe := exportLibraryRecipe(rules, visibility); recipe != nil && recipe.valid(l.typ) {
				l.library = recipe
			}
		}
	}
	return rows.Err()
}

// kidLibraries lists the libraries opened to a profile. A profile without a
// restriction marks none.
func kidLibraries(ctx context.Context, q Querier, viewer int64) (map[int64]bool, error) {
	var raw sql.NullString
	err := q.QueryRowContext(ctx, `SELECT allowed_libraries FROM auth_users WHERE id=?`, viewer).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("profil enfant introuvable")
	}
	if err != nil {
		return nil, err
	}
	var ids []int64
	if raw.String != "" {
		if err := json.Unmarshal([]byte(raw.String), &ids); err != nil {
			return nil, err
		}
	}
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// portableAudience says how a row travels once the exporter named their kids
// profile. ok is false for a row reserved to other profiles.
func portableAudience(a core.Audience, kid int64) (string, bool) {
	switch a.Mode {
	case core.AudienceOnly:
		if kid > 0 && len(a.Viewers) == 1 && a.Viewers[0] == kid {
			return audienceKids, true
		}
		return "", false
	case core.AudienceExcept:
		if kid > 0 && slices.Contains(a.Viewers, kid) {
			return audienceAdults, true
		}
	}
	return "", true
}

// localAudience maps a portable audience to a profile of this server. ok is
// false for a kids row when no kids profile was chosen.
func localAudience(audience string, kid int64) (core.Audience, bool) {
	switch audience {
	case audienceKids:
		return core.Audience{Mode: core.AudienceOnly, Viewers: []int64{kid}}, kid > 0
	case audienceAdults:
		if kid > 0 {
			return core.Audience{Mode: core.AudienceExcept, Viewers: []int64{kid}}, true
		}
		return core.Audience{Mode: core.AudienceEveryone}, true
	}
	return core.Audience{}, true
}

// kidNotes tells the owner what to open to the kids profile: an import never
// changes anyone's rights.
func kidNotes(f portableFile, resolved map[int]localReference) []string {
	var kids, others []string
	for i, r := range f.References {
		l, ok := resolved[i+1]
		if !ok || r.Kind != "library" || r.Library == nil {
			continue
		}
		if r.Library.Kids {
			kids = append(kids, l.name)
		} else {
			others = append(others, l.name)
		}
	}
	if len(kids) == 0 {
		return nil
	}
	out := []string{"Aucun droit n’a été modifié. À ouvrir au profil enfant : " + strings.Join(kids, ", ") + "."}
	if len(others) > 0 {
		note := "À ne pas ouvrir au profil enfant : " + strings.Join(others, ", ") + "."
		if len(note) <= 300 {
			out = append(out, note)
		}
	}
	return out
}

// createdPart publishes, on apply, the libraries an import created hidden,
// and hides them again on undo.
func (s *Service) createdPart() Part {
	type value struct {
		Hidden bool `json:"hidden"`
	}
	read := func(ctx context.Context, q Querier, key string) (json.RawMessage, error) {
		var v value
		err := q.QueryRowContext(ctx, `SELECT hidden FROM libraries WHERE id=? AND deleted=0`, key).Scan(&v.Hidden)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
	return Part{
		Name: "created", Selects: allParts, PerViewer: true, Read: read,
		Capture:  func(context.Context, Options) (json.RawMessage, error) { return json.RawMessage(`[]`), nil },
		Contains: func(json.RawMessage) []string { return nil },
		Plan: func(ctx context.Context, d map[string]json.RawMessage, opt Options, plan *Plan) error {
			if len(opt.Viewers) > 0 {
				return nil
			}
			var ids []int64
			if err := json.Unmarshal(d["created"], &ids); err != nil {
				return err
			}
			for _, id := range ids {
				var name string
				var hidden bool
				err := s.db.QueryRowContext(ctx, `SELECT name,hidden FROM libraries WHERE id=? AND deleted=0`, id).Scan(&name, &hidden)
				if errors.Is(err, sql.ErrNoRows) || err == nil && !hidden {
					continue
				}
				if err != nil {
					return err
				}
				plan.Changes = append(plan.Changes, Change{Part: PartLibraries, Kind: "added", Name: name})
				plan.Items = append(plan.Items, Item{Key: strconv.FormatInt(id, 10), Label: name, After: json.RawMessage(`{"hidden":false}`)})
			}
			return nil
		},
		Write: func(ctx context.Context, q Querier, key string, raw json.RawMessage) error {
			if raw == nil {
				return nil
			}
			var v value
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			_, err := q.ExecContext(ctx, `UPDATE libraries SET hidden=? WHERE id=?`, boolInt(v.Hidden), key)
			return err
		},
		Changed: func(context.Context, []string) {
			if s.librariesChanged != nil {
				s.librariesChanged()
			}
		},
	}
}

// importedLibraries lists the libraries an earlier import created, so that
// importing the same template again after an undo publishes them again.
func importedLibraries(ctx context.Context, q Querier) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT document FROM pse_layouts_templates`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var d struct {
			Created []int64 `json:"created"`
		}
		if json.Unmarshal([]byte(raw), &d) == nil {
			for _, id := range d.Created {
				out[id] = true
			}
		}
	}
	return out, rows.Err()
}

// decodePacked reads an import request. The console sends it as one base64
// field: web application firewalls count every JSON field as an argument and
// refuse a whole template. Plain JSON stays accepted.
func decodePacked(w http.ResponseWriter, r *http.Request, limit int64, dst any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit*4/3+1024))
	if err != nil {
		return err
	}
	var envelope struct {
		Packed []byte `json:"packed"`
	}
	if decodeStrict(bytes.NewReader(raw), &envelope) == nil && len(envelope.Packed) > 0 {
		raw = envelope.Packed
	}
	if int64(len(raw)) > limit {
		return errors.New("modèle trop volumineux")
	}
	return decodeStrict(bytes.NewReader(raw), dst)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// createLibraries inserts the chosen libraries hidden: they appear in the
// apps when the template is applied.
func createLibraries(ctx context.Context, tx *sql.Tx, f portableFile, create []int, resolved map[int]localReference, hooks PortableHooks) ([]int64, error) {
	var out []int64
	for _, i := range create {
		r := f.References[i-1]
		if r.Kind != "library" {
			continue
		}
		if hooks.InsertLibrary == nil {
			return nil, errors.New("création de bibliothèque indisponible")
		}
		id, err := hooks.InsertLibrary(ctx, tx, r.Name, core.MediaType(r.Type), r.Library.rules(), r.Library.VisibilityDefault)
		if err != nil {
			return nil, fmt.Errorf("« %s » : %w", r.Name, err)
		}
		l := localReference{kind: "library", id: id, name: r.Name, typ: r.Type, tabs: core.DefaultCatalogueTabs()}
		l.publicID = l.key()
		resolved[i] = l
		out = append(out, id)
	}
	return out, nil
}

// Templates shipped with the application. Proposing one is adding an
// exported file to this folder.
//
//go:embed gallery
var galleryFiles embed.FS

type galleryEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func galleryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /gallery", func(w http.ResponseWriter, r *http.Request) {
		files, err := galleryFiles.ReadDir("gallery")
		out := []galleryEntry{}
		for _, file := range files {
			id, ok := strings.CutSuffix(file.Name(), ".json")
			if !ok || err != nil {
				continue
			}
			raw, readErr := galleryFiles.ReadFile("gallery/" + file.Name())
			var f portableFile
			if readErr != nil || json.Unmarshal(raw, &f) != nil {
				err = fmt.Errorf("modèle fourni illisible : %s", id)
				continue
			}
			out = append(out, galleryEntry{id, f.Name, f.Description})
		}
		reply(w, out, err)
	})
	mux.HandleFunc("GET /gallery/file/{id}", func(w http.ResponseWriter, r *http.Request) {
		raw, err := galleryFiles.ReadFile("gallery/" + r.PathValue("id") + ".json")
		if err != nil {
			reply(w, nil, errors.New("modèle fourni introuvable"))
			return
		}
		reply(w, json.RawMessage(raw), nil)
	})
}
