// Package layouts stores named, reusable presentation templates. Participants
// own their tables. An application is planned first (the preview), then
// written in one transaction with the inverse of what it touched (the history).
package layouts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_layouts", 1, `CREATE TABLE pse_layouts_templates (id TEXT PRIMARY KEY, name TEXT NOT NULL, document TEXT NOT NULL, created_at BIGINT NOT NULL);`)
	store.Register("pse_layouts", 2, `CREATE TABLE pse_layouts_history (id TEXT PRIMARY KEY, name TEXT NOT NULL, summary TEXT NOT NULL, document TEXT NOT NULL, created_at BIGINT NOT NULL);`)
}

// Parts a user picks when saving or applying a template.
const (
	PartHome        = "home"
	PartRows        = "rows"
	PartLibraries   = "libraries"
	PartCollections = "collections"
)

var allParts = []string{PartHome, PartRows, PartLibraries, PartCollections}

// Options scope a capture or an application.
type Options struct {
	Parts []string `json:"parts"`
	// Viewers limits an application to these profiles; empty means everyone.
	Viewers []int64 `json:"viewers,omitempty"`
	// ResetPersonal also replaces per-profile changes on the applied pages.
	ResetPersonal bool `json:"resetPersonal,omitempty"`
	// Source is the profile a capture is taken from; zero is the common setup.
	Source int64 `json:"-"`
}

// Has reports whether the part is selected.
func (o Options) Has(part string) bool { return slices.Contains(o.Parts, part) }

// Change is one line of a preview.
type Change struct {
	Part   string `json:"part"`
	Page   string `json:"page,omitempty"`
	Viewer int64  `json:"viewer,omitempty"`
	// Kind is added, moved, hidden, unchanged or changed.
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
}

// Item is one stored value an application replaces. A null value is absent.
type Item struct {
	Part   string          `json:"part"`
	Key    string          `json:"key"`
	Label  string          `json:"label"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
	// HasBefore marks a Before the part read itself, ahead of the state it
	// planned from.
	HasBefore bool `json:"-"`
}

// Plan is what applying a template would do.
type Plan struct {
	Items []Item `json:"-"`
	// Applying is false while computing a preview, which must write nothing.
	Applying   bool     `json:"-"`
	Changes    []Change `json:"changes"`
	Warnings   []string `json:"warnings"`
	Token      string   `json:"token"`
	HasChanges bool     `json:"hasChanges"`
}

// Querier is satisfied by *sql.DB and *sql.Tx.
type Querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// Part is one stored section of a template document.
type Part struct {
	// Name keys the part in template documents.
	Name string
	// Selects lists the user-facing parts this stored part serves.
	Selects []string
	// PerViewer parts can be applied to individual profiles.
	PerViewer bool
	Capture   func(context.Context, Options) (json.RawMessage, error)
	// Contains lists the user-facing parts present in a stored value; nil
	// means all of Selects.
	Contains func(json.RawMessage) []string
	// Plan computes changes outside any transaction. Item.Before is filled
	// by the service from Read.
	Plan func(context.Context, map[string]json.RawMessage, Options, *Plan) error
	// Read returns the comparable stored value of one item, nil when absent.
	Read  func(context.Context, Querier, string) (json.RawMessage, error)
	Write func(context.Context, Querier, string, json.RawMessage) error
	// CanRestore refuses an undo whose earlier value no longer holds.
	CanRestore func(context.Context, json.RawMessage) error
	// Changed refreshes caches after a commit.
	Changed func(context.Context, []string)
	// Lock excludes the part's ordinary writers for the whole application.
	Lock func() func()
}

type Service struct {
	db               *sql.DB
	parts            []Part
	mu               sync.Mutex
	librariesChanged func()
}

func New(db *sql.DB, parts ...Part) *Service {
	s := &Service{db: db}
	// Created libraries are published before the pages that show them.
	s.parts = append([]Part{s.createdPart()}, parts...)
	return s
}

// DB exposes the store to the import/export handlers.
func (s *Service) DB() *sql.DB { return s.db }

type Entry struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	CreatedAt int64    `json:"createdAt"`
	Parts     []string `json:"parts"`
}

// Applied is one undoable application.
type Applied struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	CreatedAt int64   `json:"createdAt"`
	Summary   Options `json:"summary"`
}

type document map[string]json.RawMessage

// ErrConflict reports that the configuration moved under a preview or an undo.
var ErrConflict = errors.New("la configuration a changé entre-temps")

const historyLimit = 10
const templateLimit = 50

func newID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return "", errors.New("nom attendu (1 à 80 caractères)")
	}
	return name, nil
}

func checkParts(parts []string) error {
	if len(parts) == 0 {
		return errors.New("choisissez au moins un élément")
	}
	for _, p := range parts {
		if !slices.Contains(allParts, p) {
			return fmt.Errorf("élément inconnu : %s", p)
		}
	}
	return nil
}

func (s *Service) read(ctx context.Context, id string) (string, document, error) {
	var name, raw string
	if err := s.db.QueryRowContext(ctx, `SELECT name,document FROM pse_layouts_templates WHERE id=? AND id <> '_previous'`, id).Scan(&name, &raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, errors.New("modèle introuvable")
		}
		return "", nil, err
	}
	var d document
	return name, d, json.Unmarshal([]byte(raw), &d)
}

// Document returns a stored template by part.
func (s *Service) Document(ctx context.Context, id string) (string, map[string]json.RawMessage, error) {
	return s.read(ctx, id)
}

// Insert stores a new template document.
func (s *Service) Insert(ctx context.Context, q Querier, name string, d map[string]json.RawMessage) (string, error) {
	name, err := validName(name)
	if err != nil {
		return "", err
	}
	var count int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM pse_layouts_templates WHERE id <> '_previous'`).Scan(&count); err != nil {
		return "", err
	}
	if count >= templateLimit {
		return "", errors.New("limite de 50 modèles atteinte")
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO pse_layouts_templates(id,name,document,created_at) VALUES(?,?,?,?)`, id, name, string(b), time.Now().Unix())
	return id, err
}

// Save stores the selected parts of the current setup, or a copy of from.
func (s *Service) Save(ctx context.Context, name, from string, opt Options) error {
	if _, err := validName(name); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var d document
	var err error
	if from != "" {
		if _, d, err = s.read(ctx, from); err != nil {
			return err
		}
	} else {
		if err := checkParts(opt.Parts); err != nil {
			return err
		}
		d = document{}
		for _, p := range s.parts {
			if !slices.ContainsFunc(p.Selects, opt.Has) {
				continue
			}
			v, err := p.Capture(ctx, opt)
			if err != nil {
				return fmt.Errorf("%s : %w", p.Name, err)
			}
			d[p.Name] = v
		}
	}
	_, err = s.Insert(ctx, s.db, name, d)
	return err
}

func (s *Service) available(d document) []string {
	out := []string{}
	for _, p := range s.parts {
		raw, ok := d[p.Name]
		if !ok {
			continue
		}
		have := p.Selects
		if p.Contains != nil {
			have = p.Contains(raw)
		}
		for _, x := range have {
			if !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
	}
	slices.SortFunc(out, func(a, b string) int { return slices.Index(allParts, a) - slices.Index(allParts, b) })
	return out
}

func (s *Service) List(ctx context.Context) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,created_at,document FROM pse_layouts_templates WHERE id <> '_previous' ORDER BY created_at DESC,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var x Entry
		var raw string
		if err := rows.Scan(&x.ID, &x.Name, &x.CreatedAt, &raw); err != nil {
			return nil, err
		}
		var d document
		x.Parts = []string{}
		if json.Unmarshal([]byte(raw), &d) == nil {
			x.Parts = s.available(d)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) lockParts() func() {
	var unlocks []func()
	for _, p := range s.parts {
		if p.Lock != nil {
			unlocks = append(unlocks, p.Lock())
		}
	}
	return func() {
		for _, u := range slices.Backward(unlocks) {
			u()
		}
	}
}

func (s *Service) plan(ctx context.Context, id string, opt Options, applying bool) (string, *Plan, error) {
	if err := checkParts(opt.Parts); err != nil {
		return "", nil, err
	}
	slices.Sort(opt.Viewers)
	opt.Viewers = slices.Compact(opt.Viewers)
	for _, v := range opt.Viewers {
		if v <= 0 {
			return "", nil, errors.New("profil invalide")
		}
	}
	name, d, err := s.read(ctx, id)
	if err != nil {
		return "", nil, err
	}
	plan := &Plan{Applying: applying, Changes: []Change{}, Warnings: []string{}}
	for _, p := range s.parts {
		if _, ok := d[p.Name]; !ok || !slices.ContainsFunc(p.Selects, opt.Has) {
			continue
		}
		if len(opt.Viewers) > 0 && !p.PerViewer {
			return "", nil, errors.New("les bibliothèques et les collections ne s’appliquent qu’à tout le monde")
		}
		from := len(plan.Items)
		if err := p.Plan(ctx, d, opt, plan); err != nil {
			return "", nil, fmt.Errorf("%s : %w", p.Name, err)
		}
		for i := from; i < len(plan.Items); i++ {
			it := &plan.Items[i]
			it.Part = p.Name
			if it.HasBefore {
				continue
			}
			if it.Before, err = p.Read(ctx, s.db, it.Key); err != nil {
				return "", nil, fmt.Errorf("%s : %w", p.Name, err)
			}
		}
	}
	// The token binds a confirmation to the template, the choices and the
	// stored values the preview was computed from.
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode([]any{id, d, opt, plan.Changes, plan.Warnings})
	for _, it := range plan.Items {
		_ = enc.Encode([]any{it.Part, it.Key, string(it.Before)})
	}
	plan.Token = hex.EncodeToString(h.Sum(nil))
	plan.HasChanges = len(plan.Items) > 0
	return name, plan, nil
}

// Preview returns what Apply would do, without writing anything.
func (s *Service) Preview(ctx context.Context, id string, opt Options) (*Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock := s.lockParts()
	defer unlock()
	_, plan, err := s.plan(ctx, id, opt, false)
	return plan, err
}

func (s *Service) part(name string) (Part, bool) {
	i := slices.IndexFunc(s.parts, func(p Part) bool { return p.Name == name })
	if i < 0 {
		return Part{}, false
	}
	return s.parts[i], true
}

func (s *Service) notify(ctx context.Context, items []Item) {
	// The commit happened: caches follow it even if the client went away.
	ctx = context.WithoutCancel(ctx)
	for _, p := range s.parts {
		var keys []string
		for _, it := range items {
			if it.Part == p.Name {
				keys = append(keys, it.Key)
			}
		}
		if len(keys) > 0 && p.Changed != nil {
			p.Changed(ctx, keys)
		}
	}
}

// Apply writes a previewed plan. token must come from Preview with the same
// choices; an empty token skips the check.
func (s *Service) Apply(ctx context.Context, id string, opt Options, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock := s.lockParts()
	defer unlock()
	// Check the confirmation before the applying pass, which may create the
	// collections of source variants.
	name, plan, err := s.plan(ctx, id, opt, false)
	if err != nil {
		return err
	}
	if token != "" && token != plan.Token {
		return ErrConflict
	}
	confirmed := plan.Token
	if _, plan, err = s.plan(ctx, id, opt, true); err != nil {
		return err
	}
	if plan.Token != confirmed {
		return ErrConflict
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var done []Item
	for _, it := range plan.Items {
		p, _ := s.part(it.Part)
		cur, err := p.Read(ctx, tx, it.Key)
		if err != nil {
			return err
		}
		if string(cur) != string(it.Before) {
			return ErrConflict
		}
		if err := p.Write(ctx, tx, it.Key, it.After); err != nil {
			return fmt.Errorf("%s : %w", p.Name, err)
		}
		// Keep the value as it reads back, so an undo compares like with like.
		if it.After, err = p.Read(ctx, tx, it.Key); err != nil {
			return err
		}
		if string(it.After) != string(it.Before) {
			done = append(done, it)
		}
	}
	if len(done) == 0 {
		return nil
	}
	hid, err := newID()
	if err != nil {
		return err
	}
	doc, err := json.Marshal(done)
	if err != nil {
		return err
	}
	summary, err := json.Marshal(opt)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO pse_layouts_history(id,name,summary,document,created_at) VALUES(?,?,?,?,?)`, hid, name, string(summary), string(doc), time.Now().UnixMilli()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM pse_layouts_history WHERE id NOT IN (SELECT id FROM pse_layouts_history ORDER BY created_at DESC, id DESC LIMIT ?)`, historyLimit); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify(ctx, done)
	return nil
}

// History lists the undoable applications, newest first.
func (s *Service) History(ctx context.Context) ([]Applied, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,summary,created_at FROM pse_layouts_history ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Applied{}
	for rows.Next() {
		var x Applied
		var summary string
		if err := rows.Scan(&x.ID, &x.Name, &summary, &x.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(summary), &x.Summary); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Undo puts back what one application replaced, provided none of it was
// edited since.
func (s *Service) Undo(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock := s.lockParts()
	defer unlock()
	if err := s.canRestore(ctx, id); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT document FROM pse_layouts_history WHERE id=?`, id).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("application introuvable")
		}
		return err
	}
	var items []Item
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return err
	}
	var edited []string
	for _, it := range items {
		p, ok := s.part(it.Part)
		if !ok {
			return fmt.Errorf("élément inconnu : %s", it.Part)
		}
		cur, err := p.Read(ctx, tx, it.Key)
		if err != nil {
			return err
		}
		if string(cur) != string(orNil(it.After)) {
			edited = append(edited, it.Label)
		}
	}
	if len(edited) > 0 {
		return fmt.Errorf("%w : modifié depuis cette application — %s", ErrConflict, strings.Join(edited, ", "))
	}
	for _, it := range items {
		p, _ := s.part(it.Part)
		if err := p.Write(ctx, tx, it.Key, orNil(it.Before)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM pse_layouts_history WHERE id=?`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify(ctx, items)
	return nil
}

// canRestore runs before the undo transaction: parts may query their services.
func (s *Service) canRestore(ctx context.Context, id string) error {
	var raw string
	if err := s.db.QueryRowContext(ctx, `SELECT document FROM pse_layouts_history WHERE id=?`, id).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("application introuvable")
		}
		return err
	}
	var items []Item
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return err
	}
	for _, it := range items {
		p, ok := s.part(it.Part)
		if ok && p.CanRestore != nil && orNil(it.Before) != nil {
			if err := p.CanRestore(ctx, it.Before); err != nil {
				return fmt.Errorf("%w : %s — %w", ErrConflict, it.Label, err)
			}
		}
	}
	return nil
}

func orNil(v json.RawMessage) json.RawMessage {
	if len(v) == 0 || string(v) == "null" {
		return nil
	}
	return v
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrConflict) {
			status = http.StatusConflict
		}
		w.WriteHeader(status)
		v = map[string]string{"error": err.Error()}
	}
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Service) Handler(hooks ...PortableHooks) http.Handler {
	mux := http.NewServeMux()
	if len(hooks) > 0 {
		s.librariesChanged = hooks[0].LibrariesChanged
		s.portableRoutes(mux, hooks[0])
		galleryRoutes(mux)
	}
	list := func(w http.ResponseWriter, r *http.Request, err error) {
		if err != nil {
			reply(w, nil, err)
			return
		}
		entries, err := s.List(r.Context())
		reply(w, entries, err)
	}
	history := func(w http.ResponseWriter, r *http.Request, err error) {
		if err != nil {
			reply(w, nil, err)
			return
		}
		entries, err := s.History(r.Context())
		reply(w, entries, err)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { list(w, r, nil) })
	mux.HandleFunc("POST /{$}", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name   string   `json:"name"`
			From   string   `json:"from"`
			Parts  []string `json:"parts"`
			Viewer int64    `json:"viewer"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b)
		if err == nil && b.Viewer < 0 {
			err = errors.New("profil invalide")
		}
		if err == nil && b.Viewer > 0 && (slices.Contains(b.Parts, PartLibraries) || slices.Contains(b.Parts, PartCollections)) {
			err = errors.New("un profil ne porte que l’accueil et les rangées des bibliothèques")
		}
		if err == nil {
			err = s.Save(r.Context(), b.Name, b.From, Options{Parts: b.Parts, Source: b.Viewer})
		}
		list(w, r, err)
	})
	mux.HandleFunc("POST /{id}/plan", func(w http.ResponseWriter, r *http.Request) {
		var opt Options
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&opt); err != nil {
			reply(w, nil, err)
			return
		}
		plan, err := s.Preview(r.Context(), r.PathValue("id"), opt)
		reply(w, plan, err)
	})
	mux.HandleFunc("POST /{id}/apply", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Options
			Token string `json:"token"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b)
		if err == nil && b.Token == "" {
			err = errors.New("aperçu attendu avant d’appliquer")
		}
		if err == nil {
			err = s.Apply(r.Context(), r.PathValue("id"), b.Options, b.Token)
		}
		history(w, r, err)
	})
	mux.HandleFunc("GET /history", func(w http.ResponseWriter, r *http.Request) { history(w, r, nil) })
	mux.HandleFunc("POST /history/{id}/undo", func(w http.ResponseWriter, r *http.Request) {
		history(w, r, s.Undo(r.Context(), r.PathValue("id")))
	})
	mux.HandleFunc("DELETE /{id}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		_, err := s.db.ExecContext(r.Context(), `DELETE FROM pse_layouts_templates WHERE id=?`, r.PathValue("id"))
		s.mu.Unlock()
		list(w, r, err)
	})
	return mux
}
