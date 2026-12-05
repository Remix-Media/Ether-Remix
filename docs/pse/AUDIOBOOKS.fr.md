# Livres audio

Installez un plugin de catalogue déclarant le média `audiobook`, par exemple [Ether Books français](https://github.com/Remix-Media/ether-plugin-books). Dans ses réglages, choisissez le français puis synchronisez le catalogue. Le catalogue et les sources de lecture sont deux éléments distincts : une fiche ne garantit pas une version disponible.

La bibliothèque du plugin reste séparée des films et de la musique. Dans ses réglages de présentation, activez Plex et/ou Jellyfin/Emby. Une désactivation explicite antérieure reste respectée et doit être changée manuellement.

Plex expose cette bibliothèque comme une bibliothèque audio : chaque livre est un album, ses fichiers sont des pistes. Un livre avec un fichier unique reçoit une piste de lecture. Les parties de livres sont lisibles comme des pistes, avec leur ordre. Jellyfin conserve la collection `audiobooks` et le type `AudioBook` pour les livres ; la présentation des parties dépend de la déclaration du plugin.

La reprise d’écoute reste active pour les livres et les pistes d’un catalogue audiobook. Elle dépend aussi des remontées de progression du client. Cela ne transforme pas Plex en lecteur spécialisé : les chapitres intégrés dans un M4B et les fonctions propres à chaque application ne sont pas garantis.

Les tests automatisés couvrent la présentation, la piste unique, les parties et la conservation de la reprise côté serveur. Un essai réel de lecture sur vos clients reste nécessaire après installation. Cette évolution n’installe aucun plugin et ne télécharge aucun livre automatiquement.

## Dossiers locaux

Dans Sources > Fichiers locaux, ajoutez un dossier monté dans le conteneur et choisissez "Livres audio". Utilisez un sous-dossier par livre ; tous les fichiers audio d’un sous-dossier forment ses parties. Chaque fichier situé directement à la racine forme un livre individuel. Les M4B, MP3 et autres formats audio du scanner sont reconnus. Le scan utilise les numéros de disque/piste lorsqu’ils sont présents, sinon l’ordre naturel des noms (2 avant 10).

Remix crée une bibliothèque de contenu gérée pour ce dossier, séparée de la musique. Elle apparaît aussi dans la liste des plugins ; gérez son contenu depuis la source locale. Les titres proviennent des tags ou noms de fichiers, sans rapprochement automatique avec Audible. La reprise est enregistrée par fichier et spectateur. Un M4B reste un fichier unique ; les chapitres intégrés dépendent du client et de l’analyse multimédia.

Le partage du dossier s’applique à la bibliothèque et à chaque ouverture de fichier. Un fichier modifié depuis le dernier scan nécessite une nouvelle analyse. Une indisponibilité du montage conserve les fiches ; retirer la source supprime son catalogue, jamais les fichiers sur disque. Un déplacement ou renommage de fichier change son identité ; un simple changement de tags conserve sa clé de progression.

## ReadMeABook

Cette connexion est facultative et réservée à l'administration de Remix. Installez et configurez ReadMeABook séparément : sa connexion Plex ou Audiobookshelf, ses indexeurs, son client de téléchargement et son dossier de sortie restent nécessaires. Remix ne se fait pas passer pour un serveur Plex doté d'ASIN Audnexus.

1. Dans ReadMeABook, choisissez Audible France et activez son filtre de langue française. Créez un jeton API pour le compte qui portera les demandes.
2. Dans Remix > Sources > Livres audio, choisissez ReadMeABook, saisissez son URL de base et son jeton, enregistrez puis testez. Le jeton est chiffré dans la base et jamais renvoyé à l'interface. Changer d'URL impose de fournir le jeton à nouveau.
3. Recherchez un titre/auteur et cliquez sur "Demander ce livre audio". Seules les métadonnées déclarées françaises sont proposées ; cela ne prouve pas la langue des fichiers téléchargés. Le choix conserve l'ASIN, l'auteur et le narrateur. Une recherche ne crée aucune demande.
4. Actualisez les statuts. Une requête identique n'est pas envoyée deux fois à la même instance. En cas de réception incertaine, vérifiez directement ReadMeABook : Remix ne réessaie pas automatiquement une écriture dont l'issue est inconnue. Les 50 dernières demandes locales sont affichées et actualisées, sans pagination distante approximative.
5. Montez le dossier final dans Remix et ajoutez-le comme source locale "Livres audio". Le scan horaire ou manuel rend les fichiers disponibles. Un statut externe `available` signifie disponible pour ReadMeABook, pas nécessairement importé dans Remix.

La connexion utilise `/api/auth/me`, `/api/audiobooks/search` et `/api/requests`. Aucun téléchargement ni réglage externe n'est déclenché par le bouton de test. Une réponse d'erreur HTTP est affichée sans son corps ni son jeton. L'authentification externe reste celle du compte du jeton, sans création d'utilisateurs distants. Utilisez HTTPS hors réseau de confiance.
