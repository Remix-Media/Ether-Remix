import { Link } from "react-router-dom";
import { getLocale } from "../i18n";
const steps = [
  ["sources", "Mes sources", "My sources", "/remix/sources"],
  ["indexation", "Mon catalogue", "My catalog", "/remix/indexation"],
  ["lecture", "Ma lecture", "My playback", "/remix/lecture?view=priorites"],
] as const;
export function SourceSteps({ current }: { current: string }) {
  const fr = getLocale().startsWith("fr");
  return (
    <nav
      className="grid gap-2 sm:grid-cols-3"
      aria-label={fr ? "Parcours des sources" : "Source setup"}
    >
      {steps.map(([id, label, en, url], i) => (
        <Link
          key={id}
          to={url}
          aria-current={current === id ? "step" : undefined}
          className={
            "rounded-lg border p-3 text-sm hover:bg-surface " +
            (current === id ? "font-semibold border-current" : "border-border text-fg-muted")
          }
        >
          <span className="mr-2 tabular-nums">{i + 1}.</span>
          {fr ? label : en}
        </Link>
      ))}
    </nav>
  );
}
