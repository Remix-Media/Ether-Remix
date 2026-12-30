# Remix-Media et Docker

Les installations existantes peuvent conserver `ghcr.io/aerya/ether-remix:latest`. Le [miroir de compatibilité](https://github.com/Aerya/remix-docker-mirror) copie les publications de `ghcr.io/remix-media/ether-remix:latest` toutes les 30 minutes environ, selon la disponibilité de GitHub Actions. Il peut aussi être lancé manuellement. Les versions historiques restent à leur ancienne adresse.

Pour changer volontairement, remplacez seulement la ligne `image:` dans Dockge-Enhanced par `ghcr.io/remix-media/ether-remix:latest`, puis récupérez l’image et recréez le conteneur. Conservez exactement les volumes, variables, ports et chemins actuels ; aucune réinstallation ni suppression de données.

Le transfert GitHub conserve les redirections des anciennes URL du code, mais GHCR ne redirige pas les images. Le miroir copie les manifestes amd64 et arm64 sans reconstruire l’image. Une panne du miroir retarde les mises à jour de l’ancienne adresse, sans retirer l’image existante.

## Sauvegardes PostgreSQL

Sur les anciennes versions de Remix, une sauvegarde PostgreSQL pouvait omettre les réglages, les demandes et d’autres données propres à Remix. Cette omission concernait les exports. Les données présentes dans la base active restent disponibles.

Après la mise à jour, si le serveur PostgreSQL a déjà produit une sauvegarde et que la planification est active, Remix prévoit une nouvelle sauvegarde au prochain créneau de maintenance. Une lecture en cours peut la reporter. Aucune intervention n’est nécessaire. Remix réutilise la destination et les options configurées. Il garde les anciennes copies pendant cette opération et réessaie en cas d’échec. La limite de conservation habituelle s’applique de nouveau à la sauvegarde suivante.

- Si la planification est désactivée, elle le reste. Pour disposer d’une copie à jour, créez une sauvegarde à la demande depuis la page des sauvegardes. Une copie réussie avant le créneau de maintenance satisfait aussi cette demande.
- Avant une restauration, Remix signale l’absence des tables `pse_settings`, `pse_requests` ou `pse_request_events` si les migrations de l’archive indiquent qu’elles devraient y figurer. Une table présente peut être vide. Ce contrôle ne peut donc pas détecter les lignes déjà perdues avant la sauvegarde. Privilégiez une archive plus récente si vous en disposez. Vous pouvez toujours récupérer les données présentes dans l’ancienne archive.
- Les sauvegardes SQLite conservent leur fonctionnement habituel. Gardez une copie indépendante de la base et de la configuration avant une mise à niveau pour pouvoir revenir à l’ancienne version.

## Migrer depuis Ether

1. Sauvegardez Ether, puis arrêtez son conteneur et copiez le volume `/config` complet (base et fichiers de configuration).
2. Dans Dockge-Enhanced, remplacez l'image Ether par `ghcr.io/remix-media/ether-remix:latest`, en conservant volumes, variables, ports et chemins.
3. Démarrez Remix et laissez les migrations se terminer. La configuration existante, notamment les chaînes IPTV saisies manuellement, est conservée ; il n'est pas nécessaire de repartir de zéro.

Les migrations des plugins prennent en charge les numéros différents entre Ether et Remix : les colonnes déjà présentes sont conservées et les réglages propres à Remix sont ajoutés. Cela corrige le blocage `duplicate column name: failure_json` lors du démarrage ou de la restauration d'une sauvegarde Ether. Ne supprimez pas la base et ne modifiez pas manuellement `schema_migrations`.

Une migration propre à Remix vérifie également `collections_members.origins_json`, même si Ether a déjà enregistré les numéros de migration des collections. Si la colonne manque, elle est ajoutée automatiquement et les empreintes de construction sont invalidées pour permettre une reconstruction normale. Les membres, leur ordre, leurs droits et les réglages des collections sont conservés. Les collections déjà compatibles ne sont pas modifiées. Les provenances locales inconnues restent protégées jusqu’à la reconstruction.

Les erreurs de personnalisation indiquent désormais l’étape en échec, la durée écoulée et le délai maximal. Un timeout de personnalisation reste à diagnostiquer séparément avec ces logs ; la réparation du schéma ne garantit pas sa résolution.

Les pages importées depuis Ether 0.3.32 adaptent les rangées `picked-by-ether` aux sources de Remix pour permettre la création du Jukebox et l’enregistrement des pages. Les rangées standard retrouvent leur source ; les emplacements automatiques ajoutés manuellement utilisent le Top 10 personnalisé. Les identifiants, réglages de visibilité et variantes utilisateur sont conservés. Une simple lecture ne réécrit pas le document enregistré.

Les listes de tendances utilisées par la personnalisation respectent le délai par source (10 secondes par défaut). Une liste en échec est ignorée jusqu’à la prochaine reconstruction, même si plusieurs rangées demandent des tailles différentes. Les candidats locaux restent utilisables. Le message `personalize: catalogue list timed out` identifie la liste concernée ; les autres causes de timeout restent à diagnostiquer.

Pour revenir à Ether, arrêtez Remix et restaurez la copie complète prise avant migration, puis remettez l'image Ether correspondante. Ne démarrez pas Ether sur la base déjà migrée par Remix.
