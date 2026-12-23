# Relier Seerr ou SeerrNG à Remix

[English](REQUESTS.en.md) · [Intégration historique SeerrCatalog](SEERRCATALOG.fr.md)

Pour une demande approuvée, Remix consulte son index puis interroge ses sources seulement si le contenu manque. Saisir un titre dans la recherche TMDB de Seerr ne transmet aucune demande. Le connecteur est facultatif et désactivé par défaut.

## Démarrage

1. Configurez les sources de Remix et vérifiez qu'elles répondent. Dans Sources > Gestion des demandes, indiquez l'adresse de base de Seerr ou de SeerrNG, sans /api/v1, et la clé API du serveur. Utilisez un nom de service accessible depuis Remix, ou HTTPS. Les redirections et les adresses de boucle locale sont refusées.
2. Enregistrez puis cliquez sur Tester. La clé doit permettre de lire les utilisateurs et les demandes. Activez "Importer les demandes" puis "Synchroniser". Actualisez le suivi. Aucune association utilisateur n'est nécessaire pour une demande faite dans Seerr.
3. Demandez un film déjà indexé, puis un titre absent. Après approbation, vérifiez l'origine "Index Remix" du premier et le compteur de recherches du second. Les titres disponibles rejoignent la bibliothèque mixte "Demandes", créée au premier résultat. Les clients Plex distinguent films et séries. Contrôlez les utilisateurs autorisés dans les réglages de la bibliothèque, partagée par défaut.
4. Si Remix doit gérer les statuts, assurez-vous qu'aucun autre service ne les écrit et désactivez l'import SeerrCatalog. Activez "Publier les disponibilités dans Seerr ou SeerrNG". Cette action est globale. Autorisez séparément la VOSTFR si elle suffit. Remix relit la demande avant et après écriture. Aucun déclassement distant automatique.

## Disponibilité dans la recherche avant toute demande

Cette option s'adresse aux instances Seerr et SeerrNG configurées avec Plex. Le scanner lit une vue technique du seul index de Remix. Les films et séries indexés peuvent alors afficher leur badge dans la recherche. Un titre absent reste demandable. La frappe dans la recherche ne sollicite jamais les indexeurs de Remix.

1. Vérifiez que le compte propriétaire du scanner possède un jeton Plex valide. Calculez localement l'empreinte du jeton exact envoyé par cette instance. Voici un exemple Bash qui masque la saisie et évite de placer la valeur dans la commande.

```bash
read -rs -p "Jeton Plex du scanner " plex_token
printf '\n'
printf '%s' "$plex_token" | sha256sum
unset plex_token
```

2. Dans Sources > Gestion des demandes, activez l'import et renseignez "Index Remix pour Seerr et SeerrNG" avec les 64 caractères hexadécimaux, sans le tiret final de sha256sum. Enregistrez puis actualisez le suivi jusqu'à "Prêt pour le scan Plex". Le suivi affiche le nombre de titres et de sections. Laissez le champ vide pour désactiver la vue. Une rotation du jeton impose de recalculer l'empreinte.
3. Dans les réglages du serveur multimédia de Seerr, indiquez l'hôte et le port principal Plex de Remix, sans chemin supplémentaire. Utilisez HTTPS sur un réseau de confiance, le scanner envoie son jeton Plex dans un en-tête. Synchronisez la liste des bibliothèques, activez les sections "Index Remix" puis lancez un scan complet. Conservez les scans des ajouts récents. Vérifiez un titre connu et un titre absent dans la recherche. La 4K distincte dépend également de la configuration 4K de Seerr.
4. Si Seerr utilise déjà Jellyfin, Emby ou un autre Plex, ne remplacez pas son serveur sans avoir testé sur une instance isolée. Cette vue ne fournit ni lecture ni authentification Plex, et le connecteur ne bascule pas le serveur à votre place.

L'option est indépendante de PUBLISH. Un scan de bibliothèque peut modifier les disponibilités globales de Seerr, même pendant l'import SeerrCatalog. Activez-la seulement si tous les titres de cet index peuvent être signalés au serveur. Une seule empreinte est acceptée. Seuls les clients Seerr et SeerrNG présentant le bon jeton voient ces sections. Elles n'ajoutent aucun titre à la bibliothèque "Demandes". La variable équivalente est PSE_REQUESTS_PLEX_SHA256.

Remix prépare au plus 80 clés par lot initial, puis avance dans l'index des dates de dernière observation avec un curseur persistant. Il espace les lots de 500 ms et attend 15 secondes au repos. Les mises à jour sans changement de disponibilité ni de métadonnées conservent la date précédente. Un contrôle différé par lots de 20 réévalue les suppressions et expirations à partir de 24 h. Le scan récent ne retire pas les anciens badges distants. Vérifiez les règles de réconciliation du serveur avant tout nettoyage.

Une section contient au plus 50 000 titres. Si le nombre de sections augmente, resynchronisez les bibliothèques dans Seerr et activez les nouvelles. Les clients testés demandent au plus 500 ajouts récents par section. En cas de dépassement signalé dans le suivi, lancez un scan complet de rattrapage. Pour revenir en arrière, désactivez les sections dans Seerr, rétablissez sa configuration précédente puis effacez l'empreinte dans Remix. Les badges déjà enregistrés restent gérés par Seerr.

## Choisir un mode

| Mode | Comportement |
| --- | --- |
| Remix seul ou SeerrCatalog seul | Laisser le connecteur désactivé. Les collections historiques restent indépendantes. |
| Connecteur seul | Lecture des demandes, vérification, bibliothèque et publication facultative. |
| Les deux | Union sans doublon par type et identifiant TMDB dans "Demandes". Les anciennes collections restent accessibles. Publication native bloquée pendant l'import historique. |

Un résultat positif récent d'une source active dans pse_releases suffit. Une fiche TMDB, une tentative vide ou un statut importé ne prouvent rien. Les demandes 4K nécessitent une preuve UHD. Chaque épisode diffusé des saisons demandées est vérifié séparément. Une série en cours ou incomplète peut rester partielle. Les dates inconnues ou futures ne valident pas un épisode.

Hors index, Remix réutilise les références en cache puis ses indexeurs. Il faut normalement deux releases distinctes, de qualité identifiée et compatibles VF ou VOSTFR. Un seul résultat entraîne un contrôle à J+1 puis J+3 si le résultat reste unique, puis quotidiennement. Une VOSTFR trouvée par recherche reste suivie pour la VF. Les titres sous-titrés rejoignent aussi VOSTFR. Une langue inconnue sur un titre indexé ne vaut pas VF. Les règles de lecture de chaque spectateur restent applicables. Un résultat d'index n'est pas un test de lecture.

## Côté Seerr et SeerrNG

Le contrôle périodique suffit. Pour le déclencher plus tôt, envoyer un POST à /api/integrations/seerr/v1/events avec Authorization: Bearer suivi du secret. Si l'émetteur ne sait pas définir cet en-tête, conserver la synchronisation périodique. Le contenu du message est ignoré et les réveils sont espacés de 30 secondes.

SeerrNG peut classer une demande en échec si aucun service ne reçoit son envoi. Pour conserver ce circuit, définir une clé dédiée DISPATCH puis déclarer le serveur Remix dans les réglages Radarr et Sonarr. Utiliser respectivement les chemins de base /api/integrations/seerr/dispatch/radarr et /api/integrations/seerr/dispatch/sonarr, la même clé dédiée pour les deux, le profil Remix et la racine virtuelle /requests. Le client ajoute /api/v3. Commencer par une instance de test, sans remplacer de serveur existant. Ce récepteur limité enregistre le suivi standard et les saisons. Il ne simule ni fichiers ni scan Jellyfin. Sonarr suppose une correspondance TVDB. Pour retraiter un ancien échec, vérifier sa cause avant d'activer ADOPT.

## Portail facultatif

Dans les associations JSON, reliez chaque identifiant Remix à un seul identifiant distant. Exemple Seerr avec {"7":{"Remote":12}}. Pour SeerrNG, activez NG et utilisez {"7":{"Remote":12,"Key":"sngc_EXEMPLE"}} avec une vraie clé personnelle de portée request et discover. Gardez ces données privées. Activez CREATE pour la création depuis /ether/me. Vérifiez le compte, ses permissions, ses quotas et ses droits 4K sur le serveur distant. Le suivi personnel est filtré par propriétaire. Les profils restreints ne disposent pas de ce parcours.

## Configuration Docker Compose

Extrait à intégrer au service existant. La console prime sur l'environnement. Fournir les secrets hors du dépôt.

```yaml
environment:
  PSE_REQUESTS_ON: "on"
  PSE_REQUESTS_URL: "http://seerr:5055"
  PSE_REQUESTS_KEY: "${SEERR_API_KEY}"
  PSE_REQUESTS_PUBLISH: "off"
```

Toutes les variables commencent par PSE_REQUESTS_. Les interrupteurs sont désactivés par défaut.

| Suffixes | Effet |
| --- | --- |
| ON, URL, KEY | Import, adresse de base, clé du serveur |
| MINUTES, BATCH | Intervalle de 5 minutes, 5 recherches maximum par cycle |
| MIN, PROVIDERS, HOURS | Hors index, 2 releases, 1 fournisseur, délai de 24 h |
| APPROVED, ADOPT, KEEP | Limiter aux demandes actives, inclure les échecs, conserver les absentes |
| PUBLISH, VOST, NOTIFY | Écrire les statuts, accepter la VOSTFR, notifier via title.available |
| NG, LINKS, CREATE | Exiger la clé personnelle, associer les comptes, autoriser la création |
| HOOK, DISPATCH | Secrets distincts d'au moins 32 caractères, différents de la clé API |

## Migration et retour arrière

Sauvegardez la configuration et la base avec un outil compatible SQLite. Laissez la publication coupée. Activez les deux imports, comparez les titres et cliquez sur "Simuler la reprise". Examinez les cas signalés puis utilisez "Importer les confirmations compatibles". Seuls les films standard confirmés sans ambiguïté et sans validation native sont repris. Les séries et la 4K demandent une vérification. La reprise ne transfère aucun flux. Testez la lecture sans dépendre des sources importées avant de changer de mode.

Pour revenir en arrière, coupez la publication puis utilisez "Annuler la reprise" avant de changer de clé ou de seuil. Désactivez le connecteur, retirez les éventuels envois configurés et réactivez l'import historique. Les anciennes données restent présentes. Les collections gérées sont désactivées, la bibliothèque peut rester vide. Les statuts déjà publiés doivent être revus dans Seerr.

## Questions fréquentes

- Rien ne remonte ? Vérifiez l'adresse, les permissions, l'approbation et le dernier contrôle. Une pagination incohérente interrompt la synchronisation. Une erreur 429 retarde le prochain essai.
- Pourquoi une recherche attend-elle ? Les budgets, les lectures en cours et les dates de sortie peuvent la différer. Une recherche manuelle ne contourne pas l'index.
- Une confirmation garantit-elle la lecture ? Non. Vérifiez la source, le lecteur, les langues et les droits. Un NZB seul ne constitue pas un flux vidéo.
- Pourquoi la liste change-t-elle après une rotation de clé ? L'adresse, la clé et les paramètres de confiance délimitent un historique séparé. Resynchronisez les demandes. Chaque collection est limitée à 5 000 titres.
