# Changelog

## Ether-Remix - 2027-01-02

- Avec une [API StreamFusion compatible](docs/pse/STREAMFUSION.fr.md#filtres-du-catalogue), les titres disponibles uniquement sur cette source peuvent rester visibles dans "Lisible uniquement" après la migration. Remix compte les versions qui satisfont ensemble les filtres et cesse de se fier aux indications de cache expirées. ([#432](https://github.com/Remix-Media/Ether-Remix/issues/432))
- Dans [Plexamp](docs/pse/MUSIC-FLOWS.fr.md#plexamp), la forme d’onde reflète le volume du morceau et l’identifiant du flux reste exact sous Windows. La première analyse par FFmpeg nécessite une lecture supplémentaire du morceau. Aucun réglage à modifier. Merci à [Haldir31](https://github.com/Haldir31) pour le diagnostic et le correctif proposé dans le [ticket #430](https://github.com/Remix-Media/Ether-Remix/issues/430).

## Ether-Remix - 2027-01-01

- L’indexeur reconnaît désormais les films et séries dont les fichiers portent le titre anglais du catalogue. Par exemple, il peut retrouver "Le Voyage de Chihiro" sous le nom "Spirited Away". Les titres précédemment écartés seront réexaminés lors de leur prochaine recherche. Aucun réglage à modifier. ([#428](https://github.com/Remix-Media/Ether-Remix/issues/428))
- Dans Plex, les titres populaires et leur file de lecture correspondent à l’artiste affiché. Si le morceau choisi reste disponible, il démarre même quand il a quitté le classement. Les artistes similaires et la radio suivent le changement de fiche. ([#423](https://github.com/Remix-Media/Ether-Remix/issues/423), [#424](https://github.com/Remix-Media/Ether-Remix/issues/424))
- Les [fiches artistes Deezer dans Plex](docs/pse/MUSIC-EXPLORE.fr.md#fiche-artiste-dans-plex) séparent les albums, singles et EP, albums live, compilations et remixes. Vous pouvez aussi ouvrir les playlists publiques de l’artiste sans les importer. Aucune action requise. ([#425](https://github.com/Remix-Media/Ether-Remix/issues/425), [#426](https://github.com/Remix-Media/Ether-Remix/issues/426))

## Ether-Remix - 2026-12-31

- Dans le panneau Nuvio d’un profil, Ether se règle en parties indépendantes. « Lecture » permet à Nuvio de lire les fichiers d’Ether, avec n’importe quels catalogues. « Catalogues » ajoute les rangées et les fiches d’Ether. Chacune s’active ou se coupe seule, à côté de vos autres addons Nuvio (AIOStreams, par exemple). Une installation existante continue de fonctionner et se sépare au premier changement.

- « Rangement » liste tous les catalogues envoyés par Ether. Laissez-les en rangées ou placez-les dans des collections aux noms de votre choix ; un rangement est proposé (services, genres, bibliothèques, dossiers). « Enregistrer et envoyer à Nuvio » crée les collections et masque les rangées déplacées. Vos collections personnelles sont conservées. Couper « Catalogues » retire de Nuvio les collections créées par Ether. Le QR code et le lien à copier restent disponibles sur la ligne Stremio de « Connecter des applications ».

- Derrière Cloudflare puis un proxy comme Traefik, Silo, Jellyfin et d’autres applications pouvaient refuser des identifiants corrects. La connexion fonctionne de nouveau si les adresses de Cloudflare et du proxy figurent dans les proxys de confiance d’Ether (Applications, Accès hors de chez vous, Proxy inverse).

- Vela peut lire les MKV contenant des sous-titres WebVTT au format `S_TEXT/WEBVTT`. La piste incompatible avec FFmpeg est ignorée. Les autres sous-titres restent disponibles. Aucune action requise. ([#417](https://github.com/Remix-Media/Ether-Remix/issues/417))

- Quand le fournisseur coupe une chaîne quatre fois en dix secondes et qu’une autre source est disponible, le lecteur essaie cette source. Le réencodage dépend de la source et du lecteur. Le réglage `liveTV.inputDropLimit` change ce nombre, -1 désactive ce passage. Aucune action requise.

- Votre liste affiche la fiche actuelle de chaque titre : affiche, résumé, date et traduction. Elle gardait jusqu’ici la copie enregistrée le jour de l’ajout. Aucune action requise.

## Ether-Remix - 2026-12-30

- Les rangées issues d’une collection (tendances, genres, studios) appliquent de nouveau les filtres du catalogue (VF, "Alkodiques uniquement", "lisible uniquement"). Elles pouvaient proposer des titres masqués ailleurs, sans fichier à lire. Aucune action requise.

- Dans Plex, les vignettes de la rangée "Networks" et des collections consacrées à une seule chaîne s’affichent à nouveau. Un fond contrasté rend les logos transparents lisibles. Aucune action requise. ([#415](https://github.com/Remix-Media/Ether-Remix/issues/415))

- Si votre serveur a déjà produit une [sauvegarde PostgreSQL](docs/pse/DOCKER-MIGRATION.fr.md#sauvegardes-postgresql) et que la planification est active, Remix en prévoit une au prochain créneau de maintenance et garde les anciennes copies. Une lecture en cours peut la reporter. La restauration signale les archives auxquelles il manque des données Remix. SQLite et les planifications désactivées restent inchangés.

- Les logos suivent la langue et le pays du profil, puis la langue originale du titre. Une affiche qui porte le titre passe avant une affiche sans texte, et les fonds sans texte sont préférés. Une image choisie à la main reste en place. Aucune action requise.
- Dans [Silo](docs/pse/SILO.fr.md), la page d’un acteur ou d’un réalisateur affiche sa biographie, ses dates et toute sa filmographie connue de TMDB. Aucune action requise.
- Dans [Silo](docs/pse/SILO.fr.md), chacun peut renommer son profil et le propriétaire ceux de son groupe. L’application affiche aussi la photo du profil. Pour une image plus nette sur une télé 4K, envoyez de nouveau la photo depuis la console.
- Une version VOSTFR ou SUBFRENCH n’est plus prise pour une VF, même si une extension l’annonce en français. Les sigles VF, VFI, VOF et VOQ sont reconnus comme du français. Aucune action requise.
- [Listes de suivi SeerrNG](docs/pse/REQUESTS.fr.md#afficher-une-liste-de-suivi-seerrng). Dans une bibliothèque personnalisée, choisissez la liste d’un compte et les spectateurs qui y auront accès. Remix suit les ajouts et les retraits de films et séries sans créer de demande. Vous pouvez ainsi retrouver les titres déjà disponibles dans une bibliothèque "À voir" par personne, même sur un profil partagé.
- Le transfert de SQLite vers PostgreSQL inclut les réglages et historiques de Remix, y compris les demandes, les suppressions Libnup et les éléments en quarantaine. Si un transfert a échoué à cause de tables manquantes, mettez Remix à jour et réessayez avec une destination vide.
- Dans la vue d’ensemble, le graphique des écoutes musicales apparaît sous la grille principale et ne recouvre plus celui des lectures vidéo. Aucune action requise.
- Le calendrier personnel inclut les séries dont une saison ou un épisode figure dans votre liste. Les changements de réglages sans rapport avec les sources de métadonnées ne relancent plus les vérifications.
- Une mise à jour manuelle MediUX conserve l’affiche d’origine pour l’annulation. Le journal attribue au parent ses changements de classification et le profil enfant enregistre ensemble la tranche d’âge et la limite.
- Les extensions reconnaissent les films en plusieurs fichiers, les fichiers STRM et les images ISO. Après un remplacement Sonarr ou Radarr, Remix vérifie aussi les anciens dossiers.
- La recherche retrouve les films d’animation reliés uniquement à IMDb. Les copies d’un épisode peuvent être regroupées même si l’identifiant de la série manque.
- Les recherches VOD en arrière-plan conservent leur priorité sur un autre nœud. Les fournisseurs IPTV désactivés ne déclenchent plus de tentatives de synchronisation chaque minute.
- Le nouveau modèle d’alerte de lecture distingue les sessions sans identifiant de titre. Le lien du rapport HTML est réservé au propriétaire. L’assistant détaille les rôles d’extension concernés avant accord et permet d’annuler un changement de thème Vela.
- Dans [Silo](docs/pse/SILO.fr.md), un épisode quitté pendant le générique final est marqué comme vu si son début est connu. Sans repère fiable, le seuil reste à 90 %. Aucune action requise. Merci à [foXaCe](https://github.com/foXaCe) pour cette [correction](https://github.com/Remix-Media/Ether-Remix/pull/401).
- La VF principale garde la priorité sur les pistes "AD", d’audiodescription et de commentaires. Les mentions "sans commentaires" et "sans audiodescription" préservent la VF. Aucune action requise. Merci à [foXaCe](https://github.com/foXaCe) pour cette [correction](https://github.com/Remix-Media/Ether-Remix/pull/400).

## Ether-Remix - 2026-12-29

- Synchronisation avec [Ether 0.4.2](https://github.com/braedonsaunders/ether/releases/tag/v0.4.2). Les bibliothèques peuvent réunir dossiers et catalogue. La mise à niveau se poursuit en arrière-plan et la lecture peut reprendre avant la fin des traitements. Consultez les [précautions de sauvegarde](README.md#ether-042) avant la mise à jour.
- Le serveur reprend les évolutions de lecture de Plex, Vela et Silo avec les réglages de sources de Remix et les contributions de [foXaCe](https://github.com/foXaCe).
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

## Versions d'Ether

Les changements de chaque version figurent dans les [notes de publication](release-notes) et sur [GitHub](https://github.com/braedonsaunders/ether/releases). Consulter également les [consignes de mise à niveau](UPGRADING.md).
