# Livres audio

Installez un plugin de catalogue déclarant le média `audiobook`, par exemple [Ether Books français](https://github.com/Remix-Media/ether-plugin-books). Dans ses réglages, choisissez le français puis synchronisez le catalogue. Le catalogue et les sources de lecture sont deux éléments distincts : une fiche ne garantit pas une version disponible.

La bibliothèque du plugin reste séparée des films et de la musique. Dans ses réglages de présentation, activez Plex et/ou Jellyfin/Emby. Une désactivation explicite antérieure reste respectée et doit être changée manuellement.

Plex expose cette bibliothèque comme une bibliothèque audio : chaque livre est un album, ses fichiers sont des pistes. Un livre avec un fichier unique reçoit une piste de lecture. Les parties de livres sont lisibles comme des pistes, avec leur ordre. Jellyfin conserve la collection `audiobooks` et le type `AudioBook` pour les livres ; la présentation des parties dépend de la déclaration du plugin.

La reprise d’écoute reste active pour les livres et les pistes d’un catalogue audiobook. Elle dépend aussi des remontées de progression du client. Cela ne transforme pas Plex en lecteur spécialisé : les chapitres intégrés dans un M4B et les fonctions propres à chaque application ne sont pas garantis.

Les tests automatisés couvrent la présentation, la piste unique, les parties et la conservation de la reprise côté serveur. Un essai réel de lecture sur vos clients reste nécessaire après installation. Cette évolution n’installe aucun plugin et ne télécharge aucun livre automatiquement.
