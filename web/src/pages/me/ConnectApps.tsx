import type { ReactNode } from "react"; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
import { ConsoleImage } from "../../components/ConsoleImage";
import { CopyButton } from "../../components/CopyButton";
import { Drawer } from "../../components/Drawer";
import { useEffect, useId, useState } from "react";
import { Button, Input, Label, buttonVariants } from "@braedonsaunders/appkit-ui";
import {
  PlexMark,
  JellyfinMark,
  EmbyMark,
  SiloMark,
  householdIcon,
  protocolMark,
} from "../../components/integration-brands";
import { StremioMark } from "../sources/marks";
import { t } from "../../i18n";
import {
  DEFAULT_STREMIO_OPTIONS,
  StremioLinkChoice,
  chosenStremioLink,
  type StremioOptions,
} from "../../pse/StremioLinkChoice"; // PSE-HOOK: lien Stremio fichiers seuls

type AdapterMeta = {
  name: string;
  logo?: string;
  auth?: string;
  protocolHint?: string;
  pairing?: boolean;
  pending?: { code: string; deviceName: string; client: string; expiresAt: string }[];
};

type PairingCode = { code: string; expiresAt: string };

type Connection = {
  surface: string;
  url: string;
  username?: string;
  password?: string;
  token?: string;
  qr: string;
  filesUrl?: string; // PSE-HOOK: lien Stremio fichiers seuls
  filesQr?: string;
};
const names: Record<string, string> = {
  plex: "Plex",
  jellyfin: "Jellyfin",
  emby: "Emby",
  silo: "Silo",
  stremio: "Stremio",
  webdav: "WebDAV",
  m3u: "M3U",
  xtream: "Xtream",
};

function isSafeLogo(logo?: string): logo is string {
  return typeof logo === "string" && /^(https?:|data:image\/|\/)/.test(logo);
}

export function ConnectApps(props: {
  // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
  base: string; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
  token: string; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
  manageLogins?: boolean; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
  extraRows?: ReactNode; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
}) {
  // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
  // A secret belongs to one viewer, even if a mint finishes after navigation.
  return <ConnectAppsSession key={`${props.base}\u0000${props.token}`} {...props} />;
}

function ConnectAppsSession({
  base,
  token,
  manageLogins = false,
  extraRows, // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
}: {
  base: string;
  token: string;
  manageLogins?: boolean;
  extraRows?: ReactNode; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
}) {
  const [apps, setApps] = useState<string[]>([]);
  const [adapters, setAdapters] = useState<Record<string, AdapterMeta>>({});
  const [connection, setConnection] = useState<Connection>();
  const [filesOnly, setFilesOnly] = useState(false); // PSE-HOOK: lien Stremio fichiers seuls
  const [linkOptions, setLinkOptions] = useState<StremioOptions>(DEFAULT_STREMIO_OPTIONS); // PSE-HOOK: lien Stremio, affichage et nombre de versions
  const shown = connection && chosenStremioLink(connection, filesOnly, linkOptions);

  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  useEffect(() => {
    let active = true;
    let refresh: number | undefined;
    function load(background = false) {
      void fetch(`/ether/api${base}/apps`, { headers: { Authorization: `Bearer ${token}` } })
        .then((response) =>
          response.ok
            ? (response.json() as Promise<{
                apps: string[];
                adapters?: Record<string, AdapterMeta>;
              }>)
            : Promise.reject(),
        )
        .then((result) => {
          if (!active) return;
          setApps(Array.isArray(result.apps) ? result.apps : []);
          const next =
            result.adapters && typeof result.adapters === "object" ? result.adapters : {};
          setAdapters(next);
          if (Object.values(next).some((adapter) => adapter.pairing)) {
            refresh = window.setTimeout(() => load(true), 10000);
          }
        })
        .catch(() => {
          if (!active) return;
          if (background) refresh = window.setTimeout(() => load(true), 10000);
          else setError(t("The request could not be completed. Try again."));
        });
    }
    load();
    return () => {
      active = false;
      window.clearTimeout(refresh);
    };
  }, [base, token, refreshKey]);
  async function decide(surface: string, code: string, action: "approve" | "deny") {
    setBusy(true);
    setError("");
    try {
      const response = await fetch(
        `/ether/api${base}/apps/${encodeURIComponent(surface)}?pairing=${action}`,
        {
          method: "POST",
          headers: {
            Authorization: `Bearer ${token}`,
            "Content-Type": "application/json",
            "X-Ether-Request": "1",
          },
          body: JSON.stringify({ code }),
        },
      );
      if (!response.ok) throw new Error();
    } catch {
      setError(t("The request could not be completed. Try again."));
    } finally {
      setRefreshKey((current) => current + 1);
      setBusy(false);
    }
  }
  function appName(id: string): string {
    if (id === "xtream") return t("IPTV apps (Xtream)");
    if (names[id]) return names[id];
    const adapterName = adapters[id]?.name?.trim();
    if (adapterName) return adapterName;
    if (id.startsWith("plugin:")) return id.split(":").at(-1) || id;
    return id;
  }
  async function create(surface: string) {
    setConnection(undefined);
    setError("");
    setBusy(true);
    try {
      const response = await fetch(`/ether/api${base}/apps/${encodeURIComponent(surface)}`, {
        method: "POST",
        headers: { Authorization: `Bearer ${token}`, "X-Ether-Request": "1" },
      });
      if (!response.ok) {
        const body = (await response.json().catch(() => ({}))) as {
          error?: { code?: string; message?: string };
        };
        if (body.error?.code === "stremio_https_required") {
          setError(
            t(
              "Stremio needs HTTPS. Ask the server owner to give this server a secure (HTTPS) address, then try again.",
            ),
          );
          return;
        }
        if (body.error?.code === "address_unavailable") {
          setError(
            t(
              "Server address unavailable. Ask the server owner to set a reachable server address, then try again.",
            ),
          );
          return;
        }
        throw new Error();
      }
      setConnection((await response.json()) as Connection);
    } catch {
      setError(t("The request could not be completed. Try again."));
    } finally {
      setBusy(false);
    }
  }
  const visibleApps = apps.filter(
    (id) =>
      Boolean(names[id] || adapters[id] || id.startsWith("plugin:")) &&
      !(manageLogins && (id === "xtream" || adapters[id]?.auth === "query_credentials")),
  );
  if (!visibleApps.length && !error && !extraRows) return null; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
  return (
    <section className="space-y-3">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">{t("Connect apps")}</h2>
      </div>
      <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-surface">
        {visibleApps.map((id) => (
          <li
            key={id}
            className="flex min-w-0 flex-wrap items-center justify-between gap-3 px-4 py-3"
          >
            <div className="flex min-w-0 items-center gap-3 font-semibold">
              {id === "plex" ? (
                <PlexMark />
              ) : id === "jellyfin" ? (
                <JellyfinMark />
              ) : id === "emby" ? (
                <EmbyMark />
              ) : id === "silo" ? (
                <SiloMark />
              ) : id === "stremio" ? (
                <StremioMark />
              ) : isSafeLogo(adapters[id]?.logo) ? (
                <ConsoleImage
                  src={adapters[id]?.logo}
                  alt=""
                  aria-hidden
                  className="block size-7 rounded-md object-contain"
                />
              ) : (
                (protocolMark(adapters[id]?.protocolHint) ?? householdIcon(id))
              )}
              <div className="min-w-0">
                <div className="truncate">{appName(id)}</div>
              </div>
            </div>
            {id === "plex" ? (
              <a
                className={buttonVariants({ variant: "default", size: "sm" })}
                href="https://app.plex.tv"
                target="_blank"
                rel="noreferrer"
              >
                {t("Open Plex")}
              </a>
            ) : (
              <Button
                className="max-w-full whitespace-normal"
                size="sm"
                disabled={busy}
                onClick={() => void create(id)}
              >
                {t("Create connection")}
              </Button>
            )}
            {adapters[id]?.pending?.map(({ code, deviceName, client }) => (
              <div
                key={code}
                className="flex w-full flex-wrap items-center justify-between gap-3 border-t border-border pt-3"
              >
                <div className="min-w-0 break-words text-sm text-fg-muted">
                  <div>
                    {t("Waiting for approval")}
                    {": "}
                    {deviceName || client || t("Unknown device")}
                  </div>
                  <div>
                    {t("Code")}
                    {": "}
                    <span className="font-mono text-fg">{code}</span>
                  </div>
                </div>
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void decide(id, code, "deny")}
                  >
                    {t("Deny")}
                  </Button>
                  <Button
                    size="sm"
                    disabled={busy}
                    onClick={() => void decide(id, code, "approve")}
                  >
                    {t("Approve")}
                  </Button>
                </div>
              </div>
            ))}
          </li>
        ))}
        {extraRows}
        {/* PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md */}
      </ul>
      <Drawer
        open={!!connection}
        onClose={() => setConnection(undefined)}
        title={t("Connection created")}
        description={connection ? appName(connection.surface) : undefined}
        size="lg"
        footer={<Button onClick={() => setConnection(undefined)}>{t("Done")}</Button>}
      >
        {connection && (
          <div className="min-w-0 space-y-5">
            <p className="text-sm text-fg-muted">{t("This secret is shown only once.")}</p>
            {shown && (
              <StremioLinkChoice
                connection={shown}
                filesOnly={filesOnly}
                onChange={setFilesOnly}
                options={linkOptions}
                onOptionsChange={setLinkOptions}
              />
            )}
            <ConnectionField label={t("Server URL")} value={shown?.url ?? connection.url} />
            {connection.username && (
              <ConnectionField label={t("Username")} value={connection.username} />
            )}
            {connection.password && (
              <ConnectionField label={t("Password")} value={connection.password} />
            )}
            {connection.token && <ConnectionField label={t("Token")} value={connection.token} />}
            {adapters[connection.surface]?.pairing && (
              <PairingCodeField
                key={connection.surface}
                base={base}
                surface={connection.surface}
                token={token}
              />
            )}
            {(shown?.qr ?? connection.qr) && (
              <ConnectionQR key={shown?.qr ?? connection.qr} src={(shown?.qr ?? connection.qr)!} />
            )}
            {connection.surface === "stremio" && (
              <a
                className={buttonVariants({ variant: "outline" })}
                href={(shown?.url ?? connection.url).replace(/^https?:\/\//, "stremio://")}
              >
                {t("Open in Stremio")}
              </a>
            )}
          </div>
        )}
      </Drawer>
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

function ConnectionQR({ src }: { src: string }) {
  const [visible, setVisible] = useState(false);
  return (
    <div hidden={!visible} className="rounded-xl border border-border bg-white p-4">
      <img
        src={src}
        alt={t("QR code for the server address")}
        width={192}
        height={192}
        className="mx-auto block max-w-full"
        onLoad={(event) => setVisible(event.currentTarget.naturalWidth > 1)}
        onError={() => setVisible(false)}
      />
    </div>
  );
}

function PairingCodeField({
  base,
  surface,
  token,
}: {
  base: string;
  surface: string;
  token: string;
}) {
  const [pairingCode, setPairingCode] = useState<PairingCode>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!pairingCode) return;
    const timer = window.setTimeout(
      () => setPairingCode(undefined),
      Math.max(0, Date.parse(pairingCode.expiresAt) - Date.now()),
    );
    return () => window.clearTimeout(timer);
  }, [pairingCode]);
  async function create() {
    setError("");
    setBusy(true);
    try {
      const response = await fetch(
        `/ether/api${base}/apps/${encodeURIComponent(surface)}?pairing=code`,
        { method: "POST", headers: { Authorization: `Bearer ${token}`, "X-Ether-Request": "1" } },
      );
      if (!response.ok) throw new Error();
      setPairingCode((await response.json()) as PairingCode);
    } catch {
      setError(t("The request could not be completed. Try again."));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="space-y-2">
      {pairingCode ? (
        <ConnectionField label={t("One-time code")} value={pairingCode.code} />
      ) : (
        <Button variant="outline" disabled={busy} onClick={() => void create()}>
          {t("Create one-time code")}
        </Button>
      )}
      {error && <p role="alert">{error}</p>}
    </div>
  );
}

function ConnectionField({ label, value }: { label: string; value: string }) {
  const id = useId();
  return (
    <div className="min-w-0 space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <div className="flex min-w-0 items-center gap-2">
        <Input
          id={id}
          readOnly
          value={value}
          className="min-w-0 flex-1 font-mono text-sm"
          onFocus={(event) => event.currentTarget.select()}
        />
        <CopyButton label={`${t("Copy")}: ${label}`} value={value} />
      </div>
    </div>
  );
}
