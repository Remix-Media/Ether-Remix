# Catalogues de nouveautés RSS

Dans **Collections**, le bouton **Flux RSS** prépare une collection mixte, triée par ordre des sources (dates de publication RSS, les plus récentes en premier), actualisée chaque heure et limitée à 100 affiches. Vous pouvez aussi ajouter une source **Flux RSS** dans l’éditeur d’une collection existante.

1. Choisissez le nom affiché, par exemple « Quoi de neuf sur mes sites ».
2. Saisissez l’URL complète du RSS. Les paramètres d’authentification fournis par le site sont conservés. Le nom facultatif du flux sert à l’identifier dans la console.
3. Ajoutez d’autres sources RSS pour réunir plusieurs sites. Une seule affiche représente un film ou une série ; plusieurs releases et épisodes peuvent lui être associés.
4. Choisissez Films, Séries ou Mixte, le nombre d’affiches et la fréquence dans les réglages de la collection. Les RSS sont actualisés en arrière-plan, au minimum toutes les heures.
5. Dans **Utilisée sur**, activez **Afficher cette collection RSS sur l’accueil**, puis publiez. La ligne est ajoutée en tête une fois. **Recommandations** permet ensuite de la déplacer ou de la retirer ; les actualisations respectent ces choix.

## Découverte et lecture

Le RSS sert à repérer des œuvres. Les identifiants TMDB/IMDb/TVDB fournis par Newznab/Torznab sont utilisés en priorité ; sinon Remix essaie le titre extrait du nom de release et son année. Les entrées non identifiées sont signalées et ignorées. Les films sans identifiant ni année sont ignorés pour éviter les rapprochements trop incertains. Les numérotations complexes d’animés restent soumises aux protections habituelles.

La lecture cherche parmi les sources activées dans Remix, selon vos réglages. Un RSS Usenet n’impose donc pas une lecture Usenet. Les liens NZB, fichiers torrent et magnets reconnus sont des candidats supplémentaires : identité, épisode, langue et qualité sont vérifiés avant réutilisation. Un lien vers une page de présentation n’est pas traité comme un fichier NZB. Les packs de saison sont revérifiés pour l’épisode demandé. Désactiver ou supprimer la source empêche la réutilisation de ses références retenues.

Un titre annoncé ne garantit ni un NZB encore complet, ni un torrent disponible, ni un cache de débridage. Aucun média, NZB ou torrent n’est téléchargé pendant l’aperçu ou l’actualisation : ces opérations ne lisent que le RSS et les métadonnées. L’aperçu ne conserve pas de liens de lecture.

## Formats, limites et confidentialité

- RSS 2.0, notamment les extensions Newznab et Torznab. Une page HTML, un flux Atom ou une API JSON n’est pas un flux RSS pris en charge par cette fonction.
- Jusqu’à 25 sources dans une collection ; 100 releases par flux et par passe par défaut, 20 lors d’un aperçu. La collection reflète la fenêtre actuellement fournie par les flux, sans historique illimité.
- Les dates de publication du RSS ordonnent les nouveautés, pas les dates de sortie des films. Sans date, l’ordre du flux sert de secours.
- En cas d’échec d’un RSS, le dernier catalogue complet réussi est conservé. Un flux valide réellement vide peut vider sa sélection.
- Les URL sont chiffrées dans la base et ne sont pas réaffichées en clair dans l’éditeur après enregistrement. Pour changer une URL, saisissez la nouvelle. Les requêtes utilisent les règles de sortie réseau des indexeurs Remix.
- La collection et sa ligne utilisent les mécanismes existants de Remix. Leur présentation et leur position effective dépendent de l’application Plex, Jellyfin, Emby ou autre ; tous les clients ne rendent pas les lignes personnalisées de la même façon.
