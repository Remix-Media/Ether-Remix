import { useEffect, useState } from "react";
import { Button } from "@braedonsaunders/appkit-ui";
import { Link } from "react-router-dom";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
type Book = {
  asin: string;
  title: string;
  authors: { name: string }[];
  narrators: { name: string }[];
  runtimeLengthMin: number;
  language: string;
  region: string;
  publisherName: string;
  releaseDate: string;
  summary: string;
  seriesPrimary?: { name: string; position: string };
};
type Local = {
  root: string;
  id: string;
  title: string;
  author: string;
  narrator: string;
  asin: string;
  duration: number;
  matched?: Book;
};
type Result = { books: Book[]; stale?: boolean; applied?: boolean; reason?: string };
const base = "/pse/audiobook-metadata/";
const input = "rounded border border-border bg-surface p-2";
export function AudiobookMetadata({ enabled, expert }: { enabled: boolean; expert: boolean }) {
  const [locals, setLocals] = useState<Local[]>([]);
  const [selected, setSelected] = useState("");
  const [query, setQuery] = useState("");
  const [asin, setASIN] = useState("");
  const [results, setResults] = useState<Book[]>([]);
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [cache, setCache] = useState({ cached: 0, matches: 0, backoff: 0 });
  const local = locals.find((b) => b.root + "/" + b.id === selected);
  async function refresh() {
    const [l, s] = await Promise.all([
      apiFetch<Local[]>(base + "local"),
      apiFetch<{ cache: typeof cache }>(base + "status"),
    ]);
    setLocals(l);
    setCache(s.cache);
  }
  useEffect(() => {
    let active = true;
    Promise.all([
      apiFetch<Local[]>(base + "local"),
      apiFetch<{ cache: typeof cache }>(base + "status"),
    ])
      .then(([l, s]) => {
        if (active) {
          setLocals(l);
          setCache(s.cache);
        }
      })
      .catch((e) => {
        if (active) setError(String(e));
      });
    return () => {
      active = false;
    };
  }, [enabled]);
  async function run(action: string, body: object) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const r = await apiFetch<Result | null>(base + action, {
        method: "POST",
        body: JSON.stringify(body),
      });
      if (r?.books) setResults(r.books);
      if (r?.stale)
        setNotice(
          L(
            "Cache de secours : fournisseur indisponible. Aucune nouvelle association ne sera appliquée.",
            "Fallback cache: provider unavailable. No new match will be applied.",
          ),
        );
      else if (r?.reason)
        setNotice(
          L(
            "Édition incertaine : vérifiez une correspondance manuelle.",
            "Uncertain edition: verify a manual match.",
          ),
        );
      else if (r?.applied)
        setNotice(
          L("Métadonnées appliquées au livre local.", "Metadata applied to the local book."),
        );
      else if (r?.books?.length === 0)
        setNotice(L("Aucune édition audio française trouvée.", "No French audio edition found."));
      else if (action === "remove")
        setNotice(
          L(
            "Correspondance retirée, métadonnées locales restaurées.",
            "Match removed, local metadata restored.",
          ),
        );
      await refresh();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="space-y-4 rounded border border-border p-4">
      <h3 className="font-semibold">
        {L("Identifier une édition audio française", "Identify a French audio edition")}
      </h3>
      <p className="text-sm text-fg-muted">
        {L(
          "Les métadonnées décrivent une édition. Elles ne rendent aucun livre disponible et ne déclenchent aucun téléchargement. Les fichiers, parties, chapitres intégrés et reprises restent inchangés.",
          "Metadata describes an edition. It does not make books available or trigger downloads. Files, parts, embedded chapters and resume positions stay unchanged.",
        )}
      </p>
      <p className="text-sm">
        {L("Cache local", "Local cache")}: {cache.cached} ·{" "}
        {L("Correspondances enregistrées", "Saved matches")}: {cache.matches} ·{" "}
        {L("Délai de reprise actif", "Active retry delays")}: {cache.backoff} · 7{" "}
        {L("jours", "days")}
      </p>
      {!enabled && (
        <p>
          {L(
            "Activez et enregistrez Audnexus ci-dessus pour interroger le fournisseur. Les correspondances déjà enregistrées sont conservées.",
            "Enable and save Audnexus above to query the provider. Existing saved matches are preserved.",
          )}
        </p>
      )}
      <label className="grid gap-1 text-sm">
        {L("Livre audio local", "Local audiobook")}
        <select
          className={input}
          value={selected}
          onChange={(e) => {
            setSelected(e.target.value);
            setConfirmed(false);
            setResults([]);
          }}
        >
          <option value="">
            {L(
              "Choisir un livre local (facultatif pour rechercher)",
              "Choose a local book (optional for searching)",
            )}
          </option>
          {locals.map((b) => (
            <option key={b.root + "/" + b.id} value={b.root + "/" + b.id}>
              {b.title}
              {b.matched ? " · " + b.matched.asin : ""}
            </option>
          ))}
        </select>
      </label>
      {local && (
        <div className="space-y-2 text-sm">
          <p>
            {local.author} · {local.narrator} ·{" "}
            {local.duration < 60 ? local.duration + " s" : Math.round(local.duration / 60) + " min"}{" "}
            {local.asin && " · " + local.asin}
          </p>
          <div className="flex gap-2">
            <Button
              disabled={!enabled || busy}
              onClick={() => run("identify", { root: local.root, id: local.id })}
            >
              {L("Identifier automatiquement ce livre", "Automatically identify this book")}
            </Button>
            {local.matched && (
              <Button
                disabled={busy}
                onClick={() => run("remove", { root: local.root, id: local.id })}
              >
                {L("Retirer la correspondance", "Remove match")}
              </Button>
            )}
          </div>
          <p>
            {L(
              "Sans ASIN fiable, l'identification exige un titre, un auteur, un narrateur et une durée concordants, avec un résultat unique.",
              "Without a reliable ASIN, identification requires matching title, author, narrator and duration with one unique result.",
            )}
          </p>
        </div>
      )}
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setConfirmed(false);
          run("search", { query });
        }}
      >
        <label className="grid gap-1 text-sm">
          {L("Titre ou auteur", "Title or author")}
          <input
            className={input}
            value={query}
            required
            minLength={2}
            maxLength={300}
            onChange={(e) => {
              setQuery(e.target.value);
              setConfirmed(false);
            }}
          />
        </label>
        <Button type="submit" disabled={!enabled || busy}>
          {L("Rechercher des éditions", "Search editions")}
        </Button>
      </form>
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setConfirmed(false);
          run("lookup", { asin });
        }}
      >
        <label className="grid gap-1 text-sm">
          ASIN
          <input
            className={input}
            value={asin}
            required
            maxLength={10}
            onChange={(e) => {
              setASIN(e.target.value);
              setConfirmed(false);
            }}
          />
        </label>
        <Button type="submit" disabled={!enabled || busy}>
          {L("Vérifier l'ASIN", "Check ASIN")}
        </Button>
        {expert && (
          <Button
            type="button"
            disabled={!enabled || busy || !asin}
            onClick={() => run("lookup", { asin, refresh: true })}
          >
            {L("Actualiser cette fiche", "Refresh this record")}
          </Button>
        )}
      </form>
      {local && results.length > 0 && (
        <label className="flex gap-2 text-sm">
          <input
            type="checkbox"
            checked={confirmed}
            onChange={(e) => setConfirmed(e.target.checked)}
          />
          {L(
            "J'ai vérifié l'édition audio, son narrateur et sa durée pour ce fichier local.",
            "I verified this audio edition, narrator and duration for the local file.",
          )}
        </label>
      )}
      {busy && <p role="status">{L("Interrogation en cours…", "Checking…")}</p>}
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
      <div className="space-y-3">
        {results.map((b) => (
          <article key={b.asin} className="space-y-2 rounded border border-border p-3">
            <h4 className="font-semibold">{b.title}</h4>
            <p>
              {b.authors.map((p) => p.name).join(", ")} ·{" "}
              {b.narrators?.map((p) => p.name).join(", ")}
            </p>
            <p className="text-sm">
              ASIN {b.asin} · {b.language} · {b.region.toUpperCase()} · {b.runtimeLengthMin} min ·{" "}
              {b.publisherName} · {b.releaseDate.slice(0, 10)}
            </p>
            {b.seriesPrimary && (
              <p>
                {b.seriesPrimary.name} · {b.seriesPrimary.position}
              </p>
            )}
            <p className="text-sm text-fg-muted line-clamp-4">{b.summary}</p>
            {local && (
              <Button
                disabled={!enabled || busy || !confirmed}
                onClick={() =>
                  run("apply", { root: local.root, id: local.id, asin: b.asin, manual: true })
                }
              >
                {L(
                  "Appliquer cette édition au livre local",
                  "Apply this edition to the local book",
                )}
              </Button>
            )}
          </article>
        ))}
      </div>
      <p className="text-sm text-fg-muted">
        {L(
          "Les chapitres externes ne sont pas importés : leur région et leur édition ne sont pas toujours fiables. Aucune modification du fichier original.",
          "External chapters are not imported: their region and edition are not always reliable. Original files are never modified.",
        )}
      </p>
      <Link className="underline text-sm" to="/remix/sources?source=local">
        {L("Gérer les dossiers locaux", "Manage local folders")}
      </Link>
    </section>
  );
}
