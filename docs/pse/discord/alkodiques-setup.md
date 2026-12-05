# Version Discord : première installation avec Alkodiques

Chaque bloc est un message à coller tel quel (moins de 2 000 caractères). Les captures sont dans [le guide illustré](../ALKODIQUES-SETUP.fr.md).

## Message 1

```
**Ether-Remix + Alkodiques : première installation (1/3)**

Objectif : vos films et séries lus depuis StreamFusion avec AllDebrid, sans indexeur.

**Il vous faut**
• Un compte AllDebrid actif et sa clé API : <https://alldebrid.com/apikeys>
• StreamFusion Reborn récent avec `SFR_ALKO_ENABLED=true`
• La clé de lecture StreamFusion : administration de StreamFusion, page `/admin/api-keys#alko`
• Une clé API TMDB (gratuite) : <https://www.themoviedb.org/settings/api>
• Remix et StreamFusion sur le même réseau Docker

Ensuite, ouvrez `/ether/setup` sur votre serveur Remix.
```

## Message 2

```
**Les étapes (2/3)**

**1. Langue** : gardez Français (fiches, région, audio et sous-titres suivent).
**2. Applications** : activez celles que vous utilisez (Plex par exemple).
**3. Compte** : connectez Plex, ou « Connecter Plex plus tard » puis créez le compte propriétaire (mot de passe de 12 caractères minimum).
**4. Sources** : choisissez **Alkodiques**
• clé API AllDebrid
• proxy : laissez désactivé sauf besoin
• adresse : `http://stream-fusion:8080`
• clé de lecture StreamFusion
• **Tester** : les deux tests doivent réussir
**5. Résumé** : saisissez la clé TMDB, **Tester**, vérifiez le cache, puis **Terminer la configuration**.
```

## Message 3

```
**Après l'installation (3/3)**

La console est utilisable tout de suite. Les titres arrivent au fur et à mesure ; le premier remplissage peut être long.
Suivi et réglages : **Remix → Sources → Alkodiques (API StreamFusion)**.

Réglé d'office (modifiable) : films et séries limités aux Alkodiques, FR/MULTi/VOSTFR si français, recherche automatique de releases désactivée.

**En cas de souci**
• Test StreamFusion en échec : adresse, réseau Docker, clé de lecture
• « API absente » : StreamFusion trop ancien ou `SFR_ALKO_ENABLED` absent
• Test AllDebrid en échec : clé ou proxy
• « Terminer » grisé : clé TMDB non testée

Guide en images : <https://github.com/Remix-Media/Ether-Remix/blob/main/docs/pse/ALKODIQUES-SETUP.fr.md>
```
