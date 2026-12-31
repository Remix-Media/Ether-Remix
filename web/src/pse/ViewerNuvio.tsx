import { Badge, Button, Select, Spinner, Switch, Tooltip, toast } from "@braedonsaunders/appkit-ui";
import { Info, Unlink } from "lucide-react";
import { useEffect, useState } from "react";
import { ActionMenu } from "../components/ActionMenu";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import type { AsyncState } from "../lib/hooks";
import {
  DEFAULT_STREMIO_OPTIONS,
  StremioLinkChoice,
  chosenStremioLink,
  type StremioLinks,
  type StremioOptions,
} from "./StremioLinkChoice";

/**
 * Contenu Nuvio d'un spectateur, affiché dans le panneau latéral de la ligne
 * Nuvio de « Connecter des applications » (NuvioAppRow) : liaison en deux
 * étapes (connexion, choix du profil), reprise et historique synchronisés dans
 * les deux sens, installation du lien Stremio du spectateur dans Nuvio
 * (internal/pse/nuvio). Voir docs/pse/FORK.fr.md.
 */

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

type Login = { code: string; webUrl: string; expiresAt: string; interval: number };
type Profile = { id: string; profileIndex: number; name: string };
type NuvioLink = {
  profileIndex: number;
  profileName: string;
  chosen: boolean;
  pull: boolean;
  push: boolean;
  lastCycle: number;
  imported: number;
  sent: number;
  unknown: number;
  lastError?: string;
};
export type NuvioStatus = {
  linked: boolean;
  link?: NuvioLink;
  profiles?: Profile[];
  login?: Login;
  status?: string;
  error?: string;
};
type Connection = StremioLinks & { url: string };

export const nuvioApi = (id: number, tail = "") => `/pse/viewers/${id}/nuvio${tail}`;
const api = nuvioApi;
const JSON_HEADERS = { "Content-Type": "application/json" };

/** Seul un lien nuvio.tv en https est proposé à l'ouverture. */
export function safeNuvioUrl(raw?: string): string | null {
  if (!raw) return null;
  try {
    const u = new URL(raw);
    const host = u.hostname.toLowerCase();
    if (u.protocol === "https:" && (host === "nuvio.tv" || host.endsWith(".nuvio.tv"))) {
      return u.href;
    }
  } catch {
    // lien refusé
  }
  return null;
}

function when(ts: number): string {
  if (!ts) return L("jamais", "never");
  return new Date(ts * 1000).toLocaleString(getLocale());
}

/** « il y a 5 min » ; la date complète reste en infobulle. */
function ago(ts: number): string {
  const diff = ts - Date.now() / 1000;
  const rtf = new Intl.RelativeTimeFormat(getLocale(), { numeric: "auto" });
  const abs = Math.abs(diff);
  if (abs < 60) return rtf.format(0, "second");
  if (abs < 3600) return rtf.format(Math.round(diff / 60), "minute");
  if (abs < 86400) return rtf.format(Math.round(diff / 3600), "hour");
  return rtf.format(Math.round(diff / 86400), "day");
}

function Stat({ value, label, hint }: { value: number | null; label: string; hint?: string }) {
  const body = (
    <>
      <div className="text-base font-semibold text-fg tabular-nums">{value ?? "–"}</div>
      <div className="flex items-center justify-center gap-1 text-xs text-fg-muted">
        {label}
        {hint ? <Info size={12} aria-hidden="true" /> : null}
      </div>
    </>
  );
  return hint ? (
    <Tooltip content={hint} className="w-64 max-w-xs whitespace-normal">
      <button
        type="button"
        aria-label={`${label} : ${value ?? "–"}. ${hint}`}
        className="w-full rounded-lg bg-bg-subtle px-3 py-2 text-center"
      >
        {body}
      </button>
    </Tooltip>
  ) : (
    <div className="rounded-lg bg-bg-subtle px-3 py-2 text-center">{body}</div>
  );
}

/**
 * `status` : état Nuvio du spectateur, détenu par la ligne de l'application
 * (NuvioAppRow) pour qu'elle et le panneau lisent et modifient la même copie ;
 */
export function ViewerNuvio({
  viewerId,
  status,
}: {
  viewerId: number;
  status: AsyncState<NuvioStatus>;
}) {
  const [login, setLogin] = useState<Login | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [showQr, setShowQr] = useState(false);
  const [outcome, setOutcome] = useState<string | null>(null);
  const [profile, setProfile] = useState<number | null>(null);
  const [pull, setPull] = useState<boolean | null>(null);
  const [push, setPush] = useState<boolean | null>(null);
  const [connection, setConnection] = useState<Connection | null>(null);
  const [filesOnly, setFilesOnly] = useState(false);
  const [options, setOptions] = useState<StremioOptions>(DEFAULT_STREMIO_OPTIONS);

  const st = status.data;
  const link = st?.link;
  const chosen = Boolean(link?.chosen);

  useEffect(() => {
    if (!login) return;
    let cancelled = false;
    let timer: number | undefined;
    const tick = async () => {
      try {
        const next = await apiFetch<NuvioStatus>(api(viewerId, "/poll"), { method: "POST" });
        if (cancelled) return;
        if (next.linked) {
          status.setData(next);
          setLogin(null);
          toast.success(L("Compte Nuvio relié.", "Nuvio account linked."));
          return;
        }
        if (next.status && next.status !== "pending") {
          setLogin(null);
          setOutcome(next.status);
          return;
        }
      } catch {
        if (cancelled) return;
      }
      timer = window.setTimeout(() => void tick(), Math.max(login.interval || 3, 2) * 1000);
    };
    timer = window.setTimeout(() => void tick(), Math.max(login.interval || 3, 2) * 1000);
    return () => {
      cancelled = true;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [login, viewerId]);

  const run = async (fn: () => Promise<void>, failure: string) => {
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      toast.error(failure, { description: errorMessage(e) });
    } finally {
      setBusy(false);
    }
  };

  const start = () =>
    run(
      async () => {
        setOutcome(null);
        const next = await apiFetch<NuvioStatus>(api(viewerId, "/start"), { method: "POST" });
        setLogin(next.login ?? null);
      },
      L("Connexion à Nuvio impossible", "Could not start the Nuvio link"),
    );

  const save = (patch: { profile?: number; pull?: boolean; push?: boolean }) =>
    run(
      async () => {
        const index = patch.profile ?? profile ?? link?.profileIndex;
        if (index === undefined) return;
        const next = await apiFetch<NuvioStatus>(api(viewerId), {
          method: "PUT",
          headers: JSON_HEADERS,
          body: JSON.stringify({
            profileIndex: index,
            pull: patch.pull ?? pull ?? link?.pull ?? true,
            push: patch.push ?? push ?? link?.push ?? true,
          }),
        });
        status.setData(next);
        setConfirming(false);
        setProfile(null);
        setPull(null);
        setPush(null);
      },
      L("Nuvio n'a pas été mis à jour", "Nuvio was not updated"),
    );

  const sync = () =>
    run(
      async () => {
        const before = status.data?.link?.lastCycle ?? 0;
        const res = await apiFetch<{ running: boolean; status: NuvioStatus }>(
          api(viewerId, "/sync"),
          { method: "POST" },
        );
        status.setData(res.status);
        toast.success(
          L(
            "Récupération lancée en arrière-plan : les compteurs se mettront à jour à la fin.",
            "Fetch started in the background: the counters update when it ends.",
          ),
        );
        for (let i = 0; i < 180; i++) {
          await new Promise((r) => setTimeout(r, 5000));
          const st = await apiFetch<NuvioStatus>(api(viewerId));
          status.setData(st);
          if ((st.link?.lastCycle ?? 0) !== before) break;
        }
      },
      L("Synchronisation impossible", "Sync failed"),
    );

  const unlink = () =>
    run(
      async () => {
        await apiFetch(api(viewerId), { method: "DELETE" });
        setConnection(null);
        setLogin(null);
        status.setData({ linked: false });
        toast.success(L("Nuvio délié.", "Nuvio unlinked."));
      },
      L("Nuvio n'a pas été délié", "Nuvio was not unlinked"),
    );

  const prepareLink = () =>
    run(
      async () => {
        setConnection(
          await apiFetch<Connection>(`/viewers/${viewerId}/apps/stremio`, { method: "POST" }),
        );
      },
      L("Lien Stremio indisponible", "Stremio link unavailable"),
    );

  const shown = connection ? chosenStremioLink(connection, filesOnly, options) : null;

  const install = () =>
    run(
      async () => {
        if (!shown) return;
        await apiFetch(api(viewerId, "/install-addon"), {
          method: "POST",
          headers: JSON_HEADERS,
          body: JSON.stringify({ url: shown.url }),
        });
        toast.success(L("Ether installé dans Nuvio.", "Ether installed in Nuvio."));
      },
      L("Installation dans Nuvio impossible", "Could not install in Nuvio"),
    );

  const publish = () =>
    run(
      async () => {
        const res = await apiFetch<{ collections: number; folders: number }>(
          api(viewerId, "/collections"),
          { method: "POST" },
        );
        toast.success(
          L(
            `Collections envoyées à Nuvio : ${res.collections} (dossiers : ${res.folders}).`,
            `Collections sent to Nuvio: ${res.collections} (folders: ${res.folders}).`,
          ),
        );
      },
      L("Envoi des collections impossible", "Could not send the collections"),
    );

  if (status.error && !st) {
    return (
      <p role="alert" className="text-sm text-fg-muted">
        {L("Nuvio est indisponible.", "Nuvio is unavailable.")}
      </p>
    );
  }
  if (!st) {
    return (
      <div className="py-6 text-center">
        <Spinner size={18} label={L("Chargement de Nuvio", "Loading Nuvio")} />
      </div>
    );
  }

  const webUrl = safeNuvioUrl(login?.webUrl);
  const profiles = st.profiles ?? [];
  const step = !st.linked ? 1 : !chosen ? 2 : 3;
  const synced = Boolean(link?.lastCycle);
  const failed = Boolean(link?.lastError);
  const paused = Boolean(link) && !(pull ?? link?.pull) && !(push ?? link?.push);
  const profileSelect = (
    <Select
      aria-label={L("Profil Nuvio", "Nuvio profile")}
      className="w-full sm:w-56"
      triggerClassName="text-base"
      placeholder={L("Choisir un profil", "Choose a profile")}
      disabled={busy || profiles.length === 0}
      value={String(profile ?? (chosen ? link?.profileIndex : "") ?? "")}
      onChange={(e) => {
        if (e.currentTarget.value === "") return; // jamais de profil implicite
        const index = Number(e.currentTarget.value);
        setProfile(index);
        void save({ profile: index });
      }}
    >
      {profiles.map((p) => (
        <option key={p.profileIndex} value={p.profileIndex}>
          {p.name || `${L("Profil", "Profile")} ${p.profileIndex}`}
        </option>
      ))}
    </Select>
  );

  const directions = [
    {
      key: "pull",
      label: "Nuvio → Ether",
      hint: L(
        "Reprend la progression et les titres vus.",
        "Brings in progress and watched titles.",
      ),
      on: pull ?? link?.pull ?? true,
      set: (v: boolean) => {
        setPull(v);
        void save({ pull: v });
      },
    },
    {
      key: "push",
      label: "Ether → Nuvio",
      hint: L(
        "Envoie les lectures arrêtées et les titres vus ailleurs.",
        "Sends stopped playbacks and titles watched elsewhere.",
      ),
      on: push ?? link?.push ?? true,
      set: (v: boolean) => {
        setPush(v);
        void save({ push: v });
      },
    },
  ];
  const syncState = failed
    ? {
        badge: <Badge variant="destructive">{L("Erreur", "Error")}</Badge>,
        text: null,
      }
    : paused
      ? {
          badge: <Badge variant="secondary">{L("Désactivée", "Off")}</Badge>,
          text: L(
            "Les deux sens sont désactivés : rien n'est échangé.",
            "Both directions are off: nothing is exchanged.",
          ),
        }
      : synced
        ? {
            badge: <Badge variant="success">{L("À jour", "Up to date")}</Badge>,
            text: null,
          }
        : {
            badge: (
              <Badge variant="info">{L("Premier cycle à venir", "First cycle pending")}</Badge>
            ),
            text: L(
              "Le premier cycle démarre automatiquement.",
              "The first cycle starts automatically.",
            ),
          };

  const head = (id: string, title: string, right?: React.ReactNode) => (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h3 id={id} className="text-sm font-semibold text-fg">
        {title}
      </h3>
      {right}
    </div>
  );

  return (
    <div className="divide-y divide-border *:py-4 *:first:pt-0 *:last:pb-0">
      <section aria-labelledby="nuvio-conn" className="space-y-3">
        {head(
          "nuvio-conn",
          L("Connexion", "Connection"),
          step === 1 ? (
            <Badge variant="secondary">{L("Non relié", "Not linked")}</Badge>
          ) : step === 2 ? (
            <Badge variant="warning">{L("Profil à choisir", "Pick a profile")}</Badge>
          ) : (
            <Badge variant="success">{L("Connecté", "Connected")}</Badge>
          ),
        )}
        {step === 1 ? (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-sm text-fg-muted">
                {L("Aucun compte Nuvio relié", "No Nuvio account linked")}
              </span>
              <Button disabled={busy} onClick={() => void start()}>
                {L("Relier", "Link")}
              </Button>
            </div>
            {login ? (
              <div className="space-y-2 rounded-lg bg-bg-subtle p-3">
                <p className="text-xs font-medium tracking-wide text-fg-muted uppercase">
                  {L("Code de connexion", "Sign-in code")}
                </p>
                <code className="font-mono text-2xl font-semibold tracking-[0.2em] text-fg">
                  {login.code}
                </code>
                <p className="text-sm text-fg">
                  {L("Approuvez la connexion sur ", "Approve the sign-in on ")}
                  {webUrl ? (
                    <a
                      href={webUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="font-medium text-primary hover:underline"
                    >
                      {webUrl}
                    </a>
                  ) : (
                    "nuvio.tv/tv-login"
                  )}
                </p>
                <div className="flex items-center gap-2 text-sm text-fg-muted" role="status">
                  <Spinner size={14} label={L("En attente de Nuvio…", "Waiting for Nuvio…")} />
                  <span>
                    {L("En attente de l'approbation sur Nuvio…", "Waiting for approval on Nuvio…")}
                  </span>
                </div>
              </div>
            ) : null}
            {outcome ? (
              <p role="alert" className="text-sm text-fg-muted">
                {L(
                  "La connexion a expiré ou a été refusée. Relancez la liaison.",
                  "The sign-in expired or was declined. Start the link again.",
                )}
              </p>
            ) : null}
          </>
        ) : (
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-sm text-fg-muted">{L("Profil Nuvio", "Nuvio profile")}</span>
            <div className="flex w-full items-center gap-2 sm:w-auto">
              {profileSelect}
              <ActionMenu
                label={L("Actions Nuvio", "Nuvio actions")}
                items={[
                  {
                    key: "unlink",
                    label: L("Délier Nuvio…", "Unlink Nuvio…"),
                    icon: Unlink,
                    danger: true,
                    disabled: busy,
                    onSelect: () => setConfirming(true),
                  },
                ]}
              />
            </div>
          </div>
        )}
        {confirming ? (
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-danger/5 px-3 py-2"
          >
            <p className="min-w-0 flex-1 basis-56 text-sm text-fg">
              {L(
                "Délier Nuvio ? Les jetons de ce spectateur sont effacés et la synchronisation s'arrête ; l'historique déjà importé reste.",
                "Unlink Nuvio? This viewer's tokens are deleted and syncing stops; history already imported stays.",
              )}
            </p>
            <div className="flex gap-2">
              <Button autoFocus size="sm" variant="outline" onClick={() => setConfirming(false)}>
                {L("Annuler", "Cancel")}
              </Button>
              <Button
                size="sm"
                variant="destructive"
                disabled={busy}
                onClick={() => {
                  setConfirming(false);
                  void unlink();
                }}
              >
                {L("Délier", "Unlink")}
              </Button>
            </div>
          </div>
        ) : null}
      </section>
      {step === 3 && link ? (
        <>
          <section aria-labelledby="nuvio-sync" className="space-y-3">
            {head("nuvio-sync", L("Synchronisation", "Sync"), syncState.badge)}
            {failed ? (
              <p role="alert" className="text-sm text-danger">
                {link.lastError}
              </p>
            ) : syncState.text ? (
              <p className="text-sm text-fg-muted">{syncState.text}</p>
            ) : null}
            {synced ? (
              <p className="text-sm text-fg-muted" title={when(link.lastCycle)}>
                {L(`Dernier cycle ${ago(link.lastCycle)}`, `Last cycle ${ago(link.lastCycle)}`)}
              </p>
            ) : null}
            <div className="grid grid-cols-3 gap-2">
              <Stat value={synced ? link.imported : null} label={L("importés", "imported")} />
              <Stat value={synced ? link.sent : null} label={L("envoyés", "sent")} />
              <Stat
                value={synced ? link.unknown : null}
                label={L("non reconnus", "not recognised")}
                hint={L(
                  "Titres de Nuvio absents du catalogue d'Ether ou qui n'ont pas pu être appliqués (droits, erreur). Seul leur nombre est conservé.",
                  "Nuvio titles missing from Ether's catalogue or that could not be applied (access, error). Only their count is kept.",
                )}
              />
            </div>
            <div className="divide-y divide-border">
              {directions.map((d) => (
                <div
                  key={d.key}
                  className="flex items-center justify-between gap-4 py-2 first:pt-0 last:pb-0"
                >
                  <label htmlFor={`nuvio-${d.key}`} className="min-w-0">
                    <span className="block text-sm font-medium text-fg">{d.label}</span>
                    <span className="block text-xs text-fg-muted">{d.hint}</span>
                  </label>
                  <Switch
                    id={`nuvio-${d.key}`}
                    aria-label={d.label}
                    checked={d.on}
                    disabled={busy}
                    onChange={(e) => d.set(e.target.checked)}
                  />
                </div>
              ))}
            </div>
            <details>
              <summary className="cursor-pointer text-sm font-medium text-fg-muted hover:text-fg">
                {L("Paramètres avancés", "Advanced settings")}
              </summary>
              <div className="flex flex-wrap items-center justify-between gap-3 pt-3">
                {link.pull ? null : (
                  <p className="min-w-0 flex-1 basis-48 text-sm text-fg-muted">
                    {L(
                      "Activez « Nuvio → Ether » pour récupérer l'historique.",
                      "Turn on “Nuvio → Ether” to fetch the history.",
                    )}
                  </p>
                )}
                <Button
                  variant="outline"
                  className="ml-auto"
                  disabled={busy || !link.pull}
                  onClick={() => void sync()}
                >
                  {L("Récupérer depuis Nuvio", "Fetch from Nuvio")}
                </Button>
              </div>
            </details>
          </section>
          <section aria-labelledby="nuvio-install" className="space-y-3">
            {head("nuvio-install", L("Installation de l'addon", "Add-on install"))}
            {shown ? (
              <>
                <StremioLinkChoice
                  compact
                  connection={shown}
                  filesOnly={filesOnly}
                  onChange={setFilesOnly}
                  options={options}
                  onOptionsChange={setOptions}
                />
                <div className="flex flex-wrap items-center gap-2">
                  <Button disabled={busy} onClick={() => void install()}>
                    {L("Installer dans Nuvio", "Install in Nuvio")}
                  </Button>
                  <Button
                    variant="outline"
                    disabled={!shown.qr}
                    aria-expanded={showQr && Boolean(shown.qr)}
                    onClick={() => setShowQr((v) => !v)}
                  >
                    {showQr && shown.qr
                      ? L("Masquer le QR code", "Hide the QR code")
                      : L("Afficher le QR code", "Show the QR code")}
                  </Button>
                </div>
                {shown.qr ? (
                  showQr ? (
                    <img
                      src={shown.qr}
                      alt={L("QR code du lien Stremio", "Stremio link QR code")}
                      width={160}
                      height={160}
                      className="rounded-md bg-white p-2"
                    />
                  ) : null
                ) : (
                  <p className="text-xs text-fg-muted">
                    {L(
                      "Pas de QR code pour ce choix ; l'installation dans Nuvio fonctionne quand même.",
                      "No QR code for this choice; installing in Nuvio still works.",
                    )}
                  </p>
                )}
              </>
            ) : (
              <Button disabled={busy} onClick={() => void prepareLink()}>
                {L("Générer le lien Stremio", "Generate the Stremio link")}
              </Button>
            )}
          </section>
          <section aria-labelledby="nuvio-collections" className="space-y-3">
            {head("nuvio-collections", "Collections")}
            <p className="text-sm text-fg-muted">
              {L(
                "Regroupe vos services, genres, studios, bibliothèques Remix et dossiers de collections en collections Nuvio, et masque leurs rangées de l'accueil. Vos collections Nuvio personnelles ne sont pas modifiées. L'addon Ether doit être installé ; relancez l'envoi après un changement.",
                "Groups your services, genres, studios, Remix libraries and collection folders into Nuvio collections, and hides their rows from Home. Your own Nuvio collections are left unchanged. The Ether add-on must be installed; send again after a change.",
              )}
            </p>
            <Button disabled={busy} onClick={() => void publish()}>
              {L("Créer les collections dans Nuvio", "Create the collections in Nuvio")}
            </Button>
          </section>
        </>
      ) : null}
    </div>
  );
}
