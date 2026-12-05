# Sous-titres Addic7ed

Addic7ed est un fournisseur facultatif de sous-titres de séries. Il utilise le compte du propriétaire de l'instance ; ses limites de téléchargement sont partagées par les lectures qui utilisent ce compte. Les films ne sont pas pris en charge.

1. Connectez-vous sur [Addic7ed](https://www.addic7ed.com/login.php) dans votre navigateur et terminez le CAPTCHA éventuel.
2. Ouvrez les outils de développement du navigateur, onglet Réseau, puis rechargez une page Addic7ed. Dans les en-têtes de la requête vers `www.addic7ed.com`, copiez uniquement la valeur de `Cookie`, au format `name=value; name=value`, sans le préfixe `Cookie:`. Un export JSON de cookies ne convient pas.
3. Dans Remix, ouvrez Intégrations > Addic7ed. Collez cette valeur dans le champ secret Cookie de session, utilisez Test Addic7ed puis enregistrez et activez le fournisseur. Le test vérifie la connexion avec une page du compte, sans télécharger de sous-titre.
4. Recherchez les sous-titres d'un épisode depuis votre lecteur compatible et sélectionnez une version. Les résultats des fournisseurs activés sont regroupés et classés selon la langue et la version vidéo. La recherche ne télécharge aucun fichier ; le téléchargement passe par le cache habituel de Remix.

Le cookie donne accès au compte. Il est chiffré dans la configuration du serveur et masqué dans la console. Ne le partagez pas, ne le mettez pas dans une URL et ne l'envoyez pas dans un rapport de diagnostic. Remix ne demande pas le mot de passe Addic7ed et n'automatise pas le CAPTCHA. Si la session expire ou est refusée, reconnectez-vous dans le navigateur, remplacez le cookie et testez à nouveau. Une nouvelle session efface les anciennes réponses en mémoire de ce fournisseur.

Le catalogue des séries est mis en cache 24 heures et les réponses d'épisodes 15 minutes. Seules les traductions terminées de l'épisode demandé sont retenues ; les versions destinées à la traduction sont exclues. Une correspondance de titre ambiguë ne produit aucun résultat : vérifiez notamment le titre original et l'année de la série. L'automatisme de lecture existant reste soumis à ses réglages et aux limites du fournisseur.

Les réponses HTTP 429 interrompent les requêtes selon `Retry-After`, ou pendant 15 minutes sans indication. Une page signalant la limite quotidienne suspend les appels Addic7ed pendant 24 heures, sans nouvelle tentative de téléchargement en boucle. Remix n'affiche pas de compteur de quota supposé. Les autres fournisseurs restent disponibles. Les changements de structure HTML, refus d'accès ou pages d'erreur du site peuvent nécessiter une mise à jour du connecteur.

Les tests automatisés couvrent le parcours avec des pages fictives, les limites, le cache et la protection du cookie. Une validation avec un compte réel reste nécessaire après configuration.
