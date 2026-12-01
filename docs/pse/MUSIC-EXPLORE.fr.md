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

## Lecture d’une discographie dans Feishin

Le bouton de lecture d’un artiste récupère les morceaux de ses albums avant de remplacer la file. Remix réutilise maintenant le cache d’artistes et d’albums pour Subsonic comme pour Plex et Jellyfin, et regroupe les demandes simultanées identiques. Les titres déjà inclus dans une fiche album Deezer complète évitent une seconde requête.

Les appels à l’API publique Deezer sont espacés au niveau du processus Remix, y compris les imports et l’explorateur. Une réponse de quota déclenche une pause d’une minute, avec une erreur explicite plutôt qu’une relance en boucle. D’autres applications utilisant la même adresse IP peuvent néanmoins consommer ce quota. Fermer la notification d’attente de Feishin annule la demande côté client ; réessayez après la pause.
