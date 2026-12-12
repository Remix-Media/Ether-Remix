# Worker EPUB → audio pour Ether-Remix

[English](README.en.md) · [Ether-Remix](https://github.com/Remix-Media/Ether-Remix) · [Ether upstream](https://github.com/braedonsaunders/ether)

Worker Docker facultatif, indépendant du serveur Ether, réservé aux EPUB que vous êtes autorisé à convertir. Piper fonctionne sur CPU ; aucun LLM ni GPU n'est nécessaire. L'interface d'administration se trouve dans Sources > Livres audio, puis Contenus > Livres audio, Lecture > Audio et Activité > Écoute. Les conversions et fichiers sont réservés aux administrateurs de Remix. Ils ne constituent pas une bibliothèque partagée automatiquement avec les utilisateurs.

## Installation

Déployez `compose.yaml` par votre gestionnaire de stacks (Dockge-Enhanced sur l'infrastructure concernée). Vérifiez les ports déjà écoutés, publiés et réservés avant toute publication. Par défaut, aucun port hôte n'est publié : reliez Remix et le worker à un réseau privé commun. Pour une machine distante, utilisez un reverse proxy HTTPS et conservez l'authentification Bearer ; ne désactivez pas la validation TLS.

1. Définissez `TTS_TOKEN` avec un secret aléatoire d'au moins 32 caractères, hors Git.
2. Placez les modèles Piper `.onnx` et leur `.onnx.json` dans `voices/`, monté en lecture seule. Téléchargez-les depuis le catalogue officiel [Piper voices](https://huggingface.co/rhasspy/piper-voices), après vérification de leur fiche et licence. Exemples FR/EN : `fr_FR-siwis-medium`, `en_US-lessac-medium`. Le worker ne télécharge pas de voix Piper automatiquement.
3. Dans Sources > Livres audio, activez le worker, saisissez son URL (`http://audiobook-tts:8080` sur un réseau Docker privé) et son jeton, puis enregistrez et testez. Le jeton est chiffré par le magasin de secrets de Remix et n'est pas retourné au navigateur. Un changement d'URL exige un nouveau jeton.
4. Ouvrez le panneau de conversion, chargez le worker, choisissez une voix et importez un EPUB (25 MiB maximum). La préécoute crée une petite tâche avec un texte fixe FR/EN.

Pour Kokoro, construisez l'image avec l'argument `KOKORO: "true"` et définissez `TTS_KOKORO: "true"`. Les dépendances CPU et modèles sont plus volumineux. Au premier usage, Kokoro télécharge ses modèles officiels dans `/data/models` via les mécanismes Hugging Face habituels ; préchauffez ce cache avant un usage hors ligne. Voix proposées : `ff_siwis`, `af_heart`, `bf_emma`. Les textes restent traités localement. Adaptez la RAM après mesure sur votre machine.

## Conversion et reprise

Le worker lit l'ordre du spine EPUB, sans extraire l'archive ni suivre ses liens externes. Il refuse les EPUB chiffrés, les entités XML, les chemins hors archive et les archives excessives (4 000 entrées, 100 MiB décompressés, 8 MiB par entrée, 2 millions de caractères, 500 chapitres). La segmentation porte sur le texte normalisé, par blocs de 600 caractères maximum.

Une seule synthèse travaille à la fois. SQLite conserve les tâches, la priorité et les segments prêts ; les WAV terminés sont publiés par renommage atomique. Le bouton de priorité fait passer les segments restants du chapitre avant les autres tâches, après le segment en cours. Pause laisse finir ce segment. Après redémarrage, les segments locaux inachevés sont régénérés, les segments terminés restent disponibles. Un changement de voix crée une nouvelle tâche sans effacer l'ancienne.

L'écoute commence dès le premier segment prêt et passe au suivant s'il est disponible. L'interface surligne le passage correspondant au segment actif : il ne s'agit pas d'un alignement mot à mot. La reprise du panneau de conversion est distincte du lecteur de bibliothèque ; exportez le M4B puis ajoutez-le à une bibliothèque locale pour utiliser le suivi de lecture habituel. Aucun ajout automatique à la bibliothèque n'est effectué.

Une fois tous les segments prêts, l'export assemble un M4B AAC avec chapitres, titre, auteur et mention de voix synthétique. Le téléchargement demande toujours une session administrateur. Les exports volumineux sont chargés en mémoire par le navigateur lors du téléchargement ; privilégiez une récupération authentifiée directe sur le worker pour les très longs livres.

## Limites et nettoyage

Le Compose borne le worker à 2 CPU, 2 GiB de RAM et 128 processus. Il fonctionne sans privilèges, avec racine en lecture seule et sans socket Docker. La concurrence de synthèse est fixée à 1 ; ne lancez pas plusieurs processus Uvicorn sur les mêmes données. `TTS_MAX_STORAGE_MB=4096` borne les nouveaux travaux (cache des modèles compris). Une marge de 20 MiB est requise par segment et une marge équivalente aux WAV pour l'export. Le quota applicatif n'est pas un quota système strict : utilisez aussi un volume/quota filesystem si une limite physique est indispensable.

`TTS_CACHE_DAYS=30` supprime les tâches terminées et leurs fichiers après ce délai sans mise à jour ; `0` désactive le nettoyage automatique. Les tâches en erreur ou en pause restent conservées. L'API `DELETE /jobs/{id}` permet leur suppression explicite, sauf pendant une synthèse. Le plafond de 100 tâches évite une file illimitée. La réservation cumulative des API n'est jamais effacée par le nettoyage. Sauvegardez le volume `/data` avec une sauvegarde cohérente SQLite.

Aucun worker n'est lancé dans Ether. Aucun appel périodique distant n'est effectué tant que le panneau n'a pas été connecté explicitement ; le rafraîchissement de 5 secondes ne concerne que les conversions actives du panneau ouvert.

## API distante compatible OpenAI

Désactivée par défaut. L'administrateur doit définir dans la stack :

```yaml
TTS_REMOTE_ENABLED: "true"
TTS_REMOTE_URL: "https://your-provider.example/v1"
TTS_REMOTE_MODEL: "your-speech-model"
TTS_REMOTE_VOICES: "your-voice"
TTS_REMOTE_KEY: "${TTS_REMOTE_KEY}"
TTS_REMOTE_COST_PER_MILLION_CHARS: "20"
TTS_REMOTE_TOTAL_BUDGET: "5"
```

Les valeurs de prix sont des exemples, pas des tarifs de fournisseur. Configurez un tarif conservateur par caractère, incluant la marge et la devise attendues. Chaque conversion ou préécoute distante exige aussi un consentement explicite et un budget individuel dans l'interface. Avant chaque segment, son montant estimé est réservé dans une transaction persistante ; les plafonds de la tâche et du worker sont vérifiés. Une erreur ou interruption ne rembourse pas cette réservation, car le fournisseur peut avoir facturé la requête. Une tâche distante interrompue passe en erreur au redémarrage et exige une reprise explicite.

Ces plafonds portent sur une **estimation par caractères**, pas sur la facture du fournisseur. Pour un modèle tarifé à la durée ou aux tokens, renseignez une majoration conservatrice et imposez aussi une limite chez le fournisseur. Les éventuels frais minimums, taxes et changements de prix ne sont pas calculés. Aucune clé ni texte n'est écrit dans les logs applicatifs.

Le contrat utilisé est `POST /audio/speech`, réponse MP3 binaire ; les redirections sont refusées. [OpenAI documente ce contrat](https://developers.openai.com/api/reference/resources/audio/subresources/speech/methods/create), mais annonce [l'arrêt des anciens modèles Speech le 6 janvier 2027](https://developers.openai.com/api/docs/guides/text-to-speech). Aucun modèle OpenAI n'est donc imposé par défaut ; l'API Realtime de remplacement n'est pas implémentée ici. [OpenRouter expose une véritable API TTS](https://openrouter.ai/docs/guides/overview/multimodal/tts) : choisissez un modèle/une voix prenant en charge MP3, pas un modèle de chat. Ces fournisseurs distants nécessitent une validation réelle avec votre configuration ; les tests automatisés ne leur transmettent aucun livre.

## API et tests

Toutes les routes exigent `Authorization: Bearer ...`, y compris santé et fichiers. Aucun token en query string, aucune politique CORS publique. Routes : `GET /health`, `GET/POST /jobs` (corps EPUB brut), `GET/DELETE /jobs/{id}`, `POST /jobs/{id}/action` (`pause`, `resume`, `priority` + `chapter`), `POST /jobs/{id}/voice`, `POST /preview`, `GET /jobs/{id}/segments/{idx}`, `POST/GET /jobs/{id}/export`.

```sh
python -m unittest discover -s tests -v
```

Les tests utilisent une synthèse simulée et FFmpeg réel pour l'export. Ils vérifient les limites EPUB, les droits HTTP, les consentements, la reprise, les priorités, le changement de voix et les plafonds. Les performances réelles dépendent du moteur, de la voix, du CPU et du cache ; ne confondez pas ces tests avec un benchmark Piper/Kokoro.

## Crédits et licences

[Piper actuel, OHF-Voice/piper1-gpl](https://github.com/OHF-Voice/piper1-gpl) (GPL-3.0), [Kokoro](https://github.com/hexgrad/kokoro) et ses modèles (vérifier les licences des poids/voix), FFmpeg et les bibliothèques Python restent des projets distincts. L'image Piper contient du logiciel GPL : respectez ses obligations de redistribution et conservez les avis et l'accès au code source correspondant. Les livres et voix ont leurs propres droits. Cette intégration n'affirme aucune compatibilité directe avec Plex, Jellyfin, Stremio, Vox ou VyseTV.

Benchmark local, à exécuter dans le conteneur déployé : `python benchmark.py piper fr_FR-siwis-medium fr`, puis `python benchmark.py kokoro ff_siwis fr` (et les voix EN). La sortie JSON distingue chargement à froid et seconde synthèse, temps CPU, temps réel, durée audio, facteur de génération et pic RSS du processus. Notez aussi les limites Docker et le CPU hôte ; le pic RSS cumulatif ne mesure pas toute la mémoire du conteneur.

Le consentement est lié à l’URL du fournisseur et au modèle : si la configuration change, les segments distants restants sont bloqués. Créez une nouvelle version avec consentement pour poursuivre sur le nouveau fournisseur.

Kokoro nécessite environ 3 GiB de mémoire disponible pour le worker. Le modèle linguistique anglais spaCy est installé lors de la construction, afin de garder le conteneur en lecture seule. Le tmpfs `/tmp` autorise le chargement de la copie temporaire de la bibliothèque eSpeak par phonemizer ; il reste borné à 64 MiB.

## Mesures CPU sur Garuda

Mesurées le 12 décembre 2026 dans le worker Docker, limité à 2 CPU et 3 GiB, textes synthétiques originaux d’environ 200 caractères. Le premier passage inclut le chargement du moteur ; les poids déjà téléchargés restent en cache. Ces petits échantillons ne prédisent pas tous les livres.

| Engine | Voice | Cold s | Warm s | Audio / wall (warm) | Peak MiB |
|---|---|---:|---:|---:|---:|
| piper | fr_FR-siwis-medium | 3.65 | 2.70 | 5.03× | 250 |
| piper | en_US-lessac-medium | 3.31 | 2.40 | 4.54× | 253 |
| kokoro | ff_siwis | 13.81 | 6.08 | 2.14× | 1853 |
| kokoro | af_heart | 12.53 | 6.55 | 2.00× | 1753 |
