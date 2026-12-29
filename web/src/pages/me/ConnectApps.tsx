import type { ReactNode } from "react"; // PSE-HOOK: ligne Nuvio dans Connecter des applications — voir docs/pse/FORK.fr.md
import { ConsoleImage } from "../../components/ConsoleImage";
import {
  ConnectionField,
  ConnectionQR,
  PairingCodeField,
  PairingRequests,
  useConnectApps,
} from "../../components/AdapterPairing";
import { Drawer } from "../../components/Drawer";
import { useState } from "react";
import { Badge, Button, SettingsSection, buttonVariants } from "@braedonsaunders/appkit-ui";
import { ChevronRight } from "lucide-react";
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
  const { apps, adapters, error: loadError, refreshApps } = useConnectApps(base, token);
  const [selectedApp, setSelectedApp] = useState<string>();
  const [connection, setConnection] = useState<Connection>();
  const [filesOnly, setFilesOnly] = useState(false); // PSE-HOOK: lien Stremio fichiers seuls
  const [linkOptions, setLinkOptions] = useState<StremioOptions>(DEFAULT_STREMIO_OPTIONS); // PSE-HOOK: lien Stremio, affichage et nombre de versions
  const shown = connection && chosenStremioLink(connection, filesOnly, linkOptions);

  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  function appName(id: string): string {
    if (id === "xtream") return t("IPTV apps (Xtream)");
    if (names[id]) return names[id];
    const adapterName = adapters[id]?.name?.trim();
    if (adapterName) return adapterName;
    if (id.startsWith("plugin:")) return id.split(":").at(-1) || id;
    return id;
  }
  function openApp(id: string) {
    setSelectedApp(id);
    setFilesOnly(false);
    setLinkOptions(DEFAULT_STREMIO_OPTIONS);
    setConnection(undefined);
    setError("");
  }
  function closeDrawer() {
    if (busy) return;
    setSelectedApp(undefined);
    setConnection(undefined);
    setError("");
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
  if (!visibleApps.length && !loadError && !extraRows) return null;
  const activePending = selectedApp ? (adapters[selectedApp]?.pending ?? []) : [];
  return (
    <>
      <SettingsSection title={t("Connect apps")}>
        {visibleApps.length > 0 ? (
          <ul className="divide-y divide-border">
            {visibleApps.map((id) => {
              const pendingCount = adapters[id]?.pending?.length ?? 0;
              return (
                <li key={id}>
                  <button
                    type="button"
                    aria-label={appName(id)}
                    className="flex w-full min-w-0 items-center justify-between gap-3 px-5 py-3.5 text-left transition-colors hover:bg-surface-hover focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-primary"
                    onClick={() => openApp(id)}
                  >
                    <span className="flex min-w-0 items-center gap-3">
                      <span aria-hidden="true" className="shrink-0">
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
                      </span>
                      <span className="min-w-0 truncate text-sm font-medium text-fg">
                        {appName(id)}
                      </span>
                      {pendingCount > 0 ? (
                        <Badge variant="warning" className="shrink-0">
                          {t("Waiting for approval")}
                        </Badge>
                      ) : null}
                    </span>
                    <ChevronRight
                      size={16}
                      aria-hidden="true"
                      className="shrink-0 text-fg-subtle"
                    />
                  </button>
                </li>
              );
            })}
            {extraRows}
          </ul>
        ) : null}
        {loadError ? (
          <p role="alert" className="px-5 py-4 text-sm text-danger">
            {loadError}
          </p>
        ) : null}
      </SettingsSection>
      <Drawer
        open={Boolean(selectedApp)}
        onClose={closeDrawer}
        title={connection ? t("Connection created") : selectedApp ? appName(selectedApp) : ""}
        description={connection ? appName(connection.surface) : undefined}
        size="lg"
        footer={
          selectedApp === "plex" ? (
            <a
              className={buttonVariants({ variant: "default" })}
              href="https://app.plex.tv"
              target="_blank"
              rel="noreferrer"
            >
              {t("Open Plex")}
            </a>
          ) : connection ? (
            <>
              {connection.surface === "stremio" ? (
                <a
                  className={buttonVariants({ variant: "outline" })}
                  href={(shown?.url ?? connection.url).replace(/^https?:\/\//, "stremio://")}
                >
                  {t("Open in Stremio")}
                </a>
              ) : null}
              <Button type="button" onClick={closeDrawer}>
                {t("Done")}
              </Button>
            </>
          ) : selectedApp ? (
            <>
              <Button variant="outline" type="button" disabled={busy} onClick={closeDrawer}>
                {t("Cancel")}
              </Button>
              <Button type="button" disabled={busy} onClick={() => void create(selectedApp)}>
                {t("Create connection")}
              </Button>
            </>
          ) : undefined
        }
      >
        {selectedApp === "plex" ? (
          <p className="text-sm text-fg-muted">
            {t("Sign in with your Plex account to connect to this server.")}
          </p>
        ) : connection ? (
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
          </div>
        ) : selectedApp ? (
          <div className="min-w-0 space-y-5">
            <p className="text-sm text-fg-muted">
              {t(
                "Create a new connection to get your server address and sign-in details for {app}.",
                { app: appName(selectedApp) },
              )}
            </p>
            {adapters[selectedApp]?.pairing && (
              <PairingRequests
                key={selectedApp}
                base={base}
                surface={selectedApp}
                token={token}
                pending={activePending}
                refreshApps={refreshApps}
                disabled={busy}
              />
            )}
            {error ? (
              <p role="alert" className="text-sm text-danger">
                {error}
              </p>
            ) : null}
          </div>
        ) : null}
      </Drawer>
    </>
  );
}
