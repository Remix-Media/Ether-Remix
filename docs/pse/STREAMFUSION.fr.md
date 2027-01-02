# StreamFusion Reborn auto-hébergé

Option de **Sources → StreamFusion Reborn**. Elle relie Remix à votre propre [StreamFusion Reborn](https://projetssd.github.io/ssdv2_docs/stream-fusion-reborn/installation/docker-compose-simple/#docker-compose-complet) : détection VF des listes et source de recherche directe par film, saison et épisode dans le gestionnaire d’indexeurs de Remix. Les autres sources restent disponibles et les candidats passent par les vérifications habituelles de lecture. Aide : [Discord](https://discord.gg/B6GuEWxH4t).

## Recommandé : l'API des torrents (StreamFusion 1.15.6 ou plus récent)

Remix interroge StreamFusion par son API au moment de lire, sans copier son catalogue et sans accès à sa base PostgreSQL.

1. Dans l'administration de StreamFusion (**Clés API → Lecture des torrents**), activez l'API, choisissez les langues, enregistrez et copiez la clé dédiée. Cochez les accès aux trackers privés ou aux torrents de provenance inconnue seulement si vous les voulez.
2. Dans Remix (**Sources → StreamFusion Reborn**), activez la source, renseignez l'adresse de l'API avec son préfixe, par exemple `http://stream-fusion:8080/api/torrents/v1` (nom du service à adapter, réseau Docker privé partagé, HTTPS pour un accès distant), puis la clé. La clé n'est jamais réaffichée ni écrite dans les journaux.
3. Options : « Inclure les trackers privés » et « Inclure les torrents de provenance inconnue » (désactivées par défaut ; chacune exige l'autorisation côté StreamFusion, sinon Remix se limite aux torrents publics).

Fonctionnement :

- **À la lecture**, Remix demande les candidats d'un film ou d'un épisode à StreamFusion en direct, par pages, sans plafond de 200 : les filtres de saison et d'épisode sont appliqués par le serveur avant la limite. Les candidats passent par les vérifications habituelles de lecture. Au-delà de dix pages, le résultat est signalé comme incomplet.
- **Pour les listes**, Remix conserve une ligne par titre avec les totaux, les langues et, si nécessaire, le nombre de versions qui passent les [filtres du catalogue](#filtres-du-catalogue). La synchronisation a lieu toutes les 3 heures par défaut (minimum 30 minutes). Elle réutilise les résumés si la révision et les filtres sont inchangés, sauf avec le critère de cache.
- Les langues de ces résumés sont FR, MULTi et VOSTFR. Un titre dont les seules langues demandées par vos filtres sont d'autres versions (VFQ, VFF, anglais…) n'est pas rendu visible par ce résumé.
- Si l'accès est refusé (clé retirée, option privée ou inconnue révoquée), si l'API est coupée ou si la source est désactivée, le résumé de cette source est effacé ; les autres sources ne sont pas touchées.
- Vos fournisseurs vérifient la disponibilité du fichier avant la lecture, même si le résumé du titre indique une présence en cache.
- Les fichiers Alkodiques ne passent pas par cette source : utilisez [Alkodiques par l'API](ALKODIQUES.fr.md).
- En quittant la méthode PostgreSQL, les releases déjà importées de la source `sfr-db` ne comptent plus et sont retirées par petits lots après la première synchronisation réussie.

### Filtres du catalogue

Avec "Lisible uniquement", Remix détecte la prise en charge des compteurs filtrés grâce au champ `filtres_titres` de `GET /etat`. Aucune nouvelle clé ni connexion PostgreSQL n’est nécessaire. Attendez la prochaine synchronisation après une mise à jour ou un changement de filtre.

Par exemple, avec `lang=fr,multi;min=1080;cached=1` et un seuil de deux, il faut deux versions distinctes en français ou MULTi, chacune en 1080p ou plus et en cache. Une même version remontée par plusieurs indexeurs ne compte qu’une fois. Remix respecte aussi la résolution maximale et les codecs H.264, HEVC et AV1. Une caractéristique inconnue ne satisfait pas le critère correspondant.

Même sans critère technique, `lang=fr,multi` peut nécessiter un décompte distinct. Une version FR et une autre MULTi atteignent ensemble le seuil de deux. Une seule version portant les deux étiquettes compte pour une. Avec une ancienne API, Remix garde le plus grand des deux compteurs pour éviter les doublons. Un titre disposant d’une version FR et d’une autre MULTi peut alors disparaître après la migration.

Ces compteurs filtrés concernent le mode simple. Si vous activez les profils de qualité, Remix cesse de demander et d’utiliser les sélections du mode simple. Les seuls totaux par langue ne permettent pas de vérifier les règles d’un profil. En mode simple, si vous autorisez les titres sous le seuil, une version unique entraîne le même avertissement de lecture incertaine que pour les autres sources.

Le critère `cached=1` repose sur des indications temporaires de StreamFusion. Remix les redemande à chaque cycle, même si la liste des titres n’a pas changé. À la première échéance, le compteur du titre cesse de servir jusqu’à son renouvellement. Le titre peut donc disparaître temporairement s’il ne dispose d’aucune autre source suffisante.

**Avant de quitter PostgreSQL**, vérifiez que l’API annonce `filtres_titres: true` si vous combinez plusieurs langues ou filtrez par résolution, codec ou cache. Une API plus ancienne reste compatible avec le filtre de langue et la recherche en direct. Ses totaux ne prouvent pas le respect des autres critères. Un titre disponible uniquement sur cette source peut alors disparaître de "Lisible uniquement" après la migration.

## Ancienne méthode : base PostgreSQL (obsolète)

La suite de ce guide décrit la lecture directe de la base PostgreSQL de StreamFusion. Elle est conservée pour la transition et sera retirée ; préférez l'API.

## Adapter le compose

1. Créez un compte en lecture seule (adaptez le conteneur, la base et le mot de passe) :

   ```bash
   docker exec -it sfr-stremio-postgres psql -U streamfusion -d streamfusion -c "CREATE ROLE remix_lecture LOGIN PASSWORD 'change-moi'; GRANT CONNECT ON DATABASE streamfusion TO remix_lecture; GRANT USAGE ON SCHEMA public TO remix_lecture; GRANT SELECT ON public.torrent_items TO remix_lecture;"
   ```

2. Ajoutez le réseau privé de StreamFusion au compose de Remix, puis recréez le conteneur. `docker network ls` donne le nom exact :

   ```yaml
   services:
     accent:
       networks:
         - stream-fusion_private

   networks:
     stream-fusion_private:
       external: true
   ```

   Gardez aussi les réseaux déjà présents. N'exposez jamais PostgreSQL sur Internet.

3. Dans la console, renseignez l'adresse, par exemple :

   ```text
   postgres://remix_lecture:change-moi@sfr-stremio-postgres:5432/streamfusion
   ```

## Fonctionnement

- Le premier import lit la base par lots et reprend après un redémarrage. Pour les torrents, les suivants ne lisent que les nouveautés, toutes les 6 heures par défaut (minimum 30 minutes).
- Seules les releases françaises, MULTi ou VOSTFR de titres présents au catalogue sont gardées. Une série est représentée par son premier épisode ou par un pack de la seule saison 1 (les packs multi-saisons ou partiels sont écartés). Les anciens packs sont repris en ajout seulement, par lots, sans réimport complet.
- Un titre arrivé au catalogue après l'import de ses releases, par exemple via Tendances, est rattrapé : à chaque passage, Remix cherche dans SFR les titres sans release importée, par lots de 500 et avec les mêmes filtres. Chaque passage interroge au plus 10 000 titres et s'arrête après 2 minutes de lecture. Un titre vérifié sans résultat n'est redemandé qu'après 30 jours. Les nouveautés SFR de ce titre arrivent entre-temps par l'import habituel.
- Le rattrapage fonctionne sans index sur `tmdb_id`, mais chaque lot parcourt alors toute la table. Le compte en lecture seule n'a rien à créer.
- Les trackers privés sont exclus par défaut.
- L'import s'interrompt pendant les lectures.

## Disponibilité et lecture

L’import ne suppose plus qu’une release est en cache chez AllDebrid. Si la table `debrid_cache` est accessible, Remix utilise uniquement ses indications par service encore valides (`expires_at`). Sans table ou droit de lecture, la disponibilité reste inconnue ; les métadonnées peuvent néanmoins être importées. Pour autoriser cette lecture, si la table existe :

```sql
GRANT SELECT ON public.debrid_cache TO remix_lecture;
```

Les anciennes indications AllDebrid supposées sont retirées à la migration. Les preuves expirées sont ignorées à la lecture des données et les compteurs du catalogue sont corrigés dans la minute. Les titres dont les preuves ont expiré sont relus par lots, au plus une fois toutes les six heures et dans le budget du rattrapage ; l’absence de preuve ne signifie pas que le torrent est indisponible.

Quand cette intégration est activée, **StreamFusion Reborn (base)** rejoint automatiquement les sources de recherche. La recherche utilise l’identifiant TMDB et filtre les saisons/épisodes avant de limiter les résultats. Pour un épisode, seuls les packs de la saison 1 de la base sont acceptés (les packs multi-saisons ou partiels sont écartés) ; pour un pack, seul le numéro du fichier (`E01`, `E02`…) désigne l’épisode lu, une vidéo unique sans numéro n’est jamais servie à la place. Les requêtes torrent sont bornées à quatre secondes et 200 lignes ; aucun appel de préchauffage à l’API StreamFusion n’est effectué. Les descripteurs bénéficient du cache de recherche de Remix, mais ne certifient pas une disponibilité debrid : celle-ci est revérifiée par les fournisseurs configurés avant lecture.

L’option trackers privés s’applique aussi à cette recherche. Les candidats sont des magnets par empreinte : un torrent privé absent du cache debrid peut nécessiter une source authentifiée supplémentaire pour être téléchargé par un client torrent.


## Fichiers Alkodiques déjà vérifiés

> **Recommandé : l'API.** Les Alkodiques se lisent désormais par l'API de StreamFusion, sans compte PostgreSQL ni droit sur `alko_integration` : voir [Alkodiques par l'API](ALKODIQUES.fr.md) (source *Alkodiques (API StreamFusion)*, tous les épisodes, copie locale tenue à jour par le journal des modifications). Quand elle est activée, la lecture PostgreSQL décrite ci-dessous est ignorée : mêmes fichiers, mêmes identifiants. Sans elle, ce qui suit reste valable.

Remix détecte les tables optionnelles `alko_integration.files` et `alko_integration.source_links`. Pour un compte PostgreSQL dédié, accordez uniquement ces lectures, après l’installation d’Alkodiques dans SFR :

```sql
GRANT USAGE ON SCHEMA alko_integration TO remix_lecture;
GRANT SELECT ON alko_integration.files, alko_integration.source_links TO remix_lecture;
```

Ces tables complètent les torrents ordinaires : les fichiers français, MULTi ou VOSTFR sont importés pour les titres déjà au catalogue (S01E01 pour les séries), puis recherchés par TMDB et épisode. Le catalogue Alkodiques est relu par lots à chaque cycle ; son indication de disponibilité expire après deux intervalles sans actualisation. Sans les tables ou les droits, l’intégration torrent continue de fonctionner.

À la lecture, un compte **AllDebrid activé dans Remix** débride directement le lien fichier `https://alldebrid.com/f/...`. Aucun magnet n’est ajouté, listé ou revérifié pour ce résultat, y compris au renouvellement du lien. Un lien supprimé échoue normalement et laisse les autres candidats disponibles ; il ne déclenche pas une conversion en magnet. Les limites de requêtes API AllDebrid restent applicables et les contrôles habituels du fichier restent actifs.

Les recherches lisent au maximum 200 torrents et 200 fichiers Alkodiques, dans le même délai de quatre secondes. Les liens privés restent côté serveur. Les filtres de trackers privés concernent les torrents ; les Alkodiques sont des fichiers déjà disponibles, sans téléchargement BitTorrent.

### Priorité des fichiers vérifiés (`resolver.verifiedFiles`)

Un fichier Alkodique ne coûte qu'un appel AllDebrid (`link/unlock`), sans magnet. Le réglage `resolver.verifiedFiles` de `config.json` (section `resolver`, modifiable par `PUT /api/config/resolver`) décide de sa place dans le classement :

- `first` (**défaut**, aussi pour une valeur vide ou inconnue) : un fichier vérifié passe devant toutes les autres sources, même de résolution supérieure, tant qu'il respecte les barrières dures : langue acceptée, résolution minimale et maximale du profil, règles à exiger ou à éviter, blocages, santé connue, débit du client. Il ne passe jamais devant s'il est hors profil. S'il échoue, le candidat suivant est essayé comme d'habitude ;
- `tie` : à rang de qualité égal (même position dans l'ordre de qualité du profil), un fichier vérifié passe devant ;
- `off` : classement inchangé.

Effet sur les menus de versions (**Play Version**) avec `alternativesPerResolution` : Auto et le créneau de la résolution du fichier deviennent des Alkodiques ; un créneau 4K explicitement choisi reste le 2160p. Les préchargements ne préparent pas de torrent devant un fichier vérifié : la lecture ouvre directement le fichier.


## Alkodiques uniquement à la lecture

La [configuration rapide](QUICK_SOURCES.fr.md) utilise les fichiers `sfr-alko:` vérifiés, via `sfr_alko.go` et `core.IsVerifiedFile`. Elle ne lit pas les torrents ordinaires, ne transforme aucun lien en magnet et ne recherche pas leur cache. Les tables Alkodiques restent facultatives : droits de lecture absents, source vide ou échec de lecture font passer à la source suivante, sans créer de droits PostgreSQL.
