package layouts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

type portableArtwork struct {
	Mode   string `json:"mode,omitempty"`
	Accent string `json:"accent,omitempty"`
	Logo   string `json:"logo,omitempty"`
}

type collectionPresentation struct {
	Description     *string                `json:"description,omitempty"`
	Artwork         *portableArtwork       `json:"artwork,omitempty"`
	Rotate          *core.CollectionRotate `json:"rotate,omitempty"`
	Limit           *int                   `json:"limit,omitempty"`
	Sort            string                 `json:"sort,omitempty"`
	SortDesc        *bool                  `json:"sortDesc,omitempty"`
	RankedTop10     *bool                  `json:"rankedTop10,omitempty"`
	NavigationGroup string                 `json:"navigationGroup,omitempty"`
	NavigationOrder *int                   `json:"navigationOrder,omitempty"`
	PreviewOnFocus  *bool                  `json:"previewOnFocus,omitempty"`
	BrowseInApps    *bool                  `json:"browseInApps,omitempty"`
}

type recipe struct {
	collectionPresentation
	SortTitle     string         `json:"sortTitle,omitempty"`
	Folder        string         `json:"folder,omitempty"`
	SortOrder     int            `json:"sortOrder,omitempty"`
	Scope         []string       `json:"contentScope,omitempty"`
	Match         string         `json:"match"`
	Rules         []portableRule `json:"rules,omitempty"`
	Exclude       []portableRule `json:"exclude,omitempty"`
	Refresh       string         `json:"refresh"`
	LocalOnly     bool           `json:"localOnly,omitempty"`
	ReleaseMode   string         `json:"releaseMode,omitempty"`
	LookaheadDays int            `json:"lookaheadDays,omitempty"`
	// List is a TMDB list feeding the collection; empty means the catalogue.
	List          string `json:"list,omitempty"`
	ListMediaType string `json:"listMediaType,omitempty"`
}

var tmdbLists = []string{"trending_day", "trending_week", "popular", "top_rated", "now_playing", "upcoming", "airing_today", "on_the_air"}

type portableRule struct {
	Field string          `json:"field"`
	Op    string          `json:"op"`
	Value json.RawMessage `json:"value"`
}

func pointer[T any](v T) *T { return &v }

var (
	accentPattern    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	refreshPattern   = regexp.MustCompile(`^(?:live|hourly|daily|weekly|[1-9][0-9]{0,2}h)$`)
	logoPattern      = regexp.MustCompile(`^/[a-zA-Z0-9_-]+\.(?:png|jpg|webp|svg)$`)
	regionPattern    = regexp.MustCompile(`^[A-Za-z]{2}$`)
	dateValuePattern = regexp.MustCompile(`^(?:[0-9]{4}(?:-[0-9]{2}(?:-[0-9]{2})?)?|-?[0-9]+(?:\.[0-9]+)?[dhwmy])$`)
)

func presentation(sp core.CollectionSpec) collectionPresentation {
	p := collectionPresentation{
		Rotate: sp.Rotate, Limit: pointer(sp.Limit), Sort: sp.Sort, SortDesc: pointer(sp.SortDesc),
		RankedTop10: pointer(sp.RankedTop10), NavigationGroup: sp.NavigationGroup,
		NavigationOrder: pointer(sp.NavigationOrder), PreviewOnFocus: pointer(sp.PreviewOnFocus),
		BrowseInApps: pointer(sp.BrowseInApps),
	}
	if safeText(sp.Description, 2000) {
		p.Description = &sp.Description
	}
	if sp.Artwork.URL == "" && sp.Artwork.Mode != "custom" {
		p.Artwork = &portableArtwork{sp.Artwork.Mode, sp.Artwork.Accent, sp.Artwork.Logo}
		if !p.Artwork.valid() {
			p.Artwork = nil
		}
	}
	return p
}

func (a portableArtwork) valid() bool {
	return slices.Contains([]string{"", "auto", "collage", "backdrop", "tmdb"}, a.Mode) &&
		(a.Accent == "" || accentPattern.MatchString(a.Accent)) &&
		(a.Logo == "" || logoPattern.MatchString(a.Logo))
}

func (p collectionPresentation) valid() bool {
	return (p.Description == nil || safeText(*p.Description, 2000)) &&
		(p.Artwork == nil || p.Artwork.valid()) &&
		(p.Rotate == nil || (p.Rotate.Size >= 0 && p.Rotate.Size <= 500 && slices.Contains([]string{"daily", "weekly"}, p.Rotate.Every))) &&
		(p.Limit == nil || (*p.Limit >= 0 && *p.Limit <= 5000)) &&
		slices.Contains([]string{"", "popularity", "rating", "released", "title", "added", "random", "personal", "source", "latestEpisode", "latestSeasonPremiere"}, p.Sort) &&
		(p.NavigationGroup == "" || slices.Contains([]string{"studios", "services", "genres"}, p.NavigationGroup) ||
			(strings.HasPrefix(p.NavigationGroup, "services-") && regionPattern.MatchString(strings.TrimPrefix(p.NavigationGroup, "services-"))))
}

func exportRecipe(sp core.CollectionSpec, library func(string) (string, bool)) *recipe {
	if len(sp.Sources) != 1 {
		return nil
	}
	list := sp.Sources[0]
	plain := reflect.DeepEqual(list, core.CollectionSource{Kind: "catalog"})
	tmdb := reflect.DeepEqual(list, core.CollectionSource{Kind: "tmdbList", List: list.List, MediaType: list.MediaType}) && slices.Contains(tmdbLists, list.List)
	if !plain && !tmdb ||
		sp.WatchOrder || sp.BuiltIn || sp.AddonSync != nil || sp.RSSHome || sp.RSSCatalog != nil || sp.RowPluginID != "" {
		return nil
	}
	r := &recipe{collectionPresentation: presentation(sp), SortTitle: cleanText(sp.SortTitle, 120), Folder: cleanText(sp.Folder, 80),
		SortOrder: sp.SortOrder, Match: sp.Match, Refresh: sp.Refresh, LocalOnly: sp.LocalOnly, ReleaseMode: sp.ReleaseMode, LookaheadDays: sp.LookaheadDays}
	if tmdb {
		r.List, r.ListMediaType = list.List, list.MediaType
	}
	for _, scope := range sp.ContentScope {
		if id, ok := core.ParseCollectionLibraryScope(scope); ok {
			ref, found := library(strconv.FormatInt(int64(id), 10))
			if !found {
				return nil
			}
			scope = "library:" + ref
		}
		r.Scope = append(r.Scope, scope)
	}
	for _, rules := range []struct {
		from []core.CollectionRule
		to   *[]portableRule
	}{{sp.Rules, &r.Rules}, {sp.Exclude, &r.Exclude}} {
		for _, x := range rules.from {
			pr := portableRule{x.Field, x.Op, x.Value}
			if !pr.valid() {
				return nil
			}
			*rules.to = append(*rules.to, pr)
		}
	}
	return r
}

func (r recipe) valid(refs []reference) bool {
	if !r.collectionPresentation.valid() || !safeText(r.SortTitle, 120) || !safeText(r.Folder, 80) ||
		len(r.Rules)+len(r.Exclude) > 50 || len(r.Scope) > 50 ||
		!slices.Contains([]string{"all", "any"}, r.Match) ||
		!refreshPattern.MatchString(r.Refresh) ||
		!slices.Contains([]string{"", "released", "upcoming", "mixed"}, r.ReleaseMode) ||
		r.LookaheadDays < 0 || r.LookaheadDays > 366 ||
		(r.List != "" && !slices.Contains(tmdbLists, r.List)) ||
		!slices.Contains([]string{"", "movie", "show"}, r.ListMediaType) {
		return false
	}
	for _, scope := range r.Scope {
		if slices.Contains([]string{"all", "movie", "show"}, scope) {
			continue
		}
		raw, ok := strings.CutPrefix(scope, "library:")
		i, err := strconv.Atoi(raw)
		if !ok || err != nil || i < 1 || i > len(refs) || refs[i-1].Kind != "library" ||
			!slices.Contains([]string{"movie", "show"}, refs[i-1].Type) {
			return false
		}
	}
	return !slices.ContainsFunc(r.Rules, func(x portableRule) bool { return !x.valid() }) &&
		!slices.ContainsFunc(r.Exclude, func(x portableRule) bool { return !x.valid() })
}

func (r recipe) spec(name, mediaType string, resolved map[int]localReference) (core.CollectionSpec, error) {
	raw, err := json.Marshal(r.collectionPresentation)
	if err != nil {
		return core.CollectionSpec{}, err
	}
	var sp core.CollectionSpec
	if err := json.Unmarshal(raw, &sp); err != nil {
		return sp, err
	}
	sp.Name, sp.MediaType = name, mediaType
	sp.SortTitle, sp.Folder, sp.SortOrder = r.SortTitle, r.Folder, r.SortOrder
	sp.Match, sp.Refresh, sp.LocalOnly = r.Match, r.Refresh, r.LocalOnly
	sp.ReleaseMode, sp.LookaheadDays = r.ReleaseMode, r.LookaheadDays
	sp.Sources = []core.CollectionSource{{Kind: "catalog"}}
	if r.List != "" {
		sp.Sources = []core.CollectionSource{{Kind: "tmdbList", List: r.List, MediaType: r.ListMediaType}}
	}
	for _, scope := range r.Scope {
		if raw, ok := strings.CutPrefix(scope, "library:"); ok {
			i, _ := strconv.Atoi(raw)
			l, ok := resolved[i]
			if !ok {
				return sp, errors.New("bibliothèque de la recette introuvable")
			}
			scope = "library:" + l.key()
		}
		sp.ContentScope = append(sp.ContentScope, scope)
	}
	for _, rules := range []struct {
		from []portableRule
		to   *[]core.CollectionRule
	}{{r.Rules, &sp.Rules}, {r.Exclude, &sp.Exclude}} {
		for _, x := range rules.from {
			*rules.to = append(*rules.to, core.CollectionRule{Field: x.Field, Op: x.Op, Value: x.Value})
		}
	}
	return sp, nil
}

func (r portableRule) valid() bool {
	if len(r.Value) == 0 || len(r.Value) > 8192 {
		return false
	}
	switch r.Field {
	case "group":
		var grouped []portableRule
		if decodeStrict(bytes.NewReader(r.Value), &grouped) != nil || r.Op != "is" || len(grouped) < 1 || len(grouped) > 50 {
			return false
		}
		for _, rule := range grouped {
			if (rule.Field != "rating" && rule.Field != "votes") || !rule.valid() {
				return false
			}
		}
		return true
	case "watched", "inProgress":
		var v any
		if json.Unmarshal(r.Value, &v) != nil {
			return false
		}
		switch x := v.(type) {
		case bool:
			return true
		case string:
			return x == "true" || x == "false"
		}
		return false
	}
	var v any
	decoder := json.NewDecoder(bytes.NewReader(r.Value))
	decoder.UseNumber()
	if decoder.Decode(&v) != nil {
		return false
	}
	values, ok := v.([]any)
	if !ok {
		values = []any{v}
	}
	if len(values) == 0 || len(values) > 50 {
		return false
	}
	for _, value := range values {
		if !r.validValue(value) {
			return false
		}
	}
	return true
}

func (r portableRule) validValue(v any) bool {
	s, isString := v.(string)
	switch r.Field {
	case "genre", "country", "language", "contentRating":
		return isString && strings.TrimSpace(s) != "" && safeText(s, 120)
	case "year", "decade", "rating", "votes", "popularity", "runtime":
		if n, ok := v.(json.Number); ok {
			s = n.String()
		} else if !isString {
			return false
		}
		_, err := strconv.ParseFloat(s, 64)
		return err == nil && !strings.ContainsAny(strings.ToLower(s), "infa")
	case "released", "addedAt", "latestEpisode", "latestSeasonPremiere":
		if n, ok := v.(json.Number); ok && r.Op == "within" {
			days, err := n.Float64()
			return err == nil && days > 0 && days <= 36500
		}
		return isString && dateValuePattern.MatchString(s)
	case "keyword", "person", "studio", "network", "collection", "watchProvider":
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x) != "" && safeText(x, 120)
		case json.Number:
			n, err := x.Int64()
			return err == nil && n > 0 && n <= 2147483647
		case map[string]any:
			for k, value := range x {
				str, strOK := value.(string)
				switch k {
				case "id":
					if n, ok := value.(json.Number); ok {
						str, strOK = n.String(), true
					}
					n, err := strconv.ParseInt(str, 10, 32)
					if !strOK || err != nil || n <= 0 {
						return false
					}
				case "name", "label", "title":
					if !strOK || !safeText(str, 120) {
						return false
					}
				case "region":
					if !strOK || !regionPattern.MatchString(str) {
						return false
					}
				case "role":
					if !strOK || !slices.Contains([]string{"cast", "director", "writer", "crew"}, str) {
						return false
					}
				default:
					return false
				}
			}
			return x["id"] != nil || x["name"] != nil || x["label"] != nil || x["title"] != nil
		}
	}
	return false
}

func referenceNumber(raw string, refs []reference, kind string) (int, error) {
	i, err := strconv.Atoi(raw)
	if err != nil || i < 1 || i > len(refs) || refs[i-1].Kind != kind || strconv.Itoa(i) != raw {
		return 0, fmt.Errorf("référence %s invalide", kind)
	}
	return i, nil
}

func validateRecipe(r *recipe, refs []reference, name, typ string, validate func(*core.CollectionSpec) error) error {
	if validate == nil {
		return nil
	}
	resolved := make(map[int]localReference)
	for _, scope := range r.Scope {
		if raw, ok := strings.CutPrefix(scope, "library:"); ok {
			i, err := referenceNumber(raw, refs, "library")
			if err != nil {
				return err
			}
			resolved[i] = localReference{id: int64(i)}
		}
	}
	sp, err := r.spec(name, typ, resolved)
	if err != nil {
		return err
	}
	return validate(&sp)
}
