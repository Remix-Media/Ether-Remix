<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/ether-remix-signature-dark.svg">
    <img src=".github/assets/ether-remix-signature-light.svg" width="560" alt="Ether Remix">
  </picture>
</p>

# Ether-Remix

**Français** · [English](README.en.md) · Docker amd64 / arm64 · [GPL-3.0](LICENSE)

Ether-Remix est un serveur multimédia à héberger chez vous. Il réunit vos fichiers locaux et vos sources en ligne dans les applications que vous utilisez déjà, de Plex à Jellyfin en passant par Stremio et Feishin.

Remix est un fork du projet [Ether](https://github.com/braedonsaunders/ether) de Braedon Saunders. Il met l’accent sur les contenus francophones, les bibliothèques personnalisées et le choix des sources de lecture. Il peut cohabiter avec un serveur Plex, Jellyfin ou Emby existant.

[Découvrir Remix](#fonctionnalites) · [Installer](#demarrer) · [Mettre à jour](#mise-a-jour) · [Sources](#sources) · [Applications](#applications) · [Captures](#captures) · [Guides](#documentation)

> **Aucun contenu n’est fourni avec Remix.** Vous pouvez commencer avec un dossier de médias ou connecter vos propres services. Un titre peut figurer au catalogue sans être disponible à la lecture.

<a id="nav-fonctionnalites-remix"></a>
<a id="fonctionnalites"></a>
<a id="nav-films-series-et-animes-selon-vos-preferences"></a>
<a id="nav-vos-videos-locales-films-et-videos-personnelles"></a>
<a id="nav-sous-titres-externes-et-traduction-avec-submaker"></a>
<a id="nav-des-bibliotheques-et-collections-personnalisees"></a>
<a id="nav-la-musique-dans-vos-applications"></a>
<a id="nav-vos-playlists-et-de-nouvelles-decouvertes"></a>
<a id="nav-statistiques-et-suivi"></a>
<a id="nav-une-interface-adaptee-a-vos-habitudes"></a>
<a id="nav-la-base-ether-enrichie-par-remix"></a>
<a id="ether-en-bref"></a>
<a id="remix-en-bref"></a>
<a id="ce-que-fait-remix"></a>
<a id="ce-que-vous-pouvez-faire"></a>

## Ce que vous pouvez faire avec Remix

### Choisir la version que vous voulez regarder

Vous préférez les films en VFF et les animés en VOSTFR ? Définissez vos préférences de langue et de qualité par bibliothèque ou par collection. Remix compare les versions disponibles et essaie les sources dans l’ordre que vous avez choisi. Les mentions VOSTFR et SUBFRENCH indiquent des sous-titres français. À elles seules, elles ne suffisent pas à classer une version en VF.

- **Films, séries et animés**. Réunissez vos fichiers locaux et vos catalogues en ligne dans une même bibliothèque. Pour les animés, vérifiez la correspondance entre les épisodes et leur numérotation.
- **Sous-titres**. Recherchez des sous-titres avec SubSense ou Addic7ed et traduisez-les avec SubMaker. Si aucune piste française ne convient, [whisper.cpp](docs/pse/REQUESTS.fr.md#sous-titres-de-secours-avec-whisper) peut transcrire la première piste audio sur votre serveur. OpenRouter reçoit le texte des dialogues pour la traduction française. Si le décodage ou la traduction échoue, réessayez six heures après le début de la tentative sur ce fichier. Si Whisper détecte une coupure du flux, relancez la lecture sans attendre. En cas de quota épuisé, attendez aussi son renouvellement. Relancez ensuite la lecture pour reprendre la traduction.
- **Télévision en direct**. Ajoutez vos chaînes IPTV et consultez leur guide des programmes dans les applications compatibles.

### Composer un accueil pour chaque spectateur

Créez une bibliothèque de documentaires, regroupez vos concerts ou réservez les vidéos de famille à certains profils. Organisez l’accueil avec des rangées, des affiches et des collections alimentées par vos sélections, des listes JukeBox, des flux RSS ou des catalogues Stremio.

- **Rangées toutes prêtes**. Dans « Modèles » (depuis Collections ou Écrans d’accueil), « Rangées à ajouter » propose des sélections du projet, comme l’hommage à Clint Eastwood. La rangée s’ajoute à l’accueil sans remplacer les autres : vous choisissez son emplacement et son public. Pour en proposer une, complétez [la liste](web/src/pse/readyRows.json) par une pull request.
- **Partage**. Pour chaque profil, choisissez les bibliothèques et sources accessibles, fixez les restrictions d’âge et limitez les lectures simultanées.
- **Suivi**. Chaque spectateur retrouve son historique, ses reprises de lecture et les prochains épisodes des séries suivies.
- **Plex**. Synchronisez vos visionnages avec votre compte Plex.tv, y compris pour les titres traduits. Vous pouvez aussi importer l’historique d’un serveur Plex Media Server.
- **Activité**. Consultez les lectures en cours, les statistiques et les erreurs depuis la console.

### Écouter de la musique et des livres audio

- **Musique**. Parcourez le catalogue Deezer, vos fichiers et vos comptes iBroadcast. Dans Plex, la [fiche artiste](docs/pse/MUSIC-EXPLORE.fr.md#fiche-artiste-dans-plex) distingue les types de sorties et donne accès aux playlists publiques Deezer. Écoutez vos morceaux dans [Plexamp](docs/pse/MUSIC-FLOWS.fr.md#plexamp) ou un client Subsonic selon les sources activées. Plexamp peut afficher la forme d’onde des morceaux que FFmpeg peut analyser en flux.
- **Playlists et découvertes**. Importez vos listes Deezer, Spotify ou ListenBrainz, explorez les artistes similaires et retrouvez vos habitudes d’écoute avec Last.fm. AudioMuse et Digarr proposent des recommandations complémentaires.
- **Livres audio**. Le lecteur web mémorise votre progression et propose chapitres, marque-pages, vitesse réglable et minuterie. Vos livres apparaissent aussi dans Jellyfin et sous forme d’albums dans Plex.
- **Demandes et conversion**. Pour une [demande SeerrNG](docs/pse/REQUESTS.fr.md#recherche-par-étapes-et-lecture), choisissez dans Remix un livre audio en streaming ou une édition à télécharger. Pour un ebook demandé via SeerrNG, confirmez l’édition et la voix de Piper local. Si vous avez déjà l’EPUB, sélectionnez le fichier et la voix dans **Conversion EPUB en audio**. La limite est de 25 Mio par EPUB. EbookRequest, ReadMeABook et Shelfmark restent disponibles selon votre configuration.

<a id="nav-demarrer"></a>
<a id="demarrer"></a>
<a id="démarrer"></a>

## Installer avec Docker

1. Reprenez le [fichier Compose du guide](docs/pse/GUIDE.fr.md#installation) dans Dockge-Enhanced. Utilisez l’image `ghcr.io/remix-media/ether-remix:latest` et conservez les volumes `/config` et `/cache`.
2. Ouvrez `http://<adresse-du-serveur>:32400/ether/` et suivez l’assistant. Si Plex occupe déjà le port 32400, choisissez un port libre avec `ETHER_PORT` dans le modèle en mode hôte et adaptez l’adresse.
3. Dans **Remix → Accueil**, l’[assistant de configuration en bêta](docs/pse/SETUP.fr.md) adapte les étapes à vos contenus et aux services que vous avez déjà. Utilisez le mode guidé pour commencer ou le mode expert pour parcourir tous les outils. Pour les vidéos, vérifiez la couverture des Alkodiques puis choisissez les imports seuls ou la recherche des versions manquantes avec des quotas par source. Les réglages s’ouvrent dans un autre onglet.
4. Réglez les langues, la qualité et l’ordre des sources dans **Lecture**. Activez l’accès à votre lecteur dans **Applications**, puis lancez un premier titre.

Pour un accès depuis Internet, configurez HTTPS. Le [guide d’installation](docs/pse/GUIDE.fr.md) détaille les réglages réseau et les options de transcodage.

<a id="mise-a-jour"></a>
<a id="migrer-depuis-ether"></a>

### Mettre à jour Remix ou migrer depuis Ether

<a id="ether-042"></a>

**[Ether 0.4.2](https://github.com/braedonsaunders/ether/releases/tag/v0.4.2)** permet de combiner dossiers et sources du catalogue dans une même bibliothèque. Plex sur Apple TV peut à nouveau lire la 4K et le Dolby Vision sur les appareils compatibles. Remix conserve les profils Silo avec PIN, les chaînes récentes et les réglages de langue apportés par [foXaCe](https://github.com/foXaCe).

Avant le premier démarrage, prévoyez environ deux fois la taille de la base en espace libre pour la mise à niveau SQLite. **Avec PostgreSQL, faites aussi une sauvegarde séparée de la base.** Le catalogue poursuit sa mise à niveau en arrière-plan. Pour revenir à la version précédente, utilisez la sauvegarde réalisée avant le changement.

Arrêtez le serveur et sauvegardez **tout le volume `/config`**, y compris la base de données et la clé qui protège les identifiants. Récupérez l’image de Remix, recréez le conteneur avec les mêmes volumes, chemins, ports et variables, puis laissez les migrations se terminer.

Après la mise à jour, les serveurs PostgreSQL qui ont déjà créé une sauvegarde et dont la planification est active prévoient une nouvelle copie au prochain créneau de maintenance. Une lecture en cours peut la reporter. [Sauvegardes et récupération des anciennes archives](docs/pse/DOCKER-MIGRATION.fr.md#sauvegardes-postgresql).

Pour revenir en arrière, restaurez la sauvegarde avec l’image correspondante. Si vous utilisez encore `ghcr.io/aerya/ether-remix:latest`, le miroir reste disponible.

[Migration et changement d’image](docs/pse/DOCKER-MIGRATION.fr.md) · [Journal des modifications](CHANGELOG.md)

<a id="alldebrid-sur-un-vps--mediaflow-et-gluetun"></a>
<a id="nav-alldebrid-sur-un-vps-mediaflow-et-gluetun"></a>
<a id="nav-des-sources-reunies-et-une-recherche-anticipee"></a>
<a id="sources"></a>
<a id="un-seul-index-de-releases"></a>

## Sources et intégrations

Dans **Sources**, choisissez où chercher les fichiers et quel service peut les lire. Par exemple, Prowlarr peut trouver plusieurs versions d’un film. Remix applique vos préférences, puis confie la version retenue à un débrideur ou à un client compatible.

| Vous souhaitez… | Solutions disponibles |
| --- | --- |
| Lire vos propres fichiers | Dossiers locaux, montages réseau, FTP, SFTP et iBroadcast pour la musique |
| [Demandes Seerr et SeerrNG](docs/pse/REQUESTS.fr.md) | Affichez les disponibilités avant toute demande avec Jellyfin émulé sans compte Plex, ou avec Plex et un jeton vérifié par Plex.tv. Remix vérifie son index et regroupe les disponibilités avec celles de SeerrCatalog dans la bibliothèque Demandes. Sur un même profil Remix, créez une bibliothèque par personne avec le filtre Demandeur Seerr / SeerrNG. La [recherche par étapes](docs/pse/REQUESTS.fr.md#recherche-par-étapes-et-lecture) consulte les PRE, Alkodiques et les entrées RSS locales avant de solliciter les indexeurs Prowlarr autorisés dans la limite de leurs quotas. Pour un même film ou épisode, deux annonces PRE distinctes à la qualité demandée peuvent arrêter la veille. Pour une demande de fichier, seules les références utilisables comptent dans ce seuil. Ce mode réserve les débrideurs et les addons à la lecture et aux actions manuelles. SeerrNG peut aussi envoyer les albums et livres à Remix via les destinations émulées DroppedNeedle et BookOrbit. Confirmez dans Remix la playlist personnelle, l’édition audio ou la conversion d’un EPUB par Piper local. |
| [Afficher une liste de suivi SeerrNG](docs/pse/REQUESTS.fr.md#afficher-une-liste-de-suivi-seerrng) | Avec l’import des demandes actif, créez une bibliothèque par compte SeerrNG. Choisissez qui peut y voir les films et séries déjà connus de Remix. La synchronisation ne crée aucune demande. |
| Alimenter le catalogue | Listes MDBList, flux RSS, SeerrCatalog, Pre et catalogues Stremio |
| Rechercher des fichiers | Prowlarr, Jackett, NZBHydra2, StreamFusion Reborn et extensions Stremio. Une [API StreamFusion compatible](docs/pse/STREAMFUSION.fr.md#filtres-du-catalogue) permet aussi de filtrer le catalogue par résolution, codec et cache. |
| Lire à la demande | Débrideurs, Usenet ou extensions fournissant un flux. Les Alkodiques nécessitent AllDebrid et une clé de lecture StreamFusion. |
| Télécharger sur disque | Clients BitTorrent dont Hydranos, Seedstrem, XDCC Grabscher, aMule et Soulseek via slskd |
| Confier les transferts à un service externe | Libnup pour BitTorrent, Usenet et les téléchargements directs |

**Indexation facultative.** Remix peut rechercher les versions à l’avance sans télécharger les fichiers ni débloquer de liens. Vous pouvez suspendre ces recherches et continuer à utiliser l’index existant. Le filtre "lisible uniquement" s’appuie sur les sources connues.

**Pistes audio.** Avec le français en langue préférée, Remix privilégie la VF principale. Les pistes d’audiodescription et de commentaires restent sélectionnables dans le lecteur. Si vous activez [RemuxDB](docs/user-guide.md#track-details-from-remuxdb), Remix peut privilégier les pistes dans vos langues préférées. Les requêtes transmettent à l’instance l’identifiant IMDb, la saison et l’épisode éventuels ainsi qu’un identifiant aléatoire renouvelé à chaque démarrage.

<a id="nav-applications-compatibles"></a>
<a id="applications"></a>

## Applications compatibles

Activez les accès dans **Console → Applications**. Chaque spectateur retrouve ses liens dans **Votre compte**. Les fonctions disponibles et la présentation varient selon le lecteur.

| Accès | Applications et usages |
| --- | --- |
| Plex | Applications Plex, Plexamp et Kodi avec PM4K |
| Jellyfin et Emby | Infuse, Swiftfin, Findroid, Streamyfin et clients TV selon le protocole. Emby for TV 2.x sur Apple TV n’est pas pris en charge. |
| Vela et Silo | Lecteur web Vela et clients Silo sur ordinateur, mobile et téléviseur. Dans Silo, vous pouvez renommer votre profil, voir sa photo et consulter la filmographie d’un acteur. Quitter un épisode pendant son générique final peut le marquer comme vu avant 90 % de lecture. [Profils du foyer, historique, langues audio et TV en direct dans Silo](docs/pse/SILO.fr.md) |
| Stremio et Nuvio | Extension personnelle en HTTPS, choix de la version et synchronisation de l’historique et des reprises avec Nuvio, collections Nuvio créées depuis vos genres, services et bibliothèques |
| Subsonic et OpenSubsonic | Feishin, Symfonium, Supersonic, Naviamp et DSub |
| WebDAV | Infuse, VLC, Kodi et rclone |
| IPTV et réseau local | M3U, XMLTV, Xtream et DLNA |

[Compatibilité et configuration des applications](docs/pse/FEATURES.fr.md#applications-compatibles)

<a id="captures"></a>
<a id="dans-vos-applications"></a>

## En images

Captures d’une installation réelle, avec ses sources et bibliothèques configurées.

**Bibliothèques par service et affiches personnalisées dans Plex.**

[![Bibliothèques par service dans Plex](docs/screenshots/plex.png)](docs/screenshots/plex.png)

<details>
<summary><strong>Jellyfin et Feishin</strong></summary>

**Catalogue de séries dans Jellyfin Desktop.**

[![Catalogue de séries dans Jellyfin Desktop](docs/screenshots/jellyfin.png)](docs/screenshots/jellyfin.png)

**Playlists et bibliothèque musicale dans Feishin.**

[![Playlists et bibliothèque musicale dans Feishin](docs/screenshots/feishin.png)](docs/screenshots/feishin.png)

</details>

<details>
<summary><strong>Découvrir la console Ether-Remix</strong></summary>

**Statistiques du catalogue.**

[![Statistiques du catalogue](docs/screenshots/console-statistiques.png)](docs/screenshots/console-statistiques.png)

**Cartes de navigation personnalisables.**

[![Cartes de navigation personnalisables](docs/screenshots/console-visuels.png)](docs/screenshots/console-visuels.png)

**Configuration des sources.**

[![Configuration des sources](docs/screenshots/console-sources.png)](docs/screenshots/console-sources.png)

**Préférences de lecture.**

[![Préférences de lecture](docs/screenshots/console-lecture.png)](docs/screenshots/console-lecture.png)

**Organisation des contenus.**

[![Organisation des contenus](docs/screenshots/console-contenus.png)](docs/screenshots/console-contenus.png)

**Suivi et synchronisation Nuvio.**

[![Suivi et synchronisation Nuvio](docs/screenshots/console-suivi.png)](docs/screenshots/console-suivi.png)

</details>

<details>
<summary><strong>Lecteur de livres audio et conversion EPUB</strong></summary>

**Reprise, parties, vitesse et marque-pages sur mobile.**

<img src="docs/assets/screenshots/audiobook-reader-mobile.png" width="360" alt="Lecteur de livres audio sur mobile">

**Piper local installé depuis la WebUI.**

![Piper local prêt à convertir depuis Remix](docs/assets/screenshots/piper-local-fr.png)

**Conversion d’un EPUB en M4B avec choix de la voix et suivi de la progression.**

![Conversion EPUB en audio](docs/assets/screenshots/audiobook-tts-fr.png)

</details>

<a id="nav-documentation"></a>
<a id="documentation"></a>

## Guides et dépannage

| Besoin | Guides |
| --- | --- |
| Installation, console et médias locaux | [Guide utilisateur](docs/pse/GUIDE.fr.md) · [Assistant de configuration](docs/pse/SETUP.fr.md) · [Dossiers et iBroadcast](docs/pse/GUIDE.fr.md#médias-locaux-et-ibroadcast) |
| Fonctions, bibliothèques, partage et clients | [Fonctionnalités détaillées](docs/pse/FEATURES.fr.md) |
| Catalogue, recherche et priorités | [Catalogue](docs/pse/CATALOGUE.fr.md) · [Index des releases](docs/pse/RELEASE_LIBRARY.fr.md) · [Priorités](docs/pse/QUICK_SOURCES.fr.md) |
| Enrichissement du catalogue | [StreamFusion](docs/pse/STREAMFUSION.fr.md) · [SeerrCatalog](docs/pse/SEERRCATALOG.fr.md) · [Pre](docs/pse/PRE.fr.md) |
| Téléchargement et sources distantes | [Libnup](docs/pse/LIBNUP.fr.md) · [Torrent](docs/pse/TORRENT.fr.md) · [Seedstrem](docs/pse/SEEDSTREM.fr.md) · [XDCC](docs/pse/XDCC.fr.md) · [FTP/SFTP](docs/pse/FTP.fr.md) · [aMule/slskd](docs/pse/PEER.fr.md) |
| Musique, playlists et découverte | [Sources audio](docs/pse/AUDIO-SOURCES.fr.md) · [Playlists/AudioMuse](docs/pse/MUSIC-FLOWS.fr.md) · [Digarr](docs/pse/DIGARR.fr.md) · [Explorer la musique](docs/pse/MUSIC-EXPLORE.fr.md) · [Radios, Sonic et portraits Subsonic](docs/pse/SUBSONIC-RADIO-SONIC.fr.md) |
| Livres audio et demandes | [Bibliothèques locales et plugins, ReadMeABook et Shelfmark](docs/pse/AUDIOBOOKS.fr.md) |
| Sous-titres | [SubSense](docs/pse/SUBSENSE.fr.md) · [Addic7ed](docs/pse/ADDIC7ED.fr.md) · [SubMaker](docs/pse/SUBMAKER.fr.md) |
| Réseau | [AllDebrid/MediaFlow/proxys](docs/alldebrid-mediaflow.md) |
| Animés et numérotation | [Correspondance des épisodes](docs/pse/ANIME.fr.md) |
| Sources francophones | [Alkodiques](docs/pse/ALKODIQUES.fr.md) · [Flux RSS](docs/pse/RSS.fr.md) |
| Historique Plex | [Vérifier et réparer un import](docs/pse/plex-history-repair.md) |

Quand TMDB refuse une page au-delà de sa limite de pagination pour une même journée, Remix traite les modifications accessibles et poursuit la synchronisation. Le journal indique la date et la première page inaccessible. Certaines fiches peuvent rester obsolètes.

<a id="nav-origine-et-licence"></a>
<a id="origine-et-licence"></a>

## Origine et contributions

Ether-Remix s’appuie sur [Ether](https://github.com/braedonsaunders/ether), le serveur multimédia libre de **Braedon Saunders**. Merci aux contributeurs d’Ether et à [JukeBox](https://mdblist.com/lists/jukebox8786/) pour ses listes MDBList.

Pour contribuer, ouvrez une PR vers `main` en suivant les [règles du fork](docs/pse/FORK.fr.md). Les tests et la détection des secrets sont obligatoires.

Autres projets et crédits

- Inspirations · [Remux](https://github.com/lostb1t/remux) · [Eclipse](https://eclipsemusic.app/) · [Monochrome](https://monochrome.st/) · [Polyfin](https://github.com/moodiness/polyfin) · [Silo Server](https://github.com/Silo-Server/silo-server)
- Intégrations · [Scrob](https://github.com/Aerya/scrob) · [XDCC Grabscher](https://github.com/CaptainEpix/xdcc-grabscher) (CaptainEpix)
- FTP / SFTP · [pkg/sftp](https://github.com/pkg/sftp) · [jlaffaye/ftp](https://github.com/jlaffaye/ftp)

Les métadonnées vidéo proviennent de [TMDB](https://www.themoviedb.org/). TMDB n’approuve ni ne certifie ce projet.

[Licence](LICENSE) · [Informations légales](LEGAL.md) · [Composants tiers](THIRD_PARTY_NOTICES.md)
