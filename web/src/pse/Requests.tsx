import { SeerrAudio } from "./SeerrAudio";
import { X } from "lucide-react";
import { useRef, useEffect, useState } from "react";
import { Button, Select } from "@braedonsaunders/appkit-ui";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const states = () => ({
  indexed: L("Disponible dans l’index Remix", "Available in the Remix index"),
  VF: "VF",
  VOSTFR: "VOSTFR",
  partial: L("Partiel", "Partial"),
  removed: L("Retirée de Seerr", "Removed from Seerr"),
  pending: L("En attente", "Pending"),
  declined: L("Refusé", "Declined"),
  failed: L("Échec", "Failed"),
  future: L("À venir", "Upcoming"),
  search: L("En recherche", "Searching"),
});
const date = (v: number) => (v ? new Date(v * 1000).toLocaleString(getLocale()) : "–");
const input = "min-w-0 max-w-full rounded-md border border-border bg-bg p-2 text-sm text-fg";
type Card = {
  Target: string;
  ID: number;
  Title: string;
  Poster: string;
  Type: string;
  TMDB: number;
  State: keyof ReturnType<typeof states>;
  Date: string;
  Four: boolean;
  Ready: number;
  Total: number;
  Seasons: number[] | null;
  Episodes?: Record<number, number[] | null>;
  Remote: number;
  Last: number;
  Next: number;
};
type Board = {
  unconfirmed?: boolean;
  target: string;
  cards: Card[];
  create: boolean;
  permissions: number;
  cancel: boolean;
};
type Job = { Editable: boolean; Target: string; Indexed?: boolean } & Pick<
  Card,
  "Title" | "State" | "Next" | "Last" | "Total" | "Ready"
> & {
    Request: {
      ID: number;
      Type: string;
      CreatedAt: string;
      Status: number;
      RequestedBy: { ID: number };
      Media: { TMDBID: number };
    };
    First: number;
    Problem: string;
    Cached: number;
    Searches: number;
    Shared: number;
    Errors: number;
    Manual: boolean;
    Migrated: boolean;
    Checks: Record<
      string,
      { Found: number; Releases: number; Providers: number; Language: string; Ignored: number }
    >;
  };
type Report = {
  audio?: boolean;
  feed?: {
    state: "building" | "ready" | "invalid" | "error";
    titles?: number;
    sections?: number;
    overflow?: number;
    mode?: "plex" | "jellyfin";
    pending?: number;
  } | null;
  jobs: Job[];
  running: boolean;
  last: number;
  error: string;
  blocked: boolean;
};
function Status({ value, set }: { value: string; set: (v: string) => void }) {
  return (
    <Select
      className={input}
      aria-label={L("État", "State")}
      value={value}
      onChange={(e) => set(e.target.value)}
    >
      <option value="">{L("Tous les états", "All states")}</option>
      {Object.entries(states()).map(([k, v]) => (
        <option key={k} value={k}>
          {v}
        </option>
      ))}
    </Select>
  );
}
export function RequestLink({ id, show }: { id: number; show: boolean }) {
  const [active, set] = useState(false);
  useEffect(() => {
    const abort = new AbortController();
    void apiFetch<{ enabled: boolean }>("/pse/requests?capabilities", { signal: abort.signal })
      .then((response) => set(response?.enabled === true))
      .catch(() => {});
    return () => abort.abort();
  }, []);
  return active && Number.isSafeInteger(id) && id > 0 ? (
    <a className="text-sm underline" href={`/ether/me?request=${id}&kind=${show ? "tv" : "movie"}`}>
      {L("Demander ou suivre", "Request or track")}
    </a>
  ) : null;
}
export function MyRequests({ call }: { call: (body?: unknown) => Promise<Board> }) {
  const params = new URLSearchParams(location.search);
  const initial = params.get("request")?.match(/^[1-9][0-9]{0,8}$/)?.[0] ?? "";
  const [matches, results] = useState<Card[]>([]),
    [tmdb, choose] = useState(initial),
    [four, quality] = useState(false);
  const [data, set] = useState<Board>(),
    [query, filter] = useState(initial),
    [state, select] = useState(""),
    [tv, series] = useState(params.get("kind") === "tv"),
    [busy, wait] = useState(false),
    [readError, failRead] = useState(""),
    [msg, say] = useState(""),
    [sort, order] = useState(false);
  const [attempt, retry] = useState(0);
  function failed(error: unknown) {
    if (error && typeof error === "object" && "code" in error && error.code === "requests_hidden") {
      set(undefined);
      failRead("");
      return;
    }
    failRead(L("Indisponible", "Unavailable"));
  }
  useEffect(() => {
    let active = true;
    call()
      .then((v) => {
        if (active) {
          set(v);
          failRead("");
        }
      })
      .catch((error) => {
        if (active) failed(error);
      });
    return () => {
      active = false;
    };
  }, [attempt]);
  if (!data?.cards)
    return readError ? (
      <div role="alert" className="flex flex-wrap items-center gap-2 text-sm">
        {L("Mes demandes indisponibles", "My requests unavailable")}
        <Button
          size="sm"
          variant="outline"
          onClick={() => {
            failRead("");
            retry((n) => n + 1);
          }}
        >
          {L("Réessayer", "Retry")}
        </Button>
      </div>
    ) : null;
  const standard = Boolean(data.permissions & (2 | 32 | (tv ? 524288 : 262144)));
  const ultra = Boolean(data.permissions & (2 | 1024 | (tv ? 4096 : 2048)));
  const high = ultra && (four || !standard);
  const cards = data.cards.filter(
    (c) =>
      (!state || state === c.State) &&
      [c.Title, c.TMDB].join(" ").toLowerCase().includes(query.toLowerCase()),
  );
  if (sort) cards.sort((a, b) => a.Title.localeCompare(b.Title));
  return (
    <details
      open={initial ? true : undefined}
      ref={(element) => {
        if (initial && element && !element.dataset.focused) {
          element.dataset.focused = "yes";
          element.scrollIntoView({ block: "start" });
        }
      }}
      className="space-y-3 rounded-lg border border-border p-3 text-sm"
    >
      <summary className="cursor-pointer font-semibold">
        {L("Mes demandes", "My requests")} ({data.cards.length})
      </summary>
      <div className="flex flex-wrap gap-2">
        <input
          className={input}
          type="search"
          placeholder={L("Titre ou TMDB", "Title or TMDB")}
          value={query}
          onChange={(e) => filter(e.target.value)}
        />
        <Status value={state} set={select} />
        <Button size="sm" variant="outline" onClick={() => order(!sort)}>
          {sort ? "A-Z" : L("Récentes", "Recent")}
        </Button>
        <Button
          size="sm"
          disabled={busy}
          variant="outline"
          onClick={() => {
            wait(true);
            void call()
              .then((next) => {
                if (next.target !== data.target) {
                  results([]);
                  choose("");
                  say("");
                }
                set(next);
                failRead("");
              })
              .catch(failed)
              .finally(() => wait(false));
          }}
        >
          {L("Actualiser", "Refresh")}
        </Button>
      </div>
      {data.create && (
        <>
          <form
            className="flex flex-wrap gap-2"
            onSubmit={async (e) => {
              e.preventDefault();
              const query = String(new FormData(e.currentTarget).get("query"));
              wait(true);
              say("");
              try {
                const response = await call({ query, target: data.target });
                results(response.cards);
                if (!response.cards.length) say(L("Aucun résultat", "No matches"));
              } catch {
                say(
                  L(
                    "Recherche indisponible. Vérifiez le droit discover ou saisissez l’identifiant TMDB.",
                    "Search unavailable. Check discover scope or enter the TMDB ID.",
                  ),
                );
              } finally {
                wait(false);
              }
            }}
          >
            <input
              className={input + " flex-1"}
              name="query"
              placeholder={L("Chercher dans Seerr", "Search Seerr")}
              required
              minLength={2}
              maxLength={150}
            />
            <Button size="sm" disabled={busy} type="submit" variant="outline">
              {L("Chercher", "Search")}
            </Button>
          </form>
          {matches.length > 0 && (
            <div className="max-h-56 overflow-auto">
              {matches.map((item) => (
                <button
                  type="button"
                  className="block w-full rounded-md p-2 text-left hover:bg-bg-subtle focus:ring"
                  key={item.Type + item.TMDB}
                  onClick={() => {
                    choose(String(item.TMDB));
                    series(item.Type === "tv");
                    results([]);
                    say(item.Title);
                  }}
                >
                  {item.Title} · {item.Date.slice(0, 4)} ·{" "}
                  {item.Type === "tv" ? L("Série", "Show") : L("Film", "Movie")}
                </button>
              ))}
            </div>
          )}
        </>
      )}
      {data.create && (
        <form
          className="grid gap-2"
          onSubmit={async (e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            wait(true);
            say("");
            try {
              const response = await call({
                target: data.target,
                mediaType: tv ? "tv" : "movie",
                mediaId: Number(f.get("tmdb")),
                is4k: high,
                seasons: tv ? String(f.get("seasons")).split(",").map(Number) : undefined,
              });
              if (response?.unconfirmed) {
                say(
                  L(
                    "Envoi non confirmé. Vérifiez vos demandes dans Seerr avant de réessayer.",
                    "Submission unconfirmed. Check your Seerr requests before trying again.",
                  ),
                );
                return;
              }
              say(
                L(
                  "Demande envoyée. Consultez son suivi dans Seerr.",
                  "Request submitted. Track it in Seerr.",
                ),
              );
            } catch {
              say(
                L(
                  "Création non confirmée. Vérifiez la demande, les droits et le quota dans Seerr.",
                  "Creation unconfirmed. Check requests, permissions and quota in Seerr.",
                ),
              );
            } finally {
              wait(false);
            }
          }}
        >
          <Select
            className={input}
            aria-label="Type"
            value={tv ? "tv" : "movie"}
            onChange={(e) => series(e.target.value === "tv")}
          >
            <option value="movie">{L("Film", "Movie")}</option>
            <option value="tv">{L("Série", "Show")}</option>
          </Select>
          <input
            className={input}
            required
            name="tmdb"
            value={tmdb}
            onChange={(e) => choose(e.target.value)}
            type="number"
            min="1"
            placeholder="ID TMDB"
          />
          {tv && (
            <input
              className={input}
              name="seasons"
              required
              pattern="[0-9]+(,[0-9]+)*"
              placeholder={L("Saisons (1,2)", "Seasons (1,2)")}
            />
          )}
          {ultra && (
            <label>
              <input
                type="checkbox"
                name="four"
                checked={high}
                disabled={!standard}
                onChange={(e) => quality(e.target.checked)}
              />{" "}
              4K
            </label>
          )}
          <Button disabled={busy || (!standard && !ultra)} type="submit">
            {L("Demander", "Request")}
          </Button>
        </form>
      )}
      {readError && <p role="alert">{readError}</p>}
      <div role="status">{msg}</div>
      <div className="max-h-96 space-y-3 overflow-auto">
        {cards.map((c) => (
          <article key={c.ID} className="flex gap-3 border-t border-border pt-3">
            {c.Poster && (
              <img
                loading="lazy"
                referrerPolicy="no-referrer"
                alt=""
                className="h-24 w-16 rounded object-cover"
                src={"https://image.tmdb.org/t/p/w185" + c.Poster}
              />
            )}
            <div>
              <strong>
                {c.Title || "TMDB " + c.TMDB} {c.Four ? "4K" : ""}
              </strong>
              <p>
                {states()[c.State]}{" "}
                {c.Remote === 4 &&
                  L(" · Transmission en échec dans Seerr", " · Dispatch failed in Seerr")}{" "}
                {c.Total > 0 && c.Ready + "/" + c.Total}
              </p>
              <p>
                {c.Date.slice(0, 10)}{" "}
                {c.Seasons?.map((sn) => {
                  const episodes = c.Episodes?.[sn];
                  return " · S" + sn + (episodes?.length ? " E" + episodes.join(", ") : "");
                }).join("")}
              </p>
              <small>
                {L("Vérification", "Checked")} {date(c.Last)} · {L("Prochaine", "Next")}{" "}
                {date(c.Next)}
              </small>
              {data.cancel && c.Remote === 1 && (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={async () => {
                    if (
                      !window.confirm(
                        L(
                          "Annuler cette demande en attente dans Seerr ?",
                          "Cancel this pending Seerr request?",
                        ),
                      )
                    )
                      return;
                    wait(true);
                    const uncertain = L(
                      "Annulation non confirmée. Vérifiez la demande dans Seerr avant de réessayer.",
                      "Cancellation unconfirmed. Check the request in Seerr before trying again.",
                    );
                    try {
                      const response = await call({ cancel: c.ID, target: c.Target });
                      if (response?.unconfirmed) {
                        say(uncertain);
                      } else {
                        set(
                          (current) =>
                            current && {
                              ...current,
                              cards: current.cards.map((item) =>
                                item.Target === c.Target && item.Remote === 1
                                  ? { ...item, Remote: 0, State: "removed" as const }
                                  : item,
                              ),
                            },
                        );
                        say(L("Annulation confirmée", "Cancellation confirmed"));
                      }
                    } catch (error) {
                      const refused =
                        error &&
                        typeof error === "object" &&
                        "status" in error &&
                        (error.status === 403 || error.status === 409);
                      say(refused ? L("Annulation refusée", "Cancellation denied") : uncertain);
                    } finally {
                      wait(false);
                    }
                  }}
                >
                  {L("Annuler ma demande", "Cancel my request")}
                </Button>
              )}
            </div>
          </article>
        ))}
      </div>
    </details>
  );
}
export function ScannerGuide({ plex = false }: { plex?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  const [jelly, setJelly] = useState(!plex);
  const [copied, copy] = useState(false);
  const path = "/api/integrations/seerr/jellyfin";
  const steps = jelly
    ? [
        L(
          "Dans Remix, choisissez Jellyfin émulé et enregistrez un mot de passe aléatoire dédié d’au moins 32 caractères.",
          "In Remix, select Emulated Jellyfin and save a dedicated random password of at least 32 characters.",
        ),
        L(
          "Dans Seerr ou SeerrNG, choisissez Jellyfin. Indiquez l’hôte et le port principal de Remix, puis utilisez les valeurs ci-dessous.",
          "Select Jellyfin in Seerr or SeerrNG. Enter the Remix host and main port, then use the values below.",
        ),
        L(
          "Une fois l’index prêt, activez les bibliothèques Index Remix et lancez un scan complet. Les scans récents récupèrent ensuite 12 changements par section à chaque passage.",
          "When the index is ready, enable the Index Remix libraries and run a full scan. Recent scans then collect up to 12 changes per section on each pass.",
        ),
      ]
    : [
        L(
          "Dans Remix, activez l’import des demandes, choisissez Plex et enregistrez l’empreinte SHA-256 du jeton Plex du propriétaire de Seerr. Remix vérifie le jeton auprès de Plex.tv et conserve cette validation pendant une minute au maximum.",
          "In Remix, enable request import, choose Plex and save the SHA-256 digest of the Seerr owner’s Plex token. Remix verifies the token with Plex.tv and caches validation for up to one minute.",
        ),
        L(
          "Configurez le serveur Plex dans Seerr ou SeerrNG avec l’hôte et le port principal de Remix. Laissez le chemin de base vide.",
          "Configure the Plex server in Seerr or SeerrNG using the Remix host and main port. Leave the base path empty.",
        ),
        L(
          "Une fois l’index prêt, activez les bibliothèques Index Remix et lancez un scan complet. Gardez les scans récents actifs. Au-delà de 500 changements par section, relancez un scan complet.",
          "When the index is ready, enable the Index Remix libraries and run a full scan. Keep recent scans active. Run another full scan after more than 500 changes per section.",
        ),
      ];
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          setJelly(!plex);
          copy(false);
          ref.current?.showModal();
        }}
      >
        {L("Guide de connexion", "Connection guide")}
      </Button>
      <dialog
        ref={ref}
        aria-labelledby="seerr-guide-title"
        className="m-auto w-[calc(100%-2rem)] max-w-xl max-h-[90dvh] overflow-y-auto rounded-2xl border border-border bg-bg p-0 text-fg shadow-xl backdrop:bg-black/60"
      >
        <header className="flex items-start justify-between gap-3 border-b border-border p-5">
          <div>
            <p className="text-xs text-fg-muted">Seerr / SeerrNG</p>
            <h2 className="mt-1 text-lg font-semibold" id="seerr-guide-title">
              {L("Afficher les titres disponibles", "Show available titles")}
            </h2>
          </div>
          <Button
            variant="ghost"
            size="sm"
            aria-label={L("Fermer", "Close")}
            onClick={() => ref.current?.close()}
          >
            <X size={18} />
          </Button>
        </header>
        <div className="space-y-4 p-5 text-sm leading-relaxed">
          <div className="flex flex-wrap gap-2">
            {[true, false].map((v) => (
              <Button
                key={String(v)}
                aria-pressed={jelly === v}
                size="sm"
                variant={jelly === v ? "default" : "outline"}
                onClick={() => setJelly(v)}
              >
                {v ? L("Jellyfin sans Plex", "Jellyfin without Plex") : "Plex"}
              </Button>
            ))}
          </div>
          <ol className="space-y-4">
            {steps.map((step, i) => (
              <li className="flex items-start gap-3" key={step}>
                <span
                  aria-hidden
                  className="flex size-6 shrink-0 items-center justify-center rounded-full border border-border text-xs font-semibold"
                >
                  {i + 1}
                </span>
                <div className="min-w-0 flex-1">
                  {step}
                  {i === 1 && jelly && (
                    <div className="mt-2 space-y-2 rounded-lg border border-border p-3">
                      <div className="text-xs text-fg-muted">
                        {L("Compte technique", "Service account")}
                      </div>
                      <code>remix-index</code>
                      <div className="text-xs text-fg-muted">
                        {L("Chemin de base", "Base URL path")}
                      </div>
                      <code className="block break-all text-xs">{path}</code>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={async () => {
                          try {
                            await navigator.clipboard.writeText(path);
                            copy(true);
                          } catch {
                            const range = document.createRange();
                            const el = ref.current?.querySelector("code.break-all");
                            if (el) {
                              range.selectNodeContents(el);
                              window.getSelection()?.removeAllRanges();
                              window.getSelection()?.addRange(range);
                            }
                          }
                        }}
                      >
                        {copied
                          ? L("Chemin copié", "Path copied")
                          : L("Copier le chemin", "Copy path")}
                      </Button>
                    </div>
                  )}
                </div>
              </li>
            ))}
          </ol>
          <p className="border-t border-border pt-3 text-xs text-fg-muted">
            {L(
              "Utilisez HTTPS. Le scan partage tout l’index vidéo et peut modifier les badges dans Seerr, même si la publication est coupée.",
              "Use HTTPS. Scanning shares the entire video index and can change badges in Seerr even when publishing is off.",
            )}{" "}
            {jelly &&
              L(
                "Gardez ce mot de passe privé. Ce compte peut administrer Seerr.",
                "Keep this password private. This account can administer Seerr.",
              )}
          </p>
        </div>
      </dialog>
    </>
  );
}

export function RequestAdmin() {
  const [limit, more] = useState(100);
  const [report, set] = useState<Report>(),
    [message, say] = useState(""),
    [busy, wait] = useState(false),
    [readError, failRead] = useState(""),
    [state, select] = useState(""),
    [user, owner] = useState(""),
    [kind, type] = useState(""),
    [preview, show] = useState("");
  const url = "/pse/requests";
  const refresh = () =>
    apiFetch<Report>(url)
      .then((next) => {
        set(next);
        failRead("");
      })
      .catch(() => failRead(L("Lecture impossible", "Read failed")));
  useEffect(() => {
    void refresh();
  }, []);
  async function run(action: string, id?: number) {
    show("");
    wait(true);
    say("");
    try {
      const result = await apiFetch<{
        Server?: string;
        Version: string;
        Users: number[];
        snapshot?: string;
        report?: Record<string, string>;
      }>(url, {
        method: "POST",
        body: JSON.stringify({
          action,
          id,
          target:
            action === "import"
              ? preview
              : id === undefined
                ? undefined
                : report?.jobs.find((j) => j.Request.ID === id)?.Target,
        }),
      });
      if (action === "preview" && result.snapshot) show(result.snapshot);
      say(
        result?.Server
          ? [
              result.Server,
              result.Version,
              L("Utilisateurs", "Users"),
              result.Users?.join(", "),
            ].join(" · ")
          : action === "sync"
            ? L("Synchronisation demandée", "Sync requested")
            : action === "preview"
              ? Object.entries(result.report ?? {})
                  .map(
                    ([id, lang]) =>
                      "#" + id + " · " + (lang === "review" ? L("À vérifier", "Review") : lang),
                  )
                  .join(" / ") || L("Aucune confirmation à reprendre", "No confirmations to import")
              : JSON.stringify(result),
      );
      await refresh();
    } catch {
      if (action === "import") {
        say(
          L(
            "Reprise impossible. Actualisez les données et refaites la simulation avant d’importer.",
            "Import failed. Refresh the data and preview the migration again before importing.",
          ),
        );
        return;
      }
      say(
        L(
          "Opération impossible. Vérifiez la connexion et les réglages enregistrés ou attendez la fin du cycle.",
          "Operation failed. Check connection and saved settings or wait for the cycle to finish.",
        ),
      );
    } finally {
      wait(false);
    }
  }
  const jobs = (report?.jobs ?? []).filter(
    (j) =>
      (!state || state === j.State) &&
      (!user || String(j.Request.RequestedBy.ID) === user) &&
      (!kind || kind === j.Request.Type),
  );
  const ready = jobs.filter((j) => ["VF", "VOSTFR", "indexed"].includes(j.State)).length;
  const durations = jobs
    .map((j) => j.First - Date.parse(j.Request.CreatedAt) / 1000)
    .filter((v) => v >= 0)
    .sort((a, b) => a - b);
  const n = durations.length;
  const button = (action: string, label: string, id?: number) => (
    <Button size="sm" variant="outline" disabled={busy} onClick={() => void run(action, id)}>
      {label}
    </Button>
  );
  return (
    <section className="space-y-4 rounded-xl border border-border p-4 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">{L("Suivi des demandes", "Request monitor")}</h3>
        <ScannerGuide plex={report?.feed?.mode === "plex"} />
      </div>
      <p>
        {L(
          "Associez les comptes dans le champ JSON. Exemple pour le compte Remix 7 et le compte Seerr 12",
          "Map accounts in the JSON field. Example for Remix 7 and Seerr 12",
        )}{" "}
        <code>{'{"7":{"Remote":12}}'}</code>
      </p>
      <div className="flex flex-wrap gap-2">
        {button("test", L("Tester", "Test"))}
        {button("sync", L("Synchroniser", "Sync"))}
        <Button size="sm" onClick={() => void refresh()}>
          {L("Actualiser", "Refresh")}
        </Button>
        {button("preview", L("Simuler la reprise", "Preview migration"))}
        {preview &&
          button(
            "import",
            L("Importer les confirmations compatibles", "Import compatible confirmations"),
          )}
        {button("rollback", L("Annuler la reprise", "Undo migration"))}
      </div>
      {report && <SeerrAudio enabled={!!report.audio} />}
      {readError && <p role="alert">{readError}</p>}
      <p className="break-all" role="status">
        {message}
      </p>
      {report?.feed && (
        <p>
          Index Remix ·{" "}
          {
            {
              ready:
                report.feed.mode === "jellyfin"
                  ? L("Prêt pour le scan Jellyfin", "Ready for Jellyfin scan")
                  : L("Prêt pour le scan Plex", "Ready for Plex scan"),
              building: L("Préparation en cours", "Building"),
              invalid:
                report.feed.mode === "jellyfin"
                  ? L(
                      "Mot de passe absent, trop court ou déjà utilisé",
                      "Missing, short or reused password",
                    )
                  : L("Empreinte SHA-256 invalide", "Invalid SHA-256 digest"),
              error: L(
                "Échec du traitement local, nouvel essai automatique",
                "Local update failed, retry scheduled",
              ),
            }[report.feed.state]
          }
          {report.feed.titles !== undefined && (
            <>
              {" "}
              · {report.feed.titles} {L("titres", "titles")} · {report.feed.sections} sections
            </>
          )}
          {report.feed.pending !== undefined && (
            <>
              <br />
              {L(
                "Fiches en attente du scanner Jellyfin",
                "Items waiting for the Jellyfin scanner",
              )}{" "}
              · {report.feed.pending}
            </>
          )}
          {!!report.feed.overflow && (
            <>
              <br />
              {L(
                "Limite des ajouts récents dépassée. Vérifiez le dernier scan complet depuis le",
                "Recent items limit exceeded. Check for a full scan since",
              )}{" "}
              {date(report.feed.overflow)}
            </>
          )}
        </p>
      )}
      {report?.blocked && (
        <p>
          {L(
            "Publication bloquée pendant l’import SeerrCatalog. Les scans restent indépendants.",
            "Publishing blocked during SeerrCatalog import. Library scans remain independent.",
          )}
        </p>
      )}
      <p>
        {L("Dernier succès", "Last success")} {date(report?.last ?? 0)} ·{" "}
        {report?.running ? L("En cours", "Running") : report?.error}
      </p>
      <div className="flex flex-wrap gap-2">
        <Status value={state} set={select} />
        <Select
          className={input}
          aria-label="Type"
          value={kind}
          onChange={(e) => type(e.target.value)}
        >
          <option value="">{L("Tous les types", "All types")}</option>
          <option value="movie">{L("Films", "Movies")}</option>
          <option value="tv">{L("Séries", "Shows")}</option>
        </Select>
        <input
          className={input}
          type="number"
          min="1"
          placeholder={L("ID utilisateur Seerr", "Seerr user ID")}
          onChange={(e) => owner(e.target.value)}
        />
      </div>
      <p>
        {jobs.length} {L("demandes filtrées", "matching requests")} · {ready}{" "}
        {L("disponibles", "available")}{" "}
        {jobs.length ? "(" + Math.round((ready * 100) / jobs.length) + "%)" : ""} ·{" "}
        {jobs.reduce((v, j) => v + j.Searches, 0)} {L("recherches", "searches")} ·{" "}
        {jobs.reduce((v, j) => v + j.Cached, 0)} {L("depuis le cache", "from cache")} ·{" "}
        {jobs.reduce((v, j) => v + j.Shared, 0)} {L("réutilisations", "reuses")} ·{" "}
        {jobs.reduce((v, j) => v + j.Errors, 0)} {L("erreurs", "errors")}
      </p>
      <div className="flex flex-wrap gap-2">
        {Object.entries(states()).map(([key, label]) => (
          <button
            type="button"
            className="rounded border border-border px-2 py-1 text-xs"
            key={key}
            onClick={() => select(state === key ? "" : key)}
          >
            {label} · {jobs.filter((j) => j.State === key).length}
          </button>
        ))}
      </div>
      {n > 0 && (
        <p>
          {L("Délai moyen / médian avant détection", "Mean / median detection delay")} ({n}){" "}
          {Math.round(durations.reduce((a, b) => a + b, 0) / n / 3600)} h /{" "}
          {Math.round((durations[Math.floor((n - 1) / 2)]! + durations[Math.floor(n / 2)]!) / 7200)}{" "}
          h
        </p>
      )}
      {jobs.slice(0, limit).map((j) => (
        <details key={j.Request.ID} className="border-t border-border pt-2">
          <summary className="cursor-pointer">
            #{j.Request.ID} {j.Indexed && "· Index Remix"} ·{" "}
            {j.Title || "TMDB " + j.Request.Media.TMDBID} · {states()[j.State]}{" "}
            {j.Request.Status === 4 &&
              L(" · Transmission en échec dans Seerr", " · Dispatch failed in Seerr")}{" "}
            {j.Ready}/{j.Total} · {j.Problem}
          </summary>
          <p>
            Seerr #{j.Request.RequestedBy.ID} · {date(j.Last)} → {date(j.Next)}{" "}
            {j.Migrated ? "SeerrCatalog" : ""}
          </p>
          {Object.entries(j.Checks ?? {}).map(([k, v]) => (
            <p key={k}>
              {k} · {v.Language} · {v.Releases}/{v.Found} releases · {v.Providers}{" "}
              {L("sources", "providers")} · {v.Ignored} {L("ignorées", "ignored")}
            </p>
          ))}
          {j.Editable && (
            <div className="flex flex-wrap gap-2">
              {button("retry", L("Relancer", "Retry"), j.Request.ID)}
              {j.Request.Type === "movie" &&
                j.State !== "future" &&
                j.Title &&
                button(
                  j.Manual ? "undo" : "accept",
                  j.Manual
                    ? L("Annuler la validation", "Undo validation")
                    : L("Valider en VF", "Confirm French audio"),
                  j.Request.ID,
                )}
            </div>
          )}
        </details>
      ))}
      {jobs.length > limit && (
        <Button variant="outline" onClick={() => more(limit + 100)}>
          {L("Afficher la suite", "Show more")}
        </Button>
      )}
    </section>
  );
}
