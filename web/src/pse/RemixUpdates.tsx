import { Button } from "@braedonsaunders/appkit-ui";
import { Sparkles, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const SEEN_KEY = "ether-remix.updates.seen"; // Ancien repère, conservé pour la migration.
const READ_KEY = "ether-remix.updates.read";
interface ReadProgress {
  version: string;
  ids: string[];
}

// Les nombres de build se comparent numériquement (remix.10 > remix.9).
export function compareUpdateVersions(a: string, b: string): number | null {
  const parse = (value: string) => {
    const match = /^v?(\d+)\.(\d+)\.(\d+)-remix\.(\d+)\.(\d+)$/.exec(value);
    return match ? match.slice(1).map(Number) : null;
  };
  const av = parse(a),
    bv = parse(b);
  if (!av || !bv) return null;
  for (let i = 0; i < av.length; i++) if (av[i] !== bv[i]) return av[i]! > bv[i]! ? 1 : -1;
  return 0;
}
// Ajouter les nouveautés ici à chaque livraison, de la plus récente à la plus ancienne.
export const REMIX_UPDATES = [
  {
    id: "2027-01-02-streamfusion-filtres-titres",
    version: "current",
    date: "2027-01-02",
    title: ["Filtres du catalogue StreamFusion", "StreamFusion catalogue filters"],
    items: [
      [
        "Avec une API StreamFusion compatible, le catalogue \"Lisible uniquement\" compte les versions qui respectent ensemble vos critères de langue, de résolution, de codec et de cache. Remix détecte cette option à la prochaine synchronisation.",
        "With a compatible StreamFusion API, the playable catalogue counts versions that meet your language, resolution, codec and cache requirements together. Remix detects support at the next sync.",
      ],
    ],
  },
  {
    id: "2027-01-02-plexamp-waveform",
    version: "0.2.37-remix.295.1",
    date: "2027-01-02",
    title: ["Forme d’onde dans Plexamp", "Waveforms in Plexamp"],
    items: [
      [
        "Plexamp sous Windows retrouve le bon morceau et affiche les variations de volume mesurées par FFmpeg. La première analyse demande une lecture supplémentaire. Remix conserve les mesures en mémoire jusqu’à 24 heures par profil. Aucun réglage à modifier.",
        "Plexamp on Windows now requests the right track and displays the volume changes measured by FFmpeg. The first analysis reads the track once more. Remix caches the measurements in memory per profile for up to 24 hours. No settings need to change.",
      ],
    ],
  },
  {
    id: "2027-01-01-index-english-titles",
    version: "0.2.37-remix.294.1",
    date: "2027-01-01",
    title: ["Indexation des titres anglais", "Indexing English titles"],
    items: [
      [
        "L’indexeur reconnaît aussi les fichiers nommés d’après le titre anglais d’un film ou d’une série. Par exemple, il peut retrouver Le Voyage de Chihiro sous le nom Spirited Away. Les titres écartés seront réexaminés lors de leur prochaine recherche. Aucun réglage à modifier.",
        "The indexer now recognizes files named after the English title of a film or series. For example, it can find Le Voyage de Chihiro under Spirited Away. Previously skipped titles will be checked again on their next search. No settings need to change.",
      ],
    ],
  },
  {
    id: "2027-01-01-plex-music-artists",
    version: "0.2.37-remix.293.1",
    date: "2027-01-01",
    title: ["Fiches artistes dans Plex", "Artist pages in Plex"],
    items: [
      [
        "Les titres populaires et leur file de lecture correspondent à l’artiste affiché. Si le morceau choisi reste disponible, il démarre même quand il a quitté le classement. Les artistes similaires et la radio suivent le changement de fiche.",
        "Popular tracks and their play queue now match the artist you’re viewing. Your selection starts even if it has dropped out of the chart, as long as it’s still available. Similar artists and radio update when you switch artists.",
      ],
      [
        "Dans le catalogue Deezer, les singles et EP, albums live, compilations et remixes ont leurs propres rangées. Si l’artiste n’a aucun album ordinaire, toutes ses sorties restent dans la liste principale. Vous pouvez aussi parcourir jusqu’à 20 playlists publiques par artiste et leurs 200 premiers titres sans les importer. Aucune action requise.",
        "In the Deezer catalogue, singles and EPs, live albums, compilations and remixes have their own rows. If the artist has no regular albums, all releases stay in the main list. You can also browse up to 20 public playlists per artist and their first 200 tracks without importing them. No action needed.",
      ],
    ],
  },
  {
    id: "2026-12-31-nuvio-collections",
    version: "0.2.37-remix.292.1",
    date: "2026-12-31",
    title: [
      "Nuvio : lecture, catalogues et collections séparés",
      "Nuvio: separate playback, catalogues and collections",
    ],
    items: [
      [
        "Dans le panneau Nuvio d’un profil, Ether se règle en parties indépendantes. « Lecture » permet à Nuvio de lire les fichiers d’Ether, avec n’importe quels catalogues. « Catalogues » ajoute les rangées et les fiches d’Ether. Chacune s’active ou se coupe seule, à côté de vos autres addons Nuvio (AIOStreams, par exemple). Une installation existante continue de fonctionner et se sépare au premier changement.",
        "In a profile’s Nuvio panel, Ether is now set up in independent parts. “Playback” lets Nuvio play Ether’s files with any catalogues. “Catalogues” adds Ether’s rows and title pages. Each one turns on or off by itself, next to your other Nuvio add-ons (AIOStreams, for example). An existing install keeps working and is split at the first change.",
      ],
      [
        "« Rangement » liste tous les catalogues envoyés par Ether. Laissez-les en rangées ou placez-les dans des collections aux noms de votre choix ; un rangement est proposé (services, genres, bibliothèques, dossiers). « Enregistrer et envoyer à Nuvio » crée les collections et masque les rangées déplacées. Vos collections personnelles sont conservées. Couper « Catalogues » retire de Nuvio les collections créées par Ether. Le QR code et le lien à copier restent disponibles sur la ligne Stremio de « Connecter des applications ».",
        "“Layout” lists every catalogue Ether sends. Keep them as rows or put them in collections you name; a layout is suggested (services, genres, libraries, folders). “Save and send to Nuvio” creates the collections and hides the rows you moved. Your own collections are kept. Turning “Catalogues” off removes the collections Ether created from Nuvio. The QR code and the link to copy remain available on the Stremio row of “Connect apps”.",
      ],
      [
        "Derrière Cloudflare puis un proxy comme Traefik, Silo, Jellyfin et d’autres applications pouvaient refuser des identifiants corrects. La connexion fonctionne de nouveau si les adresses de Cloudflare et du proxy figurent dans les proxys de confiance d’Ether (Applications, Accès hors de chez vous, Proxy inverse).",
        "Behind Cloudflare followed by a proxy such as Traefik, Silo, Jellyfin and other apps could reject correct credentials. Sign-in works again when the addresses of both Cloudflare and the proxy are in Ether’s trusted proxies (Apps, Away from home, Reverse proxy).",
      ],
    ],
  },
  {
    id: "2026-12-31-mkv-webvtt",
    version: "0.2.37-remix.291.1",
    date: "2026-12-31",
    title: ["Lecture des MKV avec sous-titres WebVTT", "MKV playback with WebVTT subtitles"],
    items: [
      [
        "Une piste WebVTT incompatible avec FFmpeg pouvait empêcher le démarrage de la vidéo dans Vela. Le lecteur ignore cette piste et conserve les autres sous-titres. Aucune action requise.",
        "A WebVTT track unsupported by FFmpeg could prevent video playback in Vela. The player skips that track and keeps the remaining subtitles available. No action needed.",
      ],
    ],
  },
  {
    id: "2026-12-31-live-input-drops",
    version: "0.2.37-remix.290.1",
    date: "2026-12-31",
    title: ["Chaînes qui coupent en boucle", "Channels that keep dropping"],
    items: [
      [
        "Quand le fournisseur coupe une chaîne quatre fois en dix secondes et qu’une autre source est disponible, le lecteur essaie cette source. Le réencodage dépend de la source et du lecteur. Le réglage liveTV.inputDropLimit change ce nombre, -1 désactive ce passage. Aucune action requise.",
        "When the provider cuts a channel four times within ten seconds and a backup is available, Live TV tries that input. Re-encoding depends on the input and player. The liveTV.inputDropLimit setting changes that number, -1 turns this switch off. No action needed.",
      ],
    ],
  },
  {
    id: "2026-12-31-watchlist-current-titles",
    version: "0.2.37-remix.289.1",
    date: "2026-12-31",
    title: ["Fiches à jour dans votre liste", "Current details in your watchlist"],
    items: [
      [
        "Votre liste affiche la fiche actuelle de chaque titre : affiche, résumé, date et traduction. Elle gardait jusqu’ici la copie enregistrée le jour de l’ajout. Aucune action requise.",
        "Your watchlist shows the current details of each title: poster, summary, date and translation. Until now it kept the copy saved on the day it was added. No action needed.",
      ],
    ],
  },
  {
    id: "2026-12-30-rows-catalog-filters",
    version: "0.2.37-remix.288.1",
    date: "2026-12-30",
    title: ["Rangées et filtres du catalogue", "Rows and catalog filters"],
    items: [
      [
        'Les rangées issues d’une collection (tendances, genres, studios) appliquent de nouveau les filtres du catalogue (VF, "Alkodiques uniquement", "lisible uniquement"). Elles pouvaient proposer des titres masqués ailleurs, sans fichier à lire. Aucune action requise.',
        'Rows built from a collection (trending, genres, studios) apply the catalog filters again (French audio, "Alkodiques only", "playable only"). They could offer titles hidden elsewhere, with no file to play. No action needed.',
      ],
    ],
  },
  {
    id: "2026-12-30-plex-networks",
    version: "0.2.37-remix.287.1",
    date: "2026-12-30",
    title: ["Logos des chaînes dans Plex", "Network logos in Plex"],
    items: [
      [
        'Dans Plex, les vignettes de la rangée "Networks" et des collections consacrées à une seule chaîne s’affichent à nouveau. Un fond contrasté rend les logos transparents lisibles. Aucune action requise.',
        'Plex displays thumbnails again in the "Networks" row and in single-network collections. A contrasting background keeps transparent logos legible. No action needed.',
      ],
    ],
  },
  {
    id: "2026-12-30-postgresql-backup-refresh",
    version: "0.2.37-remix.286.1",
    date: "2026-12-30",
    title: ["Sauvegardes PostgreSQL", "PostgreSQL backups"],
    items: [
      [
        "Si votre serveur PostgreSQL a déjà produit une sauvegarde et que la planification est active, Remix en prévoit une nouvelle au prochain créneau de maintenance. Une lecture en cours peut la reporter. Les anciennes copies sont conservées pendant cette opération. Aucune action requise.",
        "If your PostgreSQL server has already made a backup and scheduling is enabled, Remix schedules a fresh snapshot for the next maintenance window. Active playback may delay it. It keeps older copies during this run. No action needed.",
      ],
      [
        "Remix vous avertit si des données propres à Remix manquent dans une ancienne archive. SQLite et les sauvegardes désactivées gardent leur fonctionnement habituel.",
        "Remix warns you if an older archive is missing some Remix data. SQLite backups and disabled schedules are unchanged.",
      ],
    ],
  },
  {
    id: "2026-12-30-images-silo-vostfr",
    version: "0.2.37-remix.285.1",
    date: "2026-12-30",
    title: ["Images, profils Silo et langues audio", "Artwork, Silo profiles and audio languages"],
    items: [
      [
        "Les logos suivent la langue et le pays du profil, puis la langue originale du titre. Une affiche qui porte le titre passe avant une affiche sans texte, et les fonds sans texte sont préférés. Une image choisie à la main reste en place. Aucune action requise.",
        "Logos follow the profile's language and country, then the title's original language. A poster that shows the title comes before a textless one, and textless backdrops are preferred. Artwork you chose by hand stays in place. No action needed.",
      ],
      [
        "Dans Silo, la page d’un acteur ou d’un réalisateur affiche sa biographie, ses dates et toute sa filmographie connue de TMDB. Aucune action requise.",
        "In Silo, the page of an actor or director shows their biography, dates and the full filmography known to TMDB. No action needed.",
      ],
      [
        "Dans Silo, chacun peut renommer son profil et le propriétaire ceux de son groupe. L’application affiche aussi la photo du profil. Pour une image plus nette sur une télé 4K, envoyez de nouveau la photo depuis la console.",
        "In Silo, viewers can rename their own profile and the owner can rename those in their group. The app also shows the profile photo. For a sharper picture on a 4K TV, upload the photo again from the console.",
      ],
      [
        "Une version VOSTFR ou SUBFRENCH n’est plus prise pour une VF, même si une extension l’annonce en français. Les sigles VF, VFI, VOF et VOQ sont reconnus comme du français. Aucune action requise.",
        "A VOSTFR or SUBFRENCH release is no longer treated as French audio, even when an add-on lists it as French. The VF, VFI, VOF and VOQ tags are now read as French. No action needed.",
      ],
    ],
  },
  {
    id: "2026-12-30-seerrng-watchlists",
    version: "0.2.37-remix.284.1",
    date: "2026-12-30",
    title: ["Vos listes de suivi SeerrNG dans Remix", "Your SeerrNG watchlists in Remix"],
    items: [
      [
        "Dans une bibliothèque personnalisée, choisissez Liste de suivi SeerrNG, puis le compte et les spectateurs. Vous pouvez séparer plusieurs listes sur un profil partagé.",
        "In a custom library, choose SeerrNG watchlist, then pick the account and viewers. You can keep several lists separate on a shared profile.",
      ],
      [
        "Ajoutez ou retirez un film ou une série dans SeerrNG, même si le titre est déjà disponible. Remix actualise la bibliothèque sans créer de demande.",
        "Add or remove movies and shows in SeerrNG, even when they are already available. Remix updates the library without creating a request.",
      ],
    ],
  },
  {
    id: "2026-12-30-transfert-postgresql",
    version: "0.2.37-remix.281.1",
    date: "2026-12-30",
    title: ["Transfert vers PostgreSQL", "Moving to PostgreSQL"],
    items: [
      [
        "Le transfert de SQLite vers PostgreSQL inclut les réglages et historiques de Remix, y compris les demandes, les suppressions Libnup et les éléments en quarantaine. Si un transfert a échoué à cause de tables manquantes, mettez Remix à jour et réessayez avec une destination vide.",
        "Moving from SQLite to PostgreSQL now includes Remix settings and history, including requests, Libnup deletions and quarantined items. If a move failed because tables were missing, update Remix and retry with an empty destination.",
      ],
    ],
  },
  {
    id: "2026-12-30-graphiques-activite",
    version: "0.2.37-remix.280.1",
    date: "2026-12-30",
    title: ["Graphiques d’activité", "Activity charts"],
    items: [
      [
        "Dans la vue d’ensemble, le graphique des écoutes musicales s’affiche sous la grille principale. Il ne se superpose plus à celui des lectures vidéo.",
        "On the overview page, the music chart now appears below the main grid. It no longer overlaps the video playback chart.",
      ],
    ],
  },
  {
    id: "2026-12-30-correctifs-042",
    version: "0.2.37-remix.279.1",
    date: "2026-12-30",
    title: ["Calendrier, affiches et profils enfants", "Calendar, artwork and kids profiles"],
    items: [
      [
        "Le calendrier personnel suit aussi une série quand vous ajoutez une seule saison ou un épisode à votre liste.",
        "Your personal calendar now follows a series when you add a single season or episode to your watchlist.",
      ],
      [
        "Après une mise à jour MediUX, vous pouvez toujours restaurer l’affiche qui précédait le premier import.",
        "After a MediUX update, you can still restore the poster you had before the first import.",
      ],
      [
        "Les changements de tranche d’âge et de limite de classification sont enregistrés ensemble. Le journal indique le parent qui a modifié la limite.",
        "Age group and rating limit changes are saved together. The log shows which parent changed the limit.",
      ],
    ],
  },
  {
    id: "2026-12-30-silo-generique",
    version: "0.2.37-remix.278.1",
    date: "2026-12-30",
    title: ["Fin des épisodes dans Silo", "Episode completion in Silo"],
    items: [
      [
        "Si Silo envoie votre position à l’arrêt pendant le générique final, Remix marque l’épisode comme vu. Sans repère fiable, le seuil reste à 90 %. Merci à foXaCe pour cette correction.",
        "When Silo reports a stop position during the final credits, Remix marks the episode as watched. Without a reliable marker, the threshold stays at 90%. Thanks to foXaCe for this fix.",
      ],
    ],
  },
  {
    id: "2026-12-30-piste-audio-francaise",
    version: "0.2.37-remix.277.1",
    date: "2026-12-30",
    title: ["Choix de la piste audio française", "French audio track selection"],
    items: [
      [
        "La VF principale reste prioritaire sur les pistes d’audiodescription et de commentaires, même si elles apparaissent en premier. Vous pouvez toujours les choisir dans le lecteur. Merci à foXaCe pour cette correction.",
        "The main French dub takes priority over audio description and commentary, even if they appear first. You can still select those tracks in the player. Thanks to foXaCe for this fix.",
      ],
    ],
  },
  {
    id: "2026-12-29-ether-042",
    version: "0.2.37-remix.276.1",
    date: "2026-12-29",
    title: ["Remix passe à Ether 0.4.2", "Remix moves to Ether 0.4.2"],
    items: [
      [
        "Une partie de la mise à jour du catalogue continue en arrière-plan. Vous pouvez reprendre la lecture pendant que le serveur termine le travail.",
        "Part of the catalogue upgrade runs in the background. You can resume playback while the server finishes the update.",
      ],
      [
        "Combinez des dossiers et des sources du catalogue dans une bibliothèque. Plex sur Apple TV retrouve la 4K et le Dolby Vision sur les appareils compatibles.",
        "Mix folders and catalogue sources in one library. Plex on Apple TV supports 4K and Dolby Vision again on compatible devices.",
      ],
      [
        "Les profils Silo avec PIN, les chaînes récentes et les préférences audio et de sous-titres de Remix restent disponibles.",
        "Remix keeps PIN-protected Silo profiles, recent channels and your audio and subtitle preferences.",
      ],
    ],
  },
  {
    id: "2026-12-29-listes-collections-rapides",
    version: "0.2.37-remix.275.1",
    date: "2026-12-29",
    title: ["Listes de collections plus rapides", "Faster collection lists"],
    items: [
      [
        'Avec le filtre "lisible uniquement", les listes de collections s’ouvrent plus vite, surtout avec un grand catalogue. Les titres affichés restent les mêmes. Merci à foXaCe pour cette optimisation.',
        'With the "playable only" filter, collection lists open faster, especially in large catalogues. You still see the same titles. Thanks to foXaCe for this improvement.',
      ],
      [
        "Sur PostgreSQL, le filtre français reconnaît de nouveau les versions MULTi et respecte votre choix pour les doublages québécois.",
        "On PostgreSQL, the French catalogue filter recognises MULTi releases again and respects your preference for Quebec French dubs.",
      ],
    ],
  },
  {
    id: "2026-12-28-seerrng-playback",
    version: "0.2.37-remix.274.1",
    date: "2026-12-29",
    title: [
      "Lecture en streaming, chapitres M4B et sous-titres",
      "Streaming, M4B chapters and subtitles",
    ],
    items: [
      [
        'En mode expert, ouvrez Indexation → Réglages. Activez "Rechercher automatiquement des releases" et "PRE et Alkodiques, puis RSS, puis Prowlarr". Désactivez "Indexation passive sans débrideur".',
        'In expert mode, open Indexing → Settings. Enable "Automatically search for releases" and "PRE and Alkodiques, then RSS, then Prowlarr". Disable "Passive indexing without debrid".',
      ],
      [
        "Remix et SeerrCatalog partagent le même budget. Pour compléter les résultats locaux, cochez les indexeurs Prowlarr autorisés et réglez le budget quotidien par source. Remix ignore les indexeurs dont le quota de recherche est inconnu.",
        "Remix and SeerrCatalog share a search budget. To supplement local results, select the allowed Prowlarr indexers and set the daily budget per source. Remix skips indexers with unknown search quotas.",
      ],
      [
        "Avec PSE_STREAM_FIRST=on, la musique reste en streaming. Remix utilise HiFi si c’est la seule source active. Pour les vidéos, un manque de place confirmé sur Libnup permet le repli sur Hydranos 4.10.0 ou plus récent via VPN1, y compris pour un torrent identifié en base32. Après un redémarrage, Remix retrouve les nouveaux transferts Libnup par titre ou épisode. Si la réponse se perd, vérifiez le compte d’origine. Changer de clé ne renvoie plus le même torrent ou NZB. Une réponse incertaine d’Hydranos bloque aussi l’envoi d’une autre édition du même titre depuis un plugin. Un NZB déjà suivi reste lisible en mode cache uniquement. La liste Libnup affiche le fichier et le mode de lecture dès leur sélection. Pour les livres et vidéos, Remix vérifie que le client Hydranos retenu n’a qu’une copie du torrent, sur VPN1.",
        "With PSE_STREAM_FIRST=on, music is streaming only. Remix uses HiFi if it is the only active source. Video downloads fall back to Hydranos 4.10.0 or later over VPN1 only when Libnup storage is confirmed full. This also works for base32 torrent hashes. After a restart, Remix finds new Libnup transfers by title or episode. If the reply is lost, check the original account. Changing the API key no longer resubmits the same torrent or NZB. If Hydranos has not confirmed the transfer, plugins cannot submit another edition of the same title. Tracked NZBs remain playable in cache-only mode. The Libnup list shows the file and playback mode as soon as they are selected. For books and videos, Remix checks that the selected Hydranos client has only one copy of the torrent and that it runs on VPN1.",
      ],
      [
        "Dans Remix, les demandes SeerrNG distinguent la lecture d’un livre existant de la demande d’une édition. Les livres locaux autorisés restent disponibles si vous désactivez le streaming distant. Pour un EPUB de 25 Mio maximum, sélectionnez une édition ou EbookRequest et confirmez la voix de Piper local. Un transfert de livre en cours sur Hydranos bloque un second envoi à Libnup. Après une coupure, Remix vérifie la copie du livre et la file de Piper. Si Piper manque de place, libérez de l’espace pour permettre la reprise. Si Piper refuse un EPUB, les demandes liées reviennent en attente de validation. Vérifiez le fichier et la voix avant de confirmer à nouveau. Une conversion déjà acceptée ne sera pas relancée.",
        "For SeerrNG requests, Remix distinguishes playing an existing audiobook from requesting an edition. Enabled local books remain available when remote streaming is off. For EPUBs up to 25 MiB, select an edition or EbookRequest and confirm the local Piper voice. An active book transfer on Hydranos prevents a second submission to Libnup. After an interruption, Remix checks the staged book and the Piper queue. If Piper runs out of space, free up storage to resume. If Piper rejects an EPUB, linked requests return to review. Check the file and voice before confirming again. Remix never resubmits an accepted conversion.",
      ],
      [
        "Retrouvez vos M4B locaux sur l’accueil Plex et dans vos playlists. Plex reprend l’auteur corrigé avec Audnexus sur toutes les pistes. Dans le lecteur Remix, lancez le livre pour parcourir les chapitres intégrés. Le chapitre en cours reste sélectionné même si plusieurs chapitres se chevauchent. Remix écarte les métadonnées M4B ambiguës. Après 10 secondes sans confirmation d’une sauvegarde, rechargez la reprise du serveur pour vérifier votre position. Si la reprise ne se charge pas en 30 secondes, vous pouvez réessayer sans perdre votre position locale. En cas de coupure réseau, vous pouvez réessayer la sauvegarde même si la lecture démarre.",
        "Find local M4Bs on Plex Home and in playlists. Plex uses the author you selected in Audnexus for all tracks. Start a book in the Remix player to browse embedded chapters. The current chapter stays selected even when chapters overlap. Remix skips ambiguous M4B metadata. After 10 seconds without a save confirmation, reload server progress to check your position. If loading progress takes more than 30 seconds, you can retry without losing your local position. After a network failure, you can retry saving even if playback starts.",
      ],
      [
        "SubMaker fonctionne de nouveau sur PostgreSQL. Seules les tâches enregistrées entament son quota quotidien. Si vous activez whisper.cpp, il transcrit la première piste audio sur votre serveur en l’absence de piste française. Si vous ciblez une autre langue dans SubMaker, la page VOSTFR continue de vérifier les pistes françaises. Vous pouvez choisir le français à la lecture. OpenRouter reçoit le texte à traduire. Si Whisper détecte une coupure du flux, relancez la lecture sans attendre. En cas d’erreur de décodage ou de traduction, attendez six heures depuis le début de la tentative sur ce fichier. Ce délai survit à un redémarrage. Si le quota est épuisé, attendez aussi son renouvellement. Relancez ensuite la même vidéo pour reprendre la traduction. Rouvrez-la pour afficher les sous-titres terminés.",
        "SubMaker can queue searches on PostgreSQL again. Only saved jobs count toward its daily limit. If enabled, whisper.cpp transcribes the first audio track on your server when no French track is available. If you select another language in SubMaker, the VOSTFR page still checks for French tracks. You can choose French during playback. OpenRouter receives the text for translation. If Whisper detects a stream interruption, restart playback right away. For decoding or translation failures, wait six hours from the start of the attempt on that file. This delay survives a restart. If you ran out of quota, wait for it to reset as well. Then play the same video again to resume translation. Reopen it to load the finished subtitles.",
      ],
      [
        "Avec PostgreSQL, si une migration des plugins ou du suivi Plex a bloqué le démarrage, relancez Remix après la mise à jour en conservant votre base. Les tâches gardent leurs horaires. La recherche retrouve les films d’une saga et accepte les grands identifiants StreamFusion. Le nombre de titres des collections tient compte des dossiers partagés avec chaque lecteur.",
        "If a plugin or Plex tracking migration blocked startup with PostgreSQL, restart Remix after updating and keep your database. Scheduled tasks retain their timing. Search finds movies by franchise and handles large StreamFusion IDs. Collection counts reflect the folders shared with each viewer.",
      ],
    ],
  },
  {
    id: "2026-12-29-silo-profils-tv-audio",
    version: "0.2.37-remix.272.1",
    date: "2026-12-29",
    title: ["Profils, reprise et télévision dans Silo", "Profiles, playback and live TV in Silo"],
    items: [
      [
        "Retrouvez les profils de votre groupe de spectateurs, leur historique et leurs collections. Retirer une carte conserve la reprise et protège les lectures plus récentes sur un autre appareil.",
        "Switch between profiles in your viewer group and browse their history and collections. Removing a card keeps your resume point and protects newer playback on another device.",
      ],
      [
        "Choisissez une langue audio avant la première lecture. Remix tient compte des variantes régionales, reconnaît davantage de codecs et garde les affiches localisées en mémoire selon la place disponible.",
        "Pick an audio language before the first play. Remix considers regional variants, recognizes more codecs and caches localized artwork within the available memory budget.",
      ],
      [
        "Les chaînes récentes passent en tête. Silo affiche les logos entiers et le programme en cours. Autorisez les serveurs de logos locaux dans les réglages TV. En cas de pauses à domicile, vérifiez la source et le Wi-Fi.",
        "Recent channels come first. Silo shows full logos and the current programme. Allow local logo servers in Live TV settings. For buffering at home, check the source and Wi-Fi.",
      ],
    ],
  },
  {
    id: "2026-12-28-films-vfq-seulement",
    version: "0.2.37-remix.271.1",
    date: "2026-12-28",
    title: ["Films doublés seulement en VFQ", "Movies dubbed only in Québec French"],
    items: [
      [
        'Une option du catalogue "lisible uniquement", éteinte par défaut, masque les films dont aucune release n’annonce de VF de France. Les séries, les films tournés en français et les installations qui acceptent la VFQ ne changent pas.',
        'An option of the "playable only" catalogue, off by default, hides movies with no release stating a dub from France. Shows, French-language movies and servers that accept VFQ do not change.',
      ],
    ],
  },
  {
    id: "2026-12-28-plugin-min-ether",
    version: "0.2.37-remix.270.1",
    date: "2026-12-28",
    title: ["Compatibilité des plugins avec Ether", "Plugin compatibility with Ether"],
    items: [
      [
        "Remix vérifie désormais la version minimale requise par chaque plugin en utilisant la version d’Ether intégrée. Si une installation a été refusée pour ce motif, relancez-la uniquement si la version intégrée satisfait ce minimum. Sinon, attendez une mise à jour de Remix qui intègre la version requise.",
        "Remix now checks each plugin’s minimum version against the version of Ether it includes. If installation failed for this reason, retry only if the included version meets the minimum. Otherwise, wait for a Remix update that includes the required version of Ether.",
      ],
    ],
  },
  {
    id: "2026-12-27-assistant-quotas",
    version: "0.2.37-remix.269.1",
    date: "2026-12-27",
    title: [
      "Indexation sans débrideur et quotas Prowlarr",
      "Debrid-free indexing and Prowlarr quotas",
    ],
    items: [
      [
        "Dans Accueil puis Mes réglages, comptez les titres déjà couverts par les Alkodiques. Choisissez les imports seuls ou préparez une recherche par étapes. Vérifiez la proposition dans Indexation avant d’enregistrer.",
        "In Start, open Preferences to count titles covered by Alkodiques. Choose imports only or prepare a staged search. Review the proposal in Indexing before saving.",
      ],
      [
        "Remix et SeerrCatalog partagent le budget de recherche. Après les PRE, les Alkodiques et le stock RSS, seuls les indexeurs Prowlarr cochés avec une limite connue peuvent être interrogés. Deux noms distincts suffisent à la veille. Une PRE seule ne valide ni le cache ni une demande de fichier. Pour la 4K, seuls les résultats UHD comptent.",
        "Remix and SeerrCatalog share a search budget. After PRE, Alkodiques and saved RSS results, only selected Prowlarr indexers with known limits may be queried. Two different names suffice for monitoring. A PRE alone cannot prove cache availability or satisfy a file request. Only UHD results count for 4K.",
      ],
      [
        "Resynchronisez Prowlarr pour importer les limites horaires ou journalières de chaque indexeur. Les recherches et la veille RSS partagent leur compteur. Les grabs ont le leur. Ces limites s’appliquent aussi à la musique.",
        "Sync Prowlarr again to import hourly or daily limits for each indexer. Searches and RSS polling share a counter. Grabs have a separate counter. Music uses the same limits.",
      ],
    ],
  },
  {
    id: "2026-12-26-requester-libraries",
    version: "0.2.37-remix.268.1",
    date: "2026-12-26",
    title: ["Une bibliothèque par demandeur Seerr", "A library for each Seerr requester"],
    items: [
      [
        "Dans Contenus visibles, chargez les demandeurs Seerr ou SeerrNG. Choisissez un compte par bibliothèque pour séparer les films, séries et anime sur un même profil Remix.",
        "Under Visible content, load Seerr or SeerrNG requesters. Choose one account per library to separate movies, shows and anime on a shared Remix profile.",
      ],
      [
        "Lors de la création d’une playlist, vous pouvez ajouter le nom du demandeur de l’album.",
        "When creating a playlist, you can include the album requester’s name.",
      ],
    ],
  },
  {
    id: "2026-12-26-assistant-accueil",
    version: "0.2.37-remix.267.1",
    date: "2026-12-26",
    title: [
      "Essayez l’assistant en bêta sur l’accueil Remix",
      "Try the beta assistant on the Remix start page",
    ],
    items: [
      [
        "Dans Remix → Accueil, choisissez vos contenus et vos usages. Le parcours guidé vous aide à compléter les accès manquants. Le mode expert présente tous les outils.",
        "In Remix → Start, select your content and goals. Guided mode helps you find missing connections. Expert mode lists all tools.",
      ],
      [
        "Les éditeurs s’ouvrent dans un autre onglet. Revenez dans l’assistant pour noter vos vérifications et utilisez Donner mon avis sur GitHub pour signaler une étape confuse, sans joindre de données privées.",
        "Editors open in another tab. Return to the assistant to record your checks and use Send feedback on GitHub to report confusing steps without sharing private data.",
      ],
    ],
  },
  {
    id: "2026-12-26-seerrng-audio",
    version: "0.2.37-remix.266.1",
    date: "2026-12-26",
    title: ["Albums et livres avec SeerrNG", "Albums and books with SeerrNG"],
    items: [
      [
        "SeerrNG peut envoyer vos albums et livres à Remix. Dans Sources > Gestion des demandes, ouvrez le guide des destinations audio. Remix émule DroppedNeedle et BookOrbit. Vous n’avez rien à installer pour recevoir les demandes.",
        "SeerrNG can send albums and books to Remix. Open the audio destinations guide in Sources > Request management. Remix emulates DroppedNeedle and BookOrbit, so no additional software is needed to receive requests.",
      ],
      [
        "Choisissez le profil qui recevra la playlist ou confirmez une édition audio française. Pour un ebook, vérifiez la voix et cliquez sur Demander et convertir. Piper local démarre à la réception de l’EPUB dans EbookRequest.",
        "Choose a playlist recipient or confirm a French audiobook edition. For ebooks, check the voice and choose Request and convert. Local Piper starts when EbookRequest delivers the EPUB.",
      ],
    ],
  },
  {
    id: "2026-12-23-seerr-native",
    version: "0.2.37-remix.265.1",
    date: "2026-12-26",
    title: ["Seerr et SeerrNG avec ou sans Plex", "Seerr and SeerrNG with or without Plex"],
    items: [
      [
        "Dans Sources > Gestion des demandes, ouvrez le guide de connexion. Choisissez Jellyfin émulé sans compte Plex ou utilisez votre compte Plex pour afficher les disponibilités avant toute demande. Remix vérifie le jeton auprès de Plex.tv et conserve cette validation pendant une minute au maximum.",
        "Open the connection guide in Sources > Request management. Use emulated Jellyfin without a Plex account or connect Plex to show availability before a request. Remix verifies the token with Plex.tv and caches validation for up to one minute.",
      ],
      [
        "Activez les bibliothèques Index Remix dans Seerr puis lancez un scan complet. Les scans récents de Jellyfin récupèrent ensuite les changements par lots de 12, même après un passage par Plex avec import actif et empreinte valide.",
        "Enable the Index Remix libraries in Seerr and run a full scan. Recent Jellyfin scans then pick up 12 changes at a time even after switching back from Plex with import enabled and a valid digest.",
      ],
      [
        "Remix réévalue l’index par lots après un changement de sources et conserve la VOSTFR en cache en attendant la VF. SeerrNG peut limiter la demande à certains épisodes. Pour chercher les titres manquants, activez les recherches automatiques et choisissez les sources d’indexation. La bibliothèque Demandes réunit les résultats avec ceux de SeerrCatalog. Votre configuration existante reste active.",
        "Remix rechecks the index in batches after source changes and keeps cached French-subtitled results while looking for French audio. SeerrNG can request individual episodes. To find missing titles, enable automatic searches and select indexing sources. The Demandes library combines results with SeerrCatalog. Your existing setup stays active.",
      ],
    ],
  },
  {
    id: "2026-12-23-ready-rows",
    version: "0.2.37-remix.264.1",
    date: "2026-12-23",
    title: ["Des rangées toutes prêtes à ajouter", "Ready-made rows to add"],
    items: [
      [
        "Dans « Modèles » (depuis Collections ou Écrans d’accueil), la section « Rangées à ajouter » propose un hommage à Clint Eastwood (69 films). La rangée s’ajoute à l’accueil sans remplacer les autres : choisissez son emplacement et son public, puis enregistrez.",
        "In “Layout templates” (from Collections or Home Screens), “Rows to add” offers a Clint Eastwood tribute (69 films). The row is added to the home screen without replacing the others: choose its position and audience, then save.",
      ],
    ],
  },
  {
    id: "2026-12-22-tmdb-changes-pagination",
    version: "0.2.37-remix.263.1",
    date: "2026-12-22",
    title: ["Reprise des mises à jour du catalogue TMDB", "TMDB catalogue updates resume"],
    items: [
      [
        "Si TMDB refuse une page au-delà de sa limite, Remix conserve les résultats accessibles et poursuit la synchronisation des jours suivants. Les reprises bloquées à la page 1001 repartent automatiquement. Les modifications inaccessibles peuvent laisser certaines fiches obsolètes.",
        "When TMDB rejects a page beyond its limit, Remix keeps the available changes and continues with subsequent days. Syncs stuck on page 1001 resume automatically. Some titles may remain out of date if changes are inaccessible.",
      ],
    ],
  },
  {
    id: "2026-12-21-french-filter-multi-quebec",
    version: "0.2.37-remix.258.1",
    date: "2026-12-21",
    title: [
      "Filtre français et releases MULTi québécoises",
      "French filter and Quebec MULTi releases",
    ],
    items: [
      [
        "Avec le filtre du catalogue en français, une release MULTi québécoise (MULTi.VFQ, MULTi.CA) ne fait plus passer un film quand seule la VFF est choisie. Elle compte toujours si la VFQ est cochée. Aucune action requise.",
        "With the French catalogue filter, a Quebec MULTi release (MULTi.VFQ, MULTi.CA) no longer lets a movie through when only VFF is selected. It still counts when VFQ is selected. No action required.",
      ],
    ],
  },
  {
    id: "2026-12-21-unified-libraries-workspace",
    version: "0.2.37-remix.256.1",
    date: "2026-12-21",
    title: ["Un espace commun pour les bibliothèques", "One workspace for all libraries"],
    items: [
      [
        "Bibliothèques rassemble maintenant les bibliothèques Ether, qui filtrent les sources, et les bibliothèques Remix, qui associent des collections aux applications publiées. Les réglages restent séparés pour conserver leurs fonctions respectives. Contenus > Toutes les bibliothèques ouvre ce nouvel espace.",
        "Libraries now brings together Ether libraries, which filter sources, and Remix libraries, which associate collections with published apps. Their settings remain separate so each keeps its purpose. Content > All libraries opens this workspace.",
      ],
    ],
  },
  {
    id: "2026-12-21-sfr-debrid-cache-hint",
    version: "0.2.37-remix.255.1",
    date: "2026-12-21",
    title: ["Indice de cache StreamFusion pour la lecture", "StreamFusion cache hint for playback"],
    items: [
      [
        "Les résultats StreamFusion Reborn lus depuis PostgreSQL indiquent maintenant les débrideurs susceptibles d'avoir déjà le fichier grâce aux entrées non expirées de debrid_cache. Cet état aide à choisir une release à qualité égale, mais le fournisseur vérifie toujours la lecture avant de servir le fichier.",
        "StreamFusion Reborn results read from PostgreSQL now show which debrid providers may already have the file, using non-expired debrid_cache entries. This helps choose a release at equal quality, while the provider still verifies playback before serving the file.",
      ],
    ],
  },
  {
    id: "2026-12-21-search-index-startup",
    version: "0.2.37-remix.254.1",
    date: "2026-12-21",
    title: ["Démarrage fiable de la recherche", "Reliable search startup"],
    items: [
      [
        "Sur SQLite, le démarrage ne dépend plus des statistiques parfois périmées de l'index des collections pour construire l'index de recherche des titres. Les grandes bases ne restent plus bloquées cinq minutes sur la préparation de la recherche.",
        "On SQLite, startup no longer depends on occasionally stale collection-index statistics to build the title search index. Large databases no longer remain blocked for five minutes while search is prepared.",
      ],
    ],
  },
  {
    id: "2026-12-21-plex-address-recovery",
    version: "0.2.37-remix.253.1",
    date: "2026-12-21",
    title: ["Récupération automatique de l'adresse Plex", "Automatic Plex address recovery"],
    items: [
      [
        "Si l'adresse enregistrée d'un Plex Media Server ne répond plus, Remix récupère automatiquement une autre adresse HTTPS publiée par Plex.tv pour le même serveur, la vérifie avec le jeton propriétaire et reprend la synchronisation. Aucune action requise tant qu'une adresse publiée reste accessible.",
        "If a saved Plex Media Server address stops responding, Remix automatically gets another HTTPS address published by Plex.tv for the same server, verifies it with the owner token, and resumes synchronization. No action is needed while a published address remains reachable.",
      ],
    ],
  },
  {
    id: "2026-12-21-plex-localized-guid",
    version: "0.2.37-remix.253.1",
    date: "2026-12-21",
    title: [
      "Visionnages Plex.tv et titres traduits",
      "Plex.tv watch history and translated titles",
    ],
    items: [
      [
        "Pour synchroniser les visionnages avec Plex.tv, Remix vérifie aussi le titre original et le titre anglais. Si le GUID manque, Remix attend au moins 15 minutes avant la prochaine recherche automatique. Dans Comptes connectés, cliquez sur Réessayer pour relancer les échecs sans réimporter l’historique.",
        "When syncing watch history with Plex.tv, Remix also checks the original and English titles. If the GUID is missing, Remix waits at least 15 minutes before the next automatic lookup. In Connected accounts, click Retry to resend failed changes without importing your history again.",
      ],
    ],
  },
  {
    id: "2026-12-21-local-video-index",
    version: "0.2.37-remix.252.1",
    date: "2026-12-21",
    title: ["Films et séries avec musique locale", "Movies and shows with local music"],
    items: [
      [
        "Avec une grande bibliothèque musicale locale, l’ouverture des films et séries pouvait dépasser le délai de 15 secondes sur SQLite. Remix recherche désormais les vidéos dans un index dédié. La mise à jour est automatique. Gardez vos dossiers et vos fichiers en place.",
        "With a large local music library, opening movies and shows could exceed the 15-second timeout on SQLite. Remix now uses a dedicated video index. The update is automatic. Keep your folders and files in place.",
      ],
    ],
  },
  {
    id: "2026-12-20-sources-roles",
    version: "0.2.37-remix.251.1",
    date: "2026-12-20",
    title: ["Sources et priorités plus claires", "Clearer sources and priorities"],
    items: [
      [
        "Dans Sources, « Où chercher » (Stremio, Alkodiques, StreamFusion Reborn, indexeurs) se distingue de « Qui lit » (débrideurs, Usenet), et chaque onglet dit par qui ses fichiers sont lus. Dans Lecture > Priorités, chaque étape se nomme par sa source, indique où elle cherche et ce qui lui manque, avec un lien vers le bon onglet.",
        "In Sources, “Where to look” (Stremio, Alkodiques, StreamFusion Reborn, indexers) is separate from “Who plays” (debrid, Usenet), and each tab says who plays its files. In Playback > Priorities, each step is named after its source and says where it searches and what it is missing, with a link to the right tab.",
      ],
    ],
  },
  {
    id: "2026-12-20-sfr-debrid-stage",
    version: "0.2.37-remix.250.1",
    date: "2026-12-20",
    title: ["Lecture de secours par StreamFusion", "StreamFusion fallback playback"],
    items: [
      [
        "Quand un fichier des Alkodiques est refusé à la lecture, Remix interroge désormais StreamFusion Reborn à l’étage « Torrents via débrideur » au lieu de s’arrêter sur ce seul fichier.",
        "When an Alkodiques file is refused at playback, Remix now queries StreamFusion Reborn at the “Torrents via debrid” stage instead of stopping at that single file.",
      ],
    ],
  },
  {
    id: "2026-12-20-sources-layout",
    version: "0.2.37-remix.249.1",
    date: "2026-12-20",
    title: ["Une page Sources plus lisible", "A clearer Sources page"],
    items: [
      [
        "Dans Sources, une navigation à gauche regroupe les sources par rôle. Une pastille verte indique une source active, une rouge une erreur. « Ajouter une source » se trouve en haut à droite et les indexeurs sont réunis sous un seul onglet. L’étage « Torrents via débrideur » de l’ordre rapide est aussi prêt avec StreamFusion lu par son API.",
        "In Sources, a left navigation groups sources by role. A green dot marks an active source, a red one an error. “Add a source” sits at the top right and indexers share a single tab. The “Torrents via debrid” stage of the quick order is also ready when StreamFusion is read through its API.",
      ],
    ],
  },
  {
    id: "2026-12-19-sfr-api",
    version: "0.2.37-remix.248.1",
    date: "2026-12-20",
    title: [
      "StreamFusion Reborn se lit par son API",
      "StreamFusion Reborn is read through its API",
    ],
    items: [
      [
        "Dans Sources > StreamFusion Reborn, renseignez l’adresse de l’API des torrents (StreamFusion 1.15.6 ou plus) et sa clé de lecture. Remix interroge StreamFusion au moment de lire, sans plafond de 200 résultats, et ne copie plus son catalogue. Les trackers privés et les torrents de provenance inconnue restent des options désactivées par défaut. L’ancienne lecture PostgreSQL est obsolète.",
        "In Sources > StreamFusion Reborn, enter the torrents API address (StreamFusion 1.15.6 or later) and its read key. Remix queries StreamFusion when you play, with no 200-result cap, and no longer copies its catalogue. Private trackers and torrents of unknown origin stay off by default. The old PostgreSQL reading is obsolete.",
      ],
      [
        "Dans Sources, chaque onglet affiche un point vert (source active) ou rouge (en erreur) quand son état est connu, et SeerrCatalog indique s’il est actif.",
        "In Sources, each tab shows a green (active source) or red (error) dot when its state is known, and SeerrCatalog shows whether it is active.",
      ],
    ],
  },
  {
    id: "2026-12-20-french-catalogue-index",
    version: "0.2.37-remix.247.1",
    date: "2026-12-20",
    title: ["Filtrage du catalogue en français", "French catalogue filtering"],
    items: [
      [
        "Sur SQLite, le filtre du catalogue en français vérifie plus vite les langues des releases. Le premier démarrage après la mise à jour peut prendre plus de temps pendant la reconstruction de l’index. Aucune réindexation des sources n’est nécessaire.",
        "On SQLite, the French catalogue filter checks release languages faster. The first startup after the update may take longer while the database index is rebuilt. You don’t need to reindex your sources.",
      ],
    ],
  },
  {
    id: "2026-12-20-plex-local-episodes",
    version: "0.2.37-remix.246.1",
    date: "2026-12-20",
    title: ["Ouverture des bibliothèques Plex", "Opening Plex libraries"],
    items: [
      [
        "Les grandes bibliothèques Plex s’ouvrent plus vite lorsque des épisodes locaux sont associés à des séries. Dès le démarrage, Remix tient compte des droits de chaque spectateur pour les pages et les totaux en cache. Aucun réglage supplémentaire n’est nécessaire.",
        "Large Plex libraries open faster when local episodes are linked to shows. Remix respects viewer permissions for cached pages and totals from startup. No configuration changes are needed.",
      ],
    ],
  },
  {
    id: "2026-12-19-remix-search",
    version: "0.2.37-remix.245.1",
    date: "2026-12-19",
    title: [
      "Retrouver les fonctions de Remix dans la recherche",
      "Find Remix features in console search",
    ],
    items: [
      [
        "Tapez Réparer pour ouvrir les serveurs Plex, puis cliquez sur Modifier pour le spectateur concerné. La fiche explique pourquoi le propriétaire est exclu. La recherche retrouve aussi AIOSources et les sous-onglets en français ou en anglais, même sans accents.",
        "Search for Repair to open Plex servers, then choose Change for the affected viewer. The panel explains why the owner is excluded. Search also finds AIOSources and subtabs in English or French, even without accents.",
      ],
    ],
  },
  {
    id: "2026-12-19-ebookrequest-demandes",
    version: "0.2.37-remix.243.1",
    date: "2026-12-19",
    title: ["Demander un ebook depuis Remix", "Request an ebook from Remix"],
    items: [
      [
        "Dans Contenus > Livres audio, recherchez un ebook ou saisissez son titre et son auteur. Confirmez l’envoi à EbookRequest, puis cliquez sur Actualiser mes demandes pour suivre son état. Piper est facultatif.",
        "In Content > Audiobooks, search for an ebook or enter its title and author. Confirm submission to EbookRequest, then click Refresh my requests to track its status. Piper is optional.",
      ],
    ],
  },
  {
    id: "2026-12-19-ether-041",
    version: "0.2.37-remix.242.1",
    date: "2026-12-19",
    title: ["Ether 0.4.1 dans Remix", "Ether 0.4.1 in Remix"],
    items: [
      [
        "Définissez une heure de coucher et une durée quotidienne de visionnage pour les profils enfants.",
        "Set a bedtime and a daily viewing limit for child profiles.",
      ],
      [
        "Dans Activité, filtrez l'historique pour consulter la durée moyenne des sessions et le taux de lecture complète.",
        "Filter playback history in Activity to see average session length and completion rate.",
      ],
      [
        "Les vérifications automatiques réutilisent les résultats en cache pour économiser les requêtes des indexeurs.",
        "Automatic checks reuse cached results to save indexer requests.",
      ],
    ],
  },
  {
    id: "2026-12-19-ebookrequest-piper",
    version: "0.2.37-remix.241.1",
    date: "2026-12-19",
    title: ["Convertir un EPUB depuis EbookRequest", "Convert an EPUB from EbookRequest"],
    items: [
      [
        "Dans Sources > Livres audio, connectez EbookRequest et activez Piper local. Dans la conversion audio, sélectionnez un EPUB joint à une demande terminée et lancez son import.",
        "Connect EbookRequest and enable local Piper in Sources > Audiobooks. In audio conversion, choose an EPUB attached to a completed request and start the import.",
      ],
    ],
  },
  {
    id: "2026-12-19-musique-artiste-isrc",
    version: "0.2.37-remix.240.1",
    date: "2026-12-19",
    title: ["Musique et identification des artistes", "Music and artist matching"],
    items: [
      [
        "Remix écarte un morceau si les deux artistes renseignés diffèrent après normalisation, même si les codes ISRC correspondent.",
        "Remix rejects a track if both artist names are present and differ after normalization, even when the ISRCs match.",
      ],
    ],
  },
  {
    id: "2026-12-19-indexation-passive",
    version: "0.2.37-remix.239.1",
    date: "2026-12-19",
    title: ["Indexation passive et AIOSources", "Passive indexing and AIOSources"],
    items: [
      [
        "Dans Indexation, suspendez les recherches automatiques par titre tout en gardant les imports. Ajoutez AIOSources via Torznab ou trouvez un addon sur StremioFR.",
        "In Indexing, pause automatic per-title searches while keeping imports. Add AIOSources via Torznab or find an addon on StremioFR.",
      ],
      [
        "Le parcours Mes sources, Mon catalogue et Ma lecture propose quatre profils personnalisables. Le profil Liens puis Usenet essaie les Alkodiques, Usenet, les torrents via débrideur, le client BitTorrent puis Seedstrem.",
        "My sources, My catalog and My playback offer four customizable profiles. Links then Usenet tries Alkodiques, Usenet, torrents through debrid, the BitTorrent client and finally Seedstrem.",
      ],
    ],
  },
  {
    id: "2026-12-19-plex-history-repair",
    version: "0.2.37-remix.238.1",
    date: "2026-12-19",
    title: ["Réparer les visionnages Plex par spectateur", "Repair Plex history per viewer"],
    items: [
      [
        "Dans la fiche de synchronisation Plex, le propriétaire peut examiner les lectures suspectes, choisir les titres à retirer et confirmer le spectateur. Remix sauvegarde chaque lecture avant le retrait et permet sa restauration tant que le titre reste inchangé.",
        "In Plex sync settings, the owner can review suspected imports, select titles and confirm the viewer. Remix backs up each play before removal and can restore it while the title remains unchanged.",
      ],
    ],
  },
  {
    id: "2026-12-18-remuxdb-cache-audio",
    version: "0.2.37-remix.237.1",
    date: "2026-12-18",
    title: ["Cache et langues audio de RemuxDB", "RemuxDB cache and audio languages"],
    items: [
      [
        "Dans Intégrations > RemuxDB, vous pouvez conserver les analyses sur disque et favoriser les sources avec une piste audio dans vos langues préférées. Les deux options sont indépendantes et désactivées par défaut.",
        "In Integrations > RemuxDB, you can keep analyses on disk and favor sources with audio in your preferred languages. Both options are independent and off by default.",
      ],
    ],
  },
  {
    id: "2026-12-18-packs-sfr-lecture-episode",
    version: "0.2.37-remix.236.1",
    date: "2026-12-18",
    title: [
      "Packs StreamFusion lisibles épisode par épisode",
      "StreamFusion packs play episode by episode",
    ],
    items: [
      [
        "Base StreamFusion Reborn : une série qui n’existe qu’en pack de la saison 1 se lit maintenant depuis chaque épisode. Le pack est proposé à la lecture et Ether choisit le fichier portant le bon numéro d’épisode. Les packs multi-saisons ou partiels restent écartés.",
        "StreamFusion Reborn database: a series that only exists as a season 1 pack now plays from each episode. The pack is offered for playback and Ether picks the file with the right episode number. Multi-season or partial packs stay excluded.",
      ],
    ],
  },
  {
    id: "2026-12-17-nuvio-connecter-apps",
    version: "0.2.37-remix.233.1",
    date: "2026-12-17",
    title: ["Nuvio dans Connecter des applications", "Nuvio in Connect apps"],
    items: [
      [
        "Profil d’un spectateur › Connexion et appareils › Accès et appareils : Nuvio rejoint Plex, Jellyfin et Stremio dans « Connecter des applications », avec son logo, son statut, le profil lié et un bouton Connecter ou Configurer. Il quitte « Comptes connectés ».",
        "Viewer profile › Sign-in & devices › Access & devices: Nuvio joins Plex, Jellyfin and Stremio in “Connect apps”, with its logo, status, linked profile and a Connect or Configure button. It leaves “Connected accounts”.",
      ],
      [
        "Le bouton ouvre un panneau latéral en trois sections : Connexion (liaison en deux étapes, profil, « Délier » confirmé), Synchronisation (état, dernier cycle, compteurs avec infobulle, interrupteurs Nuvio → Ether et Ether → Nuvio, récupération manuelle dans les paramètres avancés) et Installation de l’addon (type de lien et affichage Direct, Compact ou Détaillé en sélecteurs segmentés avec un seul aperçu, QR code à la demande).",
        "The button opens a side panel in three sections: Connection (two-step linking, profile, confirmed “Unlink”), Sync (state, last cycle, counters with a tooltip, Nuvio → Ether and Ether → Nuvio switches, manual fetch under advanced settings) and Add-on install (link type and Direct, Compact or Detailed display as segmented controls with a single preview, QR code on demand).",
      ],
    ],
  },
  {
    id: "2026-12-17-musique-plex-packs-sfr",
    version: "0.2.37-remix.231.1",
    date: "2026-12-17",
    title: [
      "Musique Plex, packs StreamFusion et stabilité",
      "Plex music, StreamFusion packs and stability",
    ],
    items: [
      [
        "Musique Plex : les titres d’un single ou d’un EP sont numérotés dans l’ordre au lieu d’afficher 0.",
        "Plex music: tracks of a single or EP are numbered in order instead of showing 0.",
      ],
      [
        "Page artiste dans Plex Web : « Artistes similaires » et « Dans le même esprit » s’affichent, et les titres populaires apparaissent au-dessus des albums.",
        "Artist page in Plex Web: “Similar artists” and “In the same spirit” are shown, and popular tracks appear above the albums.",
      ],
      [
        "Pour les artistes Deezer, la fiche affiche, selon les données disponibles, une biographie, des genres, un pays et une image de fond (Deezer, Wikipédia, Wikidata, MusicBrainz), gardés 24 heures. Chaque source est facultative.",
        "For Deezer artists, the page shows, depending on available data, a biography, genres, a country and a background image (Deezer, Wikipedia, Wikidata, MusicBrainz), cached for 24 hours. Each source is optional.",
      ],
      [
        "Plexamp sur Mac : la photo ronde de l’artiste s’affiche de nouveau.",
        "Plexamp on Mac: the round artist photo shows up again.",
      ],
      [
        "Avec Deezer Premium et une ARL active, activez PSE_MUSIC_OPENDEEZER_FLAC (désactivé par défaut) pour demander le FLAC. Plexamp annonce alors le format défini par PSE_MUSIC_QUALITY, même si OpenDeezer revient au MP3 quand le FLAC est indisponible.",
        "With Deezer Premium and an active ARL, enable PSE_MUSIC_OPENDEEZER_FLAC (off by default) to request FLAC. Plexamp then reports the format set by PSE_MUSIC_QUALITY, even when OpenDeezer falls back to MP3 because FLAC is unavailable.",
      ],
      [
        "Base StreamFusion Reborn : une série qui n’existe qu’en pack de la seule saison 1 est désormais indexée, comme l’annonce la documentation. Les packs multi-saisons ou partiels restent écartés, et chaque épisode lit le bon fichier du pack.",
        "StreamFusion Reborn database: a series that only exists as a season 1 pack is now indexed, as the documentation says. Multi-season or partial packs stay excluded, and each episode plays the right file of the pack.",
      ],
      [
        "Correction d’un plantage qui redémarrait Ether quand la lecture d’une liste de plugin échouait.",
        "Fixed a crash that restarted Ether when reading a plugin list failed.",
      ],
    ],
  },
  {
    id: "2026-12-16-jeton-plex-spectateur",
    version: "0.2.37-remix.230.1",
    date: "2026-12-16",
    title: ["Synchronisation des visionnages Plex", "Plex watch history sync"],
    items: [
      [
        "Modèles : « Famille » s’installe en quelques clics, avec ses bibliothèques, ses rangées, un accueil pour les adultes et un autre pour le profil enfant de votre choix. Aucun droit n’est modifié. Vos propres configurations s’exportent de la même façon.",
        "Templates: “Famille” installs in a few clicks, with its libraries, its rows, one home screen for adults and another for the kids profile you pick. No permission is changed. Your own setups export the same way.",
      ],
      [
        "Les rangées de l’Accueil dans les applications Plex se chargent plus vite : l’Accueil n’est plus recalculé pour chaque rangée.",
        "Home rows load faster in Plex apps: Home is no longer recomputed for every row.",
      ],
      [
        "Il n’y a plus de jeton Plex à coller pour chaque personne : Ether récupère son accès auprès de plex.tv. Si le serveur ne lui est pas partagé, un lien « Se connecter avec Plex » suffit.",
        "There is no Plex token to paste for each person any more: Ether gets their access from plex.tv. If the server is not shared with them, a “Sign in with Plex” link is enough.",
      ],
      [
        "Un serveur Plex lié s’ajoute avec « Se connecter avec Plex » : on choisit le serveur dans la liste, l’adresse se remplit. La saisie du jeton reste dans les options avancées.",
        "A linked Plex server is added with “Sign in with Plex”: pick the server from the list and the address is filled in. Entering a token remains under the advanced options.",
      ],
      [
        "Quand le serveur Plex refuse l’adresse d’Ether (pare-feu, reverse proxy, CrowdSec), la console le dit et les essais s’espacent.",
        "When the Plex server refuses Ether’s address (firewall, reverse proxy, CrowdSec), the console says so and retries slow down.",
      ],
      [
        "Si une association existante utilise le jeton d’un autre compte, l’envoi vers Plex et l’import complet sont coupés pour cette personne. Les historiques déjà importés ne sont pas modifiés.",
        "If an existing mapping uses another account’s token, sending to Plex and full imports are turned off for that person. History already imported is left unchanged.",
      ],
    ],
  },
  {
    id: "2026-12-16-lecture-plex-alldebrid",
    version: "0.2.37-remix.229.1",
    date: "2026-12-16",
    title: ["Lecture Plex avec AllDebrid", "Plex playback with AllDebrid"],
    items: [
      [
        "Corrige le message « Not available yet. » qui pouvait s’afficher au lancement d’un titre disponible uniquement via AllDebrid.",
        "Fixes the “Not available yet.” message that could appear when starting a title available only through AllDebrid.",
      ],
      [
        "Un déblocage AllDebrid réservé à la lecture n’est plus signalé comme une panne du compte.",
        "An AllDebrid unlock reserved for playback is no longer reported as an account failure.",
      ],
    ],
  },
  {
    id: "2026-12-16-modeles-disposition",
    version: "0.2.37-remix.228.1",
    date: "2026-12-16",
    title: ["Modèles de disposition", "Layout templates"],
    items: [
      [
        "Un bouton « Modèles » ouvre le même panneau depuis les écrans d’accueil, les bibliothèques, les collections et la fiche d’un profil : choisissez les éléments à enregistrer, puis appliquez à tout le monde ou à certains profils.",
        "A “Templates” button opens the same panel from home screens, libraries, collections and a profile page: choose what to save, then apply to everyone or to selected profiles.",
      ],
      [
        "Chaque application montre d’abord un aperçu et peut être annulée depuis l’historique. Les profils, les droits, les sources et les bibliothèques masquées ne sont pas modifiés.",
        "Every application shows a preview first and can be undone from the history. Profiles, permissions, sources and hidden libraries are left unchanged.",
      ],
      [
        "Un modèle s’exporte en fichier et s’importe sur un autre serveur, avec correspondance des noms et recréation en un clic des collections à règles manquantes.",
        "A template exports to a file and imports on another server, with name matching and one-click recreation of missing rule-based collections.",
      ],
    ],
  },
  {
    id: "2026-12-16-rangees-profils-restreints",
    version: "0.2.37-remix.227.1",
    date: "2026-12-16",
    title: ["Rangées des profils restreints", "Rows for restricted profiles"],
    items: [
      [
        "Un profil limité à des bibliothèques à règles voit de nouveau les rangées de collection, réduites aux titres de ses bibliothèques, dans les applications et dans l’aperçu des écrans d’accueil.",
        "A profile limited to rule-based libraries sees collection rows again, reduced to the titles of its libraries, in the apps and in the home screen preview.",
      ],
    ],
  },
  {
    id: "2026-12-15-themes-coherence",
    version: "0.2.37-remix.225.1",
    date: "2026-12-15",
    title: ["Cohérence des bibliothèques à thème", "Themed library consistency"],
    items: [
      [
        "Une bibliothèque à thème n’ouvre que les titres de son type, son onglet Collections reste réduit à ses rangées (même paginé), et un échec de lecture des collections ne vide plus les thèmes.",
        "A themed library only opens titles of its own type, its Collections tab stays limited to its rows (even when paged), and a collection read failure no longer empties the themes.",
      ],
    ],
  },
  {
    id: "2026-12-15-droits-cartes",
    version: "0.2.37-remix.224.1",
    date: "2026-12-15",
    title: ["Droits des cartes de collection", "Collection card permissions"],
    items: [
      [
        "Une carte de collection (et sa page) n’apparaît plus à un spectateur qui n’a pas accès à l’un des dossiers locaux de la collection, et le droit d’accès à une bibliothèque personnalisée se relit à jour après une révocation.",
        "A collection card (and its page) no longer appears to a viewer without access to one of the collection’s local folders, and custom library access is read fresh after a revocation.",
      ],
    ],
  },
  {
    id: "2026-12-15-collections-limite",
    version: "0.2.37-remix.223.1",
    date: "2026-12-15",
    title: ["Limite des collections", "Collection limits"],
    items: [
      [
        "Remix filtre les titres avant d’appliquer la rotation et la limite de la collection. Une rangée limitée à quatre titres en affiche deux si seuls deux titres remplissent les critères.",
        "Remix filters titles before applying collection rotation and limits. A row capped at four titles shows two if only two qualify.",
      ],
    ],
  },
  {
    id: "2026-12-15-migrations-collections",
    version: "0.2.37-remix.222.1",
    date: "2026-12-15",
    title: ["Migrations des collections", "Collection migrations"],
    items: [
      [
        "Une installation neuve dispose de la file de reconstruction des collections, qui lui manquait.",
        "A new installation now has the collection rebuild queue it used to lack.",
      ],
      [
        "Une base issue d’Ether officiel ou d’un ancien Remix se met à niveau sans erreur, et les collections masquées le restent.",
        "A database coming from official Ether or an older Remix upgrades without error, and hidden collections stay hidden.",
      ],
    ],
  },
  {
    id: "2026-12-14-alkodiques-fichiers",
    version: "0.2.37-remix.221.1",
    date: "2026-12-14",
    title: ["Noms de fichiers Alkodiques", "Alkodiques filenames"],
    items: [
      [
        "Remix reconnaît les séries comme 1923, les années d’édition et les numéros d’épisode comme 05E08 ou S02E05MULTi. Les fichiers concernés sont réexaminés automatiquement.",
        "Remix recognises shows like 1923, edition years and episode labels such as 05E08 or S02E05MULTi. Affected files are checked again automatically.",
      ],
      [
        "Pour les films, Remix distingue les canaux audio collés au codec, comme 5.1x265, d’un numéro d’épisode.",
        "For movies, Remix distinguishes audio channels joined to the codec, such as 5.1x265, from episode numbers.",
      ],
    ],
  },
  {
    id: "2026-12-14-alkodiques-homonymes",
    version: "0.2.37-remix.220.1",
    date: "2026-12-14",
    title: ["Films homonymes dans Alkodiques", "Alkodiques movies with the same title"],
    items: [
      [
        "Après un import, Remix vérifie à nouveau les films qui portent le même titre à un an d’intervalle et écarte les fichiers ambigus.",
        "After an import, Remix rechecks movies that share a title one year apart and excludes ambiguous files.",
      ],
    ],
  },
  {
    id: "2026-12-14-alkodiques",
    version: "0.2.37-remix.219.1",
    date: "2026-12-14",
    title: ["Fiches et épisodes Alkodiques", "Alkodiques titles and episodes"],
    items: [
      [
        "Dans Sources → Alkodiques, activez l’import des fiches manquantes pour compléter le catalogue sans masquer vos autres sources.",
        "Under Sources → Alkodiques, enable missing title imports to complete your catalogue while keeping other sources visible.",
      ],
      [
        "Remix reconnaît les numéros de saison et d’épisode écrits en français et vérifie l’année de la saison. Pour les films, un an d’écart est admis sous conditions.",
        "Remix recognises French season and episode labels and checks season years. Movies can match across a one-year gap under specific conditions.",
      ],
    ],
  },
  {
    id: "2026-12-14-plexamp",
    version: "0.2.37-remix.218.1",
    date: "2026-12-14",
    title: ["Files de lecture Plexamp", "Plexamp play queues"],
    items: [
      [
        "Les files utilisent des identifiants compatibles avec Plexamp. La forme d’onde reste plate faute de mesures audio.",
        "Queue items now use Plexamp-compatible IDs. The waveform stays flat because audio measurements are unavailable.",
      ],
      [
        "Avec OpenDeezer ou Audius seuls, les pistes distantes sont annoncées en MP3. OpenDeezer conserve aussi le dernier bloc du flux.",
        "Remote tracks are marked as MP3 when only OpenDeezer or Audius is enabled. OpenDeezer also keeps the final stream block.",
      ],
    ],
  },
  {
    id: "2026-12-14-ether-040-local",
    version: "0.2.37-remix.217.1",
    date: "2026-12-14",
    title: ["Dossiers locaux et collections favorites", "Local folders and favourite collections"],
    items: [
      [
        "Dans Bibliothèques, ajoutez vos dossiers de films, séries ou vidéos personnelles. Ether 0.4.0 conserve les titres au catalogue si un disque est déconnecté.",
        "Add movie, TV or personal video folders under Libraries. Ether 0.4.0 keeps titles in the catalogue when a drive goes offline.",
      ],
      [
        "Marquez vos collections favorites pour les retrouver dans la console. Chaque compte a sa propre sélection.",
        "Mark favourite collections to find them in the console. Each account has its own selection.",
      ],
      [
        "Les profils limités à des bibliothèques personnalisées peuvent reprendre les titres autorisés sans ouvrir les sections générales.",
        "Profiles limited to custom libraries can resume allowed titles without access to the main sections.",
      ],
      [
        "Plex demande les résumés et accroches dans la langue du catalogue. Les anciennes fiches se renouvellent à la consultation.",
        "Plex requests summaries and taglines in the catalogue language. Existing entries refresh when opened.",
      ],
    ],
  },
  {
    id: "2026-12-14-alldebrid-playback",
    version: "0.2.37-remix.216.1",
    date: "2026-12-14",
    title: ["AllDebrid attend la lecture", "AllDebrid waits for playback"],
    items: [
      [
        "Parcourez les fiches sans débloquer de lien AllDebrid. Remix attend la lecture, regroupe les demandes simultanées pour un même lien et espace les appels par compte. La page des débrideurs indique combien de liens ont été générés, utilisés ou abandonnés.",
        "Browse details without unlocking AllDebrid links. Remix waits for playback, combines concurrent requests for the same link and spaces API calls per account. The debrid page shows generated, used and abandoned links.",
      ],
    ],
  },
  {
    id: "2026-12-13-plex-watched-library-import",
    version: "0.2.37-remix.215.1",
    date: "2026-12-13",
    title: ["Import Plex des marques vues", "Plex watched library import"],
    items: [
      [
        "L'import complet Plex lit aussi les films et épisodes marqués vus dans la bibliothèque, même sans historique de lecture. Relancez l'import pour compléter un ancien transfert. Le parcours reprend après interruption et respecte les changements locaux plus récents ; les marques sans date ne créent pas de faux visionnages. Un autre compte que le propriétaire nécessite son propre jeton Plex pour ce parcours.",
        "Full Plex imports also read watched movies and episodes from the library, even without playback history. Run the import again to complete an older transfer. Paging resumes after interruption and preserves newer local changes; undated marks do not fabricate viewings. A non-owner account needs its own Plex token for this scan.",
      ],
    ],
  },
  {
    id: "2026-12-12-jackett-source-discovery",
    version: "0.2.37-remix.214.1",
    date: "2026-12-12",
    title: ["Retrouver et ajouter Jackett ou NZBHydra2", "Find and add Jackett or NZBHydra2"],
    items: [
      [
        "La recherche de réglages retrouve les indexeurs par Jackett, NZBHydra2 ou Prowlarr. Sources > Indexeurs propose des boutons dédiés : un tracker Jackett en Torznab, une instance NZBHydra2 en Newznab ou l'import Prowlarr. Les mêmes choix sont visibles dans Ajouter une source. Jackett reste un ajout par tracker avec URL et clé API, sans import automatique.",
        "Settings search finds indexers by Jackett, NZBHydra2 or Prowlarr. Sources > Indexers offers dedicated buttons: a Jackett tracker using Torznab, a NZBHydra2 instance using Newznab or Prowlarr import. The same choices appear in Add a source. Jackett still requires each tracker's URL and API key, without automatic import.",
      ],
    ],
  },
  {
    id: "2026-12-12-epub-tts-worker",
    version: "0.2.37-remix.213.2",
    date: "2026-12-12",
    title: ["Conversion EPUB en audio", "EPUB to audio conversion"],
    items: [
      [
        "Installez et activez Piper local depuis Sources > Livres audio : moteur privé et voix téléchargés par Remix, sans Docker supplémentaire. Le mode serveur externe reste disponible avec un Compose prêt à adapter. Conversion progressive, reprise, priorité par chapitre, préécoute et export M4B dans Contenus, Lecture et Activité.",
        "Install and enable local Piper under Sources > Audiobooks: Remix downloads the private engine and voices without another Docker container. External server mode remains available with a Compose template. Progressive conversion, resume, chapter priority, preview and M4B export are available in Content, Playback and Activity.",
      ],
      [
        "Piper fonctionne sur CPU ; Kokoro est optionnel. Les API distantes exigent l'activation dans la stack, un consentement pour le texte et des plafonds estimatifs configurés. La synchronisation du texte suit les segments, pas chaque mot.",
        "Piper runs on CPU; Kokoro is optional. Remote APIs require stack activation, text consent and configured estimated budgets. Text synchronization follows segments, not individual words.",
      ],
    ],
  },
  {
    id: "2026-12-12-native-audiobook-reader",
    version: "0.2.37-remix.212.1",
    date: "2026-12-12",
    title: ["Lecteur de livres audio", "Audiobook player"],
    items: [
      [
        "Les fiches de livres audio disposent d'un lecteur web avec reprise par livre et utilisateur, parties, marque-pages, vitesse mémorisée, minuterie et recul à la reprise. Les chapitres M4B sont proposés après analyse du fichier.",
        "Audiobook entries offer a web player with per-book and viewer resume, parts, bookmarks, remembered speed, sleep timer and resume rewind. M4B chapters are offered after probing the file.",
      ],
      [
        "Sources > Livres audio explique les sources facultatives du plugin et le passage des indexeurs par Jackett/Prowlarr. Les suggestions utilisent auteurs, narrateurs, genres et historique du lecteur.",
        "Sources > Audiobooks explains optional plugin sources and indexer access through Jackett/Prowlarr. Suggestions use authors, narrators, genres and player history.",
      ],
    ],
  },
  {
    id: "2026-12-12-ether-imported-rows-timeouts",
    version: "0.2.37-remix.211.2",
    date: "2026-12-12",
    title: ["Migration des rangées et tendances", "Imported rows and trends"],
    items: [
      [
        "Les rangées automatiques importées depuis Ether 0.3.32 sont adaptées aux sources de Remix pour débloquer le Jukebox et les modifications de pages. Les identifiants, la visibilité et les variantes utilisateur sont conservés.",
        "Automatic rows imported from Ether 0.3.32 are adapted to Remix sources to unblock Jukebox creation and page edits. IDs, visibility and viewer overrides are preserved.",
      ],
      [
        "Chaque liste de tendances dispose d'un délai limité. Une source en échec n'est pas réessayée pendant la même reconstruction, afin de laisser la personnalisation utiliser les candidats locaux.",
        "Each trend list has a bounded timeout. A failed source is not retried during the same rebuild, allowing personalization to use local candidates.",
      ],
    ],
  },
  {
    id: "2026-12-12-audiobook-paths-activity",
    version: "0.2.37-remix.210.2",
    date: "2026-12-12",
    title: ["Parcours et suivi des livres audio", "Audiobook paths and activity"],
    items: [
      [
        "Contenus > Livres audio réunit vos bibliothèques et trois choix indépendants : streaming, demandes de téléchargement et dossiers locaux. La recherche en bibliothèque peut compléter les fiches via le plugin. Les parcours désactivés sont bloqués côté serveur, sans supprimer les fichiers ni les reprises.",
        "Content > Audiobooks brings together your libraries and three independent choices: streaming, download requests and local folders. Library search can discover more metadata through the plugin. Disabled paths are blocked server-side without deleting files or resume positions.",
      ],
      [
        "Les nouvelles lectures portent la mention Livre audio dans En cours et Historique. Écoutes ajoute les compteurs et le classement des livres / chapitres, avec les filtres par période et utilisateur. Les anciennes lignes sans type de média ne sont pas reclassées.",
        "New plays are labelled Audiobook in Now Playing and History. Listening adds book / chapter counts and rankings with period and viewer filters. Older rows without a media class are not reclassified.",
      ],
    ],
  },
  {
    id: "2026-12-12-local-audiobook-metadata",
    version: "0.2.37-remix.209.1",
    date: "2026-12-12",
    title: ["Métadonnées des livres audio locaux", "Local audiobook metadata"],
    items: [
      [
        "Audnexus peut identifier une édition française et compléter les fichiers locaux depuis Contenus > Livres audio. L'option est désactivée par défaut. Les correspondances incertaines demandent une vérification manuelle ; les fichiers et reprises restent inchangés.",
        "Audnexus can identify a French edition and enrich local files from Content > Audiobooks. Off by default. Uncertain matches require manual verification; files and resume positions remain unchanged.",
      ],
    ],
  },
  {
    id: "2026-12-12-anime-explicit-mappings",
    version: "0.2.37-remix.208.1",
    date: "2026-12-12",
    title: ["Correspondances détaillées des animés", "Detailed anime episode mappings"],
    items: [
      [
        "Une option dans Contenus > Animes exploite les règles par épisode du cache Anime-Lists existant. Les correspondances ambiguës ou regroupant plusieurs épisodes sont refusées. Un diagnostic ciblé est disponible en mode Expert.",
        "An option in Content > Anime uses per-episode rules from the existing Anime-Lists cache. Ambiguous and combined episodes are rejected. Expert mode provides targeted diagnostics.",
      ],
    ],
  },
  {
    id: "2026-12-10-collection-migration-origins",
    version: "0.2.37-remix.207.1",
    date: "2026-12-10",
    title: ["Portraits musicaux et collections", "Music portraits and collections"],
    items: [
      [
        "Les portraits d’artistes s’affichent dans les clients Subsonic qui demandent l’image avec l’identifiant de l’artiste, notamment Naviamp. Les identifiants de portrait existants et les droits d’accès sont conservés.",
        "Artist portraits work in Subsonic clients that request images using artist IDs, including Naviamp. Existing portrait IDs and access controls are preserved.",
      ],
      [
        "Réparation automatique de la colonne origins_json manquante après migration depuis Ether. Les membres et leurs droits sont conservés ; la reconstruction des collections peut reprendre.",
        "Automatically repair a missing origins_json column after migrating from Ether. Existing members and access flags are preserved so collection rebuilds can resume.",
      ],
      [
        "Les erreurs de personnalisation précisent l’étape en échec et la durée du calcul pour faciliter le diagnostic des timeouts.",
        "Personalization failures identify the failing stage and build duration to help diagnose timeouts.",
      ],
    ],
  },
  {
    id: "2026-12-09-subsonic-radio-sonic",
    version: "0.2.37-remix.205.1",
    date: "2026-12-09",
    title: ["Radio Internet et Sonic", "Internet radio and Sonic"],
    items: [
      [
        "Les clients Subsonic peuvent gérer des stations radio persistantes, séparées par spectateur. Les flux sont ouverts directement par le client.",
        "Subsonic clients can manage persistent radio stations isolated per viewer. Streams are opened directly by the client.",
      ],
      [
        "Similarité sonore et chemins OpenSubsonic via AudioMuse pour les morceaux locaux analysés et autorisés. Extension annoncée après vérification ; aucune analyse ni installation automatique.",
        "OpenSubsonic audio similarity and paths through AudioMuse for analysed, accessible local tracks. Capability is advertised after verification; no automatic analysis or installation.",
      ],
    ],
  },
  {
    id: "2026-12-09-multiple-music-access",
    version: "0.2.37-remix.204.1",
    date: "2026-12-09",
    title: ["Vos accès musicaux", "Your music credentials"],
    items: [
      [
        "Plusieurs identifiants Subsonic nommés par spectateur, mots de passe consultables et copiables par l’administrateur, révocation individuelle. Même gestion dans Applications et Contenus > Musique ; les accès existants sont conservés.",
        "Multiple named Subsonic credentials per viewer, passwords the administrator can reveal and copy, and individual revocation. Shared management in Apps and Content > Music; existing credentials are preserved.",
      ],
    ],
  },
  {
    id: "2026-12-08-ether-migration",
    version: "0.2.37-remix.203.1",
    date: "2026-12-08",
    title: ["Migration depuis Ether", "Migration from Ether"],
    items: [
      [
        "Correction du blocage failure_json lors de la migration depuis Ether. Les réglages des plugins et les chaînes IPTV sont conservés ; les champs propres à Remix sont ajoutés sans réinitialiser la base.",
        "Fix failure_json blocking migration from Ether. Plugin settings and IPTV channels are preserved; Remix fields are added without resetting the database.",
      ],
    ],
  },
  {
    id: "2026-12-08-libnup-native",
    version: "0.2.37-remix.202.1",
    date: "2026-12-08",
    title: ["Libnup natif", "Native Libnup"],
    items: [
      [
        "Compte Libnup facultatif pour BitTorrent, Usenet et DDL : suivi persistant, stockage, quotas et lecture API native, Stremio ou hybride. Désactivé par défaut.",
        "Optional Libnup account for BitTorrent, Usenet and DDL: persistent jobs, storage, quotas and native API, Stremio or hybrid playback. Disabled by default.",
      ],
      [
        "Prowlarr, Jackett et NZBHydra2 restent les indexeurs. Remix récupère le fichier sélectionné avant son envoi à Libnup. Conservation par défaut, protections et journal des suppressions.",
        "Prowlarr, Jackett and NZBHydra2 remain the indexers. Remix retrieves the selected file before uploading it to Libnup. Keep by default, protections and deletion log.",
      ],
    ],
  },
  {
    id: "2026-12-07-eclipse-http-compatibility",
    version: "0.2.37-remix.201.1",
    date: "2026-12-07",
    title: ["Compatibilité HTTP des addons Eclipse", "Eclipse addon HTTP compatibility"],
    items: [
      [
        "Les appels aux manifestes, recherches et résolutions de flux Eclipse utilisent l'identifiant HTTP standard de Go pour éviter les refus liés à l'ancien identifiant personnalisé sur certains hébergements. Les réglages de proxy et de réseau sont conservés.",
        "Eclipse manifest, search and stream-resolution requests use Go's standard HTTP identifier to avoid rejections caused by the former custom identifier on some hosts. Proxy and network settings are preserved.",
      ],
    ],
  },
  {
    id: "2026-12-07-activity-source-provider",
    version: "0.2.37-remix.200.1",
    date: "2026-12-07",
    title: ["Source et débrideur des lectures", "Playback source and debrid service"],
    items: [
      [
        "Activité > En cours et Historique indiquent la source sélectionnée et le débrideur utilisé lorsqu’il est connu, pour les vidéos et les écoutes musicales. La provenance musicale est conservée à partir des flux ouverts avec succès ; les anciennes écoutes sans information affichent une source inconnue.",
        "Activity > Now playing and History show the selected source and the debrid service used when known, for video and music. Music provenance is saved from successfully opened streams; older listens without this information show an unknown source.",
      ],
    ],
  },
  {
    id: "2026-12-07-alko-episode-numbering",
    version: "0.2.37-remix.199.1",
    date: "2026-12-07",
    title: ["Plus d'épisodes Alkodiques retenus", "More Alkodiques episodes retained"],
    items: [
      [
        "Quand StreamFusion indique que l'épisode a été identifié par son titre ou par une numérotation alternative, ce numéro l'emporte sur celui écrit dans le nom du fichier. Nécessite une version de StreamFusion qui transmet cette information ; sinon rien ne change. La première synchronisation après la mise à jour relit tout le catalogue.",
        "When StreamFusion reports that an episode was identified by its title or an alternative numbering, that number prevails over the one in the filename. Requires a StreamFusion version that sends this information; otherwise nothing changes. The first sync after updating re-reads the whole catalog.",
      ],
    ],
  },
  {
    id: "2026-12-06-subsense-search",
    version: "0.2.37-remix.198.1",
    date: "2026-12-06",
    title: ["Recherche de sous-titres avec SubSense", "Subtitle search with SubSense"],
    items: [
      [
        "Lecture > Sous-titres propose SubSense pour rechercher des sous-titres existants. Configurez l'instance publique ou votre serveur, puis ajoutez votre manifeste personnel. SubMaker conserve ses fonctions de préparation et de traduction.",
        "Playback > Subtitles offers SubSense to search existing subtitles. Configure the public instance or your server, then add your personal manifest. SubMaker retains its preparation and translation features.",
      ],
      [
        "Le lien Hydranos et son fork sont regroupés sous la description des clients BitTorrent.",
        "Hydranos and its fork are linked below the BitTorrent clients description.",
      ],
    ],
  },
  {
    id: "2026-12-06-upstream-254",
    version: "0.2.37-remix.197.1",
    date: "2026-12-06",
    title: ["Mise à jour du moteur Ether", "Ether engine update"],
    items: [
      [
        "Les évolutions du moteur Ether sont intégrées avec les sources, bibliothèques et réglages Remix. Les collections désactivées et leurs restrictions de spectateurs sont conservées lors de la migration.",
        "Ether engine updates are integrated with Remix sources, libraries and settings. Disabled collections and viewer restrictions are preserved during migration.",
      ],
      [
        "Les sources FTP et XDCC restent compatibles avec la préparation des flux. Les avertissements de configuration conduisent aux réglages concernés dans la navigation Remix.",
        "FTP and XDCC sources retain stream preparation compatibility. Configuration warnings lead to the relevant settings in Remix navigation.",
      ],
      [
        "La restauration des sauvegardes prend en charge les tables d’audit Remix. Les tâches d’arrière-plan s’arrêtent avant la fermeture de la base.",
        "Backup restoration supports Remix audit tables. Background workers stop before the database closes.",
      ],
    ],
  },
  {
    id: "2026-12-06-alldebrid-ip-domain",
    version: "0.2.37-remix.196.1",
    date: "2026-12-06",
    title: ["AllDebrid : IP reçue par le domaine API", "AllDebrid: IP received by the API domain"],
    items: [
      [
        "L’historique conserve l’IP renvoyée par le diagnostic du domaine API AllDebrid via la route utilisée, avec son heure. Les refus rapprochés conservent la mesure horodatée au lieu de la remplacer par une IP non mesurée. Les échecs précisent leur cause ; une sonde externe de secours reste explicitement distinguée.",
        "History retains the IP returned by the AllDebrid API domain diagnostic through the selected route, with its timestamp. Closely spaced refusals retain that observation instead of replacing it with an unavailable result. Failures report their cause; external fallback remains explicitly distinguished.",
      ],
    ],
  },
  {
    id: "2026-12-06-proxy-diagnostic-alldebrid",
    version: "0.2.37-remix.195.1",
    date: "2026-12-06",
    title: [
      "AllDebrid : IP de sortie et diagnostic proxy",
      "AllDebrid: exit IP and proxy diagnostics",
    ],
    items: [
      [
        "Le test réseau exige d’enregistrer les réglages et distingue la sonde IP générale de la connexion AllDebrid. Les routes de chaque compte affichent la priorité du proxy du compte, de MediaFlow ou du proxy global, ainsi que l’exclusion du débridage. Un ancien résultat disparaît dès une modification. Lors d’un refus NO_SERVER, l’historique conserve aussi l’IP de sortie mesurée sur la route API, son horodatage et la route utilisée, ou indique que la mesure a échoué.",
        "The network test requires saved settings and distinguishes the general IP probe from AllDebrid connectivity. Each account shows account-proxy, MediaFlow or global-proxy priority, including excluded debrid traffic. Editing clears previous results. For NO_SERVER refusals, history also retains the exit IP measured on the API route, its timestamp and route, or reports that measurement was unavailable.",
      ],
    ],
  },
  {
    id: "2026-12-06-hydranos-client",
    version: "0.2.37-remix.194.1",
    date: "2026-12-06",
    title: ["Hydranos dans les clients BitTorrent", "Hydranos in BitTorrent clients"],
    items: [
      [
        "Hydranos est proposé dans Sources > Clients BitTorrent, pour les trois emplacements, avec clé d’API ou identifiants administrateur. Les liens vers le projet officiel et le fork Aerya précisent les ajouts du fork : client spoofing et passerelle vers des Gluetun existants par moteur. Les fichiers doivent rester accessibles à Remix pour la lecture.",
        "Hydranos is available under Sources > BitTorrent clients in all three slots, with an API key or admin credentials. Links to the official project and Aerya’s fork explain the fork additions: client spoofing and a gateway to existing Gluetun instances per engine. Files must remain accessible to Remix for playback.",
      ],
    ],
  },
  {
    id: "2026-12-06-alkodiques-tmdb-vf",
    version: "0.2.37-remix.193.1",
    date: "2026-12-06",
    title: ["Alkodiques : rapprochement et VF", "Alkodiques: association and French audio"],
    items: [
      [
        "La source Alkodiques garantit la VF, même sans mention dans le nom. Le TMDB fourni permet le rapprochement des titres traduits ou sans année ; les contradictions et contrôles de lecture restent actifs. La console distingue les fichiers retenus, en attente et rejetés avec leur motif. Les anciens rejets sont réévalués à la prochaine synchronisation.",
        "Alkodiques guarantees French audio even without filename tags. The supplied TMDB ID allows translated or yearless titles; contradiction and playback checks remain active. The console distinguishes retained, pending and rejected files with reasons. Previous rejections are reconsidered on the next sync.",
      ],
    ],
  },
  {
    id: "2026-12-05-addic7ed-account",
    version: "0.2.37-remix.192.1",
    date: "2026-12-05",
    title: ["Sous-titres de séries avec Addic7ed", "TV subtitles with Addic7ed"],
    items: [
      [
        "Dans Intégrations > Addic7ed, renseignez le cookie de votre session ouverte dans le navigateur, puis testez et activez le fournisseur. Les épisodes sont filtrés par langue et version. Le cookie est chiffré côté serveur et doit être remplacé à expiration ; les limites du compte sont respectées. Films non pris en charge.",
        "Under Integrations > Addic7ed, enter the cookie from your signed-in browser session, then test and enable the provider. Episodes are filtered by language and release. The cookie is encrypted on the server and must be replaced when it expires; account limits are respected. Movies are not supported.",
      ],
    ],
  },
  {
    id: "2026-12-05-setup-alkodiques",
    version: "0.2.37-remix.191.1",
    date: "2026-12-05",
    title: ["Alkodiques dès la première installation", "Alkodiques from the first setup"],
    items: [
      [
        "À l’étape Sources de la première configuration, un choix Alkodiques demande la clé AllDebrid, l’adresse et la clé de lecture StreamFusion, puis teste les deux. Aucun indexeur n’est demandé.",
        "On the Sources step of the first setup, an Alkodiques choice asks for the AllDebrid key and the StreamFusion address and read key, then tests both. No indexer is required.",
      ],
      [
        "Choisir Alkodiques limite les films et les séries aux Alkodiques, recherche comprise, garde le filtre français si cette langue est choisie et désactive la recherche automatique de releases.",
        "Choosing Alkodiques limits movies and shows to Alkodiques, search included, keeps the French filter when French is chosen and turns automatic release search off.",
      ],
      [
        "Avec Alkodiques, un résumé remplace les étapes Indexeurs, Cache et Catalogue, et la progression de la première synchronisation s’affiche à la fin.",
        "With Alkodiques, a summary replaces the Indexers, Cache and Catalogue steps, and the first synchronisation progress is shown at the end.",
      ],
      [
        "Une première installation propose désormais le français. Choisir le français règle aussi les fiches, la région, l’audio et les sous-titres.",
        "A first install now proposes French. Choosing French also sets metadata, region, audio and subtitles.",
      ],
      [
        "En rouvrant la configuration, Alkodiques reste proposé. Le choisir désactive les autres sources après confirmation, sans les supprimer ; choisir une autre source le désactive.",
        "When setup is reopened, Alkodiques stays available. Choosing it turns other sources off after confirmation without deleting them; choosing another source turns it off.",
      ],
      [
        "Le proxy du compte debrid peut être réglé pendant la configuration.",
        "The debrid account proxy can be set during setup.",
      ],
    ],
  },
  {
    id: "2026-12-05-shelfmark-acquisition",
    version: "0.2.37-remix.190.1",
    date: "2026-12-05",
    title: ["Livres audio : ReadMeABook ou Shelfmark", "Audiobooks: ReadMeABook or Shelfmark"],
    items: [
      [
        "Shelfmark est disponible comme alternative à ReadMeABook dans Sources > Livres audio. Recherchez des fiches françaises et envoyez une demande ; le choix de la release reste dans Shelfmark.",
        "Shelfmark is available as an alternative to ReadMeABook under Sources > Audiobooks. Search French records and submit a request; release selection stays in Shelfmark.",
      ],
    ],
  },
  {
    id: "2026-12-05-readmeabook-acquisition",
    version: "0.2.37-remix.189.1",
    date: "2026-12-05",
    title: ["Livres audio et demandes ReadMeABook", "Audiobooks and ReadMeABook requests"],
    items: [
      [
        "Dans Sources > Livres audio, connectez ReadMeABook, cherchez des éditions françaises et envoyez une demande explicite. Le jeton reste côté serveur ; les demandes identiques ne sont pas renvoyées.",
        "Under Sources > Audiobooks, connect ReadMeABook, search French editions and explicitly submit a request. Tokens stay on the server; identical requests are not sent twice.",
      ],
    ],
  },
  {
    id: "2026-12-05-local-audiobooks",
    version: "0.2.37-remix.188.1",
    date: "2026-12-05",
    title: ["Importer vos livres audio", "Import your audiobooks"],
    items: [
      [
        "Dans Sources, ajoutez un dossier de type Livres audio. Les M4B et fichiers audio sont regroupés par dossier, avec des parties ordonnées et une reprise par fichier. Les droits de partage du dossier restent appliqués.",
        "In Sources, add an Audiobooks folder. M4B and audio files are grouped by directory, with ordered parts and per-file resume. Folder sharing permissions still apply.",
      ],
      [
        "La bibliothèque reste séparée de la musique : albums et pistes dans Plex, livres audio dans Jellyfin.",
        "The library stays separate from music: albums and tracks in Plex, audiobooks in Jellyfin.",
      ],
    ],
  },
  {
    id: "2026-12-05-audiobook-clients",
    version: "0.2.37-remix.187.1",
    date: "2026-12-05",
    title: ["Livres audio dans Plex et Jellyfin", "Audiobooks in Plex and Jellyfin"],
    items: [
      [
        "Les bibliothèques de livres audio des plugins apparaissent dans Plex sous forme d'albums et de pistes. Jellyfin conserve le type livre audio. La reprise reste activée pour les pistes parlées.",
        "Plugin audiobook libraries appear in Plex as albums and tracks. Jellyfin keeps the audiobook type. Spoken tracks retain resume support.",
      ],
    ],
  },
  {
    id: "2026-12-05-music-client-lyrics",
    version: "0.2.37-remix.186.1",
    date: "2026-12-05",
    title: ["Paroles dans les clients musicaux", "Lyrics in music clients"],
    items: [
      [
        "Feishin et les clients OpenSubsonic/Jellyfin compatibles affichent les paroles simples ou synchronisées disponibles sur LRCLIB. Ouvrez le panneau des paroles ; dans Feishin, sélectionnez les paroles du serveur si nécessaire.",
        "Feishin and compatible OpenSubsonic/Jellyfin clients display plain or synchronized lyrics available on LRCLIB. Open the lyrics panel; in Feishin, select server lyrics if needed.",
      ],
      [
        "La recherche à la demande transmet les métadonnées du morceau, sans fichier audio ni compte. Les réponses et absences sont mises en cache ; les paroles manquantes ne bloquent pas la musique.",
        "On-demand lookup sends track metadata, without audio files or account details. Results and misses are cached; missing lyrics never block music playback.",
      ],
    ],
  },
  {
    id: "2026-12-05-search-off-whole-collection",
    version: "0.2.37-remix.185.1",
    date: "2026-12-05",
    title: ["Désactivation de la recherche plus complète", "More complete search disabling"],
    items: [
      [
        "Désactiver la recherche d’une collection vaut pour tous ses titres, même avec une rotation, une limite d’affichage ou une collection désactivée. Les relectures après reconstruction sont espacées.",
        "Disabling search for a collection now covers all its titles, even with rotation, a display limit or a disabled collection. Re-reads after rebuilds are spaced out.",
      ],
    ],
  },
  {
    id: "2026-12-04-library-title-sources",
    version: "0.2.37-remix.184.1",
    date: "2026-12-04",
    title: ["Sources des titres par bibliothèque", "Title sources per library"],
    items: [
      [
        "Dans les réglages d’une bibliothèque Ether, choisissez de suivre le réglage global, de ne montrer que les titres Alkodiques ou de montrer toutes les sources. Ce choix concerne la grille et les rangées recommandées ; l’accueil et la recherche suivent le réglage global.",
        "In an Ether library’s settings, choose to follow the global setting, show Alkodiques titles only or show all sources. This applies to the grid and recommended rows; Home and search follow the global setting.",
      ],
      [
        "Option « toutes langues » par bibliothèque : les titres sans version française y apparaissent. Une confirmation explique les effets sur la recherche de releases ; limite de 20 000 titres.",
        "Per-library “all languages” option: titles without a French version show there. A confirmation explains the effects on release search; limited to 20,000 titles.",
      ],
      [
        "Onglet Indexation : les bibliothèques en toutes langues et la liste paginée des titres que l’option ajoute.",
        "Indexing tab: all-languages libraries and the paginated list of titles the option adds.",
      ],
      [
        "Sur ces bibliothèques : niveau de priorité, « chercher maintenant », actualiser. La recherche se désactive aussi par collection ou bibliothèque dans l’onglet Indexation.",
        "On those libraries: priority level, search now, refresh. Search can also be turned off per collection or library in the Indexing tab.",
      ],
      [
        "Dans l’onglet Indexation, cochez des lignes ou toutes pour les désactiver, les activer, les prioriser, les chercher ou les actualiser ensemble.",
        "In the Indexing tab, tick some rows or all of them to disable, enable, prioritize, search or refresh them together.",
      ],
    ],
  },
  {
    id: "2026-12-04-alkodiques-only",
    version: "0.2.37-remix.183.1",
    date: "2026-12-04",
    title: ["Films et séries : uniquement les Alkodiques", "Movies and shows: Alkodiques only"],
    items: [
      [
        "Un réglage par type, désactivé par défaut, limite les bibliothèques (hors bibliothèques Remix), l’accueil, les collections, les recommandations et, au choix, la recherche aux titres Alkodiques. Les fiches manquantes sont importées en arrière-plan, avec leur avancement dans la console.",
        "A per-type setting, off by default, limits libraries (Remix libraries excepted), Home, collections, recommendations and optionally search to Alkodiques titles. Missing metadata is imported in the background, with progress shown in the console.",
      ],
    ],
  },
  {
    id: "2026-12-03-full-alkodiques-library",
    version: "0.2.37-remix.182.1",
    date: "2026-12-03",
    title: ["Catalogue Alkodiques intégral", "Full Alkodiques catalogue"],
    items: [
      [
        "Une bibliothèque Remix peut afficher tous les titres Alkodiques reconnus localement, sans dépendre des 5 000 titres d’une collection. Ses collections deviennent des recommandations facultatives. Films, séries, règles de visibilité et droits des spectateurs restent pris en compte dans Plex, Jellyfin et Stremio.",
        "A Remix library can display every locally recognized Alkodiques title, independently of the 5,000-title collection cap. Its collections become optional recommendations. Movies, shows, visibility rules and viewer permissions remain supported in Plex, Jellyfin and Stremio.",
      ],
    ],
  },
  {
    id: "2026-12-02-vela-ether-compatibility",
    version: "0.2.37-remix.181.1",
    date: "2026-12-02",
    title: ["Installation du client web Vela", "Vela web client installation"],
    items: [
      [
        "Vela vérifie la compatibilité du client web avec la version d’Ether intégrée à Remix, ce qui rétablit l’installation du client compatible.",
        "Vela checks web client compatibility against the Ether version integrated into Remix, restoring installation of the compatible client.",
      ],
    ],
  },
  {
    id: "2026-12-01-alko-sfr-priorities",
    version: "0.2.37-remix.180.1",
    date: "2026-12-01",
    title: [
      "Alkodiques : découvertes SFR et priorités",
      "Alkodiques: SFR discoveries and priorities",
    ],
    items: [
      [
        "Les bibliothèques Alkodiques incluent aussi les fichiers acceptés par la recherche SFR. Les titres encore sans Alkodique restent prioritaires pour la recherche de fond, tout en respectant les autres règles de visibilité.",
        "Alkodiques libraries also include files accepted from SFR searches. Titles without an Alkodique remain prioritized for background search while respecting other visibility rules.",
      ],
    ],
  },
  {
    id: "2026-12-01-pre-source-proxy",
    version: "0.2.37-remix.179.1",
    date: "2026-12-01",
    title: ["Une sortie réseau par source PRE", "A network route per PRE source"],
    items: [
      [
        "Chaque source PRE ajoutée choisit le réglage global, une connexion directe, son propre proxy HTTP/HTTPS/SOCKS5 ou relais MediaFlow. Les nouvelles sources sont proposées en direct ; les sources existantes conservent leur choix global. Test et lectures automatiques respectent ce choix, sans repli direct en cas d’échec. L’interface indique quelle sortie est utilisée et les identifiants restent masqués.",
        "Each added PRE source chooses the global setting, a direct connection, its own HTTP/HTTPS/SOCKS5 proxy or MediaFlow relay. New sources default to direct access; existing sources retain global routing. Tests and automatic reads follow this choice without direct fallback on failure. The interface explains the route and credentials stay masked.",
      ],
    ],
  },
  {
    id: "2026-12-01-alko-libraries-and-background-work",
    version: "0.2.37-remix.178.1",
    date: "2026-12-01",
    title: [
      "Bibliothèques Alkodiques et traitements de fond",
      "Alkodiques libraries and background work",
    ],
    items: [
      [
        "Une bibliothèque Remix peut afficher seulement les titres Alkodiques acceptés lors de la dernière synchronisation. Une série apparaît dès qu’un épisode est disponible ; SFR vérifie les liens.",
        "A Remix library can show only accepted Alkodiques titles from the latest synchronization. A show appears when one episode is available; SFR checks links.",
      ],
      [
        "Modifier uniquement les réglages de recherche de fond préserve les caches de lecture. Le recalcul du catalogue lisible traite les titres par petits lots ; l’invalidation des sources ne s’exécute plus deux fois.",
        "Changes limited to background-search settings preserve playback caches. Playable catalogue recalculation processes titles in small batches; source invalidation no longer runs twice.",
      ],
    ],
  },
  {
    id: "2026-12-01-rss-per-feed-proxy",
    version: "0.2.37-remix.177.1",
    date: "2026-12-01",
    title: ["Un proxy au choix pour chaque flux RSS", "Choose a proxy for each RSS feed"],
    items: [
      [
        "Chaque flux RSS peut utiliser la sortie globale, une connexion directe, un proxy HTTP/HTTPS/SOCKS5 ou un relais MediaFlow. Le test, les actualisations et les liens NZB retenus respectent ce choix, sans repli direct si le proxy échoue. Adresse et identifiants sont chiffrés et masqués après enregistrement.",
        "Each RSS feed can use global routing, a direct connection, an HTTP/HTTPS/SOCKS5 proxy or a MediaFlow relay. Tests, refreshes and retained NZB links follow this choice, without direct fallback if the proxy fails. Addresses and credentials are encrypted and masked after saving.",
      ],
    ],
  },
  {
    id: "2026-12-01-upstream-sync",
    version: "0.2.37-remix.176.1",
    date: "2026-12-01",
    title: ["Navigation et compatibilité Ether", "Ether navigation and compatibility"],
    items: [
      [
        "Plex limite le rendu aux cartes demandées et regroupe les lectures de métadonnées. Les mises à jour du catalogue SQLite utilisent des lots bornés.",
        "Plex renders only requested cards and batches metadata reads. SQLite catalogue updates use bounded batches.",
      ],
      [
        "Les thèmes, droits de partage, flux RSS, sources musicales et réglages d’affiches Remix sont conservés avec les améliorations Ether. Les mutations Jellyfin/Scrob utilisent désormais la route commune.",
        "Remix themes, sharing permissions, RSS feeds, music sources and poster settings are preserved alongside Ether improvements. Jellyfin/Scrob mutations now use the shared route.",
      ],
    ],
  },
  {
    id: "2026-12-01-rss-remix-menu",
    version: "0.2.37-remix.175.1",
    date: "2026-12-01",
    title: ["Catalogues RSS dans Remix", "RSS catalogues in Remix"],
    items: [
      [
        "Catalogues RSS est aussi accessible dans le menu Remix, en mode simple et expert. Les deux raccourcis ouvrent les mêmes catalogues. Le guide précise comment utiliser une API qui renvoie du RSS et protéger sa sortie réseau.",
        "RSS catalogues is also available in the Remix menu, in simple and expert mode. Both shortcuts open the same catalogues. The guide explains RSS-compatible APIs and network routing.",
      ],
    ],
  },
  {
    id: "2026-12-01-quick-history-context",
    version: "0.2.37-remix.174.1",
    date: "2026-12-01",
    title: ["Historique des recherches rapides", "Quick search history"],
    items: [
      [
        "En configuration rapide, History distingue les préchauffages des demandes de lecture et conserve le spectateur, l’appareil et les limites de qualité. Son enregistrement utilise la même file bornée que le mode avancé, même après annulation de la demande.",
        "In quick setup, History distinguishes warm-ups from playback requests and retains the viewer, device and quality limits. Persistence uses the same bounded queue as advanced mode, even after request cancellation.",
      ],
    ],
  },
  {
    id: "2026-12-01-reference-prune-on-change",
    version: "0.2.37-remix.173.1",
    date: "2026-12-01",
    title: ["Moins de CPU pour les références", "Less CPU for references"],
    items: [
      [
        "Le nettoyage des références hors critères ne relit plus tout le catalogue toutes les 15 minutes : il n’a lieu qu’au démarrage et quand les profils qualité, leurs collections, les exceptions de langue ou les filtres changent. Les gros catalogues n’ont plus de pointes de CPU régulières ; la durée de chaque nettoyage est journalisée.",
        "Pruning references that no longer match your criteria no longer rescans the whole catalogue every 15 minutes: it runs at startup and when quality profiles, their collections, language exceptions or filters change. Large catalogues no longer get regular CPU spikes; each pass logs its duration.",
      ],
    ],
  },
  {
    id: "2026-12-01-music-explorer",
    version: "0.2.37-remix.172.1",
    date: "2026-12-01",
    title: ["Explorer la musique et lire une discographie", "Explore music and play an artist"],
    items: [
      [
        "Contenus → Musique → Explorer la musique : genres, tendances, tops par pays, nouveautés et recherche libre, indépendamment de vos écoutes. Parcourez les pochettes, prévisualisez les titres et créez une playlist personnelle pour votre client musical. Si le flux de nouveautés Deezer est vide, des playlists de nouveautés sont proposées avec une explication.",
        "Content → Music → Explore music: genres, charts by country, new releases and search, independent of your listening history. Browse covers, preview tracks and create a personal playlist for your music client. An empty Deezer release feed explicitly falls back to new-release playlists.",
      ],
      [
        "La lecture d’un artiste dans Feishin réutilise le cache des albums et regroupe les demandes identiques. Les requêtes Deezer sont espacées ; en cas de quota atteint, Remix indique de patienter une minute au lieu de multiplier les appels.",
        "Artist playback in Feishin reuses cached albums and coalesces identical requests. Deezer calls are paced; quota errors ask you to wait one minute instead of multiplying requests.",
      ],
    ],
  },
  {
    id: "2026-12-01-rss-scroll-and-test",
    version: "0.2.37-remix.171.1",
    date: "2026-12-01",
    title: [
      "Catalogues RSS : défilement et test des flux",
      "RSS catalogues: scrolling and feed tests",
    ],
    items: [
      [
        "Le formulaire RSS défile correctement, même avec plusieurs sources. Tester les flux RSS, Enregistrer et Fermer restent accessibles en bas. Testez chaque flux ou tous les flux avant d’enregistrer : titres identifiés, avertissements et erreurs sont affichés par source, sans créer de catalogue ni télécharger de média.",
        "The RSS form scrolls correctly, even with multiple sources. Test RSS feeds, Save and Close remain accessible at the bottom. Test one or all feeds before saving: identified titles, warnings and errors appear for each source, without creating a catalogue or downloading media.",
      ],
    ],
  },
  {
    id: "2026-12-01-plex-categories-count",
    version: "0.2.37-remix.170.1",
    date: "2026-12-01",
    title: ["Catégories visibles dans Plex", "Visible categories in Plex"],
    items: [
      [
        "Les onglets Catégories annoncent désormais le total des genres et respectent la pagination. Les clients Plex récents, dont Plex pour Linux, ne présentent plus une liste remplie comme une bibliothèque vide.",
        "Categories tabs now report the total genre count and respect pagination. Recent Plex clients, including Plex for Linux, no longer present a populated list as an empty library.",
      ],
    ],
  },
  {
    id: "2026-12-01-rss-collections",
    version: "0.2.37-remix.169.1",
    date: "2026-12-01",
    title: ["Vos catalogues de nouveautés par RSS", "Your RSS discovery catalogues"],
    items: [
      [
        "Dans le nouveau menu Catalogues RSS : donnez un nom à votre catalogue et ajoutez un ou plusieurs flux de releases. Films et séries sont réunis sans doublons, dans l’ordre des dernières publications du flux.",
        "In the new RSS catalogues menu: name your catalogue and add one or more release feeds. Films and series are merged without duplicates, ordered by the latest feed publications.",
      ],
      [
        "Créez des bibliothèques Films/Séries nommables et des lignes dans leurs recommandations ou sur l’accueil, sans gérer de collections. La lecture utilise vos sources habituelles ; les liens NZB/torrent reconnus dans le RSS sont des candidats supplémentaires, soumis aux mêmes filtres.",
        "Create named movie/TV libraries and rows in their recommendations or Home, without managing collections. Playback uses your usual sources; recognised RSS NZB/torrent links are additional candidates subject to the same filters.",
      ],
      [
        "Les URL des flux sont chiffrées à l’enregistrement. L’actualisation ne télécharge aucun média ; un flux en panne conserve le dernier catalogue réussi. L’affichage exact dépend du client utilisé.",
        "Feed URLs are encrypted when saved. Refreshing never downloads media; a failed feed preserves the last successful catalogue. Exact presentation depends on your client.",
      ],
    ],
  },
  {
    id: "2026-12-01-remix-library-visibility",
    version: "0.2.37-remix.168.1",
    date: "2026-12-01",
    title: [
      "Choisir les contenus visibles de chaque bibliothèque Remix",
      "Choose visible content in each Remix library",
    ],
    items: [
      [
        "Dans l’éditeur d’une bibliothèque Remix, Contenus visibles permet d’afficher ou masquer des titres selon les critères du catalogue, avec règles ordonnées et aperçu des compteurs. Le filtre reste propre à cette bibliothèque dans Plex, Jellyfin et les catalogues Stremio ; collections d’origine, autres bibliothèques et contrôle parental sont conservés.",
        "In a Remix library editor, Visible content adds ordered show/hide rules using catalogue criteria, with a count preview. Rules stay local to that library in Plex, Jellyfin and Stremio catalogues; source collections, other libraries and parental controls are preserved.",
      ],
    ],
  },
  {
    id: "2026-11-28-plezy-no-release",
    version: "0.2.37-remix.163.1",
    date: "2026-11-29",
    title: ["Plezy : moins de recherches inutiles", "Plezy: fewer useless searches"],
    items: [
      [
        "Quand aucune release n’existe pour un épisode (souvent un spécial), Plezy ne relance plus une recherche à chaque nouvel affichage de sa fiche ou de la page de la série. History n’affiche plus ces fausses lectures en échec. Lancer réellement l’épisode le recherche toujours.",
        "When no release exists for an episode (often a special), Plezy no longer triggers a search each time its detail or the show page is shown again. History no longer lists these false failed plays. Actually playing the episode still searches for it.",
      ],
    ],
  },
  {
    id: "2026-11-29-alko-exact-size",
    version: "0.2.37-remix.162.1",
    date: "2026-11-29",
    title: [
      "Alkodiques sans MediaInfo : taille exacte",
      "Alkodiques without MediaInfo: exact size",
    ],
    items: [
      [
        "Un fichier Alkodique ajouté sans MediaInfo n’est plus refusé « corrupt article or media data » à cause de sa taille arrondie dans le catalogue : la taille exacte renvoyée par AllDebrid au déverrouillage du lien la remplace, sans appel en plus. Un écart plus grand que l’arrondi garde le contrôle d’intégrité. Un lien déjà en cache se corrige à son renouvellement (6 h au plus).",
        "An Alkodiques file added without MediaInfo is no longer refused as “corrupt article or media data” because of its rounded catalogue size: the exact size AllDebrid returns when unlocking the link replaces it, with no extra call. A gap larger than the rounding keeps the integrity check. A link already cached is corrected when it is renewed (6 h at most).",
      ],
    ],
  },
  {
    id: "2026-11-28-empty-version-slots",
    version: "0.2.37-remix.161.1",
    date: "2026-11-28",
    title: [
      "« Lire la version » : versions absentes signalées",
      "“Play version”: missing versions shown as such",
    ],
    items: [
      [
        "Quand un titre a moins de releases que d’emplacements prévus dans « Lire la version », les lignes en trop ne s’appellent plus « Same-quality version 1 » ou « Other version 2 » avec un débit inventé : une fois la recherche terminée, elles indiquent « Pas d’autre version ». Le menu garde ses lignes et leur ordre ; en choisir une lance la version Auto, comme avant.",
        "When a title has fewer releases than the slots planned in “Play version”, the extra rows are no longer called “Same-quality version 1” or “Other version 2” with an invented bitrate: once the search is done, they read “No other version”. The menu keeps its rows and their order; picking one plays the Auto version, as before.",
      ],
    ],
  },
  {
    id: "2026-11-28-final-episode-tag",
    version: "0.2.37-remix.160.1",
    date: "2026-11-28",
    title: ["Derniers épisodes tagués FiNAL", "Last episodes tagged FiNAL"],
    items: [
      [
        "Une release comme « Show.S03E08.FiNAL.MULTi.1080p » n’est plus rejetée pour « titre d’épisode différent » : le tag FiNAL n’est plus lu comme le titre de l’épisode. Un épisode dont le titre contient « Final » (« Final Destination ») est comparé comme avant.",
        "A release such as “Show.S03E08.FiNAL.MULTi.1080p” is no longer rejected for a different episode title: the FiNAL tag is no longer read as the episode title. An episode whose title contains “Final” (“Final Destination”) is compared as before.",
      ],
    ],
  },
  {
    id: "2026-11-27-alko-api",
    version: "0.2.37-remix.159.1",
    date: "2026-11-27",
    title: ["Alkodiques par l’API de StreamFusion", "Alkodiques through the StreamFusion API"],
    items: [
      [
        "Nouvelle source Sources → Alkodiques (API StreamFusion), désactivée par défaut : Remix lit les fichiers AllDebrid vérifiés de votre StreamFusion par son API en lecture seule (clé de la page /admin/alko-lecture), sans accès à PostgreSQL. Il garde une copie locale, tenue à jour par le journal des modifications, et la publie pour les titres de votre catalogue, tous les épisodes compris.",
        "New source Sources → Alkodiques (StreamFusion API), off by default: Remix reads your StreamFusion’s verified AllDebrid files through its read-only API (key from the /admin/alko-lecture page), with no PostgreSQL access. It keeps a local copy, updated from the change journal, and publishes it for the titles in your catalogue, every episode included.",
      ],
      [
        "La recherche à la lecture lit cette copie, sans appel réseau, et un seul déblocage de lien AllDebrid suffit. Le filtre FR / MULTi / VOSTFR sur le nom du fichier se règle. La clé et les liens sont chiffrés ou masqués, et jamais écrits dans les journaux. Quand la source est active, la lecture PostgreSQL des Alkodiques est ignorée.",
        "Playback search reads that copy, with no network call, and a single AllDebrid link unlock is enough. The FR / MULTi / VOSTFR filter on the file name is configurable. The key and links are encrypted or masked, and never written to logs. When the source is active, the PostgreSQL reading of Alkodiques is ignored.",
      ],
      [
        "La lecture complète du catalogue (380 000 fichiers) est 7 fois plus rapide : environ 1,4 s par page de 1 000 fichiers au lieu de 10 à 19 s, soit une dizaine de minutes au lieu de deux heures (quelques minutes de plus quand le catalogue « lisible uniquement » est activé). La purge des références périmées ne balaie plus toute la bibliothèque à chaque titre, et le nettoyage des anciennes lignes PostgreSQL ainsi que le rafraîchissement des observations se font par petites tranches, sans bloquer l’écriture dans la base.",
        "The full catalogue read (380,000 files) is 7 times faster: about 1.4 s per page of 1,000 files instead of 10 to 19 s, around ten minutes instead of two hours. Purging expired references no longer sweeps the whole library for every title, and cleaning up the old PostgreSQL rows and refreshing observations are done in small slices, without blocking writes to the database.",
      ],
    ],
  },
  {
    id: "2026-11-24-guided-setup",
    version: "0.2.37-remix.158.1",
    date: "2026-11-27",
    title: [
      "Un assistant pour composer votre configuration",
      "An assistant to build your configuration",
    ],
    items: [
      [
        "Un addon Stremio n’a plus besoin de deux copies de l’URL du proxy : le bloc « Proxy de l’addon · requêtes et lecture » remplit les deux. Les réglages séparés restent disponibles en mode avancé.",
        "A Stremio addon no longer needs two copies of the proxy URL: the “Addon proxy · requests and playback” block fills both. Separate settings remain available as an advanced option.",
      ],
      [
        "Le parcours rejoint la version stable avec Stremio/Nuvio, les exclusions des derniers ajouts Jellyfin/Emby et les découvertes musicales Digarr/AudioMuse. Les connexions et jetons se configurent dans leurs éditeurs ; les intentions ne les activent pas.",
        "The journey joins stable with Stremio/Nuvio, Jellyfin/Emby latest-item exclusions and Digarr/AudioMuse music discovery. Connections and tokens are configured in their editors; intentions do not enable them.",
      ],
      [
        "Le démarrage rapide devient un questionnaire en huit étapes : contenus, langues, découvertes, usages, sources, bibliothèques, affiches et récapitulatif. Les éditeurs utiles s’ouvrent dans un autre onglet ; les connexions restent à tester.",
        "Quick setup becomes an eight-step questionnaire: content, languages, discovery, usage, sources, libraries, artwork and review. Relevant editors open in another tab; connections still need testing.",
      ],
      [
        "Les réglages globaux proposés sont comparés avant application, avec avertissements sur les filtres cumulés, les pre et les sous-titres. Un changement concurrent impose un nouvel aperçu ; le dernier lot peut être réexaminé pour annulation pendant la session.",
        "Proposed global settings are compared before applying, with warnings about combined filters, pre announcements and subtitles. Concurrent changes require a fresh preview; the last batch can be reviewed for undo during the session.",
      ],
    ],
  },
  {
    id: "2026-11-27-digarr-discovery",
    version: "0.2.37-remix.156.1",
    date: "2026-11-27",
    title: ["Découvertes musicales Digarr", "Digarr music discovery"],
    items: [
      [
        "Playlists → Digarr : recommandations par spectateur avec un jeton personnel en lecture seule, recherche des albums correspondants et création de playlists personnelles. Connecteur facultatif ; la lecture dépend des sources musicales configurées.",
        "Playlists → Digarr: per-viewer recommendations with a personal read-only token, matching album search and personal playlist creation. Optional connector; playback depends on configured music sources.",
      ],
    ],
  },
  {
    id: "2026-11-27-upstream-plugin-libraries",
    version: "0.2.37-remix.154.1",
    date: "2026-11-27",
    title: ["Bibliothèques de plugins et synchronisation Ether", "Plugin libraries and Ether sync"],
    items: [
      [
        "Les plugins peuvent remplacer leurs bibliothèques après confirmation explicite. La synchronisation Ether préserve les réglages de rafraîchissement, les quotas et la cadence des plugins Remix.",
        "Plugins can replace their libraries after explicit confirmation. Ether sync preserves Remix plugin refresh settings, quotas and scheduling.",
      ],
      [
        "Jellyfin et Emby : la rangée À suivre respecte la série demandée, y compris pour les épisodes issus des plugins.",
        "Jellyfin and Emby: Next Up respects the requested series, including plugin episodes.",
      ],
    ],
  },
  {
    id: "2026-11-26-upstream-recommendations",
    version: "0.2.37-remix.153.1",
    date: "2026-11-26",
    title: ["Recommandations et synchronisation Ether", "Recommendations and Ether sync"],
    items: [
      [
        "Nuvio : chaque spectateur peut relier son profil Nuvio (Profil › Connexion et appareils › Accès et appareils › Connecter des applications). La reprise et l'historique se synchronisent dans les deux sens (toutes les 5 minutes, réglable), et le lien Stremio du spectateur s'installe dans Nuvio en un clic. L'addon Ether déclare aussi les ressources Stremio « player » et « library » : Nuvio TV (1.2.0-beta.2 ou plus) y signale la lecture, la liste de suivi et les titres vus.",
        "Nuvio: each viewer can link their Nuvio profile (Profile › Sign-in & devices › Access & devices › Connect apps). Resume points and history sync both ways (every 5 minutes, adjustable), and the viewer's Stremio link installs into Nuvio in one click. The Ether addon also declares the Stremio “player” and “library” resources: Nuvio TV (1.2.0-beta.2 or later) reports playback, watchlist and watched titles through them.",
      ],
      [
        "Stremio : deux liens au choix par profil. « Avec les catalogues du profil » publie aussi une rangée par collection des bibliothèques Remix accordées (contrôle parental et langue respectés) ; « Uniquement les fichiers » ne publie aucun catalogue et ne sert qu’à lire. Les liens déjà installés gagnent les catalogues Remix.",
        "Stremio: two links per profile. “With the profile's catalogues” also publishes one row per collection of the granted Remix libraries (parental controls and language respected); “Files only” publishes no catalogue and only serves playback. Already installed links gain the Remix catalogues.",
      ],
      [
        "Stremio et Nuvio : liste de versions réglée par lien. Dans Se connecter, choisissez l'affichage (Direct, Compact ou Détaillé) et le nombre de versions par qualité (4K, 1080p, 720p) : Ether propose le flux Auto puis les meilleures releases classées de chaque qualité, avec service débrideur, langues, taille, débit et indexeur. Ether lance la recherche avant de répondre. Les liens déjà installés ne changent pas.",
        "Stremio and Nuvio: version list set per link. Under Connect, pick the display (Direct, Compact or Detailed) and the number of versions per quality (4K, 1080p, 720p): Ether offers the Auto stream then the best ranked releases of each quality, with debrid service, languages, size, bitrate and indexer. Ether runs the search before answering. Already installed links do not change.",
      ],
      [
        "Lecture : les épisodes d'une série dont le titre finit par un nombre (ex. Blade Runner 2099) s'ouvrent ; le fichier n'est plus refusé comme « autre contenu ».",
        "Playback: episodes of a show whose title ends with a number (e.g. Blade Runner 2099) open; the file is no longer refused as “different content”.",
      ],
      [
        "Recherche : un titre qui finit par un nombre à quatre chiffres (ex. Blade Runner 2099) trouve de nouveau ses releases ; ce nombre n'est plus pris pour une année de sortie.",
        "Search: a title ending with a four-digit number (e.g. Blade Runner 2099) finds its releases again; that number is no longer taken for a release year.",
      ],
      [
        "Stremio et Nuvio : quand aucune source n'existe pour un titre (ex. film tout juste sorti en salle), la liste de flux reste vide au lieu de proposer une lecture qui reste bloquée en mise en mémoire tampon.",
        "Stremio and Nuvio: when no source exists for a title (e.g. a film just out in cinemas), the stream list stays empty instead of offering playback that stays stuck buffering.",
      ],
      [
        "Lecture : un profil limité aux bibliothèques Remix (ex. enfants) peut lire leurs titres dans Stremio, Nuvio et Jellyfin ; ils étaient visibles mais refusés (erreur 503).",
        "Playback: a viewer limited to Remix libraries (e.g. kids) can play their titles in Stremio, Nuvio and Jellyfin; they were visible but refused (503 error).",
      ],
      [
        "L’accueil et les rangées des bibliothèques se règlent dans Recommandations. Les anciens placements, modèles de disposition et droits d’accès sont conservés.",
        "Home and library rows are edited in Recommendations. Existing placements, layout templates and access restrictions are retained.",
      ],
      [
        "Les imports Xperience/Jukebox conservent leurs rangées ; les catalogues se synchronisent en arrière-plan avec leur compteur et leur limite.",
        "Xperience/Jukebox imports retain their rows; catalogue sync runs in the background with item counts and limits.",
      ],
    ],
  },
  {
    id: "2026-11-26-playable-rebuild",
    version: "0.2.37-remix.144.1",
    date: "2026-11-26",
    title: ["Recalcul fiable des gros catalogues", "Reliable large catalogue rebuilds"],
    items: [
      [
        "Les profils qualité disposent d’un délai de recalcul indépendant. Le catalogue lisible précédent reste disponible jusqu’à la publication complète ; une interruption ne laisse plus une table partiellement reconstruite.",
        "Quality profiles have an independent rebuild timeout. The previous playable catalogue remains available until the complete result is published; interruptions no longer leave a partially rebuilt table.",
      ],
    ],
  },
  {
    id: "2026-11-24-remix-media-logo",
    version: "0.2.37-remix.143.1",
    date: "2026-11-24",
    title: ["Le logo Remix-Media dans la console", "Remix-Media logo in the console"],
    items: [
      [
        "Le logo rejoint l’en-tête et le lien Remix du pied de menu. Le numéro de version ouvre le nouveau dépôt ; le crédit et le lien du projet originel Ether restent disponibles.",
        "The logo appears in the header and the Remix footer link. The version number opens the new repository; the original Ether project credit and link remain available.",
      ],
      [
        "Lire la version : le montage (Director’s Cut, Extended…) apparaît aussi dans le libellé de la version Auto et des alternatives, pas seulement dans les autres versions.",
        "Play version: the cut (Director’s Cut, Extended…) also appears in the Auto and alternative version labels, not only in other versions.",
      ],
      [
        "Jellyfin : des règles d'exclusion, éditées comme dans « Modifier la collection » (genre, pays, langue…), retirent des titres (ex. animation, documentaires, émissions) des derniers ajouts de Films et Séries ; un modèle par défaut est proposé.",
        "Jellyfin: exclusion rules, edited like “Edit collection” (genre, country, language…), remove titles (e.g. animation, documentaries, shows) from Movies and Shows latest additions; a default template is offered.",
      ],
    ],
  },
  {
    id: "2026-11-24-remix-media",
    version: "0.2.37-remix.138.1",
    date: "2026-11-24",
    title: ["Remix rejoint Remix-Media", "Remix moves to Remix-Media"],
    items: [
      [
        "Le dépôt GitHub rejoint l’organisation Remix-Media. Les installations Docker existantes peuvent garder ghcr.io/aerya/ether-remix : un miroir maintient cette adresse. La nouvelle adresse est ghcr.io/remix-media/ether-remix ; les volumes et réglages restent identiques.",
        "The GitHub repository moves to Remix-Media. Existing Docker installations may keep ghcr.io/aerya/ether-remix: a mirror maintains this address. The new address is ghcr.io/remix-media/ether-remix; volumes and settings stay the same.",
      ],
    ],
  },
  {
    id: "2026-11-24-music-flows",
    version: "0.2.37-remix.137.1",
    date: "2026-11-24",
    title: ["Playlists programmées et mixes personnels", "Scheduled playlists and personal mixes"],
    items: [
      [
        "Playlists → Programmées : mixes renouvelés, suivi Deezer/Spotify/ListenBrainz et AudioMuse facultatif pour une bibliothèque locale déjà analysée. Cadence par spectateur, actualisation manuelle et dernier contenu conservé en cas d’échec.",
        "Playlists → Scheduled: rotating mixes, followed Deezer/Spotify/ListenBrainz playlists and optional AudioMuse for an already analysed local library. Per-viewer intervals, manual refresh and previous contents preserved on failure.",
      ],
      [
        "Plex et Plezy : les écrans immédiats sont retirés. L’accueil et la vue Recommandé reviennent au cache d’Ether (rapide pendant 30 min, mis à jour en arrière-plan) ; le réglage PSE_INSTANT_SCREENS est désormais ignoré.",
        "Plex and Plezy: instant screens are removed. Home and the Recommended view return to Ether’s cache (fast for 30 min, refreshed in the background); the PSE_INSTANT_SCREENS setting is now ignored.",
      ],
    ],
  },
  {
    id: "2026-11-24-music-reliability",
    version: "0.2.37-remix.135.1",
    date: "2026-11-24",
    title: [
      "Correspondances musicales et playlists préservées",
      "Music matching and preserved playlists",
    ],
    items: [
      [
        "La musique refuse les correspondances fondées sur un nom partiel ou un sous-titre différent. Un ISRC identique ne contourne plus les contradictions de version, de titre ou de durée ; les anciennes correspondances en cache sont revérifiées.",
        "Music rejects matches based on partial names or different subtitles. A matching ISRC no longer overrides conflicting versions, titles or durations; cached matches are rechecked.",
      ],
      [
        "Une synchronisation Deezer, Last.fm ou ListenBrainz en erreur conserve les playlists précédentes du compte. Une panne de recherche n’est plus traitée comme un titre introuvable.",
        "A failed Deezer, Last.fm or ListenBrainz synchronization preserves the account’s previous playlists. Search outages are no longer treated as missing tracks.",
      ],
    ],
  },
  {
    id: "2026-11-24-amule-slskd",
    version: "0.2.37-remix.134.1",
    date: "2026-11-24",
    title: ["Connecteurs aMule et Soulseek", "aMule and Soulseek connectors"],
    items: [
      [
        "Sources → aMule et Soulseek (slskd), en mode Expert : recherche de films, épisodes et musique, téléchargement à la lecture, lecture des fichiers terminés et commandes manuelles. Désactivés par défaut ; services externes compatibles et dossier partagé requis.",
        "Sources → aMule and Soulseek (slskd), in Expert mode: movie, episode and music searches, downloads on playback, completed-file playback and manual controls. Disabled by default; compatible external services and a shared directory required.",
      ],
    ],
  },
  {
    id: "2026-11-23-upstream-0320",
    version: "0.2.37-remix.133.1",
    date: "2026-11-23",
    title: [
      "Synchronisation Ether et compatibilité Remix",
      "Ether synchronization and Remix compatibility",
    ],
    items: [
      [
        "Les évolutions Ether jusqu’à la révision du 23 novembre sont intégrées : bibliothèques et plugins, sélection des versions de lecture et console adaptée aux petits écrans.",
        "Ether changes through the November 23 revision are integrated: libraries and plugins, playback version selection and a console adapted to small screens.",
      ],
      [
        "Les bibliothèques à thème et la musique Remix conservent leurs autorisations. Les lignes de l’accueil Plex restent issues de la sélection d’accueil et sont réparties par type de bibliothèque.",
        "Remix theme libraries and music retain their access controls. Plex Home rows still follow the Home selection and are partitioned by library media type.",
      ],
      [
        "Les migrations déjà appliquées par Remix sont conservées. Les nouveautés amont utilisent des numéros distincts ; les réglages de rafraîchissement des addons et les origines des collections sont préservés.",
        "Previously applied Remix migrations are retained. Incoming changes use separate numbers; addon refresh settings and collection origins are preserved.",
      ],
    ],
  },
  {
    id: "2026-11-23-instant-screens-continue",
    version: "0.2.37-remix.132.1",
    date: "2026-11-23",
    title: [
      "Écrans Plex immédiats, listes légères et « Continuer à regarder » complet",
      "Instant Plex screens, light lists and a complete Continue Watching",
    ],
    items: [
      [
        "Sur Plex et Plezy, l’accueil et la vue Recommandé des bibliothèques s’affichent tout de suite : la dernière version construite est servie, puis mise à jour en arrière-plan, y compris juste après un visionnage. Un spectateur restreint ou un changement de droits attend toujours un écran à jour. Réglage « Écrans immédiats » (PSE_INSTANT_SCREENS), actif par défaut.",
        "On Plex and Plezy, Home and the libraries’ Recommended view show at once: the last built version is served, then updated in the background, including right after a viewing. A restricted viewer or a change of rights always waits for an up-to-date screen. Setting “Instant screens” (PSE_INSTANT_SCREENS), on by default.",
      ],
      [
        "Les bibliothèques, rangées et collections n’affichent plus que ce qui est déjà en base : aucune fiche TMDB complétée, aucune écriture du catalogue et aucun préchauffage debrid pendant le défilement. Les détails ne partent qu’à l’ouverture d’une fiche ou à la lecture (réglage Listes légères, actif par défaut).",
        "Libraries, rows and collections now only show what is already stored: no TMDB detail fetched, no catalogue write and no debrid warm-up while browsing. Details load only when a title is opened or played (Light lists setting, on by default).",
      ],
      [
        "« Continuer à regarder » liste toutes les séries en cours, sans plafond, et s’affiche instantanément : l’épisode suivant de chaque série est calculé à l’avance (à chaque visionnage, et quand un nouvel épisode sort) au lieu d’être recherché à chaque affichage. Les droits, le contrôle parental, les masquages et les favoris ne changent pas ; « séries examinées » ne sert plus que de repli le temps du premier remplissage.",
        "Continue watching lists every show in progress, with no cap, and appears instantly: each show’s next episode is computed ahead of time (on every viewing, and when a new episode is released) instead of being searched on every display. Access rights, parental controls, hidden items and favorites are unchanged; “shows examined” is now only a fallback during the first fill.",
      ],
      [
        "Les nouvelles saisons et les nouveaux épisodes, sortis après votre dernier visionnage dans la fenêtre des nouveaux épisodes, passent en tête de « Continuer à regarder », comme dans Nuvio ; le reste suit, de la dernière lecture la plus récente à la plus ancienne. Les épisodes des séries jamais ouvertes dans Ether sont complétés en arrière-plan (20 séries toutes les 5 minutes, en pause pendant une lecture), puis revérifiés 4 fois par jour, et toutes les 30 minutes pour les séries encore diffusées, pour qu’aucune série en cours ne manque.",
        "New seasons and new episodes, released after your last viewing within the new-episode window, come first in Continue Watching, as in Nuvio; the rest follows, from the most recently watched to the oldest. Episodes of shows never opened in Ether are filled in the background (20 shows every 5 minutes, paused during playback), then checked again 4 times a day, and every 30 minutes for shows still airing, so that no show in progress is missing.",
      ],
      [
        "Dans Jellyfin, une liste de tous les épisodes ne parcourt plus chaque série des bibliothèques Remix : le serveur ne se bloque plus. Les saisons et les épisodes s’ouvrent depuis la fiche de la série.",
        "In Jellyfin, a list of every episode no longer walks each series of the Remix libraries, so the server no longer stalls. Seasons and episodes open from the series page.",
      ],
      [
        "Sans musique personnelle, ou quand sa synchronisation échoue, la musique n’est plus rechargée au démarrage et toutes les heures : ses sources de lecture ne sont plus remises à zéro sans raison.",
        "Without personal music, or when its sync fails, music is no longer reloaded at startup and every hour: its playback sources are no longer reset for no reason.",
      ],
    ],
  },
  {
    id: "2026-11-22-ibroadcast-original",
    version: "0.2.37-remix.127.1",
    date: "2026-11-22",
    title: ["iBroadcast en qualité originale", "Original-quality iBroadcast"],
    items: [
      [
        "La lecture privilégie le fichier original pour les comptes Premium et se replie automatiquement en MP3 128 kb/s si iBroadcast le refuse. Actualisez la bibliothèque pour retrouver les formats d’origine dans vos lecteurs.",
        "Playback prefers the original file for Premium accounts and automatically falls back to MP3 128 kbps if iBroadcast refuses it. Refresh your library to see original formats in your players.",
      ],
    ],
  },
  {
    id: "2026-11-21-remix-libraries-per-viewer",
    version: "0.2.37-remix.126.1",
    date: "2026-11-21",
    title: [
      "Bibliothèques Remix au choix pour chaque spectateur, aussi dans Jellyfin",
      "Remix libraries chosen per viewer, in Jellyfin too",
    ],
    items: [
      [
        "Dans la fiche d’un spectateur, cochez ses bibliothèques Remix. Un choix explicite peut lui ouvrir ces seules bibliothèques, sans les sections Films et Séries : pratique pour un profil enfant limité à « Dessins animés ». Sans choix, rien ne change.",
        "In a viewer’s page, tick their Remix libraries. An explicit choice can open only those libraries, without the Movies and Shows sections: handy for a kids profile limited to “Cartoons”. Without a choice, nothing changes.",
      ],
      [
        "Un titre d’une bibliothèque Remix accordée se lit aussi depuis Stremio et depuis les hubs Plex, même s’il n’est pas dans les sections de base du spectateur. Le contrôle parental reste actif.",
        "A title from a granted Remix library also plays from Stremio and from Plex hubs, even when it is outside the viewer’s base sections. Parental controls still apply.",
      ],
      [
        "Jellyfin affiche les bibliothèques Remix et leurs collections selon les droits de chaque spectateur. Un profil limité aux bibliothèques Remix peut parcourir, rechercher, reprendre et retrouver la suite (« À suivre ») des titres autorisés.",
        "Jellyfin shows Remix libraries and their collections according to each viewer’s permissions. A viewer limited to Remix libraries can browse, search, resume and find the next episode (“Next Up”) of permitted titles.",
      ],
    ],
  },
  {
    id: "2026-11-21-playback-clear-new-seasons",
    version: "0.2.37-remix.125.1",
    date: "2026-11-21",
    title: [
      "Lecture plus claire et nouvelles saisons dans Continuer à regarder",
      "Clearer playback and new seasons in Continue watching",
    ],
    items: [
      [
        "Quand aucune source n’est disponible, à cause d’une limite d’indexeur ou d’un quota debrid, les lecteurs comme Plezy affichent « fichier indisponible » et reviennent à la fiche, au lieu de rester bloqués.",
        'When no source is available, because of an indexer limit or a debrid quota, players such as Plezy show "file unavailable" and return to the title page instead of staying stuck.',
      ],
      [
        "Quand un indexeur limite les requêtes d’Ether, la lecture le nomme et indique l’heure de reprise, au lieu d’annoncer que tous les indexeurs sont à leur limite. Le message précise si aucune autre source n’a de release.",
        "When an indexer throttles Ether, playback names it and shows when it resumes, instead of saying all indexers are at their limit. The message says if no other source has a release.",
      ],
      [
        "Sans Retry-After, la pause passe de 15 min à 30 min, 1 h, 2 h… jusqu’à 24 h, puis revient à 15 min au premier succès. La limite journalière réglée dans Ether garde son propre message.",
        "Without Retry-After, the pause grows from 15 min to 30 min, 1 h, 2 h… up to 24 h, then returns to 15 min on the first success. The daily limit set in Ether keeps its own message.",
      ],
      [
        "Une ancienne série dont l’épisode suivant vient de sortir remonte dans la rangée, avec son premier épisode non vu, et se classe à la date de sortie de cet épisode. Valable pour Plex, Jellyfin, Emby et Stremio, bibliothèques Ether comme Remix. Les droits, le contrôle parental, les favoris et les épisodes à venir ne changent pas.",
        "An older show whose next episode just came out moves up in the row with its first unwatched episode, ranked by that episode’s release date. Applies to Plex, Jellyfin, Emby and Stremio, Ether and Remix libraries alike. Access rights, parental controls, favorites and upcoming episodes are unchanged.",
      ],
      [
        "Nouveaux réglages dans Remix → Lecture → Continuer à regarder : séries examinées (200 par défaut, de 20 à 1000 ; 100 au plus sur Plex), période du dernier visionnage (illimitée), fenêtre des nouveaux épisodes (60 jours) et nombre maximal de films et de séries (0 = limite de l’application). Pris en compte sans redémarrage.",
        "New settings in Remix → Playback → Continue watching: shows examined (200 by default, 20 to 1000; at most 100 on Plex), last-watched period (unlimited), new episodes window (60 days) and maximum movies and shows (0 = the app’s limit). Applied without a restart.",
      ],
    ],
  },
  {
    id: "2026-11-21-stats-visible-pre-feeds",
    version: "0.2.37-remix.124.1",
    date: "2026-11-21",
    title: [
      "Statistiques visibles dès le mode Simple, releases indexées par flux de pre",
      "Statistics visible from Simple mode, indexed releases by pre feed",
    ],
    items: [
      [
        "Statistiques est de nouveau visible dans le groupe Remix dès le mode Simple. L’interrupteur Expert ajoute Indexation, Lecture, Visuels et Suivi.",
        "Statistics is visible again in the Remix group from Simple mode. The Expert switch adds Indexing, Playback, Visuals and Tracking.",
      ],
      [
        "Statistiques → Résumé affiche les releases indexées au total et par source. Quand l’option Pre est activée, un tableau détaille chaque flux de pre : annonces lues, releases indexées, en attente, non trouvées et dernière lecture (annonces reçues et retenues, ou erreur courte). Sinon, un encart renvoie vers Indexation → Pre (bêta) pour l’activer.",
        "Statistics → Summary shows indexed releases overall and by source. When the Pre option is on, a table details each pre feed: announcements read, indexed releases, pending, not matched and last read (announcements received and kept, or a short error). Otherwise a note links to Indexing → Pre (beta) to enable it.",
      ],
      [
        "Pre (bêta) : vous pouvez maintenant ajouter autant de sites (flux RSS ou API, avec une clé facultative par site) que vous voulez. Un bouton « Tester les flux » lit chaque flux tout de suite et montre le résultat, les annonces retenues et des exemples, ou l’erreur.",
        "Pre (beta): you can now add as many sites as you like (RSS feed or API, with an optional key per site). A “Test the feeds” button reads each feed right away and shows the result, kept announcements and examples, or the error.",
      ],
      [
        "Pre (bêta) : nouveau réglage de proxy (HTTP, SOCKS ou relais MediaFlow, avec identifiants) pour les flux publics, utile quand predb.me refuse l’adresse du serveur (erreur 403). Lecture toutes les minutes par défaut, et l’API animés de predb.net est lue en plus pour ne plus perdre les animés.",
        "Pre (beta): new proxy setting (HTTP, SOCKS or MediaFlow relay, with credentials) for the public feeds, useful when predb.me refuses the server address (403 error). Read every minute by default, and the predb.net anime API is now read too so anime are no longer missed.",
      ],
    ],
  },
  {
    id: "2026-11-20-simple-expert-menu",
    version: "0.2.37-remix.122.1",
    date: "2026-11-21",
    title: [
      "Menu Remix dans la barre latérale : mode Simple, assistant et Diagnostic",
      "Remix menu in the sidebar: Simple mode, assistant and Diagnostics",
    ],
    items: [
      [
        "Un groupe Remix apparaît dans le menu de gauche, au-dessus de Bibliothèque. Il s’ouvre en mode Simple : Accueil, Sources, Langues et qualité, Contenus et Diagnostic. Accueil liste trois étapes avec leur état.",
        "A Remix group appears in the left menu, above Libraries. It opens in Simple mode: Start, Sources, Languages and quality, Content and Diagnostics. Start lists three steps with their status.",
      ],
      [
        "Au premier lancement sans source, un assistant en quatre étapes (Sources, Langue, Application, Terminé) démarre une seule fois. Il se relance depuis Accueil. Une installation déjà configurée n’est pas interrompue.",
        "On a first launch with no source, a four-step assistant (Sources, Language, App, Done) starts once. It can be run again from Start. An already configured installation is not interrupted.",
      ],
      [
        "Diagnostic vérifie les sources, l’indexation, les titres prêts à lire et le stockage, avec une action par problème.",
        "Diagnostics checks sources, indexing, titles ready to play and storage, with one action per problem.",
      ],
      [
        "En mode Simple, Sources se limite à Stremio, Debrid, Usenet, Streaming musical, Fichiers locaux et IPTV, rangés par usage.",
        "In Simple mode, Sources is limited to Stremio, Debrid, Usenet, Music streaming, Local files and IPTV, arranged by use.",
      ],
      [
        "Chaque option n’a plus qu’un emplacement : SubMaker passe dans Lecture → Sous-titres, le tri des bibliothèques dans Contenus, et l’activité des recherches se suit uniquement dans Statistiques → Recherches. Contenus → Musique indique où régler chaque partie de la musique.",
        "Each option now has a single place: SubMaker moves to Playback → Subtitles, library sorting to Content, and search activity is tracked only in Statistics → Searches. Content → Music shows where to set each part of music.",
      ],
      [
        "Statistiques se découpe en cinq vues, une par question : Résumé, Catalogue, Recherches, Sources et Utilisation. La section Pre (bêta) a sa propre vue dans Indexation, qui cite les flux publics lus par défaut ; quand elle est activée, Statistiques → Résumé affiche les releases indexées au total et, pour chaque flux de pre, celles qui en sont issues.",
        "Statistics is split into five views, one per question: Summary, Catalogue, Searches, Sources and Usage. The Pre (beta) section has its own view under Indexing, which lists the public feeds read by default; when it is on, Statistics → Summary shows releases indexed overall and, for each pre feed, those coming from it.",
      ],
      [
        "L’interrupteur Expert du groupe ajoute Indexation, Lecture, Visuels, Suivi et Statistiques, sans rien retirer. Le choix est mémorisé dans votre navigateur ; les anciens liens et favoris continuent de fonctionner.",
        "The group’s Expert switch adds Indexing, Playback, Visuals, Tracking and Statistics, with nothing removed. The choice is remembered in your browser; old links and bookmarks keep working.",
      ],
    ],
  },
  {
    id: "2026-11-21-opendeezer",
    version: "0.2.37-remix.121.1",
    date: "2026-11-21",
    title: [
      "OpenDeezer : lecture avec votre compte Deezer",
      "OpenDeezer: play with your Deezer account",
    ],
    items: [
      [
        "Nouvelle source musicale, désactivée par défaut (Sources → Streaming musical → Autres sources) : Remix lit les titres Deezer complets accessibles à votre compte avec votre session ARL, en secours après vos autres sources ou avant elles. Flux relayé sans téléchargement ni stockage ; MP3 128 kb/s avec un compte gratuit. Un aperçu de 30 s ou un refus de Deezer fait passer à la source suivante. Le test des sources vérifie la connexion.",
        "New music source, disabled by default (Sources → Music streaming → Other sources): Remix streams full Deezer tracks available to your account using your ARL session, as a fallback after your other sources or before them. The stream is relayed with no download or storage; MP3 128 kbps with a free account. A 30 s preview or a refusal from Deezer moves on to the next source. The source test checks the connection.",
      ],
    ],
  },
  {
    id: "2026-11-20-pre-index",
    version: "0.2.37-remix.120.1",
    date: "2026-11-20",
    title: [
      "Index des pre en bêta (releases FR / MULTi / VOSTFR)",
      "Pre index in beta (FR / MULTi / VOSTFR releases)",
    ],
    items: [
      [
        "Nouvelle option facultative en bêta, désactivée par défaut (Remix → Indexation → Pre (bêta)) : Remix lit les annonces de releases (pre) françaises, MULTi et VOSTFR. Une release annoncée est considérée comme disponible sous environ une heure sur vos sources (debrid, BitTorrent, Usenet) : elle compte comme release indexée et son film ou sa série est ajouté au catalogue sans attendre TMDB.",
        "New optional beta setting, off by default (Remix → Indexing → Pre (beta)): Remix reads French, MULTi and VOSTFR release announcements (pre). An announced release is assumed available within about an hour on your sources (debrid, BitTorrent, Usenet): it counts as an indexed release and its movie or show is added to the catalogue without waiting for TMDB.",
      ],
      [
        "Vous pouvez ajouter vos propres flux RSS ou une API personnelle avec votre clé ; rien de personnel n’est lu sans votre saisie. Une pre ne sert jamais de lien : la lecture passe toujours par vos sources.",
        "You can add your own RSS feeds or a personal API with your key; nothing personal is read without your input. A pre is never used as a link: playback always goes through your sources.",
      ],
    ],
  },
  {
    id: "2026-11-20-limit-debrid",
    version: "0.2.37-remix.119.1",
    date: "2026-11-20",
    title: [
      "Limiter le recours aux débrideurs, voire préférer le téléchargement & streaming BitTorrent/Usenet",
      "Limit debrid usage, or even prefer BitTorrent/Usenet download & streaming",
    ],
    items: [
      [
        "La section « Configuration rapide des sources » de Lecture → Priorités s’intitule désormais « Limiter le recours aux débrideurs, voire préférer le téléchargement & streaming BitTorrent/Usenet ». Son fonctionnement est inchangé.",
        "The “Quick source setup” section in Playback → Priorities is now titled “Limit debrid usage, or even prefer BitTorrent/Usenet download & streaming”. Its behavior is unchanged.",
      ],
    ],
  },
  {
    id: "2026-11-20-quick-setup-free-order",
    version: "0.2.37-remix.118.1",
    date: "2026-11-20",
    title: ["Configuration rapide : ordre libre", "Quick setup: free ordering"],
    items: [
      [
        "« Mode rapide » devient « Configuration rapide ». Les quatre sources se déplacent librement avec ↑ / ↓ ou par glisser-déposer, cochées ou non ; les sources cochées sont essayées de haut en bas.",
        "“Quick mode” becomes “Quick setup”. All four sources can be moved freely with ↑ / ↓ or drag and drop, checked or not; checked sources are tried from top to bottom.",
      ],
    ],
  },
  {
    id: "2026-11-20-yearless-episodes",
    version: "0.2.37-remix.117.1",
    date: "2026-11-20",
    title: ["Épisodes sans année dans le nom", "Episodes without a year in the filename"],
    items: [
      [
        "Les épisodes peuvent être retenus sans année dans leur nom après vérification du catalogue local : titre complet, année catalogue connue, épisode exact et absence d’homonyme connu.",
        "Episodes can be retained without a filename year after checking the local catalogue: complete title, known catalogue year, exact episode and no known namesake.",
      ],
      [
        "Les années contradictoires et identités ambiguës restent refusées. Si les références conservées ne conviennent pas au lecteur, la recherche de secours peut récupérer les autres releases des sources.",
        "Conflicting years and ambiguous identities remain rejected. If retained references do not suit the player, rescue search can retrieve other source releases.",
      ],
    ],
  },
  {
    id: "2026-11-19-quick-source-setup",
    version: "0.2.37-remix.116.1",
    date: "2026-11-19",
    title: ["Configuration rapide des sources", "Quick source setup"],
    items: [
      [
        "Un mode facultatif dans Lecture → Priorités : Alkodiques uniquement, Usenet, client torrent Ether-Remix et Seedstrem, activables et ordonnables séparément.",
        "An optional mode in Playback → Priorities: Alkodiques only, Usenet, Ether-Remix torrent client and Seedstrem, independently enabled and ordered.",
      ],
      [
        "Les filtres restent obligatoires. Une source vide ou inutilisable laisse la place à la suivante ; les autres addons Stremio sont le dernier recours. Les liens Seedstrem restent HTTP et ne sont ouverts qu’à la lecture.",
        "Mandatory filters stay enforced. Empty or unusable sources give way to the next; other Stremio addons are the last resort. Seedstrem links remain HTTP and open only for playback.",
      ],
      [
        "Désactivé par défaut, ce mode conserve les réglages avancés et ne modifie ni les médias locaux ni la musique.",
        "Off by default, this mode preserves advanced settings and does not change local media or music.",
      ],
    ],
  },
  {
    id: "2026-11-19-reference-selection",
    version: "0.2.37-remix.114.1",
    date: "2026-11-19",
    title: [
      "Conserver uniquement les liens conformes aux critères",
      "Retain only links meeting selection criteria",
    ],
    items: [
      [
        "Les critères Remix sont vérifiés avant conservation et réutilisation des liens. Les anciens liens hors critères sont nettoyés après actualisation des profils et exceptions.",
        "Remix criteria are checked before retaining and reusing links. Old links outside criteria are cleaned up after profiles and exceptions are refreshed.",
      ],
      [
        "Une langue inconnue ne satisfait pas une exigence VF/MULTi/VOSTFR. Les exceptions explicites restent respectées. Le libellé Référence disponible devient Référence retenue : les contrôles de lecture restent nécessaires.",
        "Unknown language cannot satisfy a French/MULTi/VOSTFR requirement. Explicit exceptions are respected. Reference available becomes Retained reference: playback checks still apply.",
      ],
    ],
  },
  {
    id: "2026-11-19-unified-release-index",
    version: "0.2.37-remix.112.1",
    date: "2026-11-19",
    title: ["Un seul index de releases", "One release index"],
    items: [
      [
        "Les recherches et imports conservent automatiquement leurs références. Le second interrupteur bêta disparaît ; l’index reste consultable et réutilisable à la lecture.",
        "Searches and imports automatically retain their references. The second beta switch is removed; the index remains available for browsing and playback.",
      ],
      [
        "Indexation regroupe les sources, l’activité et un seul réglage : Rechercher automatiquement des releases. Son arrêt conserve les références et laisse les recherches à la lecture actives.",
        "Indexing brings together sources, activity and one setting: Automatically search for releases. Turning it off keeps references and playback searches available.",
      ],
      [
        "Pour les séries, la recherche initiale porte sur S01E01 ; les autres épisodes sont conservés au fil des recherches. Les README français et anglais ont été réécrits et les guides actualisés.",
        "For shows, the initial search covers S01E01; other episodes are retained as they are searched. French and English READMEs have been rewritten and guides updated.",
      ],
    ],
  },
  {
    id: "2026-11-19-debrid-playback-controls",
    version: "0.2.37-remix.111.1",
    date: "2026-11-19",
    title: [
      "Debrid : priorité, quotas et reprises de lecture",
      "Debrid: priority, quotas and playback recovery",
    ],
    items: [
      [
        "Les fichiers Alkodiques vérifiés sont prioritaires lorsqu’ils respectent le profil. resolver.verifiedFiles permet de choisir first, tie ou off.",
        "Verified Alkodiques files take priority when they meet the profile. resolver.verifiedFiles accepts first, tie or off.",
      ],
      [
        "Un quota journalier suspend le compte pendant une heure. Le test de reprise reste exclusif jusqu’au débridage du lien ; les comptes de secours restent utilisables.",
        "A daily quota pauses the account for one hour. The recovery probe stays exclusive until link unlocking finishes; backup accounts remain available.",
      ],
      [
        "Une absence de cache explicitement constatée sur un nouvel ajout AllDebrid évite les demandes identiques aux autres comptes. Un ancien torrent incomplet ou une erreur propre au compte ne les écarte pas.",
        "An explicit cache miss on a new AllDebrid addition avoids duplicate requests to other accounts. An incomplete existing torrent or an account-specific error does not exclude them.",
      ],
      [
        "Sources → Debrid : le mode Garder le lien et réessayer évite les renouvellements sur panne du serveur média. Les liens morts sont renouvelés au plus toutes les 30 secondes, sans repousser ce délai quand une lecture est annulée.",
        "Sources → Debrid: Keep the link and retry avoids renewals on media-server failures. Dead links are renewed at most every 30 seconds, without postponing the cooldown when a read is cancelled.",
      ],
      [
        "resolver.failoverAttempts plafonne les essais de lecture de 1 à 10 (4 par défaut). Les relances identiques dans les 5 secondes réutilisent le dernier échec.",
        "resolver.failoverAttempts caps playback attempts from 1 to 10 (default 4). Identical retries within 5 seconds reuse the last failure.",
      ],
    ],
  },
  {
    id: "2026-11-17-alldebrid-add-quota",
    version: "0.2.37-remix.110.1",
    date: "2026-11-17",
    title: [
      "AllDebrid : préserver la lecture quand les ajouts sont refusés",
      "AllDebrid: keep playback available when additions are refused",
    ],
    items: [
      [
        "Un quota de magnets atteint suspend les nouveaux ajouts répétés, sans mettre en pause les liens fichiers et torrents déjà accessibles.",
        "A full magnet quota pauses repeated new additions without pausing accessible file links and existing torrents.",
      ],
      [
        "Les références conservées restent soumises aux vérifications de lecture ; un hash seul ne remplace pas un lien fichier.",
        "Stored references still require playback checks; a hash alone does not replace a file link.",
      ],
    ],
  },
  {
    id: "2026-11-17-xperience-refresh-collections",
    version: "0.2.37-remix.109.1",
    date: "2026-11-17",
    title: ["Xperience : actualisation et collections", "Xperience: refresh and collections"],
    items: [
      [
        "Choisissez séparément les intervalles du manifeste et des nouvelles collections à l’import, de 1 à 168 heures.",
        "Choose separate manifest and new-collection refresh intervals at import, from 1 to 168 hours.",
      ],
      [
        "Les créations depuis les catalogues reprennent le type et les paramètres requis. Les erreurs indiquent le champ refusé.",
        "Catalogue creation carries media type and required parameters. Errors identify the rejected field.",
      ],
      [
        "Les rangées de collections supprimées ne reviennent plus depuis l’historique ; les noms actuels sont affichés.",
        "Deleted collection rows no longer return from history; current names are displayed.",
      ],
    ],
  },
  {
    id: "2026-11-17-strict-source-references",
    version: "0.2.37-remix.108.1",
    date: "2026-11-17",
    title: [
      "Références de lecture : contrôle strict et reprise",
      "Playback references: strict checks and recovery",
    ],
    items: [
      [
        "Le titre et l’année doivent correspondre, même si la source fournit le bon identifiant. Les épisodes ambigus et les références manquantes sont refusés avant indexation et lecture.",
        "Title and year must agree even when the source reports the expected identifier. Ambiguous episodes and missing references are rejected before indexing and playback.",
      ],
      [
        "Un nouvel audit isole les anciennes associations non confirmées. Les contenus déjà indexés sont repris progressivement pour récupérer leurs références de lecture ; le compteur indique ce qui reste à reprendre.",
        "A new audit isolates unconfirmed old associations. Previously indexed titles are gradually revisited to collect playback references; a counter shows pending recovery.",
      ],
      [
        "Les magnets et liens fichiers AllDebrid confirmés restent conservés ; les liens HTTP temporaires doivent toujours être actualisés après expiration.",
        "Confirmed magnets and AllDebrid file links remain stored; temporary HTTP links still require refresh after expiry.",
      ],
    ],
  },
  {
    id: "2026-11-17-layout-templates-library-sharing",
    version: "0.2.37-remix.107.1",
    date: "2026-11-17",
    title: [
      "Dispositions réutilisables et bibliothèques partagées",
      "Reusable layouts and shared libraries",
    ],
    items: [
      [
        "Enregistrez et dupliquez des modèles de l’accueil, des bibliothèques et des collections. Réappliquez une variante avec sauvegarde automatique de la disposition précédente ; les permissions restent inchangées.",
        "Save and duplicate Home, library and collection layout templates. Reapply a variant with an automatic previous-layout snapshot; permissions remain unchanged.",
      ],
      [
        "Les bibliothèques à thème Plex peuvent réunir dossiers locaux et sources indexées, pour tous ou certains utilisateurs. Dans une bibliothèque mixte, chaque spectateur voit uniquement les contributions auxquelles il a accès ; les priorités de lecture restent celles de ses sources autorisées.",
        "Plex theme libraries can combine local folders and indexed sources for everyone or selected viewers. In a mixed library, each viewer sees only authorized contributions; playback retains their authorized source priorities.",
      ],
    ],
  },
  {
    id: "2026-11-17-release-search-speed",
    version: "0.2.37-remix.106.1",
    date: "2026-11-17",
    title: ["Recherche de releases accélérée", "Faster release search"],
    items: [
      [
        "La recherche globale et le parcours par catégorie évitent les lectures et tris inutiles sur les grands index.",
        "Global search and category browsing avoid unnecessary reads and sorting on large indexes.",
      ],
    ],
  },
  {
    id: "2026-11-17-release-association-verification",
    version: "0.2.37-remix.105.1",
    date: "2026-11-17",
    title: ["Associations des releases vérifiées", "Verified release associations"],
    items: [
      [
        "L’index vérifie les identifiants réellement fournis par les sources, les titres, les années et les épisodes. Les anciennes associations non confirmées sont conservées en quarantaine et exclues de la bibliothèque utilisable.",
        "The index checks source-reported identifiers, titles, years and episodes. Unconfirmed old associations are preserved in quarantine and excluded from the usable library.",
      ],
    ],
  },
  {
    id: "2026-11-17-release-browser-inline",
    version: "0.2.37-remix.104.1",
    date: "2026-11-17",
    title: ["Releases dépliables et chargement allégé", "Inline releases and lighter loading"],
    items: [
      [
        "Les releases se déplient sous le film ou la série sans quitter la liste. Chargement limité au média ouvert, navigation globale sans recomptage complet et compteurs indépendants : une erreur ne fait plus disparaître l’explorateur.",
        "Releases expand below a movie or series without leaving the list. Loading is scoped to the opened media, global paging avoids full recounts and independent counters no longer clear the explorer on error.",
      ],
    ],
  },
  {
    id: "2026-11-17-visuals-tab",
    version: "0.2.37-remix.103.1",
    date: "2026-11-17",
    title: ["Onglet Visuels", "Visuals tab"],
    items: [
      [
        "Cartes inspirées de Nuvio, packs de visuels et renouvellement des affiches sont réunis dans Visuels. Contenus se concentre sur les bibliothèques, collections et imports ; Démarrage renvoie vers Visuels.",
        "Nuvio-inspired cards, artwork packs and poster refresh now live in Visuals. Content focuses on libraries, collections and imports; Quick start links to Visuals.",
      ],
    ],
  },
  {
    id: "2026-11-17-artwork-packs-and-poster-services",
    version: "0.2.37-remix.102.1",
    date: "2026-11-17",
    title: ["Packs de visuels et affiches", "Artwork packs and poster services"],
    items: [
      [
        "Packs Nuvio, Kometa, Kaptain, FR-Badges et collections importées : aperçu, protection des personnalisations, choix des variantes et application groupée. La personnalisation à l’unité reste disponible et les boutons de référence ne débordent plus.",
        "Nuvio, Kometa, Kaptain, FR-Badges and imported collection packs: previews, custom artwork protection, variant selection and bulk application. Individual editing stays available and reference buttons no longer overflow.",
      ],
      [
        "Pictorium et TOP Posters rejoignent les fournisseurs d’affiches facultatifs. Le configurateur BetterPosters est accessible depuis son compte. Les erreurs conservent le repli TMDB.",
        "Pictorium and TOP Posters join the optional poster providers. The BetterPosters configurator is linked from its account. Errors retain the TMDB fallback.",
      ],
    ],
  },
  {
    id: "2026-11-17-release-browser",
    version: "0.2.37-remix.101.1",
    date: "2026-11-17",
    title: ["Explorer les médias et releases indexés", "Browse indexed media and releases"],
    items: [
      [
        "Recherche globale par média ou release, catégories Films/Séries/Animes, périodes et dates personnalisées. Les séries regroupent leurs épisodes. Les détails des releases se déplient sans tableau horizontal ; la recherche utilise uniquement l’index local.",
        "Global media and release search, Movies/Series/Anime categories, calendar periods and custom dates. Series group their episodes. Expandable release details replace the wide table; searching only reads the local index.",
      ],
    ],
  },
  {
    id: "2026-11-17-compact-remix-menu",
    version: "0.2.37-remix.100.1",
    date: "2026-11-17",
    title: ["Menu Remix resserré", "Compact Remix menu"],
    items: [
      [
        "Six onglets au lieu de onze : Vue d’ensemble (démarrage et statistiques), Sources (avec la santé des médias locaux), Indexation (réglages et releases), Lecture (priorités, qualité, VOSTFR), Contenus et Suivi. Les anciens liens et favoris sont redirigés. Le diagnostic des médias locaux ne se charge qu’à l’ouverture de sa section.",
        "Six tabs instead of eleven: Overview (quick start and statistics), Sources (including local media health), Indexing (settings and releases), Playback (priorities, quality, subtitles), Content and Tracking. Old links and bookmarks are redirected. Local media diagnostics only load when their section is opened.",
      ],
    ],
  },
  {
    id: "2026-11-16-release-library-dashboard",
    version: "0.2.37-remix.99.1",
    date: "2026-11-16",
    title: ["Suivi des releases indexées", "Indexed release monitoring"],
    items: [
      [
        "Onglet dédié lorsque la bêta est activée : contenus, releases triables et recherches en cours. Compteurs dans Statistiques et activation depuis Démarrage rapide.",
        "Dedicated tab when beta is enabled: content, sortable releases and active searches. Counters in Statistics and activation from Quick start.",
      ],
    ],
  },
  {
    id: "2026-11-16-navigation-cards-bulk-style",
    version: "0.2.37-remix.98.1",
    date: "2026-11-16",
    title: ["Cartes bêta : styles groupés", "Beta cards: bulk styles"],
    items: [
      [
        "Recherchez les visuels de plusieurs cartes dans une galerie, filtrez les styles et prévisualisez les choix avant application groupée. Les cartes sans correspondance conservent leur image.",
        "Search artwork for several cards in one gallery, filter styles and preview choices before bulk application. Unmatched cards retain their artwork.",
      ],
    ],
  },
  {
    id: "2026-11-16-plex-live-libraries",
    version: "0.2.37-remix.97.1",
    date: "2026-11-16",
    title: ["Bibliothèques Plex sans redémarrage", "Plex libraries without restarting"],
    items: [
      [
        "Les imports Xperience et les changements de bibliothèques actualisent Plex sans redémarrer Ether. Les bibliothèques masquées restent masquées, sans désactiver les sélections Xperience.",
        "Xperience imports and library changes update Plex without restarting Ether. Hidden libraries stay hidden without disabling Xperience selections.",
      ],
    ],
  },
  {
    id: "2026-11-16-release-library-beta",
    version: "0.2.37-remix.96.1",
    date: "2026-11-16",
    title: ["Bibliothèque de releases en bêta", "Release library beta"],
    items: [
      [
        "Option désactivée par défaut : références chiffrées réutilisées pour la lecture et les secours, y compris les liens fichiers Alkolites. Fiches du catalogue : releases indexées triables par qualité, taille, codecs, source, langues et dates, avec choix de l’épisode.",
        "Disabled by default: encrypted references reused for playback and fallback, including Alkolites file links. Catalogue details show indexed releases sortable by quality, size, codecs, source, languages and dates, with episode selection.",
      ],
    ],
  },
  {
    id: "2026-11-16-sfr-alkolites-files",
    version: "0.2.37-remix.93.1",
    date: "2026-11-16",
    title: [
      "SFR : fichiers Alkolites sans ajout de magnet",
      "SFR: Alkolites files without adding magnets",
    ],
    items: [
      [
        "Import et recherche des fichiers Alkolites déjà vérifiés. Avec votre compte AllDebrid, la lecture débride le lien fichier sans ajouter de magnet, y compris au renouvellement. Les limites API habituelles restent applicables.",
        "Import and search verified Alkolites files. With your AllDebrid account, playback unlocks the file link without adding magnets, including when refreshing it. Normal API limits still apply.",
      ],
    ],
  },

  {
    id: "2026-11-16-navigation-cards-inline-editor",
    version: "0.2.37-remix.90.1",
    date: "2026-11-16",
    title: [
      "Cartes bêta : choix des services et des visuels",
      "Beta cards: services and artwork selection",
    ],
    items: [
      [
        "Services du pays chargés automatiquement, éditeur sous la carte et recherche intégrée de visuels GitHub, ThePosterDB, ACdb et genres MediUX.",
        "Country services load automatically, with an editor beneath the card and integrated GitHub, ThePosterDB, ACdb and MediUX genre artwork search.",
      ],
    ],
  },
  {
    id: "2026-11-16-navigation-cards-beta-picker",
    version: "0.2.37-remix.89.1",
    date: "2026-11-16",
    title: [
      "Cartes de navigation : sélection étendue en bêta",
      "Navigation cards: expanded beta picker",
    ],
    items: [
      [
        "Recherche de studios TMDB, services de plusieurs pays et genres étendus. Les services peuvent être regroupés par pays sur Plex et Jellyfin/Emby.",
        "Search TMDB studios, services from multiple countries and additional genres. Services can be grouped by country on Plex and Jellyfin/Emby.",
      ],
      [
        "Prévisualisation des visuels, galerie GitHub et import par fichier ou URL. Option facultative marquée Bêta ; les personnalisations existantes sont conservées sauf modification explicite du visuel.",
        "Artwork preview, GitHub gallery and file/URL imports. Optional Beta feature; existing customizations are preserved unless artwork is explicitly edited.",
      ],
    ],
  },
  {
    id: "2026-11-16-navigation-cards",
    version: "0.2.37-remix.88.1",
    date: "2026-11-16",
    title: ["Des cartes pour parcourir vos collections", "Cards for browsing your collections"],
    items: [
      [
        "Configuration rapide « Cartes inspirées de Nuvio » : Studios & labels, Services et Genres remplacent les recommandations Plex et Jellyfin/Emby. Chaque carte ouvre une collection ; le rendu reste propre au client.",
        "Quick setup: Nuvio-inspired Studios & labels, Services and Genres cards replace Plex and Jellyfin/Emby recommendations. Each card opens a collection; rendering remains client-specific.",
      ],
      [
        "Sélection des cartes, pays des services, logos ou mosaïques et restauration de l’accueil précédent. Les collections créées restent modifiables et figurent en tête des listes.",
        "Select cards and service country, display logos or mosaics, and restore the previous home. Created collections stay editable and appear first in lists.",
      ],
    ],
  },
  {
    id: "2026-11-16-music-shared-catalog-cache",
    version: "0.2.37-remix.87.1",
    date: "2026-11-16",
    title: ["Musique : lecture entre Plex et Jellyfin", "Music: playback across Plex and Jellyfin"],
    items: [
      [
        "Correction d’une erreur de lecture lors du passage entre Plex et Jellyfin : les albums et artistes utilisent désormais le même cache sans conflit.",
        "Fixed playback errors when switching between Plex and Jellyfin: albums and artists now use the same cache without conflicts.",
      ],
    ],
  },
  {
    id: "2026-11-16-plex-home-parity",
    version: "0.2.37-remix.86.1",
    date: "2026-11-16",
    title: ["Accueil Plex : rangées cohérentes", "Plex Home: consistent rows"],
    items: [
      [
        "Les applications Plex n’ajoutent plus toutes les recommandations Films et Séries à l’accueil. L’aperçu Reprendre inclut les épisodes suivants et évite de répéter À suivre. La présentation spécifique d’Infuse est conservée.",
        "Plex apps no longer append entire Movie and TV recommendation pages to Home. The Continue Watching preview includes next episodes and avoids a duplicate On Deck row. Infuse’s dedicated presentation is preserved.",
      ],
    ],
  },
  {
    id: "2026-11-16-vod-audio-bounds",
    version: "0.2.37-remix.85.1",
    date: "2026-11-16",
    title: ["Import VOD : analyse des langues sécurisée", "VOD import: safe audio tag parsing"],
    items: [
      [
        "Correction d’un plantage lors de l’analyse des balises MULTI et DUAL en fin de titre, susceptible d’interrompre l’import VOD Xtream et de faire redémarrer le serveur.",
        "Fixed a crash while parsing MULTI and DUAL tags at the end of a title, which could interrupt Xtream VOD imports and restart the server.",
      ],
    ],
  },
  {
    id: "2026-11-16-source-names",
    version: "0.2.37-remix.84.1",
    date: "2026-11-16",
    title: ["Des noms de sources plus précis", "Clearer source names"],
    items: [
      [
        "Clients BitTorrent et Fournisseurs Usenet sont distingués. NZBHydra2 apparaît dans la catégorie Indexeurs, avec les indications de raccordement. Les guides distinguent recherche, débridage, Seedstrem et lecture Usenet native.",
        "BitTorrent clients and Usenet providers are distinguished. NZBHydra2 appears in the Indexers category with connection guidance. Guides distinguish search, debrid, Seedstrem and native Usenet playback.",
      ],
    ],
  },
  {
    id: "2026-11-16-settings-navigation",
    version: "0.2.37-remix.83.1",
    date: "2026-11-16",
    title: [
      "Sources, indexation et lecture mieux séparées",
      "Clearer source, indexing and playback settings",
    ],
    items: [
      [
        "Sources configure les fournisseurs ; Indexation choisit les recherches en arrière-plan ; Lecture et priorités règle les préférences de lecture. Les anciens liens restent utilisables.",
        "Sources configures providers; Indexing selects background searches; Playback & priorities controls playback preferences. Existing links remain usable.",
      ],
      [
        "Choix explicite entre addons Stremio automatiques et sélection personnalisée, y compris aucune source. Les indexeurs sont filtrables par instance Prowlarr ou Jackett.",
        "Explicit choice between automatic Stremio addons and a custom selection, including no sources. Indexers can be filtered by Prowlarr or Jackett instance.",
      ],
      [
        "Les bibliothèques et collections prioritaires affichent leurs titres au catalogue, recherchés, avec release et affichés. Le démarrage rapide et les guides suivent cette organisation.",
        "Priority libraries and collections show catalogue, searched, with-release and shown counts. Quick start and guides follow this organization.",
      ],
    ],
  },
  {
    id: "2026-11-16-quick-start",
    version: "0.2.37-remix.82.1",
    date: "2026-11-16",
    title: ["Démarrage rapide dans Remix", "Quick start in Remix"],
    items: [
      [
        "Un onglet permanent présente les étapes essentielles : sources, activation de l’indexation, langues et qualité, suivi des recherches et connexion d’un client. Les statistiques signalent l’indexation désactivée et renvoient vers le guide.",
        "A permanent tab presents the essential steps: sources, enabling indexing, languages and quality, monitoring searches and connecting a client. Statistics highlight disabled indexing and link to the guide.",
      ],
    ],
  },
  {
    id: "2026-11-16-xperience-import",
    version: "0.2.37-remix.81.1",
    date: "2026-11-16",
    title: ["Importer les catalogues Xperience", "Import Xperience catalogues"],
    items: [
      [
        "Dans Contenus et bibliothèques, importez votre manifeste Xperience pour choisir vos catalogues, leurs paramètres et créer des bibliothèques, des collections ou les deux.",
        "In Content and libraries, import your Xperience manifest to choose catalogues and parameters and create libraries, collections or both.",
      ],
      [
        "Classement Xperience et actualisation quotidienne ; filtres Remix conservés. Les réimportations réutilisent les sélections existantes sans écraser vos réglages.",
        "Xperience ordering and daily refresh, with Remix filters preserved. Reimporting reuses existing selections without overwriting your settings.",
      ],
    ],
  },
  {
    id: "2026-11-16-seedstrem-playback-only",
    version: "0.2.37-remix.80.1",
    date: "2026-11-16",
    title: [
      "Seedstrem : téléchargement à la lecture uniquement",
      "Seedstrem: download only on playback",
    ],
    items: [
      [
        "Les recherches et contrôles de disponibilité n’ouvrent jamais les liens Seedstrem. Le téléchargement ne démarre qu’à la lecture.",
        "Searches and availability checks never open Seedstrem links. Downloads start only on playback.",
      ],
      [
        "Chaque addon Stremio peut devenir une source de dernier recours à la lecture, tout en participant normalement à la recherche et à l’indexation.",
        "Each Stremio addon can be a last-resort playback source while still participating in normal searches and indexing.",
      ],
    ],
  },
  {
    id: "2026-11-16-source-saved-visible",
    version: "0.2.37-remix.79.1",
    date: "2026-11-16",
    title: [
      "Sources Stremio visibles après enregistrement",
      "Stremio sources visible after saving",
    ],
    items: [
      [
        "Après l’ajout ou la modification d’un addon, la liste Modules Stremio s’ouvre et confirme la source enregistrée, sans recharger la page.",
        "After adding or editing an addon, the Stremio addon list opens and confirms the saved source without reloading the page.",
      ],
    ],
  },
  {
    id: "2026-11-16-seedstrem-sources",
    version: "0.2.37-remix.78.1",
    date: "2026-11-16",
    title: ["Seedstrem dans les sources Stremio", "Seedstrem in Stremio sources"],
    items: [
      [
        "Ajoutez votre instance Seedstrem pour lire les torrents pendant leur téléchargement sur son hôte. Les liens de lecture restent gérés par Seedstrem, sans les détourner vers un débrideur.",
        "Add your Seedstrem instance to play torrents while they download on its host. Playback links stay managed by Seedstrem rather than being redirected to a debrid account.",
      ],
      [
        "Les liens GitHub et d’auto-hébergement de Seedstrem et SeerrCatalog sont accessibles dans Sources → Stremio.",
        "Seedstrem and SeerrCatalog GitHub/self-hosting links are available in Sources → Stremio.",
      ],
    ],
  },
  {
    id: "2026-11-16-continue-viewer-index",
    version: "0.2.37-remix.77.1",
    date: "2026-11-16",
    title: ["Historique de reprise optimisé", "Optimized resume history"],
    items: [
      [
        "Continuer à regarder conserve les anciennes séries en cours sans parcourir l’historique des autres spectateurs. Films, épisodes en cours et épisodes suivants restent réunis sans doublons.",
        "Continue Watching retains older unfinished series without scanning other viewers’ history. Movies, in-progress episodes and next episodes stay together without duplicates.",
      ],
    ],
  },
  {
    id: "2026-11-16-scrob-titles-catalogues",
    version: "0.2.37-remix.76.1",
    date: "2026-11-16",
    title: [
      "Lectures Scrob et catalogues fiabilisés",
      "More reliable Scrob sessions and catalogues",
    ],
    items: [
      [
        "Scrob reçoit les arrêts et changements de lecture avec la bonne session, sans doublons ni modification de l’historique.",
        "Scrob receives stops and playback changes with the correct session, without duplicates or history changes.",
      ],
      [
        "Les titres français avec apostrophes, accents et numéros de partie confirmés par le catalogue sont mieux reconnus, tout en conservant les contrôles d’année et d’identifiants.",
        "French titles with apostrophes, accents and catalogue-confirmed part numbers match more reliably, while retaining year and identifier checks.",
      ],
      [
        "La synchronisation des catalogues Stremio s’exécute en arrière-plan avec un délai réglable. Son résultat est affiché et le dernier import est conservé en cas d’échec.",
        "Stremio catalogue synchronization runs in the background with an adjustable timeout. Its result is displayed and the previous import is preserved on failure.",
      ],
    ],
  },
  {
    id: "2026-11-16-local-destinations",
    version: "0.2.37-remix.75.1",
    date: "2026-11-16",
    title: [
      "Dossiers locaux : bibliothèques et collections",
      "Local folders: libraries and collections",
    ],
    items: [
      [
        "Depuis Sources → Fichiers locaux, rattachez vos dossiers vidéo aux bibliothèques et collections personnalisées. Les filtres et droits de partage sont conservés ; les scans respectent vos rattachements.",
        "Under Sources → Local files, link video folders to libraries and custom collections. Filters and sharing permissions are preserved; scans respect your links.",
      ],
    ],
  },
  {
    id: "2026-11-15-continue-old-series",
    version: "0.2.37-remix.73.1",
    date: "2026-11-15",
    title: ["Reprendre les séries anciennes", "Resume older series"],
    items: [
      [
        "Les séries en cours ne disparaissent plus après 90 jours. L’accueil Plex propose aussi le prochain épisode, sans doublons ni fausse position de reprise.",
        "Unfinished series no longer disappear after 90 days. Plex Home also offers the next episode, without duplicates or an invented resume position.",
      ],
    ],
  },
  {
    id: "2026-11-15-upstream-sync",
    version: "0.2.37-remix.72.1",
    date: "2026-11-15",
    title: ["Synchronisation Ether rétablie", "Ether synchronization restored"],
    items: [
      [
        "Les améliorations des bibliothèques, de l’IPTV et du classement des releases d’Ether sont intégrées en conservant les filtres, les sous-titres et les proxys Remix.",
        "Ether library, IPTV and release-ranking improvements are integrated while preserving Remix filters, subtitles and proxies.",
      ],
    ],
  },
  {
    id: "2026-11-15-pms-history",
    version: "0.2.37-remix.71.1",
    date: "2026-11-15",
    title: ["Historique Plex dans l’activité", "Plex history in activity"],
    items: [
      [
        "L’import complet depuis Plex Media Server alimente aussi l’activité récente avec les dates d’origine, sans doublons. Relancez l’import complet pour compléter un ancien import ; les états locaux plus récents restent prioritaires.",
        "Full Plex Media Server history import also fills recent activity using original dates, without duplicates. Run the full-history import again to complete an earlier import; newer local watched states remain authoritative.",
      ],
    ],
  },
  {
    id: "2026-11-15-copy-quality-scrob",
    version: "0.2.37-remix.69.1",
    date: "2026-11-15",
    title: [
      "Qualité vidéo et copie des identifiants Scrob",
      "Video quality and Scrob credential copying",
    ],
    items: [
      [
        "Réglages visibles pour les qualités adaptatives en Direct Stream et le démarrage accéléré. Les variantes réencodées sont désactivées par défaut dans les nouvelles configurations ; vos choix existants sont conservés.",
        "Visible controls for adaptive Direct Stream qualities and accelerated start. Encoded variants are off by default in new configurations; existing preferences are preserved.",
      ],
      [
        "Boutons de copie pour les trois identifiants Jellyfin destinés à Scrob.",
        "Copy buttons for all three Jellyfin credentials used by Scrob.",
      ],
    ],
  },
  {
    id: "2026-11-15-source-proxies",
    version: "0.2.37-remix.68.1",
    date: "2026-11-15",
    title: ["Un proxy par compte et par addon", "Per-account and per-addon proxies"],
    items: [
      [
        "Chaque compte débrideur peut utiliser son propre proxy pour l’API et la lecture. Les addons Stremio disposent de deux réglages : requêtes et flux HTTP.",
        "Each debrid account can use its own proxy for API calls and playback. Stremio addons have separate request and HTTP stream settings.",
      ],
      [
        "Import des URL complètes, mots de passe protégés et priorité explicite sur MediaFlow et le proxy global, sans repli direct en cas de panne.",
        "Import full authenticated URLs, protect passwords and explicitly override MediaFlow and the global proxy without direct fallback on failure.",
      ],
    ],
  },
  {
    id: "2026-11-15-mediaflow-test-guide",
    version: "0.2.37-remix.67.1",
    date: "2026-11-15",
    title: ["Tester et installer MediaFlow", "Test and install MediaFlow"],
    items: [
      [
        "Vous pouvez coller une URL de proxy HTTP/HTTPS/SOCKS5 complète, notamment SSDV2 : ses identifiants sont séparés automatiquement. L’enregistrement du proxy général conserve les réglages MediaFlow.",
        "Paste a complete HTTP/HTTPS/SOCKS5 proxy URL, including SSDV2: credentials are split automatically. Saving the general proxy preserves MediaFlow settings.",
      ],
      [
        "Sources → Debrid propose un test AllDebrid via MediaFlow et un lien vers le Compose MediaFlow + Gluetun, avec les étapes pour le relier à Remix.",
        "Sources → Debrid now offers an AllDebrid test through MediaFlow and a link to the MediaFlow + Gluetun Compose with Remix setup instructions.",
      ],
    ],
  },
  {
    id: "2026-11-15-alldebrid-mediaflow",
    version: "0.2.37-remix.66.1",
    date: "2026-11-15",
    title: ["AllDebrid via MediaFlow", "AllDebrid through MediaFlow"],
    items: [
      [
        "Option MediaFlow dans Sources → Debrid pour les appels API et fichiers AllDebrid, sans repli direct si le relais échoue.",
        "MediaFlow option under Sources → Debrid for AllDebrid API calls and files, without direct fallback if the relay fails.",
      ],
      [
        "Information sur les risques des IP de VPS et de Cloudflare WARP, guide Gluetun/VPN ou tunnel domestique et recommandation d’utiliser la même sortie pour les autres outils AllDebrid.",
        "Information about VPS and Cloudflare WARP IP risks, Gluetun/VPN or home tunnel guide, and advice to use the same exit for other AllDebrid tools.",
      ],
    ],
  },
  {
    id: "2026-11-14-ftp-source",
    version: "0.2.37-remix.65.1",
    date: "2026-11-14",
    title: ["Source FTP / SFTP en option", "Optional FTP / SFTP source"],
    items: [
      [
        "Nouvelle source FTP / SFTP dans Sources → FTP / SFTP : Remix parcourt les dossiers choisis de votre serveur (seedbox, NAS distant), reconnaît films et épisodes, puis les propose comme les autres sources. Désactivée par défaut.",
        "New FTP / SFTP source under Sources → FTP / SFTP: Remix scans the chosen folders of your server (seedbox, remote NAS), recognises movies and episodes, then offers them like the other sources. Off by default.",
      ],
      [
        "Lecture directe depuis le serveur, sans copie complète (le cache habituel d’Ether reste applicable), avec avance et retour rapides partout dans la vidéo (y compris les MP4 dont l'index est à la fin). En SFTP, un saut se fait sur la même connexion ; en FTP, il en ouvre une nouvelle.",
        "Plays straight from the server without a complete copy (Ether’s usual cache still applies), with fast seeking anywhere in the video (including MP4 files whose index sits at the end). With SFTP a seek reuses the same connection; with FTP it opens a new one.",
      ],
      [
        "Modes avec téléchargement en option : copie complète avant lecture, ou lecture directe avec copie gardée. Remix n'efface que ses propres copies temporaires, jamais un fichier gardé ni une bibliothèque.",
        "Optional download modes: full copy before playback, or direct playback with a kept copy. Remix only deletes its own temporary copies, never a kept file or a library.",
      ],
      [
        "Mot de passe et phrase de passe jamais réaffichés ; clé SSH lue depuis un fichier monté. En SFTP, l'empreinte du serveur est obligatoire : « Tester la connexion » l'affiche pour que vous la vérifiiez. FTPS disponible pour le FTP chiffré.",
        "Password and passphrase are never shown again; the SSH key is read from a mounted file. With SFTP the server fingerprint is required: “Test connection” shows it so you can check it. FTPS is available for encrypted FTP.",
      ],
    ],
  },
  {
    id: "2026-11-14-local-media-health",
    version: "0.2.37-remix.64.1",
    date: "2026-11-14",
    title: ["Santé des médias locaux", "Local media health"],
    items: [
      [
        "Nouvel onglet Médias locaux : diagnostic des dossiers, état des fichiers, vidéos non identifiées et doublons potentiels.",
        "New Local media tab: folder diagnostics, file availability, unidentified videos and potential duplicates.",
      ],
      [
        "Tailles par dossier et fichiers les plus lourds. Les entrées absentes sont conservées, même lorsqu’un montage apparaît vide ; aucun fichier n’est supprimé.",
        "Sizes per folder and largest files. Missing entries are retained even when a mount appears empty; no files are deleted.",
      ],
    ],
  },
  {
    id: "2026-11-14-jukebox-quick-setup",
    version: "0.2.37-remix.63.1",
    date: "2026-11-14",
    title: ["Configuration rapide JukeBox", "JukeBox quick setup"],
    items: [
      [
        "Créez vos bibliothèques Films, Séries et Animes depuis trois listes précochées, ou choisissez parmi les listes publiques JukeBox, dont les documentaires.",
        "Create Movies, Shows and Anime libraries from three preselected lists, or browse JukeBox’s public lists, including documentaries.",
      ],
      [
        "Bibliothèques pour Plex, Jellyfin et Emby, ou collections seules : actualisation quotidienne, titres sortis et tri par date de sortie décroissante. Vos critères de langue restent appliqués.",
        "Libraries for Plex, Jellyfin and Emby, or collections only: daily refresh, released titles and newest-release-first sorting. Your language settings still apply.",
      ],
      [
        "Un nouvel essai réutilise les éléments déjà créés sans écraser vos modifications. Merci à JukeBox pour ses listes MDBList !",
        "Retrying reuses existing entries without overwriting your edits. Thanks to JukeBox for the MDBList lists!",
      ],
    ],
  },
  {
    id: "2026-11-14-upstream-72",
    version: "0.2.37-remix.62.1",
    date: "2026-11-14",
    title: ["Nouveautés Ether intégrées", "Ether updates integrated"],
    items: [
      [
        "Améliorations des collections, de l’identification des épisodes et de la lecture. Les fonctions Remix restent disponibles : Scrob, médias locaux, SubMaker et profils de qualité.",
        "Improvements to collections, episode identification and playback. Remix features remain available: Scrob, local media, SubMaker and quality profiles.",
      ],
    ],
  },
  {
    id: "2026-11-14-xdcc-source",
    version: "0.2.37-remix.61.1",
    date: "2026-11-14",
    title: ["Source XDCC en option", "Optional XDCC source"],
    items: [
      [
        "Nouvelle source XDCC dans Sources → XDCC, via XDCC Grabscher installé à part. Désactivée par défaut : contrairement au debrid, les fichiers sont écrits sur votre disque.",
        "New XDCC source under Sources → XDCC, through a separately installed XDCC Grabscher. Off by default: unlike debrid, files are written to your disk.",
      ],
      [
        "Lecture pendant le transfert, téléchargement seulement, ou les deux. Le retour en arrière est immédiat ; un saut au-delà de la partie reçue est refusé sans fausses images.",
        "Play during the transfer, download only, or both. Seeking back is instant; a jump beyond the received part is refused, without fake frames.",
      ],
      [
        "La console affiche les bots et les transferts (disponible, bot hors ligne, en attente, en cours, prêt à lire, échec), permet une recherche manuelle et garde ou arrête un fichier. Le cache est plafonné ; un fichier gardé ou rangé dans une bibliothèque n'est jamais effacé.",
        "The console shows bots and transfers (available, bot offline, waiting, downloading, ready to play, failed), offers a manual search and keeps or stops a file. The cache is capped; a kept file or one inside a library is never deleted.",
      ],
      [
        "Les limites de téléchargement restent respectées lors des lectures simultanées. Le cache libère la place nécessaire au prochain fichier et protège les actions Garder et les lectures pendant le nettoyage.",
        "Download limits remain enforced for simultaneous playback starts. The cache makes room for the next file and protects Keep actions and playback during cleanup.",
      ],
    ],
  },
  {
    id: "2026-11-14-vf-libraries",
    version: "0.2.37-remix.60.1",
    date: "2026-11-14",
    title: ["Films et Séries toujours en VF", "Movies and Shows always in French"],
    items: [
      [
        "Un titre sans VF n'apparaît plus dans Films, Séries ni sur l'accueil, même s'il est choisi en VOSTFR, rangé dans une bibliothèque « Toutes langues » ou dans une collection d'exception. Il reste visible dans sa bibliothèque ou sa collection.",
        "A title without a French version no longer shows in Movies, Shows or the home screen, even when chosen as VOSTFR, placed in an “Any language” library or in an exception collection. It stays visible in its library or collection.",
      ],
      [
        "SeerrCatalog : un titre trouvé seulement en VOSTFR (ou en VO avec sous-titres) va dans la bibliothèque VOSTFR et la collection « SeerrCatalog · VOSTFR ». La collection « SeerrCatalog » regroupe tous ses titres disponibles. L'indexeur de Remix continue de leur chercher une VF.",
        "SeerrCatalog: a title found only with French subtitles (or original audio with subtitles) goes to the VOSTFR library and the “SeerrCatalog · VOSTFR” collection. The “SeerrCatalog” collection gathers all its available titles. The Remix indexer keeps looking for a French version.",
      ],
      [
        "Films et Séries s'ouvrent triés par date de sortie, du plus récent au plus ancien. Réglage dans Ether-Remix → Tri des bibliothèques. Un tri choisi dans l'application reste prioritaire.",
        "Movies and Shows open sorted by release date, newest first. Set it in Ether-Remix → Library sorting. A sort chosen in the app still wins.",
      ],
    ],
  },
  {
    id: "2026-11-14-posters-speed",
    version: "0.2.37-remix.59.1",
    date: "2026-11-14",
    title: ["Affiches plus rapides", "Faster posters"],
    items: [
      [
        "Avec un fournisseur d'affiches (PostersPlus, XRDB, RPDB…), Plex garde chaque affiche pendant un jour au lieu de la redemander au serveur à chaque affichage. L'affiche de repli TMDB, servie quand le fournisseur ne répond pas, reste revérifiée.",
        "With a poster provider (PostersPlus, XRDB, RPDB…), Plex keeps each poster for a day instead of asking the server again on every screen. The TMDB fallback poster, served when the provider does not answer, is still rechecked.",
      ],
      [
        "Les applications reprennent les affiches du fournisseur toutes les 24 heures au lieu de 6. Le délai se règle dans Ether-Remix → Contenus et bibliothèques → Affiches dans les applications.",
        "Apps fetch provider posters again every 24 hours instead of 6. Set the delay in Ether-Remix → Content & libraries → Posters in apps.",
      ],
      [
        "Jellyfin et Emby reçoivent l'affiche à la taille demandée par l'application : plus légère sur téléphone. Jellyfin n'attend plus avant d'envoyer une image.",
        "Jellyfin and Emby receive the poster at the size the app asked for: lighter on phones. Jellyfin no longer waits before sending an image.",
      ],
      [
        "Sans fournisseur, une télé qui demande une affiche de 600 px reçoit celle de 500 px plutôt que celle de 780 px, plus de deux fois plus lourde.",
        "Without a provider, a TV asking for a 600 px poster receives the 500 px one rather than the 780 px one, more than twice as heavy.",
      ],
    ],
  },
  {
    id: "2026-11-14-dmm-instance",
    version: "0.2.37-remix.58.1",
    date: "2026-11-14",
    title: ["Choix de l’instance DMM", "DMM instance selection"],
    items: [
      [
        "La source musicale DMM affiche les liens vers le catalogue public et l’auto-hébergement. Son adresse peut être remplacée par celle de votre instance compatible.",
        "The DMM music source links to the public catalogue and self-hosting instructions. Its address can be replaced with your compatible instance.",
      ],
    ],
  },
  {
    id: "2026-11-13-torrent-client",
    version: "0.2.37-remix.57.1",
    date: "2026-11-13",
    title: ["Client torrent en option", "Optional torrent client"],
    items: [
      [
        "Nouvelle source, désactivée par défaut : Remix envoie les releases torrent de Prowlarr ou Jackett à qBittorrent ou rTorrent / ruTorrent, puis les lit une fois téléchargées. Films, séries, animés et musique.",
        "New source, off by default: Remix sends torrent releases from Prowlarr or Jackett to qBittorrent or rTorrent / ruTorrent, then plays them once downloaded. Movies, shows, anime and music.",
      ],
      [
        "Jusqu'à trois clients, accès par identifiants ou clé d'API qBittorrent (5.2 et suivants). Ratio et durée de partage par client et par tracker, plafond d'ajouts par jour, cross-seed. Remix ne supprime jamais rien.",
        "Up to three clients, with credentials or a qBittorrent API key (5.2 and later). Ratio and seeding time per client and per tracker, a daily cap on additions, cross-seed. Remix never deletes anything.",
      ],
      [
        "Pendant le téléchargement, Plex, Jellyfin et Emby affichent l'avancement ; la console liste les téléchargements. Sous le seuil de place libre, plus aucun ajout et une alerte part par les notifications d'Ether.",
        "While downloading, Plex, Jellyfin and Emby show the progress; the console lists the downloads. Below the free-space threshold, no more additions and an alert goes out through Ether notifications.",
      ],
      [
        "Le client peut être distant, mais Remix doit voir son dossier de téléchargement (même machine ou partage NFS/SMB). Vos comptes debrid restent en « cache uniquement ». Réglages : Sources → Client torrent.",
        "The client can be remote, but Remix must see its download folder (same machine or NFS/SMB share). Your debrid accounts stay cached-only. Settings: Sources → Torrent client.",
      ],
    ],
  },
  {
    id: "2026-11-13-upstream-sync",
    version: "0.2.37-remix.56.1",
    date: "2026-11-13",
    title: ["Synchronisation Ether réparée", "Ether synchronization repaired"],
    items: [
      [
        "Les nouveautés d’Ether jusqu’au 12 novembre sont intégrées. La synchronisation suit désormais les déplacements de fichiers et détaille les conflits pour préserver les ajouts Remix.",
        "Ether updates through November 12 are integrated. Synchronization now tracks file moves and reports conflicts in detail to preserve Remix additions.",
      ],
    ],
  },
  {
    id: "2026-11-13-subsonic-token-access",
    version: "0.2.37-remix.54.1",
    date: "2026-11-13",
    title: ["Connexion des clients musicaux par jeton", "Token authentication for music clients"],
    items: [
      [
        "Arpeggi et les clients Subsonic utilisant des jetons peuvent se connecter avec un accès musical dédié par spectateur. Créez ou révoquez-le dans Contenus et bibliothèques → Musique → Clients musicaux, sans modifier le mot de passe de votre compte.",
        "Arpeggi and token-authenticated Subsonic clients can connect with dedicated music access per viewer. Create or revoke it under Content & libraries → Music → Music clients without changing your account password.",
      ],
    ],
  },
  {
    id: "2026-11-11-remix-settings-layout",
    version: "0.2.37-remix.53.1",
    date: "2026-11-11",
    title: ["Configuration Remix réorganisée", "Reorganized Remix settings"],
    items: [
      [
        "Les adresses passent à /ether/remix ; vos anciens liens restent utilisables. Les blocs de configuration sont repliés par défaut et leurs titres harmonisés.",
        "Addresses now use /ether/remix; old links still work. Configuration sections start collapsed and share consistent headings.",
      ],
      [
        "iBroadcast rejoint Eclipse et DMM dans les sources musicales. L’adresse Subsonic et les compteurs de bibliothèque sont regroupés dans Contenus et bibliothèques → Musique.",
        "iBroadcast joins Eclipse and DMM in music sources. The Subsonic address and library counts are grouped under Content & libraries → Music.",
      ],
    ],
  },
  {
    id: "2026-11-11-source-cache-resilience",
    version: "0.2.37-remix.52.1",
    date: "2026-11-11",
    title: [
      "Sources plus résilientes et recherche StreamFusion",
      "Resilient sources and StreamFusion search",
    ],
    items: [
      [
        "En cas de panne temporaire, Remix peut reprendre les anciens résultats torrent/NZB pendant 24 heures après leur expiration, avec les vérifications de lecture habituelles.",
        "During temporary outages, Remix can reuse torrent/NZB results for 24 hours after expiry, with normal playback checks.",
      ],
      [
        "La base StreamFusion fournit aussi des candidats par film, saison et épisode. Les preuves de cache debrid sont vérifiées par service et expirent ; un import ne suppose plus une disponibilité AllDebrid.",
        "The StreamFusion database also supplies movie, season and episode candidates. Debrid cache evidence is service-specific and expires; imports no longer assume AllDebrid availability.",
      ],
    ],
  },
  {
    id: "2026-11-11-vostfr-submaker",
    version: "0.2.37-remix.50.1",
    date: "2026-11-11",
    title: ["VOSTFR à la demande avec SubMaker", "On-demand VOSTFR with SubMaker"],
    items: [
      [
        "Dans l’onglet VOSTFR à la demande, une option prépare les sous-titres français des titres choisis avec SubMaker. Elle n’est disponible que si SubMaker est activé avec un manifeste valide.",
        "In the VOSTFR on demand tab, an option prepares French subtitles for the chosen titles with SubMaker. It is only available when SubMaker is enabled with a valid manifest.",
      ],
      [
        "Chaque titre affiche l’état de ses sous-titres : VF disponible, sous-titres annoncés, SRT prêt ou traduit, en préparation, ou rien pour l’instant.",
        "Each title shows its subtitle state: French audio, announced subtitles, SRT ready or translated, preparing, or nothing yet.",
      ],
      [
        "À la lecture, à qualité, langue et score de formats égaux, Remix choisit la release dont le SRT est déjà prêt. Une meilleure release reste prioritaire, même sans sous-titres.",
        "At playback, with equal quality, language and format score, Remix picks the release whose SRT is already ready. A better release still ranks first, even without subtitles.",
      ],
    ],
  },
  {
    id: "2026-11-11-local-media-ibroadcast",
    version: "0.2.37-remix.49.1",
    date: "2026-11-11",
    title: ["Vos médias locaux et iBroadcast", "Your local media and iBroadcast"],
    items: [
      [
        "Ajoutez des dossiers vidéo ou audio montés dans Docker : bibliothèques locales, vidéos personnelles sans TMDB, analyse automatique et lecture sans déplacer vos fichiers.",
        "Add video or audio folders mounted in Docker: Remix/TMDB matching, personal videos preserved without a match, automatic scanning and in-place playback.",
      ],
      [
        "Dossiers et comptes iBroadcast privés par défaut, partage avec certains spectateurs ou tous. Plusieurs comptes personnels et import facultatif des playlists iBroadcast.",
        "Private folders and iBroadcast accounts by default, with optional sharing. Multiple personal accounts and optional iBroadcast playlist imports.",
      ],
    ],
  },
  {
    id: "2026-11-11-display-name",
    version: "0.2.37-remix.48.1",
    date: "2026-11-11",
    title: ["Nom affiché des utilisateurs", "Viewer display names"],
    items: [
      [
        "Sur la fiche d’un utilisateur, le crayon à côté de son nom permet de choisir le nom affiché dans les statistiques, l’activité et les listes. Plex ne l’écrase plus, et les lectures passées prennent le nouveau nom.",
        "On a viewer’s page, the pencil next to their name sets the name shown in statistics, activity and lists. Plex no longer overwrites it, and past plays take the new name.",
      ],
      [
        "La connexion ne change pas. Un champ vide rétablit le nom Plex.",
        "Sign-in does not change. An empty field restores the Plex name.",
      ],
    ],
  },
  {
    id: "2026-11-11-french-rows",
    version: "0.2.37-remix.47.1",
    date: "2026-11-11",
    title: ["Accueil et collections en français", "French Home rows and collections"],
    items: [
      [
        "Le catalogue en français et « lisible uniquement » s’appliquent aussi aux rangées de l’accueil (Tendances, Top 10…), aux collections et aux titres similaires. Un film pas encore sorti en France n’y apparaît plus.",
        "The French and playable-only catalogues now also apply to Home rows (Trending, Top 10…), collections and similar titles. A movie not yet out in France no longer shows there.",
      ],
      [
        "Restent intactes : les collections de sorties à venir, la watchlist, la reprise de lecture et la recherche.",
        "Left alone: upcoming collections, the watchlist, Continue Watching and search.",
      ],
    ],
  },
  {
    id: "2026-11-11-sfr-late-titles",
    version: "0.2.37-remix.46.1",
    date: "2026-11-11",
    title: ["StreamFusion rattrape les titres tardifs", "StreamFusion catches up late titles"],
    items: [
      [
        "Un titre ajouté au catalogue après l’import de ses releases StreamFusion Reborn, par exemple via Tendances, les récupère au passage suivant et devient lisible. La recherche se fait par lots et s’interrompt pendant les lectures.",
        "A title added to the catalogue after its StreamFusion Reborn releases were imported now gets them on the next run and becomes playable. The lookup runs in batches and pauses during playback.",
      ],
    ],
  },
  {
    id: "2026-11-11-unified-history-listening",
    version: "0.2.37-remix.45.1",
    date: "2026-11-11",
    title: ["Un historique commun et un onglet Écoute", "Unified history and a Listening tab"],
    items: [
      [
        "Films, séries et musique partagent le même historique chronologique. Écoute regroupe les tendances et classements musicaux, filtrés par période, année et utilisateur.",
        "Movies, shows and music share one chronological history. Listening groups music trends and rankings, filtered by period, year and user.",
      ],
    ],
  },
  {
    id: "2026-11-10-music-activity",
    version: "0.2.37-remix.44.1",
    date: "2026-11-10",
    title: ["La musique rejoint Activité", "Music joins Activity"],
    items: [
      [
        "Les lectures signalées par Plex, Jellyfin/Emby et Subsonic apparaissent dans En cours. L’onglet Historique affiche aussi les écoutes musicales, avec filtres et pagination. Les sessions sans nouvelles expirent automatiquement.",
        "Playback reported by Plex, Jellyfin/Emby and Subsonic appears in Now playing. History also shows music listens, with filters and pagination. Stale sessions expire automatically.",
      ],
    ],
  },
  {
    id: "2026-11-10-quality-mode-import",
    version: "0.2.37-remix.43.1",
    date: "2026-11-10",
    title: ["Un seul mode de filtrage à la fois", "One filtering mode at a time"],
    items: [
      [
        "Les profils remplacent les critères simples du catalogue quand ils sont activés. Vos anciens critères sont conservés pour revenir au mode simple. Les langues sont mieux alignées.",
        "Enabled profiles replace simple catalogue criteria. Previous criteria are preserved when switching back. Language options are aligned.",
      ],
      [
        "Import AIOStreams depuis une source enregistrée ou un manifest, avec le mot de passe de configuration et aperçu. Formats détaillés, résolutions inconnues, langue originale et annonces de cache sont pris en charge. Les manifests avec variante importent les filtres de base.",
        "Import AIOStreams from a saved source or manifest with the configuration password and a preview. Detailed formats, unknown resolutions, original language and cache hints are supported. Variant manifests import base filters.",
      ],
    ],
  },
  {
    id: "2026-11-10-concerts-precision",
    version: "0.2.37-remix.42.1",
    date: "2026-11-10",
    title: ["Concerts : une sélection plus précise", "Concerts: a more focused selection"],
    items: [
      [
        "Mots-clés de captation et genre Musique pour réduire les fictions. Les anciennes collections standard sont corrigées automatiquement, sans écraser les requêtes personnalisées. Quelques concerts mal renseignés peuvent manquer.",
        "Recorded-performance keywords and the Music genre reduce fiction matches. Existing standard collections are upgraded automatically without overwriting custom queries. Some poorly tagged concerts may be missing.",
      ],
    ],
  },
  {
    id: "2026-11-10-submaker-external-subtitles",
    version: "0.2.37-remix.41.1",
    date: "2026-11-10",
    title: ["Sous-titres externes avec SubMaker", "External subtitles with SubMaker"],
    items: [
      [
        "Instance publique ou auto-hébergée, recherche et traduction facultatives par bibliothèque ou collection. Les sous-titres préparés restent liés à leur release et peuvent être transmis à SeerrCatalog.",
        "Public or self-hosted instance, optional subtitle search and translation per library or collection. Prepared subtitles stay bound to their release and can be sent to SeerrCatalog.",
      ],
    ],
  },
  {
    id: "2026-11-10-quality-profiles",
    version: "0.2.37-remix.40.1",
    date: "2026-11-10",
    title: ["Des filtres de qualité personnalisables", "Custom release quality filters"],
    items: [
      [
        "Langues et qualité : profils globaux, par Films/Séries, bibliothèque ou collection. Formats, codecs, résolution, HDR/DV, taille et regex, avec test de noms de releases.",
        "Languages and quality: global, Movies/Shows, library or collection profiles. Formats, codecs, resolution, HDR/DV, size and regex, with a release-name preview.",
      ],
      [
        "Import des filtres compatibles d’un export JSON AIOStreams, avertissements pour les règles non transposables et modification avant enregistrement.",
        "Import compatible filters from an AIOStreams JSON export, with unsupported-rule warnings and editing before saving.",
      ],
    ],
  },
  {
    id: "2026-11-10-seerrcatalog-hidden-titles",
    version: "0.2.37-remix.39.1",
    date: "2026-11-10",
    title: [
      "SeerrCatalog : import des disponibilités fiabilisé",
      "SeerrCatalog: reliable availability imports",
    ],
    items: [
      [
        "Un titre masqué ou à venir ne bloque plus l’import des disponibilités des autres titres. Les filtres du catalogue et les règles de lecture restent appliqués.",
        "A hidden or upcoming title no longer blocks availability imports for other titles. Catalogue filters and playback rules still apply.",
      ],
    ],
  },
  {
    id: "2026-11-10-seerrcatalog-settings-layout",
    version: "0.2.37-remix.38.1",
    date: "2026-11-10",
    title: ["SeerrCatalog : des réglages regroupés", "SeerrCatalog: grouped settings"],
    items: [
      [
        "Sources → Stremio réunit les disponibilités et la recherche via Remix dans une seule section SeerrCatalog. Chaque fonction conserve sa clé et son activation. Les explications et les étapes de connexion sont simplifiées.",
        "Sources → Stremio groups availability and search via Remix in one SeerrCatalog section. Each feature keeps its own token and switch. Connection instructions are shorter and clearer.",
      ],
    ],
  },
  {
    id: "2026-11-10-scrob-slow-connection",
    version: "0.2.37-remix.37.1",
    date: "2026-11-10",
    title: ["Scrob : connexions lentes", "Scrob: slow connections"],
    items: [
      [
        "Le test du webhook et les envois de lecture attendent désormais jusqu’à 60 secondes au lieu de 15 pour les connexions lentes.",
        "Webhook tests and playback events now wait up to 60 seconds instead of 15 on slow connections.",
      ],
    ],
  },
  {
    id: "2026-11-10-ether-sync-recovered",
    version: "0.2.37-remix.36.1",
    date: "2026-11-10",
    title: ["Mise à jour Ether et compatibilité Remix", "Ether update and Remix compatibility"],
    items: [
      [
        "Les nouveautés d’Ether sont intégrées, dont le décalage des sorties numériques/physiques et les corrections du guide TV. Les filtres Remix, les sections repliables et la préparation groupée des affiches sont conservés.",
        "Ether updates include the digital/physical release offset and TV guide fixes. Remix filters, collapsible sections and batched poster preparation are preserved.",
      ],
    ],
  },
  {
    id: "2026-11-10-stats-searches-readable",
    version: "0.2.37-remix.35.1",
    date: "2026-11-10",
    title: ["Statistiques plus lisibles", "Clearer statistics"],
    items: [
      [
        "Dernières recherches n'affiche plus les sources dont le quota Remix du jour est épuisé : elles ne sont pas interrogées et restent comptées dans Détail par source.",
        "Latest searches no longer lists sources whose daily Remix quota is used up: they are not queried and remain counted in Per-source details.",
      ],
      [
        "Détail par source est replié par défaut ; cliquez sur le titre pour l'ouvrir.",
        "Per-source details are collapsed by default; click the title to open them.",
      ],
      [
        "Le bloc sur le catalogue TMDB explique pourquoi Remix ne cherche pas dans tout TMDB.",
        "The TMDB catalog section explains why Remix doesn't search all of TMDB.",
      ],
    ],
  },
  {
    id: "2026-11-10-scrob-single-connection",
    version: "0.2.37-remix.34.1",
    date: "2026-11-10",
    title: ["Scrob : une seule connexion Jellyfin", "Scrob: one Jellyfin connection"],
    items: [
      [
        "Le parcours explique la connexion Jellyfin unique et le choix des sens de synchronisation dans Scrob. Le webhook temps réel et les bibliothèques limitées à l’historique sont présentés comme facultatifs. Le panneau distingue un accès Jellyfin observé d’une synchronisation terminée et explique les erreurs de connexion liées au proxy.",
        "Setup now explains one Jellyfin connection, with sync directions chosen in Scrob. Real-time webhooks and history-only libraries are explicitly optional. The panel distinguishes observed Jellyfin access from completed sync and explains proxy-related connection errors.",
      ],
    ],
  },
  {
    id: "2026-11-10-seerrcatalog-independent-search-auth",
    version: "0.2.37-remix.33.1",
    date: "2026-11-10",
    title: ["SeerrCatalog : recherches indépendantes", "SeerrCatalog: independent searches"],
    items: [
      [
        "La recherche complémentaire possède maintenant sa propre clé et son propre interrupteur dans Sources → Stremio → Recherches pour SeerrCatalog. Le partage des disponibilités peut rester désactivé. Après mise à jour des deux applications, générez une clé dans SeerrCatalog → Recherche complémentaire et copiez-la dans ce nouveau bloc.",
        "Complementary search now has its own token and switch under Sources → Stremio → Searches for SeerrCatalog. Availability sharing can remain disabled. After updating both applications, generate a token in SeerrCatalog → Complementary search and copy it into this new section.",
      ],
    ],
  },
  {
    id: "2026-11-10-statistics-dashboard",
    version: "0.2.37-remix.32.1",
    date: "2026-11-10",
    title: ["Les statistiques vous accueillent", "Statistics welcome you"],
    items: [
      [
        "Le menu Remix ouvre directement les Statistiques. Des anneaux colorés montrent la progression des recherches pour les films, séries et animes ; l’historique adopte des barres fines dégradées. Les filtres et valeurs cumulées restent disponibles.",
        "The Remix menu now opens Statistics. Coloured rings show search progress for movies, shows and anime, while history uses slim gradient bars. Filters and cumulative values remain available.",
      ],
    ],
  },
  {
    id: "2026-11-10-scrob-refresh-status",
    version: "0.2.37-remix.31.1",
    date: "2026-11-10",
    title: [
      "Scrob : état actualisé et rafraîchissement Jellyfin",
      "Scrob: live status and Jellyfin refresh",
    ],
    items: [
      [
        "Le dernier accès Jellyfin et l’état du webhook sont distingués et actualisés sans F5. La demande de rafraîchissement du catalogue virtuel ne renvoie plus une erreur 404. Les listes d’épisodes sans tri utilisent la pagination rapide au lieu de parcourir toutes les séries. Pull reste l’action d’import dans Scrob.",
        "Latest Jellyfin access and webhook status are distinguished and refreshed without reloading. Virtual catalogue refresh requests no longer return 404. Episode lists without an explicit sort use fast pagination instead of walking every series. Pull remains the action that imports into Scrob.",
      ],
    ],
  },
  {
    id: "2026-11-10-scrob-bidirectional",
    version: "0.2.37-remix.30.1",
    date: "2026-11-10",
    title: ["Scrob dans les deux sens", "Bidirectional Scrob"],
    items: [
      [
        "Créez les identifiants Jellyfin de chaque spectateur depuis les réglages Scrob. Le retour des statuts vus et des notes retrouve précisément les épisodes par série, saison et numéro. L’aide distingue la connexion complète du simple webhook.",
        "Create each viewer’s Jellyfin credentials from Scrob settings. Incoming watched status and ratings resolve the exact episode by series, season and number. Setup help distinguishes a full connection from a webhook alone.",
      ],
    ],
  },
  {
    id: "2026-11-10-seerrcatalog-delegated-search",
    version: "0.2.37-remix.29.1",
    date: "2026-11-10",
    title: ["SeerrCatalog : recherche complémentaire", "SeerrCatalog: complementary search"],
    items: [
      [
        "SeerrCatalog peut demander à Remix de compléter une recherche sans résultat dans les langues principales, via ses indexeurs dont Prowlarr. La clé partagée protège ce retour ; les budgets et les règles de validation SeerrCatalog restent appliqués. À activer et tester dans les paramètres SeerrCatalog.",
        "SeerrCatalog can ask Remix to complement searches with no primary-language results, using its indexers including Prowlarr. The shared token protects this response; budgets and SeerrCatalog confirmation rules still apply. Enable and test it in SeerrCatalog settings.",
      ],
    ],
  },
  {
    id: "2026-11-10-risky-titles",
    version: "0.2.37-remix.28.1",
    date: "2026-11-10",
    title: ["Titres à une seule release", "Titles with a single release"],
    items: [
      [
        "Nouvelle option dans le catalogue lisible : afficher aussi les titres qui n’ont pas le minimum de releases, en prévenant les spectateurs par « ⚠ 1 source » dans le résumé, un badge « 1 SOURCE » sur les affiches Ether, ou les deux.",
        "New playable-catalogue option: also show titles below the minimum number of releases, warning viewers with “⚠ 1 source” in the summary, a “1 SOURCE” badge on Ether posters, or both.",
      ],
      [
        "Les réglages d’indexation et les statistiques précisent que le catalogue local est limité par Ether (Masquer les titres obscurs), pas par Remix.",
        "Indexing settings and statistics now explain that Ether, not Remix, limits the local catalogue (Hide obscure titles).",
      ],
    ],
  },
  {
    id: "2026-11-10-seerrcatalog-permanent-availability",
    version: "0.2.37-remix.27.1",
    date: "2026-11-10",
    title: ["SeerrCatalog : disponibilité confirmée", "SeerrCatalog: confirmed availability"],
    items: [
      [
        "Une disponibilité confirmée par SeerrCatalog reste acquise jusqu’au retrait du titre ou à la désactivation de l’intégration. Les liens de lecture expirent toujours après 30 minutes ; aucune nouvelle recherche d’indexation n’est nécessaire.",
        "Availability confirmed by SeerrCatalog persists until the title is removed or the integration is disabled. Playback links still expire after 30 minutes; no new indexing search is needed.",
      ],
    ],
  },
  {
    id: "2026-11-10-indexer-whole-catalogue",
    version: "0.2.37-remix.26.1",
    date: "2026-11-10",
    title: ["L’indexation parcourt tout le catalogue", "Indexing covers the whole catalogue"],
    items: [
      [
        "Avec le catalogue en français, les titres étrangers sans VF connue n’étaient jamais cherchés : surtout des séries. L’indexation les parcourt désormais pour leur trouver une VF.",
        "With the French catalogue, foreign titles without a known French release were never searched, mostly TV shows. Indexing now goes through them to find one.",
      ],
    ],
  },
  {
    id: "2026-11-10-playlists-palettes",
    version: "0.2.37-remix.25.1",
    date: "2026-11-10",
    title: ["Des thèmes plus doux et vos playlists", "Softer themes and your playlists"],
    items: [
      [
        "Six palettes au choix dans Apparence, chacune en clair ou sombre, avec aperçu immédiat et mémorisation par navigateur.",
        "Six palettes in Appearance, each with light and dark modes, instant previews and browser-local preferences.",
      ],
      [
        "Playlists : découverte Deezer, connexion Spotify personnelle, imports par lien ou fichier CSV/XSPF. Aperçu avant validation, choix du spectateur et suivi des titres retrouvés ou manquants.",
        "Playlists: Deezer discovery, personal Spotify connection, link and CSV/XSPF imports. Preview before confirming, viewer selection and matched/unmatched track progress.",
      ],
      [
        "Les imports créent des copies personnelles sans remplacer les autres playlists. Les profils Deezer publics, Last.fm et ListenBrainz conservent leur synchronisation automatique.",
        "Imports create personal copies without replacing other playlists. Public Deezer profiles, Last.fm and ListenBrainz keep their automatic sync.",
      ],
    ],
  },
  {
    id: "2026-11-10-search-queues-indexing",
    version: "0.2.37-remix.24.1",
    date: "2026-11-10",
    title: ["Une recherche lance l’indexation", "Searching starts indexing"],
    items: [
      [
        "Une recherche dans Plex ou Jellyfin fait passer en tête de file les 5 premiers titres trouvés, s’ils n’ont jamais été cherchés ou n’avaient rien donné il y a plus de 6 h.",
        "A Plex or Jellyfin search moves the first 5 titles found to the front of the indexing queue, if they were never searched or found nothing more than 6 h ago.",
      ],
      [
        "Le README explique quels titres sont affichés et dans quel ordre ils sont cherchés.",
        "The README explains which titles are shown and in which order they are searched.",
      ],
    ],
  },
  {
    id: "2026-11-09-seerrcatalog-connection-test",
    version: "0.2.37-remix.23.1",
    date: "2026-11-09",
    title: ["Tester la connexion à SeerrCatalog", "Test the SeerrCatalog connection"],
    items: [
      [
        "Un bouton vérifie la clé et le flux avec les réglages enregistrés. Les champs adresse et clé sont alignés ; seule l’adresse de base est nécessaire.",
        "A button checks the token and feed using saved settings. Address and token fields are aligned; only the base address is required.",
      ],
    ],
  },
  {
    id: "2026-11-09-collapsible-source-blocks",
    version: "0.2.37-remix.22.1",
    date: "2026-11-09",
    title: ["Des blocs repliables dans les sources", "Collapsible source sections"],
    items: [
      [
        "Dans Sources → Stremio, Indexeurs et Indexation, chaque bloc se replie et se déplie depuis son titre, sans perdre les réglages en cours de saisie.",
        "Under Sources → Stremio, Indexers and Indexing, each section can be collapsed or expanded from its title without losing unsaved settings.",
      ],
    ],
  },
  {
    id: "2026-11-09-seerrcatalog-integration",
    version: "0.2.37-remix.19.1",
    date: "2026-11-09",
    title: [
      "SeerrCatalog partage ses résultats avec Remix",
      "SeerrCatalog shares its results with Remix",
    ],
    items: [
      [
        "Dans Sources → Stremio, activez l’intégration facultative SeerrCatalog : disponibilités sans recherche en double, sources récentes réutilisées à la lecture, reprise des modifications et suppressions après une coupure.",
        "Under Sources → Stremio, enable the optional SeerrCatalog integration: availability without duplicate searches, recent streams reused for playback, and recovery of changes and deletions after outages.",
      ],
      [
        "Les deux interfaces et les README proposent les liens GitHub SeerrCatalog et Ether Remix, ainsi que les étapes de connexion.",
        "Both interfaces and READMEs include SeerrCatalog and Ether Remix GitHub links and connection instructions.",
      ],
    ],
  },
  {
    id: "2026-11-09-client-browsing",
    version: "0.2.37-remix.10.1",
    date: "2026-11-09",
    title: ["Navigation plus rapide dans Plex et Jellyfin", "Faster browsing in Plex and Jellyfin"],
    items: [
      [
        "Les badges des affiches sont préparés par page : moins de lectures répétées des collections et des épisodes, avec les états propres à chaque spectateur.",
        "Poster badges are prepared per page, reducing repeated collection and episode reads while preserving each viewer’s state.",
      ],
      [
        "Le catalogue lisible uniquement recherche directement les titres éligibles pour accélérer les listes et leurs compteurs, avec les mêmes filtres et exceptions de langue.",
        "The playable-only catalogue looks up eligible titles directly to speed up lists and counts, preserving language filters and exceptions.",
      ],
    ],
  },
  {
    id: "2026-11-09-unread-notes",
    version: "0.2.37-remix.6.1",
    date: "2026-11-09",
    title: [
      "Des réglages plus clairs et uniquement les nouveautés non lues",
      "Clearer settings and only unread updates",
    ],
    items: [
      [
        "La popup affiche uniquement les nouveautés depuis votre dernière version lue. Les notes déjà consultées restent dans l’historique, accessible à la demande.",
        "The popup only shows updates since your last read version. Previously read notes remain available in the optional history.",
      ],
      [
        "Sources musicales regroupées : Eclipse, DMM / Real-Debrid avec ses comptes associés, puis les autres sources. Le diagnostic audio reste commun.",
        "Music sources grouped into Eclipse, DMM / Real-Debrid with its linked accounts, and other sources. Audio diagnostics remain shared.",
      ],
      [
        "Dans Debrid, affichez puis masquez la clé API du compte sélectionné. La clé reste masquée dans la configuration ordinaire.",
        "Under Debrid, show or hide the selected account’s API key. Normal configuration responses keep keys masked.",
      ],
      [
        "Les sources importées se filtrent et se trient aussi par contenus concernés. Priorité de recherche est repliable et l’encart générique sur les instances Stremio a été retiré.",
        "Imported sources can also be filtered and sorted by content. Search priority is collapsible and the generic Stremio instance notice has been removed.",
      ],
    ],
  },
  {
    id: "2026-11-09-iptv-editor",
    version: "0.2.37-remix.5.1",
    date: "2026-11-09",
    title: [
      "Sources Stremio simplifiées et IPTV corrigé",
      "Simpler Stremio sources and IPTV fixed",
    ],
    items: [
      [
        "Les fournisseurs IPTV s’ouvrent et s’enregistrent depuis Sources → IPTV ; la catégorie reste sélectionnée à la fermeture du formulaire.",
        "IPTV providers open and save under Sources → IPTV; the category stays selected when closing the editor.",
      ],
      [
        "Ajoutez librement vos addons dans Sources → Stremio avec leur manifest. Les suggestions de fournisseurs ont été retirées.",
        "Add any addon under Sources → Stremio using its manifest. Provider suggestions have been removed.",
      ],
    ],
  },
  {
    id: "2026-11-09-sources-sync",
    version: "0.2.37-remix.4.1",
    date: "2026-11-09",
    title: ["Sources réunies et navigation simplifiée", "Unified sources and simpler navigation"],
    items: [
      [
        "Un seul accès aux sources dans Remix : les comptes et addons Ether sont réutilisés, avec les sources musicales et l’indexation.",
        "One source entry in Remix reuses Ether accounts and addons, alongside music sources and background indexing.",
      ],
      [
        "Statistiques Animes : carte dédiée, historique par période ou cumulé et filtre par source, sans double comptage. Six onglets : Sources, Langues et qualité, VOSTFR à la demande, Contenus et bibliothèques, Statistiques, Notifications et suivi.",
        "Anime statistics: dedicated card, period or cumulative history and source filtering, without double counting. Six tabs: Sources, Languages & quality, On-demand subtitles, Content & libraries, Statistics, Notifications & tracking.",
      ],
      [
        "Sélection des sources d’indexation regroupée par catégorie, avec tri et indication des contenus concernés.",
        "Background indexing sources can be filtered and sorted by category, with their relevant content shown.",
      ],
      [
        "Les anciens liens restent utilisables. Les nouveautés d’Ether sont intégrées ; la synchronisation conserve mieux les traductions du fork.",
        "Existing links keep working. Ether changes are integrated; synchronization better preserves fork translations.",
      ],
    ],
  },
  {
    id: "2026-11-09-animes",
    version: "0.2.37-remix.3.1",
    date: "2026-11-09",
    title: ["Les animés rejoignent Ether-Remix", "Anime joins Ether-Remix"],
    items: [
      [
        "Les sources distinguent les instances publiques et proposent les liens d’auto-hébergement disponibles.",
        "Sources identify public instances and link to available self-hosting projects.",
      ],
      [
        "Onglet À la demande : les exceptions VOSTFR sont séparées du catalogue FR/MULTi. Chaque ajout lance une recherche prioritaire si l’indexation est active.",
        "On demand tab: subtitled exceptions are separate from the French/MULTi catalogue. Each addition queues a priority search when indexing is enabled.",
      ],
      [
        "Onglet Animes : bibliothèques et collections TMDB, avec vos critères de langue FR/MULTi.",
        "Anime tab: TMDB libraries and collections, respecting your language criteria.",
      ],
      [
        "Ajout libre des addons Stremio, avec priorité et sources partagées.",
        "Add any Stremio addon, with shared sources and priorities.",
      ],
      [
        "Ce panneau présente les nouveautés après chaque livraison et reste accessible avec le bouton Nouveautés.",
        "This panel presents changes after each release and remains available from the What's new button.",
      ],
    ],
  },
  {
    id: "2026-11-09-remix",
    version: "0.2.37-remix.3.1",
    date: "2026-11-09",
    title: ["Accent devient Ether-Remix", "Accent becomes Ether-Remix"],
    items: [
      [
        "Nouvelle identité, nouveaux logos et image Docker publique pour amd64 et arm64.",
        "New identity, new logos and public Docker image for amd64 and arm64.",
      ],
      [
        "Stats : comparaison TMDB, historique par jour, semaine, mois et année, par média et source, en valeurs simples ou cumulées.",
        "Stats: TMDB comparison, daily, weekly, monthly and yearly history by media and source, with period totals or cumulative values.",
      ],
      [
        "Sources musicales communautaires, DMM avec Real-Debrid, playlists et API Subsonic.",
        "Community music sources, DMM with Real-Debrid, playlists and Subsonic API.",
      ],
    ],
  },
] as const;

type Release = (typeof REMIX_UPDATES)[number];
const noteVersion = (release: Release, running: string) =>
  release.version === "current" ? running.replace(/^v/, "") : release.version;
function availableNotes(version: string): Release[] {
  return REMIX_UPDATES.filter(
    (release) => (compareUpdateVersions(noteVersion(release, version), version) ?? 0) <= 0,
  );
}
function loadProgress(version: string): ReadProgress {
  const raw = localStorage.getItem(READ_KEY);
  if (raw) {
    try {
      const value = JSON.parse(raw);
      if (
        typeof value?.version === "string" &&
        Array.isArray(value.ids) &&
        value.ids.every((id: unknown) => typeof id === "string")
      ) {
        if (compareUpdateVersions(value.version, value.version) !== 0) {
          value.version = REMIX_UPDATES.filter(
            (r) => r.version !== "current" && value.ids.includes(r.id),
          ).reduce(
            (latest, r) =>
              (compareUpdateVersions(r.version, latest) ?? 1) > 0 ? r.version : latest,
            "",
          );
        }
        return value;
      }
    } catch {
      /* Reprendre l’ancien repère si la nouvelle valeur est invalide. */
    }
  }
  const legacy = localStorage.getItem(SEEN_KEY);
  const release = REMIX_UPDATES.find((r) => r.id === legacy);
  if (release)
    return {
      version: noteVersion(release, version),
      ids: REMIX_UPDATES.slice(REMIX_UPDATES.indexOf(release)).map((r) => r.id),
    };
  if (legacy && compareUpdateVersions(legacy, legacy) === 0) return { version: legacy, ids: [] };
  // Un ancien identifiant retiré ne doit pas ressusciter tout l’historique.
  return { version: "", ids: legacy ? REMIX_UPDATES.slice(1).map((r) => r.id) : [] };
}
function unreadNotes(version: string, read: ReadProgress): Release[] {
  return availableNotes(version).filter(
    (release) =>
      !read.ids.includes(release.id) &&
      (compareUpdateVersions(noteVersion(release, version), read.version) ?? 1) > 0,
  );
}

export function RemixUpdates({ version }: { version: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [open, setOpen] = useState(false);
  const [shown, setShown] = useState<Release[]>([]);
  const [history, setHistory] = useState(false);
  const [read, setRead] = useState<ReadProgress>({ version: "", ids: [] });
  useEffect(() => {
    try {
      const progress = loadProgress(version);
      const notes = unreadNotes(version, progress);
      setRead(progress);
      setShown(notes);
      setHistory(false);
      setOpen(notes.length > 0);
    } catch {
      /* L’accès manuel reste disponible si le stockage est bloqué. */
    }
  }, [version]);
  useEffect(() => {
    if (open && !dialog.current?.open) dialog.current?.showModal();
    else if (!open && dialog.current?.open) dialog.current.close();
  }, [open]);
  const openUnread = () => {
    let progress = read;
    try {
      progress = loadProgress(version);
    } catch {
      /* Stockage facultatif. */
    }
    setRead(progress);
    setShown(unreadNotes(version, progress));
    setHistory(false);
    setOpen(true);
  };
  const close = () => {
    if (shown.length) {
      let previous = read;
      try {
        previous = loadProgress(version);
      } catch {
        /* Stockage facultatif. */
      }
      const progress = {
        version:
          compareUpdateVersions(version, version) !== 0 ||
          (compareUpdateVersions(previous.version, version) ?? -1) > 0
            ? previous.version
            : version.replace(/^v/, ""),
        ids: [...new Set([...previous.ids, ...shown.map((r) => r.id)])],
      };
      setRead(progress);
      try {
        localStorage.setItem(READ_KEY, JSON.stringify(progress));
        if ((compareUpdateVersions(progress.version, version) ?? 0) <= 0)
          localStorage.setItem(SEEN_KEY, REMIX_UPDATES[0].id);
      } catch {
        /* Stockage facultatif. */
      }
    }
    setOpen(false);
    dialog.current?.close();
  };
  return (
    <>
      <Button
        variant="ghost"
        size="sm"
        onClick={openUnread}
        aria-label={L("Nouveautés Ether-Remix", "Ether-Remix what's new")}
      >
        <Sparkles size={16} aria-hidden />{" "}
        <span className="hidden sm:inline">{L("Nouveautés", "What's new")}</span>
      </Button>
      <dialog
        ref={dialog}
        aria-labelledby="remix-updates-title"
        onCancel={(event) => {
          event.preventDefault();
          close();
        }}
        onClose={() => setOpen(false)}
        className="m-auto w-[calc(100%-2rem)] max-w-2xl max-h-[85dvh] overflow-y-auto rounded-2xl border border-border bg-bg p-0 text-fg shadow-xl backdrop:bg-black/60"
      >
        <div className="flex items-center justify-between gap-4 border-b border-border p-5">
          <h2 id="remix-updates-title" className="text-lg font-semibold">
            {L("Nouveautés Ether-Remix", "What's new in Ether-Remix")}
          </h2>
          <Button variant="ghost" size="sm" onClick={close} aria-label={L("Fermer", "Close")}>
            <X size={18} />
          </Button>
        </div>
        <div className="space-y-6 p-5">
          {shown.length === 0 ? (
            <p className="text-sm text-fg-muted">
              {L(
                "Vous avez déjà lu toutes les nouveautés de cette version.",
                "You have already read all updates for this version.",
              )}
            </p>
          ) : null}
          {shown.map((release) => (
            <section key={release.id}>
              <time className="text-xs text-fg-muted" dateTime={release.date}>
                {new Date(`${release.date}T12:00:00`).toLocaleDateString(getLocale(), {
                  dateStyle: "long",
                })}{" "}
                · v{noteVersion(release, version)}
              </time>
              <h3 className="mt-1 font-semibold">{L(release.title[0], release.title[1])}</h3>
              <ul className="mt-2 list-disc space-y-2 pl-5 text-sm text-fg-muted">
                {release.items.map((item) => (
                  <li key={item[1]}>{L(item[0], item[1])}</li>
                ))}
              </ul>
            </section>
          ))}
        </div>
        <div className="flex flex-wrap justify-between gap-3 border-t border-border p-4">
          <Button
            variant="ghost"
            onClick={() => {
              if (history) openUnread();
              else {
                setShown(availableNotes(version));
                setHistory(true);
              }
            }}
          >
            {history
              ? L("Nouveautés non lues", "Unread updates")
              : L("Historique complet", "Full history")}
          </Button>
          <Button onClick={close}>{L("J’ai compris", "Got it")}</Button>
        </div>
      </dialog>
    </>
  );
}
