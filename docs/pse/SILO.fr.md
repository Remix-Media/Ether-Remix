# Utiliser Silo avec Remix

## Partager un téléviseur

Dans la console Remix, réunissez les spectateurs dans un groupe de profils. Sur un client Silo qui propose le choix du profil, connectez un des comptes du groupe puis sélectionnez la personne qui regarde. La création de comptes et la gestion du groupe se font dans la console. Chacun peut renommer son profil depuis Silo, et le propriétaire ceux de son groupe. La photo du profil s’affiche dans l’application. Pour modifier un autre profil protégé, déverrouillez-le avec son PIN. Le nom du profil reste distinct du libellé administratif du compte.

Un profil protégé demande son PIN pour le rejoindre depuis un autre compte. L’autorisation dure au maximum 30 jours. Modifier le PIN ou retirer le membre du groupe invalide cette autorisation. Un membre auquel Remix impose un PIN doit le configurer avant de pouvoir être choisi par les autres. Sans groupe, ou si un service externe gère lui-même les identités, seul le compte connecté est proposé.

Le compte connecté reste accessible avec ses propres identifiants. Sur un appareil partagé avec des enfants, connectez un compte aux droits limités et protégez les profils adultes par un PIN.

## Reprendre la lecture

L’historique présente chaque titre une fois, à la date de sa dernière lecture. Une série déjà présente dans la rangée de reprise laisse sa place dans les prochains épisodes. Une saison apparaît comme vue dès que tous ses épisodes diffusés et accessibles ont été vus.

Si Silo envoie votre position à l’arrêt pendant le générique final, Remix marque l’épisode comme vu, même avant 90 % de lecture. Le générique doit commencer dans les 450 dernières secondes et dans les 40 % finaux de l’épisode. Si une scène sépare deux parties du générique, seule la dernière partie peut déclencher cette validation anticipée.

Remix utilise les chapitres et les repères déjà disponibles sur le serveur. Sans repère final fiable, le seuil habituel de 90 % reste en vigueur. Une fermeture sans position ne modifie pas la progression. Ce changement ne concerne ni les films ni les autres lecteurs.

Le menu de la carte permet de retirer un film ou une série de l’accueil. La position de lecture reste disponible. Si un autre appareil a avancé depuis l’affichage de la carte, actualisez l’accueil pour retrouver la progression la plus récente.

La page d’une personne affiche sa biographie dans la langue du catalogue, ou en anglais si elle manque, ses dates et sa filmographie TMDB. La première ouverture peut attendre quelques secondes, puis la filmographie est conservée un jour.

Dans les collections, filtrez les films et séries ou triez par titre, année, date de sortie, date d’ajout ou durée selon les options du client. Les aperçus des rangées horizontales utilisent les images des titres accessibles au profil.

## Langues et images

Avant la première analyse du fichier, Silo peut proposer les langues annoncées par la source. Une mention VOSTFR ou SUBFRENCH indique des sous-titres en français. Remix conserve la VF quand une piste française est aussi indiquée ou détectée. À l’ouverture, Remix retrouve la langue choisie parmi les pistes réelles. Si elle manque, les préférences habituelles s’appliquent. Une préférence régionale comme `fr-FR` ou `fr-CA` permet de départager les pistes portant des mentions comme VFF, VFI et VFQ.

Pour les logos des titres, Remix prend la langue et le pays du profil, puis la langue originale, puis un logo sans texte. Un logo de la même langue prévu pour un autre pays n’est pas utilisé. Les affiches qui portent le titre passent avant celles sans texte, et les fonds sans texte sont préférés. Le cache des traductions et images localisées s’adapte à la mémoire disponible, avec un plafond de 16 Mio pour les entrées de localisation.

## Télévision en direct

L’accueil reprend en priorité les chaînes regardées par le profil au cours des sept derniers jours. Effacer l’historique rétablit l’ordre habituel. Les droits de chaque chaîne restent vérifiés. Silo indique le nom de la chaîne et le programme en cours, avec les horaires si le client fournit son fuseau horaire.

Si un fournisseur annonce une résolution erronée, corrigez le nom de l’entrée de la chaîne fusionnée. À priorité et résolution égales, une indication comme `1080p50` passe devant `1080p25`.

Pour afficher des logos hébergés sur votre réseau, ouvrez les réglages de la TV en direct et renseignez "Adresses locales des logos de chaînes". Saisissez par exemple `logos.lan:3000`. La liste accepte jusqu’à 16 hôtes, sans protocole ni chemin. Laissez-la vide si vous n’en avez pas besoin. Cette autorisation concerne uniquement les logos des chaînes. Les illustrations du guide conservent leurs propres règles.

En cas de pauses répétées sur le réseau local, consultez la chronologie du problème, vérifiez la source et, si l’appareil est connecté en Wi-Fi, la qualité du signal.
