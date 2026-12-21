# Contributions à Ether-Remix

- Rédiger les titres, descriptions, résumés de validation et commentaires de revue des pull requests en français.
- Ne jamais publier les archives, notes de coordination privées ou secrets dans le dépôt.

## Choisir le bon document

Avant chaque PR, identifier ce que le changement modifie pour les utilisateurs. Préciser dans la PR les documents mis à jour ou pourquoi aucune modification documentaire ne s’applique.

- **Présentation et démarrage.** Modifier le README si une fonction importante manque ou si une indication sur les usages, les prérequis, la compatibilité, l’installation ou la migration devient inexacte. Un correctif qui rétablit le comportement décrit ne justifie pas à lui seul une modification du README.
- **Configuration et dépannage.** Mettre à jour les guides concernés dans `docs/` pour les procédures détaillées, options, limites, diagnostics et cas particuliers. Depuis le README, renvoyer au guide pertinent quand cela aide le lecteur.
- **Évolutions du produit.** Pour chaque changement visible, même un correctif mineur, ajouter une entrée en français dans `CHANGELOG.md` sous la date du jour, de la plus récente à la plus ancienne. Décrire le résultat et les éventuelles actions requises. Mettre aussi à jour "Nouveautés" dans la même PR.
- **Documentation seule, CI ou maintenance interne sans effet visible.** Ne pas créer de note de version ni de notification dans la console.

## Garder les README cohérents

1. Rédiger d’abord `README.md` en français, puis aligner `README.en.md` dans la même PR. Conserver les mêmes usages, prérequis et limites. Signaler les guides disponibles uniquement en français dans la version anglaise.
2. Relire la rubrique entière. Intégrer le changement dans le paragraphe ou le tableau existant, regrouper les doublons et retirer les indications périmées. Ne pas recopier le changelog ni empiler les correctifs, dates, numéros de build et états de publication. Suivre la publication dans la PR.
3. Décrire ce que le lecteur peut faire. Par exemple, pour une correction de synchronisation Plex, garder une présentation courte du suivi dans le README, expliquer la relance dans le guide et annoncer le correctif dans le changelog et "Nouveautés".
4. Préserver les apports du fork, le crédit et le lien vers Ether, les captures et les liens entrants. Vérifier le rendu des deux versions, les ancres, les liens relatifs et la présence des fichiers dans Git. Vérifier aussi les renvois de `README.fr.md`, qui sert d’index.

## Nouveautés et console

- Dans `web/src/pse/RemixUpdates.tsx`, ajouter une note datée avec un titre et des détails en français et en anglais, un identifiant inédit et `version: "current"`. Figer la note précédente à sa version Docker réellement publiée. Une seule note doit porter `current`. Conserver les identifiants et versions historiques pour préserver les repères de lecture.
- Pour une simple correction de texte dans une note existante, corriger les deux langues sans déclencher de nouvelle notification.
- Comparer les notes au changelog et tester la fermeture et la mémorisation de la lecture avec `pnpm exec vitest run src/pse/RemixUpdates.test.tsx` depuis `web/`.
- Vérifier la version affichée en bas à gauche. Les images officielles injectent automatiquement `<version Ether>-remix.<numéro de build>.<tentative>` via `.github/workflows/pse-docker.yml`. Conserver cette progression et ne pas figer la version dans l’interface.
- Conserver les deux liens vers les dépôts GitHub Ether d’origine et Ether-Remix dans le pied de menu.
- Après une modification de l’interface, exécuter les vérifications adaptées puis régénérer et inclure `internal/admin/dist` avec `pnpm build` depuis `web/`.
