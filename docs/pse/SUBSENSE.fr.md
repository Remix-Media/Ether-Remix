# Rechercher des sous-titres avec SubSense

Dans **Remix > Lecture > Sous-titres**, ouvrez **SubSense : recherche de sous-titres**.

1. Ouvrez [l'instance publique](https://subsense.nepiraw.com/) ou la page `/configure` de votre [instance SubSense auto-hébergée](https://github.com/NepiRaw/Stremio-SubSense).
2. Choisissez les langues recherchées et les sources. Renseignez les éventuelles clés des fournisseurs directement dans SubSense.
3. Cliquez sur **Copy Manifest URL** dans SubSense.
4. Dans Remix, cliquez sur **Ajouter ou modifier SubSense**, collez le manifeste personnel, puis vérifiez l'aperçu et activez le rôle **Sous-titres**. Utilisez l'URL HTTP(S) complète de votre instance ; les liens `stremio://` sont aussi acceptés pour HTTPS.
5. Lancez une recherche de sous-titres depuis la lecture. La recherche automatique utilise également ce fournisseur si elle est activée. Les langues souhaitées doivent être sélectionnées dans Remix et dans SubSense.

Le serveur Remix doit pouvoir joindre l'instance choisie. Le manifeste personnel contient votre configuration : ne le partagez pas. Remix utilise le stockage privé des addons et le circuit existant de téléchargement, normalisation et cache des sous-titres. La liste des résultats ne télécharge pas les fichiers ; la sélection d'un résultat le fait.

Le bouton **Gérer** ouvre les réglages du fournisseur installé. Les addons désactivés se réactivent depuis **Intégrations**. Pour une autre configuration SubSense, ajoutez son nouveau manifeste, puis désactivez ou retirez l'ancien addon dans les réglages des plugins si vous ne voulez plus l'utiliser. Un même manifeste déjà installé est réutilisé.

SubSense recherche des fichiers existants. Il ne génère ni ne traduit les sous-titres. **SubMaker** reste une intégration indépendante pour ses fonctions de préparation et de traduction. La disponibilité des résultats dépend des sources, langues, identifiants du titre et limites des fournisseurs de SubSense.
