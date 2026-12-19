# Réparer un historique Plex

Dans la recherche de la console, tapez "Réparer" ou "reparer" et choisissez "Réparer l’historique Plex". Dans Intégrations > Serveurs multimédias > Plex, cliquez sur "Modifier" sur la ligne du spectateur associé. Le compte marqué "Propriétaire du serveur" sert de référence et ne peut pas être réparé.

Cet outil s’adresse au propriétaire de Remix après un ancien import partagé entre plusieurs comptes ([#327](https://github.com/Remix-Media/Ether-Remix/issues/327)). La mise à jour ajoute une table de sauvegarde et des index. Elle ne modifie aucun visionnage existant.

1. Conservez une sauvegarde indépendante de la base. Gardez le serveur Plex source accessible et le compte propriétaire associé. Dans la fiche de synchronisation du spectateur concerné, désactivez les deux sens et enregistrez. **Ne supprimez pas l’association.** Laissez le service global actif. Mettez en pause les associations de ce spectateur sur tous les serveurs Plex. Évitez les lectures et changements de statut pendant cette pause. À la réactivation, les envois reprennent à l’heure courante et les imports remontent seulement cinq minutes en arrière. Vérifiez séparément toute modification intervenue pendant la pause.
2. Rouvrez cette fiche et choisissez "Réparer l’historique Plex", puis "Prévisualiser". Vérifiez le nom du spectateur, chaque film ou épisode et sa date avec la personne. Rien n’est coché. Une lecture peut manquer dans Plex après une purge, un changement de bibliothèque ou un marquage manuel.
3. Cochez uniquement les erreurs certaines, au maximum 100 à la fois. Saisissez l’identifiant du spectateur et choisissez "Sauvegarder et retirer". Remix relit Plex et vérifie chaque ligne sélectionnée. Si une vérification ou une sauvegarde échoue, tout le lot est annulé.
4. Vérifiez le statut des titres et la rubrique "Reprendre" après actualisation. Pour annuler, utilisez "Sauvegardes", sélectionnez les titres à restaurer et confirmez à nouveau. Réactivez ensuite les directions souhaitées et répétez séparément pour chaque spectateur.

## Ce que l’aperçu peut détecter

Remix recherche une seule lecture importée et datée, toujours marquée vue, avec une trace de synchronisation sur ce serveur. La date doit correspondre exactement à une lecture terminée du propriétaire dans Remix. L’identifiant du titre doit être absent de tout l’historique Plex renvoyé pour le spectateur. Un historique inaccessible, une pagination incohérente ou plus de 100 000 événements bloquent la comparaison. Les titres avec plusieurs lectures, une reprise en cours ou une trace sur plusieurs serveurs sont exclus. Un aperçu vide ne garantit donc pas un historique correct.

Le retrait corrige la lecture locale, ses compteurs et le statut vu. Il n’envoie aucune commande de modification à Plex et ne recrée pas une ancienne position perdue. La sauvegarde ciblée réside dans la même base que les données, dans `pse_history_backup`. Elle ne protège pas contre la perte de cette base. Seules les sauvegardes encore compatibles avec l’association et l’état local sont proposées. Une restauration réussie consomme la sauvegarde. La suppression ou fusion du spectateur source supprime ses sauvegardes.

## English

In console search, type "Repair" and choose "Repair Plex history". In Integrations > Media servers > Plex, choose "Change" on the mapped viewer’s row. The account marked "Server owner" serves as the reference and cannot be repaired.

Only the Remix owner can repair a viewer’s imports. Keep an independent database backup, the source Plex server online, global sync enabled and the owner mapped. Set the affected viewer’s sync direction to Off, save and reopen the panel. **Keep the mapping.** Pause this viewer’s mappings on every Plex server. Avoid playback or status changes while paused. On resumption, outgoing sync starts at the current time and incoming sync only looks back five minutes. Review any changes made during the pause separately.

Open "Repair Plex history" and choose "Preview". Only a single dated import still marked watched, matching an owner play in Remix at the exact same time and absent from the viewer’s Plex history by item ID, qualifies. Multiple plays, active resume points and items tracked on several servers are excluded. Inaccessible history, inconsistent pagination or more than 100,000 events block comparison. An empty preview cannot guarantee a clean history.

Confirm each title and date with the viewer. Plex can lack legitimate plays after manual marks or library changes. Select up to 100 titles, enter the viewer ID and choose "Back up and remove". Remix checks Plex again. A failed check or backup rolls back the batch. The operation removes the local play, updates counts and clears the watched flag without writing to Plex. It cannot reconstruct a lost resume position.

Refresh Continue Watching. Use "Backups" to restore individual unchanged titles with the same mapping and confirmation. Backups reside in the same database in `pse_history_backup` and are consumed on restore. Deleting or merging the source viewer removes their backups. Re-enable the desired sync directions after review. Repeat separately for each viewer.
