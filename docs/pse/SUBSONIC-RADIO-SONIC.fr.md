# Radio Internet et similarité Sonic dans les clients Subsonic

Connectez Naviamp ou un autre client compatible à l'adresse HTTPS de Remix, avec un accès musical créé pour le spectateur dans **Applications** ou **Contenus > Musique**. Choisissez **Subsonic/OpenSubsonic générique**, sans authentification native Navidrome. La vérification TLS du client reste activée.

## Stations radio

Le client peut lister, créer, modifier et supprimer ses stations via `getInternetRadioStations`, `createInternetRadioStation`, `updateInternetRadioStation` et `deleteInternetRadioStation`, sous `/rest/`, avec ou sans suffixe `.view`. XML, JSON et authentification musicale existante sont conservés.

Chaque station contient un nom (120 caractères au plus), une URL de flux HTTP(S) et éventuellement une page d'accueil HTTP(S). Les identifiants intégrés à une URL et les fragments sont refusés. Les stations sont persistantes, limitées à 200 par spectateur et isolées entre spectateurs ; les accès musicaux d'un même spectateur retrouvent les mêmes stations. La suppression ou fusion d'un spectateur suit le cycle normal de ses données.

Les URL sont enregistrées, jamais téléchargées ni relayées par Remix. Le client ouvre le flux directement : il doit pouvoir joindre la station et prendre en charge son format. Une station radio est indépendante des radios générées à partir de morceaux similaires.

## AudioMuse et Sonic facultatifs

Réutilisez la configuration [AudioMuse](MUSIC-FLOWS.fr.md#audiomuse-facultatif) : `PSE_AUDIOMUSE_URL`, `PSE_AUDIOMUSE_TOKEN` si nécessaire et `PSE_AUDIOMUSE_SERVER`. AudioMuse doit avoir analysé les morceaux locaux de cette instance Remix et conserver leurs identifiants OpenSubsonic `tr-…`. Remix ne lance aucune analyse, n'installe aucun service et ne récupère pas automatiquement les morceaux du catalogue distant.

Deux méthodes OpenSubsonic sont exposées :

- `getSonicSimilarTracks` : `id` requis, `count` de 0 à 100 (10 par défaut ; valeurs supérieures plafonnées). Résultats classés par similarité décroissante, sans le morceau de départ ni doublons. Les distances AudioMuse sont normalisées par sa distance maximale au morceau de départ : `1 - distance / max_distance`, entre 0 et 1.
- `findSonicPath` : `startSongId` et `endSongId` requis, `count` de 2 à 50 (25 par défaut ; 1 accepté pour un même départ et une même arrivée). Le chemin AudioMuse conserve son ordre et ses deux extrémités. Le premier score vaut 1 ; les suivants sont calculés depuis les vecteurs audio réels, par similarité angulaire avec le morceau précédent. Un chemin incomplet, privé, dupliqué ou sans vecteurs exploitables est refusé.

Les réponses contiennent un tableau `sonicMatch` à la racine Subsonic, avec `entry` et `similarity`. Les morceaux du catalogue distant et iBroadcast restent hors du périmètre AudioMuse actuel. Les identifiants, artistes et titres doivent correspondre aux morceaux locaux accessibles au spectateur ; les autorisations sont revérifiées après les appels externes.

L'extension `sonicSimilarity` version 1 n'est annoncée qu'après une sonde réussie de similarité **et** de chemin pour deux morceaux locaux accessibles. La sonde examine au plus trois morceaux de départ, avec un délai total de trois secondes ; elle peut donc ne pas détecter une bibliothèque seulement partiellement analysée. Une erreur laisse l'extension absente et ne désactive pas la bibliothèque, les paroles ou la lecture normale. Réactualisez les capacités ou reconnectez le client après correction de la configuration/analyse.

L'adaptateur appelle uniquement les API de lecture AudioMuse `/api/similar_tracks`, `/api/max_distance` et `/api/find_path`. Les appels métier sont bornés à dix secondes et les réponses à 4 Mio ; aucune redirection n'est suivie. Jetons, URL privées, erreurs internes et vecteurs ne sont jamais renvoyés au client. Les scores ne sont pas remplacés par des estimations fondées sur le genre ou le rang.

Les contrats JSON/XML, les limites, les refus et l'isolation sont vérifiés par des tests avec un service AudioMuse simulé. Le résultat musical dépend de l'analyse AudioMuse et de sa couverture réelle. L'édition de listes intelligentes natives Navidrome est indépendante et n'est pas ajoutée par ces méthodes.

Références : [extension Sonic](https://opensubsonic.github.io/docs/extensions/sonicsimilarity/), [similarité AudioMuse](https://github.com/NeptuneHub/AudioMuse-AI/blob/main/app_ivf.py), [chemins AudioMuse](https://github.com/NeptuneHub/AudioMuse-AI/blob/main/app_path.py).

## Portraits dans les clients Subsonic

Remix conserve les champs `id`, `coverArt` et `artistImageUrl` des artistes. `getCoverArt` accepte aussi bien l’identifiant du portrait (`p-...`) que l’identifiant de l’artiste (`ar-...`), utilisé notamment par Naviamp. Les deux formes renvoient le même portrait à la taille demandée. Un artiste absent, inaccessible ou sans portrait renvoie une erreur 404 ; les droits sont revérifiés pour chaque résolution d’un identifiant d’artiste. Aucun réglage particulier du client n’est nécessaire.
