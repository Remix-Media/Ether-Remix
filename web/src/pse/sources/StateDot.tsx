import { getLocale } from "../../i18n";

export type TabState = "on" | "error";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

/** Point d’état d’une source ; le texte masqué le rend lisible hors couleur. */
export function StateDot({ state }: { state: TabState }) {
  return (
    <>
      <span
        aria-hidden="true"
        className={`ml-1.5 size-2 shrink-0 rounded-full ${state === "error" ? "bg-destructive" : "bg-success"}`}
      />
      <span className="sr-only">
        {state === "error" ? L("erreur", "error") : L("actif", "active")}
      </span>
    </>
  );
}
