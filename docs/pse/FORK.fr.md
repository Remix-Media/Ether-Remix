# Règles du fork PSE

## Accès aux bibliothèques personnalisées

Pour un profil sans les sections générales, activer les bibliothèques dans les applications utilisées. Nuvio lit le manifeste Stremio. Vérifier la publication sur Stremio et la présence de titres compatibles avec la limite d’âge si le manifeste est vide. Un fichier rangé dans un dossier publié séparément reste soumis aux droits de ce dossier. Les vidéos personnelles ne sont jamais accordées par correspondance avec un film ou une série.

La découverte et la reprise vérifient l’appartenance au filtre ou à la collection. Les épisodes héritent de la série, sauf pour les sources locales et Arr qui contrôlent le fichier précis. Le serveur vérifie à nouveau les droits au démarrage de la lecture.


« Ether-Remix » est le nom public du fork. Le code garde le préfixe historique `pse` (paquets, variables `PSE_*`, marqueurs `PSE-HOOK`) pour ne casser ni les configurations ni la synchronisation.

Objectif : intégrer chaque jour Ether upstream **sans casser les ajouts de PSE**, et sans résolution de conflit automatique sur le code.

## Où placer le code

| Type | Emplacement propre au fork |
| --- | --- |
| Go | `internal/pse/<fonction>/` (un paquet par ajout) |
| Go importé par un frontend | `internal/frontend/kit/<fonction>/` : `TestFrontendImports` interdit aux frontends tout autre paquet interne (ex. `scrobview`) |
| Interface web | `web/src/pse/` |
| Traductions PSE | `web/src/pse/i18n/` (catalogues complémentaires, jamais dans `web/src/i18n/locales/*.json`) |
| Workflows | `.github/workflows/pse-*.yml`, fichiers annexes dans `.github/pse/` |
| Documentation | `README.md`, `README.fr.md`, `docs/pse/` |

Les fichiers d'Ether ne sont modifiés que pour des **points d'accroche** : quelques lignes qui appellent le code PSE (enregistrement d'une route, d'un service, d'un filtre de catalogue…). Chaque point d'accroche est marqué :

```go
// PSE-HOOK: <nom de l'ajout> — voir docs/pse/FORK.fr.md
```

`git grep PSE-HOOK` liste ainsi tout ce qui peut entrer en conflit avec upstream. Points d'accroche actuels :

| Fichier d'Ether | Ajout |
| --- | --- |
| `internal/animemap/animemap.go`, `internal/app/build_sources.go`, `internal/resolver/resolver.go` | Correspondances explicites Anime-Lists facultatives (`pse_episodes.go`), branchement du service et épisode initial ; aucun changement d’identité canonique. |
| `internal/notify/notify.go` (`deliver`) | notifications FR (`internal/notify/pse_localize.go`) |
| `internal/overlays/overlays.go` (`Options.Language`), `internal/overlays/presentation.go` (`presentation`), `internal/app/discovery.go` (`buildDiscovery`) | mots des badges d’affiche (NEW SEASON, NEW EPISODE, NEW RELEASE…) traduits selon la langue du catalogue (`internal/overlays/pse_labels_locale.go`) |
| `internal/app/build_integrations.go` | indexeur de releases (`internal/app/pse_indexer.go`), API Subsonic (`internal/app/pse_music.go`) |
| `internal/catalog/browse.go` (`browseWhere`) | catalogue lisible uniquement et en français (`internal/catalog/pse_hooks.go`) |
| `internal/app/build_personalization.go` (`FilterAvailable`), `internal/app/collections.go` (`collectionOptions`), `internal/catalog/lists.go` (`Similar`), `internal/collections/collections.go` (`serve` renommé `serveMembers`, franchises) | filtre français et lisible des rangées d'accueil, des collections et des titres similaires (`internal/catalog/pse_discovery.go`, `internal/collections/pse_keys.go`) |
| `internal/catalog/browse_tally.go` (`tallyTotal`) | décompte précalculé ignoré quand les filtres Ether-Remix s'appliquent (`pseFiltersCatalog`) |
| `internal/core/interfaces.go` (`Filter.PSEUnplayable`, `Filter.PSEThemed`) | parcours de l'indexeur PSE hors catalogue « lisible uniquement » (`internal/app/pse_indexer.go`) ; filtre VF des bibliothèques à thème malgré `IncludeKeys` (`internal/catalog/pse_hooks.go`) |
| `internal/core/interfaces.go` (`Filter.PSESources`), `internal/experience/library_collection.go` (`libraryBrowseFilter`), `internal/experience/service.go` (`scopedShowFilter`), `internal/catalog/stored_episodes.go` (`splitStoredFilter`), `internal/app/libraries_console.go` (`libraryScopeFilter`) | sources des titres et « toutes langues » d’une bibliothèque Ether (`internal/pse/libopts`, appliqué par `internal/catalog/pse_hooks.go`) |
| `internal/personalize/engine.go` (`homeWithPolicy`), `internal/personalize/arrange.go` (`HubItemsFor`), `internal/personalize/build.go` (`ownerRows`, `cachedOwnerCollection`, `fetchOwnerRows`) | rangées recommandées d’une bibliothèque Ether : son choix de sources suit le contexte (`pse_library_sources.go`) |
| `web/src/pages/Setup.tsx` | choix Alkodiques à l’étape Sources, résumé à la place d’Indexeurs, Cache et Catalogue, progression finale et proxy du compte debrid (`web/src/pse/AlkoSetup.tsx`, `web/src/pse/AlkoFinish.tsx`) |
| `web/src/pages/setup/language.ts` | français proposé à la première installation et appliqué à tous les champs de langue (`web/src/pse/frenchDefault.ts`) |
| `web/src/test/setup-wizard.test.tsx` | test d’Ether : choisit l’anglais, la première installation proposant le français, et attend la région FR quand le français est choisi |
| `web/src/pages/Setup.tsx` (défilement) | chaque étape de la configuration s’ouvre en haut de page |
| `internal/admin/handlers.go` (`SetupStatus`) | étapes Sources et Indexeurs complètes avec Alkodiques et AllDebrid (`internal/pse/releasedb/alko_setup.go`) |
| `web/src/pages/libraries/LibrarySettings.tsx` | bloc Ether-Remix des réglages d’une bibliothèque (`web/src/pse/LibraryRemixOptions.tsx`) |
| `internal/catalog/sync.go` (tâche de fond) | dates de sortie pour le catalogue en français (`internal/catalog/pse_hooks.go`) |
| `internal/frontends/mediabrowser/browse.go` (vues, `/Items`, dossier) | bibliothèques Vus et notés, `AnyProviderIdEquals` (`internal/frontends/mediabrowser/pse_scrob.go`) |
| `internal/frontends/mediabrowser/browse.go` (`collectionFolder`, `writeCollectionFolder`, `search`, `items`), `internal/frontends/mediabrowser/jellyfin_browse.go` (`attachLibraryParent`, `virtualFolders`, `libraryCollageGrant`), `internal/frontends/mediabrowser/page_cache.go` (`browseCacheKey`) | navigation, collections et recherche dans les bibliothèques Remix Jellyfin, avec présentation native des vues mixtes et invalidation du cache après modification. La liste des vues ne compte pas les titres Remix ; la recherche d'une vue Remix tient dans `pseJellyfinSearch` (`internal/frontends/mediabrowser/pse_jellyfin_themes.go`) |
| `internal/frontends/mediabrowser/frontend.go` (`Handler`, routeur enveloppé) | bibliothèque Musique des clients Jellyfin (`internal/frontends/mediabrowser/pse_music.go`, `internal/pse/music/jellyfin.go`) |
| `internal/frontends/plex/routes.go` (middleware après `authenticate`), `internal/frontends/plex/handlers_library.go` (`handleSections`), `internal/frontends/plex/handlers_server.go` (`handleProviders`), `internal/frontends/plex/handlers_hubs.go` (`handleHubSearch`, `handleLibrarySearch`) | section Musique des clients Plex (`internal/frontends/plex/pse_music.go`, `internal/pse/music/plex.go`) ; liaison sans import de `internal/pse` : `internal/frontend/pse_music.go` |
| `internal/frontends/plex/playlist_queries.go` (`writePlaylistListing`), `internal/frontends/mediabrowser/playlists.go` (`writePlaylists`) | playlists Deezer et Last.fm ajoutées aux playlists d'Ether (`internal/frontends/plex/pse_music.go`, `internal/frontends/mediabrowser/pse_music.go`, `internal/pse/music/playlists*.go`) |
| `internal/frontends/mediabrowser/userdata.go` (`mutationRoutes`) | `POST …/UserData` (`internal/frontends/mediabrowser/pse_scrob.go`) |
| `internal/collections/layout_template.go`, `internal/libraries/layout_template.go`, `internal/personalize/layout_template.go`, `internal/collections/layout_template_test.go`, `internal/personalize/layout_template_test.go`, `internal/pse/themes/layout_template.go` | Parties des modèles de disposition (fichiers Remix dans des paquets d’Ether) : aperçu, application par profil, historique et annulation. Les tests suivent ce contrat. |
| `internal/app/pse_console.go`, `internal/personalize/pse_portable_layout.go`, `internal/personalize/layout_template.go`, `internal/collections/pse_portable_layout.go`, `internal/libraries/pse_portable_layout.go` | Import/export JSON des modèles de disposition (`internal/pse/layouts`), conversion des anciennes captures, aperçu des réglages, insertion des collections et des bibliothèques (masquées jusqu’à l’application) dans la transaction du modèle, rangées réservées au profil enfant choisi à l’import, construction après validation de la transaction. |
| `web/src/pages/recommendations/Recommendations.tsx`, `web/src/pages/libraries/Libraries.tsx`, `web/src/pages/collections/Gallery.tsx`, `web/src/pages/viewers/ViewerProfile.tsx` | Bouton des modèles de disposition dans l’en-tête et panneau commun (`web/src/pse/LayoutTemplates.tsx`). Le contexte d’un profil règle la source et la cible par défaut. Dans `Recommendations.tsx`, les collections et les sources de rangées sont relues à l’arrivée d’un `?add=` (rangées toutes prêtes, `web/src/pse/ReadyRows.tsx`). |
| `internal/app/extensions.go` (`extensionHandlers`) | API de la page PSE `/ether/api/pse/` (`internal/app/pse_console.go`, `internal/pse/console`) |
| `internal/app/extend_builtins.go` | entrées du groupe « Remix » du menu (`internal/app/pse_descriptors.go`) |
| `internal/app/vela_install.go` (`velaManager`), `release-notes/notes.go` (`Files`) | Vela vérifie la compatibilité avec la version d’Ether intégrée et non avec le numéro de publication Remix (`internal/pse/etherversion`) |
| `internal/plugins/manifest.go` (`integratedEther`, `CheckMinEther`) | Un plugin qui demande une version minimale d’Ether est comparé à la version d’Ether intégrée et non au numéro de publication Remix |
| `web/src/App.tsx` (import, `BUILTIN_PAGES` avec onglets `/:tab?`, icône `Languages` dans l'import lucide et `NAV_ICONS`) | page Ether-Remix (`web/src/pse/PsePage.tsx`), dans le groupe « Remix » du menu (`internal/app/pse_descriptors.go`) |
| `web/src/App.tsx` (groupe `remix` de `NAV_GROUPS`, `buildNavigation`, `linkRender`, `NAV_ICONS`, filtre `filterRemixNav`), `internal/app/pse_descriptors.go` | groupe « Remix » de la barre latérale, au-dessus de Bibliothèque : entrées déclarées dans `internal/app/pse_descriptors.go`, libellés bilingues et filtre simple / expert dans `web/src/pse/navigation.tsx` et `web/src/pse/RemixNavigation.tsx` ; un test vérifie que les listes Go et TypeScript concordent |
| `web/src/App.tsx` (pied de la barre latérale) | numéro de version cliquable vers le dépôt GitHub (`web/src/pse/VersionLink.tsx`) |
| `web/src/pages/Home.tsx` (import, colonne de `ActivityPanel`) | bloc Musique de la Vue d'ensemble (`web/src/pse/MusicActivity.tsx`, `internal/pse/music/plays.go`) |
| `web/src/pages/settings/ConnectedServices.tsx` (import, groupe « Suivi du visionnage ») | carte Scrob et son panneau latéral (`web/src/pse/ScrobCard.tsx`) ; envoi des lectures : `internal/pse/scrobpush`, `internal/app/pse_scrob.go` |
| `web/src/pages/sources/Indexers.tsx` (import, blocs de proxy d’un addon Stremio) | proxy unique requêtes et lecture, réglages séparés en mode avancé (`web/src/pse/AddonProxyFields.tsx`) |
| `web/src/pages/sources/Sources.tsx` (onglet, routage de la galerie) et `web/src/pages/sources/Indexers.tsx` (prop `view`, liste filtrée, ordre fusionné) | onglet Stremio de Sources (`web/src/pse/stremioTab.ts`) ; test Ether adapté : `web/src/test/indexer-stremio.test.tsx` |
| `internal/collections/builtins.go` (`refreshInterval`), `internal/collections/spec.go` (validation de `refresh`), `web/src/lib/contract.ts` (type `Refresh`) | cadence libre « Nh » des collections, de 1 à 168 h (`internal/collections/pse_refresh.go`, `web/src/pse/refresh.ts`) |
| `web/src/pages/collections/SettingsPanels.tsx` (champ Actualiser), `web/src/pages/collections/Editor.tsx` et `web/src/pages/collections/CollectionDetail.tsx` (libellé de cadence) | choix « Toutes les N h » (`web/src/pse/RefreshField.tsx`) |
| `web/src/pages/collections/Gallery.tsx` (import, en-tête) | bouton « Importer un addon » : une collection par catalogue d'addon Stremio (`web/src/pse/AddonCatalogImport.tsx`) |
| `internal/frontends/plex/server.go` (`sectionByID`, `canSeeSection`), `internal/frontends/plex/handlers_library.go` (`handleSections`, `parseBrowse`), `internal/frontends/plex/handlers_server.go` (`handleProviders`), `internal/frontends/plex/handlers_hubs.go` (`buildSectionHubs`), `internal/frontends/plex/handlers_metadata.go` (`sectionCollections`) | bibliothèques à thème des clients Plex, sections 5101 à 5199 (`internal/frontends/plex/pse_themes.go`, `internal/pse/themes`, `internal/collections/pse_keys.go`) ; liaison sans import de `internal/pse` : `internal/frontend/pse_themes.go` ; titres prioritaires de l'indexeur : `internal/app/pse_themes.go` |
| `internal/frontends/plex/convert.go` (`metadata`, résumé), `internal/frontends/mediabrowser/browse.go` (`itemDTO`) et `jellyfin_browse.go` (`Overview`), `internal/overlays/presentation.go` (badges) | titres risqués affichés avec moins de releases que le minimum : « ⚠ 1 source » dans le résumé et badge « 1 SOURCE » (`internal/pse/releasedb/risk.go`) ; liaison sans import de `internal/pse` : `internal/frontend/pse_risk.go` |
| `internal/artwork/providers.go` (`GetPoster`, `posterVersion`), `internal/frontends/plex/discovery_features.go` (`serveDiscoveryPoster`), `internal/frontends/plex/images.go` (`serveItemImage`), `internal/artwork/service/read.go` (`readEntry`), `internal/frontends/mediabrowser/frontend.go` (`Handler`) et `images.go` (`image`) | affiches plus rapides : témoin « vient du fournisseur », renouvellement réglable (`PSE_POSTER_REFRESH_HOURS`) et redimensionnement gardé en mémoire (`internal/artwork/pse_posters.go`, alias `internal/frontend/pse_posters.go`) ; en-tête de cache et taille des affiches TMDB côté Plex (`internal/frontends/plex/pse_posters.go`) ; taille demandée et images sans attente d'empreinte côté Jellyfin/Emby (`internal/frontends/mediabrowser/pse_posters.go`) ; choix de largeur (`internal/frontend/kit/images/pse_size.go`) |
| `internal/catalog/pse_hooks.go` (`pseCatalogWhere`), `internal/catalog/pse_discovery.go`, `internal/collections/pse_keys.go` (`serve`), `internal/app/collections.go` (`WithPSEDiscovery`), `internal/frontends/plex/pse_themes.go` (`pseThemeFilter`) | exceptions de langue (VOSTFR, Toutes langues, collections d'exception, repli SeerrCatalog) limitées à leur bibliothèque ou collection : `core.Filter.PSELangFree`, `core.WithPSELangFree` |
| `internal/frontends/plex/handlers_library.go` (`metaType`, `applySortParam`), `internal/frontends/mediabrowser/browse.go` (`items`), `internal/frontends/mediabrowser/preferences.go` (`writeDisplayPreferences`) | tri par défaut par date de sortie (`PSE_LIBRARY_SORT`) ; `internal/frontends/plex/pse_sort_test.go` fixe `title` pour les tests d'Ether |
| `internal/catalog/get.go` (`Get`, `Grandchildren`), `internal/catalog/year_correct.go` (`kickMovieYears`), `internal/catalog/browse.go` (`Browse`, appels de `kickMovieYears`), `internal/catalog/mirror_titles.go` (`titles` : réalisateurs seuls), `internal/collections/collections.go` (`build` : construction toujours complète, `internal/collections/pse_listonly.go`), `internal/frontends/plex/handlers_library.go` (`sectionList`), `internal/frontends/plex/handlers_metadata.go` (`handleCollectionItems`), `internal/frontends/plex/home_cache.go` (`serveHome`, `homeBuildRequest`, `warmKey`), `internal/frontends/plex/handlers_hubs.go` (`warmBrowseLink`, `buildSectionHubs` : « Ajouts récents » sans comptage du catalogue), `internal/frontends/plex/convert.go` (`renderTitles`, `metadata`), `internal/frontends/mediabrowser/browse.go` (`items`) et `internal/frontends/mediabrowser/library_activity.go` (`libraryActivity`), `internal/frontends/stremio/catalog.go` (`catalog`), `internal/frontends/plex/enrich_test.go` (deux tests d'Ether) | listes légères (`PSE_LIGHT_LISTS`) : une bibliothèque, une rangée, une collection ou un catalogue ne lit que la base, sans fiche TMDB, écriture, préchauffage ni appel debrid ; marqueur `internal/pse/listonly`, alias `internal/frontend/pse_listonly.go`, lecture seule du catalogue `internal/catalog/pse_listonly.go`, Plex `internal/frontends/plex/pse_listonly.go`, Jellyfin/Emby `internal/frontends/mediabrowser/pse_listonly.go` ; `internal/frontends/plex/enrich_test.go` règle `off` pour les deux tests du comportement d'Ether |
| `internal/frontends/plex/handlers_hubs.go` (`handleHubItems`, `findHub`) | rangées de l'Accueil Plex : un seul calcul partagé par spectateur entre les appels `/hubs/items`, listes légères et base seule (`internal/frontends/plex/pse_home_rows.go`) ; à retirer quand Ether partagera ce calcul |
| `internal/admin/admin.go` (`Deps`), `internal/admin/viewers_api.go` (route), `internal/app/admin.go` (`Deps`) | marquer des titres comme vus pour un spectateur, propriétaire seulement (`internal/admin/pse_mark_watched.go`, `internal/app/pse_mark_watched.go`) |
| `internal/app/pse_seerrcatalog.go` (`Changed`), `internal/app/pse_themes.go` (`runPSELangExempt`) | collections SeerrCatalog et SeerrCatalog · VOSTFR (`internal/pse/themes/seerr.go`) |
| `internal/debrid/service.go` (`relink`) | fichiers vérifiés (Alkodiques) : la taille exacte renvoyée par AllDebrid au déverrouillage remplace la taille arrondie du catalogue si l'écart reste dans l'arrondi (`internal/debrid/pse_verified_size.go`) |
| `internal/debrid/direct.go` (`DirectPayload`, après le contrôle « lecture seulement »), `internal/core/local_download.go` (`LocalDownloadMessage`), `internal/app/build_sources.go` (`Backend` du gestionnaire d'indexeurs), `internal/app/stremio_addons.go` (`addonIndexers`) | source XDCC via XDCC Grabscher : préparation de la release avant la sonde (`internal/debrid/pse_xdcc.go`), messages au spectateur et contrôle de disponibilité (`internal/core/pse_ondemand.go`), indexeur virtuel et API de la console (`internal/app/pse_xdcc.go`, `internal/pse/xdcc`) |
| `internal/app/build_sources.go`, `internal/app/stremio_addons.go`, `internal/debrid/pse_xdcc.go`, `internal/pse/releasedb/{freshness,indexer}.go`, `internal/catalog/pse_tier_sources.go` | Source FTP / SFTP : indexeur virtuel, registre de préparation avant sonde partagé avec XDCC, disponibilité après copie et conservation des tables du fork. Configuration et API : `internal/app/pse_ftp.go`, `internal/pse/ftp`, `internal/pse/console/fields_ftp.go`. |
| `internal/app/build_sources.go` (`Backend` du gestionnaire d'indexeurs), `internal/app/stremio_addons.go` (`addonIndexers`), `internal/newznab/store.go` (`cachePut`, `internal/newznab/pse_nocache.go` : pas de cache de recherche pour cette ligne, ses liens AllDebrid ne sont jamais écrits dans `newznab_cache`) | source Alkodiques par l'API de StreamFusion : indexeur virtuel `remix-alko` lu dans un miroir local sans appel réseau, publication des fichiers vérifiés dans `pse_releases` pour les titres du catalogue, tous les épisodes. Configuration, état et API : `internal/app/pse_alko.go`, `internal/pse/alko`, `internal/pse/console/fields_alko.go`, `internal/pse/releasedb/alko_publish.go` ; le chemin PostgreSQL des Alkodiques est ignoré quand elle est active (`internal/pse/releasedb/sfr.go`, `internal/app/pse_sfr_source.go`). Guide : [ALKODIQUES.fr.md](ALKODIQUES.fr.md). |
| `.coderabbit.yaml` (racine, seul emplacement lu par CodeRabbit) | coupe le commentaire « revue non lancée » posté sur chaque PR |
| `internal/frontends/plex/playback.go` (`writePartErr`, `writeStartErr`) | limite d'indexeur ou quota debrid : la part, `start.m3u8` et `start.mpd` répondent 404 sans corps ni `Retry-After`, au lieu de 502, pour que Plezy affiche « fichier indisponible » (`internal/frontends/plex/pse_playback_status.go`) |
| `internal/frontends/plex/playback.go` (`awaitSource`) | la décision et le départ de lecture Plex sont une lecture explicite, sinon la protection AllDebrid refuse le déblocage et Plex affiche « Not available yet. » (`internal/frontends/plex/pse_decision_play_test.go`) |
| `internal/debrid/events.go` (`emitAcquisitionFailures`) | un déblocage réservé à la lecture n’est pas compté comme une panne du compte debrid (`internal/debrid/pse_foreground_events_test.go`) |
| `internal/plexwatch/pms.go`, `internal/plexwatch/pms_sync.go`, `internal/plexwatch/pms_held.go`, `internal/plexwatch/pms_test.go`, `internal/app/plexwatch.go`, `internal/admin/plexservers_api.go`, `web/src/pages/settings/PlexServers.tsx`, `web/src/lib/plex-servers.ts` | jetons des personnes d’un serveur Plex lié obtenus de plex.tv (partages ou « Se connecter avec Plex », `internal/plexwatch/pse_plex_tokens.go`, `web/src/pse/PlexPersonAccess.tsx`) et adresse d’Ether refusée par le serveur (`internal/plexwatch/pse_blocked.go`) |
| `internal/admin/plexservers_api.go`, `internal/plexwatch/pms.go`, `web/src/pages/settings/PlexServers.tsx` | « Se connecter avec Plex » pour ajouter ou renouveler un serveur lié (`internal/plexwatch/pse_server_login.go`, `web/src/pse/PlexServerLogin.tsx`) |
| `internal/plexwatch/pms.go` (`MapAccount`), `internal/plexwatch/pms_sync.go` (`runPair`), `internal/plexwatch/pms_test.go`, `internal/plexwatch/pms_library_test.go` (tests d’Ether : le faux serveur reproduit la visibilité de l’historique par jeton) | le jeton Plex saisi pour une personne doit être celui de son compte ; sinon il est refusé, et sur une association existante l’envoi et les imports complets sont coupés (`internal/plexwatch/pse_account_token.go`) |
| `internal/newznab/rate_limit.go` (`rateLimitState`, `recordRateLimit`), `internal/newznab/client.go` (`Search`, `SearchRescue`, `get`, recherche d'addon, `TestWithOptions`), `internal/newznab/search_stream.go`, `internal/newznab/store.go` (`reserve`), `internal/newznab/manager.go` (`Search`), `internal/core/local_download.go` (`LocalDownloadMessage`), `internal/frontends/vela/frontend.go` (`fail`) | pause d'un indexeur imposée par le service distinguée du budget journalier (`core.IndexerThrottledError`, `core.IndexerDailyLimitError`), pause qui s'allonge de 15 min à 24 h sans Retry-After, messages en français : `internal/newznab/pse_throttle.go`, `internal/core/pse_indexer_throttle.go`, `internal/frontends/vela/pse_throttle.go` ; alias sans import de `core` : `internal/frontend/pse_indexer_throttle.go`. Le palier est en mémoire : après un redémarrage la pause en cours est conservée (table `newznab_rate_limit`) mais le palier repart de 15 min. Le commentaire d'Ether `rate_limit.go` (« pause modeste ») ne correspond plus au comportement ; il n'est pas modifié. |
| `internal/experience/continue.go` (champ `PSE`, `InProgress` et son tri, `appendNext`, `inProgressBatchMode`), `internal/state/continue_series.go` (plafond de lecture), `internal/app/frontend_experience.go` (`NewContinue`), `internal/app/frontend_experience_rows.go` (`experienceContinueKind`) | « Continuer à regarder » : plafond de séries examinées (200 par défaut, jusqu’à 1000), période du dernier visionnage, nouveaux épisodes et nouvelles saisons (sortis après le dernier visionnage) placés en tête puis classés à leur date de sortie, quantités films et séries (`internal/experience/pse_continue.go`, `internal/app/pse_continue.go`, `internal/pse/continuewatch` ; tables `pse_continue_next*` classées dans `internal/catalog/pse_tier_sources.go`). Réglages `PSE_CONTINUE_*` dans Lecture → Continuer à regarder de la console. `Continue.PSE` à nil = comportement d’Ether ; sur Plex (`ShowOnDeck`), au plus 100 séries examinées car `Prepare` charge tous leurs épisodes. Lecture depuis la table Remix `pse_continue_next` (`internal/pse/continuewatch/next.go`, `internal/experience/pse_continue_next.go`) : un point d’accroche dans `appendNext` (`pseAppendFromTable`) ; tâche de mise à jour démarrée par `startPSEContinue` (`internal/app/pse_continue.go`, appelée depuis `internal/app/pse_music.go`). Table non remplie pour un spectateur : repli sur le calcul d’Ether. |
| `internal/experience/library_activity.go` (`latestAdded`, `Resume`) | ajouts récents et reprise des bibliothèques à thème autorisées dans Jellyfin (`internal/experience/pse_jellyfin_activity.go`) |
| `internal/experience/service.go` (`Views`, `LibraryItems`) | vues et navigation des bibliothèques et collections Remix dans Jellyfin (`internal/experience/pse_jellyfin_themes.go`) |
| `internal/experience/service.go` (`Facets`, `ResolveFacet`), `internal/experience/library_facets.go` (`FacetPage`, `FilterFacets`) | facettes de genre et de studio calculées sur les titres autorisés dans la vue Remix Jellyfin |
| `internal/experience/service.go` (`Search`), `internal/experience/served_types.go` (`servedItemKinds`) | recherche des titres et des épisodes dans les bibliothèques Remix autorisées dans Jellyfin, et recherche d'un profil limité aux thèmes dans l'union de ses thèmes (`internal/experience/pse_jellyfin_search.go`) |
| `internal/experience/continue.go` (`inProgressBatchMode`, filtre des sections), `internal/experience/library_activity.go` (`NextUp`) | « À suivre » Jellyfin : accepte les titres accordés par un thème Remix, contrôle parental conservé ; Plex et Emby inchangés (`internal/experience/pse_jellyfin_nextup.go`) |
| `internal/app/frontend_experience.go` (`newSurfaceExperience`), `internal/experience/service.go` (`ServiceDeps`) | applique les critères du catalogue aux membres des bibliothèques Remix Jellyfin, avec les exceptions de langue du thème |
| `internal/frontends/plex/handlers_hubs.go` (`searchTypes`) | recherche Plex : sections des bibliothèques Remix accordées au spectateur, sans doublon de type (`internal/frontends/plex/pse_themes.go`) |
| `internal/experience/row_entry_policy.go` (`Row`), `internal/experience/row_interaction_policy.go` (`allowedImpression`), `internal/experience/runtime_row_views.go` (revalidation d'une rangée) | rangées de collection servies à un profil limité aux bibliothèques à règles, réduites à ses titres ; la collection elle-même reste fermée (`internal/frontend/pse_collection_rows.go`, test `internal/app/pse_library_rows_test.go`) |
| `internal/frontend/host_sessions_experience.go` (`Visibility.ThemeGrant`, `TitleAllowed`), `internal/experience/policy.go` (`BindVisibility`), `internal/frontends/plex/safety.go` (`visibility`), `internal/experience/plugin_libraries.go` (`sectionOrFilterAllowed`) | un titre refusé par les sections de base s'ouvre s'il appartient à une bibliothèque Remix explicitement accordée (`frontend.PSEThemeGrant`, `internal/frontend/pse_themes.go`) |
| `internal/admin/handlers.go` (`handleUpdateUser`) | normalisation des bibliothèques accordées d'un spectateur, marqueur 5100 et numéros Remix (`frontend.NormalizeAllowedLibraries`, `internal/frontend/pse_themes.go`) |
| `internal/app/frontend_runtime.go` (clé de cache WebDAV), `internal/identity/image_page_grant.go` (`pageImages`) | caches WebDAV et images de page invalidés quand les bibliothèques Remix changent (`frontend.PSEThemesGeneration`) |
| `internal/collections/collections.go` (`Service.builtHook`, `build`) | fonction appelée après chaque reconstruction réussie d'une collection, pour invalider les caches dérivés de ses membres (`internal/collections/pse_built_hook.go`) |
| `internal/resolver/variants.go` (`autoLabel`, `alternativeLabel`) | montage (Director's Cut, Extended…) affiché dans le libellé des versions Auto et alternatives (`internal/resolver/pse_edition_label_test.go`) |
| `internal/frontends/mediabrowser/release_versions.go` (`mediaSourceName`) | montage dans le nom de version Jellyfin/Emby (Plezy, Jellyfin) |
| `internal/frontends/mediabrowser/browse.go` (fiche d'un titre) | lance la recherche de releases quand la fiche Jellyfin a des versions provisoires, puis la reconstruit (`internal/frontends/mediabrowser/pse_detail_refill.go`) |
| `internal/frontends/mediabrowser/library_activity.go` (`libraryActivity` : taille demandée et filtre des derniers ajouts) | règles d'exclusion des derniers ajouts Jellyfin de Films et Séries (`PSE_JELLYFIN_LATEST_FILTERS`, `internal/pse/latestfilter`, `internal/frontends/mediabrowser/pse_latest_filter.go`, alias `internal/frontend/pse_latest_filter.go`) |
| `internal/app/session_broker.go` (`librarySessionTitle`) | lecture d'un titre d'une bibliothèque Remix accordée à un profil limité aux bibliothèques Remix (`frontend.PSEThemeGrant`, test `internal/app/pse_session_theme_grant_test.go`) |
| `internal/resolver/resolver.go` (`rejectIdentityMetadata`), `internal/releaseparse/association.go` (`AssociationReason`), `internal/newznab/client.go` (clé de cache `pse-title-number-v1`), `internal/playback/release_identity.go` (`releaseMatchesTitle`, `internal/playback/pse_title_number.go`) | nombre final du titre lu comme une année (« Blade.Runner.2099 ») : rendu au titre quand il redonne le titre cherché, ignoré comme année de série ; les recherches en cache sont refaites une fois (`internal/releaseparse/pse_title_number.go`, `internal/resolver/pse_title_number.go`, tests `pse_title_number_test.go`) |
| `internal/core/release.go`, `internal/releaseparse/association.go` (`AssociationReason`), `internal/debrid/payload.go`, `internal/debrid/verified_file.go` (`acquireFile`), `internal/playback/release_identity.go` (`releaseMatchesTitle`, `payloadMatchesTitle`) | fichier Alkodiques lié à la saison et à l'épisode fournis par StreamFusion quand `verified_by` l'établit sans le nom (`TrustedAlkoNumbering`) |
| `internal/releaseparse/parse.go` (`languages`), `internal/pse/releasedb/languages.go`, `internal/resolver/resolver.go`, `internal/resolver/variants.go`, `internal/stremio/backend.go` | `pse_spoken.go` retire des langues audio celle que le nom de la release ne donne qu’aux sous-titres (VOSTFR, SUBFRENCH), même si l’addon l’annonce. VF, VFI, VOF et VOQ sont lus comme du français ; VFC et VFB restent dehors. |
| `internal/langtag/title.go` (`TrackRole`) | `pse_track_role.go` reconnaît "AD" en majuscules et en mot entier, "audiodescription", "malvoyant" et "commentaires". Les négations comme "sans AD" ne changent pas le rôle. Les indicateurs explicites du fichier restent prioritaires. |
| `internal/releaseparse/episode_title.go` (`episodeTitleMatches`) | tag FiNAL après `SxxExx` (« S03E08.FiNAL.MULTi ») retiré du titre d'épisode lu, sauf si le titre attendu contient « final » ; corrige aussi la lecture et le choix du fichier d'un pack (`internal/releaseparse/pse_episode_tags.go`, test `pse_episode_tags_test.go`) |
| `internal/resolver/version_slots.go` (`versionSlotsWithResults`) | emplacement de version configuré resté vide une fois la recherche terminée : renommé « Pas d'autre version (n) », « Pas d'autre version de même qualité (n) » ou « <niveau> — indisponible » selon la langue du catalogue ; emplacements, identifiants et ordre inchangés, le choisir lance toujours Auto (`internal/resolver/pse_empty_slots.go`, test `pse_empty_slots_test.go`) |
| `internal/frontends/plex/plezy_first_play.go` (`plezyFirstPlay`) | relecture de fiche Plezy d'un titre dont le préchauffage n'a trouvé aucune release : navigation, pas de Play ni de résolution au premier plan (#218) ; réutilise le verdict « aucune release » de 5 minutes (`internal/frontends/plex/pse_plezy_no_release.go`, `internal/frontend/pse_warm_decision.go` `NoReleaseMemo`, `internal/playback/pse_warm_decision.go` `PSENoReleaseRecent`) |
| `web/src/pages/viewers/ViewerAccess.tsx` (`ViewerLibraries`) | cases des bibliothèques Remix dans l'accès d'un spectateur restreint, marqueur 5100, enregistrement bloqué si leur lecture échoue (`web/src/pse/ViewerRemixLibraries.tsx`) |
| `internal/frontends/stremio/stream.go` (`stream`) | liste de flux vide quand le résolveur dit qu'aucune release n'existe, au lieu d'une URL de lecture qui échoue et laisse le lecteur en tampon (`internal/frontends/stremio/pse_stream_availability.go`, alias `internal/frontend/pse_warm_decision.go`, `internal/core/pse_warm_decision.go`, `internal/sessions/pse_lazy_decision.go`) |
| `internal/sessions/broker.go` (`BrokerDeps.CreditsMarkers`, `Report`), `internal/app/session_broker.go` | L’arrêt Silo avec position pendant le générique final valide l’épisode. La détection utilise les repères locaux marqués `Final`, avec une seconde d’attente au maximum. Seule la position destinée à l’historique change (`internal/sessions/pse_end_credits.go`, `internal/app/pse_end_credits.go`). |
| `internal/subtitles/aligner.go` (`CuesForInfo`), `subtitles.go`, `addon_stream.go` | La détection des scènes du générique réutilise les sous-titres déjà disponibles sans démarrer de téléchargement ni attendre une correction. Le lecteur garde son accès à la demande. |
| `internal/app/availability.go` (`strictReferenceAdmission`) | pack de saison 1 de la base StreamFusion admis pour une demande d'épisode, jugé comme à l'import contre la série (`internal/pse/releasedb/pse_pack_admission.go`) ; le résolveur choisit ensuite le fichier par son numéro |
| `internal/playback/preresolve.go` (échauffement) et `internal/playback/playback.go` (`Manager`) | mémorise 5 minutes le verdict « aucune release » d'un échauffement pour la liste de flux Stremio (`internal/playback/pse_warm_decision.go`) |
| `internal/resolver/quick_sources.go` (`resolveQuick`) | la recherche de la liste de flux Stremio ne met jamais un torrent non caché en file de téléchargement (`core.WithoutDownloadQueue`, `internal/core/pse_warm_decision.go`) |
| `internal/resolver/quick_sources.go` (`quickReleaseAllowed`) | l’étage `torrent` de l’ordre rapide écarte les releases StreamFusion (magnet sans tracker, torrents privés non signalés) ; l’étage `debrid` les accepte |
| `.github/workflows/pr-image-build.yml` (`paths-ignore`) | pas d'image d'aperçu pour une PR qui ne touche que la documentation (`*.md`, `docs/`, `LICENSE`) ou la configuration GitHub (`.github/`) ; `pr-image-publish.yml` ne tourne qu'après un build réussi, il est donc ignoré aussi |
| `internal/frontends/stremio/frontend.go` (`registerRoutes`, `manifest`), `internal/frontends/stremio/catalog.go` (`catalog`), `internal/admin/connect_apps.go` (`connectApps`), `web/src/pages/me/ConnectApps.tsx` (import, état, lien), `internal/frontend/depguard_test.go` (`TestCheapSurfaceSize` ignore les fichiers `pse_*`) | Stremio : lien « fichiers seuls » et catalogues des bibliothèques Remix (`internal/frontends/stremio/pse_files_only.go`, `pse_themes.go`, `internal/experience/pse_stremio_themes.go`, `internal/admin/pse_connect_apps.go`, `web/src/pse/StremioLinkChoice.tsx`) |
| `internal/frontends/stremio/frontend.go` (`manifest` : `pseFullResources`), `internal/frontends/stremio/catalog.go` (`catalog` : `pseExtraSegment`, pagination et recherche des liens `/catalogues/` et `/o/<options>/`), `web/src/pages/me/ConnectApps.tsx` (prop `extraRows`) et `web/src/pages/viewers/ViewerProfile.tsx` (ligne `NuvioAppRow` dans « Connecter des applications », panneau latéral `web/src/pse/NuvioAppRow.tsx`), `internal/app/frontend_runtime.go` (`pseKeepStremio`) | liaison Nuvio par spectateur (`internal/pse/nuvio`, table `pse_nuvio_links`, API `/ether/api/pse/viewers/{id}/nuvio`, réglages `PSE_NUVIO_INTERVAL` et `PSE_NUVIO_ANON_KEY`, branchement `internal/app/pse_nuvio.go`, carte `web/src/pse/ViewerNuvio.tsx`) ; ressources Stremio `player` et `library` de l'addon (`internal/frontends/stremio/pse_nuvio_player.go`, alias `internal/frontend/pse_nuvio.go` pour l'anti-écho et l'écriture directe). Deux addons indépendants, fichiers et catalogues : `internal/pse/nuvio/addons.go`, lien « catalogues seuls » `/catalogues/` (`internal/frontends/stremio/pse_catalogs_only.go`), panneau `web/src/pse/NuvioAddons.tsx`. Collections Nuvio par thème (cartes Studios, Services, Genres et dossiers de collections), avec masquage des rangées rangées : `internal/pse/nuvio/collections.go`, `internal/app/pse_nuvio_collections.go`, `internal/frontends/stremio/pse_nuvio_collections.go` (mêmes règles que les catalogues de collections du manifeste) et images signées de l'application Stremio (`pseKeepStremio`). Principe : l'historique d'un compte est conservé entièrement ; le contrôle parental ne s'applique qu'à la lecture, donc les écritures Nuvio ne testent pas la visibilité du titre |
| `internal/frontends/stremio/stream.go` (`stream`, après le hook « aucune source »), `internal/frontends/stremio/pse_files_only.go` (`registerPSEFilesOnlyRoutes`), `internal/admin/pse_connect_apps.go`, `web/src/pages/me/ConnectApps.tsx` (état `linkOptions`), `internal/app/session_broker.go` (`Variants`) | Stremio : liste de versions, affichage et nombre réglés par le lien `…/o/<direct\|compact\|detaille>-<2160.n-1080.n-720.n>/…` : Auto puis les releases classées du résolveur par quota de qualité (`internal/frontends/stremio/pse_link_options.go`, `pse_stream_versions.go`, `pse_stream_facts.go`, `internal/frontend/pse_ranked_releases.go`, `internal/resolver/pse_ranked_releases.go`, `internal/app/pse_ranked_releases.go`, `web/src/pse/StremioLinkChoice.tsx`) ; `internal/app/session_broker.go` (`Variants`) ajoute ces releases aux offres de version Stremio |
| `internal/catalog/browse.go` (`browseWhereTier`, `CountBrowsable`, `LibraryPosters`, `rankKeysQuery`), `internal/catalog/console_cursor.go`, `internal/catalog/recent_air.go` | « uniquement les Alkodiques » : visibilité des titres Alkodiques sous les seuils quand le type est filtré (`internal/pse/alkoonly`, `internal/catalog/pse_hooks.go`) |
| `internal/catalog/lists.go` (`searchWithOpts`), `internal/catalog/people_search.go` (`PeopleTitles`), `internal/experience/service.go`, `internal/experience/search.go`, `internal/experience/unified_search.go` | recherche des spectateurs limitée aux titres Alkodiques (`internal/catalog/pse_search.go`, marqueur `core.WithPSEUserSearch` de `internal/core/pse_themed.go`) |
| `internal/collections/title_refs.go` (migrations 13 et 14), `internal/collections/visibility_migration.go` (migration 20) | migrations des collections tolérantes aux bases d'Ether officiel et d'anciens Remix, file de reconstruction créée par `collections_remix/2` (`internal/collections/pse_remix_migration.go`) |
| `internal/collections/collections.go` (`membersBeforeRotation`) | filtre français et lisible appliqué avant la limite et la rotation d'une collection (`discoveryBeforeCut`, `pseDiscoverKeys` dans `internal/collections/pse_keys.go`) |
| `internal/collections/rows.go` (`layoutRowKeys`), `internal/collections/beginnings.go` (`membersOf`) | filtre français, Alkodiques et lisible des rangées qui ne lisent que le début d'une collection (`pseRowKeys`, `pseMemberPrefix` dans `internal/collections/pse_keys.go`) |
| `internal/personalize/published.go` (`ownerOutputKind`) | les rangées publiées avant le filtre ci-dessus, qui pouvaient contenir des titres masqués, ne sont plus relues après la mise à jour |
| `internal/collections/store.go` (migration 9, `saveBuildWithRefs`) | provenance des membres (`origins_json`) : dossiers locaux privés filtrés au service (`internal/collections/pse_member_access.go`) |
| `internal/collections/card_headers.go` (`CollectionCardHeaders`, `collectionCardPage`) | cartes et pages de carte fermées si un dossier local de la collection est refusé au spectateur (`localRootsAllowed` dans `internal/collections/pse_member_access.go`) |
| `internal/frontends/plex/handlers_metadata.go` (liste des collections d'une section) | la liste paginée des collections d'une bibliothèque à thème reste réduite à ses rangées (`pseTheme`) |
| `internal/catalog/collection_counts.go` (`CollectionMemberCounts`), `internal/frontends/plex/home_cache.go` (`homeStamps`), `internal/frontends/plex/shelf_cut.go` (`readShelfScope`) | membres issus d'un dossier local refusé écartés des comptes (`pseLocalOriginsPredicate`, `internal/catalog/pse_member_origins.go`) ; accueil et sélections Plex invalidés par `mediaaccess.Revision()` |
| `internal/frontends/plex/model/types.go` (`PopularLeaves`), `internal/frontends/plex/routes.go` (routes `/library/metadata/{artiste}/popular`, `/library/metadata/{k}/related` et `/similar`), `internal/app/pse_music.go` | artistes proches, titres populaires et fiche artiste enrichie dans Plex : la clé `key` de `PopularLeaves` est exigée par Plex Web ; les routes `related`, `similar`, `popular` et l’image de fond `/library/metadata/{k}/art/wiki` (Wikimedia seulement) sont servies par `internal/pse/music`, qui interroge Deezer, Wikipédia, Wikidata et MusicBrainz pour les seuls artistes Deezer |
| `internal/collections/plugin_list_rows.go` (`readPluginList`) | une évaluation en échec ne renvoie pas de résultat : les clés ne sont lues que si le résultat existe, sinon les anciens titres sont conservés (#341) |
| `internal/core/debrid.go` (`RequireEpisodeMatch`), `internal/debrid/provider.go`, `internal/resolver/resolver.go` | packs de saison 1 de StreamFusion Reborn : seul le numéro du fichier établit l’épisode, jamais une vidéo unique sans numéro (`internal/debrid/pse_sfr.go`) |
| `web/src/test/usability.test.tsx` | test d’Ether : la page Sources lit la configuration une fois de plus (points d’état des onglets), le test attend trois lectures au lieu de deux avant de mesurer l’ouverture du tiroir Debrid |
| `web/src/test/debrid.test.tsx`, `web/src/test/indexer-timeout.test.tsx`, `web/src/test/source-declarations.test.tsx` | tests d’Ether : la page Sources ouvre ses blocs d’office, l’onglet s’appelle « Indexeurs » et l’ajout d’un indexeur passe par « Ajouter une source » (menu « Ajouter un indexeur » supprimé) |
| `internal/frontend/kit/clientnet/forwarding.go` (`forwardedClient`) | X-Real-IP ignoré quand il désigne un proxy de confiance et que CF-Connecting-IP confirme le client public (`pse_realip.go`) ; à réexaminer à la synchronisation d’Ether 0.4.3, qui traite ce cas autrement (`f40df9d0af`) |

Les réglages PSE passent tous par `internal/pse/pseenv` : la valeur enregistrée dans la console (table `pse_settings`) l'emporte sur la variable d'environnement. Un nouvel ajout lit ses réglages avec `pseenv.Get` et les déclare dans `internal/pse/console/fields.go`.

## Synchronisation automatique

Chaque jour à 05:17 UTC, le workflow compare Ether à la révision publique enregistrée dans `.github/pse/upstream-base`. Il fusionne à trois voies le fork et Ether depuis cette révision, sans importer l'ancien historique privé ni ajouter les commits Ether comme parents. La fusion passe par des commits temporaires qui partagent cette révision : Git suit ainsi les fichiers et dossiers déplacés par Ether. Un fichier Remix ajouté dans un dossier qu'Ether déplace suit ce dossier, et une modification Remix d'un fichier déplacé est reportée au nouvel emplacement.

Les trois README, `.github/`, `docs/pse/`, `internal/pse/` et `web/src/pse/` restent propres à Ether-Remix. Les changements des workflows Ether nécessitent une revue manuelle. L'interface embarquée est reconstruite depuis les sources fusionnées.

La synchronisation importe les notes de publication d’Ether avec son code. L’installateur Vela prend la dernière version stable de ces notes pour vérifier la compatibilité du client web. Le numéro de publication Remix suit sa propre série Docker.

En cas de conflit, une issue est ouverte et main reste inchangée. Elle liste les fichiers en conflit, le type de chaque conflit (contenu, fichier supprimé par Ether mais modifié par Remix, etc.) et le lien vers l'exécution. Sinon, une branche temporaire est publiée et les contrôles Go et web s'exécutent sur son commit exact. Une issue fournit le lien permettant de créer une PR vers main. La création et l'approbation de PR par les Actions restent désactivées, par choix du propriétaire. Une fois la PR créée manuellement, GitHub attend les contrôles obligatoires, dont Secrets, avant son intégration, sans push direct ni contournement. Les images amd64 et arm64 sont ensuite reconstruites.

Le `GITHUB_TOKEN` suffit pour préparer et vérifier la branche : aucun jeton personnel ni secret de synchronisation n'est requis, car les workflows upstream sont exclus du delta. La création de la PR et sa fusion restent manuelles pour la synchronisation upstream.

## Résolution manuelle d'un conflit

Un conflit empêche volontairement la fusion ; relancer la même révision ne le résout pas. Intégrer le delta complet, conserver les ajouts du fork, puis avancer `upstream-base` uniquement avec la résolution validée. Les compilations et tests restent nécessaires même si Git ne signale plus de conflit : une interface déplacée peut demander d’adapter les raccordements Remix.

Depuis un clone propre :

```bash
git fetch origin
git fetch https://github.com/braedonsaunders/ether.git main
upstream_sha=$(git rev-parse FETCH_HEAD)
git switch -c sync/manuel origin/main
python3 .github/pse/apply-upstream.py "$upstream_sha"
# En cas de conflit (code 2), les fichiers contiennent les marqueurs <<<<<<< ||||||| >>>>>>>.
# Les résoudre en préservant les ajouts Ether-Remix ; git diff --name-only --diff-filter=U les liste.
git add -A
printf '%s\n' "$upstream_sha" > .github/pse/upstream-base
git add .github/pse/upstream-base
cd web && pnpm install --frozen-lockfile && pnpm build && cd ..
git add -A internal/admin/dist
git commit -m "Synchroniser Ether et reconstruire l’interface"
git push origin sync/manuel
# Ouvrir une PR et attendre les contrôles avant fusion.
```

La CI du fork vérifie que `internal/admin/dist` correspond exactement à la compilation Linux. En cas d'écart, elle conserve pendant sept jours l'artefact `embedded-web-dist`, produit par le même commit, pour comparer les fichiers ou récupérer le bundle attendu. Vérifier le SHA de la PR avant de remplacer le dist ; le contrôle reste obligatoire après cette correction.

### Migrations de la synchronisation Ether 0.4.2

Lors des prochaines synchronisations, vérifier les numéros dans le registre, les contrôles de version et les tâches de rattrapage. Les bases Remix existantes ont déjà exécuté certaines versions pour d'autres opérations.

| Composant | Ether 0.4.2 | Remix |
| --- | --- | --- |
| `debrid` | 8 à 13 | 11 à 16, après les migrations Libnup |
| `plexwatch_pms` | 11 | 12 |
| `plugins` | 16 à 19 | 18 à 21, puis 22 pour actualiser les autorisations existantes |
| Index `collections_calendar_shared_members` | `collections` 18 | `collections_remix` 3 |

Le contrôle `TestIndexManifests` compare les index du moteur actif à son manifeste. Le lancer une fois sur SQLite, puis séparément avec `ETHER_TEST_POSTGRES` sur une base PostgreSQL de test. Vérifier également la reconstruction d'un index manquant et la mise à niveau d'une base existante.

## Workflows d'Ether désactivés

`ci.yml`, `api-drift.yml`, `plex-parity.yml`, `reference-drift.yml`, `refresh-update-feed.yml` et `release.yml` restent présents (pour éviter les conflits) mais sont désactivés dans les réglages Actions du dépôt : ils publient les releases d'Ether ou consomment beaucoup de minutes (matrice Windows/macOS) sur un dépôt privé.

## Fichiers Markdown

Le `.gitignore` d'Ether ignore les fichiers `*.md` non listés. Ajouter une nouvelle documentation PSE avec `git add -f`.

## Navigation Remix et synchronisation

La navigation et les catégories résident dans `web/src/pse/navigation.tsx`, `RemixSources.tsx` et `PsePage.tsx`. Les composants natifs Sources sont importés avec leurs API/configurations existantes. L’import de catalogues se fait depuis Contenus et bibliothèques. Le bouton des modèles de disposition est aussi accessible depuis la page Collections. Les anciennes routes Sources servent de redirections.

Le script de synchronisation fusionne les conflits de traductions JSON par clé uniquement lorsque les modifications sont indépendantes. Deux traductions différentes du même message restent un conflit bloquant ; le point de référence n’avance pas. L’interface et les catalogues sont régénérés avant les contrôles. Les consignes `AGENTS.md`, les fichiers Remix et les workflows restent protégés. Le retard historique de 775 commits a été intégré depuis `6d9bb9f17adb661540fdf292fee42ac0bb8ac353`.

L’adaptateur `internal/catalog/pse_tier_sources.go` classe les tables du fork pour la migration de catalogue d’Ether : les exceptions de langue restent protégées, les caches d’indexation ne retiennent pas tout le catalogue. Cet adaptateur est protégé du delta automatique.

### Blocs repliables des sources

Les onglets Stremio, Indexeurs et Indexation activent le contexte `CollapsibleSections` pour leurs blocs de réglages et listes. Chaque titre est un `summary` natif, utilisable à la souris et au clavier. Le contenu reste monté pour conserver les saisies. Les nouveaux blocs sont ouverts par défaut ; StreamFusion et Priorité de recherche conservent leur ouverture manuelle. Les autres onglets gardent leur présentation habituelle.

## Recherche déléguée SeerrCatalog

La console regroupe les deux fonctions sous **Sources → Stremio → SeerrCatalog** : **Disponibilités vers Remix** pour importer les contrôles, **Recherche via Remix** pour autoriser les recherches. Les clés et activations restent indépendantes. Le premier test se lance dans Remix ; le second depuis **SeerrCatalog → Paramètres → Intégration Ether Remix → Recherche via Remix**. Les identifiants de configuration existants sont conservés.

L’import des disponibilités accepte une fiche déjà enregistrée même si elle est masquée par le catalogue (titre à venir ou adulte). Cela évite qu’un seul titre bloque tout le lot, sans modifier les filtres de visibilité ni les règles de lecture. Une fiche réellement absente ou une erreur de stockage continue de préserver le dernier lot valide.

`GET /api/integrations/seerrcatalog/v1/search` teste la disponibilité du connecteur ; `POST` reçoit `{media: {type, tmdbId, imdbId, title, year}, season, episode}` et renvoie `{schema: "seerrcatalog.search.v1", streams, conclusive, ignored}`. Les deux utilisent `Authorization: Bearer <clé dédiée aux recherches>` et exigent `PSE_SEERRCATALOG_SEARCH=on` avec `PSE_SEERRCATALOG_SEARCH_TOKEN` (32 caractères minimum). Ils sont indépendants de `PSE_SEERRCATALOG`, de son URL et de sa clé de partage. Après mise à jour des deux applications, renseigner la nouvelle clé : aucun repli vers l’ancienne clé de partage n’est autorisé. Deux recherches simultanées au maximum ; délai de 75 secondes et budgets d’indexation existants. La réponse ne transforme ni lien NZB ni lien de téléchargement torrent en vidéo. Le champ `ignored` compte les releases sans descripteur réutilisable.

La recherche appelle les indexeurs configurés, avec vérification du titre/année ou de ses identifiants, et de l’épisode pour les séries. Les résultats SeerrCatalog retenus sont explicitement exclus de cette requête afin d’éviter une boucle de validation. Le client conserve ses critères de langue et décide de la disponibilité. Aucune collection ni exception globale de langue n’est créée. Un résultat incomplet doit être retenté, sans conclure à l’absence de sources.

## Musique dans Activité

Activité > En cours et Historique affichent la source sélectionnée (indexeur ou fournisseur musical) et le débrideur utilisé lorsqu’il est connu. Les lectures vidéo utilisent la provenance déjà enregistrée ; la musique conserve les libellés du flux effectivement ouvert, associés au spectateur, au client et au morceau. Les anciennes écoutes sans provenance affichent "Source inconnue". Les URL, jetons et clés de lecture ne sont pas conservés. Une notification de début sans flux identifié ne permet pas de déduire une source.

Les observations musicales sont ajoutées à `/status/sessions`, utilisé par Activité → En cours et la Vue d’ensemble. Les timelines Plex et les rapports Jellyfin/Emby transmettent lecture, pause, position et arrêt ; Subsonic transmet le début via `scrobble?submission=false`. Les sessions sont isolées par spectateur, protocole et appareil. Les jetons et URL audio ne sont pas conservés. Aucun bouton d’arrêt vidéo n’est proposé pour ces observations musicales.

Les sessions Plex/Jellyfin/Emby expirent après deux minutes sans rapport. Subsonic n’ayant généralement pas de signal d’arrêt, la session expire après la durée du morceau plus trente secondes (cinq minutes si elle est inconnue). Sans signal de lecture du client, aucune session n’est inventée à partir d’un téléchargement ou d’un préchargement. Les observations en mémoire disparaissent au redémarrage ou à la reconfiguration de la source.

Activité → Historique présente aussi les lignes existantes de `pse_music_plays` dans une section musicale dédiée, via l’API propriétaire `/pse/music/history`. Période, année et spectateur filtrent cette section, paginée par cent écoutes. La durée affichée est celle du morceau, pas une mesure de temps écouté ; les indicateurs vidéo restent séparés. Les soumissions Subsonic alimentent l’historique ; Plex et Jellyfin/Emby le font à l’arrêt après au moins trente secondes, comme auparavant. Une simple notification de début ne crée pas d’historique.

Points d’accroche : `internal/app/admin.go`, `internal/app/pse_console.go`, `internal/frontend/pse_music.go`, `internal/frontends/mediabrowser/pse_music.go`, `web/src/lib/health.ts`, `web/src/components/SessionArtwork.tsx`, `web/src/pages/activity/Activity.tsx` et `NowPlaying.tsx`.

## Sélection Concerts

Le modèle Concerts exige le genre TMDB Musique (10402) et au moins un mot-clé de captation : `concert film` (156205), `music concert` (304615) ou `live concert` (318730). Le mot-clé générique `concert` (6029), qui peut décrire une scène de fiction, est retiré. Les sorties vidéo sont incluses. La pertinence prime sur l’exhaustivité : les captations mal renseignées peuvent manquer, et les erreurs de mots-clés TMDB restent possibles.

Au démarrage, les trois anciennes requêtes standard des collections créées par le modèle sont remplacées et leurs membres reconstruits en arrière-plan. Identifiants, noms et autres réglages sont conservés, y compris après renommage. Une requête personnalisée ou une collection personnelle n’est pas migrée. Les titres disparaissent de Concerts après reconstruction ; aucun média n’est supprimé.

Médias possédés : `internal/pse/localmedia` confine les ouvertures aux racines autorisées ; `pse_owned_media.go` publie les collections/bibliothèques et pilote les scans. Le catalogue conserve les clés locales et les expose sans recherche distante ; resolver/playback délèguent au fichier local. `music/owned.go` partage les métadonnées sans fusionner les historiques des spectateurs ; `music/ibroadcast.go` gère OAuth et les liens temporaires. Les workflows de synchronisation et la version du pied de menu sont inchangés.

La révision Ether `16053c6572ff7c53d4ad5452458e4ec9af6573a4` est intégrée : le catalogue conserve les contrôles des médias locaux, les vues Scrob coexistent avec les collections Jellyfin/Emby, le résolveur conserve SubMaker et les profils de qualité en complément des contrôles d’identité des épisodes. La génération des identifiants Jellyfin/Emby conserve le champ `userId` nécessaire à Scrob.

Les collections Jellyfin/Emby utilisent le bit 60 pour leur vue virtuelle dans Remix. Le bit 61 + 1 et + 2 reste réservé aux vues Scrob existantes ; ne pas reprendre la constante upstream sans vérifier ces collisions. Le test `TestPSEScrobViewIDsDoNotCollideWithEther` protège cette séparation.

Les vues Jellyfin des bibliothèques Remix utilisent le numéro de section principal. Le bit 59 sépare les vues de rangées. La création d’un thème réserve les anciens numéros qui figurent encore dans les droits enregistrés des spectateurs. Un numéro libéré de tous les droits peut être réutilisé. Un favori de bibliothèque conservé par un profil ayant accès à tous les thèmes peut alors viser la nouvelle bibliothèque.

## Configuration rapide JukeBox

`internal/pse/jukebox` fournit les trois listes de démarrage, le catalogue public borné et mis en cache, et la création réentrante des collections/bibliothèques. `internal/app/pse_console.go` branche `/pse/jukebox/` sur l’API propriétaire existante. Le composant `web/src/pse/JukeboxQuickSetup.tsx` est accessible depuis Contenus et Bibliothèques ; le point d’accroche dans `web/src/pages/libraries/Libraries.tsx` le propose aussi dans les bibliothèques communes à tous les protocoles. Aucune modification des sources de lecture ni des règles de langue.


### Proxys spécifiques aux sources

`internal/config/source_proxy.go`, `internal/egress/source_proxy.go` et `web/src/pse/SourceProxyFields.tsx` portent le routage par compte et par addon. Préserver les appels depuis `app/outbound.go`, les constructeurs et lectures `debrid`, les requêtes `stremio`, la validation et la restauration des secrets `admin` lors des synchronisations amont. Les payloads ne persistent que l’identifiant de l’addon ; aucun identifiant de proxy n’y est copié. Un proxy spécifique précède MediaFlow et la politique globale. Les tests `source_proxy_test.go` vérifient routage, redirections, lecture et protection des secrets.

## Synchronisation du 15 novembre 2026

Révision Ether intégrée : `bb3b4a1411fdbdc00407f40ed7515e43ec6a9676`. Conserver le filtrage de découverte des collections, les messages de téléchargement local, les traductions des rangées Plex, la signature des profils de qualité, la priorité SubMaker et le routage MediaFlow lors des prochaines fusions. Les bibliothèques upstream utilisent désormais la source `catalogue` ; les bibliothèques issues des collections Remix restent disponibles. Le repère upstream avance avec cette résolution, sans changement des workflows de synchronisation.

## Seedstrem

`internal/stremio/backend.go` conserve les routes Seedstrem `/stremio/play/{hash}?magnet=…` comme flux HTTP à la demande, au lieu de les transformer en candidats pour les comptes débrideurs. Le helper `seedstremPlay` de `internal/stremio/links.go` vérifie la cohérence du hash et du magnet et accepte un préfixe privé. Conserver ce cas avant la branche torrent lors des synchronisations Ether. `seedstrem_test.go` couvre le manifeste distant, les autres routes et l’absence d’ouverture du flux pendant les contrôles d’arrière-plan. La console réutilise le formulaire Stremio natif, sans nouvelle configuration parallèle.

### Seedstrem et dernier recours à la lecture

Les points d’accroche dans `internal/core/ondemand.go`, `internal/core/indexer_purpose.go` et `internal/debrid/direct.go` appellent `internal/core/pse_seedstrem.go` pour réserver l’ouverture des liens Seedstrem à une lecture réelle. `internal/resolver/resolver.go` conserve la configuration `Indexer.PlaybackLastResort`, sépare les vols de résolution et appelle `pse_last_resort.go` pour essayer les sources normales avant les secours. Les recherches d’indexation restent communes. Le réglage est exposé dans `web/src/pages/sources/Indexers.tsx` et `web/src/lib/types.ts`. Préserver ces accroches lors des synchronisations Ether.

### Navigation et sélection d’indexation

`web/src/pse/navigation.tsx` et `PsePage.tsx` organisent sept onglets (Vue d’ensemble, Sources, Indexation, Lecture, Contenus, Visuels, Suivi), découpés en vues `?view=`. Les anciens liens (`sources?source=indexation`, `priorites`, `statistiques`, `demarrage`, `releases`, `langues`, `demande`, `medias-locaux`) redirigent sans dupliquer la configuration Ether. `IndexerGroups` filtre les composants Ether par provenance (`prowlarrImport` ou chemin API Jackett) ; `IndexerList.originKey` est facultatif pour préserver ses usages amont.

En mode par étapes, seuls les indexeurs Prowlarr explicitement sélectionnés avec un budget connu sont admissibles. En mode classique, `PSE_INDEXER_SOURCES` conserve sa sémantique historique : vide = addons Stremio activés, liste = sélection explicite. La valeur réservée `__none__` représente une sélection personnalisée vide, sans réactiver les addons automatiquement. Aucun appel de recherche ou téléchargement n’est déclenché par ce changement d’interface.

Les compteurs de priorité utilisent une seule réponse `/pse/indexer/details`, avec l’identifiant des bibliothèques ajouté aux lignes existantes. Ils réutilisent les agrégats et le cache des statistiques, sans requête supplémentaire par collection.

### Dispositions et partage par contribution

`internal/pse/layouts` stocke les modèles nommés et le retour en arrière. Chaque composant fournit sa capture/restauration de présentation dans `layout_template.go` ; les quatre parties sont appliquées dans une transaction, puis les caches sont invalidés. Les ACL ne font pas partie du modèle. Les bibliothèques à thème ajoutent `users_json` avec accès historique « all » et conservation des droits lors des mises à jour anciennes. Les membres des collections locales conservent leur provenance ; les permissions actuelles sont vérifiées avant tri/limite, sans cacher le résultat d’un spectateur dans le cache commun. La source `releaseSource` lit les observations indexées. Voir [le guide](LAYOUTS.fr.md).


### Configuration rapide des sources

`resolver.SourceOrder.Quick` persiste le mode, l’ordre et l’identifiant de l’instance Seedstrem. `internal/resolver/quick_sources.go` réutilise classement, filtres, validation et secours ; `internal/app/pse_quick_sources.go` borne les recherches du gestionnaire existant. Le contexte `core.WithQuickSource` limite le fan-out et empêche la VOD de rejoindre ces étapes. Le cache de recherche Alkodiques est séparé du cache SFR ordinaire. Les payloads torrent natifs gardent leur restriction de fournisseur durant le renouvellement. Aucun changement au parcours désactivé, à la musique ou à la résolution locale. Interface et guide : `QuickSources.tsx`, [FR](QUICK_SOURCES.fr.md) / [EN](QUICK_SOURCES.en.md).

## Fusion des contributions et secrets

`main` exige une PR, sans approbation humaine, et les contrôles **Ether-Remix CI** et **Secrets**. Les push directs, force pushes, suppressions et contournements sont interdits, administrateurs compris. Aucune signature ni revue CODEOWNERS n'est exigée.

Seules les PR non brouillon de `kesurof`, provenant exactement de `kesurof/Ether-Remix` et ciblant `main`, activent automatiquement la fusion squash. Les autres contributions conservent leur fonctionnement habituel. L'Action privilégiée ne lit que les métadonnées GitHub et son propre script sur `main` ; elle n'exécute jamais le code du fork. Un conflit, un contrôle absent ou une CI en échec bloque la fusion native GitHub. Après confirmation de la fusion, la publication Docker habituelle est déclenchée explicitement pour les changements applicatifs, sans déploiement de service. Une PR limitée à la documentation et à `.github/` ne construit ni ne publie d'image, avant ou après fusion.

Gitleaks examine les nouveaux commits de chaque PR, y compris les forks et la documentation. Les anciennes détections hors de ces commits ne bloquent pas la PR ; la configuration et les listes d'exclusion fournies par la PR sont ignorées. Aucun résultat contenant une valeur secrète n'est publié dans les logs ou les artefacts. Le secret scanning GitHub et sa push protection complètent ce contrôle ; les notifications de sécurité se règlent dans les préférences du compte GitHub.

### Synchronisation du 23 novembre 2026

Les migrations publiées `plugins/7` (cadence des manifests), `collections/9` (origines) et `state/11` (index de reprise) gardent leur sens. Les migrations amont en collision sont enregistrées sous `plugins/11` et `collections/10`. Les prochaines synchronisations doivent conserver ces correspondances, y compris les fonctions de migration SQL associées.

Les règles d’identité des indexeurs utilisent désormais l’éditeur `IdentityRules`. Les sélecteurs `AnyProviderIdEquals` passent par le parcours commun Ether, avec les droits du spectateur ; les bibliothèques Scrob restent un ajout Remix. La visibilité des thèmes est appliquée aussi aux contrôles par lots. Sur Plex, les requêtes par bibliothèque répartissent les rangées choisies pour l’accueil selon leur type ; elles n’ajoutent pas en bloc les recommandations de la page Bibliothèque. Les sources de plugins et bibliothèques personnalisées conservent leur filtrage propre.

La sélection explicite d’un créneau de version peut retenter une autre release du même créneau. Les échecs automatiques restent temporisés et le plafond Remix de tentatives reste applicable (4 par défaut, réglable jusqu’à 10). Les tests de transcodage utilisent les binaires épinglés de `packaging/ffmpeg.lock.json`.

## Connecteurs aMule / slskd

`internal/pse/peerclient` porte les API et transferts persistants ; `internal/app/pse_peer.go` les raccorde aux indexeurs, à la préparation de lecture et à la console. `internal/pse/music/peer.go` fournit le repli musical. Les points de raccordement suivent les sources XDCC / FTP ; guide : [PEER.fr.md](PEER.fr.md).

### Synchronisation du 26 novembre 2026

- Cible Ether : `7555b4bf5faf81ad8bd30c17ce38f5582b8558d0`.
- Conserver les migrations Remix déjà publiées : `plugins/11` est la cadence des plugins ; le compteur KV amont utilise `plugins/12`. `collections/10` normalise les types ; les références explicites amont utilisent `collections/13` et `collections/14`.
- Les audiences historiques des collections sont conservées dans `users`, indépendamment du placement des rangées. Les modèles de disposition utilisent `personalize_pages` et convertissent les anciens documents.
- `pse_rows.go` raccorde les imports Xperience/Jukebox aux pages de recommandations sans rétablir les rangées retirées par le propriétaire.

## Synchronisation du 27 novembre 2026

Révision Ether intégrée : `37b6e020059ad04afb3a82e439a8e767b8bbe494`. Le remplacement des bibliothèques de plugins exige une confirmation explicite. Les rangées À suivre Jellyfin/Emby respectent la série demandée, y compris pour les épisodes de plugins.

La migration Ether `plugins` 12 (`replace_libraries`) devient 13 dans Remix : les versions 11 (cadence) et 12 (compteurs KV) sont déjà utilisées et doivent rester inchangées pour les bases existantes. Conserver aussi `manifest_refresh_hours` dans le modèle et la lecture SQL.


## Synchronisation du 1er décembre 2026

Révision Ether intégrée : `9e06f652a39a847c72d3846f2ac38c8f0fb4da35`. Le rendu des cartes Plex et les métadonnées sont groupés ; les mises à jour de catalogue SQLite utilisent des lots bornés. Les filtres Remix, les thèmes, Scrob, les sources RSS et musicales, les sélections audio Real-Debrid et les pauses d'ajout AllDebrid restent raccordés.

Les migrations déjà publiées ne changent pas : `plugins/13` reste `replace_libraries` ; `failure_json` utilise `plugins/14`. Les références de titres restent `collections/13` et `collections/14` ; les nouvelles migrations Ether 13 à 17 deviennent respectivement 15 à 19 dans Remix (index de navigation, groupes, ordre et opérations groupées).

Ether fournit maintenant les routes Jellyfin `POST …/UserData`, y compris les notes Scrob. Ne pas les enregistrer une deuxième fois ; le raccordement Remix conserve seulement `POST /Library/Refresh`. Les pages JSON MediaBrowser ne renvoient plus de 304, conformément au contrat amont ; une révocation doit toujours refuser un corps déjà mis en cache.

L'historique rapide passe par `queueHistory`, comme le parcours avancé, et conserve les champs ajoutés par #240. Les snapshots atomiques `entry.config()` remplacent les accès directs à `entry.cfg` pour les comptes debrid. Les originaux d'affiches respectent la durée `PSE_POSTER_REFRESH_HOURS` et les validateurs HTTP du fournisseur.

## Paroles musicales à la demande

LRCLIB fournit les paroles à la demande aux routes musicales `getLyrics`, `getLyricsBySongId` (extension `songLyrics` v1) et Jellyfin `/Audio/{id}/Lyrics`. Le cache mémoire est borné, les échecs sont temporisés et les identifiants sont résolus dans le contexte du spectateur avant son accès. Aucun scan ni téléchargement audio supplémentaire. [Utilisation, confidentialité et limites](GUIDE.fr.md).

- Issue #257 : `internal/releaseparse/association.go` et `internal/resolver/resolver.go` partagent la confiance TMDB limitée à la source API Alkodiques vérifiée. Le nom traduit et l'année absente sont tolérés ; les contradictions et contrôles de lecture sont conservés. Les autres sources gardent les règles Ether.


## Compatibilité de la synchronisation du 6 décembre 2026

La base Ether intégrée est `7010169d6d54e90d83871fad623fc55f87b0e2dd`. Le modèle amont distingue le contenu des collections de leur placement sur les pages. Remix conserve en plus l'état historique `enabled` et les restrictions `users` : une collection explicitement désactivée ne réapparaît pas dans les bibliothèques et n'est pas reconstruite par le planificateur. Un document amont sans champ `enabled` reste actif.

La préparation des sources FTP et XDCC précède l'analyse de l'URL utilisée pour la lecture HTTP. Le contrôle des destinations reste appliqué à l'origine produite par la source. Le routage MediaFlow et les proxys par source restent disponibles.

Les liens d'avertissement de configuration suivent les redirections vers les pages Remix. Le classement partagé des indexeurs conserve la position des sources masquées dans la catégorie courante. Les versions affichées restent injectées par le build Docker, avec les liens vers Ether et Ether-Remix.

Les tables de quarantaine et le journal des associations sont déclarés dans les migrations de schéma avant toute restauration logique. Une sauvegarde qui les contient peut ainsi être restaurée avant le démarrage des tâches d’audit. Les jetons du propriétaire restent révoqués par la restauration.

Les tâches de musique personnelle, playlists, statistiques, reprise, Scrob, Nuvio et thèmes sont rattachées à `appWork`. `App.Close` annule et attend ces tâches avant de fermer leurs composants et la base, y compris si `Run` n’a jamais été lancé.

## Synchronisation Ether 0.4.1 (#332)

Le repère `ddf83ae468f903b9718dbe13e9e266211cb5fca2` est enregistré dans `.github/pse/upstream-base`. Les migrations des extensions 14 et 15 d'Ether passent en 16 et 17 dans Remix, où la version 15 conserve `manifest_refresh_hours`. Pour Plex, la migration 11 réconcilie les colonnes de suivi avec les bases Remix existantes. Conserver ces numéros lors des prochaines synchronisations.

Les recherches explicites de l'index Remix et de SeerrCatalog utilisent `WithRemixSourceSearch` avant de sélectionner la classe de quota de disponibilité. Un contexte limité au cache reste limité au cache.
