package music

import (
	"strings"

	"github.com/braedonsaunders/ether/internal/pse/peerclient"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// Settings regroupe la configuration PSE_MUSIC_*.
type Settings struct {
	// EclipseURLs : PSE_MUSIC_ECLIPSE_URL, un ou plusieurs liens manifest
	// d'addons Eclipse (séparés par des espaces). Catalogue Deezer, sans
	// compte : le mode de Remux, prioritaire.
	EclipseURLs   string
	CommunityURLs [6]string // Personal manifests; blank disables the provider.
	HiFiURL       string    // PSE_MUSIC_HIFI_URL : HiFi API, en option
	Quality       string    // PSE_MUSIC_QUALITY : qualité HiFi API
	CoverBase     string    // PSE_MUSIC_COVERS_URL : pochettes HiFi API
	// Debrid : PSE_MUSIC_ALLDEBRID, lecture depuis le compte AllDebrid
	// d'Ether (albums déjà en cache, trouvés sur ses indexeurs torrent).
	Debrid     bool
	RealDebrid bool
	DMMURL     string
	DMM        bool // Catalogue DMM, compte Real-Debrid existant.
	TorBox     bool
	// Torrent : client BitTorrent de Remix (PSE_TORRENT et PSE_TORRENT_MUSIC).
	Peers   bool
	Torrent bool
	Audius  string // off, first or last; public MP3 fallback
	// OpenDeezer : lecture directe avec la session Deezer (ARL) du
	// compte de l'administrateur. Désactivé par défaut ; OpenDeezerOrder :
	// "last" (secours après les autres sources, défaut) ou "first".
	OpenDeezer         bool
	OpenDeezerARL      string
	OpenDeezerOrder    string
	OpenDeezerLossless bool // Demande le FLAC pour les comptes Deezer compatibles.
}

// TorrentSource est la source « client torrent » de Remix.
const TorrentSource = "torrent"

// LossyOnly indique que tous les fournisseurs distants actifs servent du MP3.
func (s Settings) LossyOnly() bool {
	if s.openDeezerEnabled() && s.OpenDeezerLossless {
		return false
	}
	if !s.audiusEnabled() && !s.openDeezerEnabled() {
		return false
	}
	s.Audius = "off"
	s.OpenDeezer = false
	return !s.Enabled()
}

// Enabled indique si l'API Subsonic doit être montée.
func (s Settings) Enabled() bool {
	return (s.EclipseURLs != "" || s.hasCommunity()) || s.HiFiURL != "" || (s.Debrid || s.RealDebrid || s.TorBox || s.DMM || s.Torrent || s.Peers) || s.audiusEnabled() || s.openDeezerEnabled()
}

// Mode renvoie le mode configuré, avant vérification des comptes : "eclipse", "alldebrid",
// "eclipse+alldebrid", "debrid", "audius" (éventuellement combiné), "hifi" ou "".
func (s Settings) Mode() string {
	switch {
	case s.RealDebrid || s.TorBox || s.DMM || s.Torrent || s.Peers:
		return "debrid"
	case s.audiusEnabled():
		return "audius"
	case s.openDeezerEnabled() && s.EclipseURLs == "" && !s.hasCommunity() && !s.Debrid:
		return "opendeezer"
	case (s.EclipseURLs != "" || s.hasCommunity()) && s.Debrid:
		return "eclipse+alldebrid"
	case s.EclipseURLs != "" || s.hasCommunity():
		return "eclipse"
	case s.Debrid:
		return "alldebrid"
	case s.HiFiURL != "":
		return "hifi"
	}
	return ""
}

// LoadSettings lit l'environnement.
func LoadSettings() Settings {
	// Match the resolvers allowed at playback. A policy change must also
	// invalidate the settings snapshot used by reloadMusic.
	downloads := !pseenv.StreamFirst()
	s := Settings{
		Peers:              downloads && (peerclient.Load("amule").Enabled || peerclient.Load("slskd").Enabled),
		EclipseURLs:        strings.Join(ParseEclipseURLs(pseenv.Get("PSE_MUSIC_ECLIPSE_URL")), " "),
		HiFiURL:            strings.TrimSpace(pseenv.Get("PSE_MUSIC_HIFI_URL")),
		Quality:            strings.ToUpper(strings.TrimSpace(pseenv.Get("PSE_MUSIC_QUALITY"))),
		CoverBase:          strings.TrimSpace(pseenv.Get("PSE_MUSIC_COVERS_URL")),
		Audius:             strings.ToLower(strings.TrimSpace(pseenv.Get("PSE_MUSIC_AUDIUS"))),
		Debrid:             on(pseenv.Get("PSE_MUSIC_ALLDEBRID")),
		OpenDeezer:         on(pseenv.Get("PSE_MUSIC_OPENDEEZER")),
		OpenDeezerARL:      strings.TrimSpace(pseenv.Get("PSE_MUSIC_OPENDEEZER_ARL")),
		OpenDeezerOrder:    strings.ToLower(strings.TrimSpace(pseenv.Get("PSE_MUSIC_OPENDEEZER_ORDER"))),
		OpenDeezerLossless: on(pseenv.Get("PSE_MUSIC_OPENDEEZER_FLAC")),
		RealDebrid:         on(pseenv.Get("PSE_MUSIC_REALDEBRID")),
		DMMURL:             pseenv.Get("PSE_MUSIC_DMM_URL"),
		DMM:                on(pseenv.Get("PSE_MUSIC_DMM")),
		TorBox:             on(pseenv.Get("PSE_MUSIC_TORBOX")),
		Torrent: downloads && on(pseenv.Get("PSE_TORRENT")) && strings.TrimSpace(pseenv.Get("PSE_TORRENT_URL")) != "" &&
			!off(pseenv.Get("PSE_TORRENT_MUSIC")),
	}
	for i, a := range CommunityAddons() {
		if urls := ParseEclipseURLs(pseenv.Get(a.Key)); len(urls) == 1 {
			s.CommunityURLs[i] = urls[0]
		}
	}
	if s.OpenDeezerOrder != "first" {
		s.OpenDeezerOrder = "last"
	}
	switch s.Quality {
	case "HI_RES_LOSSLESS", "LOSSLESS", "HIGH", "LOW":
	default:
		s.Quality = "LOSSLESS"
	}
	if !strings.HasPrefix(s.HiFiURL, "http://") && !strings.HasPrefix(s.HiFiURL, "https://") {
		s.HiFiURL = ""
	}
	return s
}

// HiFi uses a different catalogue. Select it only when the full playback
// chain is empty, before applying any single-source diagnostic filter.
func (s Settings) useHiFi(active []namedResolver) bool {
	return s.HiFiURL != "" && len(active) == 0
}

// NewSource utilise les mêmes sources actives que le diagnostic.
func (s Settings) NewSource(debrid DebridSources) Source {
	active, _ := chain(s, debrid, nil)
	if s.useHiFi(active) {
		return NewHiFiSource(NewClient(s.HiFiURL, nil), s.CoverBase)
	}
	if len(active) == 0 {
		return nil
	}
	rs := make(Resolvers, len(active))
	for i, n := range active {
		rs[i] = n.r
	}
	return NewDeezerSource(rs, nil)
}

func on(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "1", "true", "yes", "oui":
		return true
	}
	return false
}

func off(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "off", "0", "false", "no", "non":
		return true
	}
	return false
}

// openDeezerEnabled : option activée ET session renseignée.
func (s Settings) openDeezerEnabled() bool { return s.OpenDeezer && s.OpenDeezerARL != "" }

func (s Settings) audiusEnabled() bool { return s.Audius == "first" || s.Audius == "last" }

// DebridSources follows the configured account priorities.
type DebridSources []DebridSource
type DebridSource struct {
	Kind, Name string
	Resolver   Resolver
	// NoAccount garde le service sans compte visible dans le diagnostic.
	NoAccount bool
}

func (s Settings) DebridEnabled(kind string) bool {
	switch kind {
	case DMMSource:
		return s.DMM
	case "alldebrid":
		return s.Debrid
	case "realdebrid":
		return s.RealDebrid
	case "torbox":
		return s.TorBox
	case "amule", "slskd":
		return s.Peers
	case TorrentSource:
		return s.Torrent
	}
	return false
}
