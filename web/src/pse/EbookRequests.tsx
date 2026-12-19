import { useState } from "react";
import { Button } from "@braedonsaunders/appkit-ui";
import { Link } from "react-router-dom";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const base = "/pse/audiobook-tts/ebookrequest";
const input = "w-full rounded border border-border bg-surface p-2";
type Book = { title: string; author: string };
type Entry = Book & { id: string; status: string; existing?: boolean };
const state = (s: string) =>
  ({
    pending: L("En attente", "Pending"),
    completed: L("Terminée", "Completed"),
    reported: L("Signalée", "Reported"),
    canceled: L("Annulée", "Canceled"),
  })[s] ?? L("À vérifier", "Check status");
export function EbookRequests({ downloads = true }: { downloads?: boolean }) {
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [q, setQ] = useState("");
  const [books, setBooks] = useState<Book[]>();
  const [title, setTitle] = useState("");
  const [author, setAuthor] = useState("");
  const [confirm, setConfirm] = useState("");
  const [entries, setEntries] = useState<Entry[]>();
  async function run(work: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await work();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <details className="space-y-3 rounded border border-border p-4">
      <summary className="cursor-pointer font-semibold">
        {!downloads
          ? L("Mes demandes EbookRequest", "My EbookRequest requests")
          : L("Demander un ebook avec EbookRequest", "Request an ebook with EbookRequest")}
      </summary>
      {downloads && (
        <>
          <p className="text-sm">
            {L(
              "Recherchez un livre ou saisissez son titre et son auteur. Piper est facultatif.",
              "Search for a book or enter its title and author. Piper is optional.",
            )}{" "}
            <Link className="underline" to="/remix/sources?source=books">
              {L("Configurer EbookRequest", "Configure EbookRequest")}
            </Link>
          </p>
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () => {
                setBooks(undefined);
                setConfirm("");
                setBooks(
                  await apiFetch<Book[]>(base + "/search?q=" + encodeURIComponent(q.trim())),
                );
              });
            }}
          >
            <label className="flex-1">
              {L("Titre, auteur ou ISBN", "Title, author or ISBN")}
              <input
                className={input}
                type="search"
                required
                minLength={2}
                maxLength={200}
                disabled={busy}
                value={q}
                onChange={(e) => {
                  setQ(e.target.value);
                  setBooks(undefined);
                  setConfirm("");
                }}
              />
            </label>
            <Button disabled={busy || q.trim().length < 2} type="submit" variant="outline">
              {L("Rechercher dans EbookRequest", "Search EbookRequest")}
            </Button>
          </form>
          {books?.length === 0 && (
            <p>
              {L(
                "Aucun résultat. Vous pouvez saisir le livre ci-dessous.",
                "No results. You can enter the book below.",
              )}
            </p>
          )}
          <ul>
            {books?.map((b, i) => (
              <li key={i}>
                <button
                  disabled={busy}
                  type="button"
                  className="py-1 text-left underline"
                  onClick={() => {
                    setTitle(b.title);
                    setAuthor(b.author);
                    setConfirm("");
                    setNotice("");
                    setError("");
                  }}
                >
                  {b.title} · {b.author || L("Auteur à préciser", "Enter author")}
                </button>
              </li>
            ))}
          </ul>
          <form
            className="space-y-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (!confirm) {
                void run(async () => {
                  const { revision } = await apiFetch<{ revision: string }>(base + "/confirmation");
                  setConfirm(revision);
                });
                return;
              }
              void run(async () => {
                setConfirm("");
                const r = await apiFetch<Entry>(base + "/requests", {
                  method: "POST",
                  body: JSON.stringify({
                    title: title.trim(),
                    author: author.trim(),
                    revision: confirm,
                  }),
                });
                setNotice(
                  (r.existing
                    ? L("Demande déjà présente", "Already requested")
                    : L("Demande envoyée", "Request submitted")) +
                    " · " +
                    r.title +
                    " · " +
                    state(r.status),
                );
                setEntries((prev) =>
                  prev ? [r, ...prev.filter((b) => b.id !== r.id)] : undefined,
                );
                setTitle("");
                setAuthor("");
                setBooks(undefined);
              });
            }}
          >
            <div className="grid gap-3 sm:grid-cols-2">
              <label>
                {L("Titre du livre", "Book title")}
                <input
                  required
                  maxLength={200}
                  disabled={busy}
                  className={input}
                  value={title}
                  onChange={(e) => {
                    setTitle(e.target.value);
                    setConfirm("");
                  }}
                />
              </label>
              <label>
                {L("Auteur du livre", "Book author")}
                <input
                  required
                  maxLength={200}
                  disabled={busy}
                  className={input}
                  value={author}
                  onChange={(e) => {
                    setAuthor(e.target.value);
                    setConfirm("");
                  }}
                />
              </label>
            </div>
            {confirm && (
              <p role="status">
                {L(
                  "La demande peut consommer votre quota et déclencher les connecteurs configurés dans EbookRequest.",
                  "This request may use your quota and trigger the connectors configured in EbookRequest.",
                )}{" "}
                <strong>
                  {title} · {author} · EPUB
                </strong>
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              <Button disabled={busy || !title.trim() || !author.trim()} type="submit">
                {confirm
                  ? L("Confirmer l’envoi", "Confirm request")
                  : L("Demander en EPUB", "Request EPUB")}
              </Button>
              {confirm && (
                <Button type="button" variant="outline" onClick={() => setConfirm("")}>
                  {L("Annuler", "Cancel")}
                </Button>
              )}
            </div>
          </form>
        </>
      )}
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
      <Button
        disabled={busy}
        variant="outline"
        onClick={() =>
          void run(async () => {
            setConfirm("");
            setEntries(await apiFetch<Entry[]>(base + "/requests"));
          })
        }
      >
        {L("Actualiser mes demandes", "Refresh my requests")}
      </Button>
      {entries?.length === 0 && <p>{L("Aucune demande d’ebook.", "No ebook requests.")}</p>}
      <ul>
        {entries?.map((b) => (
          <li key={b.id}>
            {b.title} · {b.author} · {state(b.status)}
          </li>
        ))}
      </ul>
      {downloads && entries?.some((b) => b.status === "completed") && (
        <p>
          {L(
            "Pour les EPUB joints, ouvrez la conversion audio avec Piper local et listez vos livres.",
            "For attached EPUBs, open audio conversion with local Piper and list your books.",
          )}
        </p>
      )}
    </details>
  );
}
