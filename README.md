**Libnup** : fournisseur natif facultatif pour BitTorrent, Usenet et DDL, avec suivi des jobs, stockage, lecture API/Stremio et conservation protégée. Prowlarr, Jackett et NZBHydra2 fournissent toujours les `.torrent`/`.nzb` ; Remix récupère puis envoie ces fichiers à Libnup. [Configuration et visuels](docs/pse/LIBNUP.fr.md). Le panneau du compte est réservé au propriétaire.

**SubSense** : dans Lecture > Sous-titres, ajoutez le manifeste personnel de [l’instance publique](https://subsense.nepiraw.com/) ou de votre [serveur auto-hébergé](https://github.com/NepiRaw/Stremio-SubSense). Recherche de sous-titres existants pour films et séries, sans création ni traduction ; SubMaker reste indépendant. [Configuration](docs/pse/SUBSENSE.fr.md).

**Hydranos** : dans Sources > Clients BitTorrent, les liens vers le projet officiel et le fork avec options figurent sous la description des clients.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/ether-remix-signature-dark.svg">
    <img src=".github/assets/ether-remix-signature-light.svg" width="560" alt="Ether Remix">
  </picture>
</p>

# Ether-Remix

La migration depuis Ether conserve la configuration, y compris les chaînes IPTV manuelles. Les migrations des plugins reconnaissent les colonnes déjà présentes et ajoutent les réglages propres à Remix, sans réinitialiser la base. Une réparation dédiée ajoute aussi `collections_members.origins_json` si cette colonne manque après migration et demande la reconstruction des collections, sans supprimer leurs membres. Sauvegardez le volume complet avant le changement ; pour revenir à Ether, restaurez cette sauvegarde.

**Films, séries, animés et musique dans vos applications habituelles.**

Ether-Remix réunit vos sources distantes et vos fichiers locaux dans un serveur multimédia à la demande, basé sur [Ether](https://github.com/braedonsaunders/ether). Il ajoute un catalogue orienté français, des bibliothèques personnalisées, la musique et un suivi par spectateur.

**Français · [English](README.en.md)** · Docker **amd64 / arm64** · **GPL-3.0**

[Fonctionnalités](#fonctionnalites) · [Sources](#sources) · [Applications](#applications) · [Installation](#demarrer) · [Documentation](#documentation)

> **Remix Média n’embarque aucune source de contenu par défaut. Chaque utilisateur doit ajouter et configurer ses propres sources.** Les intégrations listées ici sont des possibilités de connexion, pas des contenus fournis.

- **Compatibilité Eclipse** : les requêtes de manifeste, recherche et résolution des flux utilisent le User-Agent standard du client HTTP Go. Cela évite les refus liés à l'ancien identifiant personnalisé sur certains hébergements, sans changer le routage réseau.

- **Sources des lectures** : Activité > En cours et Historique affichent la source sélectionnée et le débrideur utilisé lorsqu’il est connu, pour la vidéo et la musique. Les anciennes écoutes sans provenance restent signalées comme inconnues.

- **Moteur Ether actualisé** : évolutions amont intégrées aux sources et bibliothèques Remix, avec conservation des collections désactivées, des restrictions par spectateur et du routage réseau par source. Restauration des sauvegardes et arrêt des tâches Remix adaptés au nouveau moteur. [Compatibilité du fork](docs/pse/FORK.fr.md).

- **À la demande** : debrid et Usenet peuvent être lus en flux, sans téléchargement préalable obligatoire, Sonarr/Radarr ou montage à scanner.
- **Avec votre installation** : Remix peut coexister avec un serveur Plex, Jellyfin ou Emby existant.
- **Selon vos sources** : certains connecteurs écrivent sur disque. Un titre au catalogue ne garantit pas sa lecture.

- **Alkodiques** : VF garantie par la source, rapprochement par TMDB avec contrôle des contradictions (le numéro d'épisode établi par le titre l'emporte sur celui du nom, avec un StreamFusion à jour), suivi des fichiers retenus et des motifs de rejet. Les anciens rejets sont réévalués automatiquement. [Détails](docs/pse/ALKODIQUES.fr.md).

- **Sous-titres Addic7ed** : séries avec votre compte, session navigateur chiffrée, recherche par langue et version, cache et gestion des limites. [Configuration](docs/pse/ADDIC7ED.fr.md).

- **Livres audio** : bibliothèques de plugins séparées, albums et pistes dans Plex, type livre audio dans Jellyfin et reprise d’écoute. [Configuration](docs/pse/AUDIOBOOKS.fr.md).

- **Livres audio locaux** : choisissez ce type dans Sources > Fichiers locaux pour importer des M4B ou des livres en plusieurs fichiers, avec partage et reprise par partie.

- **Demandes de livres audio** : connexion facultative à ReadMeABook, recherche française et suivi des demandes depuis Sources > Livres audio. Le service reste responsable des téléchargements.

- **Shelfmark au choix** : utilisez-le à la place de ReadMeABook pour envoyer des demandes de livres audio français ; le choix de la release reste dans Shelfmark.

- **Hydranos** est proposé dans Sources > Clients BitTorrent, avec clé d’API ou identifiants administrateur. [Projet officiel](https://github.com/Kheopsian/Hydranos) · [Fork Aerya](https://github.com/Aerya/Hydranos) : client spoofing par moteur et passerelle vers des Gluetun existants par moteur (plusieurs VPN ou moteurs en direct). Le projet officiel possède déjà des fonctions VPN par moteur. [Configuration](docs/pse/TORRENT.fr.md).

## En images

Captures d’une installation réelle, avec ses sources et bibliothèques configurées.

**Bibliothèques par service et affiches personnalisées dans Plex.**

[![Bibliothèques par service dans Plex](docs/screenshots/plex.png)](docs/screenshots/plex.png)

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

## Ce que vous pouvez faire

### <img src="docs/assets/icons/movie.svg" width="24" height="24" alt=""> Regarder selon vos préférences

- **Films, séries, animés, concerts et spectacles** : un catalogue commun dans vos applications habituelles.
- **Langues et qualité** : VF, VFF, VFQ, MULTi, exceptions VOSTFR ; profils par bibliothèque ou collection, résolution, codecs, HDR et taille.
- **Catalogue filtré** : mode « lisible uniquement », bibliothèques Alkodiques et règles de visibilité propres à chaque bibliothèque.
- **Sous-titres** : recherche de fichiers existants avec SubSense (instance publique ou auto-hébergée), sources externes et traduction française facultative avec SubMaker.

### <img src="docs/assets/icons/books.svg" width="24" height="24" alt=""> Composer vos bibliothèques et votre accueil

- **Collections à thème** : genres, studios, services, animés, documentaires ou sélections personnelles ; catégories par genre dans Plex.
- **Démarrage rapide** : listes JukeBox, import Xperience et catalogues Stremio ; actualisation des collections réglable.
- **Catalogues RSS** : plusieurs flux sans doublons, test avant enregistrement, bibliothèques Films/Séries et rangées de recommandations.
- **Votre présentation** : rangées ordonnées, modèles de disposition réutilisables, cartes de navigation, packs de visuels et affiches personnalisées.

### <img src="docs/assets/icons/vinyl.svg" width="24" height="24" alt=""> Écouter, explorer et créer des playlists

- **Votre musique au même endroit** : catalogue Deezer, fichiers locaux et comptes iBroadcast, selon les sources configurées.
- **Découvertes** : genres, tops par pays, nouveautés et artistes similaires ; recommandations AudioMuse et Digarr facultatives.
- **Playlists personnelles** : imports Deezer, Spotify, ListenBrainz, CSV/XSPF ; synchronisations et mixes programmés par spectateur.
- **Accès Subsonic** : plusieurs identifiants nommés par spectateur, mots de passe consultables et révocation individuelle depuis Applications ou Contenus → Musique. Les accès existants restent valides.
- **Portraits Subsonic** : les identifiants de portrait et les identifiants d’artiste sont acceptés pour les images, notamment dans Naviamp, sans changer les métadonnées des autres clients.
- **Vos habitudes d’écoute** : favoris, historique, scrobbling Last.fm et statistiques ; Plexamp, clients Jellyfin et applications Subsonic.
- **Paroles musicales** : simples ou synchronisées via LRCLIB, à la demande dans Feishin et les clients OpenSubsonic/Jellyfin compatibles.
- **Radio Internet et Sonic** : stations Subsonic persistantes par spectateur ; similarité sonore et chemins OpenSubsonic via AudioMuse, uniquement pour les morceaux locaux analysés et accessibles. [Configuration et limites](docs/pse/SUBSONIC-RADIO-SONIC.fr.md).

### <img src="docs/assets/icons/plug.svg" width="24" height="24" alt=""> Réunir vos sources et préparer la lecture

- **Sources au choix** : debrid, Usenet, addons Stremio, indexeurs et connecteurs facultatifs détaillés [ci-dessous](#sources).
- **Recherche anticipée** : index commun des releases, priorités, budgets par source et pause des recherches pendant la lecture.
- **Sélection contrôlée** : identité du média, langues et qualité vérifiées ; sources de secours selon vos réglages.
- **Vos fichiers** : vidéos personnelles et musique locale, dossiers ou montages réseau, diagnostic des fichiers absents sans suppression des originaux.

### <img src="docs/assets/icons/users.svg" width="24" height="24" alt=""> Retrouver son suivi, partager à son rythme

- **Un espace par spectateur** : bibliothèques autorisées, sources privées ou partagées, contrôle parental et limites de flux.
- **Reprise entre applications** : historique et « Continuer à regarder », avec les nouveaux épisodes des séries suivies.
- **Suivi externe** : import d’historique Plex, synchronisation Scrob et liaison Nuvio par spectateur.
- **Activité vidéo et musicale** : lectures en cours, historique, tendances, erreurs et résultats de recherche par source.

### <img src="docs/assets/icons/adjustments-horizontal.svg" width="24" height="24" alt=""> Administrer depuis la WebUI

- **Assistant de configuration** : huit étapes et aperçu des changements avant application.
- **Modes Simple et Expert** : réglages regroupés par usage, diagnostics de connexion et de lecture.
- **Apparence** : français/anglais, six palettes en clair et sombre, visuels personnalisables.
- **Socle Ether** : accès multi-clients, télévision en direct et guide EPG, transcodage et gestion du cache.

<details>
<summary><strong>Catalogue, disponibilité et recherche : les distinctions utiles</strong></summary>

- Une fiche au catalogue ne garantit pas une source lisible. Le mode « lisible uniquement » utilise les releases connues et vos critères ; la recherche, la watchlist et la reprise conservent leurs propres règles.
- **Sources par bibliothèque** : chaque bibliothèque Ether peut suivre ce réglage, se limiter aux Alkodiques ou montrer toutes les sources, dans sa grille et ses rangées recommandées. Option « toutes langues » avec confirmation, limitée à 20 000 titres, avec priorité et recherche réglables dans l’onglet Indexation. Indexation : actions groupées sur les lignes cochées.
- **Alkodiques à la première installation** : choix dédié à l’étape Sources, avec test d’AllDebrid et de StreamFusion, sans indexeur, résumé et progression de la première synchronisation.
- **Films et séries « uniquement Alkodiques »** : réglage facultatif par type pour les bibliothèques, l’accueil, les recommandations et la recherche, avec import des fiches manquantes.
- **Catalogue Alkodiques intégral** : sépare le contenu d’une bibliothèque Remix de ses recommandations facultatives, sans plafond de 5 000 titres pour la bibliothèque. Couvre les titres reconnus localement, avec les filtres et droits habituels.
- Alkodiques inclut les références acceptées de la synchronisation et des recherches SFR ; les titres encore sans fichier restent prioritaires pour la recherche. StreamFusion vérifie les liens. Une série peut apparaître dès qu’un épisode est disponible.
- La recherche automatique prépare les références sans télécharger ni débrider les fichiers ; les addons externes peuvent effectuer leurs propres appels. Pour une série, la recherche initiale couvre S01E01, pas toute la saison.
- Couper la recherche automatique conserve l’index. Changer ses quotas, son rythme ou ses sources préserve les caches de lecture.

[Catalogue](docs/pse/CATALOGUE.fr.md) · [Index et limites](docs/pse/RELEASE_LIBRARY.fr.md) · [Alkodiques](docs/pse/ALKODIQUES.fr.md) · [Première installation Alkodiques en images](docs/pse/ALKODIQUES-SETUP.fr.md)

</details>

<details>
<summary><strong>Personnalisation, partage et fichiers locaux</strong></summary>

- Composez l’accueil et les recommandations des bibliothèques, puis sauvegardez et réappliquez vos modèles de disposition.
- Les droits des bibliothèques Remix s’appliquent dans Plex, Stremio et Jellyfin. Jellyfin permet aussi des exclusions dans ses derniers ajouts.
- Dossiers locaux et comptes iBroadcast sont privés par défaut, partageables au choix. Les listes légères chargent les détails à l’ouverture d’une fiche ou à la lecture.
- Les packs de cartes, galeries et fournisseurs d’affiches ont leurs propres prérequis. Le rendu des rangées et des cartes varie selon le client.

[Fonctionnalités détaillées](docs/pse/FEATURES.fr.md) · [Guide de personnalisation](docs/pse/GUIDE.fr.md)

</details>


## Dans vos applications

**Catalogue de séries dans Jellyfin Desktop.**

[![Catalogue de séries dans Jellyfin Desktop](docs/screenshots/jellyfin.png)](docs/screenshots/jellyfin.png)

**Playlists et bibliothèque musicale dans Feishin.**

[![Playlists et bibliothèque musicale dans Feishin](docs/screenshots/feishin.png)](docs/screenshots/feishin.png)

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

<a id="alldebrid-sur-un-vps--mediaflow-et-gluetun"></a>
<a id="nav-alldebrid-sur-un-vps-mediaflow-et-gluetun"></a>
<a id="nav-des-sources-reunies-et-une-recherche-anticipee"></a>
<a id="sources"></a>
<a id="un-seul-index-de-releases"></a>

## Sources et intégrations

Les sources de catalogue décrivent les contenus ; une source de lecture fournit leur accès. Choisissez uniquement les intégrations utiles à votre installation.

**Aucune de ces sources n’est fournie avec Remix Média : ajoutez vos propres services, comptes ou dossiers.**

| Source ou service | Rôle et prérequis |
| --- | --- |
| **Debrid / Usenet** | Lecture à la demande avec vos comptes et fournisseurs ; priorités, quotas et solutions de repli configurables. |
| **Prowlarr, Jackett, NZBHydra2 / addons Stremio** | Recherche de releases et, selon l’addon, accès aux flux. Une voie de lecture compatible reste nécessaire. Un seul proxy par addon couvre requêtes et lecture. |
| **StreamFusion Reborn / SeerrCatalog / Pre** | Import ou enrichissement du catalogue et des références. SeerrCatalog nécessite son service externe ; Pre, en bêta, fournit des annonces, pas des liens de lecture. |
| **Alkodiques (API StreamFusion)** | Fichiers AllDebrid déjà vérifiés de votre StreamFusion, lus par son API en lecture seule (copie locale tenue à jour, tous les épisodes des titres du catalogue, un seul déblocage de lien). Compte AllDebrid et clé de lecture StreamFusion requis. Facultatif. [Guide](docs/pse/ALKODIQUES.fr.md). |
| **Client torrent / Seedstrem / XDCC Grabscher** | Téléchargement sur disque ; Seedstrem et Grabscher nécessitent leurs services externes. Sources facultatives. |
| **FTP / SFTP** | Lecture distante possible sans copie complète, avec cache ; serveur et accès requis. Facultatif. |
| **aMule / Soulseek (slskd)** | Recherche vidéo et musicale, transferts manuels ou à la lecture ; lecture après réception complète. Services externes et dossier partagé requis. |
| **Fichiers locaux / iBroadcast** | Vos vidéos et fichiers audio depuis des dossiers ou montages réseau ; bibliothèques musicales iBroadcast avec vos comptes. |
| **Sources musicales** | Catalogue Deezer et lecture via les sources activées : notamment Eclipse, Audius, DMM/debrid et OpenDeezer avec votre propre compte Deezer. |
| **Deezer / Spotify / ListenBrainz / Last.fm** | Parcours, import ou synchronisation de playlists selon le service ; suivi de playlists et mixes personnels programmés. |
| **AudioMuse / Digarr** | AudioMuse suggère des morceaux locaux déjà analysés ; Digarr recommande artistes/albums et permet de créer des playlists depuis les albums retrouvés. Services externes facultatifs, sans garantie de disponibilité audio. |

Les connecteurs torrent, XDCC, FTP/SFTP, aMule et slskd sont désactivés par défaut. Les **priorités** permettent de préférer Usenet ou BitTorrent et de limiter le recours aux débrideurs. La **recherche automatique** prépare l’index sans télécharger ni débrider les fichiers ; les addons distants peuvent effectuer leurs propres appels. Pour les séries, l’indexation initiale couvre S01E01, pas une saison complète. [Priorités](docs/pse/QUICK_SOURCES.fr.md) · [Index et limites](docs/pse/RELEASE_LIBRARY.fr.md).

**Réseau par source** : les flux RSS et PRE peuvent utiliser la sortie globale, une connexion directe, un proxy HTTP/HTTPS/SOCKS5 ou MediaFlow, sans repli direct en cas d’échec. [RSS](docs/pse/RSS.fr.md) · [PRE](docs/pse/PRE.fr.md).

**Diagnostic proxy AllDebrid** : le test de connexion utilise les réglages enregistrés et vérifie uniquement la sonde IP générale. Général affiche la route de chaque compte AllDebrid : proxy du compte, sinon MediaFlow, sinon proxy global si le débridage est activé. Testez ensuite le compte et une lecture. [Guide réseau](docs/alldebrid-mediaflow.md). Lors d’un refus AllDebrid NO_SERVER, Activité > Historique conserve l’IP renvoyée par la sonde du domaine API AllDebrid, son horodatage et la route utilisée. Les refus rapprochés conservent le diagnostic horodaté ; un échec précise sa cause et permet une nouvelle tentative après cinq secondes. La sonde utilise le même domaine et le même routage que l’API ; une sortie tournante peut néanmoins changer entre deux requêtes. Le secours externe est explicitement nommé "IP de sortie mesurée". La sonde ne prouve pas l’IP de la requête refusée ; les anciens refus ne sont pas enrichis rétroactivement.

<a id="nav-applications-compatibles"></a>
<a id="applications"></a>

## Applications compatibles

| Accès | Exemples et particularités |
| --- | --- |
| **Plex** | Applications Plex, Plexamp et Kodi avec PM4K. |
| **Jellyfin / Emby** | Infuse, Swiftfin, Findroid, Streamyfin et clients TV compatibles. Emby for TV 2.x sur Apple TV non pris en charge. |
| **Silo** | Clients ordinateur, mobile et TV. |
| **Vela** | Le serveur installe le client web signé compatible avec la version d’Ether intégrée à Remix. |
| **Stremio** | Extension personnelle HTTPS, avec catalogues ou fichiers seuls ; choix des versions et qualités. |
| **Nuvio** | Liaison par spectateur, installation du lien Stremio, reprise et historique synchronisés dans les deux sens. |
| **WebDAV** | Infuse, VLC, Kodi et rclone. |
| **IPTV / réseau local** | M3U, XMLTV, Xtream et DLNA, selon les accès activés. |
| **Subsonic** | Symfonium, Feishin, Supersonic, DSub et autres clients musicaux compatibles. |

Activez les accès dans **Console → Applications**. Chaque spectateur retrouve ses liens dans **Votre compte**. Les fonctions et l’affichage dépendent du client. [Compatibilité et réglages Stremio/Nuvio](docs/pse/FEATURES.fr.md#applications-compatibles).

<a id="nav-demarrer"></a>
<a id="demarrer"></a>
<a id="démarrer"></a>

## Installation rapide

1. Installez `ghcr.io/remix-media/ether-remix:latest` avec le [Compose du guide](docs/pse/GUIDE.fr.md#installation). Rendez `/config` et `/cache` persistants.
2. Ouvrez `http://<hôte>:32400/ether/` et suivez l’assistant. Le port est configurable avec `ETHER_PORT`.
3. Dans **Remix → Sources**, ajoutez vos comptes et fournisseurs ; réglez langues, qualité et priorités dans **Lecture**.
4. Si souhaité, activez **Rechercher automatiquement des releases** dans **Indexation**, puis consultez **Releases**. Sa désactivation conserve l’index et son usage à la lecture.
5. Activez les applications et connectez vos spectateurs. Pour Subsonic à jeton : **Applications → Subsonic / OpenSubsonic** ou **Contenus → Musique → Clients musicaux**. Le mode **Expert** affiche les réglages supplémentaires ; **Diagnostic** aide à comprendre une lecture impossible.

Pour migrer depuis Ether, sauvegardez `/config`, arrêtez l’ancien serveur et réutilisez ses volumes. Utilisez HTTPS pour les accès distants. L’ancienne image `ghcr.io/aerya/ether-remix:latest` reste maintenue par un miroir : les installations existantes peuvent la conserver. [Migration Docker](docs/pse/DOCKER-MIGRATION.fr.md).

<a id="nav-documentation"></a>
<a id="documentation"></a>

## Documentation par besoin

| Besoin | Guides |
| --- | --- |
| Installation, console et médias locaux | [Guide utilisateur](docs/pse/GUIDE.fr.md) · [Assistant de configuration](docs/pse/SETUP.fr.md) · [Dossiers et iBroadcast](docs/pse/GUIDE.fr.md#médias-locaux-et-ibroadcast) |
| Fonctions, bibliothèques, partage et clients | [Fonctionnalités détaillées](docs/pse/FEATURES.fr.md) |
| Catalogue, recherche et priorités | [Catalogue](docs/pse/CATALOGUE.fr.md) · [Index des releases](docs/pse/RELEASE_LIBRARY.fr.md) · [Priorités](docs/pse/QUICK_SOURCES.fr.md) |
| Enrichissement du catalogue | [StreamFusion](docs/pse/STREAMFUSION.fr.md) · [SeerrCatalog](docs/pse/SEERRCATALOG.fr.md) · [Pre](docs/pse/PRE.fr.md) |
| Téléchargement et sources distantes | [Torrent](docs/pse/TORRENT.fr.md) · [Seedstrem](docs/pse/SEEDSTREM.fr.md) · [XDCC](docs/pse/XDCC.fr.md) · [FTP/SFTP](docs/pse/FTP.fr.md) · [aMule/slskd](docs/pse/PEER.fr.md) |
| Musique, playlists et découverte | [Sources audio](docs/pse/AUDIO-SOURCES.fr.md) · [Playlists/AudioMuse](docs/pse/MUSIC-FLOWS.fr.md) · [Digarr](docs/pse/DIGARR.fr.md) · [Explorer la musique](docs/pse/MUSIC-EXPLORE.fr.md) |
| Réseau et sous-titres | [AllDebrid/MediaFlow/proxys](docs/alldebrid-mediaflow.md) · [SubMaker](docs/pse/SUBMAKER.fr.md) |

Les nouveautés détaillées sont dans la console. Les guides conservent les réglages, prérequis et limites de chaque fonction.

<a id="nav-origine-et-licence"></a>
<a id="origine-et-licence"></a>

## Origine et contribution

Ether-Remix est un fork d’[Ether](https://github.com/braedonsaunders/ether) de Braedon Saunders, sous **GPL-3.0**.

Merci à **[JukeBox](https://mdblist.com/lists/jukebox8786/)** pour ses listes MDBList, utilisées dans la configuration rapide et les sélections automatiques.

Inspirations : [Remux](https://github.com/lostb1t/remux), [Eclipse](https://eclipsemusic.app/), [Monochrome](https://monochrome.st/), [Polyfin](https://github.com/moodiness/polyfin) et [Silo Server](https://github.com/Silo-Server/silo-server). Intégration de suivi : [Scrob](https://github.com/Aerya/scrob). Source XDCC : [XDCC Grabscher](https://github.com/CaptainEpix/xdcc-grabscher) de CaptainEpix. Source FTP / SFTP : [pkg/sftp](https://github.com/pkg/sftp), [jlaffaye/ftp](https://github.com/jlaffaye/ftp). Les métadonnées vidéo utilisent [TMDB](https://www.themoviedb.org/), sans approbation ni certification de TMDB.

[Licence](LICENSE) · [Informations légales](LEGAL.md) · [Composants tiers](THIRD_PARTY_NOTICES.md)

Les contributions passent par une PR vers `main`, avec CI et détection des secrets obligatoires. Les PR de `kesurof/Ether-Remix` ouvertes par `kesurof` fusionnent automatiquement après validation. [Règles de contribution et synchronisation](docs/pse/FORK.fr.md).

Le logo Remix-Media identifie la console ; le numéro de version et le lien Remix du pied de menu ouvrent ce dépôt, à côté du crédit Ether.
