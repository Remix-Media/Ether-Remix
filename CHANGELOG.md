# Changelog

## Ether-Remix - 2026-12-29

- Dans [Silo](docs/pse/SILO.fr.md), un épisode quitté pendant son générique de fin est marqué comme vu quand le début du générique est connu. Sinon, la règle des 90 % s’applique toujours. Aucune action requise.
- Les listes de collections s’ouvrent plus vite avec le filtre "lisible uniquement", surtout avec un grand catalogue. Les titres affichés restent les mêmes. Merci à [foXaCe](https://github.com/foXaCe) pour cette [optimisation](https://github.com/Remix-Media/Ether-Remix/pull/399).
- Avec PostgreSQL, le filtre français peut de nouveau chercher les versions MULTi et tenir compte du choix des doublages québécois.
- PostgreSQL. Remix peut de nouveau initialiser ou mettre à niveau les plugins et le suivi Plex. Les tâches des plugins conservent leurs horaires. L’index de recherche retrouve les films d’une saga et accepte les grands identifiants StreamFusion. Le nombre de titres affiché tient compte des dossiers partagés avec chaque lecteur. Si le démarrage avait échoué, relancez Remix après la mise à jour en conservant votre base.
- [Sous-titres](docs/pse/REQUESTS.fr.md#sous-titres-de-secours-avec-whisper). Sur PostgreSQL, SubMaker peut de nouveau programmer ses recherches. Seules les tâches enregistrées entament son quota quotidien. Si SubMaker cible une autre langue, les sous-titres français de Whisper restent disponibles à la lecture. Une piste française prête dans SubMaker garde la priorité. La page VOSTFR indique la présence de pistes et de sous-titres français même si une autre langue est choisie pour la traduction. Remix reconnaît mieux les mentions de langue avant le titre. Le délai de six heures de Whisper survit à un redémarrage. Il s’applique aussi en cas d’erreur de décodage ou de traduction. Si Whisper détecte une coupure du flux HTTP, il ne publie pas de sous-titres partiels et peut reprendre dès la prochaine lecture.
- [Livres SeerrNG](docs/pse/REQUESTS.fr.md). Remix propose les livres locaux autorisés même si vous désactivez le streaming distant. Le bouton distingue la lecture d’un livre existant de la demande d’une édition, quel que soit son titre. Remix signale une erreur si le chiffrement des choix de sources échoue. Il vérifie qu’un seul fichier du transfert correspond au livre. Si Piper manque de place, libérez de l’espace pour permettre la reprise. Si Piper refuse un EPUB, les demandes liées reviennent en attente de validation. Vérifiez le fichier et la voix avant de confirmer à nouveau. Si un compte Libnup ne répond pas avant l’envoi ou refuse le livre faute de place, Remix essaie les autres comptes autorisés.
- [Lecteur de livres audio](docs/pse/AUDIOBOOKS.fr.md). Une sauvegarde sans réponse ne bloque plus le lecteur. Après 10 secondes, rechargez la reprise du serveur pour vérifier la position enregistrée. Si ce chargement dépasse 30 secondes, le lecteur conserve la position locale et vous permet de réessayer. Après une coupure réseau, vous pouvez réessayer la sauvegarde même si la lecture démarre. Si le rechargement échoue pendant l’ouverture du livre, le lecteur garde la position de reprise. Remix écarte les tables de pistes et les listes de chapitres M4B ambiguës. Relancez l’analyse du dossier des livres audio pour que Plex affiche l’auteur corrigé avec Audnexus sur chaque piste du livre.
- [Transferts](docs/pse/LIBNUP.fr.md). En mode streaming prioritaire, Remix enregistre le titre ou l’épisode avant l’envoi d’une vidéo à Libnup pour retrouver le transfert après un redémarrage. Changer de clé ou de compte ne renvoie plus le même torrent ou NZB déjà réservé, même si Libnup a confirmé l’envoi. Cette protection reste active après un redémarrage sans priorité au streaming. Si la réponse d’Hydranos manque, choisir une autre édition du même titre depuis un plugin ne déclenche plus de deuxième envoi. Quand Libnup fournit les fichiers terminés, une vérification simultanée ne bloque plus le titre. La liste affiche le fichier et le mode de lecture dès leur sélection, même si l’enregistrement est encore en cours. Quand Libnup manque de place, le relais vers Hydranos accepte aussi les identifiants BitTorrent en base32. Remix reconnaît le même torrent après redémarrage, même si sa référence passe en hexadécimal. Pour les livres et les vidéos, Remix vérifie que le client Hydranos retenu possède une seule copie du torrent et que son moteur est bien VPN1. Si la confirmation manque, Remix conserve la réservation sans relancer le téléchargement.
- [Silo](docs/pse/SILO.fr.md) propose les profils du groupe de spectateurs, avec contrôle du PIN. Chaque profil retrouve son historique, ses collections et ses saisons vues. Retirer un titre de l’accueil conserve la position de lecture et protège la progression plus récente d’un autre appareil.
- Les langues annoncées avant l’analyse du fichier restent sélectionnables dans Silo. Remix tient compte des variantes régionales des pistes et des logos, reconnaît davantage de noms de codecs et conserve les affiches localisées des grands catalogues dans un cache limité en mémoire.
- La TV en direct présente les chaînes récemment regardées en premier. Silo affiche le logo entier et le programme en cours. Les noms corrigés et la cadence départagent les flux lors des fusions. Pour les logos hébergés sur le réseau local, indiquez les adresses autorisées dans les réglages TV.
- En cas de pauses répétées à domicile, le diagnostic de lecture invite à vérifier la source et le Wi-Fi. La chronologie distingue les appareils locaux et distants.

## Ether-Remix - 2026-12-28

- [Demandes vidéo](docs/pse/REQUESTS.fr.md#recherche-par-étapes-et-lecture). En mode actif par étapes, Remix et SeerrCatalog partagent les mêmes budgets. Deux annonces PRE distinctes pour le même film ou épisode à la qualité demandée peuvent arrêter la veille. Pour trouver un fichier, Remix conserve les liens RSS correspondants et peut encore consulter les indexeurs Prowlarr autorisés si les références locales sont insuffisantes. Les recherches concurrentes partagent le même plafond sur SQLite et PostgreSQL. Le suivi des quotas et de l’activité fonctionne aussi sur PostgreSQL.
- [Lecture et téléchargements](docs/pse/LIBNUP.fr.md#téléchargement-et-lecture). En mode streaming prioritaire, Remix évite de relancer un téléchargement vidéo en passant d’Usenet à BitTorrent ou en changeant d’édition. Les torrents des plugins passent aussi par Libnup. Un manque de place confirmé permet le repli sur Hydranos 4.10.0 ou plus récent avec VPN1. Après un redémarrage, Remix vérifie les envois non confirmés auprès du même client Hydranos. Un NZB déjà suivi reste lisible si le compte passe en mode cache uniquement. La musique reste en streaming et utilise HiFi si c’est la seule source encore active.
- [Livres SeerrNG](docs/pse/REQUESTS.fr.md#recherche-par-étapes-et-lecture). Cherchez d’abord une édition audio en streaming ou choisissez un EPUB à convertir avec Piper, directement ou via EbookRequest. Les téléchargements respectent le mode cache uniquement. Un arrêt pendant le contrôle d’espace laisse le livre à confirmer. Le suivi des livres respecte les pauses du compte Libnup. Un livre en cours sur Hydranos bloque un second envoi à Libnup. Remix protège les transferts partagés et réessaie une fois l’analyse d’un livre importé avant de demander une vérification manuelle. Si une réponse de Piper se perd, Remix retrouve la conversion par son numéro. Une réservation que le moteur confirme inutilisée permet de reprendre après une coupure. En cas de réponse incertaine, vérifiez la file et le compte d’origine avant tout nouvel envoi.
- [Livres audio locaux](docs/pse/AUDIOBOOKS.fr.md). Plex retrouve les M4B des dossiers autorisés sur l’accueil et dans les playlists. Les livres importés sans titre intégré reprennent celui de la demande SeerrNG. Le lecteur Remix distingue les chapitres même s’ils commencent au même instant et conserve la bonne position si la partie suivante ne s’ouvre pas.
- [Sous-titres de secours](docs/pse/REQUESTS.fr.md#sous-titres-de-secours-avec-whisper). SubMaker reconnaît mieux le français et distingue les échecs de langue et de correspondance. Après activation, whisper.cpp attend la fin de la recherche de sous-titres français de SubMaker avant de transcrire la première piste audio en local. Il conserve le décalage initial de la piste audio. Seul le texte est transmis à OpenRouter pour traduction via des modèles gratuits. Si le quota est épuisé, attendez son renouvellement et la fin du délai de six heures par fichier avant de relancer la lecture du même fichier. Rouvrez la vidéo une fois les sous-titres prêts.
- [Films doublés seulement en VFQ](docs/pse/CATALOGUE.fr.md). Une option du catalogue "lisible uniquement", éteinte par défaut, masque les films dont aucune release n’annonce de VF de France. Les séries, les films tournés en français et les installations qui acceptent la VFQ ne changent pas.
- Remix vérifie désormais la version minimale requise par chaque plugin en utilisant la version d’Ether intégrée. Si une installation a été refusée pour ce motif, relancez-la uniquement si la version intégrée satisfait ce minimum. Sinon, attendez une mise à jour de Remix qui intègre la version requise.

## Ether-Remix - 2026-12-27

- [Assistant de configuration](docs/pse/SETUP.fr.md#choisir-comment-indexer-les-releases). Vérifiez la couverture locale des Alkodiques et préparez les imports seuls ou une recherche par étapes. Les choix de sources et de protocoles suivent chaque usage, y compris les configurations mixtes. Les annonces PRE ne suffisent plus à valider un cache, une lecture ou une demande.
- [Quotas par indexeur Prowlarr](docs/pse/SETUP.fr.md#quotas-prowlarr). Les limites glissantes de recherche et de grab complètent les plafonds locaux. Les recherches musicales respectent les sources actives et les pauses. Une sélection vide par étapes ou un budget inconnu bloque les appels de fond à Prowlarr. Les sondes de liens débridés sont suspendues en mode passif ou par étapes.

## Ether-Remix - 2026-12-26

- [Demandes par personne](docs/pse/REQUESTS.fr.md#une-bibliothèque-par-demandeur). Dans Contenus visibles, choisissez un demandeur Seerr ou SeerrNG par bibliothèque sur un même profil Remix. Lors de la confirmation d’un album, vous pouvez inclure le demandeur identifié dans le nom de la playlist.

- [Assistant de configuration en bêta](docs/pse/SETUP.fr.md) sur **Remix → Accueil**. Combinez lecture, téléchargement et fichiers existants par contenu. Le parcours guidé indique les accès manquants et le mode expert réunit les outils. Les réglages s’ouvrent dans un autre onglet. L’assistant classique reste accessible dans Autres options. [Partagez vos retours](https://github.com/Remix-Media/Ether-Remix/issues/new) sans identifiants ni liens privés.

- [Albums et livres depuis SeerrNG](docs/pse/REQUESTS.fr.md#albums-et-livres-dans-seerrng). Remix émule DroppedNeedle et BookOrbit. Le propriétaire choisit le destinataire de la playlist ou une édition audio française et peut programmer la conversion automatique des EPUB avec Piper local.
- [Connecteur Seerr et SeerrNG](docs/pse/REQUESTS.fr.md) facultatif. Remix vérifie le jeton auprès de Plex.tv et conserve cette validation pendant une minute au maximum. Le portail retire le bouton d’annulation dès confirmation. Après l’audit des associations, le scanner suit les changements de sources par lots. Les demandes SeerrNG limitées à certains épisodes respectent la sélection. Remix contrôle aussi les saisons après envoi et masque l’historique quand l’import est coupé. Remix vérifie les sources actives dès le démarrage et conserve les résultats VOSTFR du cache quand la recherche est indisponible. La bibliothèque Demandes regroupe les résultats avec ceux de SeerrCatalog. Dans Sources > Gestion des demandes, le guide explique comment afficher les disponibilités avant toute demande avec Plex ou Jellyfin émulé sans compte Plex. Le mode Jellyfin conserve les changements en attente au-delà des 12 fiches par scan récent, même après un passage par Plex avec import actif et empreinte valide. Les épisodes spéciaux ne bloquent pas le suivi des saisons ordinaires. Utilisez HTTPS hors réseau privé et renouvelez toutes les clés, y compris les clés personnelles SeerrNG, lors d’un changement de serveur. Le portail signale les envois et annulations sans confirmation. Une reprise modifiée après simulation doit être vérifiée à nouveau. Le portail personnel et la publication des statuts se configurent séparément.

## Ether-Remix - 2026-12-23

- « Modèles » propose des « Rangées à ajouter », à commencer par l’hommage à Clint Eastwood (69 films). La rangée s’ajoute à l’accueil sans remplacer les autres ; choisissez son emplacement et son public puis enregistrez. Aucune action requise.

## Ether-Remix - 2026-12-22

- Si TMDB refuse une page au-delà de sa limite, Remix conserve les résultats accessibles et poursuit la synchronisation des jours suivants. Les reprises bloquées à la page 1001 repartent automatiquement. Les modifications inaccessibles peuvent laisser certaines fiches obsolètes.

## Ether-Remix - 2026-12-21

- Les badges dessinés sur les affiches suivent la langue du catalogue : avec le français, « NEW SEASON » devient « NOUVELLE SAISON », « NEW EPISODE » « NOUVEL ÉPISODE », « NEW RELEASE » « NOUVEAUTÉ », « LEAVING ROW » « QUITTE LA RANGÉE » et « PLAYED » « VU ». Les autres langues gardent l’anglais. Aucune action requise.

- Les bibliothèques Ether et les bibliothèques Remix se gèrent désormais depuis l'espace Bibliothèques commun. Ether conserve ses filtres de sources et Remix ses associations de collections aux bibliothèques publiées ; Contenus > Toutes les bibliothèques ouvre directement cet espace.

- Pour les résultats StreamFusion Reborn lus depuis PostgreSQL, les entrées non expirées de `debrid_cache` indiquent désormais les débrideurs susceptibles d'avoir déjà le fichier. Cet état reste un indice : le fournisseur configuré vérifie toujours la lecture avant de servir le fichier.

- Sur SQLite, le démarrage ne dépend plus des statistiques parfois périmées de l'index des collections pour construire l'index de recherche des titres. Les grandes bases ne restent plus bloquées cinq minutes sur la préparation de la recherche.

- Si l'adresse enregistrée d'un Plex Media Server ne répond plus, Remix récupère automatiquement une autre adresse HTTPS publiée par Plex.tv pour le même serveur, la vérifie avec le jeton propriétaire et reprend la synchronisation. Aucune action requise tant qu'une adresse publiée reste accessible.

- Avec le filtre du catalogue en français, une release MULTi québécoise (MULTi.VFQ, MULTi.CA) ne fait plus passer un film quand seule la VFF est choisie. Elle compte toujours si la VFQ est cochée. Aucune action requise.

- Pour synchroniser les visionnages avec Plex.tv, Remix vérifie aussi le titre original et le titre anglais. Si le GUID manque, Remix attend au moins 15 minutes avant la prochaine recherche automatique. Dans Comptes connectés, cliquez sur Réessayer pour relancer les échecs sans réimporter l’historique.

- Avec une grande bibliothèque musicale locale, l’ouverture des films et séries pouvait dépasser le délai de 15 secondes sur SQLite. Remix recherche désormais les vidéos dans un index dédié. La mise à jour est automatique. Gardez vos dossiers et vos fichiers en place.

## Ether-Remix - 2026-12-20

- Dans Sources et dans Lecture > Priorités, chaque étape se nomme par sa source et dit qui la lit : « Alkodiques », « Torrents (StreamFusion, indexeurs) » et « Addons Stremio » indiquent où elles cherchent et par quel compte elles sont lues, et une étape non prête dit ce qui lui manque, avec le lien vers le bon onglet. La navigation de Sources sépare « Où chercher » et « Qui lit », et l’onglet Debrid devient « Débrideurs ». Les trois boutons « Mes sources », « Mon catalogue » et « Ma lecture » disparaissent aussi des pages Indexation et Lecture. Les parcours prédéfinis sont renommés « Alkodiques, Usenet, torrents, BitTorrent » et « Alkodiques puis torrents ». Aucune action requise.

- Avec les Alkodiques et StreamFusion Reborn activés, un fichier des Alkodiques refusé à la lecture (durée ne correspondant pas à l’épisode, par exemple) n’empêche plus la recherche StreamFusion des étages « Torrents via débrideur » et « Torrents ». Aucune action requise.

- La page Sources se réorganise : une navigation à gauche regroupe les sources par rôle, avec une pastille verte (active) ou rouge (en erreur), « Ajouter une source » en haut à droite et les indexeurs réunis sous un seul onglet. Les champs techniques (FTP, hôtes, dossiers) n’affichent plus le panneau Langues/Résolution, les listes déroulantes ne sont plus tronquées et le bloc « Mes sources » redondant disparaît. Aucune action requise.
- Dans l’ordre des sources rapides, l’étage « Torrents via débrideur » est prêt quand StreamFusion Reborn est lu par son API.

- StreamFusion Reborn peut se lire par son API des torrents (version 1.15.6 ou plus récente, #349). Au lancement d’une lecture, Remix interroge StreamFusion en direct, sans le plafond de 200 résultats. Pour les listes (filtre français, catalogue lisible), il garde une seule ligne par titre, relue toutes les 3 heures et seulement si StreamFusion signale un changement : plus aucune copie du catalogue. Action requise pour l’utiliser : activer « Lecture des torrents » dans l’administration de StreamFusion, puis renseigner dans Sources > StreamFusion Reborn l’adresse de l’API et la clé. Les trackers privés et les torrents de provenance inconnue restent des options désactivées par défaut. L’ancienne lecture PostgreSQL reste possible mais est obsolète ; en la quittant, ses releases déjà importées sont retirées par petits lots. Les fichiers Alkodiques passent par leur propre source. Avec l’ordre de sources rapide, la recherche StreamFusion est interrogée aux étapes « Torrents via débrideur » et « Torrents » ; ses liens ne passent que par le débrideur.

- Dans Sources, StreamFusion Reborn a son propre onglet, et chaque onglet affiche un point vert (source active) ou rouge (en erreur) quand son état est connu. Le bloc SeerrCatalog indique s’il est actif, et les contenus concernés tiennent désormais en une phrase.

- Sur SQLite, le filtre du catalogue en français vérifie plus vite les langues des releases. Le premier démarrage après la mise à jour peut prendre plus de temps pendant la reconstruction de l’index. Aucune réindexation des sources n’est nécessaire.

- Les grandes bibliothèques Plex s’ouvrent plus vite lorsque des épisodes locaux sont associés à des séries. Dès le démarrage, Remix tient compte des droits de chaque spectateur pour les pages et les totaux en cache. Aucun réglage supplémentaire n’est nécessaire.

## Ether-Remix — 2026-12-19

- La recherche de la console retrouve les rubriques Remix en français et en anglais, avec ou sans accents. Tapez "AIOSources" pour accéder aux indexeurs ou "Réparer" pour ouvrir les serveurs Plex. La fiche précise pourquoi le compte propriétaire est exclu et quand enregistrer l’association.

- Dans Contenus > Livres audio, recherchez un ebook ou saisissez son titre et son auteur, confirmez la demande EPUB et suivez son état sans quitter Remix. Piper reste facultatif.

- Dans Sources > Livres audio, connectez EbookRequest pour convertir les EPUB de vos demandes terminées avec Piper local. La sélection et le téléchargement sont manuels.

- Quand deux morceaux ont le même ISRC, Remix écarte le résultat si les deux artistes renseignés diffèrent après normalisation. Un artiste absent ne suffit pas à rejeter la correspondance.

- L’indexation passive suspend les recherches automatiques par titre et les contrôles de disponibilité. Le nouvel accès AIOSources utilise Torznab public ou privé. StremioFR est accessible depuis la configuration des addons.
- Le parcours Mes sources, Mon catalogue et Ma lecture propose quatre profils personnalisables. Le profil Liens puis Usenet essaie les Alkodiques, Usenet, les torrents via débrideur, le client BitTorrent puis Seedstrem.

- Le propriétaire peut examiner les lectures Plex potentiellement attribuées au mauvais spectateur (#327). Après mise en pause de la synchronisation du compte, chaque sélection est confirmée par identifiant, sauvegardée en base et réversible tant que les titres restent inchangés. Aucune correction automatique.

## Ether-Remix — 2026-12-18

- Dans Intégrations > RemuxDB, deux options indépendantes permettent de conserver les analyses sur disque et de favoriser les sources avec une piste audio dans vos langues préférées. Elles sont désactivées par défaut.

- StreamFusion Reborn : la lecture d’un épisode propose désormais les packs de saison 1 de la base, qui étaient écartés avant le résolveur et faisaient échouer la lecture (« not cached by any debrid provider »). Chaque épisode lit le fichier numéroté du pack ; les packs multi-saisons ou partiels, une autre saison ou une autre série restent écartés (#342).

## Ether-Remix — 2026-12-17

- Nuvio rejoint Plex, Jellyfin et Stremio dans « Connecter des applications » (profil d’un spectateur › Connexion et appareils › Accès et appareils), avec son logo, son statut et le profil lié. Un panneau latéral réunit la liaison en deux étapes, la synchronisation (état, dernier cycle, compteurs, interrupteurs), l’installation d’Ether dans Nuvio (type de lien, affichage Direct, Compact ou Détaillé, QR code à la demande) et « Délier » avec confirmation. Aucune action requise : la liaison existante est conservée.
- Plex affiche les artistes similaires, les titres populaires et, selon les données disponibles, une fiche enrichie pour les artistes Deezer. Les pistes des singles et EP sans position sont numérotées dans l’ordre (#344).
- Avec Deezer Premium et une ARL active, OpenDeezer peut demander le FLAC et revenir au MP3 si nécessaire. Activez `PSE_MUSIC_OPENDEEZER_FLAC` pour utiliser cette option, désactivée par défaut (#344).
- StreamFusion Reborn indexe aussi les séries disponibles uniquement sous forme de pack de première saison. Remix associe les épisodes aux fichiers numérotés du pack (#344).
- L’échec du chargement d’une liste de plugin ne fait plus planter le serveur (#344).

## Ether-Remix — 2026-12-16

- Les modèles de disposition permettent de prévisualiser une configuration, de l’appliquer par profil, de l’annuler et de la partager en JSON. Le modèle "Famille" fournit des accueils distincts pour adultes et enfants (#334, #340).
- "Se connecter avec Plex" simplifie l’ajout d’un serveur. Remix récupère les accès des spectateurs via les partages Plex et accélère l’affichage des rangées de l’accueil (#340).
- AllDebrid peut débloquer un lien dès la décision de lecture Plex. Les vérifications en arrière-plan restent exclues du déblocage (#335).
- Les bibliothèques à thème respectent le type de contenu et les rangées configurées. Les profils limités à des bibliothèques à règles retrouvent les rangées de collections autorisées (#330, #333).
- La CI vérifie six paquets supplémentaires et répartit les tests de `internal/app` en deux lots parallèles. Les notifications en double ont été supprimées (#331, #338, #339).

## Ether-Remix — 2026-12-15

- Les migrations des collections acceptent les bases d’Ether officiel et des anciennes versions de Remix. Les installations neuves disposent de la file de reconstruction et les collections masquées le restent (#326).
- Les collections appliquent la rotation et la limite après le filtrage des titres en français et lisibles (#328).
- Les cartes de collection respectent les restrictions sur les dossiers locaux, y compris après révocation d’un accès (#329).

## Ether-Remix — 2026-12-14

- Alkodiques (#279) distingue les titres numériques, les titres commençant par une année et les années d’édition. Remix vérifie aussi les numéros sans S ou collés à un mot et distingue `5.1x265` et `7.1x265` des numéros d’épisode. Les anciens rejets concernés sont réexaminés localement.
- Après un import de fiches, Alkodiques réexamine les correspondances à un an près si un film homonyme apparaît ou disparaît (#279).
- Alkodiques (#279) permet d’importer les fiches manquantes sans filtrer les autres sources. La console indique combien de fichiers portent une méthode d’identification. Le rapprochement tient compte du titre des films à un an près, des années de saison et des numéros explicites en français.
- Plexamp (#312) utilise des identifiants d’éléments compatibles avec les entiers signés sur 32 bits. Les niveaux audio de substitution sont constants. Le serveur annonce le MP3 quand les seules sources sont OpenDeezer ou Audius et restitue le dernier bloc OpenDeezer même si la fin du flux arrive séparément.
- Intégration d’Ether 0.4.0, dossiers vidéo locaux, collections favorites par compte et migration des deux variantes de la base Plex (#283).
- Les profils limités à des bibliothèques personnalisées retrouvent les titres autorisés dans la découverte et la reprise de lecture. Les restrictions de publication et d’âge restent applicables (#295).
- Plex reçoit la langue du catalogue. Les résumés et accroches enregistrés dans une autre langue sont remplacés à la consultation sans perdre la classification parentale (#308).

## Ether-Remix — 2026-12-12

- Animés : correspondances explicites Anime-Lists facultatives, désactivées par défaut, et diagnostic par épisode dans Contenus → Animes. Cache partagé et identifiants canoniques conservés ; rapprochements ambigus exclus. [Guide FR](docs/pse/ANIME.fr.md) · [English guide](docs/pse/ANIME.en.md).
- Livres audio : parcours streaming, acquisition et dossiers locaux indépendants dans Contenus ; suivi des nouvelles lectures dans En cours, Historique et Écoutes, avec classement distinct des livres / chapitres.

- Livres audio locaux : métadonnées Audnexus françaises facultatives, identification ciblée, correction manuelle et cache persistant. Fichiers, identifiants et reprise conservés. [Guide FR](docs/pse/AUDIOBOOKS.fr.md#metadonnees-locales) · [English guide](docs/pse/AUDIOBOOKS.en.md#local-metadata).

## 0.3.8

- **Memory:** Ether now sets an automatic soft memory limit at startup (90% of the container/cgroup limit when one exists, otherwise half of physical RAM, floor 1 GiB; logged with its source), so memory no longer climbs unbounded on small machines; set `GOMEMLIMIT` to override — it always wins.
- **Performance:** availability hidden sets publish only the titles that
  changed (interval membership instead of a full copy per refresh), so a
  large library no longer holds the database writer for ~1 s every minute
  or two and churns the database file; an unchanged set writes nothing.

- **Playback:** HLS fMP4 streams that copy video while converting audio no longer stall on a spinner at multi-segment GOPs or hang on resume on LG webOS TVs, and evicted segments regenerate on demand while open sessions remain active (#417).
- **Apps:** per-app **Public address** (Apps > Jellyfin, Emby, etc.) so an app routed through its own host name (e.g. `jelly.example.com`) shows that address on Connect and `/ether/me` instead of the Plex host; Plex keeps its custom server URLs, and apps without one keep the server-wide address (#413).
- **Subtitles:** **Download a subtitle automatically when playback starts** switch under **Integrations > OpenSubtitles** (`openSubtitles.automaticPreferred`, off by default) (#286).
- **Watchlists:** paste Plex's **Friends' Watchlist RSS** and **Your Watchlist RSS** URLs under **Catalog > Settings > Watchlists** (sealed at rest): because Plex's friends feed does not say which friend added what, Friends' Watchlist RSS publishes a shared **Your friends want to watch** Home row and collection while feeding availability checks, alerts, and warm-up alongside the owner's watchlist (#337).
- **Trakt:** Viewers can connect Trakt from **Viewers > Limits** or on `/ether/me` using Trakt's activation code flow, syncing watch history, ratings and watchlists per viewer.
- **Console:** **Plex Media Server sync** (**Integrations > Overview**) and **Plex account sync** (**Viewers > Limits**) are now named for what they sync with, and each viewer's **Limits** tab also shows their Plex Media Server mappings alongside their Plex account status.
- **Plex Media Server sync:** per-mapping **Bring in full history from this server** and **Send Ether's full history to this server** actions under **Integrations > Plex Media Server sync** walk older watch history in pages in the background with live progress and never overwrite newer watch state on either side.

## 0.3.7 (2026-11-09)

- **Performance:** On Air graphics render only for watched channels, so the
  decade channels no longer burn CPU unwatched; disabling a channel cancels its
  renders; faster On Air rasterizing; calmer IPTV listing and availability
  rebuilds (#409).
- **Database:** hidden-title sets no longer pile up (minutes of retention,
  compact storage); daily sweeps of expired derived data; idle compaction
  returns free pages to disk; one pre-migration snapshot, removed after 7 days.
- **Updates and health:** startup and migration work queues background writers
  instead of failing them after 10 seconds; transient post-start states show as
  checking, not errors; **Sync shared users**; client rules naming removed
  quality profiles repair themselves (#407).
- **Playback:** stopped Plex sessions end even if the player keeps fetching
  (#410); LG webOS / VIDAA keep Direct Play for 4K HEVC, 1080p fallback
  transcodes, a single HLS variant (#408); faster QSV HDR tone mapping.
- **Jellyfin/Emby clients:** lenient device-profile decoding for Litefin (#404);
  tag-less posters for Moonfin, served only for titles every viewer may see
  (#405).
- **Console:** Home designer bottom bulk bar and much faster first load; Cache
  Explorer **Clear** without blocking (#402); **Latest season premiere** and
  **Latest aired episode** collection rules (#406).
- **Live TV:** decade channels keep to their own decade; Live TV does no
  background work while nobody watches; a channel's programme feed is not a
  second stream on Overview/Activity.
- **Late fixes:** Experience counts real stalls per hour; Plex Media/Part lists
  stay stable (#389) and DV-stripped variants keep subtitles (#191); Emby startup
  calls (#327); live Overview/health; Radarr-style profile Language; season
  release pinning (#318); home-release offset (#362); parser fixes (#335, #360);
  diagnostics keep every rejection (#365).

## 0.3.6 (2026-11-09)

- **Decade channels:** CHROMA 80, RIOT 90, ORBIT 00 and SHIFT 10 ship on every
  install, with weekly schedules built from your catalogue, rebuilt era
  graphics and their own Apple TV logos; hidden until the catalogue can fill
  them, and a deleted one stays deleted.
- **Live TV:** commercials and bumpers from a link (one-click yt-dlp install),
  **Show in apps** per channel, stability presets with recovery and backup
  failover, IPTV refresh controls, guide improvements and Apple TV logos with
  remote access (#383, #391).
- **Quality:** profiles ranked the Radarr/Sonarr way with custom formats
  (builds on #355); optional alternatives at every resolution. Profiles reset
  to the new defaults on upgrade.
- **Collections:** none created on fresh installs; genres, networks and
  studios become templates; more than 200 templates in starter bundles,
  translated into all 20 languages.
- **Sources:** Statistics and Usage tabs with per-source drawers; Usenet season
  packs (#378) and disc images (#393); archive, Usenet and anime fixes; a dead
  debrid CDN node gets a fresh link (#396).
- **Playback speed:** detail-page warm-up on Jellyfin, Emby and Silo, Stremio
  stream-list warm-up, faster debrid starts, HDR/HEVC for native Stremio and
  Nuvio players, native handling and hedged starts for cached add-on streams.
- **Apps:** Android phones convert Dolby/DTS when streamed (#395), Plex for
  Roku 4K (#394), Infuse Direct Mode rows and Watchlist, Plex for LG (#375),
  Plex desktop downloads (#365), Plex account watch sync, Shield, Google TV
  and Mac device entries.
- **Database and console:** faster browsing on large libraries, a leaner
  catalogue tidied in the background, maintenance that no longer blocks writes,
  SQLite to PostgreSQL fix (#398), Overview and Activity agree, no false
  plex.direct warning, automatic updates on by default for new installs.

See the [release notes](release-notes/v0.3.6.md) for upgrade guidance and limits.

## 0.3.5 (2026-11-07)

- **On Air:** virtual channels rebuilt as continuous channels, with styles and
  Style Studio, break reels, personal channels and plugin segments.
- **Xtream and IPTV:** Xtream sources for Live TV, movies and shows; the
  **IPTV apps (Xtream)** app for IPTV players; per-viewer compatibility
  transcoding; AI guide matching; contrast-aware channel artwork.
- **Server roles on Kubernetes:** Helm chart with external PostgreSQL; full
  nodes plus source, transcode (CPU or NVIDIA), server and delivery roles, with
  playback recovery when a node is lost.
- **Quality:** separate movie and TV show profiles, Radarr/Sonarr imports with
  optional sync, burned-in subtitle handling, more release names recognised.
- **Apps:** closer Plex Media Server behaviour for playlists, play queues,
  downloads, tracks and live updates; fixes for #285, #315, #326, #331, #339,
  #341, #342, #347, #351, #354 and more.
- **Catalogue and console:** AI catalogue search, per-viewer catalogue rules,
  bulk Home row editing, poster badge fixes, database check, Cluster page.

See the [release notes](release-notes/v0.3.5.md) for upgrade guidance and limits.

## 0.3.1 (2026-11-01)

- **Bundled TMDB key and fallback guidance (`internal/tmdb`, `Dockerfile`, `.github/workflows/release.yml`, `web/`):** Official release builds and Docker images now bake in `internal/tmdb.BundledKey` so fresh installs populate a catalogue immediately. For custom builds without a bundled key, the setup finish screen, **Overview › Next steps**, and **Catalog** surface an **Add a TMDB key** link to **Server › Integrations › TMDB**.
- **Connect apps in Docker bridge mode and behind reverse proxies (`internal/app/frontend_portal.go`, `internal/admin/connect_apps.go`, `web/`):** Address resolution for `/ether/me › Connect apps` now checks configured custom/public URLs first, then the request `Host` header (or `X-Forwarded-Host` / `X-Forwarded-Proto` from trusted proxies) with the app port, before local interface subnet matching.
- **Accurate Usenet provider health (`internal/usenet`, `web/`):** Warmup dial and auth failures are recorded on the provider circuit breaker, and `lastError` / `Needs attention` persist across cooldowns until a probe or connection succeeds, with plain-language reasons for DNS, connection, TLS, timeout, and login errors.
- **12-character minimum for new local passwords (`internal/identity`, `internal/admin`, `web/`):** New local owner and viewer passwords require at least 12 characters across setup, **Sign-in methods**, **Viewers**, and the API, matching backup encryption requirements while leaving existing shorter passwords working.
- **Automatic update check toggle and `plex.tv` gating (`internal/updater`, `internal/plextv`, `internal/app`, `web/`):** Added an owner toggle under **Server › General › Updates** (`updates.enabled`, default `true`) to disable background update checks, and gated `plex.tv` publishing, friend sync, and metadata refreshes on the Plex app being enabled.
- **Startup next-step log and documentation (`internal/app/startup_guidance.go`, `README.md`, `docs/install.md`):** Logs one `INFO` line at startup pointing to the next setup step when incomplete, and updates `README.md` and `docs/install.md` with **Things to know first**, exact outbound network behaviour, consistent port `8096` and Docker Desktop guidance, Stremio HTTPS notes, and a troubleshooting table.

## 0.3.0 (2026-11-01)

### Summary

- **Multi-app server:** Ether now serves Plex, Jellyfin, Emby (including Infuse, Swiftfin, and Findroid), Silo, Stremio, read-only WebDAV, DLNA, and M3U/XMLTV from one install, with cross-app watch progress, shared subtitle preferences, personalized views, and Watch Party / SyncPlay rooms.
- **Session broker and capability-based playback:** One playback broker (`internal/sessions`) and client capability registry manage planning, stream grants, concurrent limits, bandwidth budgets, and owner Stop across all protocols, alongside faster Play start and mid-file range seeks.
- **Redesigned owner console in 19 languages:** Rebuilt around Library, Streaming, and Server sidebar groups, a single-level Sources view (Debrid, Usenet, Indexers, Stats), a first-run setup wizard with a language step and finish animation, an Overview Next steps bar, and 19 translated locales alongside English.
- **Releases and quality ranking ladder:** **Releases › Profiles** replaces separate scoring tabs with a single drawer ordered by how Ether picks releases: **Never play** filters, a draggable **What matters most** ranking ladder, and a **Tie-breaker** control, plus **Device rules** and **Searching** tabs.
- **Three new-release modes and unified age ratings:** **Catalog › Settings** replaces the availability table with three modes (*When they can play*, *On digital release*, *Right away*), and content ratings use one age-level equivalence model (`PG` = `TV-PG`) across visibility rules, collections, and viewer caps.
- **Paintable virtual Live TV channels and DASH:** The virtual channel drawer adds a weekly timezone-aware schedule grid, playout modes, repeat windows, bumpers, and DASH playback in Plex Web alongside HLS.
- **On-pick subtitle timing alignment, mojibake repair, and upload:** Picked external text subtitles are aligned against embedded container subtitle tracks or speech audio energy (fitting offset and frame-rate ratio), Windows-1252/Latin-1 mojibake is repaired, and Plex Web subtitle uploads are supported.
- **Plex protocol additions:** Full filter negation and string/numeric operators, secondary sorts and per-viewer `lastViewedAt`, indexed `guid=` lookups, 17-hub search with actor and director hubs, the Plex Web server Dashboard (`/statistics/*`), Plex for Mac HTTP Matroska conversion, converting offline downloads, and an optional **Use Plex's metadata for Plex apps** toggle.
- **Large-library performance architecture:** SQLite FTS5 trigram and people indexes, PostgreSQL `pg_trgm`, narrow covering indexes for browse counts, separate read/writer pools, generation-stamped caches, and a 540,000-title CI gate ensure no request path scales with library size.
- **Guided backup restore and startup recovery:** One-click snapshot restore with automatic rollback, in-app service restart across systemd, launchd, and Windows SCM, SQLite `quick_check` startup verification, and a startup status and recovery page.

---

### Full changelog

#### Apps and protocols

- **Shared frontend runtime (`internal/frontend`, `internal/experience`):** Protocol adapters mount independently through `frontend.Registry` and share one policy-filtered experience layer for home rows, continue watching, next up, search, item details, versions, and track selection. The owner console at `/ether/` stays available independently of protocol listeners.
- **Jellyfin (target 12.4) and Emby (target 4.10.2) frontends (`internal/frontends/mediabrowser`):** Native support for Infuse, Swiftfin, Findroid, Streamyfin, Jellyfin for Android TV, JellyCon, Jellyfin for Roku, and Emby native apps. Includes `/System/Info`, `/Users`, Quick Connect, `/UserViews`, `/Items`, `/Items/Latest`, `/UserItems/Resume`, `/Shows/NextUp` (with `seriesId`), `/Search/Hints`, `/PlaybackInfo` (estimate on detail pages, source resolution on play), direct byte-range streaming, HLS transcoding, `/MediaSegments` skip markers, WebSocket live updates (`/socket`), and UDP `7359` LAN discovery. Default ports are `8096` (Jellyfin) and `8097` (Emby), plus `/jellyfin` and `/emby` on the main port.
- **Personalized Home in Jellyfin and Emby:** Publishes each viewer's top personalized rows as virtual libraries in `/UserViews` (*For You*, *Because you watched…*, *Trending*), populates Jellyfin's *Suggestions* tab (`/Movies/Recommendations`), and sets default home section ordering for new viewers without overriding client-saved preferences. Configurable under **Apps › Jellyfin** and **Apps › Emby**.
- **Silo frontend (`internal/frontends/silo`):** Native `/api/v1` and `/api/v2` REST and WebSocket support for Silo on Apple TV, iOS, macOS, Android, and Android TV on default port `8090` (and `/silo`), including device code pairing, server-driven Home sections, version selection, HLS and direct playback, and real-time watch-state sync.
- **Watch Party and SyncPlay (`internal/watchparty`):** Shared room coordinator bridging Silo Watch Together (`/api/v2/watch-together`, WebSocket room sync) and Jellyfin `SyncPlay` (`/SyncPlay/*`, ` jellyfin-web`). Members open independent playback sessions through the broker with their own transcode decisions and stream limits while sharing one latency-compensated playhead clock.
- **Stremio addon (`internal/frontends/stremio`):** Viewers can mint a private HTTPS Stremio addon link in `/ether/me` to browse and stream their permitted catalogue and collections in Stremio.
- **Read-only WebDAV (`internal/frontends/webdav`):** Exposes `/Movies`, `/TV`, and `/Collections` as read-only virtual folders authenticated by per-viewer app passwords for Infuse, VLC, Kodi, and rclone.
- **DLNA (`internal/frontends/dlna`) and M3U/XMLTV (`internal/frontends/m3u`):** Local-network UPnP/DLNA `ContentDirectory` browsing governed by an owner-selected guest viewer profile (defaulting to a Kids `PG` preset), and per-viewer `playlist.m3u` and `guide.xml` links for IPTV clients such as Channels DVR and TiviMate.
- **Plex browse filters, sorts, and `guid=` lookups:** Added filter negation (`!=`, `!==`) and string/numeric operators (`<=`, `>=`, contains, begins with, ends with) for all advertised section filters including `originallyAvailableAt`, `inProgress`, and `audienceRating`. Added per-viewer `lastViewedAt` sorting, secondary sort keys, and indexed `guid=` lookups (`plex://`, `tmdb://`, `imdb://`, `tvdb://`) on `/library/all` and `/library/sections/{id}/all`.
- **Plex 17-hub search and people hubs:** `/hubs/search` and `/hubs/search/voice` return the full 17-hub set and ordering recorded from Plex Media Server fixtures, including indexed actor and director tag hubs and title `reason` attributes.
- **Plex Web server Dashboard:** Implemented owner-only `/statistics/bandwidth`, `/statistics/resources`, `/statistics/media`, and `/devices` routes backed by a bounded in-memory ring buffer of host/process CPU and memory and per-account, per-device LAN/WAN byte counters.
- **Optional Plex metadata for Plex apps:** Claimed servers can enable **Use Plex's metadata for Plex apps** under **Apps › Plex › Account** (off by default). When enabled, a background worker caches Plex metadata-provider fields (`metadata.provider.plex.tv`) for matched titles and serves them to Plex apps while keeping TMDB person IDs, artwork fallbacks, and TMDB metadata on all other protocols.
- **`plex.tv` account hygiene:** Derived a per-install metadata client identifier instead of a shared static string, paged `plexguid` season and episode children 50 at a time, subscribed to `notifySharingChange` and `notifyHomeChange` pubsub events for immediate friend/token sync (raising polling from 1 minute to 30 minutes), and filtered `100.64.0.0/10` (CGNAT/Tailscale) addresses from `plex.tv` connection publishing so LAN connections are not dropped.
- **Protocol conformance harnesses (`internal/conform`, `internal/pmsconform`):** Added `cmd/conformdiff` with recorded corpora and OpenAPI validation for Jellyfin, Emby, and Silo, a redacted client decision corpus (`Profile-Extra` verified), and CI failure gates on load-bearing Plex Media Server fields.

#### Playback

- **Session broker and delivery authority (`internal/sessions`):** Unified planning, opening, progress reporting, stopping, and cluster session state across all frontends. `sessions/9` tracks delivery authority per viewer, item, surface, and device across restarts, and staged verified encoder input leases prevent premature source retirement during transcode handoffs.
- **Unified client capability registry (`internal/clientcaps`):** Driven from one registry across Plex, Jellyfin, Emby, Silo, Stremio, and WebDAV, combining client profiles, runtime `Profile-Extra` declarations, and owner device rules.
- **Faster Play start and range seeks:** Play starts on the first verified healthy source instead of waiting for every indexer to finish, avoids waiting on unproven Usenet warm-up checks, and yields background debrid prefetch immediately when a player issues a mid-file HTTP `Range` seek.
- **DASH start buffer:** Reduced static and live DASH `minBufferTime` to one segment duration so Plex Web's Shaka player starts playback after a single segment.
- **Plex for Mac HTTP Matroska conversion:** Added `/video/:/transcode/universal/start` with `protocol=http`, streaming chunked Matroska from FFmpeg with offset-based seeks and full session lifecycle tracking.
- **Converting offline downloads:** When a client's download profile cannot play a plain MP4 remux (such as AV1, VP9, TrueHD, DTS, or image subtitles), Ether transcodes the download to an H.264/HEVC + AAC/AC3 MP4 using the hardware pipeline, bounded to one encode per viewer at a time.
- **FFmpeg filter probing and `zscale`-free fallback:** Startup probes record the exact filters and encoders supported by the installed `ffmpeg`. Builds without `libzimg` (`zscale`) use `colorspace`/`scale` for SDR colour-space conversions and `libplacebo`, OpenCL, or hardware tone mapping for HDR-to-SDR conversions without blind retries.
- **Subtitle timing auto-correction, mojibake repair, and upload:** On explicit subtitle selection, Ether aligns external text subtitles against embedded Matroska/MP4 text tracks via range reads or speech-energy cross-correlation over short audio windows, fitting constant offset and frame-rate ratio (`23.976` / `24` / `25` fps). Repairs UTF-8 mojibake mis-decoded through Windows-1252/Latin-1 and supports `POST /library/metadata/{id}/subtitles` uploads from Plex Web.
- **Cross-app subtitle preferences (`internal/trackprefs`):** Viewer subtitle mode (*Only for foreign audio*, *Always on*, *Off*), language order, and appearance sync across Silo, Jellyfin, Emby, Plex, and the owner console, preferring the viewer's language over a default-flagged dub.
- **Remux and segment resilience:** Resumes remux playback cleanly after a mid-title FFmpeg EOF, prevents empty remux restart loops at GOP boundaries, keeps the transcode window anchored on the segment the client is fetching, and stabilizes replay duration across sessions.
- **Surround audio conversion rule:** Added a per-device rule toggle under **Releases › Device rules** to convert Dolby (AC3/EAC3/TrueHD) and DTS audio tracks to AAC for clients or setups that need stereo/AAC output.

#### Sources and releases

- **Quality profile ranking ladder (`internal/resolver`, `internal/releasepolicy`):** Added an ordered `Ranking` ladder to `QualityProfile` covering *Prefer* rules, audio language, connection fit, resolution, release type, HDR, recently verified playback, video codec, audio format, and file size. Existing profiles preserve their exact ordering by default.
- **Release selection accuracy:** Enforced runtime-proportional 4K size floors so low-bitrate re-encodes do not outrank true 4K or high-bitrate 1080p releases, matched alternative and romanized original titles, and restricted the **Play Version** list to the active profile's resolution, HDR, and size ceiling unless *Offer higher versions* is enabled.
- **Named versions across apps:** **Play Version** (and the version picker in Jellyfin, Emby, and Silo) labels **Auto** with the release it picked and shows each alternative's resolution, release type, audio, size, and release group (#188).
- **Usenet spillover, learned limits, and live hedging (`internal/usenet`, `internal/stream`):** Busy primary Usenet providers spill over to the next primary provider with free connections without spending backfill block data. Ether learns server connection limits automatically from refusal responses, hedges stalled live article reads on spare capacity (#196), keeps NZB repost message-IDs as per-segment alternates (#198), coalesces concurrent `FetchNZB` requests, and falls back to the best timed-out candidate when nothing verifies in time.
- **Deep Matroska gap concealment and breaker accuracy:** Matroska damage concealment skips unaffected clusters so mid-file gaps deep into a movie are concealed within budget, background `STAT` checks run at prefetch priority instead of live priority, and the Usenet circuit breaker resets only on `BODY` success while allowing healthy idle sockets during dial cooldowns (#189).
- **Prowlarr tag sync (`internal/prowlarr`):** **Sources › Indexers › Import from Prowlarr** can filter by one or more Prowlarr tags, syncing every 15 minutes and retaining the last working set if Prowlarr is unreachable (#200).
- **Optional outbound proxy (`internal/egress`):** **Server › General › How Ether reaches the internet** routes indexer, Stremio addon, debrid, and Usenet traffic (via HTTP CONNECT or SOCKS5 for NNTP) through a configured proxy while keeping Plex, local discovery, and update checks on the direct connection.

#### Library and catalog

- **Three New releases modes:** **Catalog › Settings › New releases** replaces the availability settings table with three modes: **When they can play** (recommended), **On digital release**, and **Right away**, with an optional custom daily request ceiling under *Advanced* (#208).
- **Unified age-level content ratings (`internal/contentrating`):** Normalizes TMDB and IMDb/OMDb/MDBList certifications into structured country labels and numeric age levels so `PG`, `TV-PG`, and regional equivalents (`6+`/`7+`) match together across **Catalog › Visibility**, collections, and viewer rating caps. Unrated titles are controlled explicitly via *Not rated*, and foreign ratings remain region-qualified (`ca/G`) instead of masquerading as US ratings.
- **Historical and movie release dates:** Pre-1970 release timestamps are treated as known so classic movies and shows remain browsable as aired, and a movie's year stays on TMDB's primary release date when `addedAt` reflects a later theatrical release.
- **Live TV weekly virtual channel creator:** **Live TV** adds a single-drawer virtual channel editor with a paintable 7-day grid in the owner's timezone, smart filter and weighted-mix sources, per-block playout modes (in order, shuffle, random, marathon, newest first), repeat-avoidance windows, hour/half-hour clock alignment (cut or pad with bumpers and off-air slates), and live preview.

#### Owner console

- **Sidebar and information architecture:** Reorganized navigation into top-level **Overview / Activity / Viewers**, **Library** (*Catalog*, *Collections*, *Home*, *Live TV*, *Calendar*, *Metadata*), **Streaming** (*Sources*, *Releases*, *Cache*, *Playback*), and **Server** (*General*, *Apps*, *Integrations*, *Notifications*, *Cluster*, *Maintenance*).
- **Single-level Sources page:** Consolidated **Sources** into four tabs (**Debrid**, **Usenet**, **Indexers**, **Stats**) with logo cards, inline health and quota badges, drag-to-reorder priority, and progressive disclosure under *More options*.
- **Redesigned Releases tabs:** Split **Releases** into **Profiles**, **Device rules**, **Searching**, **Blocklist**, **Pinned**, and **History**, with *Default at home* and *Default away* badges directly on profile cards.
- **First-run setup wizard and Overview Next steps:** Added a 7-step setup flow (*Language*, *Apps*, *Account/Plex*, *Sources*, *Indexers*, *Cache*, *Catalogue*) that works with or without a Plex account, explains blocked macOS service starts or busy ports in plain language, preserves finished steps on reopen, plays a full-viewport Continuum assembly animation on finish, and shows a slim **Next steps** bar on **Overview**.
- **AI language features:** Rebuilt **Integrations › Language model** with status-first cards and switches for on-request subtitle translation, speech-to-text subtitle generation, and overview/tagline translation.
- **19 translated languages:** Full UI localization in Czech, Danish, German, Spanish, Finnish, French, Italian, Japanese, Korean, Norwegian Bokmål, Dutch, Polish, Brazilian Portuguese, Russian, Swedish, Turkish, Ukrainian, Simplified Chinese, and Traditional Chinese alongside English.

#### Viewers and sign-in

- **Protocol-neutral viewer identity (`internal/identity`):** Household viewer accounts own watch history, ratings, watchlists, and preferences across all apps. Surface-bound device grants can be inspected and revoked per device.
- **Viewer portal (`/ether/me`) and Sign-in methods:** Viewers can sign in with a local password or linked Plex account to approve Jellyfin Quick Connect or Silo device codes, set a local username and password, manage active devices, and generate Stremio, WebDAV, or M3U connection credentials.
- **Add viewer drawer and invite links:** Owners can create local viewer accounts with a username and password or mint one-time invite links from **Viewers › Add viewer**.
- **Viewer defaults from `plex.tv`:** Syncs each Plex viewer's `defaultAudioLanguage`, `autoSelectAudio`, `defaultSubtitleLanguage`, `autoSelectSubtitle`, share filters (`filterMovies`, `filterTelevision`), and download permission (`allowSync`) from `plex.tv` as the default layer beneath owner rules and explicit viewer choices, displayed read-only as **From Plex** on the viewer's **Access** and **Playback** tabs.
- **Reconciled outbound `plex.tv` watch sync (`internal/plexwatch`):** Separates send admission from delivery receipt and reconciles uncertain sends against `GET /state/{account}` on backoff, reconnect, or manual **Resolve**, preventing duplicate scrobbles (#207).

#### Performance and scale

- **Real-data harness and 540k-title CI gate (`cmd/etherperf`, `internal/perfharness`):** Replays recorded client request sequences against a 264k-title lab database and gates CI against a 540k-title synthetic database so no endpoint scales with library size (`docs/performance.md`).
- **Indexed search and browse totals:** Added SQLite FTS5 trigram indexes (`catalog_titles_fts`, `catalog_alt_titles_fts`), an FTS5 word-prefix people index (`catalog_person_names`), PostgreSQL `pg_trgm` GIN indexes, and narrow covering indexes for movie/show browse counts and newest-first episode/series walks.
- **Zero-copy settings reads and request memoization:** `config.Store.Read` serves an immutable settings snapshot on request paths (cutting per-call reads from 36 µs / 97 allocations to 97 ns / 0 allocations, and per-title section checks to 27 ns / 1 allocation, #203, #206), memoizes per-item point reads within a request, and batches watched-episode counts.
- **SQLite WAL checkpointer and split pools:** Separate read and writer SQLite connection pools with background WAL checkpointing prevent concurrent reads from queuing on macOS and Windows.

#### Cluster and databases

- **PostgreSQL parity for multi-app and catalog indexes:** All new identity, session broker, watch-party, Plex metadata cache, content-rating, and trigram search tables register through `internal/store` with tested SQLite and PostgreSQL migrations.
- **Guided backup restore, rollback, and in-app restart (`internal/backup`, `internal/service`):** Restoring a snapshot or encrypted `.etherbackup` previews the impact, journals every file move with `fsync`, restarts the service in place (systemd, launchd, Windows SCM, or container supervisor), and offers **Undo restore** on the Backups page (#193, #202).
- **Startup status page and SQLite integrity check:** Displays live database open and migration progress during startup, runs `PRAGMA quick_check`, and provides an owner password / recovery-code rescue screen if startup fails.

#### Security

- **Device-bound transcode session authentication:** Transcode playlist and segment routes (`/video/:/transcode/universal/session/...`) accept >=128-bit random session capabilities bound to the initiating device/client identifier and scoped strictly to segment/playlist routes, refusing encoded path traversal (`6b44ea51f`) and honoring valid stream grants even when an accompanying `X-Plex-Token` has expired.
- **Revalidated viewer policy on media reads:** Scoped media, subtitle, and segment requests recheck the viewer's current policy epoch and active grant before serving bytes, cutting off access when a viewer is revoked or restricted.
- **Scoped encoder loopback input leases:** FFmpeg loopback inputs use opaque single-claim `PlaybackEncoderInputs` leases validated against the exact loopback origin, session, and source lifetime, with control headers redacted from logs and diagnostics.
- **No owner-token claim fallback:** If exchanging a `plex.tv` claim token fails during setup, Ether returns a clear error instead of falling back to the owner's personal account token as the server token.

#### Fixes

- **#141:** Added native Jellyfin client support alongside Emby, Silo, Stremio, WebDAV, DLNA, and M3U/XMLTV.
- **#180:** Fixed empty HTTP `200` responses when encoding console JSON fails, isolated broken collection definitions so they cannot stall Plex Home or break the Collections and Live TV pages, and bounded cached collection hubs.
- **#184:** Added native Infuse support over Jellyfin, Emby, and WebDAV, including file-shaped `MediaSources`, `Static=true` direct playback and resume without a `PlaySessionId`, short stable image tags, and post-retirement progress recording.
- **#188:** Named the chosen release on **Auto** and added resolution, release type, audio, size, and release group labels to every **Play Version** entry across Plex, Jellyfin, Emby, and Silo.
- **#189:** Fixed Matroska gap concealment past the first cluster, demoted background Usenet `STAT` checks to prefetch priority, and stopped false Usenet circuit-breaker trips on stale idle sockets.
- **#190:** Promoted Plex Web HDR remuxes only when `Profile-Extra` affirmatively reports 10-bit colour depth and PQ transfer support.
- **#192:** Published plain LAN and WAN addresses to `plex.tv` in every secure-connections mode while keeping `httpsRequired=1`, so `plex.tv` marks LAN connections `local: true` instead of showing the server as *Remote*.
- **#193, #202:** Added startup SQLite integrity checks, a live startup status and recovery page, in-app service restarts, and guided one-click backup restores with automatic rollback.
- **#196, #197, #198:** Added Usenet cross-tier busy spillover, automatic server connection-limit learning, live article hedging on spare capacity, repost message-ID alternates, `FetchNZB` coalescing, and timed-out candidate fallback.
- **#199:** Cleared Safari HDR10 promotion when a client sends a PQ denial via `list=`.
- **#200:** Added Prowlarr tag filtering and periodic tag sync in **Sources › Indexers › Import from Prowlarr**.
- **#201:** Probed FFmpeg filters at startup and added `colorspace`/`scale` and `libplacebo`/OpenCL/hardware tone-map paths so builds without `libzimg` (`zscale`) do not fail on colour conversion or source swaps.
- **#203, #206:** Eliminated repeated `config.clone` allocations on Plex Home and browse paths via `config.Store.Read` snapshots and settings-free section ID checks, and batched watched-episode counts.
- **#204:** Added DASH streaming for virtual Live TV channels in Plex Web across programme boundaries, permitted WebVTT subtitles in live IPTV inputs, and fixed early virtual-channel drops on Apple TV.
- **#205:** Capped **Play Version** alternatives to the active quality profile's resolution, HDR, and size limits by default, and recorded in Release History whether Ether or the viewer/client selected the version.
- **#207:** Held uncertain outbound `plex.tv` watch-state sends behind an admission fence and reconciled them against `GET /state/{account}`.
- **#208:** Replaced the raw feed-request availability configuration with three **New releases** modes in **Catalog › Settings**, automatic per-indexer request budgets, and stored allowance tracking.
- **#209:** Implemented paged library-wide episode (`/library/sections/{id}/allLeaves`, `all?type=4`) and season (`all?type=3`) listings with `addedAt`/`updatedAt` filtering so Tracearr completes its initial TV sync and uses incremental updates.
- **#210:** Omitted empty or background-art-less items from the iOS Plex Home hero spotlight hub so force-reopened apps do not render a blank top banner.

#### Removed or changed behaviour

- **Console navigation and routes:** **Sources** sub-tabs are now **Debrid**, **Usenet**, **Indexers**, and **Stats** (`/sources/debrid`, `/sources/usenet`, `/sources/indexers`, `/sources/stats`). **Sources › Availability** moved to **Catalog › Settings › New releases** and **Releases › Searching**. **Releases** tabs are now **Profiles**, **Device rules**, **Searching**, **Blocklist**, **Pinned**, and **History**.
- **Viewers › Defaults page removed:** Household audio and subtitle defaults now live under **Playback › Audio & subtitles**, and watchlist monitoring alerts live under **Notifications › Watchlist alerts**. Per-viewer `plex.tv` defaults appear on each viewer's **Access** and **Playback** tabs.
- **Global `resolver.allowCam` removed:** CAM filtering is now controlled solely by each quality profile's **Allow CAM** switch under **Releases › Profiles › Never play**.
- **Database schema version:** Upgrading to `0.3.0` runs automatic migrations (`auth`, `sessions`, `catalog`, `plexmeta`, `watchparty`, and FTS5/trigram indexes) after taking an automatic pre-migration snapshot. Older `0.2.x` binaries cannot open a `0.3.0` database; roll back by restoring the pre-migration snapshot first.
- **Deferred to 0.3.1:** The multi-step hardware transcode fallback ladder (`full GPU -> encode-only -> CPU`) and automatic deinterlacing (`bwdif`), the deeper cold-start resolver rewrite for duplicate-named torrent hashes and obfuscated Usenet header probes, remembering the Play Version list for Watch Version (#214), and configurable indexer User-Agent presets (#213).

#### Credits

Thanks to **FarkasLabs** (#206, #207), **AlexBlomkvist (`bmkhib`)** (#203, #209), **TheIndieArmy** (#190), **mvanbaak** (#201), **XenoUniv3rse** (#192), and **evulhotdog** (#172, #213) for their code contributions, profiling, and detailed bug reports.
