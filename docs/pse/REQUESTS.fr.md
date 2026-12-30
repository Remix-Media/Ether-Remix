# Relier Seerr ou SeerrNG à Remix

[English](REQUESTS.en.md) · [Intégration historique SeerrCatalog](SEERRCATALOG.fr.md)

Pour une demande approuvée, Remix consulte son index puis interroge ses sources seulement si le contenu manque. Saisir un titre dans la recherche TMDB de Seerr ne transmet aucune demande. Le connecteur est facultatif et désactivé par défaut.

## Une bibliothèque par demandeur

Chaque personne demande ses titres dans son propre compte Seerr ou SeerrNG. Vous pouvez garder un seul profil Remix pour les regarder. Toutes les personnes qui utilisent ce profil voient les mêmes bibliothèques et partagent l’historique de lecture.

1. Activez l’import et attendez la première disponibilité. Dans les bibliothèques à thème, créez une **Bibliothèque personnalisée** par personne. Nommez-la par exemple "Demandes de Sam". Sélectionnez le type films et séries puis les collections "Demandes · Seerr et SeerrCatalog" disponibles. Activez toutes les langues pour inclure la VOSTFR.
2. Ouvrez **Contenus visibles**, cliquez sur **Charger les demandeurs** et choisissez le compte Seerr associé. Vérifiez le numéro en cas d’homonymie. Prévisualisez puis enregistrez. Choisissez le même spectateur Remix pour les deux bibliothèques.
3. Vous pouvez aussi filtrer la bibliothèque "Demandes" existante pour une personne et créer seulement la seconde. Sans filtre, "Demandes" reste commune. Plex sépare les films et séries, anime compris. Dans ces bibliothèques filtrées, parcourez les titres ou les rangées. L’onglet Collections reste vide car ses liens ouvriraient la collection commune. Quand le second type arrive, la bibliothèque mixte contenant déjà la première collection de demandes le récupère.

Le filtre conserve les titres disponibles pour ce demandeur dans les collections choisies. Si deux comptes ont une demande éligible pour un titre, chacun le retrouve. Les entrées propres à SeerrCatalog sans demande native correspondante restent dans la vue commune. Avec l’import désactivé ou après un changement d’adresse du serveur, la vue filtrée reste vide. Si vous changez de serveur, rechargez les comptes et sélectionnez de nouveau le demandeur.

La musique reste dans les playlists. À la confirmation d’un album, Remix rapproche son identifiant MusicBrainz et son édition des demandes SeerrNG approuvées ou terminées. Si le demandeur est identifiable sans ambiguïté, cochez **Inclure le demandeur dans le nom de la playlist**. Le destinataire Remix reste à votre choix. Les playlists existantes restent inchangées.

La synchronisation laisse intacte une bibliothèque qui a déjà 60 collections. Libérez une place pour y ajouter la seconde collection de demandes. Avant de revenir à une version sans filtre par demandeur, retirez les bibliothèques filtrées des profils concernés. Les anciennes versions affichent la collection commune. Recommencez aussi toute confirmation d’album en cours après un changement de version.

## Afficher une liste de suivi SeerrNG

Créez une bibliothèque par compte SeerrNG. Remix lit sa liste sans la modifier ni créer de demande. Seuls les films et séries connus du catalogue local peuvent apparaître. Les règles de visibilité, de disponibilité et de contrôle parental restent actives.

1. Dans **Sources > Gestion des demandes**, [configurez SeerrNG](#démarrage) et activez **Importer les demandes**. La clé de synchronisation doit pouvoir lire les comptes et leurs listes de suivi.
2. Dans **Bibliothèques > Bibliothèques Remix**, ouvrez **Bibliothèque personnalisée**. Choisissez **Liste de suivi SeerrNG** dans **Contenu de la bibliothèque**. Cliquez sur **Charger les comptes** et sélectionnez le **Compte SeerrNG** voulu. La liste remplace les rangées et les sources de cette bibliothèque.
3. Nommez la bibliothèque et choisissez **Films**, **Séries** ou **Films & séries**. Cochez **Toutes langues** pour inclure la VO et la VOSTFR dans cette bibliothèque. Dans **Contenus visibles**, cliquez sur **Prévisualiser** pour vérifier le nombre de titres reconnus.
4. Dans **Accès à la bibliothèque**, sélectionnez les spectateurs autorisés puis cliquez sur **Créer la bibliothèque**. Toutes les personnes qui utilisent un même profil Remix voient les mêmes listes. Pour garder une liste privée, réservez-la à un profil individuel.

Dans Plex, l’onglet **Recommandé** présente les titres de la liste dans une rangée dédiée. Ouvrez **Bibliothèque** pour les parcourir tous. L’onglet **Collections** reste vide. Plex sépare les films et les séries d’une bibliothèque mixte. Jellyfin les regroupe et Stremio propose un catalogue par type visible.

Remix synchronise la liste à l’enregistrement puis au rythme de l’import, toutes les cinq minutes par défaut. Pour la mettre à jour, cliquez sur **Synchroniser** dans **Gestion des demandes**. La bibliothèque indique la date de la dernière synchronisation réussie. Désactiver l’import masque les listes.

En cas de panne passagère, Remix conserve la dernière liste complète. Si SeerrNG refuse l’accès ou renvoie moins de titres qu’annoncé, par exemple après un filtre d’âge, Remix masque les titres jusqu’à la prochaine lecture complète. Si SeerrNG confirme une liste vide, Remix retire les titres des bibliothèques liées à cette liste et les conserve dans le catalogue.

SeerrNG peut combiner sa liste avec celle du compte Plex associé. En cas de panne de Plex, cette liste peut rester valide mais omettre les titres Plex. Ils disparaissent alors de la bibliothèque jusqu’à leur retour dans la liste.

## Sans compte Plex, avec le mode Jellyfin émulé

Utilisez ce parcours en premier pour installer Seerr ou SeerrNG sans compte Plex. Aucun serveur Jellyfin supplémentaire n'est nécessaire. Vous pouvez préparer l'index avant de connaître la clé API de Seerr.

1. Dans **Sources > Gestion des demandes**, ouvrez le **Guide de connexion**. Dans "Disponibilité avant demande", choisissez "Jellyfin émulé, sans compte Plex". Enregistrez un mot de passe aléatoire dédié d'au moins 32 caractères. Ne réutilisez aucune clé du connecteur.
2. Actualisez le suivi et attendez "Prêt pour le scan Jellyfin". Si votre instance utilise déjà un serveur multimédia, sauvegardez sa configuration et testez séparément avant de la modifier.
3. Dans l'assistant de Seerr ou SeerrNG, sélectionnez **Jellyfin** et utilisez les valeurs du tableau. Choisissez HTTPS pour protéger le mot de passe. Le compte technique sert à la première connexion et peut devenir administrateur de Seerr. Ne partagez pas ses identifiants avec les spectateurs.
4. Synchronisez la liste des bibliothèques. Sélectionnez les sections **Index Remix**, lancez un scan complet, puis laissez les scans des ajouts récents actifs. Testez la recherche d'un film indexé sans créer de demande.
5. Pour traiter également les demandes, revenez dans Remix et suivez la section Démarrage avec la clé API de Seerr. L'import des demandes et la publication de statuts se règlent séparément.

| Champ dans Seerr ou SeerrNG | Valeur |
| --- | --- |
| Hôte et port | Adresse de Remix accessible depuis Seerr et port principal, sans /ether |
| Chemin de base | `/api/integrations/seerr/jellyfin` |
| Utilisateur | `remix-index` |
| Mot de passe | Secret dédié enregistré à l'étape 1 |

![Guide de connexion Jellyfin dans Remix](assets/seerr-guide-fr.png)

**Rattrapage automatique.** Après la préparation initiale, Remix garde les changements dans une file SQLite par section. Chaque scan récent propose jusqu'à 12 fiches. Pour 26 changements dans une même section, comptez trois passages de 12, 12 puis 2. Le compteur "Fiches en attente du scanner Jellyfin" indique le reste à transmettre. Après la première connexion Jellyfin, la file est conservée au redémarrage et continue à enregistrer les changements pendant un passage par Plex si l’import reste activé et que l’empreinte Plex est valide. Un nouvel état du même titre remplace le précédent.

Un film quitte la file après transmission de sa fiche. Pour une série, Remix attend les épisodes de chaque saison ordinaire indexée. Les épisodes spéciaux (S00) restent accessibles sans bloquer les saisons ordinaires. Si seuls des épisodes spéciaux sont indexés, activez leur suivi dans Seerr ou SeerrNG pour que le scanner les récupère et vide la file. Cela ne garantit pas que Seerr a ensuite enregistré le badge. Si le traitement distant échoue, relancez un scan complet. Les suppressions et expirations ne sont pas des ajouts récents. Vérifiez la réconciliation des anciens badges côté serveur. Un seul serveur consommateur est prévu par file. Un scan complet peut demander un grand nombre de fiches, réservez-le à l'initialisation et au dépannage.

**Périmètre.** Le compte technique expose l'index vidéo global à Seerr, y compris si l'import des demandes est coupé. Il ne donne aucun droit dans la console Remix. Ce service limité au scan ne diffuse pas les médias et ne remplace pas un serveur Jellyfin pour les lecteurs. Les profils et restrictions de lecture restent gérés par Remix. Un scan peut modifier les badges globaux même si la publication API est bloquée pendant l'import SeerrCatalog.

Pour arrêter l'émulation, désactivez les scans de ces sections dans Seerr, rétablissez son serveur précédent si nécessaire, puis choisissez "Désactivée" dans Remix. Couper seulement l'import des demandes ne désactive pas Jellyfin. Un changement du secret invalide les jetons du connecteur et nécessite de reconnecter le scanner. Les comptes déjà créés dans Seerr restent sous son contrôle.

## Démarrage

1. Configurez les sources de Remix et vérifiez qu'elles répondent. Dans Sources > Gestion des demandes, indiquez l'adresse de base de Seerr ou de SeerrNG, sans /api/v1, et la clé API du serveur. Utilisez HTTPS. HTTP est accepté uniquement si toutes les adresses résolues sont privées, par exemple pour un service Docker sur un réseau de confiance. Avec un proxy sortant et un nom de serveur, utilisez HTTPS pour que la connexion cible une adresse vérifiée par Remix. Les redirections et les adresses de boucle locale sont refusées.
2. Enregistrez puis cliquez sur Tester. La clé doit permettre de lire les utilisateurs et les demandes. Activez "Importer les demandes" puis "Synchroniser". Actualisez le suivi. Aucune association utilisateur n'est nécessaire pour une demande faite dans Seerr.
3. Demandez un film déjà indexé, puis un titre absent. Après approbation, vérifiez l'origine "Index Remix" du premier et le compteur de recherches du second. Les titres disponibles rejoignent la bibliothèque mixte "Demandes", créée au premier résultat. Les clients Plex distinguent films et séries. Contrôlez les utilisateurs autorisés dans les réglages de la bibliothèque, partagée par défaut.
4. Si Remix doit gérer les statuts, assurez-vous qu'aucun autre service ne les écrit et désactivez l'import SeerrCatalog. Activez "Publier les disponibilités dans Seerr ou SeerrNG". Cette action est globale. Autorisez séparément la VOSTFR si elle suffit. Remix relit la demande avant et après écriture. Aucun déclassement distant automatique.

Les deux scanners suivent les nouvelles observations de façon incrémentale. Si vous activez ou désactivez une source, Remix repasse sur les clés de l’index par lots de 80, même sans nouvel ajout. Ce contrôle reprend après redémarrage. Les fiches inchangées gardent leur date et ne retournent pas dans la file Jellyfin. Attendez la fin de la préparation avant de lancer un scan complet.

## Avec un compte Plex

Cette option s'adresse aux instances Seerr et SeerrNG configurées avec Plex. Le scanner lit une vue technique du seul index de Remix. Les films et séries indexés peuvent alors afficher leur badge dans la recherche. Un titre absent reste demandable. La frappe dans la recherche ne sollicite jamais les indexeurs de Remix.

1. Vérifiez que le compte propriétaire du scanner possède un jeton Plex valide. Calculez localement l'empreinte du jeton exact envoyé par cette instance. Voici un exemple Bash qui masque la saisie et évite de placer la valeur dans la commande.

```bash
read -rs -p "Jeton Plex du scanner " plex_token
printf '\n'
printf '%s' "$plex_token" | sha256sum
unset plex_token
```

2. Dans Sources > Gestion des demandes, activez l'import, choisissez "Plex" ou "Plex si une empreinte existe" (auto) dans "Disponibilité avant demande", puis renseignez "Empreinte du scanner Plex" avec les 64 caractères hexadécimaux, sans le tiret final de sha256sum. Enregistrez puis actualisez le suivi jusqu'à "Prêt pour le scan Plex". Le suivi affiche le nombre de titres et de sections. Laissez le champ vide pour désactiver la vue. Une rotation du jeton impose de recalculer l'empreinte.
3. Dans les réglages du serveur multimédia de Seerr, indiquez l'hôte et le port principal Plex de Remix, sans chemin supplémentaire. Utilisez HTTPS sur un réseau de confiance, le scanner envoie son jeton Plex dans un en-tête. Synchronisez la liste des bibliothèques, activez les sections "Index Remix" puis lancez un scan complet. Conservez les scans des ajouts récents. Vérifiez un titre connu et un titre absent dans la recherche. La 4K distincte dépend également de la configuration 4K de Seerr.
4. Si Seerr utilise déjà Jellyfin, Emby ou un autre Plex, ne remplacez pas son serveur sans avoir testé sur une instance isolée. Cette vue ne fournit ni lecture ni authentification Plex, et le connecteur ne bascule pas le serveur à votre place.

Remix vérifie le jeton auprès de Plex.tv et conserve cette validation pendant une minute au maximum. Si Plex.tv refuse le jeton ou reste inaccessible après expiration, le scanner ne peut plus lire l’index. Pour couper immédiatement cet accès, désactivez le scanner dans Remix. Jellyfin reste indépendant de Plex.tv.

L'option est indépendante de PUBLISH. Un scan de bibliothèque peut modifier les disponibilités globales de Seerr, même pendant l'import SeerrCatalog. Activez-la seulement si tous les titres de cet index peuvent être signalés au serveur. Une seule empreinte est acceptée. Seuls les clients Seerr et SeerrNG présentant le bon jeton voient ces sections. Elles n'ajoutent aucun titre à la bibliothèque "Demandes". La variable équivalente est PSE_REQUESTS_PLEX_SHA256.

Remix prépare au plus 80 clés par lot initial, puis avance dans l'index des dates de dernière observation avec un curseur persistant. Il espace les lots de 500 ms et attend 15 secondes au repos. Les mises à jour sans changement de disponibilité ni de métadonnées conservent la date précédente. Un contrôle différé par lots de 20 réévalue les suppressions et expirations à partir de 24 h. Le scan récent ne retire pas les anciens badges distants. Vérifiez les règles de réconciliation du serveur avant tout nettoyage.

Une section contient au plus 50 000 titres. Si le nombre de sections augmente, resynchronisez les bibliothèques dans Seerr et activez les nouvelles. Les clients testés demandent au plus 500 ajouts récents par section. En cas de dépassement signalé dans le suivi, lancez un scan complet de rattrapage. Pour revenir en arrière, désactivez les sections dans Seerr, rétablissez sa configuration précédente puis effacez l'empreinte dans Remix. Les badges déjà enregistrés restent gérés par Seerr.

## Choisir un mode

| Mode | Comportement |
| --- | --- |
| Remix seul ou SeerrCatalog seul | Laisser le connecteur désactivé. Les collections historiques restent indépendantes. |
| Connecteur seul | Lecture des demandes, vérification, bibliothèque et publication facultative. |
| Les deux | Union sans doublon par type et identifiant TMDB dans "Demandes". Les anciennes collections restent accessibles. Publication native bloquée pendant l'import historique. |

Un résultat positif récent d'une source active dans pse_releases suffit. Une fiche TMDB, une tentative vide ou un statut importé ne prouvent rien. Les demandes 4K nécessitent une preuve UHD. Remix vérifie chaque épisode diffusé des saisons demandées. Si SeerrNG précise des épisodes, Remix vérifie uniquement cette sélection et ne déclare jamais la série entière disponible sur cette base. Les saisons refusées sont ignorées. Une série en cours ou incomplète peut rester partielle. Les dates inconnues ou futures ne valident pas un épisode.

Hors index, Remix vérifie les références en cache. Pour lancer ensuite une recherche, activez "Rechercher automatiquement des releases" et désactivez le mode passif. Dans "Sources utilisées pour l’indexation", le mode automatique utilise les extensions Stremio actives. En mode personnalisé, seules les sources cochées sont interrogées. Sans recherche automatique, l’index et le cache restent utilisables.

Il faut normalement deux releases distinctes, de qualité identifiée et compatibles VF ou VOSTFR. Un seul résultat entraîne un contrôle à J+1 puis J+3 si le résultat reste unique, puis quotidiennement. Une VOSTFR confirmée en cache reste disponible si la recherche est bloquée. Remix continue à rechercher une VF lors des prochains contrôles autorisés. Les titres sous-titrés rejoignent aussi VOSTFR. Une langue inconnue sur un titre indexé ne vaut pas VF. Les règles de lecture de chaque spectateur restent applicables. Un résultat d'index n'est pas un test de lecture.

## Côté Seerr et SeerrNG

Le contrôle périodique suffit. Pour le déclencher plus tôt, envoyer un POST à /api/integrations/seerr/v1/events avec Authorization: Bearer suivi du secret. Si l'émetteur ne sait pas définir cet en-tête, conserver la synchronisation périodique. Le contenu du message est ignoré et les réveils sont espacés de 30 secondes.

SeerrNG peut classer une demande en échec si aucun service ne reçoit son envoi. Pour conserver ce circuit, définir une clé dédiée DISPATCH puis déclarer le serveur Remix dans les réglages Radarr et Sonarr. Utiliser respectivement les chemins de base /api/integrations/seerr/dispatch/radarr et /api/integrations/seerr/dispatch/sonarr, la même clé dédiée pour les deux, le profil Remix et la racine virtuelle /requests. Le client ajoute /api/v3. Seerr envoie la clé dans le paramètre apikey et SeerrNG dans l’en-tête X-Api-Key. Utilisez HTTPS et masquez les paramètres dans les journaux du proxy. Le suivi reste lié à l’URL du serveur lorsque la clé API ou les seuils changent. Commencer par une instance de test, sans remplacer de serveur existant. Ce récepteur limité enregistre le suivi standard et les saisons. Il ne simule ni fichiers ni scan Jellyfin. Sonarr suppose une correspondance TVDB. Pour retraiter un ancien échec, vérifier sa cause avant d'activer ADOPT.

Si vous remplacez le serveur, renouvelez les clés API, AUDIO_KEY, DISPATCH et HOOK configurées et effacez les associations de comptes lors de l’enregistrement de la nouvelle adresse. Vérifiez les comptes sur le nouveau serveur avant de restaurer les associations, même si les identifiants sont identiques. Pour SeerrNG, obtenez une nouvelle clé personnelle sur le serveur de destination pour chaque compte et remplacez le champ Key avant de restaurer les associations. Une clé DISPATCH déjà utilisée est liée à une seule adresse de serveur, même après redémarrage. Cette règle vaut aussi pour les variables d’environnement.

## Albums et livres dans SeerrNG

SeerrNG peut envoyer les demandes approuvées directement à Remix. Seerr classique conserve le parcours films et séries. Aucune installation de DroppedNeedle ou de BookOrbit n’est nécessaire. Remix émule les fonctions de réception de ces deux services. Les demandes audio restent dans une file privée, indépendante de la bibliothèque vidéo Demandes, de Plex, de Jellyfin et de SeerrCatalog.

1. Dans **Sources > Gestion des demandes**, activez l’import et renseignez le serveur et sa clé API. Enregistrez une clé distincte dans **SeerrNG : clé dédiée aux albums et aux livres**. Utilisez `bok_` suivi de 49 lettres ou chiffres aléatoires. Par exemple, la commande `python3 -c 'import secrets, string; print("bok_" + "".join(secrets.choice(string.ascii_letters + string.digits) for _ in range(49)))'` génère une clé à garder privée.
2. Dans les services de SeerrNG, ajoutez les destinations souhaitées. Utilisez l’hôte et le port principal de Remix, sans `/ether`, la clé audio et les chemins de base ci-dessous. Laissez le compte BookOrbit vide pour utiliser la clé. Testez et enregistrez chaque destination, puis sélectionnez-la par défaut pour les formats voulus. Conservez vos réglages Radarr et Sonarr.

| Demande SeerrNG | Destination | Chemin de base |
| --- | --- | --- |
| Album | DroppedNeedle | `/api/integrations/seerr/dispatch/droppedneedle` |
| Ebook, livre audio ou les deux | BookOrbit | `/api/integrations/seerr/dispatch/bookorbit` |

3. Après l’approbation dans SeerrNG, ouvrez **Albums et livres · SeerrNG** dans Remix et actualisez la file. Seuls les nouveaux envois à ces destinations arrivent ici. La réception ne déclenche aucun achat ni téléchargement. Le propriétaire confirme chaque action. Une demande des deux formats crée deux entrées indépendantes.

- **Album**. Recherchez les éditions, choisissez un profil Remix puis créez une playlist personnelle à partir du catalogue Deezer. L’artiste et le titre doivent correspondre. La lecture dépend des sources musicales configurées. Les pistes isolées et le téléchargement d’albums ne sont pas pris en charge.
- **Livre audio**. Pour le téléchargement via un service externe, configurez [ReadMeABook ou Shelfmark](AUDIOBOOKS.fr.md) et autorisez les téléchargements. Pour proposer les flux audio de Remix et les options Libnup et VPN1, [activez le streaming prioritaire](#stream-first) avec `PSE_STREAM_FIRST=on`. Le réglage `PSE_INDEXER_STAGED=on` concerne la recherche vidéo. Choisissez une édition française et vérifiez le narrateur. Retrouvez le suivi dans Livres audio.
- **Ebook à convertir**. Configurez [EbookRequest et Piper local](AUDIOBOOKS.fr.md), autorisez les téléchargements, vérifiez la voix puis cliquez sur **Demander et convertir**. EbookRequest utilise le titre et l’auteur, sans garantie d’ISBN. Remix reprend aussi une demande EPUB identique déjà présente. Tant qu’un EPUB est attendu, Remix vérifie les livres terminés à l’intervalle de synchronisation et lance au plus une conversion par passage. Après redémarrage, la même connexion et la même voix sont requises. Vous pouvez arrêter l’attente dans Remix sans annuler la demande externe. Suivez la conversion et exportez le M4B dans Livres audio. Aucun texte n’est envoyé à un moteur vocal distant.

SeerrNG peut refuser l’envoi à BookOrbit si une restriction de langue est active. Un titre sans auteur ou artiste identifiable ne peut pas être traité. Vérifiez la source si aucune édition exacte ne correspond. En cas d’envoi incertain, consultez le service cible avant toute intervention. Remix ne renouvelle pas automatiquement cet envoi. Une playlist ou une conversion lancée ne prouve pas qu’un fichier est disponible dans SeerrNG. Pour suspendre les destinations et le suivi des EPUB, effacez la clé audio dans Remix. Les opérations déjà transmises continuent dans leurs services respectifs.

## Recherche par étapes et lecture

Dans **Indexation → Réglages**, activez la recherche automatique et "PRE et Alkodiques, puis RSS, puis Prowlarr". Désactivez le mode passif. Ce dernier reste prioritaire. Choisissez les indexeurs Prowlarr autorisés et réglez leur budget. Le réglage équivalent en environnement est `PSE_INDEXER_STAGED=on`.

Deux noms distincts pour le même film ou épisode à la qualité demandée suffisent pour arrêter la veille. Pour une demande de fichier, les annonces PRE ne comptent pas dans ce seuil. Si les références Alkodiques et RSS ne suffisent pas, Remix peut interroger les indexeurs Prowlarr autorisés, même lorsque deux annonces PRE existent déjà. Une sélection vide ou un [quota Prowlarr](SETUP.fr.md#quotas-prowlarr) inconnu empêche les appels de fond concernés. Pour une demande 4K, seuls les résultats UHD comptent.

Les étapes locales fonctionnent même sans indexeur Prowlarr. Les demandes natives et les recherches déléguées par SeerrCatalog partagent ce budget. Remix consulte les entrées RSS déjà collectées par la veille et les collections actives. Il conserve le lien de lecture RSS même si la même release est déjà annoncée dans les PRE. Les annonces PRE ne sont pas des liens de lecture.

Les anciens résultats restent en base. Les vérifications automatiques auprès des débrideurs sont suspendues. Les appels nécessaires à la lecture et les actions manuelles restent possibles.

<a id="stream-first"></a>

Avec `PSE_STREAM_FIRST=on`, choisissez dans les sources rapides Alkodiques, addons, débrideur, Usenet et client torrent, dans cet ordre. Autorisez la file de téléchargement uniquement si vous souhaitez les replis. Seuls les flux HTTP des addons sont acceptés à cette étape. Configurez la rétention Usenet de Libnup sur "après lecture" pour les vidéos. Remix envoie les torrents en priorité à Libnup, y compris pour les vidéos proposées par un plugin lors de la lecture. Un manque de place confirmé, réserve comprise, autorise Hydranos. Une panne ou un quota API ne suffit pas. Si Hydranos ne confirme pas l’envoi, Remix [vérifie le transfert initial](LIBNUP.fr.md#téléchargement-et-lecture) avant tout nouvel envoi, même après un redémarrage. La musique ne passe ni par le client torrent ni par les clients pair à pair. Si HiFi est la seule source active après ce filtrage, Remix l’utilise pour la lecture et le diagnostic.

Dans les demandes SeerrNG, vérifiez toujours l’auteur et la version. Si vous autorisez les livres locaux, Remix peut les proposer même quand vous désactivez le streaming distant. "Choisir pour la lecture" sélectionne un livre existant sans en demander le téléchargement. "Demander cette édition" envoie une demande d’acquisition. Les résultats du catalogue audio ne garantissent pas un flux. Si la recherche est incomplète, relancez-la après quelques instants et vérifiez les sources audio. Les résultats de catégorie musicale sont écartés. Pour une catégorie générique, le nom doit préciser le format M4B ou la mention de livre audio. Si le flux échoue, utilisez le bouton Usenet puis, en dernier recours, BitTorrent. Pour un ebook, choisissez une release EPUB ou EbookRequest. Piper accepte les EPUB de 25 Mio maximum. Si les deux sont disponibles, les deux choix restent affichés. Un transfert lent ne retarde plus le suivi des EPUB chez EbookRequest. La conversion nécessite Piper local et la même voix jusqu’à la fin. Un échec ambigu reste à vérifier pour éviter les doublons.

Pour télécharger directement un livre, activez les téléchargements et le protocole voulu sur Libnup. Ces choix restent masqués en mode cache uniquement ou si le compte accepte seulement les fichiers déjà disponibles. Configurez Hydranos 4.10.0 ou plus récent comme premier client avec sa clé API, la catégorie "Remix Ebooks" et une catégorie vidéo distincte, toutes deux liées uniquement à VPN1. Montez ces deux chemins en lecture seule et renseignez leur correspondance dans Remix. Définissez `PSE_BOOK_MOUNT` avec le dossier monté des livres et `PSE_BOOK_AUDIO_ROOT` avec un dossier inscriptible déclaré en bibliothèque locale de livres audio. Ce dernier doit accepter les liens physiques. Remix le vérifie avant de lancer un téléchargement de livre audio. Les archives et éditions en plusieurs fichiers nécessitent une intervention manuelle. Remix vérifie la version stable déclarée par Hydranos, la catégorie et le moteur VPN1, puis précise ce moteur lors de l’ajout. Si une vérification échoue, l’envoi à ce client est refusé.

Pendant un transfert direct, une autre demande du même fichier reste à confirmer. Conservez l’adresse et la clé Hydranos jusqu’à la fin du transfert. Si vous les changez, Remix suspend le suivi du livre. Rétablissez les réglages d’origine pour le reprendre. Pour un ancien transfert sans destination enregistrée, vérifiez manuellement le compte et le fichier.

Pendant la vérification de l’espace sur Libnup, une nouvelle demande reste à confirmer. Si Remix s’arrête pendant cette vérification, vous pouvez confirmer la demande à nouveau. Si un compte ne répond pas avant l’envoi ou refuse explicitement le livre faute de place, Remix essaie les autres comptes autorisés. Pour un torrent, Hydranos ne prend le relais que si tous ces comptes manquent de place. Si la réponse à un envoi est incertaine, Remix conserve la réservation et attend de connaître le résultat avant tout autre envoi. Les pauses du compte suspendent aussi le suivi distant des livres.

Si la confirmation d’un transfert se perd, Remix vérifie à la synchronisation suivante si le service a accepté le livre. Pour un torrent, il recherche son empreinte sur le compte Libnup ou dans la catégorie "Remix Ebooks" sur Hydranos. Remix vérifie aussi le moteur réel du torrent sur Hydranos, y compris avant l’import. Si plusieurs moteurs détiennent une copie ou si la seule copie ne passe pas par VPN1, vérifiez le transfert sur Hydranos. La catégorie seule ne suffit pas. Pour un NZB, il lui faut l’identifiant du transfert Libnup. Si le service n’a jamais renvoyé cet identifiant, la demande reste à vérifier. Consultez alors l’historique du compte avant de relancer quoi que ce soit.

Remix vérifie que le fichier figure dans le catalogue local avant de confirmer l’import. Si l’analyse audio échoue, Remix réessaie une fois sur la même copie à la synchronisation suivante. Un second échec signale le fichier pour vérification manuelle et conserve les données précédentes. Pour les nouveaux livres audio sans titre intégré, le catalogue reprend celui de la demande SeerrNG. Avant de copier un livre audio, Remix enregistre le nom du fichier temporaire. Après une coupure, il reprend la publication du fichier complet ou nettoie sa copie partielle avant de relire le transfert existant. Si la copie ne peut plus être identifiée avec certitude, Remix la laisse en place pour vérification. Cela vaut aussi pour un fichier vide créé juste avant une coupure, sans son lien de contrôle `.owner`. En cas de conflit de nom, le fichier existant est préservé. Si la bibliothèque refuse ensuite les liens physiques, la demande passe en vérification manuelle. Vérifiez le montage et le fichier temporaire avant toute nouvelle demande.

Avant de transmettre l’EPUB, Remix réserve un numéro auprès de Piper local. Si Piper refuse le fichier, la demande et les autres demandes liées au même EPUB et à la même voix reviennent en attente de validation. Vérifiez le fichier et la voix avant de confirmer à nouveau. Si la file de Piper est pleine ou son espace épuisé, libérez de la place. Remix conserve la demande et reprend le traitement après confirmation par Piper que le numéro réservé est inutilisé. Un conflit de numéro reste à vérifier manuellement dans Livres audio. Si la réponse se perd, Remix retrouve la tâche par son numéro et la voix choisie. Si l’envoi a été interrompu, le moteur doit confirmer que le numéro n’a jamais servi et le bloquer avant toute reprise. Une demande EbookRequest revient alors en attente. Vous pouvez arrêter cette attente avant la synchronisation suivante. Une tâche déjà acceptée, même supprimée, ne sera pas recréée. Si le moteur ne reconnaît pas le numéro, vérifiez les tâches dans Livres audio. Une erreur de base de données après confirmation déclenche une tentative de sauvegarde du reçu chiffré dans le dossier de données. Si la voix Piper choisie manque, rétablissez-la pour poursuivre la conversion. Les autres livres continuent d’être traités. En cas d’envoi incertain, vérifiez la destination avant toute nouvelle demande.

Avant de désactiver le mode ou de revenir à une ancienne version, attendez la fin des acquisitions et des imports. La désactivation suspend leur suivi, sans arrêter les services externes. Une ancienne version peut indiquer à tort que la demande est approuvée. Pour reprendre le suivi, restaurez une version compatible et les mêmes réglages sans renvoyer les demandes.

### Sous-titres de secours avec Whisper

Cette extension locale est facultative. Elle requiert Python 3.10 ou plus récent, FFmpeg et un montage en lecture seule de `workers/whisper-fr/captions.py`, de `whisper-cli` et du modèle multilingue `ggml-small-q5_1.bin` dans `/opt/remix-whisper/voice`. Montez la clé OpenRouter séparément dans `/opt/remix-whisper/router.key`, lisible uniquement par le compte de Remix. Ne l’ajoutez pas au dépôt. Activez SubMaker et `PSE_WHISPER_FR=on` après avoir vérifié le périmètre des titres autorisés.

Whisper attend au moins une minute de lecture effective et la fin d’une éventuelle recherche de sous-titres français par SubMaker. Une recherche dans une autre langue ne bloque pas la transcription. La page VOSTFR vérifie toujours la présence d’audio et de sous-titres français, quelle que soit la langue de traduction de SubMaker. À la réouverture de la vidéo, vous pouvez choisir entre les deux langues. Si SubMaker a déjà trouvé des sous-titres français pour ce fichier, ils ont priorité sur ceux de Whisper. En l’absence de piste française identifiée et de résultat adapté, Whisper transcrit localement la première piste audio en conservant son décalage initial. Un seul traitement lit la source de lecture à la fois. Il peut augmenter la charge du serveur et les données lues. Si la lecture est interrompue, Whisper peut reprendre dès la prochaine lecture admissible. Si SubMaker reprend la recherche ou trouve une piste, Whisper s’arrête au contrôle suivant, effectué toutes les 20 secondes. Les vidéos de quatre heures ou plus ne sont pas prises en charge. Le lecteur doit signaler une minute de visionnage ou, sans suivi de progression, avoir reçu au moins 1 Mio avec une activité récente après la première minute.

Seul le texte des dialogues à traduire est envoyé à OpenRouter. Les routes choisies sont gratuites avec un plafond de prix nul. Remix limite les traductions à 48 requêtes sur 24 heures glissantes, tous fichiers confondus. OpenRouter applique aussi ses propres quotas. Aucun sous-titre incomplet n’est publié.

Si la lecture se poursuit et que la vidéo remplit toujours les conditions, Whisper attend six heures entre deux tentatives sur un même fichier. Ce délai part du début de la dernière tentative et survit à un redémarrage de Remix. Il s’applique aussi à une erreur de décodage, à une erreur OpenRouter ou à l’expiration du traitement après quatre heures. Vérifiez le message d’erreur avant de réessayer. En cas de quota épuisé, attendez également son renouvellement. Relancez ensuite le même fichier pour reprendre la traduction. Si vous arrêtez la lecture ou si FFmpeg signale une réponse HTTP tronquée ou une connexion réinitialisée, une nouvelle lecture permet de reprendre sans attendre six heures. Remix ne publie pas de sous-titres partiels et ne réessaie pas en boucle sur le flux interrompu.

Remix conserve les répliques déjà traduites et leur minutage dans des fichiers privés sous `/config/whisper-fr`. Il relit l’audio pour vérifier que la source correspond avant de reprendre la traduction. Ces fichiers de progression sont supprimés à la fin du traitement ou lors d’un prochain lancement après sept jours d’inactivité. Rouvrez la vidéo pour charger les sous-titres terminés. La transcription et la traduction automatiques peuvent contenir des erreurs.

## Portail facultatif

Dans les associations JSON, reliez chaque identifiant Remix à un seul identifiant distant. Exemple Seerr avec {"7":{"Remote":12}}. Pour SeerrNG, activez NG et utilisez {"7":{"Remote":12,"Key":"sngc_EXEMPLE"}} avec une vraie clé personnelle de portée request et discover. Gardez ces données privées. Activez CREATE pour la création depuis /ether/me, même si ON est désactivé. Sans import, le portail masque l’ancien historique. Consultez le suivi dans Seerr. Une création de série reste non confirmée si les saisons relues ne correspondent pas aux saisons demandées. Actualisez le portail après tout changement de serveur ou de compte. Si l’envoi ou l’annulation reste sans confirmation, consultez vos demandes dans Seerr avant de réessayer pour éviter un doublon. Vérifiez le compte, ses permissions, ses quotas et ses droits 4K sur le serveur distant. Le suivi personnel est filtré par propriétaire. Les profils restreints ne disposent pas de ce parcours.

## Configuration Docker Compose

Extrait à intégrer au service existant. La console prime sur l'environnement. Fournir les secrets hors du dépôt.

```yaml
environment:
  PSE_REQUESTS_ON: "on"
  PSE_REQUESTS_URL: "http://seerr:5055"
  PSE_REQUESTS_KEY: "${SEERR_API_KEY}"
  PSE_REQUESTS_PUBLISH: "off"
  PSE_REQUESTS_SCANNER: "jellyfin"
  PSE_REQUESTS_JELLYFIN_SECRET: "${REMIX_JELLYFIN_SECRET}"
```

Toutes les variables commencent par PSE_REQUESTS_. Les interrupteurs sont désactivés par défaut.

| Suffixes | Effet |
| --- | --- |
| SCANNER | auto conserve Plex si une empreinte existe. off désactive les deux scanners. plex et jellyfin sélectionnent le protocole. |
| JELLYFIN_SECRET | Mot de passe technique dédié, 32 caractères minimum |
| PLEX_SHA256 | Empreinte du jeton du propriétaire Plex |
| ON, URL, KEY | Import, adresse de base, clé du serveur |
| MINUTES, BATCH | Intervalle de 5 minutes, 5 recherches maximum par cycle |
| MIN, PROVIDERS, HOURS | Hors index, 2 releases, 1 fournisseur, délai de 24 h |
| APPROVED, ADOPT, KEEP | Limiter aux demandes actives, inclure les échecs, conserver les absentes. Après synchronisation, une demande en attente retirée de Seerr reste visible sans bouton d’annulation uniquement si KEEP est activé et APPROVED désactivé. Par défaut, le portail la masque |
| PUBLISH, VOST, NOTIFY | Écrire les statuts, accepter la VOSTFR, notifier via title.available |
| NG, LINKS, CREATE | Exiger la clé personnelle, associer les comptes, autoriser la création |
| AUDIO_KEY | Clé dédiée à DroppedNeedle et BookOrbit. Vide par défaut |
| HOOK, DISPATCH | Secrets distincts d'au moins 32 caractères, différents de la clé API |

## Migration et retour arrière

Sauvegardez la configuration et la base avec un outil compatible SQLite. Laissez la publication coupée. Activez les deux imports, comparez les titres et cliquez sur "Simuler la reprise". Examinez les cas signalés puis utilisez "Importer les confirmations compatibles". Si la source SeerrCatalog, les demandes concernées ou leur classement changent entre les deux étapes, Remix refuse la reprise entière. Relancez la simulation et vérifiez les résultats. Seuls les films standard confirmés sans ambiguïté et sans validation native sont repris. Les séries et la 4K demandent une vérification. La reprise ne transfère aucun flux. Testez la lecture sans dépendre des sources importées avant de changer de mode.

Pour revenir en arrière, coupez la publication puis utilisez "Annuler la reprise" avant de changer de clé ou de seuil. Désactivez le connecteur, retirez les éventuels envois configurés et réactivez l'import historique. Les anciennes données restent présentes. Les collections gérées sont désactivées, la bibliothèque peut rester vide. Les statuts déjà publiés doivent être revus dans Seerr.

## Questions fréquentes

- Le bouton Demander reste visible ? Vérifiez le mode, le chemin de base, les sections sélectionnées et la fin du premier scan. Le réglage 4K de Seerr détermine si la disponibilité UHD est distinguée.
- Rien ne remonte ? Vérifiez l'adresse, les permissions, l'approbation et le dernier contrôle. Une pagination incohérente interrompt la synchronisation. Une erreur 429 retarde le prochain essai.
- Pourquoi une recherche attend-elle ? Les budgets, les lectures en cours et les dates de sortie peuvent la différer. Une recherche manuelle ne contourne pas l'index.
- Une confirmation garantit-elle la lecture ? Non. Vérifiez la source, le lecteur, les langues et les droits. Un NZB seul ne constitue pas un flux vidéo.
- Pourquoi la liste change-t-elle après une rotation de clé ? L'adresse, la clé et les paramètres de confiance délimitent un historique séparé. Resynchronisez les demandes. Chaque collection est limitée à 5 000 titres.
