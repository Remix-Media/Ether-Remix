import { useEffect, useState } from "react";
import { Alert, AlertDescription } from "@braedonsaunders/appkit-ui";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";
import type { AlkoImport, AlkoState } from "./AlkoStatus";

/** Fin de la première configuration avec Alkodiques : résumé et progression. */
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export const alkoSummaryTitle = () => L("Résumé", "Summary");
export const alkoSummaryHeading = () => L("Vérifiez, puis lancez", "Review, then start");

export function AlkoSummary({ french, needsTmdbKey }: { french: boolean; needsTmdbKey?: boolean }) {
  return (
    <>
      {needsTmdbKey ? (
        <Alert variant="warning">
          <AlertDescription>
            {L(
              "Une clé TMDB est nécessaire sur ce serveur : saisissez-la ci-dessous puis cliquez sur « Tester » pour pouvoir terminer.",
              "This server needs a TMDB key: enter it below and click “Test” to be able to finish.",
            )}
          </AlertDescription>
        </Alert>
      ) : null}
      <section className="rounded-xl border border-border bg-surface p-4 text-sm">
        <h3 className="font-semibold text-fg">Alkodiques</h3>
        <ul className="mt-2 list-disc space-y-1 pl-5 text-fg-muted">
          <li>
            {L(
              "Aucun indexeur : les fichiers viennent de votre StreamFusion et sont lus avec AllDebrid.",
              "No indexer: files come from your StreamFusion and play through AllDebrid.",
            )}
          </li>
          <li>
            {L(
              "À son activation, Films et Séries se limitent aux Alkodiques, recherche comprise.",
              "When turned on, Movies and Shows are limited to Alkodiques, search included.",
            )}
          </li>
          <li>
            {french
              ? L("Fichiers FR, MULTi et VOSTFR seulement.", "French, MULTi and VOSTFR files only.")
              : L("Fichiers de toutes les langues.", "Files in every language.")}
          </li>
          <li>
            {L(
              "Tout se modifie ensuite dans Remix → Sources.",
              "Everything can be changed later in Remix → Sources.",
            )}
          </li>
        </ul>
      </section>
    </>
  );
}

type Status = { active?: boolean; state?: AlkoState; import?: AlkoImport };

export function alkoProgressText(status: Status): string {
  const { state, import: imported } = status;
  if (!status.active || !state) return L("Démarrage de la source…", "Starting the source…");
  if (state.error)
    return L(
      "Synchronisation interrompue : voir Remix → Sources.",
      "Sync interrupted: see Remix → Sources.",
    );
  if (state.state === "syncing" && state.phase === "full")
    return L(
      `Lecture du catalogue : ${state.read ?? 0} fichiers lus.`,
      `Reading the catalogue: ${state.read ?? 0} files read.`,
    );
  if (imported?.pending)
    return L(
      `Import des fiches : ${imported.imported} faites, ${imported.pending} à venir.`,
      `Importing metadata: ${imported.imported} done, ${imported.pending} to go.`,
    );
  if (!state.last) return L("Première synchronisation en attente…", "Waiting for the first sync…");
  return L(
    `Catalogue prêt : ${state.published} fichiers publiés.`,
    `Catalogue ready: ${state.published} files published.`,
  );
}

/** Suit la source pendant que la console reste utilisable. */
export function AlkoProgress({ every = 5000 }: { every?: number }) {
  const [status, setStatus] = useState<Status>({});
  useEffect(() => {
    let live = true;
    const read = () =>
      apiFetch<{ features?: { id: string; status?: Status }[] }>("/pse/")
        .then((doc) => {
          const next = doc.features?.find((f) => f.id === "alko")?.status;
          if (live && next) setStatus(next);
        })
        .catch(() => {});
    void read();
    const timer = setInterval(read, every);
    return () => {
      live = false;
      clearInterval(timer);
    };
  }, [every]);
  return (
    <div
      role="status"
      className="fixed inset-x-4 bottom-4 z-50 mx-auto max-w-xl rounded-xl border border-border bg-surface p-4 text-sm shadow-lg"
    >
      <p className="font-medium text-fg">{alkoProgressText(status)}</p>
      <p className="text-fg-muted">
        {L(
          "Vous pouvez entrer : les titres arrivent au fil de l’eau. Suivi dans Remix → Sources.",
          "You can go in: titles arrive as they are processed. Follow up in Remix → Sources.",
        )}
      </p>
    </div>
  );
}

/** Sous la clé TMDB : pourquoi « Terminer » reste grisé, et quoi faire. */
export function TmdbTestHint({
  typed,
  tested,
  needed,
}: {
  typed: boolean;
  tested: boolean;
  /** Aucune clé disponible sur le serveur. */
  needed: boolean;
}) {
  if (tested || (!typed && !needed)) return null;
  return (
    <Alert variant="warning">
      <AlertDescription>
        {typed
          ? L(
              "Cliquez maintenant sur « Tester » : tant que le test n’a pas réussi, la configuration ne peut pas se terminer.",
              "Now click “Test”: setup cannot be finished until the test succeeds.",
            )
          : L(
              "Saisissez votre clé TMDB, puis cliquez sur « Tester » pour pouvoir terminer.",
              "Enter your TMDB key, then click “Test” to be able to finish.",
            )}
      </AlertDescription>
    </Alert>
  );
}
