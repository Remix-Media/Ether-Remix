# Catalogues de nouveautés RSS

Dans **Catalogues RSS**, cliquez sur **Créer**. Un catalogue accepte plusieurs flux, un nom libre et des destinations cumulables. Il est actualisé chaque heure par défaut et limité à 100 affiches, triées par date de publication RSS décroissante.

1. Choisissez le nom affiché, par exemple « Dernières releases ».
2. Saisissez les URL complètes des flux ; vous pouvez leur donner un libellé. Les paramètres d’authentification fournis par les sites sont conservés.
3. Choisissez Films, Séries ou Films + Séries. Les œuvres sont dédupliquées entre les flux.
4. Activez les destinations souhaitées : **Accueil**, **Films — Recommandations**, **Séries — Recommandations**. Pour créer des bibliothèques séparées, renseignez leurs noms : « Dernières releases — Films » et « Dernières releases — Séries », par exemple. Les mêmes flux alimentent les deux ; chaque bibliothèque ne contient que son type de contenu.
5. Réglez la limite d’affiches et la fréquence, puis **Enregistrer**. Les lignes sont proposées en tête une fois ; **Recommandations** permet ensuite de les déplacer ou de les retirer sans qu’une actualisation annule vos choix.

La page défile indépendamment de la console. **Tester les flux RSS**, **Enregistrer** et **Fermer** restent accessibles dans la barre du bas, même avec plusieurs sources.

Avant d’enregistrer, utilisez **Tester ce flux** sous une URL ou **Tester les flux RSS** pour toutes les sources. Chaque flux affiche son propre résultat : erreur d’accès ou de format, nombre de titres identifiés dans l’aperçu, exemples de titres et avertissements. Le test examine au maximum 20 releases par flux ; un résultat vide ne signifie pas que le flux est inaccessible. Il ne crée ni catalogue ni bibliothèque et ne télécharge aucun média ou fichier NZB/torrent. Les URL déjà enregistrées sont testables sans les ressaisir. Modifier le formulaire efface les résultats devenus obsolètes.

Vous pouvez renommer une bibliothèque sans changer son identifiant. Vider son nom ou désactiver le catalogue la masque ; la réactiver conserve son identifiant. Supprimer le catalogue masque ses bibliothèques gérées et retire ses lignes gérées, sans supprimer les médias. La visibilité des bibliothèques peut également être administrée dans Bibliothèques. Le catalogue n’apparaît pas dans les collections des applications et sa gestion ne nécessite pas l’éditeur de collections. La source RSS reste disponible dans cet éditeur pour les usages avancés.

## Découverte et lecture

Le RSS sert à repérer des œuvres. Les identifiants TMDB/IMDb/TVDB fournis par Newznab/Torznab sont utilisés en priorité ; sinon Remix essaie le titre extrait du nom de release et son année. Les entrées non identifiées sont signalées et ignorées. Les films sans identifiant ni année sont ignorés pour éviter les rapprochements trop incertains. Les numérotations complexes d’animés restent soumises aux protections habituelles.

La lecture cherche parmi les sources activées dans Remix, selon vos réglages. Un RSS Usenet n’impose donc pas une lecture Usenet. Les liens NZB, fichiers torrent et magnets reconnus sont des candidats supplémentaires : identité, épisode, langue et qualité sont vérifiés avant réutilisation. Un lien vers une page de présentation n’est pas traité comme un fichier NZB. Les packs de saison sont revérifiés pour l’épisode demandé. Désactiver ou supprimer la source empêche la réutilisation de ses références retenues.

Un titre annoncé ne garantit ni un NZB encore complet, ni un torrent disponible, ni un cache de débridage. Aucun média, NZB ou torrent n’est téléchargé pendant l’aperçu ou l’actualisation : ces opérations ne lisent que le RSS et les métadonnées. L’aperçu ne conserve pas de liens de lecture.

## Formats, limites et confidentialité

- RSS 2.0, notamment les extensions Newznab et Torznab. Une page HTML, un flux Atom ou une API JSON n’est pas un flux RSS pris en charge par cette fonction.
- Jusqu’à 25 sources dans une collection ; 100 releases par flux et par passe par défaut, 20 lors d’un aperçu. La collection reflète la fenêtre actuellement fournie par les flux, sans historique illimité.
- Les dates de publication du RSS ordonnent les nouveautés, pas les dates de sortie des films. Sans date, l’ordre du flux sert de secours.
- En cas d’échec d’un RSS, le dernier catalogue complet réussi est conservé. Un flux valide réellement vide peut vider sa sélection.
- Les URL sont chiffrées dans la base et ne sont pas réaffichées en clair dans l’éditeur après enregistrement. Pour changer une URL, saisissez la nouvelle. Sans choix personnalisé, les requêtes utilisent les règles de sortie réseau des indexeurs Remix.
- La collection et sa ligne utilisent les mécanismes existants de Remix. Leur présentation et leur position effective dépendent de l’application Plex, Jellyfin, Emby ou autre ; tous les clients ne rendent pas les lignes personnalisées de la même façon.

## API compatibles

La page est accessible dans **Remix → Catalogues RSS** et **Bibliothèque → Catalogues RSS**, en mode simple comme en mode expert. Les deux accès ouvrent les mêmes catalogues.

Une API Newznab/Torznab peut servir directement de flux : collez son URL complète de recherche avec ses paramètres et sa clé, si elle renvoie du XML RSS 2.0. Aucun adaptateur propre à un site n’est nécessaire. Une réponse JSON, HTML ou une erreur API ne constitue pas un flux compatible. Utilisez **Tester ce flux** avant d’enregistrer.

## Proxy par flux

Dans chaque source, **Proxy pour ce flux RSS** propose :

- **Utiliser le réglage global des indexeurs** : comportement par défaut, conservé pour les catalogues existants.
- **Aucun proxy — connexion directe** : ignore le proxy global pour ce flux et utilise la connexion du serveur.
- **Proxy HTTP, HTTPS ou SOCKS5** : renseignez l’adresse du proxy, puis ses identifiants `utilisateur:mot de passe` s’il en exige. Les adresses `socks5h://` sont aussi acceptées.
- **Relais MediaFlow** : renseignez l’adresse de votre relais et son mot de passe API. Ce réglage RSS est indépendant du relais AllDebrid et des réglages Pre.

Un catalogue peut regrouper des flux utilisant des sorties différentes. Le test et les actualisations utilisent le réglage de chaque flux. Les liens NZB retenus conservent aussi cette sortie ; changer le réglage invalide les anciennes références de cette source jusqu’à sa prochaine actualisation. Les autres sources de lecture gardent leurs propres réglages.

Un proxy ou un relais indisponible provoque un échec, jamais une tentative directe. Les proxys personnalisés acceptent uniquement des destinations de flux publiques ; le proxy ou le relais peut être hébergé sur votre réseau local. Les redirections du relais MediaFlow ne sont pas suivies directement par Remix.

Adresse et identifiants du proxy sont chiffrés dans la base et masqués après enregistrement. Vous pouvez tester ou renommer un catalogue sans les ressaisir. Remplacer l’adresse d’un proxy enregistré demande de ressaisir ses identifiants ; changer de mode efface les anciens champs du formulaire.

Pour utiliser le proxy Gluetun global, ouvrez **Système → Général → Comment Ether rejoint Internet** (`/ether/server`), activez **Faire passer les sources par un proxy** et cochez **Indexeurs et sites intégrés**. Pour un choix propre au flux, configurez directement son proxy ci-dessus avant le test ou l’enregistrement. Aucun proxy ou VPN n’est installé automatiquement.
