package personalize

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/layouts"
)

type templatePages struct {
	Pages []core.RowPage `json:"pages"`
	// PSE-HOOK: rangées enfants et adultes d’un modèle partagé — voir docs/pse/FORK.fr.md
	// Audiences marks a template whose rows are reserved on purpose to a
	// profile of this server (kids) or to everyone but it (adults).
	Audiences bool `json:"audiences,omitempty"`
}

func templatePagePart(key core.PageKey) string {
	if key == core.PageHome {
		return layouts.PartHome
	}
	return layouts.PartRows
}

// LayoutTemplatePart carries the Recommendations pages: Home and the rows of
// each library. Applying to profiles only writes their variants and own rows.
func (e *Engine) LayoutTemplatePart() layouts.Part {
	return layouts.Part{
		Name:      "home",
		Selects:   []string{layouts.PartHome, layouts.PartRows},
		PerViewer: true,
		Capture:   e.captureTemplatePages,
		Contains:  templatePagesContain,
		Plan:      e.planTemplatePages,
		Read:      readTemplatePage,
		Write:     e.writeTemplatePage,
		CanRestore: func(ctx context.Context, raw json.RawMessage) error {
			var p core.RowPage
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			var gone layouts.Plan
			e.withoutMissingCollections(ctx, p, "", &gone)
			if len(gone.Warnings) > 0 {
				return errors.New("une collection de ses rangées a été supprimée depuis")
			}
			return nil
		},
		Changed: func(ctx context.Context, _ []string) {
			e.applyRemote(ctx, []string{"layout", "owner_rows"}, false)
			e.notify("layout")
			e.notify("owner_rows")
		},
		Lock: func() func() {
			e.saveMu.Lock()
			return e.saveMu.Unlock
		},
	}
}

func templatePagesContain(raw json.RawMessage) []string {
	var doc struct {
		Pages *[]core.RowPage `json:"pages"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Pages == nil {
		return []string{layouts.PartHome, layouts.PartRows} // pre-pages snapshot
	}
	var out []string
	for _, p := range *doc.Pages {
		if part := templatePagePart(p.Key); !slices.Contains(out, part) {
			out = append(out, part)
		}
	}
	return out
}

func (e *Engine) captureTemplatePages(ctx context.Context, opt layouts.Options) (json.RawMessage, error) {
	saved, err := e.store.loadPages(ctx)
	if err != nil {
		return nil, err
	}
	if _, ok := saved[core.PageHome]; !ok {
		saved[core.PageHome] = DefaultPage(core.PageHome)
	}
	doc := templatePages{Pages: []core.RowPage{}}
	for _, key := range slices.Sorted(maps.Keys(saved)) {
		if !opt.Has(templatePagePart(key)) {
			continue
		}
		p := saved[key]
		if opt.Source > 0 {
			p = pageAsSeenBy(p, opt.Source)
		}
		doc.Pages = append(doc.Pages, p)
	}
	if len(doc.Pages) == 0 {
		return nil, errors.New("aucune page à enregistrer pour cette sélection")
	}
	return json.Marshal(doc)
}

// visiblePageRows lists the rows a viewer is shown, in their order, with the
// viewer's overrides folded in. Viewer zero is the common setup.
func visiblePageRows(p core.RowPage, viewer int64) []core.Row {
	v := p.VariantFor(viewer)
	var ranked, pinned []core.Row
	for _, row := range p.Rows {
		pinnable := !p.ListOrder
		if v != nil {
			for _, o := range v.Rows {
				if o.Row != row.ID {
					continue
				}
				if o.Look != nil {
					row.Look = *o.Look
				}
				if o.Placement != nil {
					row.Placement = *o.Placement
					pinnable = true
				}
			}
		}
		if !row.Placement.Audience.Includes(viewer) || row.Placement.Mode == core.PlacementHide {
			continue
		}
		if pinnable && row.Placement.Mode == core.PlacementPinned && row.Placement.Position > 0 {
			pinned = append(pinned, row)
		} else {
			ranked = append(ranked, row)
		}
	}
	return placePinned(ranked, pinned, func(r core.Row) int { return r.Placement.Position - 1 })
}

// pageAsSeenBy flattens a page into what one profile gets, with nothing left
// that names a profile.
func pageAsSeenBy(p core.RowPage, viewer int64) core.RowPage {
	out := core.RowPage{Key: p.Key, ListOrder: p.ListOrder, OnlyFixed: p.OnlyFixed, Tuning: p.Tuning, SkipHome: p.SkipHome, Rows: []core.Row{}}
	if v := p.VariantFor(viewer); v != nil && v.OnlyFixed != nil {
		out.OnlyFixed = v.OnlyFixed
	}
	for i, row := range visiblePageRows(p, viewer) {
		row.Placement.Audience = core.Audience{Mode: core.AudienceEveryone}
		if p.ListOrder {
			clearPosition(&row.Placement)
		} else if row.Placement.Mode == core.PlacementPinned {
			row.Placement.Position = i + 1
		}
		out.Rows = append(out.Rows, row)
	}
	for _, pick := range p.ExcludedPicks {
		if pick.Viewer == 0 || pick.Viewer == viewer {
			pick.Viewer = 0
			out.ExcludedPicks = append(out.ExcludedPicks, pick)
		}
	}
	return out
}

func readTemplatePage(ctx context.Context, q layouts.Querier, key string) (json.RawMessage, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT document FROM personalize_pages WHERE page=?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p core.RowPage
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return nil, err
	}
	return templatePageValue(p)
}

// templatePageValue drops the save counters. Which profiles have their own
// revision is kept: it decides how the page is read back.
func templatePageValue(p core.RowPage) (json.RawMessage, error) {
	p.Revision, p.ScopeBaseRevision, p.UpdatedAt = 0, 0, time.Time{}
	if len(p.ScopeRevisions) > 0 {
		keys := make(map[int64]int64, len(p.ScopeRevisions))
		for k := range p.ScopeRevisions {
			keys[k] = 0
		}
		p.ScopeRevisions = keys
	}
	return json.Marshal(p)
}

func (e *Engine) writeTemplatePage(ctx context.Context, q layouts.Querier, key string, raw json.RawMessage) error {
	if raw == nil {
		_, err := q.ExecContext(ctx, `DELETE FROM personalize_pages WHERE page=?`, key)
		return err
	}
	var p core.RowPage
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	var rev int64
	if err := q.QueryRowContext(ctx, `SELECT revision FROM personalize_pages WHERE page=?`, key).Scan(&rev); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// A new revision for every scope: editors opened before this write must
	// reload rather than save over it.
	rev++
	p.Key, p.Revision, p.ScopeBaseRevision, p.UpdatedAt = core.PageKey(key), rev, rev, e.now()
	for k := range p.ScopeRevisions {
		p.ScopeRevisions[k] = rev
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO personalize_pages(page,document,revision) VALUES(?,?,?) ON CONFLICT(page) DO UPDATE SET document=excluded.document,revision=excluded.revision`, key, string(b), rev)
	return err
}

func (e *Engine) planTemplatePages(ctx context.Context, d map[string]json.RawMessage, opt layouts.Options, plan *layouts.Plan) error {
	raw, err := e.prepareLegacyTemplate(ctx, d["home"], d)
	if err != nil {
		return err
	}
	var doc templatePages
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	// Read each Before ahead of the pages planned from: a write landing in
	// between then fails the comparison inside the transaction.
	befores := map[core.PageKey]json.RawMessage{}
	for _, t := range doc.Pages {
		if befores[t.Key], err = readTemplatePage(ctx, e.store.db, string(t.Key)); err != nil {
			return err
		}
	}
	stored, err := e.store.loadPages(ctx)
	if err != nil {
		return err
	}
	for _, t := range doc.Pages {
		part := templatePagePart(t.Key)
		if !t.Key.Valid() || !opt.Has(part) {
			continue
		}
		label := e.templatePageLabel(ctx, t.Key)
		if id, _, library := t.Key.Library(); library {
			if _, found := e.pageLibraryFor(ctx, id); !found {
				if _, found := e.sectionMediaType(ctx, int(id)); !found {
					plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s : bibliothèque introuvable, page ignorée.", label))
					continue
				}
			}
		}
		t = e.withoutMissingCollections(ctx, t, label, plan)
		cur, saved := stored[t.Key]
		if !saved {
			cur, _ = e.Page(ctx, t.Key)
			cur = e.editableDefaultPage(ctx, cur)
		}
		var next core.RowPage
		viewers := opt.Viewers
		if len(viewers) == 0 {
			next = templateForEveryone(cur, t, opt.ResetPersonal, doc.Audiences)
			viewers = []int64{0}
			next, err = e.normalizeTemplatePage(ctx, cur, next, opt.ResetPersonal || doc.Audiences)
		} else {
			next = clonePage(cur)
			for _, v := range viewers {
				next = templateForViewer(next, t, v)
			}
			// Validate only: normalizing would re-sort the other profiles' pins.
			_, err = e.NormalizePage(ctx, next)
		}
		if err != nil {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s : page ignorée (%s).", label, err))
			continue
		}
		touched := false
		for _, v := range viewers {
			changes, differs := e.templatePageChanges(ctx, cur, next, v)
			// PSE-HOOK: aperçu des changements de réglages sans modification de rangée — voir docs/pse/FORK.fr.md
			if differs && !slices.ContainsFunc(changes, func(c layouts.Change) bool { return c.Kind != "unchanged" }) {
				changes = append(changes, layouts.Change{Viewer: v, Kind: "changed", Name: label})
			}
			for i := range changes {
				changes[i].Part, changes[i].Page = part, label
			}
			plan.Changes = append(plan.Changes, changes...)
			touched = touched || differs
		}
		if !touched {
			continue
		}
		// Binding a source variant creates its collection: never for a preview.
		if plan.Applying {
			if _, err := e.bindEtherCollections(ctx, &next); err != nil {
				return err
			}
		}
		after, err := templatePageValue(next)
		if err != nil {
			return err
		}
		plan.Items = append(plan.Items, layouts.Item{Key: string(t.Key), Label: label, Before: befores[t.Key], HasBefore: true, After: after})
	}
	return nil
}

func (e *Engine) templatePageLabel(ctx context.Context, key core.PageKey) string {
	id, _, ok := key.Library()
	if !ok {
		return "Accueil"
	}
	if lib, found := e.pageLibraryFor(ctx, id); found && lib.Name != "" {
		return lib.Name
	}
	return fmt.Sprintf("Bibliothèque %d", id)
}

func (e *Engine) withoutMissingCollections(ctx context.Context, p core.RowPage, label string, plan *layouts.Plan) core.RowPage {
	if _, supported := e.opts.Collections.(interface {
		GetSpec(context.Context, string) (*core.CollectionSpec, error)
	}); !supported {
		return p
	}
	p = clonePage(p)
	gone := map[string]bool{}
	p.Rows = slices.DeleteFunc(p.Rows, func(row core.Row) bool {
		if row.Source.Kind != SourceCollection || e.collectionSpec(ctx, row.Source.Param("collection", "")) != nil {
			return false
		}
		gone[row.ID] = true
		name := row.Name
		if name == "" {
			name = row.Source.Param("collection", "")
		}
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s : rangée « %s » ignorée, sa collection n’existe plus.", label, name))
		return true
	})
	for i := range p.Variants {
		p.Variants[i].Rows = slices.DeleteFunc(p.Variants[i].Rows, func(o core.RowOverride) bool { return gone[o.Row] })
	}
	return p
}

// templateRowSignature identifies the same row under different ids.
func templateRowSignature(row core.Row) string {
	if row.Source.Kind == core.RowSourceSeasonal {
		return row.Source.Kind // one per page
	}
	b, _ := json.Marshal([]any{row.Source.Kind, row.Source.CollectionID, row.Source.Params, row.Scope, core.RowPlacementHub(row.PickedHub)})
	return string(b)
}

// matchTemplateRows pairs each template row with a current row: same id
// first, then same source. Unpaired rows map to -1.
func matchTemplateRows(rows, current []core.Row, usable func(core.Row) bool) []int {
	out := make([]int, len(rows))
	used := make([]bool, len(current))
	for i := range out {
		out[i] = -1
	}
	for i, row := range rows {
		j := slices.IndexFunc(current, func(c core.Row) bool { return c.ID == row.ID })
		if j >= 0 && !used[j] && usable(current[j]) {
			out[i], used[j] = j, true
		}
	}
	for i, row := range rows {
		if out[i] >= 0 {
			continue
		}
		sig := templateRowSignature(row)
		for j, c := range current {
			if !used[j] && usable(c) && templateRowSignature(c) == sig {
				out[i], used[j] = j, true
				break
			}
		}
	}
	return out
}

// templateForEveryone replaces the common layout of a page. Unless reset,
// rows reserved to profiles and every per-profile change stay as they are,
// and a row that stays keeps its current audience.
func templateForEveryone(cur, t core.RowPage, reset, audiences bool) core.RowPage {
	next := clonePage(cur)
	t = clonePage(t)
	next.ListOrder, next.OnlyFixed, next.Tuning, next.SkipHome = t.ListOrder, t.OnlyFixed, t.Tuning, t.SkipHome
	match := matchTemplateRows(t.Rows, cur.Rows, func(core.Row) bool { return true })
	ids := map[string]string{}
	taken := map[string]bool{}
	for _, row := range cur.Rows {
		taken[row.ID] = true
	}
	next.Rows = []core.Row{}
	kept := map[string]bool{}
	for i, row := range t.Rows {
		from := row.ID
		if j := match[i]; j >= 0 {
			old := cur.Rows[j]
			row.ID = old.ID
			if audiences && old.Placement.Audience.Mode == core.AudienceOnly && !sameAudience(old.Placement.Audience, row.Placement.Audience) {
				row.ID = NewRowID() // the same content, reserved to another profile
			} else if !reset && !audiences {
				if old.Placement.Audience.Mode == core.AudienceOnly {
					ids[from] = old.ID
					continue // stays with its profiles, below
				}
				row.Placement.Audience = old.Placement.Audience
			}
		} else if taken[row.ID] || !core.ValidRowID(row.ID) {
			row.ID = NewRowID()
		}
		if !reset && !audiences && row.Placement.Audience.Mode == core.AudienceOnly {
			continue // another setup's profile rows
		}
		ids[from] = row.ID
		kept[row.ID] = true
		next.Rows = append(next.Rows, row)
	}
	if reset {
		next.Variants = t.Variants
		for i := range next.Variants {
			for j, o := range next.Variants[i].Rows {
				if id, ok := ids[o.Row]; ok && o.Row != "" {
					next.Variants[i].Rows[j].Row = id
				}
			}
		}
		next.ExcludedPicks = t.ExcludedPicks
	} else {
		for _, row := range cur.Rows {
			if kept[row.ID] {
				continue
			}
			if row.Placement.Audience.Mode != core.AudienceOnly {
				viewers := profilesKeepingRow(cur, row)
				if len(viewers) == 0 {
					continue
				}
				row.Placement = core.RowPlacement{Mode: core.PlacementAuto, When: row.Placement.When, Audience: core.Audience{Mode: core.AudienceOnly, Viewers: viewers}}
			}
			kept[row.ID] = true
			next.Rows = append(next.Rows, row)
		}
		next.ExcludedPicks = nil
		for _, pick := range t.ExcludedPicks {
			if pick.Viewer == 0 {
				next.ExcludedPicks = append(next.ExcludedPicks, pick)
			}
		}
		for _, pick := range cur.ExcludedPicks {
			if pick.Viewer != 0 {
				next.ExcludedPicks = append(next.ExcludedPicks, pick)
			}
		}
	}
	for i := range next.Variants {
		next.Variants[i].Rows = slices.DeleteFunc(next.Variants[i].Rows, func(o core.RowOverride) bool {
			return o.Row != "" && !kept[o.Row]
		})
	}
	if !reset {
		hideNewSharedRows(cur, &next)
	}
	if audiences && !reset {
		for _, tv := range t.Variants {
			i := slices.IndexFunc(next.Variants, func(v core.PageVariant) bool { return v.Viewer == tv.Viewer })
			if i < 0 {
				next.Variants = append(next.Variants, tv)
			} else {
				next.Variants[i].OnlyFixed = tv.OnlyFixed
			}
		}
	}
	return next
}

func sameAudience(a, b core.Audience) bool {
	return a.Mode == b.Mode && slices.Equal(a.Viewers, b.Viewers)
}

// profilesKeepingRow lists the profiles whose own changes show this row.
func profilesKeepingRow(p core.RowPage, row core.Row) []int64 {
	var out []int64
	for _, v := range p.Variants {
		if slices.ContainsFunc(v.Rows, func(o core.RowOverride) bool {
			if o.Row != row.ID {
				return false
			}
			if o.Placement == nil {
				return o.Look != nil && row.Placement.Mode != core.PlacementHide && row.Placement.Audience.Includes(v.Viewer)
			}
			return o.Placement.Mode != core.PlacementHide && o.Placement.Audience.Includes(v.Viewer)
		}) {
			out = append(out, v.Viewer)
		}
	}
	return out
}

// normalizeTemplatePage runs the ordinary save normalization, keeping the
// placement of rows that belong to profiles.
func (e *Engine) normalizeTemplatePage(ctx context.Context, cur, next core.RowPage, reset bool) (core.RowPage, error) {
	out, err := e.NormalizePage(ctx, next)
	if err != nil || reset {
		return out, err
	}
	for i := range out.Rows {
		old := cur.RowByID(out.Rows[i].ID)
		if old != nil && old.Placement.Audience.Mode == core.AudienceOnly {
			out.Rows[i].Placement = old.Placement
		}
	}
	// Keep the keys that tell the loader not to re-sort profile pins.
	out.ScopeRevisions = maps.Clone(cur.ScopeRevisions)
	return out, nil
}

// templateForViewer gives one profile the template's page. Shared rows are
// only touched through that profile's overrides; rows the template adds
// belong to the profile alone.
func templateForViewer(cur, t core.RowPage, viewer int64) core.RowPage {
	next := clonePage(cur)
	next.Rows = slices.DeleteFunc(next.Rows, func(row core.Row) bool { return pageRowScope(row) == viewer })
	wanted := visiblePageRows(t, 0)
	match := matchTemplateRows(wanted, next.Rows, func(row core.Row) bool {
		a := row.Placement.Audience
		return a.Mode != core.AudienceOnly || a.Includes(viewer)
	})
	taken := map[string]bool{}
	for _, row := range cur.Rows {
		taken[row.ID] = true
	}
	onlyFixed := t.OnlyFixed != nil && *t.OnlyFixed
	variant := core.PageVariant{Viewer: viewer, OnlyFixed: &onlyFixed, Rows: []core.RowOverride{}}
	matched := map[string]bool{}
	var added []core.Row
	everyone := core.Audience{Mode: core.AudienceEveryone}
	for i, row := range wanted {
		place := core.RowPlacement{Mode: core.PlacementPinned, Position: i + 1, When: row.Placement.When, Audience: everyone}
		if j := match[i]; j >= 0 {
			shared := next.Rows[j]
			matched[shared.ID] = true
			o := core.RowOverride{Row: shared.ID, Placement: &place}
			if row.Look != shared.Look {
				look := row.Look
				o.Look = &look
			}
			variant.Rows = append(variant.Rows, o)
			continue
		}
		own := clonePage(core.RowPage{Rows: []core.Row{row}}).Rows[0]
		if taken[own.ID] || !core.ValidRowID(own.ID) {
			own.ID = NewRowID()
		}
		taken[own.ID] = true
		own.Placement = core.RowPlacement{Mode: core.PlacementAuto, When: row.Placement.When, Audience: core.Audience{Mode: core.AudienceOnly, Viewers: []int64{viewer}}}
		added = append(added, own)
		place.Audience = own.Placement.Audience
		variant.Rows = append(variant.Rows, core.RowOverride{Row: own.ID, Placement: &place})
	}
	previous := cur.VariantFor(viewer)
	for _, row := range next.Rows {
		if matched[row.ID] {
			continue
		}
		shown := row.Placement.Audience.Includes(viewer)
		if previous != nil {
			for _, o := range previous.Rows {
				if o.Row == row.ID && o.Placement != nil {
					shown = shown || o.Placement.Mode != core.PlacementHide && o.Placement.Audience.Includes(viewer)
				}
			}
		}
		if shown {
			variant.Rows = append(variant.Rows, core.RowOverride{Row: row.ID, Placement: &core.RowPlacement{Mode: core.PlacementHide, Audience: everyone}})
		}
	}
	next.Rows = append(next.Rows, added...)
	ids := map[string]bool{}
	for _, row := range next.Rows {
		ids[row.ID] = true
	}
	next.Variants = slices.DeleteFunc(next.Variants, func(v core.PageVariant) bool { return v.Viewer == viewer })
	for i := range next.Variants {
		next.Variants[i].Rows = slices.DeleteFunc(next.Variants[i].Rows, func(o core.RowOverride) bool {
			return o.Row != "" && !ids[o.Row]
		})
	}
	next.Variants = append(next.Variants, variant)
	next.ExcludedPicks = slices.DeleteFunc(next.ExcludedPicks, func(pick core.PagePickExclusion) bool { return pick.Viewer == viewer })
	for _, pick := range t.ExcludedPicks {
		if pick.Viewer == 0 && !slices.ContainsFunc(next.ExcludedPicks, func(p core.PagePickExclusion) bool { return p.Viewer == 0 && p.Hub == pick.Hub }) {
			pick.Viewer = viewer
			next.ExcludedPicks = append(next.ExcludedPicks, pick)
		}
	}
	revisions := maps.Clone(next.ScopeRevisions)
	if revisions == nil {
		revisions = map[int64]int64{}
	}
	revisions[viewer] = 0
	next.ScopeRevisions = revisions
	return next
}

func (e *Engine) templateRowName(ctx context.Context, row core.Row) string {
	if row.Name != "" {
		return row.Name
	}
	if row.Source.Kind == SourceCollection {
		if spec := e.collectionSpec(ctx, row.Source.Param("collection", "")); spec != nil && spec.Name != "" {
			return spec.Name
		}
	}
	if info, ok := e.sourceInfo(row.Source.Kind); ok && info.Title != "" {
		return info.Title
	}
	return row.Source.Kind
}

// templatePageChanges compares what a viewer is shown before and after.
func (e *Engine) templatePageChanges(ctx context.Context, cur, next core.RowPage, viewer int64) ([]layouts.Change, bool) {
	before, after := visiblePageRows(cur, viewer), visiblePageRows(next, viewer)
	match := matchTemplateRows(after, before, func(core.Row) bool { return true })
	kept := make([]bool, len(before))
	// Rank among the rows present on both sides, so one insertion does not
	// mark everything below it as moved.
	for _, j := range match {
		if j >= 0 {
			kept[j] = true
		}
	}
	rank := make([]int, len(before))
	n := 0
	for j := range before {
		rank[j] = n
		if kept[j] {
			n++
		}
	}
	var out []layouts.Change
	differs := false
	n = 0
	for i, row := range after {
		c := layouts.Change{Viewer: viewer, Kind: "added", Name: e.templateRowName(ctx, row)}
		if j := match[i]; j >= 0 {
			old := before[j]
			switch {
			case rank[j] != n:
				c.Kind = "moved"
			case old.Name != row.Name || old.Look != row.Look || !sameTemplateWhen(old.Placement.When, row.Placement.When):
				c.Kind = "changed"
			default:
				c.Kind = "unchanged"
			}
			n++
		}
		differs = differs || c.Kind != "unchanged"
		out = append(out, c)
	}
	for j, row := range before {
		if !kept[j] {
			differs = true
			out = append(out, layouts.Change{Viewer: viewer, Kind: "hidden", Name: e.templateRowName(ctx, row)})
		}
	}
	if viewer == 0 {
		// Page settings and profile rows have no line of their own.
		a, _ := templatePageValue(cur)
		b, _ := templatePageValue(next)
		differs = differs || string(a) != string(b)
	} else {
		differs = differs || onlyFixedFor(cur, viewer) != onlyFixedFor(next, viewer)
	}
	return out, differs
}

func onlyFixedFor(p core.RowPage, viewer int64) bool {
	fixed := p.OnlyFixed
	if v := p.VariantFor(viewer); v != nil && v.OnlyFixed != nil {
		fixed = v.OnlyFixed
	}
	return fixed != nil && *fixed
}

func sameTemplateWhen(a, b *core.Schedule) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
