# Alkodiques par l'API de StreamFusion

Cette source facultative lit les fichiers AllDebrid **déjà vérifiés** (Alkodiques) de votre [StreamFusion Reborn](STREAMFUSION.fr.md) par son **API HTTP en lecture seule**, sans accès à PostgreSQL. Elle est **désactivée par défaut**. Elle est interrogée avant les autres sources et ne coûte qu'un déblocage de lien (`link/unlock`) à la lecture : aucun magnet n'est ajouté.

Prérequis : un StreamFusion Reborn qui expose l'API ALKO (`SFR_ALKO_ENABLED=true`, version récente) et un compte AllDebrid actif dans Remix. Sur un StreamFusion trop ancien, la console affiche « API absente ».

## Mise en place

### Première installation, pas à pas

Version illustrée : [première installation en images](ALKODIQUES-SETUP.fr.md).

Il vous faut un compte **AllDebrid** actif et un **StreamFusion** avec l’API ALKO, sur le même réseau Docker que Remix.

1. **Langue**, **Applications**, **Compte** : comme pour toute installation (Plex peut être connecté plus tard).
2. **Sources** : choisissez Alkodiques, saisissez les clés, testez.
3. **Résumé** : dossier et taille du cache, clé API TMDB à saisir et tester si le serveur n’en a pas déjà une (cas des images Ether-Remix).
4. **Terminer** : la console est utilisable tout de suite. Le panneau de fin, puis **Remix → Sources**, suivent la lecture du catalogue et l’import des fiches ; les titres arrivent au fil de l’eau.

À la première installation, choisissez **Alkodiques** à l’étape **Sources** : clé AllDebrid (avec son proxy facultatif), adresse et clé de lecture StreamFusion, puis **Tester**. Les deux tests doivent réussir ; aucun indexeur n’est demandé. Films et séries sont alors limités aux Alkodiques (recherche comprise), le filtre FR/MULTi/VOSTFR est activé si le français est choisi et la recherche automatique de releases est désactivée ; tout se modifie ensuite dans la console. `PSE_ALKO_URL` et `PSE_ALKO_KEY`, s’ils sont définis, préremplissent le formulaire.

En rouvrant la configuration, la carte reste proposée et les valeurs enregistrées sont acceptées sans ressaisie. Choisir Alkodiques désactive les autres sources après confirmation, sans les supprimer ; choisir une autre source désactive Alkodiques à l’enregistrement.

Réglage manuel, hors assistant :

1. Dans l'administration de StreamFusion, ouvrez `/admin/api-keys#alko` : elle affiche l'**adresse interne** conseillée (`http://stream-fusion:8080`) et la **clé de lecture**, consultable à tout moment. La clé change si `SECRET_API_KEY` change : il faut alors la recopier.
2. Remix et StreamFusion doivent partager un réseau Docker (voir [STREAMFUSION.fr.md](STREAMFUSION.fr.md#adapter-le-compose), étape 2). L'adresse peut être privée : Remix ne la fait pas passer par le filtre des adresses publiques.
3. Dans **Ether-Remix → Sources → Alkodiques (API StreamFusion)**, renseignez l'adresse et la clé, enregistrez, puis **Tester la connexion**. Activez la source.

| Réglage | Défaut | Rôle |
| --- | --- | --- |
| `PSE_ALKO` | désactivé | Active la source. Exige une clé. |
| `PSE_ALKO_URL` | `http://stream-fusion:8080` | Adresse de l'API (http ou https, sans identifiants, paramètres ni fragment). |
| `PSE_ALKO_KEY` | — | Clé de lecture (en-tête `alko-key`). Masquée ; jamais journalisée. |
| `PSE_ALKO_LANG_FR` | oui | Compatibilité : les liens Alkodiques garantissent la VF ; aucun fichier n'est écarté pour une mention FR absente. |
| `PSE_ALKO_IMPORT_MISSING` | désactivé | Importe les fiches TMDB manquantes des films et séries sans imposer de filtre exclusif. |
| `PSE_ALKO_INTERVAL` | 10 min | Délai entre deux synchronisations (minimum 2 min). |

## Fonctionnement

- **Copie locale** : Remix garde le catalogue dans sa base (table `pse_alko_files`). La recherche à la lecture lit cette copie : **aucun appel réseau**. Environ 380 000 fichiers sont attendus ; la lecture complète transfère plusieurs centaines de Mo de JSON, **page par page** (1 000 fichiers), avec une mémoire bornée, par transactions de lots (environ 1,4 s par page, soit une dizaine de minutes pour 380 000 fichiers, quelques minutes de plus avec le catalogue « lisible uniquement » ; le nettoyage final et le rafraîchissement des observations se font par petites tranches, sans bloquer l'écriture). Elle s'interrompt pendant les lectures et reprend là où elle s'est arrêtée après un redémarrage. Les fichiers disparus de SFR sont retirés à la fin.
- **Suivi** : ensuite, Remix suit le journal des modifications de SFR. Pour chaque ligne du journal, il relit le fichier par identifiant (`playback_id`) : présent, il est mis à jour ; absent, il est supprimé. Il ne supprime jamais « à l'aveugle ». Le repère n'avance à `last_seq` que sur la dernière page et si le journal est valide.
- **Relecture complète** si SFR l'impose (HTTP 410, `purge_seq` au-delà du repère, `last_seq` inférieur au repère, époque différente) ou si le journal reste invalide plus de deux cycles (au plus une fois toutes les 6 heures). Changer l'adresse de l'API repart de zéro.
- **Publication** : seuls les titres **présents dans le catalogue** de Remix sont publiés, **tous les épisodes** compris (saison 0 comprise). Un titre qui entre au catalogue après la synchronisation est rattrapé : à chaque passage, Remix vérifie par lots de 500 les titres jamais vérifiés (au plus deux minutes par passage, puis chaque titre une fois tous les 30 jours).
- **Même fichier, même identifiant** : les releases gardent l'identifiant et le GUID `sfr-alko:<playback_id>` des Alkodiques PostgreSQL, donc la lecture, les priorités (`resolver.verifiedFiles`) et la [bibliothèque de références](RELEASE_LIBRARY.fr.md) fonctionnent comme avant. La lecture PostgreSQL des Alkodiques n'est **ignorée** qu'une fois la source active (activée, adresse valide, clé présente) **et** une première lecture complète réussie : tant que SFR répond 404 (trop ancien), que la clé est refusée ou que la première synchronisation n'est pas terminée, l'ancien chemin continue. À la fin de cette première lecture, Remix retire les anciennes lignes PostgreSQL des Alkodiques (et leurs références) pour éviter les doublons ; les torrents SFR par PostgreSQL ne changent pas.
- **Pistes audio** : le `media_info` de chaque fichier est décodé à la synchronisation (compact, dans la copie locale) et les langues des pistes audio sont retenues. La VF est garantie par la source et ajoutée aux langues de la release, indépendamment du nom. Les autres sources conservent leurs règles de langue. Un `media_info` absent ou illisible est ignoré sans erreur.

## Sécurité

La recherche de cette source n'est jamais mise en cache (le cache de recherche d'Ether écrirait les liens en clair). Le lien source (`source_url`) contient un jeton AllDebrid privé. Il est **chiffré au repos** avec la clé de configuration de Remix, n'apparaît dans aucun journal, aucune erreur ni la console, et n'est déchiffré qu'à la recherche. La clé de lecture est masquée dans la console. Les erreurs affichées sont génériques (clé refusée, API absente, vues indisponibles, injoignable) : jamais l'adresse, la clé ni un lien.

## Diagnostic

La carte affiche le nombre de fichiers (films et épisodes), les fichiers retenus pour votre catalogue, ceux en attente de rapprochement et les rejets par motif, l'état du journal, la dernière synchronisation et la dernière erreur. **Synchroniser maintenant** déclenche un passage.

| Message | Cause |
| --- | --- |
| Clé refusée | Clé absente, fausse ou changée (`SECRET_API_KEY`). Recopiez-la depuis `/admin/api-keys#alko`. |
| API absente | StreamFusion trop ancien, ou lecture ALKO désactivée. |
| Vues indisponibles | Migration ALKO non appliquée côté StreamFusion. |
| Injoignable | Adresse fausse ou réseau Docker non partagé. |
| Journal inactif ou en retard | SFR applique des lots sans journal : Remix relit tout périodiquement (au plus toutes les 6 heures). |

<a id="import"></a>

## Compléter le catalogue sans filtrer les autres sources

Dans **Remix → Sources → Alkodiques**, activez **Importer les fiches manquantes** puis enregistrez. Remix demande en arrière-plan les fiches TMDB des films et séries absents. Une série ne demande qu’une fiche, quel que soit le nombre d’épisodes en attente. L’import respecte les pauses pendant la lecture. Le mode exclusif inclut déjà cet import pour chaque type sélectionné.

Le compteur des fiches à importer et celui des fichiers en attente mesurent donc deux choses différentes. Une fois la fiche obtenue, la synchronisation réexamine les fichiers. Les règles de visibilité et de qualité continuent de s’appliquer. Désactiver l’option arrête les nouvelles demandes hors mode exclusif et conserve les fiches déjà importées.

## Films et séries : uniquement les Alkodiques

Dans la carte Alkodiques, deux réglages indépendants, **désactivés par défaut** : **Films : uniquement les Alkodiques** et **Séries : uniquement les Alkodiques**. Chacun a une case **Appliquer aussi à la recherche**, cochée par défaut.

| Réglage | Défaut | Rôle |
| --- | --- | --- |
| `PSE_ALKO_ONLY_MOVIES`, `PSE_ALKO_ONLY_SHOWS` | désactivé | N'affiche que les titres du type ayant un fichier Alkodiques. |
| `PSE_ALKO_ONLY_SEARCH_MOVIES`, `PSE_ALKO_ONLY_SEARCH_SHOWS` | oui | Applique le filtre à la recherche des spectateurs. |

- **Portée** : les bibliothèques Films et Séries et les bibliothèques Ether, l'accueil, les collections, les titres similaires et les recommandations. Les bibliothèques Remix, la reprise de lecture, la liste de suivi, les médias locaux, l'indexation et la recherche d'administration ne changent pas.
- **Visibilité** : les titres Alkodiques sous les seuils de popularité et de votes apparaissent ; les titres ajoutés à la main sans fichier Alkodiques sont masqués ; une série apparaît dès qu'un épisode est disponible. « Catalogue en français » et « lisible uniquement » continuent de s'appliquer.
- **Source désactivée ou sans titre publié** : le filtre reste sans effet et la carte le signale.
- **Import des fiches** : les titres du miroir absents du catalogue sont demandés à TMDB, six à la fois, en tâche de fond : le débit est celui du limiteur TMDB d'Ether et la navigation garde la priorité. L'import se met en pause pendant les lectures et publie les nouveaux titres toutes les deux minutes. L'import reprend après un redémarrage ; un titre introuvable est redemandé après 30 jours. La carte indique les fiches à importer, importées, introuvables, en erreur et importées sans fichier retenu.
- **Après désactivation** : les fiches importées restent au catalogue. Celles qui passent les seuils d'Ether y apparaissent comme les autres.
- **Limites** : les fichiers écartés par les règles de rapprochement ou de sélection ne font pas apparaître leur titre. Un titre affiché n'est pas forcément lisible avec les Alkodiques : un fichier rattaché au mauvais titre (écarté à la lecture, par exemple sur sa durée) ou au-dessus de la résolution maximale du profil compte pour l'affichage. Les collections dont les règles se calculent sur le catalogue n'incluent pas les titres sous les seuils, et les collections de sorties à venir ou mixtes ne sont pas filtrées. La filmographie d'un acteur dans Plex et les décomptes de franchises ne sont pas filtrés, et la recherche descriptive (IA) suit le réglage de la bibliothèque.

## Choix par bibliothèque Ether

Dans les réglages d’une bibliothèque Ether créée à partir de sources du catalogue ou d’une collection, le bloc **Ether-Remix → Sources des titres** propose : **Suivre le réglage global** (défaut), **Alkodiques uniquement** ou **Toutes les sources**. Le choix est enregistré immédiatement et l’emporte sur « uniquement les Alkodiques ». Les bibliothèques intégrées Films et Séries n’ont pas ce réglage.

- Il s’applique à la grille de la bibliothèque, à ses compteurs dans les applications et dans la console, à ses listes d’épisodes et à ses rangées recommandées. L’accueil et la recherche (générale ou lancée depuis la bibliothèque) suivent encore le réglage global. L’onglet Règles compte, lui, tous les titres des règles, sans filtre Remix.
- Rangées : « Toutes les sources » concerne surtout les rangées de collections. Les rangées calculées par Ether (tendances, populaires, suggestions) partent d’un choix de titres établi avec le réglage global. La page ouverte depuis une rangée de collection (« tout voir ») suit aussi le réglage global.
- « Toutes les sources » lève seulement la limite Alkodiques : « catalogue en français » et « lisible uniquement » continuent de s’appliquer.
- « Alkodiques uniquement » sans le réglage global ne montre pas les titres sous les seuils de popularité et de votes.
- Les priorités de lecture ne changent pas.

### Toutes langues

Le même bloc propose **Toutes langues** : la grille, les listes d’épisodes et les rangées de collections de la bibliothèque montrent aussi les titres sans version française. Films, Séries et l’accueil ne changent pas.

- L’activation demande une confirmation, qui indique le nombre de titres et l’état de la recherche automatique de releases.
- Les titres deviennent des **exceptions de langue** : si la recherche automatique est active, ils sont cherchés (appels externes). Seuls les 2 000 premiers titres prioritaires du serveur passent avant le reste, les priorités choisies à la main d’abord ; un titre présent dans plusieurs listes ne compte et n’est cherché qu’une fois. Sinon rien n’est cherché ; avec « lisible uniquement », seuls les titres ayant déjà une source connue apparaissent. L’activer plus tard les fait chercher sans nouvelle confirmation.
- Limite : **20 000 titres** par bibliothèque. Au-delà, l’activation est refusée ; une bibliothèque qui dépasse ensuite la limite est suspendue (aucune exception) jusqu’à repasser dessous.
- Suivi : **Ether-Remix → Indexation → Bibliothèques en toutes langues** liste ces bibliothèques, leur état et, page par page, les titres que l’option ajoute (source connue, cherché sans résultat ou jamais cherché). « Titres prioritaires », au-dessus, ne compte que les priorités choisies à la main.
- Sur chaque bibliothèque de ce bloc : **niveau de priorité**, **Chercher maintenant** (jamais cherchés d’abord, 2 000 au plus), **Actualiser** et **Désactiver la recherche**. **Désactiver la recherche** existe aussi sur chaque collection et bibliothèque Remix de « Indexation des collections », avec confirmation. Désactivée, l’indexeur ne cherche plus du tout les titres concernés, y compris ceux présents aussi ailleurs ; ils restent affichés, la lecture et la recherche faite par un spectateur dans une application restent actives, et les imports ne changent pas. Pour une collection, tous ses titres enregistrés sont concernés, quels que soient la rotation, la limite d’affichage ou les droits, même collection désactivée ; après sa reconstruction, la liste est relue dans la minute.
- Les deux blocs permettent de cocher des lignes, ou **Tout sélectionner** (toute la liste filtrée, même au-delà des 50 affichées), puis d’agir sur la sélection : désactiver, activer, régler la priorité, chercher maintenant, actualiser.
- Avant un retour à une image antérieure, remettre à **Normale** les priorités des bibliothèques « toutes langues » (l’ancienne version les appliquerait à la bibliothèque Remix de même numéro). Les recherches désactivées y sont ignorées.
- La liste est relue après un changement du réglage puis périodiquement : l’effet peut prendre quelques instants. Un titre qui quitte une bibliothèque reste exempté pendant quelques relectures ; désactiver l’option le retire à la relecture suivante.
- Une exception vaut pour le titre : ses releases en VO sont aussi acceptées s’il est lu depuis Films ou Séries. Avec des profils qualité actifs, ce sont eux qui décident des releases retenues.

## Bibliothèques limitées aux Alkodiques

Dans l’éditeur d’une bibliothèque Remix, ouvrez **Contenus visibles** et cochez **Seulement les titres disponibles sur Alkodiques**. La source doit être active et configurée. Le filtre croise les collections de cette bibliothèque avec les références Alkodiques acceptées par Remix lors de la synchronisation ou des recherches SFR, quelle que soit leur source. Il s’applique aux rangées, à la recherche limitée à la bibliothèque et aux compteurs, avant pagination, avec les règles de visibilité et les droits habituels.

Une série apparaît dès qu’un épisode est disponible ; les saisons et épisodes indisponibles ne sont pas masqués individuellement. SFR vérifie les liens : Remix ne les sonde pas. Si la source est désactivée, une bibliothèque ainsi filtrée reste vide ; décochez l’option pour retrouver tous ses titres. Les autres bibliothèques restent inchangées.

L’index des titres est remplacé atomiquement en fin de synchronisation et actualisé après nettoyage des références. Une recherche SFR acceptée actualise seulement le film ou la série concerné et invalide les caches de bibliothèque après enregistrement. Pour la recherche de fond, les titres sans Alkodique conservent leur priorité : seul le critère de disponibilité est ignoré, pas les autres règles de visibilité. Le recalcul global « lisible uniquement » lit et écrit par petits lots de titres, avec l’analyse hors transaction d’écriture.

Avec l’import SFR ou Alkodiques, laissez la recherche automatique de fond désactivée si ces imports couvrent vos besoins : leurs références alimentent déjà l’index commun. Les réglages de rythme et de quota se changent dans la console, sans recréation du conteneur ni vidage des caches de lecture. Le quota journalier limite le total ; seul le rythme espace les recherches.

## Catalogue intégral et recommandations indépendantes

À la création ou à la modification d’une bibliothèque Remix, choisissez **Contenu de la bibliothèque → Catalogue Alkodiques intégral**. L’onglet Bibliothèque utilise directement les titres reconnus dans l’index local Alkodiques (`pse_alko_titles`), avec leurs métadonnées déjà présentes. Il n’est plus constitué par l’union des collections et n’a pas leur plafond de 5 000 titres. La synchronisation et les recherches SFR acceptées actualisent cet index ; la navigation ne lance ni recherche réseau ni téléchargement.

Choisissez Films, Séries ou Films & séries, puis ajoutez éventuellement des collections pour les recommandations. Modifier ou retirer ces collections ne réduit pas le catalogue de la bibliothèque. Plex conserve ses rangées dans Recommandé ; Jellyfin conserve ses collections ; Stremio propose un catalogue intégral par type en plus des rangées sélectionnées. Les bibliothèques existantes restent en mode **Titres des collections**, avec leur comportement habituel. Le plafond des collections elles-mêmes reste inchangé.

« Intégral » désigne tous les titres Alkodiques reconnus localement, pas tous les fichiers bruts du serveur SFR : les titres sans correspondance ou métadonnées locales ne peuvent pas encore être affichés. Les règles de visibilité, de langue, de disponibilité et de contrôle parental continuent de s’appliquer. Une série peut apparaître avec un seul épisode disponible. Si la source Alkodiques est désactivée, cette bibliothèque reste vide. L’aperçu **Contenus visibles** compte le catalogue intégral avant et après les règles de visibilité ; les filtres propres au spectateur sont ensuite appliqués dans son client.

## Rapprochement et réévaluation

Ces règles concernent uniquement les fichiers vérifiés de l’API Alkodiques dont l’identifiant TMDB concorde avec la fiche.

- **Film.** Un décalage d’un an est admis si le nom analysé correspond exactement au titre local ou original après normalisation et si le catalogue ne contient aucun film homonyme pour l’année du fichier. Après un import, la synchronisation locale réexamine les films dont un homonyme vient d’apparaître ou de disparaître dans une année voisine. Si le doute persiste, le fichier concerné est écarté.
- **Série.** L’année de la saison est acceptée si la fiche de cette saison la confirme et si le fichier désigne précisément la saison et l’épisode attendus. Remix reconnaît aussi les formes comme "Saison 2 Épisode 6". Un nombre seul ou une plage ambiguë ne suffit pas.
- **Années dans les noms.** Dans `1923.S01E03` ou `1971 The Year That Music Changed Everything S01E03`, les quatre chiffres appartiennent au titre. Dans `Columbo.Edition.2023.S02E05`, 2023 désigne l’édition. Une année différente sans mention d’édition reste soumise au contrôle habituel.
- **Numéros d’épisode.** Remix reconnaît aussi `Les.Experts.05E08`, `TitreS02E05` et `Titre.S02E05MULTi`. Ces corrections et celles des années ci-dessus exigent un titre local ou original exact après normalisation, sans homonyme connu, y compris parmi les alias. La saison et l’épisode doivent correspondre à ceux de la source et le numéro doit être compris dans la saison connue. Les épisodes spéciaux de saison zéro sont exclus de ces corrections.
- **Canaux audio.** Pour un film dont le titre et l’année concordent, Remix distingue `5.1x265` et `7.1x265` d’un épisode 265. Il vérifie qu’aucun autre numéro d’épisode ne subsiste après séparation des canaux et du codec.
- **Méthode StreamFusion.** Le compteur du miroir indique combien de fichiers comportent une valeur `verified_by`. La vue de lecture v5 ne fournit pas ce champ. Lorsque l’API le transmet, seules les méthodes `unified_tmdb_episode_title` et `unified_tmdb_alternate_relative_group` permettent de privilégier le numéro fourni sur un nom contradictoire. Le fichier reste lié à cet épisode. Après un changement de version de StreamFusion, vérifiez que les anciennes entrées ont également été actualisées.

La sélection selon les réglages du propriétaire précède la publication. Un fichier n'est marqué retenu qu'après l'enregistrement de sa référence chiffrée ; une erreur d'écriture interrompt le passage et permet sa reprise. Le miroir garde les fichiers rejetés avec leur motif, sans exposer leurs liens. Les fichiers sans fiche locale restent en attente.

La prochaine synchronisation réévalue automatiquement les fichiers jugés avec les anciennes règles, par lots et avec reprise après redémarrage, sans relire tout le catalogue distant. Les changements de règles de qualité, de filtre du catalogue et de disponibilité déclenchent aussi cette réévaluation. Le bouton **Synchroniser maintenant** permet de lancer le passage.
