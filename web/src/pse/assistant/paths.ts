import { group, guides, type Tool } from "./guides";
import {
  L,
  answersFor,
  inPath,
  scopedPlan,
  addons,
  clients,
  countClients,
  debrid,
  musicAccounts,
  receivers,
  servers,
  torrents,
  unique,
  type PathId,
  type Medium,
  type Plan,
  type Usage,
} from "./model";
export const titles = {
  stream: ["Vidéos en streaming", "Streaming video"],
  download: ["Vidéos à conserver", "Video downloads"],
  local: ["Fichiers existants", "Existing files"],
  music: ["Musique en ligne", "Music streaming"],
  tracks: ["Musique à conserver", "Music downloads"],
  books: ["Livres en streaming", "Audiobook streaming"],
  acquire: ["Livres à obtenir", "Audiobook requests"],
  tv: ["Télévision", "Television"],
  requests: ["Demandes", "Requests"],
} as const;
export type { PathId } from "./model";

export interface Path {
  id: PathId;
  media: Medium[];
  allowed: Tool[];
  selected: Tool[];
  required: Tool[];
  advice: string;
  next: Tool[];
  missing: boolean;
  test: string;
}
const video: Medium[] = ["movie", "show", "anime"];
// Music search uses Torznab (category 3000), not a built-in site or a
// native Zilean client. Zilean instances with a Torznab URL can use "torz".
const musicIndexes = torrents.filter((k) => k !== "sites" && k !== "zilean");
const usenet: Tool[] = ["pro", "newz", "hydra", "sites"];
const indexes = group("indexeurs");
const audioRequests: Tool[] = ["drop", "orbit", "audioKey"];
const search: Tool[] = ["torz", "pro", "jack"];
export const isRequest = (k: Tool) =>
  guides[k].group === "requests" || k === "seerr" || k === "scsearch";
export const videoPlayers: Tool[] = [
  "web",
  "px",
  "jf",
  "em",
  "silo",
  "stm_0",
  "stm_1",
  "infuse",
  "swift",
  "findroid",
  "streamy",
  "pm",
  "dav_0",
  "dav_1",
];
export const musicPlayers: Tool[] = ["son", "plexamp", "px", "jf", "em", "dav_0"];
export const bookPlayers: Tool[] = ["read", "jf", "px", "em"];
export const tvPlayers: Tool[] = ["live", "web", "jf", "em", "px", "silo"];
export interface Readers {
  label: string;
  ids: Tool[];
  help: string;
  media: Medium[];
}
export function build(raw: Plan, legacyActive = false) {
  const s = scopedPlan(raw);
  const a = s.answers,
    paths: Path[] = [],
    readers: Readers[] = [];
  const has = (m: Medium) => s.media.includes(m);
  const uses = (m: Medium, u: Usage) => !!(has(m) && s.uses[m]?.includes(u));
  const play = video.filter((m) => uses(m, "stream")),
    save = video.filter((m) => uses(m, "download")),
    local = s.media.filter((m) => m !== "tv" && uses(m, "local"));
  const v = video.some(has),
    m = has("music"),
    b = has("book"),
    tv = has("tv");
  const series = has("show") || has("anime");
  const vr = play.length > 0,
    vd = save.length > 0,
    mr = uses("music", "stream"),
    md = uses("music", "download"),
    bd = uses("book", "download"),
    bs = uses("book", "stream");
  const selected = (k: Tool) => s.selected.includes(k);
  const any = (ids: Tool[]) => ids.some(selected);
  function path(id: PathId, media: Medium[], allowed: Tool[], test: string) {
    const a = answersFor(s, id);
    const selected = (k: Tool) => allowed.includes(k) && inPath(s, k, id);
    const any = (ids: Tool[]) => ids.some(selected);
    const bt = torrents.filter((k) => a[k] !== "usenet"),
      nz = usenet.filter((k) => a[k] !== "torrent");
    const mixed = unique([...torrents, ...usenet]).filter(
      (k) => bt.includes(k) && nz.includes(k) && selected(k) && !a[k],
    );
    const r: Path = {
      id,
      media,
      allowed: unique(allowed),
      selected: unique(allowed).filter(selected),
      required: [],
      advice: "",
      next: [],
      missing: false,
      test,
    };
    paths.push(r);
    return {
      r,
      selected,
      any,
      a,
      bt,
      nz,
      mixed,
      need: (advice: string, ...tools: Tool[]) => {
        r.missing = true;
        r.advice = advice;
        r.next = tools.filter((k) => !selected(k) && r.allowed.includes(k));
      },
    };
  }
  const videoArr: Tool[] = [
    ...(save.includes("movie") || save.includes("anime") ? ["arr_0" as const] : []),
    ...(save.includes("show") || save.includes("anime") ? ["arr_1" as const] : []),
    "arrrequest",
  ];
  if (vr) {
    const { r, need, selected, any, a, bt, nz, mixed } = path(
      "stream",
      play,
      [
        ...debrid,
        ...addons,
        "torrentio",
        "stfr",
        "alk",
        "sf",
        "seed",
        "ftp",
        "xd",
        ...indexes,
        "nn",
        "tv_2",
        "importDecypharr",
        "importSABnzbd",
        "importNZBGet",
        ...group("access").filter((k) => k.startsWith("proxy_")),
      ],
      L(
        "Essayez un titre disponible. Vérifiez la langue, les sous-titres, l’avance rapide et la reprise.",
        "Try an available title. Check language, subtitles, seeking and resume.",
      ),
    );
    r.required.push("tmdb");
    if (any([...addons, "torrentio", "seed"])) r.required.push("prio");
    const direct = addons.some((k) => selected(k) && a[k] === "direct");
    const torrent =
      any([...bt, "sf", "torrentio"]) || addons.some((k) => selected(k) && a[k] === "torrent");
    const unknown = addons.some((k) => selected(k) && (!a[k] || a[k] === "unknown"));
    const provider = any(debrid),
      nntp = selected("nn"),
      lib = selected("lib");
    if (selected("alk") && !selected("db-ad"))
      need(
        L(
          "Les Alkodiques nécessitent AllDebrid et la clé de lecture Alkodiques de StreamFusion Reborn. Si vous n’avez pas ces accès, retirez les Alkodiques.",
          "Alkodiques requires AllDebrid and the dedicated StreamFusion Reborn read key. Remove this choice if you lack access.",
        ),
        "db-ad",
      );
    else if (mixed.length)
      need(
        L(
          "Précisez le protocole de chaque indexeur ci-dessous. Un torrent et un fichier NZB ne se lisent pas avec les mêmes outils.",
          "Select the indexer protocols below. Torrents and NZBs need different playback tools.",
        ),
      );
    else if (nntp && !any(nz))
      need(
        L(
          "Votre fournisseur Usenet donne accès aux fichiers. Ajoutez un moteur de recherche NZB pour les trouver.",
          "Your Usenet account provides files. Add an NZB search source to find them.",
        ),
        "newz",
        "hydra",
        "pro",
      );
    else if (any(nz) && !nntp && !lib)
      need(
        L(
          "Pour lire les NZB, ajoutez votre fournisseur Usenet ou un compte Libnup compatible.",
          "Add a Usenet provider or compatible Libnup account to read NZBs.",
        ),
        "nn",
        "lib",
      );
    else if (unknown)
      need(
        L(
          "Que renvoie votre addon ? Vérifiez son rôle dans Sources. Un catalogue d’affiches ne fournit pas de vidéo.",
          "What does your add-on return? Check its role in Sources. A poster catalogue cannot play a video.",
        ),
      );
    else if (torrent && !provider)
      need(
        L(
          "La recherche trouve des torrents. Sélectionnez votre débrideur pour les lire sans téléchargement local. Vous pouvez aussi retirer cette recherche et choisir un flux direct.",
          "Choose your debrid account to play torrents without downloading locally. You can also remove the torrent source and choose a direct stream.",
        ),
        ...musicAccounts,
      );
    else if (selected("alk"))
      r.advice = L(
        "Importez les références déjà vérifiées depuis StreamFusion Reborn avec la clé Alkodiques. Aucun indexeur supplémentaire n’est requis. AllDebrid intervient pour ouvrir le fichier à la lecture.",
        "Import verified references from StreamFusion Reborn with the dedicated Alkodiques key. No extra indexer is required. AllDebrid unlocks the file for playback.",
      );
    else if (selected("tv_2"))
      r.advice = L(
        "Avec Xtream, activez l’import des films et séries à la demande. Vérifiez le catalogue et les flux autorisés par votre abonnement.",
        "With Xtream, enable on-demand movies and shows. Check the imported catalogue and the streams covered by your plan.",
      );
    else if (selected("seed"))
      r.advice = L(
        "Seedstrem conserve les fichiers sur son propre serveur. Aucun autre débrideur requis.",
        "Seedstrem keeps files on its own host. No extra debrid service is required.",
      );
    else if (direct)
      r.advice = L(
        "Votre addon fournit un lien direct. Vérifiez la lecture d’un flux HTTP autorisé. Aucun débrideur supplémentaire requis.",
        "Your add-on provides a direct link. Try an authorised HTTP stream. No extra debrid service is required.",
      );
    else if (selected("ftp") || selected("xd"))
      r.advice = [
        selected("ftp") ? L("Sur FTP, choisissez le mode stream.", "Use stream mode for FTP.") : "",
        selected("xd")
          ? L(
              "XDCC utilise un tampon local et nécessite le montage du dossier temporaire.",
              "XDCC uses local buffering and needs the temporary folder mounted.",
            )
          : "",
      ]
        .filter(Boolean)
        .join(" ");
    else if (any(nz))
      r.advice = L(
        "Testez un NZB récent. Vérifiez le cache de lecture ou la conservation distante chez Libnup.",
        "Test a recent NZB and check the cache or remote retention on Libnup.",
      );
    else if (torrent && provider)
      r.advice = L(
        "Vous avez la recherche et la lecture. Essayez un fichier déjà disponible sur votre compte. Vérifiez les priorités si aucune version ne démarre.",
        "Search and playback are covered. Try a cached file and review priorities if no version plays.",
      );
    else if (lib && a.lib === "ddl")
      r.advice = L(
        "Vérifiez votre espace distant puis un lien autorisé dans le panneau propriétaire.",
        "Check remote storage and an authorised link in the owner panel.",
      );
    else if (selected("stfr") || addons.some((k) => selected(k) && a[k] === "catalog"))
      need(
        L(
          "Un annuaire ou un catalogue ne fournit pas de vidéo. Ajoutez un addon qui renvoie un flux ou une source de torrents avec un débrideur.",
          "A directory or poster catalogue cannot play a video. Add an add-on with direct streams or a torrent search source and a debrid provider.",
        ),
        "st-public",
        "st-self",
        "torrentio",
      );
    else if (provider)
      need(
        L(
          "Votre débrideur peut lire les fichiers. Il manque une source pour les trouver. Torrentio est un exemple public qui reçoit vos recherches. Gardez la clé dans Remix. Le lecteur Stremio est facultatif.",
          "Your account can play files. Add a search source. Torrentio is a public example that receives your queries. Keep your key in Remix. The Stremio player is optional.",
        ),
        "torrentio",
        "pro",
        "torz",
      );
    else
      need(
        L(
          "Cochez les comptes ou les liens que vous possédez. Sans abonnement, essayez un addon avec flux direct autorisé ou revenez à vos dossiers à l’étape 2.",
          "Select accounts and links you already have. With no subscription, try an authorised direct stream or choose existing files in step 2.",
        ),
        "db-tb",
        "db-ad",
        "db-rd",
        "st-public",
        "st-self",
        "nn",
      );
  }
  for (const audio of [false, true]) {
    if (audio ? !md : !vd) continue;
    const { r, need, selected, any, a, bt, nz, mixed } = path(
      audio ? "tracks" : "download",
      audio ? ["music"] : save,
      [
        ...clients,
        ...receivers,
        ...(audio ? musicIndexes : torrents),
        "cross",
        ...(audio ? [] : (["xd", "ftp", "seed", "lib", ...usenet, ...videoArr] as Tool[])),
      ],
      L(
        "Vérifiez un fichier terminé, son emplacement, la lecture et les limites de partage.",
        "Check a completed file, its location, playback and seeding limits.",
      ),
    );
    r.required.push("limits");
    if (!audio) r.required.push("tmdb");
    if (countClients(s) > 3)
      need(
        L(
          "Conservez au maximum trois clients BitTorrent, toutes instances confondues.",
          "Keep at most three BitTorrent clients across all instances.",
        ),
      );
    else if (selected("cross") && !any(clients))
      need(
        L(
          "cross-seed a besoin du client BitTorrent qui gère ces fichiers.",
          "Select the BitTorrent client that manages these files for cross-seed.",
        ),
        ...clients,
      );
    else if (audio && (mixed.length || any(nz)))
      need(
        L(
          "Pour télécharger des albums par client torrent, choisissez BitTorrent pour chaque indexeur musical. Vérifiez ses catégories et ses limites avant un essai.",
          "For album downloads through a torrent client, select BitTorrent for every music indexer. Check categories and limits before testing.",
        ),
      );
    else if (mixed.length)
      need(
        L(
          "Précisez le protocole de vos indexeurs pour choisir le bon client.",
          "Specify your indexer protocols to choose the right client.",
        ),
      );
    else if (any(clients) && !any(bt))
      need(
        L(
          "Votre client reçoit les fichiers. Ajoutez une recherche BitTorrent ou un lien Torznab pour les trouver.",
          "Your client receives the files. Add a BitTorrent search or Torznab link to find them.",
        ),
        ...search,
      );
    else if (!audio && any(nz) && !selected("lib"))
      need(
        L(
          "Le moteur NNTP intégré utilise un cache. Pour conserver des NZB à distance, choisissez Libnup. Pour la lecture seule, revenez au streaming.",
          "Built-in NNTP uses a cache. Select Libnup for remote NZB retention or switch to streaming.",
        ),
        "lib",
      );
    else if (any(bt) && !any(clients) && !selected("lib"))
      need(
        L(
          "Ajoutez le client qui recevra les torrents ou retirez ces indexeurs. Les clients aMule et Soulseek ne prennent pas en charge les torrents.",
          "Choose a client for torrents or remove the torrent indexers. aMule and Soulseek cannot handle torrents.",
        ),
        ...clients,
        "lib",
      );
    else if (!audio && selected("lib") && !any([...bt, ...nz]) && a.lib !== "ddl")
      need(
        L(
          "Ajoutez un indexeur ou choisissez un lien direct pour le stockage Libnup.",
          "Add an indexer or select a direct link for Libnup storage.",
        ),
        "newz",
        "hydra",
        ...search,
      );
    else if (
      !r.selected.some((k) => [...clients, ...receivers, "xd", "ftp", "seed", "lib"].includes(k))
    )
      need(
        L(
          "Où garder vos fichiers ? Choisissez le client qui écrit sur disque. Un indexeur seul ne stocke rien.",
          "Where should files be kept? Select the client writing them to disk. Indexers alone do not store files.",
        ),
        ...clients,
        "sl",
        "lib",
      );
    else
      r.advice = [
        any([...clients, ...receivers, "xd"])
          ? L(
              "Partagez le dossier des fichiers terminés avec Remix et vérifiez les droits de lecture.",
              "Expose the completed folder to Remix and check read permissions.",
            )
          : "",
        selected("ftp")
          ? L("En FTP, choisissez both pour garder une copie.", "Use FTP both mode to keep a copy.")
          : "",
        any(["seed", "lib"])
          ? L(
              "Vérifiez la conservation et l’espace disponible sur le serveur distant.",
              "Check retention and available space on the remote server.",
            )
          : "",
      ]
        .filter(Boolean)
        .join(" ");
  }
  const mounted = local.filter(
    (k) => k !== "music" || !inPath(s, "ib", "local") || a.musicFolders === "yes",
  );
  if (local.length) {
    const { r, need } = path(
      "local",
      local,
      [
        ...(a.access === "owner"
          ? [...servers, ...(selected("plex") ? ["historyplex" as const] : [])]
          : []),
        ...(local.includes("music") ? ["ib" as const] : []),
        ...(local.includes("book") ? ["audn" as const] : []),
      ],
      L(
        "Lisez un fichier sans le déplacer, puis contrôlez les droits depuis un autre profil.",
        "Play an existing file without moving it and check permissions from another profile.",
      ),
    );
    if (!mounted.length)
      r.advice = L(
        "Associez votre compte iBroadcast. Aucun montage nécessaire pour cette collection distante.",
        "Link your iBroadcast account. This remote library needs no mount.",
      );
    else if (a.access === "guest" && a.files !== "yes")
      need(
        L(
          "Une invitation ne donne pas les fichiers à Remix. Continuez dans l’application d’origine ou demandez un partage de dossiers autorisé.",
          "An invitation does not give Remix file access. Keep using the original app or ask for an authorised folder share.",
        ),
      );
    else {
      r.required.push("disk");
      if (mounted.includes("music")) r.required.push("localmusic");
      if (local.includes("book")) r.required.push("audio");
      if (a.access === "owner" && !any(servers))
        need(
          L(
            "Ajoutez les serveurs à synchroniser. Pour lire leurs fichiers, indiquez aussi les dossiers.",
            "Select servers to sync. For playback, also expose their folders.",
          ),
          ...servers,
        );
      else if (!["host", "nas"].includes(a.mount ?? ""))
        need(
          L(
            "Où sont les fichiers ? Un chemin réseau désigne souvent un NAS. Si vous ouvrez seulement une application, choisissez l’accès invité.",
            "Where are the files? A network path often means a NAS. If you only open an app, choose guest access.",
          ),
        );
      else
        r.advice = L(
          "Montez les dossiers en lecture seule. Dans Remix, utilisez les chemins internes indiqués ci-dessous.",
          "Mount folders read-only and use the container paths below in Remix.",
        );
    }
  }
  if (mr) {
    const sources = group("musique").filter((k) => k.startsWith("mu_"));
    const { r, need, selected, any, bt, nz, mixed } = path(
      "music",
      ["music"],
      [...sources, "ib", "netmusic", ...musicAccounts, ...musicIndexes],
      L(
        "Écoutez un morceau entier, puis passez à la piste suivante.",
        "Play a full track, then skip to the next one.",
      ),
    );
    if (mixed.length || any(nz))
      need(
        L(
          "Choisissez BitTorrent pour chaque indexeur musical. La recherche d’albums par débrideur utilise des torrents. Vérifiez aussi les catégories et le budget de la source.",
          "Choose BitTorrent for each music indexer. Album searches through debrid use torrents. Check music categories and request budgets.",
        ),
      );
    else if (selected("mu_4") && any([...sources.filter((k) => k !== "mu_4"), "netmusic"]))
      need(
        L(
          "Testez HiFi API seule. Les autres sources de streaming sont prioritaires.",
          "Test HiFi API alone. Other streaming providers take priority.",
        ),
      );
    else if (selected("mu_2") && !selected("db-rd"))
      need(
        L(
          "Le catalogue DMM requiert un compte Real-Debrid.",
          "The DMM catalogue requires Real-Debrid.",
        ),
        "db-rd",
      );
    else if (any(bt) && !selected("netmusic"))
      need(
        L(
          "Ces indexeurs trouvent des albums. Ajoutez la lecture musicale via débrideur ou retirez les indexeurs pour utiliser seulement les flux directs.",
          "These indexers find albums. Enable music via debrid or remove the indexers to use direct audio streams only.",
        ),
        "netmusic",
      );
    else if (selected("netmusic") && !any(musicAccounts))
      need(
        L(
          "Quel débrideur utiliserez-vous pour la musique ?",
          "Which account will you use for music?",
        ),
        ...musicAccounts,
      );
    else if (selected("netmusic") && !any(bt))
      need(
        L(
          "Choisissez un indexeur Torznab avec la catégorie musique 3000. Il peut aussi être importé via Prowlarr.",
          "Choose a Torznab indexer with music category 3000, possibly imported via Prowlarr.",
        ),
        ...search,
      );
    else if (any(musicAccounts) && !any([...sources, "ib", "netmusic"]))
      need(
        L(
          "Pour écouter des albums avec votre compte, choisissez la musique via débrideur puis une recherche Torznab. Avec Real-Debrid, le catalogue DMM est une autre possibilité.",
          "To play albums with your account, choose music via debrid and a Torznab search. Real-Debrid also supports the DMM catalogue.",
        ),
        "netmusic",
        ...(selected("db-rd") ? ["mu_2" as const] : []),
      );
    else if (!any([...sources, "ib", "netmusic"]))
      need(
        L(
          "Le catalogue Deezer public donne des titres et des extraits. Essayez un morceau public sur Audius sans abonnement, ou utilisez votre propre source.",
          "The public Deezer catalogue provides titles and previews. Try a public track on Audius without a subscription or choose your own source.",
        ),
        "mu_0",
        "ib",
        "netmusic",
      );
    else {
      r.advice = L(
        "Vérifiez la correspondance entre artiste et titre puis utilisez le diagnostic musical.",
        "Check the artist and title match, then open music diagnostics.",
      );
      r.required.push("mu");
    }
  }
  if (bs) {
    const { r, need, selected, any, bt, nz, mixed } = path(
      "books",
      ["book"],
      [...debrid, ...indexes, "nn"],
      L(
        "Changez de chapitre et vérifiez la reprise dans le lecteur web.",
        "Change chapters and verify resume in the web player.",
      ),
    );
    r.required.push("books");
    if (mixed.length)
      need(
        L(
          "Précisez le protocole de recherche pour les livres.",
          "Select the audiobook indexer protocol.",
        ),
      );
    else if (selected("nn") && !any(nz))
      need(
        L(
          "Pour étendre la recherche via Usenet, ajoutez un indexeur NZB.",
          "Add an NZB indexer to extend search via Usenet.",
        ),
        "newz",
        "hydra",
      );
    else if (any(nz) && !any(["nn", "lib"]))
      need(
        L("Les résultats NZB nécessitent un accès Usenet.", "NZB results need Usenet access."),
        "nn",
        "lib",
      );
    else if (any(debrid) && !any([...bt, ...nz]))
      need(
        L(
          "Pour utiliser votre compte, ajoutez un indexeur proposant des livres audio en catégorie 3030. Vous pouvez aussi retirer le compte pour utiliser LibriVox seul.",
          "To use this account, add an audiobook indexer in category 3030. You can also remove the account to use LibriVox alone.",
        ),
        ...search,
      );
    else if (any(bt) && !any(debrid))
      need(
        L(
          "Choisissez un débrideur pour les torrents ou retirez cette recherche pour utiliser LibriVox seul.",
          "Choose a debrid provider for torrents or remove this search to use LibriVox alone.",
        ),
        ...musicAccounts,
      );
    else
      r.advice = L(
        "Commencez par un enregistrement public LibriVox dans Ether Books français. Audible France fournit les fiches. Pour élargir la recherche, vérifiez la catégorie 3030. Les addons vidéo ne suffisent pas.",
        "Start with a public LibriVox recording in Ether Books français. Audible France provides metadata. Check category 3030 for other searches. Video add-ons alone cannot resolve books.",
      );
  }
  if (bd) {
    const { r, need, any } = path(
      "acquire",
      ["book"],
      ["req_0", "req_1", "piper", "audn"],
      L(
        "Contrôlez l’édition, la langue et le fichier final dans le lecteur.",
        "Check the edition, language and final file in the player.",
      ),
    );
    r.required.push("limits");
    if (any(["req_0", "req_1"])) r.required.push("audio");
    if (!any(["req_0", "req_1", "piper"]))
      need(
        L(
          "Choisissez un seul service pour les enregistrements. Pour convertir un EPUB en M4B, vous pouvez aussi utiliser Piper.",
          "Select one service for recordings. You can also use Piper to convert EPUB to M4B.",
        ),
        "req_0",
        "req_1",
        "piper",
      );
    else
      r.advice = L(
        "Confirmez le narrateur ou la voix. Montez et analysez le dossier final pour écouter le livre.",
        "Confirm narrator or voice. Mount and scan the final folder for playback.",
      );
  }
  if (tv) {
    const { r, need, any } = path(
      "tv",
      ["tv"],
      group("iptv"),
      L(
        "Changez de chaîne et comparez le guide à l’heure locale.",
        "Change channels and check guide times.",
      ),
    );
    if (!any(["tv_0", "tv_2", "tvAddon", "virtual"]))
      need(
        L(
          "XMLTV donne les horaires. Pour les chaînes, ajoutez une liste M3U, un accès Xtream ou un plugin TV. Vous pouvez aussi créer une chaîne avec vos propres vidéos.",
          "XMLTV provides schedules. Add an M3U playlist, Xtream account or live TV plugin. You can also create a channel from your own media.",
        ),
        "tv_0",
        "tv_2",
        "tvAddon",
        "virtual",
      );
    else
      r.advice = L(
        "Vérifiez les groupes de chaînes et la limite de flux simultanés.",
        "Check channel groups and concurrent stream limits.",
      );
  }
  const requestable = vr || vd || mr || bd || s.expert;
  const blocked = legacyActive || selected("seerr");
  if (requestable && a.requests === "yes") {
    const videoRequests = vr || vd || s.expert;
    const allowed: Tool[] = videoRequests
      ? [...group("requests").filter((k) => !audioRequests.includes(k)), "seerr", "scsearch"]
      : ["ng"];
    if (mr || s.expert) allowed.push("drop");
    if (bd || s.expert) allowed.push("orbit");
    if (mr || bd || s.expert) allowed.push("audioKey");
    const { r, need } = path(
      "requests",
      unique([
        ...play,
        ...save,
        ...s.media.filter((k) => (k === "music" && mr) || (k === "book" && bd)),
      ]),
      allowed,
      L(
        "Comparez la visibilité avant demande puis vérifiez une demande approuvée avec le compte du demandeur.",
        "Compare visibility before requesting and check an approved request as its owner.",
      ),
    );
    const active = (k: Tool) => r.selected.includes(k);
    if (active("publish") && blocked)
      need(
        L(
          "Publication native bloquée pendant l’import SeerrCatalog. Conservez les deux imports si nécessaire et décochez la publication.",
          "Native publication is blocked during SeerrCatalog import. Keep both imports if needed and deselect publication.",
        ),
      );
    else if (r.selected.some((k) => audioRequests.includes(k)) && !active("ng"))
      need(
        L(
          "Les albums et livres demandent SeerrNG. Le choisir remplace Seerr dans le plan.",
          "Audio requests require SeerrNG. Choosing it replaces Seerr in the plan.",
        ),
        "ng",
      );
    else if (
      !active("ng") &&
      !active("native") &&
      r.selected.some((k) => !["seerr", "scsearch", "jscan"].includes(k))
    )
      need(
        L(
          "Choisissez le serveur natif. Le scanner Plex nécessite aussi l’import.",
          "Select the native server. The Plex scanner also requires import.",
        ),
        "native",
        "ng",
      );
    else if (!videoRequests && !r.selected.length)
      need(
        L(
          "Pour recevoir les demandes audio, choisissez SeerrNG puis la destination souhaitée.",
          "Choose SeerrNG and an audio destination to receive audio requests.",
        ),
        "ng",
      );
    else if (!r.selected.length)
      need(
        L(
          "Choisissez votre service. Le scanner Jellyfin émulé peut fonctionner seul, sans Plex ni import.",
          "Select your service. The emulated Jellyfin scanner can run without Plex or import.",
        ),
        "native",
        "ng",
        "seerr",
        "jscan",
      );
    else if (!videoRequests && !active("drop") && !active("orbit"))
      need(
        L(
          "Que souhaitez-vous recevoir dans votre file privée ?",
          "What do you want to receive in your private queue?",
        ),
        "drop",
        "orbit",
      );
    else if (active("orbit") && a.format !== "epub" && !any(["req_0", "req_1"])) {
      r.allowed.push("req_0", "req_1");
      need(
        L(
          "BookOrbit nécessite un service de demandes pour les éditions enregistrées.",
          "BookOrbit needs a request service for recorded editions.",
        ),
        "req_0",
        "req_1",
      );
    } else if (active("orbit") && a.format !== "book" && !selected("piper")) {
      r.allowed.push("piper");
      need(
        L(
          "La conversion EPUB en audio demande EbookRequest et Piper.",
          "EPUB conversion needs EbookRequest and Piper.",
        ),
        "piper",
      );
    } else
      r.advice =
        [
          active("drop")
            ? L(
                "Un album confirmé devient une playlist Deezer personnelle.",
                "A confirmed album becomes a personal Deezer playlist.",
              )
            : "",
          active("orbit")
            ? L(
                "Le propriétaire confirme l’édition ou la voix avant acquisition.",
                "The owner confirms the edition or voice before acquisition.",
              )
            : "",
          active("perRequester")
            ? L(
                "Choisissez le demandeur dans Contenus visibles. Un profil partagé présente les mêmes bibliothèques et le même historique à tous ses utilisateurs.",
                "Choose the requester under visible content. People sharing a profile share libraries and playback history.",
              )
            : "",
          active("jscan") || active("pscan")
            ? L(
                "Le scanner expose l’index vidéo global et peut modifier les badges sans donner de droits de lecture.",
                "The scanner exposes the global video index and may update badges without granting playback access.",
              )
            : "",
        ]
          .filter(Boolean)
          .join(" ") ||
        L(
          "Contrôlez séparément la bibliothèque Demandes, le portail et la publication des statuts.",
          "Check Requests library access, portal and status publication separately.",
        );
    if (active("ng") && (active("drop") || active("orbit"))) r.required.push("audioKey");
  }
  if (v)
    readers.push({
      label: L("Vidéo", "Video"),
      ids: videoPlayers,
      media: video,
      help: L(
        "Essayez Vela dans votre navigateur ou gardez votre lecteur habituel.",
        "Try Vela in your browser or keep your usual player.",
      ),
    });
  if (m)
    readers.push({
      label: L("Musique", "Music"),
      ids: musicPlayers,
      media: ["music"],
      help: L(
        "Feishin et Symfonium utilisent Subsonic. Pour Plex, essayez Plexamp.",
        "Feishin and Symfonium use Subsonic. For Plex, try Plexamp.",
      ),
    });
  if (b)
    readers.push({
      label: L("Livres audio", "Audiobooks"),
      ids: bookPlayers,
      media: ["book"],
      help: L(
        "Le lecteur web gère les chapitres et la reprise. Plex présente les livres comme des albums.",
        "The web player supports chapters and resume. Plex presents books as albums.",
      ),
    });
  if (tv)
    readers.push({
      label: L("Télévision", "Television"),
      ids: tvPlayers,
      media: ["tv"],
      help: L(
        "Utilisez par exemple TiviMate ou vérifiez le direct dans votre application.",
        "Try TiviMate or check live TV support in your app.",
      ),
    });
  const extra: Tool[] = [...group("notifications"), "home"];
  if (!vr && (vd || mr || md || bs || bd)) extra.push("proxy_2");
  if (!vr && paths.some((p) => p.selected.includes("db-ad"))) extra.push("proxy_0", "proxy_1");
  if (v) {
    extra.push(
      ...group("library").filter((k) => !["pre", "playable", "animeids", "meta"].includes(k)),
      ...group("visual"),
      ...group("tracking").filter(
        (k) => k.startsWith("watch_") || selected("px") || selected("plex"),
      ),
      ...group("playback").filter((k) => !["idx", "passive", "prio", "vo", "sub_3"].includes(k)),
    );
    if (series) extra.push("meta", "sub_3");
    if (has("anime")) extra.push("animeids");
    if (vr || vd) extra.push("pre", "playable", "idx", "passive", "prio", "vo");
    if (vd) extra.push(...videoArr);
  }
  if (m) extra.push(...group("playlists"));
  if (bd || uses("book", "local")) extra.push("audn");
  const general: Tool[] = [];
  if (v) general.push("lang");
  if (v && ["vo", "exceptions"].includes(a.language ?? "")) general.push("sub");
  if ((vr || vd) && a.language === "exceptions") general.push("vo");
  if (a.sharing === "family") general.push("who");
  if (a.remote === "yes") general.push("remote");
  if (a.layout === "custom") general.push("layout");
  if (a.setup === "existing") general.push("backup");
  const allowed = unique([
    ...paths.flatMap((r) => r.allowed),
    ...readers.flatMap((r) => r.ids),
    ...extra,
  ]);
  const selectedTools = s.selected.filter(
    (k) =>
      (s.expert ||
        (allowed.includes(k) && (!s.scopes[k] || paths.some((p) => p.selected.includes(k))))) &&
      (!isRequest(k) || a.requests === "yes") &&
      !(k === "publish" && blocked),
  );
  const required = unique([...paths.flatMap((r) => r.required), ...general]);
  const priority = unique([...s.priority, ...selectedTools]).filter(
    (k) =>
      selectedTools.includes(k) && paths.some((p) => p.id !== "requests" && p.selected.includes(k)),
  );
  if (a.order === "custom" && priority.length > 1 && (vr || vd)) required.push("prio");
  const order: Tool[] = [
    "backup",
    "disk",
    "limits",
    "tmdb",
    ...debrid,
    "nn",
    ...indexes,
    "native",
    "ng",
    "audioKey",
  ];
  const tasks = unique([
    ...order.filter((k) => selectedTools.includes(k) || required.includes(k)),
    ...selectedTools,
    ...required,
  ]);
  const warnings: string[] = [];
  if ((vr || vd) && a.language === "vo" && a.strict === "yes")
    warnings.push(
      L(
        "Une piste française obligatoire exclut les versions uniquement en VO. Assouplissez le filtre ou choisissez les exceptions VOSTFR.",
        "Requiring French audio excludes original-only releases. Relax the filter or choose exceptions.",
      ),
    );
  if (tasks.includes("arrrequest") && !tasks.includes("arr_0") && !tasks.includes("arr_1"))
    warnings.push(
      L(
        "Sélectionnez Radarr ou Sonarr pour le circuit via les *arr.",
        "Select Radarr or Sonarr for the *arr workflow.",
      ),
    );
  if (tasks.includes("mix_4") && !uses("music", "local"))
    warnings.push(
      L(
        "AudioMuse nécessite des morceaux locaux déjà analysés.",
        "AudioMuse requires previously analysed local music.",
      ),
    );
  return {
    paths,
    readers,
    extra: unique(extra),
    priority,
    tasks,
    requestable,
    blocked,
    warnings,
    v,
    local: mounted,
    needs: readers.filter((r) => !any(r.ids)),
  };
}
export type Result = ReturnType<typeof build>;
