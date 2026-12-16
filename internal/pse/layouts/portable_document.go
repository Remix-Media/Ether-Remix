package layouts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

type exportReferences struct {
	refs               []reference
	locals             []localReference
	inventory          []localReference
	validateCollection func(*core.CollectionSpec) error
	kids               map[int64]bool
}

func (e *exportReferences) truncate(n int) {
	e.refs, e.locals = e.refs[:n], e.locals[:n]
}

func (e *exportReferences) lookup(kind, form, value string, withRecipe bool) (string, error) {
	i := slices.IndexFunc(e.inventory, func(l localReference) bool {
		if l.kind != kind {
			return false
		}
		switch form {
		case "public":
			return l.publicID == value
		case "smart":
			return core.SmartKey(l.id).String() == value
		case "id":
			return l.key() == value
		default:
			return l.publicID == value && l.producer() == strings.TrimPrefix(form, "ether:")
		}
	})
	if i < 0 {
		return "", errUnavailable
	}
	l := e.inventory[i]
	if !safeText(l.name, 160) || strings.TrimSpace(l.name) == "" || !portableType(kind, l.typ) {
		return "", errUnavailable
	}
	j := slices.IndexFunc(e.locals, func(other localReference) bool { return other.kind == kind && other.id == l.id })
	if j < 0 {
		j = len(e.refs)
		ref := reference{Kind: kind, Name: l.name, Type: l.typ, Builtin: l.builtin}
		if l.library != nil {
			recipe := *l.library
			recipe.Kids = e.kids[l.id] && kind == "library"
			ref.Library = &recipe
		}
		e.refs = append(e.refs, ref)
		e.locals = append(e.locals, l)
	}
	if strings.HasPrefix(form, "ether:") {
		e.refs[j].Producer = l.producer()
	}
	if withRecipe && kind == "collection" && e.refs[j].Recipe == nil {
		n := len(e.refs)
		r := exportRecipe(l.spec, func(raw string) (string, bool) {
			ref, err := e.lookup("library", "id", raw, false)
			return ref, err == nil
		})
		if r != nil && r.valid(e.refs) && validateRecipe(r, e.refs, l.name, l.typ, e.validateCollection) == nil {
			e.refs[j].Recipe = r
		} else {
			e.truncate(n)
		}
	}
	return strconv.Itoa(j + 1), nil
}

func (s *Service) exportPortable(ctx context.Context, id string, kid int64, hooks PortableHooks) (portableFile, error) {
	name, d, err := s.read(ctx, id)
	if err != nil {
		return portableFile{}, err
	}
	f := portableFile{Format: portableFormat, Version: 1, Name: cleanText(name, 320), Parts: s.available(d), Warnings: []string{}}
	if f.Name == "" {
		f.Name = "Ether Remix"
	}
	local, err := portableInventory(ctx, s.db)
	if err != nil {
		return f, err
	}
	registry := exportReferences{refs: []reference{}, inventory: local, validateCollection: hooks.ValidateCollection}
	if kid != 0 {
		if registry.kids, err = kidLibraries(ctx, s.db, kid); err != nil {
			return f, err
		}
	}
	sources := hooks.Sources
	skippedRows, skippedItems, skippedPages := 0, 0, 0
	if raw := d["home"]; raw != nil {
		if hooks.LegacyPages != nil {
			raw, err = hooks.LegacyPages(ctx, raw, d)
			if err != nil {
				return f, err
			}
		}
		var doc struct {
			Pages []core.RowPage `json:"pages"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return f, err
		}
		for _, p := range doc.Pages {
			out := portablePage{ListOrder: p.ListOrder, OnlyFixed: p.OnlyFixed, Tuning: p.Tuning, SkipHome: p.SkipHome, Rows: []core.Row{}}
			if p.Key != core.PageHome {
				n := len(registry.refs)
				id, tab, ok := p.Key.Library()
				if !ok {
					skippedPages++
					continue
				}
				ref, err := registry.lookup("library", "id", strconv.FormatInt(int64(id), 10), false)
				if err != nil {
					skippedPages++
					continue
				}
				out.Library, _ = strconv.Atoi(ref)
				t, ok := registry.locals[out.Library-1].tab(tab, "")
				if !ok {
					registry.truncate(n)
					skippedPages++
					continue
				}
				out.Tab, out.TabLabel = tab, cleanText(t.Label, 120)
			}
			rowIDs := map[string]string{}
			for i, r := range p.Rows {
				if _, ok := portableAudience(r.Placement.Audience, kid); ok {
					rowIDs[r.ID] = localFileRowID(i)
				}
			}
			for _, r := range p.Rows {
				audience, ok := portableAudience(r.Placement.Audience, kid)
				if !ok {
					continue
				}
				n := len(registry.refs)
				row, err := translateRow(r, func(kind, form, value string) (string, error) { return registry.lookup(kind, form, value, true) }, sources, rowIDs)
				if err != nil {
					registry.truncate(n)
					skippedRows++
					continue
				}
				row.ID, row.Name = rowIDs[r.ID], cleanText(r.Name, 80)
				row.Placement.Audience = core.Audience{}
				if row.CollectionPage != nil {
					for i := range row.CollectionPage.Rows {
						x := &row.CollectionPage.Rows[i]
						x.ID, x.Name = localFileRowID(i), cleanText(x.Name, 80)
					}
				}
				if audience != "" {
					if out.Audiences == nil {
						out.Audiences = map[string]string{}
					}
					out.Audiences[row.ID] = audience
				}
				out.Rows = append(out.Rows, row)
			}
			if v := p.VariantFor(kid); v != nil && v.OnlyFixed != nil && *v.OnlyFixed {
				out.KidsOnlyFixed = true
			}
			n := len(out.Rows)
			out.Rows = pruneRows(out.Rows)
			skippedRows += n - len(out.Rows)
			kept := make(map[string]string)
			for _, row := range out.Rows {
				kept[row.ID] = row.ID
			}
			for id := range out.Audiences {
				if _, ok := kept[id]; !ok {
					delete(out.Audiences, id)
				}
			}
			for original, id := range rowIDs {
				if _, ok := kept[id]; !ok {
					delete(rowIDs, original)
				}
			}
			for _, pick := range p.ExcludedPicks {
				if pick.Viewer != 0 {
					continue
				}
				n := len(registry.refs)
				x := func(kind, form, value string) (string, error) { return registry.lookup(kind, form, value, false) }
				portable, err := translatePick(portablePick{Hub: pick.Hub, Source: pick.Source}, x, sources, rowIDs)
				if err != nil {
					registry.truncate(n)
					continue
				}
				out.ExcludedPicks = append(out.ExcludedPicks, portable)
			}
			f.Pages = append(f.Pages, out)
		}
	}
	for _, part := range []struct{ name, kind string }{{"libraries", "library"}, {"themeLibraries", "theme"}} {
		if d[part.name] == nil {
			continue
		}
		var items []struct {
			ID             int64
			Name           string
			Sort, Position int
		}
		if err := json.Unmarshal(d[part.name], &items); err != nil {
			return f, err
		}
		for _, item := range items {
			ref, err := registry.lookup(part.kind, "id", strconv.FormatInt(item.ID, 10), false)
			if err != nil {
				skippedItems++
				continue
			}
			i, _ := strconv.Atoi(ref)
			pos := item.Position
			if part.kind == "library" {
				pos = item.Sort
			}
			f.Libraries = append(f.Libraries, portableOrder{i, cleanText(item.Name, 160), pos})
		}
	}
	if d["collections"] != nil {
		var items []struct {
			ID              int64
			Fields, Targets map[string]json.RawMessage
		}
		if err := json.Unmarshal(d["collections"], &items); err != nil {
			return f, err
		}
		for _, item := range items {
			ref, err := registry.lookup("collection", "id", strconv.FormatInt(item.ID, 10), false)
			if err != nil {
				skippedItems++
				continue
			}
			i, _ := strconv.Atoi(ref)
			if v, ok := item.Targets["collectionsTab"]; ok {
				if item.Fields == nil {
					item.Fields = make(map[string]json.RawMessage)
				}
				item.Fields["browseInApps"] = v
			}
			raw, err := json.Marshal(item.Fields)
			if err != nil {
				return f, err
			}
			var sp core.CollectionSpec
			if err := json.Unmarshal(raw, &sp); err != nil {
				return f, err
			}
			f.Collections = append(f.Collections, portablePresentation{i, cleanText(sp.Name, 120), presentation(sp)})
		}
	}
	f.References = registry.refs
	f.Warnings = portableWarnings(skippedPages, skippedRows, skippedItems)
	if err := f.validate(hooks); err != nil {
		return f, err
	}
	raw, err := json.Marshal(f)
	if err == nil && len(raw) > portableLimit {
		err = errors.New("modèle trop volumineux pour être exporté")
	}
	return f, err
}

func (f portableFile) hasAudiences() bool {
	return slices.ContainsFunc(f.Pages, func(p portablePage) bool { return len(p.Audiences) > 0 || p.KidsOnlyFixed })
}

func portableType(kind, typ string) bool {
	switch kind {
	case "library":
		return slices.Contains([]string{"", "movie", "show", "mixed"}, typ)
	case "theme", "collection":
		return slices.Contains([]string{"movie", "show", "mixed"}, typ)
	}
	return false
}

func (l localReference) producer() string {
	if len(l.spec.Sources) == 1 {
		producer, _ := strings.CutPrefix(l.spec.Sources[0].Kind, "ether-row:")
		return producer
	}
	return ""
}

func (f portableFile) validate(hooks PortableHooks) error {
	if f.Format != portableFormat || f.Version != 1 {
		return errors.New("format ou version de modèle inconnu")
	}
	if _, err := validName(f.Name); err != nil || !safeText(f.Name, 320) {
		return errors.New("nom du fichier de modèle invalide")
	}
	if err := checkParts(f.Parts); err != nil {
		return err
	}
	if !safeText(f.Description, 600) {
		return errors.New("description de modèle invalide")
	}
	if len(f.References) > 1500 || len(f.Pages) > 250 || len(f.Warnings) > 20 {
		return errors.New("modèle trop volumineux")
	}
	for _, warning := range f.Warnings {
		if !safeText(warning, 300) {
			return errors.New("avertissement invalide")
		}
	}
	for _, r := range f.References {
		if strings.TrimSpace(r.Name) == "" || !safeText(r.Name, 160) || !portableType(r.Kind, r.Type) {
			return errors.New("référence non portable")
		}
		if r.Library != nil && (r.Kind != "library" || r.Builtin || !r.Library.valid(r.Type)) {
			return errors.New("recette de bibliothèque refusée")
		}
		if r.Builtin && (r.Kind != "library" || builtinLibraryID(r.Type) == 0) {
			return errors.New("bibliothèque intégrée invalide")
		}
		if r.Producer != "" {
			info, ok := hooks.Sources[r.Producer]
			if r.Kind != "collection" || !ok || info.Group == "portable-collection-page" || r.Recipe != nil {
				return errors.New("producteur de collection invalide")
			}
		}
		if r.Recipe != nil {
			if r.Kind != "collection" || !r.Recipe.valid(f.References) {
				return errors.New("recette de collection refusée")
			}
			if err := validateRecipe(r.Recipe, f.References, r.Name, r.Type, hooks.ValidateCollection); err != nil {
				return fmt.Errorf("recette « %s » : %w", r.Name, err)
			}
		}
	}
	x := func(kind, form, value string) (string, error) {
		i, err := referenceNumber(value, f.References, kind)
		if err == nil && strings.HasPrefix(form, "ether:") && f.References[i-1].Producer != strings.TrimPrefix(form, "ether:") {
			err = errors.New("producteur de rangée incompatible")
		}
		return value, err
	}
	pages := map[core.PageKey]bool{}
	for _, p := range f.Pages {
		if !slices.Contains(f.Parts, p.part()) {
			return errors.New("partie de page inattendue")
		}
		key := core.PageHome
		if p.Library != 0 {
			if _, err := x("library", "id", strconv.Itoa(p.Library)); err != nil {
				return err
			}
			key = core.LibraryPage(core.LibraryID(p.Library), p.Tab)
		} else if p.Tab != "" || p.TabLabel != "" {
			return errors.New("onglet sans bibliothèque")
		}
		if !safeText(p.TabLabel, 120) || pages[key] || len(p.Rows) > 1000 || len(p.ExcludedPicks) > 1000 {
			return errors.New("page de modèle invalide")
		}
		pages[key] = true
		work := p.page(key, p.Rows)
		if err := work.ValidateStructure(); err != nil {
			return err
		}
		ids := map[string]string{}
		for _, row := range p.Rows {
			ids[row.ID] = row.ID
		}
		for id, audience := range p.Audiences {
			if _, ok := ids[id]; !ok || (audience != audienceKids && audience != audienceAdults) {
				return errors.New("public de rangée invalide")
			}
		}
		for _, row := range p.Rows {
			if !fileRowPattern.MatchString(row.ID) || !safeText(row.Name, 80) ||
				len(row.Placement.Audience.Viewers) != 0 || row.Placement.Audience.Mode != "" {
				return errors.New("rangée commune attendue")
			}
			if row.CollectionPage != nil {
				if len(row.CollectionPage.Rows) > core.MaxPageRows {
					return errors.New("page de cartes trop longue")
				}
				seen := map[string]bool{}
				for _, child := range row.CollectionPage.Rows {
					if !fileRowPattern.MatchString(child.ID) || seen[child.ID] || !safeText(child.Name, 80) {
						return errors.New("rangée de cartes invalide")
					}
					seen[child.ID] = true
				}
			}
			if _, err := translateRow(row, x, hooks.Sources, ids); err != nil {
				return err
			}
		}
		for _, pick := range p.ExcludedPicks {
			if _, err := translatePick(pick, x, hooks.Sources, ids); err != nil {
				return err
			}
		}
	}
	for _, l := range f.Libraries {
		if !slices.Contains(f.Parts, PartLibraries) || l.Ref < 1 || l.Ref > len(f.References) ||
			!slices.Contains([]string{"library", "theme"}, f.References[l.Ref-1].Kind) || !safeText(l.Name, 160) {
			return errors.New("disposition de bibliothèque invalide")
		}
	}
	for _, c := range f.Collections {
		if !slices.Contains(f.Parts, PartCollections) || !safeText(c.Name, 120) || !c.Presentation.valid() {
			return errors.New("présentation de collection invalide")
		}
		if _, err := x("collection", "id", strconv.Itoa(c.Ref)); err != nil {
			return err
		}
	}
	return nil
}

func portableWarnings(pages, rows, items int) []string {
	out := []string{}
	if pages > 0 {
		out = append(out, fmt.Sprintf("Pages ignorées / Pages skipped: %d", pages))
	}
	if rows > 0 {
		out = append(out, fmt.Sprintf("Rangées ignorées / Rows skipped: %d", rows))
	}
	if items > 0 {
		out = append(out, fmt.Sprintf("Éléments ignorés / Items skipped: %d", items))
	}
	return out
}

func (f portableFile) document(resolved map[int]localReference, kid int64, hooks PortableHooks) (document, []string, error) {
	x := func(kind, form, value string) (string, error) {
		i, _ := strconv.Atoi(value)
		l, ok := resolved[i]
		if !ok || l.kind != kind {
			return "", errUnavailable
		}
		switch form {
		case "id":
			return l.key(), nil
		case "smart":
			return core.SmartKey(l.id).String(), nil
		case "public":
			return l.publicID, nil
		}
		if l.producer() != strings.TrimPrefix(form, "ether:") {
			return "", errUnavailable
		}
		return l.publicID, nil
	}
	out := document{}
	pages := []core.RowPage{}
	seenPages := map[core.PageKey]bool{}
	skippedPages, skippedRows, skippedItems := 0, 0, 0
	for _, p := range f.Pages {
		key := core.PageHome
		if p.Library != 0 {
			l, ok := resolved[p.Library]
			tab, tabOK := l.tab(p.Tab, p.TabLabel)
			if !ok || !tabOK {
				skippedPages++
				continue
			}
			key = core.LibraryPage(core.LibraryID(l.id), tab.Key)
		}
		if seenPages[key] {
			return nil, nil, errors.New("deux pages correspondent au même onglet")
		}
		seenPages[key] = true
		rowIDs := map[string]string{}
		for _, r := range p.Rows {
			id, err := newID()
			if err != nil {
				return nil, nil, err
			}
			rowIDs[r.ID] = "r" + id[:8]
		}
		rows := []core.Row{}
		for _, r := range p.Rows {
			row, err := translateRow(r, x, hooks.Sources, rowIDs)
			if errors.Is(err, errUnavailable) {
				skippedRows++
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			row.ID = rowIDs[r.ID]
			if audience := p.Audiences[r.ID]; audience != "" {
				a, ok := localAudience(audience, kid)
				if !ok {
					continue
				}
				row.Placement.Audience = a
			}
			rows = append(rows, row)
		}
		n := len(rows)
		rows = pruneRows(rows)
		skippedRows += n - len(rows)
		page := p.page(key, rows)
		if p.KidsOnlyFixed && kid > 0 {
			fixed := true
			page.Variants = []core.PageVariant{{Viewer: kid, OnlyFixed: &fixed, Rows: []core.RowOverride{}}}
		}
		kept := map[string]bool{}
		for _, row := range rows {
			kept[row.ID] = true
		}
		for original, id := range rowIDs {
			if !kept[id] {
				delete(rowIDs, original)
			}
		}
		for _, pick := range p.ExcludedPicks {
			pick, err := translatePick(pick, x, hooks.Sources, rowIDs)
			if errors.Is(err, errUnavailable) {
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			page.ExcludedPicks = append(page.ExcludedPicks, core.PagePickExclusion{Hub: pick.Hub, Source: pick.Source})
		}
		pages = append(pages, page)
	}
	var err error
	if slices.Contains(f.Parts, PartHome) || slices.Contains(f.Parts, PartRows) {
		out["home"], err = json.Marshal(struct {
			Pages     []core.RowPage `json:"pages"`
			Audiences bool           `json:"audiences,omitempty"`
		}{pages, f.hasAudiences()})
		if err != nil {
			return nil, nil, err
		}
	}
	if slices.Contains(f.Parts, PartLibraries) {
		type order struct {
			ID   int64
			Name string
			Sort int
		}
		type theme struct {
			ID       int64
			Name     string
			Position int
		}
		libraries, themes := []order{}, []theme{}
		seen := map[string]bool{}
		for _, l := range f.Libraries {
			local, ok := resolved[l.Ref]
			key := local.kind + ":" + local.key()
			if !ok || seen[key] {
				skippedItems++
				continue
			}
			seen[key] = true
			name := l.Name
			if name == "" {
				name = local.name
			}
			if local.kind == "library" {
				libraries = append(libraries, order{local.id, name, l.Position})
			} else {
				themes = append(themes, theme{local.id, name, l.Position})
			}
		}
		out["libraries"], err = json.Marshal(libraries)
		if err != nil {
			return nil, nil, err
		}
		out["themeLibraries"], err = json.Marshal(themes)
		if err != nil {
			return nil, nil, err
		}
	}
	if slices.Contains(f.Parts, PartCollections) {
		type item struct {
			ID     int64
			Fields map[string]json.RawMessage
		}
		items := []item{}
		seen := map[int64]bool{}
		for _, c := range f.Collections {
			l, ok := resolved[c.Ref]
			if !ok || seen[l.id] {
				skippedItems++
				continue
			}
			seen[l.id] = true
			raw, err := json.Marshal(c.Presentation)
			if err != nil {
				return nil, nil, err
			}
			i := item{ID: l.id}
			if err := json.Unmarshal(raw, &i.Fields); err != nil {
				return nil, nil, err
			}
			name := c.Name
			if name == "" {
				name = l.name
			}
			i.Fields["name"], _ = json.Marshal(name)
			// A visual or description omitted for privacy keeps its destination value.
			for field, value := range map[string]any{"artwork": l.spec.Artwork, "description": l.spec.Description} {
				if _, ok := i.Fields[field]; !ok {
					i.Fields[field], _ = json.Marshal(value)
				}
			}
			items = append(items, i)
		}
		out["collections"], err = json.Marshal(items)
		if err != nil {
			return nil, nil, err
		}
	}
	return out, portableWarnings(skippedPages, skippedRows, skippedItems), nil
}
