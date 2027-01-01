# Explorer la musique

Ouvrez **Contenus → Musique → Explorer la musique**. Cette page parcourt le catalogue public Deezer sans utiliser votre historique d’écoute :

- **Genres et tendances** : albums des classements Deezer, tous styles ou un genre précis.
- **Nouveautés** : sélection de sorties du fournisseur. Si Deezer ne renvoie aucun album, la page le signale et propose une recherche de playlists de nouveautés, dont le contenu dépend de leurs auteurs.
- **Pays** : albums présents dans les tops Deezer proposés (France, Monde, États-Unis, Royaume-Uni, Belgique, Canada, Allemagne, Espagne, Italie, Brésil, Pays-Bas, Nigeria). Le pays correspond aux écoutes, pas à l’origine des artistes.
- **Rechercher** : recherche libre d’albums, notamment par nom d’artiste.
- **Surprenez-moi** : choisit un autre genre au hasard, indépendamment de vos goûts. Ce n’est pas un tirage uniforme parmi toute la musique du monde.

Les sélections arrivent par pages de 24 éléments. **Charger la suite** apparaît seulement si Deezer fournit une suite ; les doublons d’albums sont retirés à l’affichage. Le parcours est borné à 1 008 éléments par sélection, et les tops peuvent s’arrêter bien avant. Il ne s’agit pas d’un inventaire exhaustif. Les résultats sont gardés dix minutes en mémoire.

Cliquez sur une pochette pour consulter les titres. Choisissez le spectateur, puis **Créer une playlist de cette sélection**. Actualisez les playlists de Feishin, Plex/Plexamp ou Jellyfin pour la retrouver. Pour une playlist de nouveautés, l’aperçu et l’enregistrement sont limités aux 100 premiers éléments ; la page signale cette limite. La copie est personnelle et n’est pas synchronisée avec la playlist d’origine. Les imports et programmations existants restent dans **Playlists et accès**.

Cette page enregistre des références au catalogue, sans télécharger de fichier audio. La lecture dépend des sources audio déjà configurées ; la présence d’un album ne garantit pas sa disponibilité à la lecture.

## Fiche artiste dans Plex

Dans **Musique**, les titres populaires et la radio **Dans le même esprit** ont chacun leur file de lecture. La radio peut inclure d’autres artistes. Les recommandations changent avec la fiche consultée.

Pour le catalogue Deezer, les albums restent dans la liste principale. Les singles et EP, albums live, compilations et remixes apparaissent dans des rangées distinctes si le client les affiche. Sans album ordinaire, toutes les sorties restent ensemble. La recherche permet aussi de retrouver les sorties sur un client sans rangées.

Deezer identifie les singles et EP. Pour les albums, Remix consulte MusicBrainz via le lien exact vers la fiche Deezer et garde le résultat 24 h. Après six secondes d’attente ou en cas d’erreur, Remix utilise les indications de Deezer et le titre. Il conserve ce classement pendant deux minutes pour que les rangées restent cohérentes.

La rangée **Playlists** propose jusqu’à 20 listes publiques Deezer en lecture seule. Ouvrir une liste charge ses 200 premiers titres au maximum. Remix écarte les titres indisponibles et garde la liste en mémoire pendant une heure, sans l’importer dans vos playlists. La lecture dépend des sources audio configurées.

## Lecture d’une discographie dans Feishin

Le bouton de lecture d’un artiste récupère les morceaux de ses albums avant de remplacer la file. Remix réutilise maintenant le cache d’artistes et d’albums pour Subsonic comme pour Plex et Jellyfin, et regroupe les demandes simultanées identiques. Les titres déjà inclus dans une fiche album Deezer complète évitent une seconde requête.

Les appels à l’API publique Deezer sont espacés au niveau du processus Remix, y compris les imports et l’explorateur. Une réponse de quota déclenche une pause d’une minute, avec une erreur explicite plutôt qu’une relance en boucle. D’autres applications utilisant la même adresse IP peuvent néanmoins consommer ce quota. Fermer la notification d’attente de Feishin annule la demande côté client ; réessayez après la pause.
