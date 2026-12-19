import { getLocale } from "../../i18n";

export type TabState = "on" | "error";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

/** Point d’état d’une source ; le texte masqué le rend lisible hors couleur. */
export function StateDot({ state, className = "ml-1.5" }: { state: TabState; className?: string }) {
  return (
    <>
      <span
        aria-hidden="true"
        className={`${className} size-2 shrink-0 rounded-full ${state === "error" ? "bg-destructive" : "bg-success"}`}
      />
      <span className="sr-only">
        {state === "error" ? L("erreur", "error") : L("actif", "active")}
      </span>
    </>
  );
}
