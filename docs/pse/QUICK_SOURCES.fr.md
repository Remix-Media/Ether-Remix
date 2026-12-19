# Limiter le recours aux débrideurs, voire préférer le téléchargement & streaming BitTorrent/Usenet

[Guide Remix](GUIDE.fr.md) · [English](QUICK_SOURCES.en.md)

Dans **Remix → Lecture → Priorités**, activez **Configuration rapide**, désactivée par défaut. Cochez une ou plusieurs sources, puis ordonnez-les librement avec **↑ / ↓** ou par glisser-déposer : toutes les sources peuvent être déplacées, cochées ou non, et une source cochée prend la place où elle se trouve. Les sources cochées sont essayées de haut en bas. Cliquez sur **Enregistrer**. Les choix, l’ordre complet et l’instance Seedstrem sont conservés après redémarrage. Désactiver la configuration rapide retrouve le fonctionnement avancé sans effacer ses réglages.

| Source | Configuration réutilisée |
| --- | --- |
| StreamFusion Reborn — Alkodiques uniquement | Source [Alkodiques (API StreamFusion)](ALKODIQUES.fr.md) ou, à défaut, base PostgreSQL dans Sources → StreamFusion Reborn, et compte AllDebrid actif. Uniquement les fichiers `sfr-alko:` vérifiés, jamais les torrents ordinaires, magnets ou recherches de cache. |
| Usenet | Fournisseurs NNTP et indexeurs Usenet activés. |
| BitTorrent — client distant Ether-Remix | Client torrent natif et indexeurs BitTorrent. Le dossier partagé, les correspondances de chemins, quotas et limites de téléchargement restent nécessaires. |
| Torrents via débrideur | Débrideur et indexeurs BitTorrent activés ; la recherche StreamFusion Reborn par son API y est aussi interrogée (jamais par le client BitTorrent natif : ses magnets n’ont pas de tracker). |
| Addons Stremio | Addons activés hors instance Seedstrem réservée. |
| BitTorrent — Seedstrem | Choisir explicitement l’instance déjà installée parmi les addons Stremio. Les liens de lecture restent HTTP et utilisent le client distant de Seedstrem. |

Les sources non configurées sont signalées avec un lien vers leurs paramètres. « Configurée » décrit les réglages présents, pas un contrôle réseau ni une garantie de disponibilité. Aucun compte, indexeur ou droit PostgreSQL n’est créé automatiquement. Pour Usenet, configurez aussi les indexeurs dans Sources → Indexeurs.

## Ordre et secours

Films, épisodes de séries et animés suivent le même ordre. Remix recherche dans la première source, applique les filtres de langue, qualité, identité et compatibilité, puis essaie ses releases utilisables. Les qualités de repli sous les exigences du profil ne remplacent pas une release conforme d’une source suivante. Une absence de résultat, un résultat rejeté, un client indisponible ou un échec de lecture permet de passer à la suivante.

Les nouveaux profils interrogent les addons Stremio uniquement si vous cochez cette étape. Les anciens parcours rapides gardent leur secours automatique tant que vous ne modifiez pas la sélection. Remix exclut de cette étape l’instance réservée à Seedstrem.

Les deux étapes torrent partagent une recherche. Un échec du débrideur laisse au client BitTorrent la possibilité de lire la même release. Une référence indexée, une version ou une épingle ne passe pas devant le parcours choisi. Les priorités avancées restent enregistrées.

Les nouveaux profils exigent une autorisation explicite pour mettre un torrent en file à la lecture. Les permissions du client continuent de s’appliquer. Un ajout accepté arrête les essais. Seedstrem garde ses propres règles. La navigation et l’indexation ne lancent aucun téléchargement Seedstrem.

Les médias locaux et la musique gardent leurs parcours habituels. La configuration rapide ne propose pas XDCC, FTP ou IPTV comme étapes supplémentaires. Pour ces usages et les préférences avancées, désactivez la configuration rapide.

Dans History, les recherches anticipées de la configuration rapide sont identifiées comme préchauffages, avec le spectateur, l’appareil et les limites de qualité de la demande. L’historique est enregistré par la même file bornée que le mode avancé, y compris si la demande est annulée.

## Retour à une ancienne version

Avant toute mise à niveau, sauvegardez le répertoire de données à l’arrêt. Pour revenir à une version sans profils, restaurez sa sauvegarde compatible avant de redémarrer. Les anciennes versions ignorent le mode passif, les étapes explicites et le consentement de mise en file. Vérifiez les permissions de téléchargement et les recherches automatiques avant de rouvrir les accès.
