# Animés : métadonnées et correspondances

Dans **Contenus → Animes**, "Correspondances détaillées" active les règles explicites Anime-Lists. L'option est désactivée par défaut (`PSE_ANIME_EPISODE_MAPPINGS=off`). En mode Expert, saisir un identifiant TMDB de série, une saison et un épisode permet de consulter les identifiants complémentaires, sans rechercher de release ni télécharger de contenu.

## Ce qui existe déjà

Ether utilise Fribb, Anime-Lists et anime-offline-database pour les identifiants AniDB, AniList, MyAnimeList et Kitsu, les titres alternatifs, les décalages et les cours. Les résumés, affiches et traductions restent fournis par le catalogue configuré. Les profils VF/VFF/VFQ/MULTi/VOSTFR, les budgets des sources et le mode lisible uniquement restent applicables.

## Apport des règles détaillées

Le moteur conserve désormais les listes de correspondances du XML déjà téléchargé. Il distingue les coordonnées TMDB, TVDB et AniDB, traite les plages finies et les paires explicites, et vérifie l'unicité dans les deux sens. Les identifiants canoniques et historiques ne changent pas. Une règle ambiguë, une fusion ou une découpe d'épisode ne produit pas de correspondance exploitable. Les spéciaux AniDB ne sont pas convertis en épisodes ordinaires : le contrat numérique des addons ne représente pas leurs préfixes S/C/T/O.

Les règles alimentent les identifiants des addons Stremio et la conversion de coordonnées utilisée par le moteur Newznab/Torznab (Prowlarr, Jackett, NZBHydra2). Elles n'ajoutent pas de source ni de budget de recherche. Le premier épisode peut aussi bénéficier d'une conversion explicite lorsque l'option est active. Sans règle détaillée pour la saison demandée, le comportement Ether existant est conservé. Lorsqu'une saison est couverte mais l'épisode reste ambigu ou absent, aucun décalage approximatif ne remplace cette absence.

## Cache et confidentialité

Le cache existant reste valable 24 heures, avec téléchargement mutualisé, délai maximal de 90 secondes, taille bornée et reprise après une heure en cas d'échec. Les données déjà utilisables restent le repli en cas d'indisponibilité. Les téléchargements utilisent le routage de métadonnées et les protections réseau Ether. Aucun appel direct à l'API AniDB ou AniList, aucune clé supplémentaire ni conteneur ne sont nécessaires.

Ouvrir cette section ne télécharge rien. Le diagnostic peut charger ou actualiser un cache expiré. Un ancien cache disque sans règles détaillées reste lisible et acquiert les règles lors de son expiration normale ; aucune réindexation générale n'est déclenchée. Le compteur montre les entrées XML chargées en mémoire, pas un taux de réussite. Désactiver l'option rétablit immédiatement le chemin existant et conserve le cache partagé.

## Sources et limites

- [Anime-Lists](https://github.com/Anime-Lists/anime-lists) : règles communautaires, consommées à l'exécution ; le jeu de données n'est pas redistribué dans Remix. Les erreurs ou retards de catalogue restent possibles.
- [Fribb](https://github.com/Fribb/anime-lists) et [anime-offline-database](https://github.com/manami-project/anime-offline-database) : sources déjà utilisées pour les identifiants et titres. Le dépôt manami est archivé ; cette évolution ne remplace pas les sources historiques.
- [HAMA](https://github.com/ZeroQI/Hama.bundle) et [Absolute Series Scanner](https://github.com/ZeroQI/Absolute-Series-Scanner) : étudiés pour leurs conventions ; aucun agent Plex, scanner Python ou code de ces projets n'est installé ou copié.
- [AniDB](https://anidb.net/) et [AniList](https://docs.anilist.co/) : pas de nouvelle intégration API ; leurs quotas ne sont pas sollicités par cette option.

Les métadonnées décrivent une œuvre, une correspondance identifie un épisode et une source fournit sa disponibilité : un diagnostic positif ne garantit jamais une lecture. Les OVA, films associés et alias continuent de dépendre de l'identification existante ; aucune fusion arbitraire n'est ajoutée.

## Validation reproductible

Les tests unitaires couvrent les coordonnées distinctes, plages et paires, ambiguïtés, spéciaux, cache disque et retour au comportement désactivé. L'audit facultatif du vrai XML utilise `REMIX_ANIME_XML_AUDIT=/chemin/anime-list-full.xml go test ./internal/animemap -run TestPSERealAnimeLists -v`. Il examine One Piece, Naruto, Shippuden, Bleach, Dragon Ball, Pokémon, Conan, L'Attaque des Titans et Monogatari. Il vérifie le contenu du jeu de données, pas la lecture d'un fichier ni l'exactitude de chaque catalogue distant. Les autres tests du moteur restent indispensables pour les alias, langues, priorités et quotas.

Interface réelle : options et diagnostic One Piece, instance de validation isolée.

![Options](../assets/screenshots/anime-options.jpg)

![One Piece](../assets/screenshots/anime-mappings.jpg)
