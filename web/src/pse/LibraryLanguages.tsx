import {
  Badge,
  Button,
  Checkbox,
  Select,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  toast,
} from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { Link } from "react-router-dom";
import { CollapsibleBlock } from "../components/CollapsibleSections";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { BulkActions } from "./BulkActions";
import type { Counts } from "./IndexerDetails";
import {
  isSearchOff,
  levelOptions,
  setSearchPriority,
  toggleSearchOff,
  type PriorityData,
} from "./SearchPriority";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const N = (n: number) => n.toLocaleString(getLocale());

type Library = {
  id: number;
  name: string;
  status: "active" | "suspended" | "pending";
  added: number;
  counts: Counts;
};
type Summary = { libraries: Library[]; indexer: boolean };
type Page = {
  items: { title: string; year: number; state: "found" | "searched" | "never" }[];
  total: number;
  limit: number;
};

const status = (s: Library["status"]) =>
  s === "active"
    ? L("Active", "Active")
    : s === "suspended"
      ? L("Suspendue (limite dépassée)", "Suspended (above the limit)")
      : L("En attente", "Pending");

const state = (s: Page["items"][number]["state"]) =>
  s === "found"
    ? L("Source connue", "Source known")
    : s === "searched"
      ? L("Cherché, sans résultat", "Searched, nothing found")
      : L("Jamais cherché", "Never searched");

/** Bibliothèques Ether « toutes langues » et les titres que l'option ajoute. */
export function LibraryLanguages() {
  const summary = useAsync(() => apiFetch<Summary>("/pse/library-lang/"), []);
  const [open, setOpen] = useState<number>();
  const prio = useAsync(() => apiFetch<PriorityData>("/pse/themes/priority"), []);
  const [busy, setBusy] = useState(false);
  const [checked, setChecked] = useState(new Set<string>());
  // Les titres affichés sont relus après chaque action.
  const [version, setVersion] = useState(0);
  const data = summary.data;
  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    try {
      const done = await action();
      if (done) toast.success(done);
      setVersion((v) => v + 1);
      summary.reload();
      prio.reload();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };
  const level = (id: number) =>
    prio.data?.priorities?.find((p) => p.kind === "ether" && p.id === String(id))?.level ?? 0;
  const changeLevel = (lib: Library, value: number) =>
    run(async () => {
      await setSearchPriority("ether", String(lib.id), value);
      return L(`Priorité de « ${lib.name} » enregistrée`, `“${lib.name}” priority saved`);
    });
  const searchNow = (lib: Library) =>
    run(async () => {
      const res = await apiFetch<{ queued: number }>("/pse/themes/priority/search", {
        method: "POST",
        body: JSON.stringify({ kind: "ether", id: String(lib.id) }),
      });
      return L(`${res.queued} titre(s) en tête de file`, `${res.queued} title(s) queued first`);
    });
  const refresh = (lib: Library) =>
    run(async () => {
      await apiFetch(`/pse/library-lang/${lib.id}/refresh`, { method: "POST" });
      return L(`Actualisation de « ${lib.name} » lancée`, `“${lib.name}” refresh started`);
    });
  const searchOff = (id: number) => isSearchOff(prio.data, "ether", String(id));
  const toggleSearch = (lib: Library) =>
    run(() => toggleSearchOff("ether", String(lib.id), lib.name, !searchOff(lib.id)));
  const targets = (data?.libraries ?? []).map((l) => ({
    kind: "ether" as const,
    id: String(l.id),
    name: l.name,
  }));
  const check = (key: string, on: boolean) => {
    const next = new Set(checked);
    if (on) next.add(key);
    else next.delete(key);
    setChecked(next);
  };
  return (
    <CollapsibleBlock title={L("Bibliothèques en toutes langues", "All-languages libraries")}>
      <div className="space-y-3 p-4">
        {summary.error ? (
          <p role="alert">{errorMessage(summary.error)}</p>
        ) : !data ? (
          <p role="status">{L("Chargement…", "Loading…")}</p>
        ) : !data.libraries.length ? (
          <p className="text-sm text-fg-muted">
            {L(
              "Aucune bibliothèque n’a l’option. Elle s’active dans les réglages d’une bibliothèque.",
              "No library has the option. Turn it on in a library's settings.",
            )}
          </p>
        ) : (
          <>
            <p className="text-sm text-fg-muted">
              {data.indexer
                ? L(
                    "La recherche automatique est active. Seuls les 2 000 premiers titres prioritaires du serveur passent avant le reste du catalogue.",
                    "Automatic search is on. Only the first 2,000 priority titles of the server go ahead of the rest of the catalogue.",
                  )
                : L(
                    "La recherche automatique est désactivée : ces titres ne sont pas cherchés.",
                    "Automatic search is off: these titles are not searched.",
                  )}
            </p>
            <BulkActions
              targets={targets}
              checked={checked}
              setChecked={setChecked}
              isOff={(t) => searchOff(Number(t.id))}
              refresh={async (selected) => {
                for (const t of selected)
                  await apiFetch(`/pse/library-lang/${t.id}/refresh`, { method: "POST" });
              }}
              onDone={() => {
                setVersion((v) => v + 1);
                summary.reload();
                prio.reload();
              }}
              disabled={busy || !prio.data}
              onBusy={setBusy}
            />
            {data.libraries.map((lib) => (
              <div key={lib.id} className="space-y-2 rounded-lg border border-border p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
                    <Checkbox
                      aria-label={L(`Sélectionner ${lib.name}`, `Select ${lib.name}`)}
                      checked={checked.has(`ether:${lib.id}`)}
                      onChange={(e) => check(`ether:${lib.id}`, e.currentTarget.checked)}
                    />
                    <Link className="underline" to={`/libraries/${lib.id}/settings`}>
                      {lib.name}
                    </Link>
                    <Badge variant="secondary">{status(lib.status)}</Badge>
                    {searchOff(lib.id) ? (
                      <Badge variant="secondary">
                        {L("Recherche désactivée", "Search disabled")}
                      </Badge>
                    ) : null}
                    <span className="text-xs font-normal text-fg-muted">
                      {L(
                        `${N(lib.added)} titre(s) ajouté(s) par l’option`,
                        `${N(lib.added)} title(s) added by the option`,
                      )}
                    </span>
                  </span>
                  <Button
                    size="sm"
                    variant="outline"
                    aria-expanded={open === lib.id}
                    onClick={() => setOpen(open === lib.id ? undefined : lib.id)}
                  >
                    {open === lib.id
                      ? L("Masquer les titres", "Hide titles")
                      : L("Voir les titres", "Show titles")}
                  </Button>
                </div>
                <p className="text-xs text-fg-muted">
                  {L(
                    `${N(lib.counts.titles)} au catalogue · ${N(lib.counts.indexed)} recherchés · ${N(lib.counts.found)} avec release · ${N(lib.counts.playable)} affichés`,
                    `${N(lib.counts.titles)} in catalogue · ${N(lib.counts.indexed)} searched · ${N(lib.counts.found)} with releases · ${N(lib.counts.playable)} shown`,
                  )}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                  <Select
                    className="h-9 w-72 max-w-full text-sm"
                    aria-label={L(`Priorité de ${lib.name}`, `${lib.name} priority`)}
                    value={String(level(lib.id))}
                    disabled={busy || !prio.data}
                    onChange={(e) => void changeLevel(lib, Number(e.target.value))}
                  >
                    {levelOptions().map((o) => (
                      <option key={o.value} value={o.value}>
                        {o.label}
                      </option>
                    ))}
                  </Select>
                  <Button
                    size="sm"
                    disabled={busy || searchOff(lib.id)}
                    onClick={() => void searchNow(lib)}
                  >
                    {L("Chercher maintenant", "Search now")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void refresh(lib)}
                  >
                    {L("Actualiser", "Refresh")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void toggleSearch(lib)}
                  >
                    {searchOff(lib.id)
                      ? L("Activer la recherche", "Enable search")
                      : L("Désactiver la recherche", "Disable search")}
                  </Button>
                </div>
                {open === lib.id ? <Titles key={version} id={lib.id} /> : null}
              </div>
            ))}
          </>
        )}
      </div>
    </CollapsibleBlock>
  );
}

function Titles({ id }: { id: number }) {
  const [page, setPage] = useState(0);
  const result = useAsync(
    () => apiFetch<Page>(`/pse/library-lang/${id}?offset=${page * 50}`),
    [id, page],
  );
  if (result.error) return <p role="alert">{errorMessage(result.error)}</p>;
  const data = result.data;
  if (!data) return <p role="status">{L("Chargement…", "Loading…")}</p>;
  const pages = Math.max(1, Math.ceil(data.total / data.limit));
  return (
    <div className="space-y-2">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{L("Titre", "Title")}</TableHead>
            <TableHead>{L("Année", "Year")}</TableHead>
            <TableHead>{L("Indexation", "Indexing")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {data.items.map((item, i) => (
            <TableRow key={`${page}-${i}`}>
              <TableCell>{item.title}</TableCell>
              <TableCell>{item.year || "—"}</TableCell>
              <TableCell>{state(item.state)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <div className="flex flex-wrap items-center gap-3">
        <Button size="sm" disabled={page === 0 || result.loading} onClick={() => setPage(page - 1)}>
          {L("Précédent", "Previous")}
        </Button>
        <span className="text-sm">
          Page {page + 1} / {pages}
        </span>
        <Button
          size="sm"
          disabled={page + 1 >= pages || result.loading}
          onClick={() => setPage(page + 1)}
        >
          {L("Suivant", "Next")}
        </Button>
      </div>
    </div>
  );
}
