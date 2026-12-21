<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/ether-remix-signature-dark.svg">
    <img src=".github/assets/ether-remix-signature-light.svg" width="560" alt="Ether Remix">
  </picture>
</p>

# Ether-Remix

**Films, séries, animés, musique et livres audio dans vos applications habituelles.**

Ether-Remix réunit vos sources distantes et vos fichiers locaux dans un serveur multimédia à la demande, basé sur [Ether](https://github.com/braedonsaunders/ether). Il ajoute un catalogue orienté français, des bibliothèques personnalisées et un suivi par spectateur. Il peut coexister avec un serveur Plex, Jellyfin ou Emby existant.

La [version 0.4.1 d’Ether](release-notes/v0.4.1.md) ajoute les limites de visionnage par profil et enrichit l’historique. Les vérifications automatiques réutilisent les résultats en cache. Les scans configurés dans Remix conservent leur budget de recherche.

**Français · [English](README.en.md)** · Docker **amd64 / arm64** · **GPL-3.0**

[Installation](#demarrer) · [Mise à jour](#mise-a-jour) · [Fonctionnalités](#fonctionnalites) · [Sources](#sources) · [Applications](#applications) · [Captures](#captures) · [Documentation](#documentation)

> **Remix Média n’embarque aucune source de contenu par défaut.** Ajoutez vos services, comptes ou dossiers. Debrid et Usenet permettent une lecture à la demande ; d’autres connecteurs téléchargent les fichiers sur disque. La présence d’un titre au catalogue ne garantit pas sa lecture.

<a id="nav-demarrer"></a>
<a id="demarrer"></a>
<a id="démarrer"></a>

## Installation rapide

1. Installez `ghcr.io/remix-media/ether-remix:latest` avec le [Compose du guide](docs/pse/GUIDE.fr.md#installation). Rendez `/config` et `/cache` persistants.
2. Ouvrez `http://<hôte>:32400/ether/` et suivez l’assistant. Le port est configurable avec `ETHER_PORT`.
3. Dans **Remix → Sources**, ajoutez vos comptes et fournisseurs ; réglez langues, qualité et priorités dans **Lecture**.
4. Si souhaité, activez **Rechercher automatiquement des releases** dans **Indexation**, puis consultez **Releases**. Sa désactivation conserve l’index et son usage à la lecture.
5. Activez les applications et connectez vos spectateurs. Pour Subsonic à jeton : **Applications → Subsonic / OpenSubsonic** ou **Contenus → Musique → Clients musicaux**. Le mode **Expert** affiche les réglages supplémentaires ; **Diagnostic** aide à comprendre une lecture impossible.

<a id="mise-a-jour"></a>

<a id="migrer-depuis-ether"></a>

### Mettre à jour Remix ou migrer depuis Ether

1. Arrêtez le serveur et sauvegardez tout le volume `/config`, y compris la base SQLite, la configuration et la clé des identifiants.
2. Démarrez Remix avec les mêmes volumes. Le passage à Ether 0.4.0 migre la base et importe les anciens dossiers locaux. La configuration et les chaînes IPTV ajoutées manuellement sont conservées.
3. Pour revenir en arrière, restaurez la sauvegarde avec l’image correspondante.

[Consulter le journal des modifications](CHANGELOG.md)

Les bibliothèques à thème n’ouvrent que les titres de leur type et gardent leur onglet Collections réduit à leurs rangées.

Avec une grande bibliothèque musicale locale, l’ouverture des films et séries pouvait dépasser le délai de 15 secondes sur SQLite. Remix recherche désormais les vidéos dans un index dédié. La mise à jour est automatique. Gardez vos dossiers et vos fichiers en place.

Sur SQLite, le filtre du catalogue en français vérifie plus vite les langues des releases. Le premier démarrage après la mise à jour peut prendre plus de temps pendant la reconstruction de l’index. Aucune réindexation des sources n’est nécessaire.

Les grandes bibliothèques Plex s’ouvrent plus vite lorsque des épisodes locaux sont associés à des séries. Dès le démarrage, Remix tient compte des droits de chaque spectateur pour les pages et les totaux en cache. Aucun réglage supplémentaire n’est nécessaire.

Les cartes de collection respectent les dossiers locaux privés et les droits de bibliothèque se relisent à jour après une révocation.

Remix filtre les titres pour ne garder que ceux en français et lisibles avant d’appliquer la rotation et la limite de la collection. Une rangée limitée à quatre titres en affiche deux si seuls deux titres remplissent ces critères.

Les migrations des collections tolèrent une base issue d’Ether officiel ou d’un ancien Remix et créent la file de reconstruction manquante d’une installation neuve. Les collections masquées le restent.

Les rangées de recommandations importées depuis Ether 0.3.32 sont adaptées automatiquement pour débloquer le Jukebox. Les listes de tendances disposent d’un délai par source et une source en échec n’est pas réessayée pendant la même reconstruction.

L’ancienne image `ghcr.io/aerya/ether-remix:latest` reste maintenue par un miroir. Utilisez HTTPS pour les accès distants. [Guide de migration et réparations automatiques](docs/pse/DOCKER-MIGRATION.fr.md).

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

## Fonctionnalités

### <img src="docs/assets/icons/movie.svg" width="24" height="24" alt=""> Regarder selon vos préférences

- **Films, séries, animés, concerts et spectacles** : un catalogue commun dans vos applications habituelles.
- **Animés** : correspondances détaillées Anime-Lists facultatives et diagnostic par épisode. [Guide](docs/pse/ANIME.fr.md).
- **Langues et qualité** : VF, VFF, VFQ, MULTi, exceptions VOSTFR ; profils par bibliothèque ou collection, résolution, codecs, HDR et taille.
- **Catalogue filtré** : mode "lisible uniquement", bibliothèques Alkodiques et règles de visibilité propres à chaque bibliothèque.
- **Sous-titres** : recherche de fichiers existants avec [SubSense](docs/pse/SUBSENSE.fr.md) ou [Addic7ed](docs/pse/ADDIC7ED.fr.md), sources externes et traduction française facultative avec [SubMaker](docs/pse/SUBMAKER.fr.md).

### <img src="docs/assets/icons/books.svg" width="24" height="24" alt=""> Composer vos bibliothèques et votre accueil

- Dans **Bibliothèques**, ajoutez des dossiers de films, séries ou vidéos personnelles. Les titres restent au catalogue quand le disque est hors ligne.
- Chaque compte de la console peut marquer ses **collections favorites**.
- **Collections à thème** : genres, studios, services, animés, documentaires ou sélections personnelles ; catégories par genre dans Plex.
- **Démarrage rapide** : listes JukeBox, import Xperience et catalogues Stremio ; actualisation des collections réglable.
- **Catalogues RSS** : plusieurs flux sans doublons, test avant enregistrement, bibliothèques Films/Séries et rangées de recommandations.
- **Votre présentation** : rangées ordonnées, modèles de disposition applicables par profil et partageables, cartes de navigation, packs de visuels et affiches personnalisées.

### <img src="docs/assets/icons/vinyl.svg" width="24" height="24" alt=""> Écouter, explorer et créer des playlists

- **Votre musique au même endroit** : catalogue Deezer, fichiers locaux et comptes iBroadcast, selon les sources configurées.
- **Plexamp** annonce les pistes distantes en MP3 par défaut si les seules sources actives sont OpenDeezer, Audius ou les deux. Avec OpenDeezer configuré (ARL) et un abonnement Deezer Premium, activez `PSE_MUSIC_OPENDEEZER_FLAC` pour demander le FLAC. Le format annoncé suit alors `PSE_MUSIC_QUALITY`, même si OpenDeezer se rabat sur le MP3 faute de FLAC disponible. La forme d’onde reste plate. [Compatibilité et limites](docs/pse/MUSIC-FLOWS.fr.md#plexamp).
- La page d’un artiste affiche ses artistes similaires, ses titres populaires et, pour les artistes Deezer, une fiche enrichie selon les données disponibles (biographie, genres, pays, image de fond, dans la langue du catalogue).
- Les séries qui n’existent qu’en pack de saison 1 dans la base StreamFusion Reborn sont indexées et se lisent épisode par épisode : chaque épisode lit le fichier numéroté du pack ; un plantage au chargement d’une liste de plugin est corrigé.
- **Découvertes** : genres, tops par pays, nouveautés et artistes similaires ; recommandations AudioMuse et Digarr facultatives.
- **Playlists personnelles** : imports Deezer, Spotify, ListenBrainz, CSV/XSPF ; synchronisations et mixes programmés par spectateur.
- **Accès Subsonic** : identifiants nommés par spectateur, révocation individuelle et portraits compatibles avec Naviamp. [Réglages et compatibilité](docs/pse/SUBSONIC-RADIO-SONIC.fr.md).
- **Vos habitudes d’écoute** : favoris, historique, scrobbling Last.fm et statistiques ; Plexamp, clients Jellyfin et applications Subsonic.
- **Paroles musicales** : simples ou synchronisées via LRCLIB, à la demande dans Feishin et les clients OpenSubsonic/Jellyfin compatibles.
- **Radio Internet et Sonic** : stations Subsonic persistantes par spectateur ; similarité sonore et chemins OpenSubsonic via AudioMuse, uniquement pour les morceaux locaux analysés et accessibles. [Configuration et limites](docs/pse/SUBSONIC-RADIO-SONIC.fr.md).

### <img src="docs/assets/icons/books.svg" width="24" height="24" alt=""> Écouter des livres audio

- **Lecteur web dédié** : chapitres, reprise par utilisateur, marque-pages, vitesse réglable, minuterie et suggestions de livres. [Fonctionnement et limites](docs/pse/AUDIOBOOKS.fr.md#lecteur-web-natif).
- **[EbookRequest](docs/pse/AUDIOBOOKS.fr.md#ebookrequest-et-piper-local)** permet de rechercher, demander et suivre un EPUB dans Contenus > Livres audio. Vous pouvez ensuite convertir le fichier joint avec Piper local sans volume partagé.
- **Conversion EPUB en audio facultative** : Piper installé depuis la WebUI, ou worker externe avec Piper et Kokoro ; voix françaises et anglaises, export M4B. [Installation et limites](workers/audiobook-tts/README.md).
- **Suivi audio** : identification des nouvelles lectures dans Activité > En cours et Historique ; compteurs et classement des livres / chapitres dans Écoutes, avec les filtres par période et utilisateur.
- **Parcours dédiés** : dans Contenus > Livres audio, combinez streaming, demandes de téléchargement et lecture locale ; accès direct aux bibliothèques et contrôle côté serveur des parcours désactivés.
- **Vos bibliothèques** : plugins dédiés ou fichiers locaux M4B et livres en plusieurs parties, avec partage et reprise d’écoute.
- **Vos applications** : albums et pistes dans Plex, type livre audio dans Jellyfin.
- **Métadonnées locales facultatives** : éditions françaises Audnexus, identification ciblée par ASIN ou indices concordants et correction manuelle, sans modifier les fichiers. [Guide](docs/pse/AUDIOBOOKS.fr.md#metadonnees-locales).
- **Demandes facultatives** : recherche française et suivi avec ReadMeABook ou Shelfmark ; ces services gardent la gestion des téléchargements et le choix de la release. [Configuration](docs/pse/AUDIOBOOKS.fr.md).

### <img src="docs/assets/icons/plug.svg" width="24" height="24" alt=""> Réunir vos sources et préparer la lecture

- **Sources au choix** : debrid, Usenet, addons Stremio, indexeurs et connecteurs facultatifs détaillés [ci-dessous](#sources).
- **Recherche anticipée** : index commun des releases, priorités, budgets par source et pause des recherches pendant la lecture.
- **Sélection contrôlée** : identité du média, langues et qualité vérifiées ; sources de secours selon vos réglages.
- **Vos fichiers** : vidéos personnelles et musique locale, dossiers ou montages réseau, diagnostic des fichiers absents sans suppression des originaux.

### <img src="docs/assets/icons/users.svg" width="24" height="24" alt=""> Retrouver son suivi, partager à son rythme

- **Un espace par spectateur** : bibliothèques autorisées, sources privées ou partagées, contrôle parental et limites de flux.
- **Reprise entre applications** : historique et "Continuer à regarder", avec les nouveaux épisodes des séries suivies.
- **Profils restreints** — La reprise fonctionne dans les bibliothèques personnalisées sans ouvrir les sections générales. Publiez chaque bibliothèque dans les applications utilisées, dont Vela et Stremio pour Nuvio. Les rangées de collection y sont réduites aux titres de ces bibliothèques. Les filtres et les limites d’âge restent actifs.
- Pour synchroniser les visionnages avec Plex.tv, Remix vérifie aussi le titre original et le titre anglais. Si le GUID manque, Remix attend au moins 15 minutes avant la prochaine recherche automatique. Dans Comptes connectés, cliquez sur Réessayer pour relancer les échecs sans réimporter l’historique.
- **Suivi externe** : serveur Plex ajouté avec "Se connecter avec Plex" ; import Plex de l’historique et des films/épisodes marqués "vus", même sans historique de lecture, sans jeton à saisir : l’accès de chaque personne vient des partages plex.tv, ou d’une connexion "Se connecter avec Plex" ; synchronisation Scrob et liaison Nuvio par spectateur.
- La recherche de la console retrouve les rubriques Remix en français ou en anglais, même sans accents. Essayez "AIOSources", "SubMaker", "EbookRequest" ou "Réparer".
- **Réparer un import Plex**. Dans la recherche de la console, tapez "Réparer" ou "reparer" et choisissez "Réparer l’historique Plex". Dans Intégrations > Serveurs multimédias > Plex, cliquez sur "Modifier" sur la ligne du spectateur associé. Le compte marqué "Propriétaire du serveur" sert de référence et ne peut pas être réparé. Désactivez les deux sens sur tous les serveurs de ce spectateur, enregistrez puis rouvrez la fiche sans supprimer l’association. Le propriétaire peut [prévisualiser les lectures suspectes, les sauvegarder et les retirer](docs/pse/plex-history-repair.md). La restauration est possible titre par titre si aucune nouvelle lecture ou modification n’est intervenue.
- **Activité vidéo et musicale** : lectures en cours, historique, tendances et erreurs ; source et débrideur affichés lorsqu’ils sont connus. Les anciennes lectures sans provenance restent indiquées comme inconnues.

### <img src="docs/assets/icons/adjustments-horizontal.svg" width="24" height="24" alt=""> Administrer depuis la WebUI

- **Assistant de configuration** : huit étapes et aperçu des changements avant application.
- **Modes Simple et Expert** : réglages regroupés par usage, diagnostics de connexion et de lecture.
- **Apparence** : français/anglais, six palettes en clair et sombre, visuels personnalisables.
- **Socle Ether** : accès multi-clients, télévision en direct et guide EPG, transcodage et gestion du cache.

<details>
<summary><strong>Catalogue, disponibilité et recherche : les distinctions utiles</strong></summary>

- Une fiche au catalogue ne garantit pas une source lisible. Le mode "lisible uniquement" utilise les releases connues et vos critères ; la recherche, la watchlist et la reprise conservent leurs propres règles.
- **Sources par bibliothèque** : chaque bibliothèque Ether peut suivre ce réglage, se limiter aux Alkodiques ou montrer toutes les sources, dans sa grille et ses rangées recommandées. Option "toutes langues" avec confirmation, limitée à 20 000 titres, avec priorité et recherche réglables dans l’onglet Indexation. Indexation : actions groupées sur les lignes cochées.
- **Alkodiques à la première installation** : choix dédié à l’étape Sources, avec test d’AllDebrid et de StreamFusion, sans indexeur, résumé et progression de la première synchronisation.
- **Films et séries "uniquement Alkodiques"** : réglage facultatif par type pour les bibliothèques, l’accueil, les recommandations et la recherche, avec import des fiches manquantes.
- **Noms de fichiers Alkodiques** — Remix reconnaît les titres comme *1923*, les années d’édition, les numéros comme `05E08` et les mentions audio collées au codec. [Voir les contrôles avant publication](docs/pse/ALKODIQUES.fr.md#rapprochement-et-réévaluation).
- **Fiches Alkodiques** — Dans Sources → Alkodiques, activez [Importer les fiches manquantes](docs/pse/ALKODIQUES.fr.md#import) pour compléter le catalogue sans masquer les autres sources. Remix vérifie aussi l’année de la saison et reconnaît les épisodes numérotés en français. L’arrivée d’un film homonyme relance la vérification des années voisines.
- **Catalogue Alkodiques intégral** : sépare le contenu d’une bibliothèque Remix de ses recommandations facultatives, sans plafond de 5 000 titres pour la bibliothèque. Couvre les titres reconnus localement, avec les filtres et droits habituels.
- Alkodiques inclut les références acceptées de la synchronisation et des recherches SFR ; les titres encore sans fichier restent prioritaires pour la recherche. StreamFusion vérifie les liens. Une série peut apparaître dès qu’un épisode est disponible.
- La recherche automatique prépare les références sans télécharger ni débrider les fichiers ; les addons externes peuvent effectuer leurs propres appels. Pour une série, la recherche initiale couvre S01E01, pas toute la saison.
- Couper la recherche automatique conserve l’index. Changer ses quotas, son rythme ou ses sources préserve les caches de lecture.

[Catalogue](docs/pse/CATALOGUE.fr.md) · [Index et limites](docs/pse/RELEASE_LIBRARY.fr.md) · [Alkodiques](docs/pse/ALKODIQUES.fr.md) · [Première installation Alkodiques en images](docs/pse/ALKODIQUES-SETUP.fr.md)

</details>

<details>
<summary><strong>Personnalisation, partage et fichiers locaux</strong></summary>

- Composez l’accueil et les recommandations des bibliothèques, puis enregistrez des modèles de disposition : aperçu avant application, application par profil, annulation, export et import. Un modèle peut emporter une configuration complète (bibliothèques à créer, collections, accueils adultes et enfants) ; le modèle "Famille" est fourni, et [chacun peut proposer le sien](internal/pse/layouts/gallery/README.md).
- Les droits des bibliothèques Remix s’appliquent dans Plex, Stremio et Jellyfin. Jellyfin permet aussi des exclusions dans ses derniers ajouts.
- Si vous publiez un dossier local séparément, accordez aussi l’accès à ce dossier. Sans publication distincte, ses films et épisodes reconnus peuvent alimenter les bibliothèques autorisées.
- Dossiers locaux et comptes iBroadcast sont privés par défaut, partageables au choix. Les listes légères chargent les détails à l’ouverture d’une fiche ou à la lecture.
- Les packs de cartes, galeries et fournisseurs d’affiches ont leurs propres prérequis. Le rendu des rangées et des cartes varie selon le client.

[Fonctionnalités détaillées](docs/pse/FEATURES.fr.md) · [Guide de personnalisation](docs/pse/GUIDE.fr.md)

</details>

<a id="alldebrid-sur-un-vps--mediaflow-et-gluetun"></a>
<a id="nav-alldebrid-sur-un-vps-mediaflow-et-gluetun"></a>
<a id="nav-des-sources-reunies-et-une-recherche-anticipee"></a>
<a id="sources"></a>
<a id="un-seul-index-de-releases"></a>

## Sources et intégrations

**Musique**. Quand deux morceaux ont le même ISRC, Remix écarte le résultat si les deux artistes renseignés diffèrent après normalisation. Un artiste absent ne suffit pas à rejeter la correspondance.

**Indexation passive sans débrideur**. Dans Remix > Indexation, suspendez les recherches automatiques par titre et la vérification de disponibilité. Les imports configurés restent disponibles. Ajoutez une connexion Torznab publique ou privée avec "Ajouter AIOSources". L’onglet Stremio renvoie vers [StremioFR](https://stremiofr.me/). [Fonctionnement et limites](docs/pse/SETUP.fr.md#indexation-passive).

**Page Sources**. Une navigation à gauche sépare « Où chercher » (Stremio, Alkodiques, StreamFusion Reborn, indexeurs) et « Qui lit » (débrideurs, Usenet), puis le téléchargement et le partage, la musique, les livres audio, les fichiers et la télévision. Chaque onglet dit par qui ses fichiers sont lus. Une pastille verte indique une source active, une rouge une erreur. « Ajouter une source » se trouve en haut à droite, et les indexeurs sont réunis sous un seul onglet. Sur téléphone, la navigation devient une liste en tête de page.

**Priorités de lecture**. Lecture > Priorités propose quatre profils personnalisables. Le profil « Alkodiques, Usenet, torrents, BitTorrent » essaie les Alkodiques, Usenet, les torrents de StreamFusion et des indexeurs lus par votre débrideur, le client BitTorrent puis Seedstrem. Chaque étape de Lecture > Priorités dit où elle cherche, qui la lit et ce qui lui manque.

**RemuxDB** — Dans Intégrations > RemuxDB, activez le service puis choisissez les options voulues. Les deux sont désactivées par défaut.

- **Cache persistant** conserve les analyses de torrents après redémarrage (128 Mio, actualisation après 6 h, réutilisation jusqu’à 30 jours en cas de panne).
- **Classer selon les pistes audio** favorise les sources dont les pistes correspondent aux langues préférées du profil ou du spectateur. Une analyse locale prime. Les sources sans analyse restent candidates.

Les recherches en arrière-plan transmettent à l’instance RemuxDB l’identifiant IMDb, la saison et l’épisode éventuels et un identifiant aléatoire renouvelé au démarrage. [Fonctionnement et configuration](docs/user-guide.md#track-details-from-remuxdb).

**Jackett et NZBHydra2** : en mode Expert, ouvrez Sources > Indexeurs. Utilisez **Ajouter un tracker Jackett** avec l’URL Torznab du tracker et la clé API Jackett (un ajout par tracker, sans import automatique), ou **Ajouter NZBHydra2** avec son URL API et sa clé. Les protocoles sont présélectionnés. Ces choix existent aussi dans **Ajouter une source** ; la recherche de réglages retrouve ces services par leur nom. Prowlarr conserve son import dédié.

Les sources de catalogue décrivent les contenus ; une source de lecture fournit leur accès. Choisissez uniquement les intégrations utiles à votre installation.

| Source ou service | Rôle et prérequis |
| --- | --- |
| **Debrid / Usenet** | Lecture à la demande avec vos comptes et fournisseurs ; priorités, quotas et solutions de repli configurables. |
| **Prowlarr, Jackett, NZBHydra2 / addons Stremio** | Recherche de releases et, selon l’addon, accès aux flux. Une voie de lecture compatible reste nécessaire. Un seul proxy par addon couvre requêtes et lecture. |
| **StreamFusion Reborn / SeerrCatalog / Pre** | StreamFusion : lecture en direct de son API des torrents (1.15.6 ou plus, clé de lecture) et un résumé par titre pour les listes, sans copie du catalogue ; l’ancienne lecture PostgreSQL est obsolète. Réglages dans l’onglet **Sources → StreamFusion Reborn** ; un point vert (active) ou rouge (en erreur) apparaît sur les onglets dont l’état est connu. Enrichissement du catalogue et des références. SeerrCatalog nécessite son service externe ; Pre, en bêta, fournit des annonces, pas des liens de lecture. |
| **Alkodiques (API StreamFusion)** | VF garantie par la source. Fichiers AllDebrid déjà vérifiés de votre StreamFusion, lus par son API en lecture seule (copie locale tenue à jour, tous les épisodes des titres du catalogue, un seul déblocage de lien). Compte AllDebrid et clé de lecture StreamFusion requis. Facultatif. [Guide](docs/pse/ALKODIQUES.fr.md). |
| **Libnup** | Fournisseur facultatif BitTorrent, Usenet et DDL : envoi des fichiers `.torrent`/`.nzb` fournis par les indexeurs, suivi des tâches, stockage, lecture API/Stremio et conservation protégée. Panneau du compte réservé au propriétaire. [Guide](docs/pse/LIBNUP.fr.md). |
| **Client torrent / Seedstrem / XDCC Grabscher** | Téléchargement sur disque ; Seedstrem et Grabscher nécessitent leurs services externes. Sources facultatives. |
| **FTP / SFTP** | Lecture distante possible sans copie complète, avec cache ; serveur et accès requis. Facultatif. |
| **aMule / Soulseek (slskd)** | Recherche vidéo et musicale, transferts manuels ou à la lecture ; lecture après réception complète. Services externes et dossier partagé requis. |
| **Fichiers locaux / iBroadcast** | Vos vidéos et fichiers audio depuis des dossiers ou montages réseau ; bibliothèques musicales iBroadcast avec vos comptes. |
| **Sources musicales** | Catalogue Deezer et lecture via les sources activées : notamment Eclipse, Audius, DMM/debrid et OpenDeezer avec votre propre compte Deezer. |
| **Deezer / Spotify / ListenBrainz / Last.fm** | Parcours, import ou synchronisation de playlists selon le service ; suivi de playlists et mixes personnels programmés. |
| **AudioMuse / Digarr** | AudioMuse suggère des morceaux locaux déjà analysés ; Digarr recommande artistes/albums et permet de créer des playlists depuis les albums retrouvés. Services externes facultatifs, sans garantie de disponibilité audio. |

Les connecteurs torrent, XDCC, FTP/SFTP, aMule et slskd sont désactivés par défaut. Les **priorités** permettent de préférer Usenet ou BitTorrent et de limiter le recours aux débrideurs. La **recherche automatique** prépare l’index sans télécharger ni débrider les fichiers ; les addons distants peuvent effectuer leurs propres appels. Pour les séries, l’indexation initiale couvre S01E01, pas une saison complète. [Priorités](docs/pse/QUICK_SOURCES.fr.md) · [Index et limites](docs/pse/RELEASE_LIBRARY.fr.md).

**Clients BitTorrent** : Hydranos est disponible dans Sources > Clients BitTorrent, avec clé d’API ou identifiants administrateur. [Projet officiel](https://github.com/Kheopsian/Hydranos) · [Fork Aerya](https://github.com/Aerya/Hydranos) avec client spoofing et passerelle vers des Gluetun existants par moteur. Le projet officiel possède aussi des fonctions VPN par moteur. [Configuration](docs/pse/TORRENT.fr.md).

<details>
<summary><strong>Routage réseau et diagnostic des sources</strong></summary>

- **Réseau par source** : RSS et PRE peuvent utiliser la route globale, une connexion directe, un proxy HTTP/HTTPS/SOCKS5 ou MediaFlow, sans repli direct en cas d’échec. [RSS](docs/pse/RSS.fr.md) · [PRE](docs/pse/PRE.fr.md).
- **Protection AllDebrid** activée par défaut. Remix attend la lecture (dont la décision de lecture Plex) pour débloquer un lien, y compris pour les Alkodiques. Les demandes simultanées sont regroupées et les appels espacés par compte. [Compteurs et limites](docs/alldebrid-mediaflow.md#protection-alldebrid).
- **AllDebrid** : contrôlez la route du compte, puis testez le compte et une lecture. Les diagnostics distinguent la sonde générale, la mesure sur le domaine API et les refus `NO_SERVER` ; une mesure IP ne prouve pas l’adresse d’une requête précédente. [Guide réseau](docs/alldebrid-mediaflow.md).
- **Moteur Ether** : retrouvez les règles de compatibilité et de synchronisation dans le [guide du fork](docs/pse/FORK.fr.md).

</details>

<a id="nav-applications-compatibles"></a>
<a id="applications"></a>

## Applications compatibles

| Accès | Exemples et particularités |
| --- | --- |
| **Plex** | Applications Plex, Plexamp et Kodi avec PM4K. Après un changement de langue du catalogue, les résumés et accroches Plex se renouvellent à l’ouverture des fiches. Le texte du catalogue s’affiche en attendant. |
| **Jellyfin / Emby** | Infuse, Swiftfin, Findroid, Streamyfin et clients TV compatibles. Emby for TV 2.x sur Apple TV non pris en charge. |
| **Silo** | Clients ordinateur, mobile et TV. |
| **Vela** | Le serveur installe le client web signé compatible avec la version d’Ether intégrée à Remix. |
| **Stremio** | Extension personnelle HTTPS, avec catalogues ou fichiers seuls ; choix des versions et qualités. |
| **Nuvio** | Liaison par spectateur (ligne **Connecter des applications**, panneau latéral en deux étapes : connexion puis profil), installation du lien Stremio, reprise et historique synchronisés dans les deux sens. |
| **WebDAV** | Infuse, VLC, Kodi et rclone. |
| **IPTV / réseau local** | M3U, XMLTV, Xtream et DLNA, selon les accès activés. |
| **Subsonic** | Naviamp, Symfonium, Feishin, Supersonic, DSub et autres clients musicaux compatibles. |

Activez les accès dans **Console → Applications**. Chaque spectateur retrouve ses liens dans **Votre compte**. Les fonctions et l’affichage dépendent du client. [Compatibilité et réglages Stremio/Nuvio](docs/pse/FEATURES.fr.md#applications-compatibles).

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

**Lecteur mobile : reprise, parties, vitesse et marque-pages.**

<img src="docs/assets/screenshots/audiobook-reader-mobile.png" width="360" alt="Lecteur de livres audio sur mobile">

**Piper local installé depuis la WebUI.**

![Piper local prêt à convertir depuis Remix](docs/assets/screenshots/piper-local-fr.png)

**Conversion EPUB : voix, progression, texte et export M4B.**

![Conversion EPUB en audio](docs/assets/screenshots/audiobook-tts-fr.png)

</details>

<a id="nav-documentation"></a>
<a id="documentation"></a>

## Documentation par besoin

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

Les nouveautés détaillées sont dans la console. Les guides conservent les réglages, prérequis et limites de chaque fonction.

<a id="nav-origine-et-licence"></a>
<a id="origine-et-licence"></a>

## Origine et contribution

Ether-Remix est un fork d’[Ether](https://github.com/braedonsaunders/ether) de Braedon Saunders, sous **GPL-3.0**.

Merci à **[JukeBox](https://mdblist.com/lists/jukebox8786/)** pour ses listes MDBList, utilisées dans la configuration rapide et les sélections automatiques.

Inspirations : [Remux](https://github.com/lostb1t/remux), [Eclipse](https://eclipsemusic.app/), [Monochrome](https://monochrome.st/), [Polyfin](https://github.com/moodiness/polyfin) et [Silo Server](https://github.com/Silo-Server/silo-server). Intégration de suivi : [Scrob](https://github.com/Aerya/scrob). Source XDCC : [XDCC Grabscher](https://github.com/CaptainEpix/xdcc-grabscher) de CaptainEpix. Source FTP / SFTP : [pkg/sftp](https://github.com/pkg/sftp), [jlaffaye/ftp](https://github.com/jlaffaye/ftp). Les métadonnées vidéo utilisent [TMDB](https://www.themoviedb.org/), sans approbation ni certification de TMDB.

[Licence](LICENSE) · [Informations légales](LEGAL.md) · [Composants tiers](THIRD_PARTY_NOTICES.md)

Les contributions passent par une PR vers `main`, avec CI et détection des secrets obligatoires. Les PR de `kesurof/Ether-Remix` ouvertes par `kesurof` fusionnent automatiquement après validation. [Règles de contribution et synchronisation](docs/pse/FORK.fr.md).
