# Livres audio

## Activité et écoutes

Les sessions audio affichent "Livre audio" dans `/ether/activity/now` et les nouvelles lectures conservent ce type dans `/ether/activity/history`, même si le catalogue est ensuite retiré. `/ether/activity/listening` réunit les écoutes musicales et les sessions audio ayant livré du contenu, avec compteurs et classement distincts pour les livres / chapitres. Les filtres de période, utilisateur et fuseau sont conservés. Une partie peut compter séparément ; le compteur ne signifie pas un livre terminé. Les anciennes lignes sans type de média ne sont pas reclassées automatiquement. La reprise et le temps réellement écouté dépendent des remontées du client.

Le choix d'un parcours ne configure pas son réseau. Si les indexeurs doivent rester derrière un VPN, vérifiez le routage de Prowlarr/Jackett ou le proxy sortant des indexeurs avant toute recherche. Le reverse proxy HTTPS d'accès à Remix est indépendant de cette sortie réseau.


## Choisir le parcours

Dans **Remix > Contenus > Livres audio**, enregistrez indépendamment **Streaming**, **Demandes de téléchargement** et **Lecture des dossiers locaux**. Pour le streaming seul, activez le premier et désactivez les deux autres. Les bibliothèques audio installées sont listées avec un accès à leur recherche et aux réglages de présentation dans les clients.

La désactivation est appliquée côté serveur aux nouvelles ouvertures audio distantes ou locales et aux nouvelles demandes ReadMeABook/Shelfmark. Elle ne supprime pas les fichiers, les fiches ou les reprises, ne change pas les droits de partage et n'annule pas une demande déjà envoyée. Les installations existantes conservent leurs parcours tant qu'ils ne sont pas explicitement désactivés.

Le plugin [Ether Books français](https://github.com/Remix-Media/ether-plugin-books) utilise Audible France pour les métadonnées et LibriVox pour les fichiers directement lisibles. Configurez la langue française puis synchronisez. Ses recherches de versions passent par les indexeurs Newznab/Torznab configurés, dont Prowlarr/Jackett, en catégorie audiobook `3030`. BitTorrent requiert une source de lecture compatible (par exemple un débrideur) et Usenet un moteur/fournisseur configuré. Un résultat d'indexeur n'est pas à lui seul un flux ; la disponibilité et la langue FR restent à vérifier. Dans la bibliothèque, une recherche d'au moins trois caractères peut enrichir le catalogue avec les métadonnées du plugin (Audible France / LibriVox pour Ether Books). Les résultats arrivent en arrière-plan et la liste se rafraîchit ; cette découverte ne résout pas de fichier audio et ne crée pas de demande de téléchargement.

Le streaming à la demande peut utiliser un cache local et préparer un fichier chez un débrideur. Il se distingue des demandes d'acquisition persistante à ReadMeABook/Shelfmark : désactiver ces demandes ne désactive pas la préparation nécessaire à la lecture.

**Stremio et Seedstrem :** le résolveur Ether Books n'appelle pas les addons vidéo. Leur présence dans Sources ne prouve pas une compatibilité audiobook ; il faudrait un addon capable de traiter les identifiants audio et un pont explicite. Aucun support automatique n'est annoncé pour ces addons dans ce parcours.


Installez un plugin de catalogue déclarant le média `audiobook`, par exemple [Ether Books français](https://github.com/Remix-Media/ether-plugin-books). Dans ses réglages, choisissez le français puis synchronisez le catalogue. Le catalogue et les sources de lecture sont deux éléments distincts : une fiche ne garantit pas une version disponible.

La bibliothèque du plugin reste séparée des films et de la musique. Dans ses réglages de présentation, activez Plex et/ou Jellyfin/Emby. Une désactivation explicite antérieure reste respectée et doit être changée manuellement.

Plex expose cette bibliothèque comme une bibliothèque audio : chaque livre est un album, ses fichiers sont des pistes. Un livre avec un fichier unique reçoit une piste de lecture. Les parties de livres sont lisibles comme des pistes, avec leur ordre. Jellyfin conserve la collection `audiobooks` et le type `AudioBook` pour les livres ; la présentation des parties dépend de la déclaration du plugin.

La reprise d’écoute reste active pour les livres et les pistes d’un catalogue audiobook. Elle dépend aussi des remontées de progression du client. Cela ne transforme pas Plex en lecteur spécialisé : les chapitres intégrés dans un M4B et les fonctions propres à chaque application ne sont pas garantis.

Les tests automatisés couvrent la présentation, la piste unique, les parties et la conservation de la reprise côté serveur. Un essai réel de lecture sur vos clients reste nécessaire après installation. Cette évolution n’installe aucun plugin et ne télécharge aucun livre automatiquement.

## Dossiers locaux

Dans Sources > Fichiers locaux, ajoutez un dossier monté dans le conteneur et choisissez "Livres audio". Utilisez un sous-dossier par livre ; tous les fichiers audio d’un sous-dossier forment ses parties. Chaque fichier situé directement à la racine forme un livre individuel. Les M4B, MP3 et autres formats audio du scanner sont reconnus. Le scan utilise les numéros de disque/piste lorsqu’ils sont présents, sinon l’ordre naturel des noms (2 avant 10).

Remix crée une bibliothèque de contenu gérée pour ce dossier, séparée de la musique. Elle apparaît aussi dans la liste des plugins ; gérez son contenu depuis la source locale. Les titres proviennent des tags ou noms de fichiers, sans rapprochement automatique avec Audible. La reprise est enregistrée par fichier et spectateur. Un M4B reste un fichier unique ; les chapitres intégrés dépendent du client et de l’analyse multimédia.

Le partage du dossier s’applique à la bibliothèque et à chaque ouverture de fichier. Un fichier modifié depuis le dernier scan nécessite une nouvelle analyse. Une indisponibilité du montage conserve les fiches ; retirer la source supprime son catalogue, jamais les fichiers sur disque. Un déplacement ou renommage de fichier change son identité ; un simple changement de tags conserve sa clé de progression.

## ReadMeABook

Cette connexion est facultative et réservée à l'administration de Remix. Installez et configurez ReadMeABook séparément : sa connexion Plex ou Audiobookshelf, ses indexeurs, son client de téléchargement et son dossier de sortie restent nécessaires. Remix ne se fait pas passer pour un serveur Plex doté d'ASIN Audnexus.

1. Dans ReadMeABook, choisissez Audible France et activez son filtre de langue française. Créez un jeton API pour le compte qui portera les demandes.
2. Dans Remix > Sources > Livres audio, choisissez ReadMeABook, saisissez son URL de base et son jeton, enregistrez puis testez. Le jeton est chiffré dans la base et jamais renvoyé à l'interface. Changer d'URL impose de fournir le jeton à nouveau.
3. Recherchez un titre/auteur et cliquez sur "Demander ce livre audio". Seules les métadonnées déclarées françaises sont proposées ; cela ne prouve pas la langue des fichiers téléchargés. Le choix conserve l'ASIN, l'auteur et le narrateur. Une recherche ne crée aucune demande.
4. Actualisez les statuts. Une requête identique n'est pas envoyée deux fois à la même instance. En cas de réception incertaine, vérifiez directement ReadMeABook : Remix ne réessaie pas automatiquement une écriture dont l'issue est inconnue. Les 50 dernières demandes locales sont affichées et actualisées, sans pagination distante approximative.
5. Montez le dossier final dans Remix et ajoutez-le comme source locale "Livres audio". Le scan horaire ou manuel rend les fichiers disponibles. Un statut externe `available` signifie disponible pour ReadMeABook, pas nécessairement importé dans Remix.

La connexion utilise `/api/auth/me`, `/api/audiobooks/search` et `/api/requests`. Aucun téléchargement ni réglage externe n'est déclenché par le bouton de test. Une réponse d'erreur HTTP est affichée sans son corps ni son jeton. L'authentification externe reste celle du compte du jeton, sans création d'utilisateurs distants. Utilisez HTTPS hors réseau de confiance.

## Shelfmark

Shelfmark est une alternative à ReadMeABook dans le même panneau ; un seul service est actif à la fois. Activez son système de demandes, créez un compte administrateur et configurez `SHELFMARK_API_KEY`. La clé de lecture seule ne suffit pas. Saisissez l'URL de base et cette clé dans Remix, enregistrez puis testez. Le test vérifie l'accès au parcours de demandes, qui exige une identité administrateur existante.

La recherche interroge le fournisseur de métadonnées configuré dans Shelfmark pour les audiobooks (`content_type=audiobook`). Elle transmet une préférence française, lorsqu'elle est prise en charge, et Remix conserve uniquement les fiches explicitement marquées françaises. Les fournisseurs peuvent retourner des métadonnées de livre papier : une fiche française n'identifie donc pas forcément une édition audio précise. Les langues inconnues sont exclues.

Le bouton envoie une demande de niveau livre, avec `content_type=audiobook`. Il ne choisit pas de torrent/NZB et n'appelle pas l'API de téléchargement direct. Choisissez et validez la release dans Shelfmark, qui applique ses propres règles de demandes. Les actions portent l'identité du premier administrateur associé à la clé API. Configurez la recherche et la validation françaises dans Shelfmark avant acquisition.

L'actualisation suit les demandes créées depuis Remix. Si l'historique distant dépasse la limite de lecture (2 000 demandes sans retrouver les identifiants suivis), Remix signale la limite au lieu d'inventer un statut. Un statut `fulfilled` n'est pas une preuve d'import local. Le dossier final doit être monté dans Remix et analysé comme source locale "Livres audio", de la même façon qu'avec ReadMeABook.

Changer de service invalide les sélections en cours et exige sa clé ; les demandes déjà envoyées restent affichées avec leur service d'origine. Le filtre anti-doublons est propre à l'instance et à l'identifiant du fournisseur de métadonnées : deux fournisseurs ne sont pas assimilés arbitrairement au même livre. Il n'y a pas de rapprochement automatique entre les anciennes demandes ReadMeABook et Shelfmark.

<a id="metadonnees-locales"></a>
## Métadonnées des fichiers locaux

Dans **Contenus → Livres audio**, activez puis enregistrez **Audnexus** (désactivé par défaut, `PSE_AUDIOBOOK_METADATA=off`). Ce fournisseur facultatif complète les fichiers locaux M4B/MP3 déjà analysés. Ether Books conserve son propre catalogue Audible français ; ReadMeABook et Shelfmark conservent leurs demandes et téléchargements. Aucune installation Plex ni conteneur supplémentaire.

1. Choisissez un livre local. "Identifier automatiquement ce livre" tente un ASIN explicite ou une recherche titre/auteur. Sans ASIN, le titre, l'auteur, le narrateur et la durée doivent concorder et désigner un seul résultat. Une durée connue contradictoire, des tags contradictoires ou plusieurs éditions empêchent l'association automatique. La tolérance de durée est d'une minute ou 1 %, au maximum des deux.
2. En cas d'incertitude, recherchez une édition ou vérifiez son ASIN. Contrôlez auteur, narrateur, durée, éditeur et date. Cochez la confirmation, puis appliquez l'édition au livre sélectionné. Une édition papier/numérique ou une langue inconnue/étrangère n'est pas acceptée comme édition audio française.
3. En mode Expert, "Actualiser cette fiche" renouvelle uniquement l'ASIN saisi, sans contourner le délai de reprise du fournisseur. "Retirer la correspondance" restaure la description issue des fichiers locaux.

L'enrichissement ajoute titre, résumé, couverture, auteurs, narrateurs, langue, genres, éditeur, date et série/tome lorsque fournis. La durée de lecture reste celle des fichiers. Les identifiants du livre, des parties et de la bibliothèque ne changent pas : reprise de lecture, partage et accès Plex/Jellyfin utilisent les mécanismes existants. La correction est propre au dossier racine et au livre ; deux copies situées dans des bibliothèques différentes ne sont pas fusionnées.

Les champs supplémentaires du scanner lisent `album_artist`/`artist`, `composer`/`narrator`, `asin`/`audible_asin` et `language`. Les anciens résultats du scan acquièrent ces tags lors de la prochaine analyse locale habituelle. L'activation n'exécute pas de scan ni de requête distante globale. Les recherches et identifications sont ciblées par l'administrateur ; un affichage ou un scan normal n'interroge pas Audnexus. Aucun fichier n'est réécrit, renommé ou téléchargé. Désactiver le fournisseur bloque les nouvelles interrogations, mais conserve les correspondances enregistrées jusqu'à leur retrait explicite.

Si vous corrigez l’auteur avec Audnexus, Plex affiche le même crédit sur le livre et sur chacune de ses pistes. Pour une bibliothèque existante, relancez l’analyse du dossier local afin de mettre à jour les crédits. Vous pouvez aussi choisir une fiche qui ne précise pas le nom du narrateur.

### Cache, réseau et indisponibilité

La région demandée est `fr` et seules les fiches audio déclarées françaises sont retenues. L'API `/books/search` sert à la recherche et à la vérification exacte d'un ASIN. Lors de l'audit, `/books/{ASIN}?region=fr` pouvait retourner une fiche mise en cache sous `us` ; le chemin régional de recherche a été vérifié séparément. La couverture française dépend d'Audible et d'Audnexus, sans garantie d'exhaustivité.

Le cache SQLite/PostgreSQL du fournisseur est persistant, dure sept jours et conserve au plus 1 000 requêtes après une réponse réussie. Une seule requête réseau à la fois, espacée d'au moins une seconde ; les requêtes identiques utilisent le même cache. Les appels expirent après 20 secondes et les réponses sont bornées à 2 Mio. Les erreurs imposent un délai de reprise de cinq minutes ; un HTTP 429 impose aussi un délai partagé entre recherches, persisté au redémarrage. `Retry-After` numérique ou sous forme de date HTTP est respecté, avec une pause minimale d'une minute. Les métadonnées déjà enregistrées restent disponibles. Un résultat périmé peut être affiché comme cache de secours, mais ne sert pas à une nouvelle association.

Les requêtes transmettent titre/auteur ou ASIN au fournisseur public, jamais les chemins ou fichiers audio. Le client réutilise le routage `CapMetadata`, le proxy et les protections `safefetch` d'Ether. Aucune clé API n'est nécessaire. Les couvertures autorisées proviennent de `m.media-amazon.com` et passent par les mécanismes habituels d'illustrations des bibliothèques. Le compteur est un état du cache, pas une preuve de disponibilité du livre.

### Chapitres et limites

Les chapitres externes ne sont pas importés ni substitués aux chapitres intégrés. L'audit réel de l'ASIN `B00YN5VOVM` a obtenu 27 chapitres, mais la réponse portait la région `us` malgré la demande `fr`. Cette réponse ne suffit pas à valider l'édition d'un fichier local. Les fichiers multipistes restent des parties locales ordonnées, avec reprise par fichier.

Les tags absents ou anciens peuvent empêcher l'identification automatique : utilisez alors la correction manuelle. L'ASIN n'est jamais utilisé comme nouvelle clé canonique. Les résultats d'un fournisseur ne prouvent ni la langue réelle du fichier ni son contenu. Les métadonnées étrangères ne sont pas proposées par ce complément ; le catalogue et les fichiers existants restent utilisables.

### Solutions étudiées

| Solution | Rôle et décision |
| --- | --- |
| [Audnexus](https://github.com/laxamentumtech/audnexus) / [API](https://audnex.us/) | Retenu pour cette interface locale : recherche régionale, ASIN, narrateurs, durée et métadonnées audio. Projet GPL-3.0 ; client HTTP Remix écrit séparément, sans reprise de code. Le code serveur limite par défaut à 100 requêtes/minute, valeur configurable côté hébergeur ; Remix reste à 60/minute maximum. |
| [Audnexus.bundle](https://github.com/laxamentumtech/Audnexus.bundle) et [Docker Mod](https://github.com/linuxserver/docker-mods/tree/plex-audnexus) | Agents Plex historiques, étudiés mais non installés. L'ancien lien djdembeck redirige vers laxamentumtech. |
| [Incipit](https://github.com/Healzangels/incipit-api) | Ancien fork Audnexus retrouvé dans l'index Web, mais dépôt inaccessible via Git et API GitHub lors de l'audit du 12 décembre 2026. Aucune dépendance à un service non vérifié. |
| [Ether Books français](https://github.com/Remix-Media/ether-plugin-books) | Catalogue Audible France déjà présent, notamment ASIN et narrateurs ; pas de second catalogue ni fusion automatique avec les fichiers locaux. |
| [Audiobookshelf](https://github.com/advplyr/audiobookshelf) | Référence pour lecture des tags et identification par édition ; ses fonctions de bibliothèque et de lecteur ne sont pas réimplémentées. |
| [ReadMeABook](https://github.com/kikootwo/ReadMeABook), [Shelfmark](https://github.com/calibrain/shelfmark) | Acquisition déjà intégrée. Leurs fonctions de demandes, renommage ou écriture de tags ne sont pas appelées par l'enrichissement. |

Audnexus peut être auto-hébergé avec MongoDB ; Redis et des identifiants de périphérique Audible concernent certaines fonctions serveur. Remix utilise uniquement l'API publique dans cette intégration, sans déployer ces dépendances. Les licences du code des projets ne constituent pas une licence générale sur les couvertures et textes des éditeurs ; leurs conditions de service restent applicables.

Captures de la console : [options](../assets/screenshots/audiobook-options.jpg) et [correction manuelle](../assets/screenshots/audiobook-correction.jpg). Cette dernière utilise un fichier de silence synthétique pour vérifier le mécanisme ; elle ne prouve pas l'identification du contenu réel.

## EbookRequest et Piper local

Cette connexion facultative utilise l’API d’[EbookRequest](https://github.com/zlimteck/ebookrequest_app) 1.7.5. Elle est réservée à l’administrateur Remix et indépendante de ReadMeABook et Shelfmark.

1. Dans Sources > Livres audio, ouvrez "Configurer EbookRequest". Indiquez l’URL de base de votre instance sans suffixe API et son jeton personnel, disponible dans Paramètres > Token d'accès. Utilisez un compte dédié. HTTPS est obligatoire hors boucle locale. Changer d’instance exige de saisir un nouveau jeton.
2. Activez les téléchargements de livres dans Contenus > Livres audio et ouvrez "Demander un ebook avec EbookRequest". Recherchez un titre, un auteur ou un ISBN, puis choisissez un résultat. Vous pouvez aussi saisir directement le titre et l’auteur. Vérifiez les deux champs et cliquez sur "Demander en EPUB", puis "Confirmer l’envoi". Cette action peut consommer votre quota et lancer les connecteurs de votre instance.
3. Cliquez sur "Actualiser mes demandes" pour suivre les demandes EPUB du compte connecté. L’historique reste accessible lorsque les téléchargements sont désactivés. Remix ne consulte pas la liste en arrière-plan. La protection contre les envois simultanés est locale à chaque processus Remix. Avant un envoi, il vérifie si le même titre et le même auteur figurent déjà dans une demande non annulée. Si la réponse est incertaine, vérifiez l’historique avant de réessayer. Les fichiers restent dans EbookRequest.
4. Si vous souhaitez convertir un fichier, installez Piper local dans Sources > Livres audio. Dans Contenus > Livres audio, ouvrez la conversion, testez la connexion à Piper et choisissez la voix. Cliquez sur "Lister mes EPUB EbookRequest". Le filtre titre ou auteur agit sur les demandes terminées du compte. Les liens externes, PDF et demandes sans fichier EPUB joint sont exclus.
5. Choisissez un livre que vous êtes autorisé à convertir puis cliquez sur "Importer et convertir avec Piper". Les téléchargements de livres doivent être autorisés. EbookRequest enregistre le téléchargement. Remix vérifie à nouveau la sélection puis transfère le fichier en mémoire au moteur local, sans suivre les redirections. Limites de 25 Mio par EPUB et 4 Mio pour la réponse listant les demandes.
6. Contrôlez les chapitres et lancez l’export M4B. Le fichier EPUB original reste dans le stockage EbookRequest. Aucun volume commun n’est requis. Les tâches, le texte extrait, les segments et les exports de Piper local se trouvent dans `audiobook-tts/data` sous le répertoire de données Remix. Téléchargez le M4B pour le conserver avant le nettoyage automatique des tâches terminées. Déconnecter EbookRequest retire la connexion et le jeton sans supprimer les tâches existantes.

## Conversion EPUB en audio

Dans Sources > Livres audio, activez Piper local depuis la console ou configurez le worker Docker externe facultatif. Le panneau de conversion est accessible dans Contenus > Livres audio, Lecture > Audio et Activité > Écoute. [Guide du worker](../../workers/audiobook-tts/README.md) : installation, voix FR/EN, reprise, export, ressources, consentement distant et budgets estimatifs.
## Lecteur web natif

Dans une bibliothèque de livres audio, ouvrez la fiche d'un livre puis "Ouvrir le lecteur". Le lecteur fonctionne à la demande dans la console, sans tâche de fond lorsqu'il est fermé. Les bibliothèques de plugins et les livres locaux groupés en parties partagent ce parcours. Les contrôles natifs du navigateur restent disponibles sur smartphone.

La reprise est enregistrée côté serveur par utilisateur et par livre, avec la partie et sa position, la vitesse (0,5 à 3×) et jusqu'à 200 marque-pages. La position globale est affichée uniquement lorsque les durées des parties précédentes sont connues. Si un autre appareil a modifié la position, rechargez celle du serveur avant de reprendre. En cas de coupure réseau, le bouton "Réessayer la sauvegarde" reste accessible même si la lecture démarre. Il disparaît dès que la sauvegarde réussit. Après 10 secondes sans confirmation d’une sauvegarde, le lecteur vous permet de recharger la position du serveur. Vérifiez-la avant de reprendre, car le serveur peut avoir enregistré la position sans que sa réponse vous parvienne. Si le rechargement dépasse 30 secondes, le lecteur garde la position locale et réactive le bouton de reprise. Le lecteur sauvegarde toutes les dix secondes et lors d’une pause. Une fermeture brutale du navigateur peut faire perdre les dernières secondes non transmises.

La minuterie locale propose 5 à 120 minutes. Le recul automatique retire 10 secondes après une pause de plus de 30 secondes, ou 30 secondes après une heure ; il est désactivable. Les chapitres intégrés M4B sont analysés au démarrage d'une partie avec le lecteur MP4 natif borné d'Ether. Si un format de chapitres n'est pas reconnu, le fichier reste lisible et le sélecteur n'invente pas de chapitres. Le changement de partie conserve la progression du livre.

Les suggestions portent sur un échantillon borné de la bibliothèque accessible et combinent auteurs, narrateurs, genres et douze livres récents du lecteur. Elles ne déclenchent aucune recherche distante. Les droits sont revérifiés pour la fiche, la progression et les flux ; les URLs audio utilisent les tickets temporaires existants, sans exposer de jeton fournisseur. L'API `/ether/api/audiobook-reader/` accepte les sessions de console et les sessions du portail spectateur, toujours dans les en-têtes ; l'interface actuelle est intégrée à la console. Les reprises spécialisées du lecteur ne sont pas promises comme synchronisées avec Vox, VyseTV ou un autre client ; la progression générale Ether est aussi alimentée quand les durées sont connues.

Ether Books 1.1 propose LibriVox. La [version 1.2 en préparation](https://github.com/Remix-Media/ether-plugin-books/pull/2) ajoute Littérature Audio, Archive/LibriVox, flux Audiocité/Radio France, Audiobookshelf et addons audiobook directs. Ces ajouts restent facultatifs. Les capacités et conditions de chaque source sont documentées dans le [plugin](https://github.com/Remix-Media/ether-plugin-books). AudioBookBay et Knaben utilisent exclusivement vos indexeurs Jackett/Prowlarr et la catégorie 3030.

Merci à [Ether](https://github.com/braedonsaunders/ether) pour la résolution, les droits et les tickets de streaming réutilisés, et à [Vox](https://github.com/fspecii/vox-audiobooks) pour la référence fonctionnelle du lecteur. Aucun code client n'est copié et aucun fork de Vox ou VyseTV n'est nécessaire.

Dans Plex, ouvrez la bibliothèque de livres audio avec le profil propriétaire ou un profil autorisé pour le dossier. Dans Remix, choisissez "Ouvrir le lecteur" puis "Écouter / reprendre". Le menu "Chapitres du fichier" suit la lecture et permet de changer de chapitre. Le lecteur ignore les grandes tables de taille des échantillons audio pour lire les chapitres sans télécharger le livre entier.

Les M4B audio seuls avec table de chapitres Nero (`udta/chpl`, notamment les exports FFmpeg du worker) sont lus par le parseur natif borné. Les fichiers ne contenant qu’une piste de chapitres QuickTime, sans cette table, restent lisibles mais leurs chapitres ne sont pas extraits. Les livres locaux ouverts depuis une partie partagent la reprise du livre entier.

![Navigation réelle dans un M4B synthétique à deux chapitres](../assets/screenshots/audiobook-m4b-chapters.png)
