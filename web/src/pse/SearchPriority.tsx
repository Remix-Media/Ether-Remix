import type { Counts } from "./IndexerDetails";
import {
  Badge,
  Button,
  Checkbox,
  Input,
  Select,
  confirmDialog,
  toast,
} from "@braedonsaunders/appkit-ui";
import { useEffect, useMemo, useState } from "react";
import { CollapsibleBlock } from "../components/CollapsibleSections";
import { getLocale } from "../i18n";
import { api, apiFetch } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { BulkActions, targetKey } from "./BulkActions";
import type { ThemeData } from "./ThemeLibraries";

/**
 * Priorité de recherche de releases, par collection ou bibliothèque
 * (internal/pse/themes/priority.go). Voir la section « Délais » du README.
 */

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const ENDPOINT = "/pse/themes/";
const VISIBLE = 50;
/** Prévient la liste qu'un import vient de changer les priorités. */
export const PRIORITY_CHANGED = "pse-search-priority-changed";

export type TargetKind = "collection" | "library" | "ether";

interface PriorityRow {
  kind: TargetKind;
  id: string;
  level: number;
  titles: number;
}

export interface PriorityData {
  priorities?: PriorityRow[];
  total?: number;
  max?: number;
  /** Cibles dont la recherche est désactivée. */
  off?: { kind: TargetKind; id: string }[];
}

export interface Target {
  kind: TargetKind;
  id: string;
  name: string;
  collections: string[];
  level: number;
  titles?: number;
}

export const levelOptions = () => [
  { value: 0, label: L("Normale", "Normal") },
  {
    value: 1,
    label: L(
      "Prioritaire (sans release : retente après 1 jour)",
      "High (no release: retry after 1 day)",
    ),
  },
  {
    value: 2,
    label: L(
      "Maximale (sans release : retente après 6 h)",
      "Maximum (no release: retry after 6 h)",
    ),
  },
];

/** Applique un niveau à une collection ou une bibliothèque. */
export function setSearchPriority(kind: TargetKind, id: string, level: number) {
  return apiFetch<PriorityData>(ENDPOINT + "priority", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ kind, id, level }),
  });
}

export const isSearchOff = (data: PriorityData | null | undefined, kind: TargetKind, id: string) =>
  Boolean(data?.off?.some((t) => t.kind === kind && t.id === id));

/**
 * Désactive ou réactive la recherche d'une cible ; la désactivation est
 * confirmée. Renvoie le message à afficher, ou "" si elle est annulée.
 */
export async function toggleSearchOff(kind: TargetKind, id: string, name: string, off: boolean) {
  if (off) {
    const ok = await confirmDialog({
      title: L(`Désactiver la recherche de « ${name} » ?`, `Disable search for “${name}”?`),
      message: L(
        "L’indexeur ne cherchera plus aucun de ses titres, y compris ceux présents aussi dans une autre collection ou bibliothèque. Ils restent affichés, la lecture garde sa propre recherche et les imports ne changent pas.",
        "The indexer will no longer search any of its titles, including those also in another collection or library. They stay visible, playback still searches and imports are unchanged.",
      ),
      confirmLabel: L("Désactiver", "Disable"),
      cancelLabel: L("Annuler", "Cancel"),
    });
    if (!ok) return "";
  }
  await apiFetch(ENDPOINT + "priority/off", {
    method: "PUT",
    body: JSON.stringify({ kind, id, off }),
  });
  return off
    ? L(`Recherche de « ${name} » désactivée`, `“${name}” search disabled`)
    : L(`Recherche de « ${name} » activée`, `“${name}” search enabled`);
}

/** Cibles à afficher : celles priorisées d'abord, puis par nom. */
export function buildTargets(themes: ThemeData, prio: PriorityData, query: string): Target[] {
  const rows = new Map((prio.priorities ?? []).map((p) => [`${p.kind}:${p.id}`, p]));
  const targets: Target[] = [
    ...themes.libraries.map((l) => ({
      kind: "library" as const,
      id: String(l.id),
      name: l.name,
      collections: l.collections,
    })),
    ...themes.collections.map((c) => ({
      kind: "collection" as const,
      id: c.id,
      name: c.name,
      collections: [c.id],
    })),
  ].map((t) => {
    const row = rows.get(`${t.kind}:${t.id}`);
    return { ...t, level: row?.level ?? 0, titles: row?.titles };
  });
  const q = query.trim().toLowerCase();
  return targets
    .filter((t) => !q || t.name.toLowerCase().includes(q))
    .sort((a, b) => b.level - a.level || a.name.localeCompare(b.name));
}

export function SearchPriority() {
  const coverage = useAsync(
    () =>
      apiFetch<{
        libraries: (Counts & { id: string })[] | null;
        collections: (Counts & { id: string })[] | null;
      }>("/pse/indexer/details"),
    [],
  );
  const themes = useAsync(() => apiFetch<ThemeData>(ENDPOINT), []);
  const prio = useAsync(() => apiFetch<PriorityData>(ENDPOINT + "priority"), []);
  const [query, setQuery] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [checked, setChecked] = useState(new Set<string>());
  const reloadThemes = themes.reload;
  const reloadPrio = prio.reload;

  useEffect(() => {
    const again = () => {
      reloadThemes();
      reloadPrio();
    };
    window.addEventListener(PRIORITY_CHANGED, again);
    return () => window.removeEventListener(PRIORITY_CHANGED, again);
  }, [reloadThemes, reloadPrio]);

  const targets = useMemo(
    () => (themes.data && prio.data ? buildTargets(themes.data, prio.data, query) : []),
    [themes.data, prio.data, query],
  );
  if (!themes.data || !prio.data) return null;

  const run = async (t: Target, action: () => Promise<string>) => {
    setBusy(`${t.kind}:${t.id}`);
    try {
      const done = await action();
      if (done) toast.success(done);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(null);
    }
  };

  const changeLevel = (t: Target, level: number) =>
    run(t, async () => {
      await setSearchPriority(t.kind, t.id, level);
      prio.reload();
      return L(`Priorité de « ${t.name} » enregistrée`, `“${t.name}” priority saved`);
    });

  const searchNow = (t: Target) =>
    run(t, async () => {
      const res = await apiFetch<{ queued: number }>(ENDPOINT + "priority/search", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ kind: t.kind, id: t.id }),
      });
      return L(`${res.queued} titre(s) en tête de file`, `${res.queued} title(s) queued first`);
    });

  const toggleOff = (t: Target) =>
    run(t, async () => {
      const done = await toggleSearchOff(
        t.kind,
        t.id,
        t.name,
        !isSearchOff(prio.data, t.kind, t.id),
      );
      prio.reload();
      return done;
    });

  const refresh = (t: Target) =>
    run(t, async () => {
      for (const id of t.collections) await api.rebuildCollection(id);
      return L(`Actualisation de « ${t.name} » lancée`, `“${t.name}” refresh started`);
    });

  const check = (key: string, on: boolean) => {
    const next = new Set(checked);
    if (on) next.add(key);
    else next.delete(key);
    setChecked(next);
  };

  const total = prio.data.total ?? 0;
  const max = prio.data.max ?? 0;
  return (
    <CollapsibleBlock title={L("Indexation des collections", "Collection indexing")}>
      <div className="p-4">
        <p className="mb-4 text-sm text-fg-muted">
          {L(
            "Cherche les releases de certaines collections ou bibliothèques avant le reste. Les limites de chaque source restent appliquées.",
            "Searches releases for chosen collections or libraries before the rest. Each source’s limits still apply.",
          )}
        </p>
        <div className="space-y-3">
          <p className="text-xs text-fg-muted">
            {L(
              "Recherchés = titres déjà interrogés, même sans résultat. Avec release = au moins un résultat ; Affichés = critères du catalogue respectés. Les collections peuvent partager des titres : ne pas additionner ces nombres.",
              "Searched = queried titles, even without results. With releases = at least one result; Shown = catalogue criteria met. Collections can overlap: do not add these counts.",
            )}
          </p>
          <Button size="sm" variant="outline" onClick={() => void coverage.reload()}>
            {L("Actualiser les compteurs", "Refresh counts")}
          </Button>
          <p className="text-sm">
            {L(`${total} titre(s) prioritaire(s)`, `${total} priority title(s)`)}
            {max > 0 && total > max
              ? L(
                  ` : seuls les ${max} premiers sont traités en priorité.`,
                  `: only the first ${max} are prioritized.`,
                )
              : ""}
          </p>
          <Input
            className="h-9 w-full max-w-md"
            aria-label={L("Filtrer", "Filter")}
            placeholder={L("Filtrer par nom…", "Filter by name…")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <BulkActions
            targets={targets}
            checked={checked}
            setChecked={setChecked}
            isOff={(t) => isSearchOff(prio.data, t.kind, t.id)}
            refresh={async (selected) => {
              for (const id of new Set(selected.flatMap((t) => t.collections)))
                await api.rebuildCollection(id);
            }}
            onDone={() => prio.reload()}
            disabled={busy !== null}
          />
          {targets.slice(0, VISIBLE).map((t) => {
            const key = targetKey(t);
            const counts = (
              t.kind === "library" ? coverage.data?.libraries : coverage.data?.collections
            )?.find((r) => String(r.id) === t.id);
            return (
              <div
                key={key}
                data-priority-target={key}
                className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border p-3"
              >
                <span className="flex min-w-0 flex-wrap items-center gap-2 text-sm font-medium">
                  <Checkbox
                    aria-label={L(`Sélectionner ${t.name}`, `Select ${t.name}`)}
                    checked={checked.has(key)}
                    onChange={(e) => check(key, e.currentTarget.checked)}
                  />
                  {t.name}
                  <Badge variant="secondary">
                    {t.kind === "library"
                      ? L("Bibliothèque", "Library")
                      : L("Collection", "Collection")}
                  </Badge>
                  {isSearchOff(prio.data, t.kind, t.id) ? (
                    <Badge variant="secondary">
                      {L("Recherche désactivée", "Search disabled")}
                    </Badge>
                  ) : null}
                  <span className="w-full text-xs font-normal text-fg-muted">
                    {counts
                      ? L(
                          `${counts.titles} au catalogue · ${counts.indexed} recherchés · ${counts.found} avec release · ${counts.playable} affichés`,
                          `${counts.titles} in catalogue · ${counts.indexed} searched · ${counts.found} with releases · ${counts.playable} shown`,
                        )
                      : L(
                          "Comptages indisponibles ou en cours de chargement",
                          "Counts unavailable or loading",
                        )}
                  </span>
                </span>
                <span className="flex flex-wrap items-center gap-2">
                  <Select
                    className="h-9 w-72 max-w-full text-sm"
                    aria-label={L(`Priorité de ${t.name}`, `${t.name} priority`)}
                    value={String(t.level)}
                    disabled={busy !== null}
                    onChange={(e) => void changeLevel(t, Number(e.target.value))}
                  >
                    {levelOptions().map((o) => (
                      <option key={o.value} value={o.value}>
                        {o.label}
                      </option>
                    ))}
                  </Select>
                  <Button
                    size="sm"
                    disabled={busy !== null || isSearchOff(prio.data, t.kind, t.id)}
                    onClick={() => void searchNow(t)}
                  >
                    {L("Chercher maintenant", "Search now")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy !== null}
                    onClick={() => void refresh(t)}
                  >
                    {L("Actualiser", "Refresh")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy !== null}
                    onClick={() => void toggleOff(t)}
                  >
                    {isSearchOff(prio.data, t.kind, t.id)
                      ? L("Activer la recherche", "Enable search")
                      : L("Désactiver la recherche", "Disable search")}
                  </Button>
                </span>
              </div>
            );
          })}
          {targets.length > VISIBLE ? (
            <p className="text-xs text-fg-muted">
              {L(
                `${VISIBLE} affichées sur ${targets.length} : filtrez pour trouver les autres.`,
                `Showing ${VISIBLE} of ${targets.length}: filter to find the others.`,
              )}
            </p>
          ) : null}
        </div>
      </div>
    </CollapsibleBlock>
  );
}
