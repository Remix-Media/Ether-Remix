# Assistant de configuration Remix

## Accueil de Remix

Ouvrez **Remix → Accueil** à l’adresse `/ether/remix/accueil`. L’assistant est en **bêta** dans l’image habituelle. [Donnez votre avis sur GitHub](https://github.com/Remix-Media/Ether-Remix/issues/new) en précisant l’usage, l’étape, le résultat attendu et ce que vous voyez. Retirez les clés, adresses privées, identifiants et liens de manifestes des messages et captures.

1. **Mes contenus**. Choisissez films, séries, animés, musique, livres audio ou télévision. Remix ne fournit pas d’abonnement ni de catalogue de fichiers prêt à lire.
2. **Mes habitudes**. Combinez streaming, téléchargement et fichiers existants pour chaque contenu. Par exemple, regardez vos films à la demande et conservez vos albums sur le NAS. "Je ne sais pas quoi choisir" complète les lignes encore vides. La TV utilise un parcours dédié.
3. **Mes accès**. En mode guidé, examinez les conseils de chaque usage. Sélectionnez les accès reconnus à réutiliser. La détection couvre une partie des fournisseurs et réglages activés. Avec TorBox seul, choisissez aussi une source de recherche. Pour un dossier partagé, vérifiez le chemin sur l’hôte et le volume Docker. Si vous utilisez [Seerr ou SeerrNG](REQUESTS.fr.md), ouvrez "Gérer les demandes". Le mode expert donne accès au catalogue complet. Les choix hors usage sont conservés et exclus du plan guidé.
4. **Mes réglages**. Choisissez vos lecteurs, vérifiez la langue audio et les sous-titres séparément et gardez les bibliothèques actuelles ou examinez les modèles.
5. **Mes connexions**. Ouvrez les étapes de la fiche puis "Configurer". Chaque éditeur enregistre ses propres changements dans un nouvel onglet. De retour dans l’assistant, marquez vos vérifications manuellement. Un fournisseur activé peut encore rencontrer une erreur de lecture. Le mode expert du parcours et les options avancées d’un éditeur ouvert depuis ce parcours ne changent pas le menu général.
6. **Premier essai**. Testez les usages avec votre appareil, revenez aux points à corriger et imprimez le bilan si nécessaire. Le questionnaire ne change aucun droit et ne lance pas de transfert.

Les réponses et vérifications restent dans ce navigateur pour le nom de serveur et le compte d’administration. Sans stockage local, gardez la page ouverte. Les coches sont un historique personnel. Rouvrir un éditeur via "Configurer" remet la vérification correspondante en attente. Après un changement effectué ailleurs, reprenez la fiche depuis "Premier essai". "Recommencer" efface le parcours local et laisse les réglages enregistrés dans leurs éditeurs en place.

## Assistant classique

Dans **Autres options**, ouvrez l’assistant classique pour les réglages groupés avec aperçu et confirmation. Les liens `/ether/remix/assistant?step=…` restent valables. Les sections suivantes décrivent ce parcours et son API.

Les anciennes images Docker `beta` restent des instantanés. Pour poursuivre les mises à jour d’une ancienne instance BETA, utilisez `ghcr.io/remix-media/ether-remix:latest` dans Dockge-Enhanced en conservant les volumes après sauvegarde à froid de `/config`. Deux instances ne doivent jamais écrire dans la même base.

## Le parcours

1. **Contenus** : films, séries, animés, musique. Ces intentions orientent les propositions ; décocher un contenu ne supprime ni ne masque une bibliothèque existante.
2. **Langues et disponibilité** : distinguer catalogue français, marqueurs de releases, critères de lecture et sous-titres. Les sections VO/VOSTFR et SubMaker renvoient aux éditeurs de règles ; elles ne sont pas créées automatiquement.
3. **Découverte** : catalogue, JukeBox, catalogues Stremio/Xperience, SeerrCatalog, StreamFusion Reborn, RSS Catalog et annonces pre ; pour la musique, playlists programmées, AudioMuse et Digarr. Les services musicaux externes ont leurs propres prérequis : AudioMuse demande des morceaux locaux déjà analysés ; Digarr demande un jeton personnel en lecture seule par spectateur. Découvrir un titre ne garantit pas une source de lecture.
4. **Usages** : lecture à la demande, téléchargement ou fichiers existants, cumulables. Les permissions de téléchargement ne sont jamais activées simplement en cochant un usage.
5. **Connexions** : présenter les fournisseurs pertinents avec prérequis et limites. Les liens ouvrent un nouvel onglet pour configurer et tester les services. L’assistant ne conserve pas leurs secrets et ne considère pas un lien ouvert comme une connexion réussie.
6. **Bibliothèques et accueil** : intentions Plex/Plexamp, Jellyfin/Infuse, Emby, Stremio, Nuvio, Subsonic et autres applications ; accès aux recommandations et aux exclusions des derniers ajouts Jellyfin/Emby, configuration JukeBox et éditeur de bibliothèques existants. Ces éditeurs ont leur propre enregistrement immédiat. Les bibliothèques à thème restent partagées entre les protocoles ; le choix de client ne crée pas de visibilité par client.
   Pour Stremio, configurez le lien personnel HTTPS (catalogues ou fichiers seuls, affichage et quotas de versions par qualité). Pour Nuvio, liez le compte dans le profil du spectateur, **Connexion et appareils → Accès et appareils → Connecter des applications → Nuvio**, puis activez « Lecture », « Catalogues » ou les deux. La synchronisation reprise/historique est distincte des addons utilisés comme sources. Les liens déjà installés ne changent pas automatiquement. Certains éditeurs avancés demandent le mode **Expert**.
7. **Affiches** : accès aux fournisseurs, cartes de navigation et durée du cache. Les affiches des collections restent un chantier distinct ; aucun style nouveau n’est généré automatiquement.
8. **Examiner et appliquer** : comparer les valeurs globales, lire les avertissements, puis confirmer le lot. Les connexions, créations de collections et modifications déjà enregistrées dans d’autres éditeurs ne font pas partie de ce lot.

Les intentions non sensibles sont mémorisées dans ce navigateur. Les modifications globales non appliquées et le retour du dernier lot sont limités à la session du composant ; recharger la page les perd. Le retour prépare un nouvel aperçu, qui doit lui aussi être confirmé. Les diagnostics et un essai de lecture restent nécessaires.

## Chevauchements identifiés

| Options | Relation réelle |
|---|---|
| Langues et qualité / Lecture → Qualité | Deux accès au même éditeur, pas deux configurations. |
| Catalogue français / disponibilité | Filtres cumulés. Sortie en France et audio français sont différents. |
| Profils / critères simples | Les profils remplacent les critères simples ; le seuil minimum reste actif. Les préférences audio du lecteur s’ajoutent. |
| Règles globales / type / bibliothèque / collection | Portées distinctes : une règle locale ne doit pas être interprétée comme une préférence globale. Vérifier le mode de remplacement des règles. |
| VO, sous-titres et audio FR obligatoire | SubMaker ne rend pas compatible une release rejetée pour sa langue audio. Une traduction en attente n’est pas encore disponible. |
| PRE / catalogue lisible | Une annonce reste indexée. Elle ne confirme ni le cache ni la disponibilité d’un fichier. |
| RSS pre / addon RSS Catalog | Les premiers importent des annonces de releases ; le second fournit des listes de découverte. Ils ne sont pas interchangeables. |
| SeerrCatalog / connexion et partage Seerr | Plusieurs rôles distincts ; ne pas les supprimer comme doublons sans vérifier leurs usages. |
| Ordre rapide / priorités avancées | L’ordre rapide concerne certaines sources vidéo ; il ne représente pas tous les chemins locaux ou musicaux. |

## API commune et périmètre livré

Les routes authentifiées `GET /ether/api/pse/setup`, `POST /ether/api/pse/setup/preview` et `POST /ether/api/pse/setup/apply` lisent l’état public, calculent un aperçu puis appliquent un lot validé. Le client transmet `revision`, `values`, puis le `plan` de l’aperçu. Une révision périmée ou un plan différent produit un conflit, sans écriture. `null` restaure l’héritage de la variable d’environnement ; les réglages hors lot sont préservés.

Le périmètre est volontairement borné : `PSE_FRENCH`, `PSE_FRENCH_RELEASES`, `PSE_PLAYABLE`, `PSE_PLAYABLE_MIN`, `PSE_PLAYABLE_SINGLE`, `PSE_PLAYABLE_PENDING`, `PSE_INDEXER`, `PSE_INDEXER_PASSIVE`, `PSE_PREDB`, `PSE_LIBRARY_SORT`, `PSE_POSTER_REFRESH_HOURS`. Aucun secret, manifeste, réglage réseau, activation de fournisseur ou permission de téléchargement n’est accepté.

Cette API est une base pour de futurs outils MCP. Aucun connecteur Claude, ChatGPT ou Codex n’est livré ici. Il reste à définir les permissions spécifiques, la gestion des secrets, les brouillons durables, la planification des bibliothèques et les règles par contenu/client. Les comptes et offres des fournisseurs d’IA seront à vérifier lors de cette intégration.

## Choisir comment indexer les releases

Dans **Remix → Accueil → Mes réglages**, ce choix apparaît pour les vidéos à regarder en ligne ou à télécharger. Les fichiers déjà stockés, la musique et les livres audio suivent leurs propres parcours. L’assistant conserve les choix par usage dans le navigateur. Les réglages d’indexation s’appliquent au serveur entier.

1. Cliquez sur **Compter les titres du catalogue**. Le calcul lit le catalogue navigable avant les filtres de bibliothèque et les références Alkodiques retenues. Il compte chaque titre une fois. Les animés peuvent aussi apparaître dans les films ou les séries. Une série avec un épisode référencé peut être incomplète. Les épisodes manquants sont comptés uniquement si l’inventaire hors spéciaux est fiable. Une couverture inconnue ne vaut ni zéro ni 100 %.
2. En cas de doute, choisissez **Imports seuls**. Les Alkodiques utilisent la clé de lecture de StreamFusion Reborn pour importer leurs références. AllDebrid sert à lire ces liens. Les PRE annoncent des sorties sans fournir de fichiers. Un abonnement à un débrideur seul nécessite une source de recherche compatible au moment de la lecture.
3. Pour compléter les manques, choisissez **Compléter les manques**. La veille examine les PRE et les références Alkodiques, puis les données RSS conservées et enfin les indexeurs Prowlarr autorisés. Elle s’arrête après deux noms distincts. Une demande de fichier poursuit la recherche si elle ne dispose que d’annonces. Les demandes 4K exigent des résultats UHD. L’indexeur peut commencer une série par son premier épisode.
4. Cliquez sur **Ouvrir les réglages d’indexation**, puis **Préparer ces réglages** dans le nouvel onglet. Le mode passif arrête aussi la recherche automatique dans cette proposition. Le mode par étapes prépare une sélection vide. Cochez individuellement les indexeurs souhaités, vérifiez les types, la cadence et les exclusions puis enregistrez. Les animés partagent les catégories films et séries. Aucun profil de bibliothèque ni droit de transfert ne change.
5. Revenez dans l’assistant pour relire l’état enregistré. Consultez **Statistiques → Recherches** et les compteurs avant de tester. La lecture, les tests explicites et les services tiers peuvent effectuer leurs propres appels. Réglez séparément **Lecture → Priorités**, les replis et l’autorisation des téléchargements.

## Quotas Prowlarr

Dans **Sources → Indexeurs**, resynchronisez Prowlarr pour récupérer les limites déclarées par chaque indexeur. Un test ou une recherche réelle peut consommer du quota. La synchronisation lit la configuration.

- Recherches et relèves RSS partagent une fenêtre glissante de 1 h ou 24 h. Les grabs, qui récupèrent le torrent ou le NZB, ont un compteur distinct. Les limites locales de Remix restent calculées par jour UTC. Une limite locale illimitée ne supprime pas le plafond distant. Les autres applications du compte restent invisibles à ces compteurs.
- La part de fond vaut au plus 5 % de la limite la plus stricte, arrondie vers le bas. Avec 200 recherches par jour, cela fait au plus 10. Avec 10 par heure, aucune recherche de fond. Une limite de recherche ou une fenêtre inconnue bloque le fond. Le plafond quotidien d’indexation reste applicable sans multiplication des limites horaires.
- Par étapes, une sélection vide ou `__none__` laisse les étapes locales actives sans lancer de recherche ni de relève Prowlarr. La lecture du stock RSS est locale. La relève des flux configurés est une opération distincte. Un flux de collection qui pointe vers le même indexeur Prowlarr partage ses quotas et ses pauses, y compris lors de la récupération d’un NZB. La recherche classique peut utiliser des addons connectés à vos comptes.
- Une réponse HTTP 429 impose une pause. La recherche musicale emprunte les mêmes compteurs, uniquement sur les sources Torznab actives. Un échec ne déclenche pas de recherche globale Prowlarr.

## Indexation passive

Activez "Indexation passive sans débrideur" dans l’assistant ou dans Indexation (`PSE_INDEXER_PASSIVE=on`, désactivée par défaut). Le réglage suspend la recherche automatique par titre, les sondes de disponibilité et la veille des indexeurs classiques. Les préférences précédentes restent enregistrées et reprennent à la désactivation. L’index existant est conservé.

- Les imports configurés de StreamFusion, des Alkodiques et des annonces PRE publiques ou privées (RSS ou API) continuent. Une annonce seule ne fournit aucun lien. Le catalogue RSS de découverte garde son rôle distinct.
- Dans Sources > Indexeurs, choisissez "Ajouter AIOSources". Dans Connexions > Torznab de l’instance, créez un accès sans contrôle de cache débrideur. Copiez séparément la clé et l’URL complète se terminant par `/public/torznab/api` ou `/torznab/{id}/api`. Vérifiez que la veille des nouveautés est activée et inclut cette connexion. Chaque relève passive se limite à la première page, ce qui peut laisser passer des sorties sur un catalogue très actif. Les anciennes connexions Torznab génériques restent exclues de la veille passive.
- Remix peut réutiliser ses propres résultats en cache. Il ne consulte pas directement la base de Prowlarr. Une recherche Prowlarr ou Jackett peut contacter les trackers, même sans mot-clé.
- Dans Sources > Stremio, [StremioFR](https://stremiofr.me/) permet de choisir une instance. Un manifeste Stremio et une connexion Torznab ont des rôles différents. Réservez les addons utilisant un compte débrideur à la lecture.

La lecture et les tests explicites peuvent émettre des requêtes. Les traitements autonomes des services externes restent sous leur contrôle. Vérifiez leurs réglages et n’utilisez que des flux de confiance.

## Configurer les sources

1. Dans Sources, ajoutez les connexions dont vous disposez : « Où chercher » (Stremio, Alkodiques, StreamFusion Reborn, indexeurs) et « Qui lit » (débrideurs, Usenet).
2. Dans Indexation, sélectionnez les imports et le mode d’indexation.
3. Dans Lecture > Priorités, choisissez un profil et ajustez l’ordre. Enregistrez pour appliquer.

"Alkodiques, Usenet, torrents, BitTorrent" essaie les Alkodiques, Usenet, les torrents (StreamFusion Reborn et indexeurs, lus par votre débrideur), le client BitTorrent puis Seedstrem. "Sans débrideur" conserve Usenet, le client et Seedstrem. "Alkodiques puis torrents" utilise les Alkodiques, puis les torrents lus par votre débrideur. "Stremio uniquement" utilise les addons hors instance Seedstrem réservée. Chaque addon reste responsable de ses propres appels.

Les profils ne lancent aucune mise en file sur le client BitTorrent sans cocher l’autorisation. Un ajout accepté arrête les essais. Les anciens parcours rapides gardent le secours Stremio tant que vous ne modifiez pas la sélection. Désactivez la configuration rapide pour retrouver les priorités avancées.
