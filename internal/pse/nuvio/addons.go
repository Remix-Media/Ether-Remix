package nuvio

import (
	"context"
	"net/url"
	"slices"
	"strings"
)

// Ether s'installe dans Nuvio en deux addons indépendants : les fichiers
// (lecture) et les catalogues (rangées, fiches). Chacun s'active ou se coupe sans
// toucher à l'autre ni aux addons tiers. Un ancien lien complet vaut les deux et
// se sépare au premier changement.

const (
	PartFiles    = "fichiers"
	PartCatalogs = "catalogues"

	addonName      = "Ether Remix"
	filesAddonName = "Ether Remix (fichiers)"

	// primaryProfile : profil dont les autres peuvent reprendre les addons.
	primaryProfile = 1
)

var errProfileChanged error = userError{"Le profil Nuvio a changé entre-temps : recommencez"}

// AddonLink est un lien d'addon d'Ether décomposé.
type AddonLink struct {
	origin     url.URL // https://hôte/…/stremio
	Credential string
	Part       string // PartFiles, PartCatalogs ou vide (lien complet)
	Options    string // segment d'affichage, vide : direct
}

// ParseAddonLink lit …/stremio/<jeton>[/fichiers|/catalogues][/o/<options>],
// avec ou sans « /manifest.json » : Nuvio TV enregistre les adresses sans.
func ParseAddonLink(u *url.URL) (AddonLink, bool) {
	if u == nil {
		return AddonLink{}, false
	}
	path := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/manifest.json")
	seg := strings.Split(path, "/")
	at := len(seg) - 1
	for at >= 0 && seg[at] != "stremio" {
		at--
	}
	if at < 0 || at+1 >= len(seg) || seg[at+1] == "" {
		return AddonLink{}, false
	}
	link := AddonLink{origin: url.URL{Scheme: u.Scheme, Host: u.Host, Path: strings.Join(seg[:at+1], "/")}, Credential: seg[at+1]}
	rest := seg[at+2:]
	if len(rest) > 0 && (rest[0] == PartFiles || rest[0] == PartCatalogs) {
		link.Part, rest = rest[0], rest[1:]
	}
	if len(rest) == 2 && rest[0] == "o" && rest[1] != "" && link.Part != PartCatalogs {
		link.Options, rest = rest[1], nil
	}
	return link, len(rest) == 0
}

// Base donne l'adresse de l'application Stremio, sans jeton.
func (l AddonLink) Base() string { return l.origin.String() }

func (l AddonLink) url(part, options string) *url.URL {
	u := l.origin
	u.Path += "/" + l.Credential
	if part != "" {
		u.Path += "/" + part
	}
	if options != "" {
		u.Path += "/o/" + options
	}
	u.Path += "/manifest.json"
	return &u
}

// AddonState est l'état des deux addons dans le profil Nuvio, sans aucun lien.
type AddonState struct {
	Files    bool   `json:"files"`
	Catalogs bool   `json:"catalogs"`
	Options  string `json:"options"` // affichage des fichiers
	// Installed : un lien valide existe déjà, inutile d'en créer un autre.
	Installed bool `json:"installed"`
	// Shared : le profil reprend les addons du profil principal.
	Shared bool `json:"shared"`
}

// AddonChange active ou coupe un addon.
type AddonChange struct {
	Part    string
	On      bool
	URL     string  // lien du spectateur, si aucun n'est déjà installé
	Options *string // nil : affichage inchangé
	Profile int     // profil affiché lors du choix ; 0 : non vérifié
}

// profileAddons lit les addons qu'utilise vraiment le profil.
func (s *Service) profileAddons(ctx context.Context, tok string, profile int) (list []map[string]any, shared bool, err error) {
	profiles, err := s.Client.Profiles(ctx, tok)
	if err != nil {
		return nil, false, err
	}
	shared = slices.ContainsFunc(profiles, func(p Profile) bool { return p.Index == profile && p.Shared })
	if shared {
		profile = primaryProfile
	}
	list, err = s.Client.Addons(ctx, tok, profile)
	return list, shared, err
}

// ownLink lit l'entrée d'addon si elle porte un lien valide de ce spectateur.
func (s *Service) ownLink(ctx context.Context, a map[string]any, user int64, reqHost string) (AddonLink, bool) {
	raw, _ := a["url"].(string)
	u, err := url.Parse(raw)
	if err != nil {
		return AddonLink{}, false
	}
	link, ok := ParseAddonLink(u)
	if !ok {
		return AddonLink{}, false
	}
	owner, err := s.Verify(ctx, u, reqHost)
	return link, err == nil && owner == user
}

// staleEntry reconnaît une ancienne installation d'Ether de ce serveur dont le
// jeton n'ouvre plus rien.
func (s *Service) staleEntry(ctx context.Context, a map[string]any, host, reqHost string) bool {
	raw, _ := a["url"].(string)
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Host, host) || a["name"] != addonName && a["name"] != filesAddonName {
		return false
	}
	_, err = s.Verify(ctx, u, reqHost)
	return err != nil
}

func (s *Service) addonState(ctx context.Context, list []map[string]any, user int64, reqHost string) AddonState {
	var st AddonState
	for _, a := range list {
		link, ok := s.ownLink(ctx, a, user, reqHost)
		if !ok {
			continue
		}
		st.Installed = st.Installed || link.origin.Scheme == "https"
		if a["enabled"] == false {
			continue
		}
		st.Catalogs = st.Catalogs || link.Part != PartFiles
		if link.Part != PartCatalogs && !st.Files {
			st.Files, st.Options = true, link.Options
		}
	}
	return st
}

func (s *Service) chosenLink(ctx context.Context, user int64) (Link, error) {
	l, ok, err := s.Store.Get(ctx, user)
	if err == nil && (!ok || !l.Chosen) {
		err = userError{"Choisissez d'abord un profil Nuvio"}
	}
	if err == nil && s.Verify == nil {
		err = userError{"Installation indisponible"}
	}
	return l, err
}

// Addons donne l'état des deux addons dans le profil relié.
func (s *Service) Addons(ctx context.Context, user int64, reqHost string) (AddonState, error) {
	l, err := s.chosenLink(ctx, user)
	if err != nil {
		return AddonState{}, err
	}
	var st AddonState
	err = s.call(ctx, user, func(tok string) error {
		list, shared, err := s.profileAddons(ctx, tok, l.ProfileIndex)
		if err != nil {
			return err
		}
		st = s.addonState(ctx, list, user, reqHost)
		st.Shared = shared
		return nil
	})
	return st, err
}

// SetAddon active ou coupe l'addon des fichiers ou des catalogues. Couper les
// catalogues retire d'abord les collections créées par Ether, qui seraient vides.
func (s *Service) SetAddon(ctx context.Context, user int64, c AddonChange, reqHost string) (AddonState, error) {
	if c.Part != PartFiles && c.Part != PartCatalogs {
		return AddonState{}, userError{"Addon inconnu"}
	}
	defer s.edit(user)()
	l, err := s.chosenLink(ctx, user)
	if err != nil {
		return AddonState{}, err
	}
	if c.Profile != 0 && c.Profile != l.ProfileIndex {
		return AddonState{}, errProfileChanged
	}
	var given *AddonLink
	if c.URL != "" {
		link, err := s.givenLink(ctx, user, c.URL, reqHost)
		if err != nil {
			return AddonState{}, err
		}
		given = &link
	}
	var st AddonState
	err = s.call(ctx, user, func(tok string) error {
		list, shared, err := s.profileAddons(ctx, tok, l.ProfileIndex)
		if err != nil {
			return err
		}
		if shared {
			return userError{"Ce profil utilise les addons du profil principal de Nuvio : désactivez ce réglage dans Nuvio, ou reliez le profil principal"}
		}
		next, err := s.changeAddons(ctx, list, given, user, c, reqHost)
		if err != nil {
			return err
		}
		if c.Part == PartCatalogs && !c.On {
			if err := s.clearCollections(ctx, tok, l.ProfileIndex); err != nil {
				return err
			}
		}
		if err := s.Client.PushAddons(ctx, tok, l.ProfileIndex, next); err != nil {
			return err
		}
		st = s.addonState(ctx, next, user, reqHost)
		return nil
	})
	return st, err
}

// givenLink contrôle le lien envoyé par la console : https, sur un hôte d'Ether,
// avec le jeton de ce spectateur.
func (s *Service) givenLink(ctx context.Context, user int64, raw, reqHost string) (AddonLink, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return AddonLink{}, userError{"Lien Stremio https://… attendu"}
	}
	link, ok := ParseAddonLink(u)
	if owner, err := s.Verify(ctx, u, reqHost); !ok || err != nil || owner != user {
		return AddonLink{}, userError{"Ce lien n'est pas celui de ce spectateur sur ce serveur"}
	}
	return link, nil
}

// changeAddons applique le changement à la liste d'addons. Les addons tiers, ceux
// d'un autre spectateur et l'autre addon d'Ether restent tels quels et à leur
// place ; un lien complet laisse la sienne aux addons qui le remplacent.
func (s *Service) changeAddons(ctx context.Context, list []map[string]any, given *AddonLink, user int64, c AddonChange, reqHost string) ([]map[string]any, error) {
	base, own := given, false
	options, active := "", map[string]bool{} // active : addons séparés déjà actifs
	for _, a := range list {
		link, ok := s.ownLink(ctx, a, user, reqHost)
		if !ok {
			continue
		}
		own = true
		active[link.Part] = active[link.Part] || a["enabled"] != false
		if base == given && link.origin.Scheme == "https" {
			base = &link // le lien déjà installé reste celui utilisé, jamais en clair
		}
		if link.Part != PartCatalogs && options == "" {
			options = link.Options
		}
	}
	if base == nil {
		if !c.On && !own {
			return list, nil // rien d'Ether à couper
		}
		return nil, userError{"Lien Stremio du spectateur manquant"}
	}
	if !own {
		options = given.Options
	}
	if c.Options != nil {
		options = *c.Options
	}
	entry := func(part string, enabled any) map[string]any {
		if part == PartFiles {
			return map[string]any{"url": base.url(part, options).String(), "name": filesAddonName, "enabled": enabled}
		}
		return map[string]any{"url": base.url(part, "").String(), "name": addonName, "enabled": enabled}
	}
	if owner, err := s.Verify(ctx, base.url(PartFiles, options), reqHost); err != nil || owner != user {
		return nil, userError{"Affichage demandé invalide"}
	}

	out, placed := make([]map[string]any, 0, len(list)+1), map[string]bool{}
	place := func(part string, a map[string]any) {
		if placed[part] || part == c.Part && !c.On {
			return
		}
		placed[part] = true
		if part == c.Part {
			a["enabled"] = true
		}
		out = append(out, a)
	}
	for _, a := range list {
		link, own := s.ownLink(ctx, a, user, reqHost)
		switch {
		case own && link.Part == "":
			for _, part := range []string{PartCatalogs, PartFiles} {
				if !active[part] { // sinon l'addon séparé garde sa place et son état
					place(part, entry(part, a["enabled"] != false))
				}
			}
		case own && link.Part == c.Part:
			changed := entry(c.Part, true)
			a["url"], a["name"] = changed["url"], changed["name"]
			place(c.Part, a)
		case own:
			place(link.Part, a)
		case s.staleEntry(ctx, a, base.origin.Host, reqHost):
			if c.On { // l'ancienne installation cède sa place
				place(c.Part, entry(c.Part, true))
			}
		default:
			out = append(out, a)
		}
	}
	if c.On {
		place(c.Part, entry(c.Part, true))
	}
	for i, a := range out {
		a["sort_order"] = i // même ordre, sans deux addons au même rang
	}
	return out, nil
}
