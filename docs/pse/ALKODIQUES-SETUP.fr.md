# Première installation avec Alkodiques, en images

Ce guide mène une installation neuve d'Ether-Remix jusqu'aux films et séries lus depuis votre StreamFusion avec AllDebrid, sans indexeur.

> Captures faites sur la version `0.2.37-remix.191.1` avec des **clés fictives** : les réponses « connexion réussie » et la progression de l'import y sont simulées. Les chiffres affichés sont des exemples.

## Avant de commencer

| Il vous faut | Où le trouver |
| --- | --- |
| Un compte **AllDebrid** actif et sa clé API | [Clés API AllDebrid](https://alldebrid.com/apikeys) |
| Un **StreamFusion Reborn** récent, avec `SFR_ALKO_ENABLED=true` | [Installation de StreamFusion](STREAMFUSION.fr.md) |
| La **clé de lecture** de StreamFusion | Administration de StreamFusion, page `/admin/api-keys#alko` |
| Une **clé API TMDB** (gratuite) | [Réglages TMDB](https://www.themoviedb.org/settings/api) |

Remix et StreamFusion doivent partager un réseau Docker ([étape 2 de « Adapter le compose »](STREAMFUSION.fr.md#adapter-le-compose)).

Ouvrez la page `/ether/setup` de votre serveur Remix.

## 1. Langue

Le français est proposé. En le gardant, les fiches, la région, l'audio et les sous-titres sont aussi réglés en français.

![Choix de la langue](assets/alkodiques-setup/01-langue.png)

## 2. Applications

Activez les applications utilisées chez vous (Plex dans cet exemple), puis **Enregistrer et continuer**.

![Choix des applications](assets/alkodiques-setup/02-applications.png)

## 3. Compte

Si vous avez choisi Plex, vous pouvez vous connecter à plex.tv tout de suite ou choisir **Connecter Plex plus tard**.

![Connexion Plex](assets/alkodiques-setup/03-plex.png)

Avec « plus tard », créez le compte propriétaire d'Ether : nom d'utilisateur et mot de passe d'au moins 12 caractères.

![Compte propriétaire](assets/alkodiques-setup/04-compte.png)

## 4. Sources : choisir Alkodiques

1. Cliquez sur la carte **Alkodiques**.
2. Collez la **clé API AllDebrid**.
3. **Proxy du compte** : laissez-le désactivé, sauf si vous en utilisez un.
4. **Adresse de StreamFusion** : gardez `http://stream-fusion:8080` si les deux services partagent un réseau Docker.
5. Collez la **clé de lecture StreamFusion**.
6. Cliquez sur **Tester**. AllDebrid et StreamFusion doivent tous les deux réussir pour continuer.

![Carte Alkodiques testée](assets/alkodiques-setup/05-alkodiques.png)

## 5. Résumé

Les étapes Indexeurs, Cache et Catalogue sont remplacées par cet écran.

1. Saisissez votre **clé API TMDB**, puis cliquez sur **Tester**. Sans test réussi, **Terminer la configuration** reste grisé.
2. Vérifiez le dossier et la taille du cache.
3. Cliquez sur **Terminer la configuration**.

![Résumé avec la clé TMDB testée](assets/alkodiques-setup/06-resume.png)

## 6. Terminer

La console est utilisable tout de suite. Le bandeau du bas suit la première synchronisation ; les titres arrivent au fur et à mesure. Le premier remplissage peut être long.

![Fin de la configuration](assets/alkodiques-setup/07-fin.png)

Si vous avez remis Plex à plus tard, utilisez **Connecter Plex**.

## 7. Suivre et modifier

Ouvrez **Remix → Sources**, puis **Alkodiques (API StreamFusion)** : état de la synchronisation, test de connexion et réglages.

Ce qui est réglé automatiquement, et modifiable ensuite :

- Films et Séries limités aux Alkodiques, recherche comprise ;
- fichiers FR, MULTi et VOSTFR seulement si le français est choisi ;
- recherche automatique de releases désactivée.

## En cas de problème

| Ce que vous voyez | À vérifier |
| --- | --- |
| Le test StreamFusion échoue | L'adresse, le réseau Docker commun et la clé de lecture |
| « API absente » | StreamFusion trop ancien ou `SFR_ALKO_ENABLED` non activé |
| Le test AllDebrid échoue | La clé API et, le cas échéant, le proxy du compte |
| « Terminer la configuration » grisé | La clé TMDB n'a pas été testée |
| « Synchronisation interrompue » | **Remix → Sources → Alkodiques** |

Pour aller plus loin : [fonctionnement détaillé d'Alkodiques](ALKODIQUES.fr.md).
