import { useEffect, useState } from "react";
import { Button } from "@braedonsaunders/appkit-ui";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const field = "w-full rounded border border-border bg-surface p-2";
type Settings = { provider: string; url: string; hasToken: boolean; token?: string };
type Book = {
  ticket: string;
  id: string;
  title: string;
  author: string;
  narrator?: string;
  language: string;
};
type Request = { id: string; title: string; provider: string; status: string; remoteId: string };
const base = "/pse/books/";
export function BookAcquisition() {
  const [settings, setSettings] = useState<Settings>({ provider: "", url: "", hasToken: false });
  const [token, setToken] = useState("");
  const [saved, setSaved] = useState({ provider: "", url: "" });
  const dirty = settings.provider !== saved.provider || settings.url !== saved.url || token !== "";
  const [query, setQuery] = useState("");
  const [books, setBooks] = useState<Book[]>([]);
  const [requests, setRequests] = useState<Request[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [searched, setSearched] = useState(false);
  useEffect(() => {
    let active = true;
    Promise.all([apiFetch<Settings>(base + "settings"), apiFetch<Request[]>(base + "requests")])
      .then(([s, r]) => {
        if (active) {
          setSettings(s);
          setSaved(s);
          setRequests(r);
        }
      })
      .catch((e) => {
        if (active) setError(String(e));
      });
    return () => {
      active = false;
    };
  }, []);
  async function run(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await fn();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="space-y-4">
      <h3 className="font-semibold">{L("Acquisition de livres audio", "Audiobook acquisition")}</h3>
      <p className="text-sm text-fg-muted">
        {L(
          "Choisissez un service pour rechercher des éditions françaises et envoyer des demandes. Ces actions sont réservées à l'administration. Un seul service est actif à la fois.",
          "Choose a service to find French editions and send requests. These actions are administrator-only. Only one service is active at a time.",
        )}
      </p>
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          void run(async () => {
            const saved = await apiFetch<Settings>(base + "settings", {
              method: "PUT",
              body: JSON.stringify({ ...settings, token }),
            });
            setSettings(saved);
            setSaved(saved);
            setToken("");
            setBooks([]);
            setSearched(false);
            setNotice(L("Réglages enregistrés.", "Settings saved."));
          });
        }}
      >
        <label>
          {L("Service actif", "Active service")}
          <select
            className={field}
            value={settings.provider}
            onChange={(e) => setSettings({ ...settings, provider: e.target.value })}
          >
            <option value="">{L("Désactivé", "Disabled")}</option>
            <option value="readmeabook">ReadMeABook</option>
            <option value="shelfmark">Shelfmark</option>
          </select>
        </label>
        <label>
          URL
          <input
            className={field}
            type="url"
            required={!!settings.provider}
            value={settings.url}
            placeholder="https://books.example.com"
            onChange={(e) => setSettings({ ...settings, url: e.target.value })}
          />
        </label>
        <label>
          {L("Jeton API", "API token")}
          <input
            className={field}
            type="password"
            autoComplete="new-password"
            value={token}
            placeholder={
              settings.hasToken
                ? L("Enregistré ; laisser vide pour le conserver", "Saved; leave empty to keep it")
                : ""
            }
            onChange={(e) => setToken(e.target.value)}
          />
        </label>
        <div className="flex gap-2">
          <Button type="submit" disabled={busy}>
            {L("Enregistrer", "Save")}
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={busy || dirty || !settings.provider}
            onClick={() =>
              void run(async () => {
                await apiFetch(base + "test", { method: "POST" });
                setNotice(L("Connexion réussie.", "Connection successful."));
              })
            }
          >
            {L("Tester la connexion enregistrée", "Test saved connection")}
          </Button>
        </div>
      </form>
      {settings.provider === "readmeabook" && (
        <p className="text-sm text-fg-muted">
          {L(
            "Configurez Audible France et le filtre français dans ReadMeABook.",
            "Configure Audible France and the French filter in ReadMeABook.",
          )}
        </p>
      )}
      {settings.provider === "shelfmark" && (
        <p className="text-sm text-fg-muted">
          {L(
            "Shelfmark reçoit une demande de livre audio. Choisissez ensuite la release et validez l'acquisition dans Shelfmark ; une fiche française peut décrire le livre papier plutôt qu'une édition audio précise. Activez les demandes et créez un compte administrateur dans Shelfmark.",
            "Shelfmark receives an audiobook request. Select the release and approve acquisition in Shelfmark; French metadata may describe the print book rather than a specific audio edition. Enable requests and create an administrator account in Shelfmark.",
          )}
        </p>
      )}
      <p className="text-sm text-fg-muted">
        {L(
          "Montez le dossier de sortie du service dans Remix, puis ajoutez-le dans Sources > Fichiers locaux avec le type Livres audio. Un statut externe terminé ne garantit pas que le fichier est déjà lisible dans Remix.",
          "Mount the service output folder in Remix, then add it under Sources > Local files as Audiobooks. A completed external status does not guarantee that the file is already playable in Remix.",
        )}
      </p>
      {error && (
        <p role="alert" className="text-danger">
          {error}
        </p>
      )}
      {notice && <p role="status">{notice}</p>}
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          void run(async () => {
            setBooks(await apiFetch<Book[]>(base + "search?q=" + encodeURIComponent(query)));
            setSearched(true);
          });
        }}
      >
        <input
          aria-label={L("Titre ou auteur", "Title or author")}
          className={field}
          value={query}
          minLength={2}
          maxLength={200}
          required
          onChange={(e) => setQuery(e.target.value)}
        />
        <Button disabled={busy || dirty || !settings.provider}>
          {L("Rechercher en français", "Search in French")}
        </Button>
      </form>
      {searched && books.length === 0 && (
        <p>
          {L(
            "Aucune édition explicitement française sur cette page. Les langues inconnues sont exclues.",
            "No explicitly French edition on this page. Unknown languages are excluded.",
          )}
        </p>
      )}
      {books.map((b) => (
        <div
          key={b.ticket}
          className="flex items-center justify-between gap-3 rounded border border-border p-3"
        >
          <div>
            <strong>{b.title}</strong>
            <p>
              {b.author}
              {b.narrator ? ` · ${b.narrator}` : ""} · FR
            </p>
          </div>
          <Button
            disabled={busy || dirty}
            onClick={() =>
              void run(async () => {
                const r = await apiFetch<Request>(base + "requests", {
                  method: "POST",
                  body: JSON.stringify({ ticket: b.ticket }),
                });
                setRequests(await apiFetch<Request[]>(base + "requests"));
                setNotice(
                  r.status === "uncertain"
                    ? L(
                        "Réception incertaine : vérifiez le service avant toute nouvelle demande.",
                        "Receipt uncertain: check the service before requesting again.",
                      )
                    : L(
                        "Demande enregistrée. Aucun doublon ne sera envoyé pour cette édition.",
                        "Request recorded. No duplicate will be sent for this edition.",
                      ),
                );
              })
            }
          >
            {L("Demander ce livre audio", "Request this audiobook")}
          </Button>
        </div>
      ))}
      <div className="flex items-center justify-between">
        <h4 className="font-semibold">
          {L("Demandes envoyées depuis Remix", "Requests sent from Remix")}
        </h4>
        <Button
          variant="outline"
          disabled={busy || dirty || !settings.provider}
          onClick={() =>
            void run(async () => {
              setRequests(await apiFetch<Request[]>(base + "refresh", { method: "POST" }));
            })
          }
        >
          {L("Actualiser les statuts", "Refresh statuses")}
        </Button>
      </div>
      {requests.map((r) => (
        <p key={r.id}>
          {r.title} · {r.provider} · {r.status}
          {r.remoteId ? ` (#${r.remoteId})` : ""}
        </p>
      ))}
    </section>
  );
}
