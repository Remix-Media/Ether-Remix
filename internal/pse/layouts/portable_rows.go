package layouts

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

var errUnavailable = errors.New("référence introuvable")

type translator func(kind, form, value string) (string, error)

func translateSource(src *core.RowSource, x translator, sources map[string]core.RowSourceInfo, nested bool) error {
	info, ok := sources[src.Kind]
	if !ok || (info.Group == "portable-collection-page") != nested {
		return errors.New("source non portable")
	}
	src.Params = maps.Clone(src.Params)
	if src.Kind == "collection-cards" && src.Params["match"] != "" {
		delete(src.Params, "collections")
	}
	if src.CollectionID != "" {
		if nested || src.Kind == "collection" || src.Kind == "collection-cards" || src.Kind == "seasonal" {
			return errors.New("collection de source incompatible")
		}
		v, err := x("collection", "ether:"+src.Kind, src.CollectionID)
		if err != nil {
			return err
		}
		src.CollectionID = v
	}
	if src.Seasonal != nil {
		if src.Kind != core.RowSourceSeasonal {
			return errors.New("fêtes hors rangée saisonnière")
		}
		seasonal := *src.Seasonal
		seasonal.Holidays = slices.Clone(seasonal.Holidays)
		for i, h := range seasonal.Holidays {
			if h.CollectionID != "" {
				v, err := x("collection", "public", h.CollectionID)
				if err != nil {
					return err
				}
				seasonal.Holidays[i].CollectionID = v
			}
		}
		src.Seasonal = &seasonal
	}
	// The collection-list validator expects Smart keys. Its entries are
	// checked individually below, before they can become local keys.
	params := maps.Clone(src.Params)
	delete(params, "collections")
	if err := info.ValidateParams(params); err != nil {
		return err
	}
	for key, val := range src.Params {
		if !safeText(val, 1200) {
			return errors.New("paramètre non portable")
		}
		if val == "" {
			if key == "collections" && src.Kind != "collection-cards" {
				return errors.New("liste de collections inattendue")
			}
			continue
		}
		switch key {
		case "collection":
			v, err := x("collection", "public", val)
			if err != nil {
				return err
			}
			src.Params[key] = v
		case "collections":
			if src.Kind != "collection-cards" {
				return errors.New("liste de collections inattendue")
			}
			ids := strings.Split(val, ",")
			if len(ids) > core.MaxCollectionCards {
				return errors.New("trop de cartes de collection")
			}
			for i, id := range ids {
				v, err := x("collection", "smart", strings.TrimSpace(id))
				if err != nil {
					return err
				}
				ids[i] = v
			}
			src.Params[key] = strings.Join(ids, ",")
		case "media":
			if raw, found := strings.CutPrefix(val, "library:"); found {
				v, err := x("library", "id", raw)
				if err != nil {
					return err
				}
				src.Params[key] = "library:" + v
			} else if !slices.Contains([]string{"all", "movie", "show"}, val) {
				return errors.New("type de média non portable")
			}
		}
	}
	return nil
}

var (
	fileRowPattern = regexp.MustCompile(`^r[0-9]{8}$`)
	hubLibrary     = regexp.MustCompile(`^(library\.recent\.|(?:movie|tv)\.inprogress\.)([1-9][0-9]*)$`)
	hubRow         = regexp.MustCompile(`^(home\.|watchlist\.)(r[a-z0-9]{8})(?:@([1-9][0-9]*))?(\.(?:available|coming))?$`)
)

func translateHub(hub string, x translator, rowIDs map[string]string) (string, error) {
	if hub == "" {
		return "", nil
	}
	if m := hubLibrary.FindStringSubmatch(hub); m != nil {
		id, err := x("library", "id", m[2])
		return m[1] + id, err
	}
	if m := hubRow.FindStringSubmatch(hub); m != nil {
		id, ok := rowIDs[m[2]]
		if !ok {
			return "", errUnavailable
		}
		if m[3] != "" {
			lib, err := x("library", "id", m[3])
			if err != nil {
				return "", err
			}
			id += "@" + lib
		}
		return m[1] + id + m[4], nil
	}
	if raw, ok := strings.CutPrefix(hub, "home.collection."); ok {
		id, err := x("collection", "public", raw)
		return "home.collection." + id, err
	}
	return "", errors.New("rangée liée à un identifiant non portable")
}

func translateRow(row core.Row, x translator, sources map[string]core.RowSourceInfo, rowIDs map[string]string) (core.Row, error) {
	if err := translateSource(&row.Source, x, sources, false); err != nil {
		return row, err
	}
	var err error
	row.PickedHub, err = translateHub(row.PickedHub, x, rowIDs)
	if err != nil {
		return row, err
	}
	row.Scope.Libraries = slices.Clone(row.Scope.Libraries)
	for i, id := range row.Scope.Libraries {
		v, err := x("library", "id", strconv.FormatInt(int64(id), 10))
		if err != nil {
			return row, err
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return row, err
		}
		row.Scope.Libraries[i] = core.LibraryID(n)
	}
	if row.CollectionPage != nil {
		if row.Source.Kind != "collection-cards" {
			return row, errors.New("page de cartes inattendue")
		}
		page := &core.CollectionPageLayout{Rows: slices.Clone(row.CollectionPage.Rows)}
		for i := range page.Rows {
			if err := translateSource(&page.Rows[i].Source, x, sources, true); err != nil {
				return row, err
			}
		}
		row.CollectionPage = page
	}
	return row, nil
}

func localFileRowID(i int) string { return fmt.Sprintf("r%08d", i+1) }

func (p portablePage) page(key core.PageKey, rows []core.Row) core.RowPage {
	return core.RowPage{Key: key, OnlyFixed: p.OnlyFixed, Tuning: p.Tuning, ListOrder: p.ListOrder, SkipHome: p.SkipHome, Rows: rows}
}

func (p portablePage) part() string {
	if p.Library == 0 {
		return PartHome
	}
	return PartRows
}

func (l localReference) tab(key, label string) (core.LibraryTab, bool) {
	var byLabel []core.LibraryTab
	for _, t := range l.tabs {
		if t.Kind != core.TabRecommended {
			continue
		}
		if t.Key == key {
			return t, true
		}
		if label != "" && strings.EqualFold(t.Label, label) {
			byLabel = append(byLabel, t)
		}
	}
	if len(byLabel) == 1 {
		return byLabel[0], true
	}
	return core.LibraryTab{}, false
}

// pruneRows ensures a hub never points to another row omitted during conversion.
func pruneRows(rows []core.Row) []core.Row {
	for {
		ids := map[string]bool{}
		for _, row := range rows {
			ids[row.ID] = true
		}
		n := len(rows)
		rows = slices.DeleteFunc(rows, func(row core.Row) bool {
			m := hubRow.FindStringSubmatch(row.PickedHub)
			return m != nil && !ids[m[2]]
		})
		if len(rows) == n {
			return rows
		}
	}
}

func translatePick(pick portablePick, x translator, sources map[string]core.RowSourceInfo, rowIDs map[string]string) (portablePick, error) {
	if pick.Hub == "" {
		return pick, errors.New("rangée exclue sans référence")
	}
	hub, err := translateHub(pick.Hub, x, rowIDs)
	if err != nil {
		return pick, err
	}
	pick.Hub = hub
	err = translateSource(&pick.Source, x, sources, false)
	return pick, err
}
