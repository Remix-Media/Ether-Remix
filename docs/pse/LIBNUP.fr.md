# Libnup

Libnup est un fournisseur natif facultatif dans **Sources > Debrid**, désactivé par défaut. Un abonnement payant et une clé API Bearer avec le droit `full` permettent les ajouts. La clé suit le chiffrement et le masquage des autres comptes debrid.

Le panneau Libnup est réservé au propriétaire de Remix : stockage, quotas, téléchargements, envoi DDL et protection des fichiers. Les autres comptes ne peuvent pas accéder à ces informations ni effectuer ces actions.

## Le rôle des indexeurs

Prowlarr, Jackett et NZBHydra2 restent les sources des releases, `.torrent` et `.nzb`. Remix sélectionne une release, récupère son fichier auprès de l'instance ou de la source d'origine, puis envoie ce **payload** à Libnup avec `POST /add`. Libnup télécharge et conserve les fichiers distants ; il ne remplace aucun indexeur. Les URL d'indexeurs contenant leurs clés ne sont pas envoyées à Libnup. Un torrent privé peut néanmoins contenir des identifiants de tracker : son envoi depuis un indexeur natif est un choix explicite du compte Libnup activé. En mode streaming prioritaire, Remix refuse les fichiers torrent privés fournis par les plugins.

Les autres débrideurs conservent leur règle de cache pour les torrents privés. La priorité habituelle des comptes s'applique aux torrents. Usenet peut passer par Libnup sans compte NNTP local. Les magnets publics et les liens DDL sont également pris en charge ; l'envoi DDL est disponible dans le panneau du compte.

## Réglages du compte

- Activer indépendamment BitTorrent/Magnet, Usenet/NZB et DDL.
- Utiliser le bouton **Tester**, puis actualiser l'abonnement, son expiration, le stockage et les quotas.
- Configurer le proxy du compte pour l'API **et** les lectures. Un proxy explicite est prioritaire et ne comporte aucun repli direct.
- Choisir éventuellement **uniquement les fichiers déjà disponibles sur ce compte** : aucun ajout dans ce mode. `/check` concerne les torrents et liens de ce compte, jamais un cache global. Les NZB déjà suivis sont réutilisés par leur job ; aucun faux contrôle de cache NZB n'est effectué.

Les fichiers torrent sont bornés à 2 Mio, les NZB à 32 Mio. Les refus d'authentification, quotas, HTTP 507 `STORAGE_FULL`, queue pleine et délais `Retry-After` sont classés séparément. Une mutation n'est pas répétée aveuglément après une coupure réseau.

## Téléchargement et lecture

Sur un même compte, les livres SeerrNG et la lecture partagent une réservation Libnup par empreinte de torrent ou par contenu exact du NZB. Remix conserve l’identifiant accepté même si le lecteur se ferme, puis suit l’identifiant définitif du transfert. En mode streaming prioritaire, le passage du compte à `AvailableOnly` interdit tout nouvel ajout. Remix peut toujours lire un NZB déjà accepté et suivi sur le même compte, même après redémarrage et sans serveur NNTP.

Quand un livre passe sur Hydranos, la réservation du torrent bloque un second envoi à Libnup, même si vous désactivez la priorité au streaming ou si de la place se libère. Elle est levée à la fin de l’import, au début de la conversion ou quand un refus confirmé ramène la demande en attente de validation. Si un livre réutilise un transfert vidéo géré par Remix, celui-ci est protégé du nettoyage automatique pendant l’import. Avant de revenir à une ancienne version, terminez les imports et conservez les protections affichées. Une protection manuelle reste en place après l’import.

En mode streaming prioritaire, Remix réserve le titre ou l’épisode en base avant l’envoi à Libnup. La réservation survit à un redémarrage et empêche de lancer une autre édition en passant d’Usenet à BitTorrent ou inversement. Elle reste valable si vous désactivez la priorité au streaming. Pour reprendre le suivi après un changement de compte, rétablissez le compte et la clé d’origine. Remix la libère si le transfert échoue ou si Libnup fournit la liste des fichiers terminés. Si Libnup ne renvoie pas d’identifiant et que l’envoi reste incertain, vérifiez la file et l’historique du compte d’origine. Changer de clé ou de compte ne déclenche pas un nouvel envoi du même torrent ou du même fichier NZB. La protection s’applique aussi si vous lancez un autre épisode du même pack. Un refus confirmé libère la réservation.

Les anciennes tâches conservent leur réservation par source. Avant de choisir une autre édition après la mise à jour, vérifiez les transferts en cours. Relancez la lecture de la même édition pour rattacher une ancienne tâche en cours à son titre. Remix compare le protocole et les identifiants enregistrés de l’indexeur et de la release. Pour un torrent, il vérifie aussi son empreinte. Pour un ancien NZB sans empreinte enregistrée, Remix vérifie aussi la clé d’origine si l’identifiant et les liens n’ont pas changé. Si l’indexeur a renouvelé ces références et que la tâche n’est rattachée à aucun titre, Remix ne peut pas garantir qu’il s’agit du même fichier. Vérifiez alors l’historique Libnup avant de relancer la lecture.

Pour le repli vidéo sur Hydranos via VPN1, Remix conserve aussi une réservation en base avant l’envoi. Si plusieurs clients ont le même torrent en cours, Remix vérifie la catégorie et le moteur effectif de chaque transfert. Il ne retient qu’un client où l’empreinte correspond à une seule copie, sur VPN1. La clé Hydranos doit permettre de lire `GET /api/torrents/{hash}/limits` pour voir toutes les copies. Il ne lance pas de deuxième téléchargement. Une confirmation rend la réservation valable six heures. Si l’annulation intervient avant la connexion, Remix libère la réservation. Après un envoi sans confirmation, elle reste active même après un redémarrage et bloque un second envoi à Libnup ou à un autre client torrent, y compris si vous désactivez la priorité au streaming. Relancez la lecture avec le même serveur, la même clé et la même catégorie pour vérifier le transfert d’origine. Une coupure juste avant l’envoi et une réponse perdue peuvent laisser la même réservation sans confirmation. Elle n’expire pas automatiquement. Si le client ne retrouve pas le torrent, vérifiez la file et l’historique Hydranos avant toute intervention manuelle.

Avec `PSE_STREAM_FIRST=on`, le contrôle d’espace avant un nouveau torrent ne déclenche aucun nettoyage FIFO. Si le repli configuré ne peut pas prendre le relais, libérez de la place manuellement. Les règles de suppression après lecture restent distinctes.

La base locale garde l'identité du compte, de la release, du média ciblé et du job. Les états `queued`, `downloading`, `processing`, `completed` et `failed`, la progression, la vitesse, l'ETA disponible et le code d'erreur figurent dans le panneau. Le suivi reprend après redémarrage, accepte le changement initial d'identifiant d'un job et associe directement le fichier terminé à la cible sauvegardée. Une réservation unique évite plusieurs envois concurrents du même contenu sur un compte. Si l'acceptation d'un POST est incertaine, le job reste à rapprocher du compte et aucun nouvel envoi automatique n'a lieu.

Trois modes sont proposés :

1. **API native**, par défaut : `/dl` délivre les octets originaux avec une URL signée et son expiration. Le moteur Range/seek existant renouvelle les liens.
2. **Stremio** : ajouter le manifeste personnel comme source Stremio dans Sources > Indexeurs, puis renseigner l'identifiant de cette source dans le compte Libnup. Le manifeste reste chiffré par le mécanisme existant des sources.
3. **Hybride** : essayer l'API native, puis Stremio si la génération native échoue.

Le manifeste réel doit déclarer `stream`, le type `movie` et le préfixe `libnup:`. Le parcours du compte utilise `libnup:<identifiant de l'élément>` ; il ne suppose pas la présence d'un catalogue général de films ou de séries. Seul un flux original identifiant le **même fichier**, de la même taille après contrôle, est accepté. Les liens Stremio sont résolus à nouveau lors d'un renouvellement. Une ambiguïté ou une ressource absente fait échouer le repli.

La lecture réutilise le moteur partagé avec Plex, Jellyfin, Emby et Stremio. Activité > Historique et En cours conservent la source et affichent Libnup, le protocole et le mode de lecture. Une lecture technique Range/seek ou un décodage FFmpeg ne constitue pas à lui seul une validation de chaque application cliente.

## Conservation

**Usenet** : conserver (par défaut), ou supprimer après visionnage complet confirmé.

**BitTorrent** : conserver et laisser Libnup seeder (par défaut), supprimer après visionnage complet confirmé, ou supprimer les plus anciens si un **nouveau torrent** manque d'espace. Cette dernière option s’applique hors mode streaming prioritaire. L’ordre est FIFO, "premier entré, premier sorti". La marge libre est exprimée en Go décimaux.

La confirmation du visionnage nécessite une durée mesurée, au moins 98 % de temps effectivement regardé et de progression, sans changement de release. Une ouverture, un seek, une lecture interrompue, une durée estimée ou un historique importé ne suffisent pas.

La suppression reste limitée aux éléments à **un seul fichier** dont l'ajout par Remix est identifié. Si Libnup remplace l’identifiant initial du transfert, Remix conserve le fichier car il peut avoir été présent sur le compte avant l’ajout. Sont conservés : contenus préexistants, éléments protégés/épinglés, lectures actives, téléchargements actifs, packs et contenus d'un autre compte. Les suppressions sont désactivées en cluster tant qu'une exclusion distribuée atomique n'est pas disponible. Aucun contenu ajouté hors Remix n'est supprimé.

Une demande de livre peut réutiliser un transfert vidéo. Remix le protège du nettoyage FIFO et de la suppression après lecture jusqu’à la fin de l’import ou au démarrage de la conversion. Les nouvelles demandes de livres respectent aussi les pauses du compte, notamment après un refus d’authentification ou un dépassement de quota.

Le nettoyage FIFO inventorie les jobs suivis, trie par date d'ajout, relit le stockage réel et s'arrête dès que l'espace requis et la marge sont disponibles. Une taille inconnue ne justifie aucune suppression. Le journal conserve date, motif, protocole, média et taille libérée, sans clé ni URL signée. Il est consultable dans le panneau du compte.

## Visuels et validation

Ces captures montrent les vrais composants avec des **données fictives**, pas des téléchargements réussis sur un compte réel :

![Configuration, stockage et téléchargements](visuals/libnup-configuration.png)

![Modes de lecture et conservation](visuals/libnup-conservation.png)

[Vue mobile](visuals/libnup-mobile.png). Reproduction : lancer Vite en mode mock et ouvrir `/ether/libnup-preview.html`. Cette entrée de documentation n'est pas importée par l'application de production.

Les tests Go sans accès externe couvrent l'API, les uploads, l'isolation, la déduplication persistante, le renouvellement et les protections de conservation. Les tests réels facultatifs utilisent le tag `libnup_live` et les chemins privés fournis par l'opérateur. Aucun accès n'est inclus dans le dépôt. Le script [de validation Fish](../../scripts/libnup-validation.fish) exige un proxy explicite et une liste de releases autorisées ; la sélection seule n'envoie aucun fichier. Les suppressions restent sur `keep` pendant ces essais.

Le harnais accepte aussi `LIBNUP_TEST_PROTOCOL=torrent` ou `nzb`, `LIBNUP_TEST_QUERY`, et le couple `LIBNUP_TEST_TORRENT_INDEXER` (identifiant Prowlarr) / `LIBNUP_TEST_TORRENT_SOURCE` (nom). Cela permet de reprendre seulement les essais manquants avec une autre source explicitement autorisée, sans soumettre à nouveau les NZB validés.

Références : [API officielle](https://libnup.com/api), [OpenAPI](https://api.libnup.com/openapi.json), [streaming](https://libnup.com/features/streaming).
