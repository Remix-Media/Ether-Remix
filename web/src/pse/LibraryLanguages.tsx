import {
  Badge,
  Button,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { Link } from "react-router-dom";
import { CollapsibleBlock } from "../components/CollapsibleSections";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import { useAsync } from "../lib/hooks";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const N = (n: number) => n.toLocaleString(getLocale());

type Library = {
  id: number;
  name: string;
  status: "active" | "suspended" | "pending";
  added: number;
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
  const data = summary.data;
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
            {data.libraries.map((lib) => (
              <div key={lib.id} className="space-y-2 rounded-lg border border-border p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
                    <Link className="underline" to={`/libraries/${lib.id}/settings`}>
                      {lib.name}
                    </Link>
                    <Badge variant="secondary">{status(lib.status)}</Badge>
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
                {open === lib.id ? <Titles id={lib.id} /> : null}
              </div>
            ))}
            <Button size="sm" variant="outline" onClick={() => void summary.reload()}>
              {L("Actualiser", "Refresh")}
            </Button>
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
