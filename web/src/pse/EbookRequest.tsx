import { useState } from "react";
import { Button } from "@braedonsaunders/appkit-ui";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const base = "/pse/audiobook-tts/ebookrequest";
const field = "w-full rounded border border-border bg-surface p-2";
type Connection = { url: string; hasToken: boolean };
type Book = { revision: string; id: string; title: string; author: string };
type Controls = { busy: boolean; run: (work: () => Promise<void>) => Promise<void> };

export function EbookRequestSettings({ busy, run }: Controls) {
  const [loading, setLoading] = useState(false);
  const [saved, setSaved] = useState<Connection>();
  const [url, setURL] = useState("");
  const [token, setToken] = useState("");
  const [notice, setNotice] = useState("");
  async function save(remove: boolean) {
    setNotice("");
    const c = await apiFetch<Connection>(base + "/settings", {
      method: "PUT",
      body: JSON.stringify(remove ? { url: "", token: "" } : { url: url.trim(), token }),
    });
    setSaved(c);
    setURL(c.url);
    setToken("");
    setNotice(
      c.hasToken
        ? L(
            "Connexion enregistrée. Retrouvez vos EPUB dans la conversion avec Piper local.",
            "Connection saved. Find your EPUBs in local Piper conversion.",
          )
        : L("Connexion supprimée.", "Connection removed."),
    );
  }
  if (!saved)
    return (
      <Button
        disabled={busy}
        onClick={() =>
          void run(async () => {
            setLoading(true);
            try {
              const c = await apiFetch<Connection>(base + "/settings");
              setSaved(c);
              setURL(c.url);
            } finally {
              setLoading(false);
            }
          })
        }
      >
        {loading
          ? L("Chargement…", "Loading…")
          : L("Configurer EbookRequest", "Configure EbookRequest")}
      </Button>
    );
  return (
    <form
      className="space-y-3 rounded border border-border p-3"
      onSubmit={(e) => {
        e.preventDefault();
        void run(() => save(false));
      }}
    >
      <h4 className="font-medium">EbookRequest</h4>
      <p className="text-sm text-fg-muted">
        {L(
          "Pour convertir vos EPUB terminés avec Piper local, copiez le jeton personnel dans Paramètres > Token d'accès sur votre instance. Utilisez un compte dédié. HTTPS est obligatoire hors boucle locale.",
          "To convert completed EPUBs with local Piper, copy your personal token from Settings > Access token on your instance. Use a dedicated account. HTTPS is required outside loopback.",
        )}
      </p>
      <label>
        {L("URL de l’instance EbookRequest", "EbookRequest instance URL")}
        <input
          type="url"
          required
          className={field}
          value={url}
          onChange={(e) => {
            setURL(e.target.value);
            setNotice("");
          }}
        />
      </label>
      <label>
        {L("Jeton personnel EbookRequest", "EbookRequest personal token")}
        <input
          type="password"
          autoComplete="new-password"
          className={field}
          value={token}
          required={!saved.hasToken || saved.url !== url.trim()}
          placeholder={
            saved.hasToken && saved.url === url.trim()
              ? L("Conserver le jeton enregistré", "Keep saved token")
              : ""
          }
          onChange={(e) => {
            setToken(e.target.value);
            setNotice("");
          }}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={busy}>
          {L("Enregistrer EbookRequest", "Save EbookRequest")}
        </Button>
        {saved.hasToken && (
          <Button
            type="button"
            variant="outline"
            disabled={busy}
            onClick={() => void run(() => save(true))}
          >
            {L("Déconnecter EbookRequest", "Disconnect EbookRequest")}
          </Button>
        )}
      </div>
      {saved.hasToken && /^https?:\/\//i.test(saved.url) && (
        <a className="underline" target="_blank" rel="noopener noreferrer" href={saved.url}>
          {L("Ouvrir EbookRequest pour demander un livre", "Open EbookRequest to request a book")}
        </a>
      )}
      {notice && <p role="status">{notice}</p>}
    </form>
  );
}

export function EbookRequestImport({
  busy,
  run,
  voice,
  refresh,
}: Controls & { voice: string; refresh: (id: string) => Promise<void> }) {
  const [books, setBooks] = useState<Book[]>();
  const [loading, setLoading] = useState(false);
  const [id, setID] = useState("");
  const [q, setQ] = useState("");
  const matches = books?.filter((b) =>
    (b.title + " " + b.author).toLowerCase().includes(q.trim().toLowerCase()),
  );
  return (
    <section className="space-y-2 rounded border border-border p-3">
      <Button
        variant="outline"
        disabled={busy}
        onClick={() =>
          void run(async () => {
            setID("");
            setQ("");
            setBooks(undefined);
            setLoading(true);
            try {
              setBooks(await apiFetch<Book[]>(base + "/books"));
            } finally {
              setLoading(false);
            }
          })
        }
      >
        {loading
          ? L("Chargement…", "Loading…")
          : L("Lister mes EPUB EbookRequest", "List my EbookRequest EPUBs")}
      </Button>
      {books?.length === 0 && (
        <p>
          {L(
            "Aucun EPUB joint à vos demandes terminées.",
            "No EPUB attached to your completed requests.",
          )}
        </p>
      )}
      {!!books?.length && (
        <>
          <label>
            {L("Filtrer par titre ou auteur", "Filter by title or author")}
            <input
              type="search"
              className={field}
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setID("");
              }}
            />
          </label>
          <label>
            {L("EPUB à convertir", "EPUB to convert")}
            <select className={field} value={id} onChange={(e) => setID(e.target.value)}>
              <option value="">{L("Choisir un livre", "Choose a book")}</option>
              {matches?.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.title} · {b.author}
                </option>
              ))}
            </select>
          </label>
          <p className="text-sm text-fg-muted">
            {L(
              "Remix téléchargera ce livre depuis EbookRequest et le confiera à Piper local avec la voix sélectionnée. Limite de 25 Mio.",
              "Remix will download this book from EbookRequest and send it to local Piper with the selected voice. Limit of 25 MiB.",
            )}
          </p>
          <Button
            disabled={busy || !id || !voice}
            onClick={() =>
              void run(async () => {
                const created = await apiFetch<{ id: string }>(base + "/jobs", {
                  method: "POST",
                  body: JSON.stringify({
                    id,
                    voice,
                    revision: books?.find((b) => b.id === id)?.revision,
                  }),
                });
                setID("");
                await refresh(created.id);
              })
            }
          >
            {L("Importer et convertir avec Piper", "Import and convert with Piper")}
          </Button>
        </>
      )}
    </section>
  );
}
