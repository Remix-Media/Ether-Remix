import { Button } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";

type Item = { id: string; title: string; at: number; saved?: number };
type Props = { server: number; account: number; user: number; name: string; paused: boolean };
const l = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const date = (v: number) => new Date(v * 1000).toLocaleString(getLocale());

export function PlexRepairHint({ owner }: { owner: boolean }) {
  return (
    <p className="text-sm text-fg-muted">
      {owner
        ? l(
            "Ce compte est propriétaire du serveur Plex. Son historique sert de référence. Pour réparer un import, ouvrez la fiche de l’autre spectateur associé.",
            "This account owns the Plex server. Its history is the reference. To repair an import, open the other mapped viewer’s settings.",
          )
        : l(
            "Pour accéder à la réparation de l’historique Plex, enregistrez l’association puis rouvrez cette fiche avec Modifier.",
            "To access Plex history repair, save the mapping and reopen it with Change.",
          )}
    </p>
  );
}

export function PlexHistoryRepair({ server, account, user, name, paused }: Props) {
  const [rows, setRows] = useState<Item[]>([]);
  const [selected, setSelected] = useState<string[]>([]);
  const [confirm, setConfirm] = useState("");
  const [restore, setRestore] = useState(false);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  async function run(action: "preview" | "backups" | "apply" | "restore") {
    const write = action === "apply" || action === "restore";
    setBusy(true);
    setRows([]);
    setSelected([]);
    setConfirm("");
    setMessage("");
    setRestore(action === "backups" || action === "restore");
    try {
      const items = await apiFetch<Item[]>(
        `/plex-servers/${server}/accounts/${account}/history-repair`,
        {
          method: "POST",
          body: JSON.stringify({ action, userId: user, ...(write ? { selected, confirm } : {}) }),
        },
      );
      if (write) {
        setMessage(
          action === "restore"
            ? l("Lectures restaurées.", "Plays restored.")
            : l(
                "Lectures sauvegardées et retirées de Remix.",
                "Plays backed up and removed from Remix.",
              ),
        );
      } else if (!items.length) {
        setMessage(
          action === "preview"
            ? l("Aucune lecture ne remplit tous les critères.", "No plays match all criteria.")
            : l("Aucune sauvegarde restaurable.", "No restorable backups."),
        );
      } else setRows(items);
    } catch (e) {
      const code = (e as { code?: string }).code;
      setMessage(
        code === "owner_required"
          ? l("Accès réservé au propriétaire.", "Owner access required.")
          : code === "sync_active"
            ? l(
                "Désactivez la synchronisation de ce spectateur sur tous les serveurs Plex et attendez la fin du cycle.",
                "Pause this viewer on all Plex servers and wait for sync to finish.",
              )
            : l(
                "Vérifiez le serveur Plex, l’association et les sauvegardes, puis relancez l’aperçu. Une lecture a pu changer.",
                "Check the Plex server, mapping and backups, then preview again. A play may have changed.",
              ),
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <details className="rounded-lg border p-3 text-sm">
      <summary className="cursor-pointer font-medium">
        {l("Réparer l’historique Plex", "Repair Plex history")} · {name} #{user}
      </summary>
      <div className="mt-3 space-y-3">
        {!paused ? (
          <p>
            {l(
              "Choisissez Désactivé pour ce spectateur sur tous ses serveurs Plex, enregistrez puis rouvrez cette fiche. Conservez l’association. Évitez toute lecture pendant la pause, elle pourrait ne pas être synchronisée.",
              "Set sync direction to Off for this viewer on all their Plex servers, save and reopen this panel. Keep the mapping. Avoid playback during the pause as it may not sync.",
            )}
          </p>
        ) : (
          <>
            <p>
              {l(
                "Seules les lectures importées à la même date et heure que celles du propriétaire et absentes de l’historique Plex de ce compte sont proposées. Vérifiez chaque titre avec la personne. Une absence peut être légitime.",
                "Only imports matching the owner’s exact play time and missing from this account’s Plex history are shown. Check each title with the viewer. Missing history can be legitimate.",
              )}
            </p>
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => void run("preview")}
              >
                {l("Prévisualiser", "Preview")}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => void run("backups")}
              >
                {l("Sauvegardes", "Backups")}
              </Button>
            </div>
            <p role="status">{busy ? l("Vérification en cours…", "Checking…") : message}</p>
            {rows.length > 0 && (
              <>
                <p>
                  {restore
                    ? l(
                        "Restaurer la lecture et le statut vu si le titre est inchangé.",
                        "Restore the play and watched status if unchanged.",
                      )
                    : l(
                        "Remix sauvegardera les lectures cochées dans sa base, puis les retirera de l’historique et marquera ces titres comme non vus. Plex reste inchangé.",
                        "Remix will back up checked plays in its database, remove them from history and mark these titles unwatched. Plex stays unchanged.",
                      )}
                </p>
                <div className="max-h-64 divide-y overflow-auto">
                  {rows.map((row) => (
                    <label key={row.id} className="flex items-start gap-2 py-2">
                      <input
                        type="checkbox"
                        className="mt-1"
                        checked={selected.includes(row.id)}
                        disabled={selected.length >= 100 && !selected.includes(row.id)}
                        onChange={(e) => {
                          setConfirm("");
                          setSelected(
                            e.target.checked
                              ? [...selected, row.id]
                              : selected.filter((id) => id !== row.id),
                          );
                        }}
                      />
                      <span>
                        {row.title}
                        <small className="block">
                          {date(row.at)}
                          {row.saved
                            ? " · " + l("Sauvegarde du ", "Saved ") + date(row.saved)
                            : null}
                        </small>
                      </span>
                    </label>
                  ))}
                </div>
                <p>
                  {selected.length} / {rows.length} ·{" "}
                  {l("100 titres maximum par opération", "Up to 100 titles per operation")}
                </p>
                <label className="block">
                  {l("Pour confirmer, saisissez l’identifiant de ", "To confirm, enter the ID of ")}
                  {name} ({user})
                  <input
                    className="mt-1 block w-full rounded border bg-transparent p-2"
                    inputMode="numeric"
                    autoComplete="off"
                    disabled={!selected.length}
                    value={confirm}
                    onChange={(e) => setConfirm(e.target.value)}
                  />
                </label>
                <Button
                  type="button"
                  size="sm"
                  disabled={!selected.length || confirm !== String(user) || busy}
                  onClick={() => void run(restore ? "restore" : "apply")}
                >
                  {restore
                    ? l("Restaurer la sélection", "Restore selected")
                    : l("Sauvegarder et retirer", "Back up and remove")}
                </Button>
              </>
            )}
          </>
        )}
      </div>
    </details>
  );
}
