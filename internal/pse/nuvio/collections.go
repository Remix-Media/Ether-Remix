package nuvio

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// Collections Nuvio : une collection par thème d'Ether (Services, Genres,
// bibliothèques Remix, dossiers du propriétaire), un dossier par tuile, dont les sources sont des
// catalogues de l'addon Ether. Les rangées correspondantes sont masquées de
// l'accueil Nuvio. Seules les collections préfixées ownedPrefix sont à Ether ;
// les autres et les réglages d'accueil inconnus sont renvoyés tels quels.

const (
	// addonID : identifiant du manifeste Stremio d'Ether.
	addonID     = "org.ether.viewer"
	ownedPrefix = "ether-remix-"
)

// Row est un catalogue publié par l'addon Ether et sa place dans Nuvio.
type Row struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Collection string `json:"collection"` // vide : rangée de l'accueil

	Tile      string         `json:"-"` // titre du dossier dans la collection
	Landscape bool           `json:"-"`
	Key       core.RatingKey `json:"-"` // collection dont il prend le visuel
	Cover     string         `json:"-"`
	chosen    bool           // place choisie, et non proposée
}

func (r Row) ref() string { return r.Type + "/" + r.ID }

// ErrStremioOff : sans l'application Stremio, l'addon ne publie rien.
var ErrStremioOff error = userError{"Activez d'abord Stremio dans les applications d'Ether"}

const maxCollectionName = 60

// Layout liste tous les catalogues du spectateur avec leur place : celle qu'il a
// choisie, sinon la proposition d'Ether.
func (s *Service) Layout(ctx context.Context, user int64) ([]Row, error) {
	rows, chosen, err := s.layout(ctx, user)
	for i := range rows {
		if name, ok := chosen[rows[i].ref()]; ok {
			rows[i].Collection, rows[i].chosen = name, true
		}
	}
	return rows, err
}

// layout lit les catalogues, avec la proposition d'Ether, et les choix retenus.
func (s *Service) layout(ctx context.Context, user int64) ([]Row, map[string]string, error) {
	_, ok, err := s.Store.Get(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, userError{"Ce spectateur n'est pas relié à Nuvio"}
	}
	if s.Rows == nil {
		return nil, nil, userError{"Collections indisponibles"}
	}
	rows, err := s.Rows(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	chosen, err := s.Store.Layout(ctx, user)
	if err != nil {
		return nil, nil, err
	}
	return rows, chosen, nil
}

// Arrange retient les places choisies puis les envoie, d'un seul tenant : ni le
// profil ni le rangement ne changent entre les deux. profile est le profil
// affiché lors du choix (0 : non vérifié).
func (s *Service) Arrange(ctx context.Context, user int64, profile int, places []Row, requestHost string) (Published, error) {
	defer s.edit(user)()
	l, err := s.chosenLink(ctx, user)
	if err != nil {
		return Published{}, err
	}
	if profile != 0 && profile != l.ProfileIndex {
		return Published{}, errProfileChanged
	}
	if err := s.SaveLayout(ctx, user, places); err != nil {
		return Published{}, err
	}
	return s.PublishCollections(ctx, user, requestHost)
}

// SaveLayout retient les places choisies. Les autres catalogues gardent leur
// choix précédent ou la proposition d'Ether.
func (s *Service) SaveLayout(ctx context.Context, user int64, places []Row) error {
	rows, layout, err := s.layout(ctx, user)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, row := range rows {
		known[row.ref()] = true
	}
	for _, p := range places {
		if !known[p.ref()] {
			continue
		}
		name := strings.Join(strings.Fields(p.Collection), " ")
		if len([]rune(name)) > maxCollectionName {
			return userError{"Nom de collection trop long (60 caractères au plus)"}
		}
		layout[p.ref()] = name
	}
	return s.Store.SaveLayout(ctx, user, layout)
}

// Published résume un envoi.
type Published struct {
	Collections int `json:"collections"`
	Folders     int `json:"folders"`
}

// PublishCollections crée ou met à jour les collections Ether du profil relié.
// L'addon Ether de ce spectateur doit déjà y être installé.
func (s *Service) PublishCollections(ctx context.Context, user int64, requestHost string) (Published, error) {
	var res Published
	l, ok, err := s.Store.Get(ctx, user)
	if err != nil {
		return res, err
	}
	if !ok || !l.Chosen {
		return res, userError{"Choisissez d'abord un profil Nuvio"}
	}
	if s.Rows == nil || s.Verify == nil {
		return res, userError{"Collections indisponibles"}
	}
	err = s.call(ctx, user, func(tok string) error {
		addon, err := s.installedAddon(ctx, tok, l.ProfileIndex, user, requestHost)
		if err != nil {
			return err
		}
		rows, err := s.Layout(ctx, user)
		if err != nil {
			return err
		}
		s.addCovers(ctx, addon, rows)
		existing, err := s.Client.Collections(ctx, tok, l.ProfileIndex)
		if err != nil {
			return err
		}
		was := ownedCatalogs(existing) // avant la fusion, qui réutilise ces objets
		// Une rangée choisie dans Ether s'affiche, même masquée auparavant dans
		// Nuvio ; une rangée seulement proposée garde le réglage de Nuvio.
		for _, r := range rows {
			if r.chosen && r.Collection == "" {
				was = append(was, catalogRef{Type: r.Type, ID: r.ID})
			}
		}
		merged, made, folders := mergeCollections(existing, rows)
		now := ownedCatalogs(made)
		if len(was) == 0 && len(now) == 0 {
			return nil // tout reste en rangées : rien à changer dans Nuvio
		}
		if err := s.pushLayout(ctx, tok, l.ProfileIndex, merged, was, now); err != nil {
			return err
		}
		res = Published{Collections: len(made), Folders: folders}
		return nil
	})
	return res, err
}

// pushLayout envoie les collections et masque (now) ou réaffiche (was) les
// rangées correspondantes.
func (s *Service) pushLayout(ctx context.Context, tok string, profile int, cols []map[string]any, was, now []catalogRef) error {
	// L'accueil d'abord : si le second envoi échoue, il est remis dans son
	// état d'origine et les anciennes collections restent en place.
	home, err := s.Client.HomeSettings(ctx, tok, profile)
	if err != nil {
		return err
	}
	before, err := json.Marshal(home) // hideRows modifie home
	if err != nil {
		return err
	}
	if err := s.Client.PushHomeSettings(ctx, tok, profile, hideRows(home, was, now)); err != nil {
		return err
	}
	if err := s.Client.PushCollections(ctx, tok, profile, cols); err != nil {
		original := map[string]any{"items": []any{}}
		if home != nil {
			original = nil
			if e := json.Unmarshal(before, &original); e != nil {
				return errors.Join(err, e)
			}
		}
		undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		return errors.Join(err, s.Client.PushHomeSettings(undo, tok, profile, original))
	}
	return nil
}

// clearCollections retire de Nuvio ce qu'Ether y a rangé et réaffiche les
// rangées ; les dossiers et sources personnels restent.
func (s *Service) clearCollections(ctx context.Context, tok string, profile int) error {
	existing, err := s.Client.Collections(ctx, tok, profile)
	if err != nil {
		return err
	}
	was := ownedCatalogs(existing)
	if len(was) == 0 {
		return nil
	}
	left, _, _ := mergeCollections(existing, nil)
	return s.pushLayout(ctx, tok, profile, left, was, nil)
}

// addCovers donne leur visuel aux catalogues rangés dans une collection.
func (s *Service) addCovers(ctx context.Context, addon *url.URL, rows []Row) {
	var keys []core.RatingKey
	for _, r := range rows {
		if r.Collection != "" && r.Key != 0 {
			keys = append(keys, r.Key)
		}
	}
	if s.Covers == nil || len(keys) == 0 {
		return
	}
	covers := s.Covers(ctx, addon, keys)
	for i := range rows {
		rows[i].Cover = covers[rows[i].Key]
	}
}

// installedAddon renvoie le lien d'Ether avec catalogues de ce spectateur
// installé dans le profil ; sinon une erreur qui dit quoi faire.
func (s *Service) installedAddon(ctx context.Context, tok string, profile int, user int64, requestHost string) (*url.URL, error) {
	list, _, err := s.profileAddons(ctx, tok, profile)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if link, ok := s.ownLink(ctx, a, user, requestHost); ok && link.Part != PartFiles && a["enabled"] != false {
			return link.url(link.Part, link.Options), nil
		}
	}
	return nil, userError{"Activez d'abord « Catalogues » : l'addon des catalogues d'Ether n'est pas actif dans ce profil Nuvio"}
}

// mergeCollections remplace les collections d'Ether, une par nom choisi, dans la
// liste existante, à
// leur place, et ajoute les nouvelles à la fin. Ether tient le titre, les
// catalogues et le visuel de ses dossiers ; les autres réglages faits dans Nuvio,
// les dossiers et les sources ajoutés par l'utilisateur sont conservés.
func mergeCollections(existing []map[string]any, rows []Row) (all, made []map[string]any, folders int) {
	byID := map[string]map[string]any{}
	tiles := map[string]map[string]any{}
	for _, r := range rows {
		if r.Collection == "" {
			continue
		}
		id := ownedPrefix + url.PathEscape(strings.ToLower(r.Collection))
		col := byID[id]
		if col == nil {
			col = map[string]any{"id": id, "title": r.Collection, "viewMode": "TABBED_GRID", "showAllTab": true, "pinToTop": false, "folders": []any{}}
			byID[id] = col
			made = append(made, col)
		}
		key := id + "/" + strings.ToLower(r.Tile)
		folder := tiles[key]
		if folder == nil {
			shape := "POSTER"
			if r.Landscape {
				shape = "LANDSCAPE"
			}
			folder = map[string]any{"id": key, "title": r.Tile, "tileShape": shape, "hideTitle": false, "sources": []any{}, "catalogSources": []any{}}
			tiles[key] = folder
			col["folders"] = append(col["folders"].([]any), folder)
			folders++
		}
		if r.Cover != "" && folder["coverImageUrl"] == nil {
			folder["coverImageUrl"] = r.Cover
		}
		source := map[string]any{"addonId": addonID, "type": r.Type, "catalogId": r.ID}
		folder["catalogSources"] = append(folder["catalogSources"].([]any), source)
		folder["sources"] = append(folder["sources"].([]any), map[string]any{"provider": "addon", "addonId": addonID, "type": r.Type, "catalogId": r.ID})
	}
	placed := map[string]bool{}
	for _, old := range existing {
		id, _ := old["id"].(string)
		if !strings.HasPrefix(id, ownedPrefix) {
			all = append(all, old)
			continue
		}
		if placed[id] {
			continue
		}
		placed[id] = true
		var personal []any
		oldFolders, _ := old["folders"].([]any)
		for _, v := range oldFolders {
			f, _ := v.(map[string]any)
			fid, _ := f["id"].(string)
			if !strings.HasPrefix(fid, ownedPrefix) {
				personal = append(personal, v)
				continue
			}
			sources, legacy := personalSources(f)
			if tile := tiles[fid]; tile != nil {
				tile["sources"] = append(tile["sources"].([]any), sources...)
				tile["catalogSources"] = append(tile["catalogSources"].([]any), legacy...)
				keepMissing(tile, f, "tileShape", "hideTitle")
			} else if len(sources) > 0 {
				f["sources"], f["catalogSources"] = sources, legacy
				personal = append(personal, v)
			}
		}
		col := byID[id]
		if col == nil { // thème disparu : seuls restent les dossiers personnels
			if len(personal) > 0 {
				old["folders"] = personal
				all = append(all, old)
			}
			continue
		}
		col["folders"] = append(col["folders"].([]any), personal...)
		keepMissing(col, old, "pinToTop", "viewMode", "showAllTab")
		all = append(all, col)
	}
	for _, col := range made {
		if !placed[col["id"].(string)] {
			all = append(all, col)
		}
	}
	if all == nil {
		all = []map[string]any{}
	}
	return all, made, folders
}

// personalSources garde les sources d'un dossier qui ne sont pas des catalogues
// d'Ether. Les applications lisent « sources » d'abord : un dossier qui n'a que
// l'ancien champ « catalogSources » y est converti.
func personalSources(folder map[string]any) (sources, legacy []any) {
	sources, legacy = []any{}, []any{}
	current, _ := folder["sources"].([]any)
	for _, v := range current {
		if src, _ := v.(map[string]any); src["addonId"] != addonID {
			sources = append(sources, v)
		}
	}
	old, _ := folder["catalogSources"].([]any)
	for _, v := range old {
		src, _ := v.(map[string]any)
		if src == nil || src["addonId"] == addonID {
			continue
		}
		legacy = append(legacy, v)
		if len(current) == 0 {
			converted := maps.Clone(src)
			converted["provider"] = "addon"
			sources = append(sources, converted)
		}
	}
	return sources, legacy
}

// keepMissing reprend de old les champs absents de cur, et ceux de prefer.
func keepMissing(cur, old map[string]any, prefer ...string) {
	for k, v := range old {
		if _, ok := cur[k]; !ok || slices.Contains(prefer, k) {
			cur[k] = v
		}
	}
}

type catalogRef struct{ Type, ID string }

// ownedCatalogs liste les catalogues rangés dans les dossiers d'Ether.
func ownedCatalogs(cols []map[string]any) []catalogRef {
	var out []catalogRef
	for _, col := range cols {
		if id, _ := col["id"].(string); !strings.HasPrefix(id, ownedPrefix) {
			continue
		}
		folders, _ := col["folders"].([]any)
		for _, f := range folders {
			folder, _ := f.(map[string]any)
			if id, _ := folder["id"].(string); !strings.HasPrefix(id, ownedPrefix) {
				continue
			}
			sources, _ := folder["catalogSources"].([]any)
			if len(sources) == 0 {
				sources, _ = folder["sources"].([]any)
			}
			for _, v := range sources {
				src, _ := v.(map[string]any)
				ref := catalogRef{}
				ref.Type, _ = src["type"].(string)
				ref.ID, _ = src["catalogId"].(string)
				if src["addonId"] == addonID && ref.ID != "" && !slices.Contains(out, ref) {
					out = append(out, ref)
				}
			}
		}
	}
	return out
}

// hideRows désactive les rangées des catalogues rangés (now) et réactive celles
// de was qui ne le sont plus. Tous les autres réglages sont conservés.
func hideRows(settings map[string]any, was, now []catalogRef) map[string]any {
	if settings == nil {
		settings = map[string]any{}
	}
	items, _ := settings["items"].([]any)
	seen := map[catalogRef]bool{}
	order := -1.0
	for _, v := range items {
		item, _ := v.(map[string]any)
		if item == nil {
			continue
		}
		if n, ok := item["order"].(float64); ok && n > order {
			order = n
		}
		ref := catalogRef{}
		ref.Type, _ = item["type"].(string)
		ref.ID, _ = item["catalog_id"].(string)
		if item["addon_id"] != addonID || item["is_collection"] == true {
			continue
		}
		if slices.Contains(now, ref) {
			item["enabled"] = false
			seen[ref] = true
		} else if slices.Contains(was, ref) {
			item["enabled"] = true
		}
	}
	for _, ref := range now {
		if seen[ref] {
			continue
		}
		order++
		items = append(items, map[string]any{"addon_id": addonID, "type": ref.Type, "catalog_id": ref.ID, "enabled": false, "order": order, "custom_title": "", "is_collection": false, "collection_id": ""})
	}
	if items == nil {
		items = []any{}
	}
	settings["items"] = items
	return settings
}

// homePlatform : espace de réglages d'accueil commun aux applications Nuvio.
const homePlatform = "home_catalog_shared"

var errNuvioShape = errors.New("nuvio: réponse inattendue")

// Collections lit les collections d'un profil. Une réponse illisible est une
// erreur : l'envoi remplace toute la liste.
func (c *Client) Collections(ctx context.Context, token string, profile int) ([]map[string]any, error) {
	var rows []struct {
		JSON any `json:"collections_json"`
	}
	if err := c.rpc(ctx, token, "sync_pull_collections", map[string]any{"p_profile_id": profile}, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0].JSON == nil {
		return nil, nil
	}
	list, ok := rows[0].JSON.([]any)
	if !ok {
		return nil, errNuvioShape
	}
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, errNuvioShape
		}
		out = append(out, m)
	}
	return out, nil
}

// PushCollections remplace les collections d'un profil.
func (c *Client) PushCollections(ctx context.Context, token string, profile int, cols []map[string]any) error {
	return c.rpc(ctx, token, "sync_push_collections", map[string]any{"p_profile_id": profile, "p_collections_json": cols}, nil)
}

// HomeSettings lit les réglages d'accueil d'un profil (nil : aucun).
func (c *Client) HomeSettings(ctx context.Context, token string, profile int) (map[string]any, error) {
	var rows []struct {
		JSON map[string]any `json:"settings_json"`
	}
	if err := c.rpc(ctx, token, "sync_pull_home_catalog_settings", map[string]any{"p_profile_id": profile, "p_platform": homePlatform}, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0].JSON, nil
}

// PushHomeSettings remplace les réglages d'accueil d'un profil.
func (c *Client) PushHomeSettings(ctx context.Context, token string, profile int, settings map[string]any) error {
	return c.rpc(ctx, token, "sync_push_home_catalog_settings", map[string]any{"p_profile_id": profile, "p_platform": homePlatform, "p_settings_json": settings}, nil)
}
