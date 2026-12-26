import { CATEGORIES, CONTENT_TYPES, MUSIC_GROUPS, REMIX_NAV, REMIX_VIEWS } from "./navigation";

const aliases: Record<string, string> = {
  suivi: "notifications scrob nuvio last.fm lastfm scrobbling",
  sources: "mes sources my sources",
  stremio: "addons manifest StremioFR SeerrCatalog SFR Seedstrem dernier recours last resort",
  indexeurs: "Prowlarr Jackett NZBHydra2 AIOSources Torznab Newznab proxy",
  debrid: "débrideurs AllDebrid Real-Debrid Premiumize Libnup MediaFlow",
  torrent: "qBittorrent Transmission Hydranos",
  xdcc: "Grabscher IRC",
  iptv: "M3U XMLTV",
  usenet: "NNTP",
  ftp: "FTPS",
  amule: "ed2k eMule",
  local: "médias locaux local media health santé dossiers folders",
  books: "EPUB EbookRequest Piper TTS ReadMeABook Shelfmark conversion",
  reglages:
    "mon catalogue my catalog passive passif recherche automatique background search langues",
  releases: "indexées indexed torrents NZB",
  pre: "PreDB annonces releases",
  priorites: "ma lecture my playback profils profiles ordre des sources source order",
  qualite: "audio français french VF MULTi langues languages lisible playable filtres filters",
  soustitres: "SubMaker SubSense traduction translation",
  continuer: "reprise resume",
  cartes: "découverte discovery modèles layouts",
  affiches: "badges posters",
  recherches: "indexeurs indexers activité activity",
  catalogue: "historique history",
  animes: "métadonnées metadata",
  musique: "Subsonic playlists classements charts découverte discovery",
  "livres-audio": "chemins paths métadonnées metadata",
  bibliotheques: "tri sort Jellyfin latest thèmes themes",
  other: "Deezer Audius OpenDeezer HiFi",
};

const normalize = (text: string) =>
  text
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[^a-z0-9]+/g, " ")
    .trim();

export function remixSearch(query: string, fr: boolean, routes: ReadonlySet<string>) {
  const words = normalize(query).split(" ").filter(Boolean);
  if (!words.length || !routes.has("/remix")) return [];
  const hits: {
    id: string;
    type: "page";
    title: string;
    subtitle: string;
    href: string;
    rank: number;
  }[] = [];
  function add(
    href: string,
    french: string,
    english: string,
    keywords = "",
    parentFr = "",
    parentEn = "",
  ) {
    const title = fr ? french : english;
    const subtitle = fr ? parentFr : parentEn;
    const labels = normalize(french + " " + english);
    const text = normalize("Remix " + labels + " " + parentFr + " " + parentEn + " " + keywords);
    if (!words.every((word) => text.includes(word))) return;
    const rank = words.reduce((n, w) => n + Number(labels.includes(w)), 0);
    hits.push({ id: "remix:" + href, type: "page", title, subtitle, href, rank });
  }
  if (routes.has("/services")) {
    add(
      "/services/plexservers",
      "Réparer l’historique Plex",
      "Repair Plex history",
      "réparation restauration sauvegardes import synchronisation compte plex.tv restore backups sync account",
      "Plex > Modifier le spectateur associé",
      "Plex > Change the mapped viewer",
    );
  }
  if (routes.has("/activity"))
    add(
      "/activity/listening",
      "Écoute et conversion audio",
      "Listening and audio conversion",
      "EPUB EbookRequest Piper TTS historique history",
      "Activité",
      "Activity",
    );
  if (routes.has("/apps"))
    add(
      "/apps/overview",
      "Accès musical",
      "Music access",
      "Subsonic Plexamp",
      "Applications",
      "Apps",
    );
  if (routes.has("/libraries"))
    add(
      "/libraries",
      "Jukebox et options Remix",
      "Jukebox and Remix options",
      "Alkodiques",
      "Bibliothèques",
      "Libraries",
    );
  add(
    "/remix/accueil",
    "Assistant de configuration (bêta)",
    "Setup wizard (beta)",
    "Accueil Start",
  );
  add("/remix/assistant", "Assistant classique", "Classic wizard");
  for (const tab of REMIX_NAV) {
    if (tab.tab === "expert" || tab.tab === "accueil") continue;
    add("/remix/" + tab.tab, tab.fr, tab.en, aliases[tab.tab]);
    if (tab.tab in REMIX_VIEWS) {
      for (const v of REMIX_VIEWS[tab.tab as keyof typeof REMIX_VIEWS])
        add("/remix/" + tab.tab + "?view=" + v.key, v.fr, v.en, aliases[v.key], tab.fr, tab.en);
    }
  }
  for (const [key, french, english] of CATEGORIES)
    add(
      "/remix/sources?source=" + key,
      french,
      english,
      key === "musique" ? "" : aliases[key],
      "Sources",
      "Sources",
    );
  for (const [key, french, english] of MUSIC_GROUPS)
    add(
      "/remix/sources?source=musique&musicGroup=" + key,
      french,
      english,
      aliases[key],
      "Streaming musical",
      "Music streaming",
    );
  for (const v of CONTENT_TYPES)
    add("/remix/contenus?content=" + v.key, v.fr, v.en, aliases[v.key], "Contenus", "Content");
  return hits.sort((a, b) => b.rank - a.rank).slice(0, 8);
}
