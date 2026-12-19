import { Button } from "@braedonsaunders/appkit-ui";
import { getLocale } from "../../i18n";
import { StateDot, type TabState } from "./StateDot";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

/** Élément de navigation commun : libellé tronqué, point d’état à droite. */
function NavItem({
  label,
  state,
  variant,
  selected,
  role,
  onClick,
}: {
  label: string;
  state?: TabState;
  variant: "default" | "outline" | "ghost";
  selected?: boolean;
  role?: "tab";
  onClick: () => void;
}) {
  return (
    <Button
      variant={variant}
      size="sm"
      role={role}
      aria-selected={role ? selected : undefined}
      className="h-9 min-w-0 justify-start gap-2 px-3 text-left lg:w-full"
      onClick={onClick}
    >
      <span className="min-w-0 truncate">{label}</span>
      {state ? <StateDot state={state} className="ml-auto" /> : null}
    </Button>
  );
}

export type NavGroup = {
  fr: string;
  en: string;
  items: readonly (readonly [id: string, fr: string, en: string])[];
};

/**
 * Navigation secondaire des sources : colonne à gauche sur grand écran, lignes qui
 * passent à la ligne sur petit écran. Le bandeau « Mes sources » résume les sources
 * dont l’état est connu.
 */
export function SourceNav({
  groups,
  summary,
  current,
  known,
  onSelect,
}: {
  groups: readonly NavGroup[];
  summary: readonly (readonly [id: string, fr: string, en: string])[];
  current: string;
  known: Record<string, TabState | undefined>;
  onSelect: (id: string) => void;
}) {
  return (
    <div className="space-y-4 lg:sticky lg:top-4">
      {summary.length ? (
        <div className="space-y-1" aria-label={L("Mes sources", "My sources")} role="group">
          <p className="text-xs uppercase tracking-wide text-fg-muted">
            {L("Mes sources", "My sources")}
          </p>
          <div className="flex flex-wrap gap-2 lg:flex-col lg:items-stretch lg:gap-1.5">
            {summary.map(([id, fr, en]) => (
              <NavItem
                key={id}
                label={L(fr, en)}
                state={known[id]}
                variant="ghost"
                onClick={() => onSelect(id)}
              />
            ))}
          </div>
        </div>
      ) : null}
      <nav
        role="tablist"
        className="flex flex-wrap gap-x-6 gap-y-3 lg:flex-col lg:gap-y-4"
        aria-label={L("Catégories de sources", "Source categories")}
      >
        {groups.map((group) => (
          <div
            key={group.fr}
            role="group"
            aria-label={L(group.fr, group.en)}
            className="space-y-1 lg:w-full"
          >
            <p aria-hidden="true" className="text-xs uppercase tracking-wide text-fg-muted">
              {L(group.fr, group.en)}
            </p>
            <div role="presentation" className="flex flex-wrap gap-2 lg:flex-col lg:gap-1.5">
              {group.items.map(([id, fr, en]) => (
                <NavItem
                  key={id}
                  role="tab"
                  label={L(fr, en)}
                  state={known[id]}
                  variant={id === current ? "default" : "outline"}
                  selected={id === current}
                  onClick={() => onSelect(id)}
                />
              ))}
            </div>
          </div>
        ))}
      </nav>
    </div>
  );
}
