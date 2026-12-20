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
  variant: "default" | "outline";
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
  /** Une phrase qui dit le rôle du groupe. */
  hint?: readonly [fr: string, en: string];
  items: readonly (readonly [id: string, fr: string, en: string])[];
};

/**
 * Navigation secondaire des sources : colonne à gauche sur grand écran, lignes qui
 * passent à la ligne sur petit écran. Les points d’état signalent les sources actives.
 */
export function SourceNav({
  groups,
  current,
  known,
  onSelect,
}: {
  groups: readonly NavGroup[];
  current: string;
  known: Record<string, TabState | undefined>;
  onSelect: (id: string) => void;
}) {
  return (
    <div className="space-y-4 lg:sticky lg:top-4">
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
            {group.hint ? (
              <p aria-hidden="true" className="text-xs text-fg-muted">
                {L(group.hint[0], group.hint[1])}
              </p>
            ) : null}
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
