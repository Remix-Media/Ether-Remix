import {
  Badge,
  Button,
  Input,
  SearchSelect,
  SettingsSection,
  Spinner,
  Switch,
  toast,
} from "@braedonsaunders/appkit-ui";
import { useMemo, useRef, useState } from "react";
import { useAppOptional } from "../../app-context";
import { ErrorPanel } from "../../components/feedback";
import { ListInput, SecretInput } from "../../components/fields";
import { MoreOptions } from "../../components/ConfigSection";
import { SaveBar, useDraft } from "../../components/SaveBar";
import { ProxyRules } from "../../components/ProxyRules";
import { SettingsRow } from "../../components/SettingsRow";
import { getLocale, t } from "../../i18n";
import { importProxyAddress } from "../../lib/proxy-address";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
import { api, ApiError } from "../../lib/api";
import { useAsync } from "../../lib/hooks";
import { environmentLockNote } from "./SchemaForm";
import type { EtherConfig } from "../../lib/types";

interface OutboundConfig {
  allDebridMediaFlow?: NonNullable<EtherConfig["outbound"]>["allDebridMediaFlow"];
  enabled: boolean;
  preset?: string;
  url: string;
  username?: string;
  password?: string;
  indexers: boolean;
  stremio: boolean;
  liveTV: boolean;
  debrid: boolean;
  usenet: boolean;
  metadata: boolean;
  plextv: boolean;
  extras: boolean;
  bypass?: string[] | null;
}

export interface OutboundCheck {
  sourceIp?: string;
  sourceError?: string;
  publishedIp?: string;
  publishedError?: string;
  remoteAccess?: boolean;
  proxyEnabled?: boolean;
  plexTvIp?: string;
  plexTvError?: string;
}

function defaults(saved: EtherConfig["outbound"]): OutboundConfig {
  return {
    ...saved,
    enabled: saved?.enabled ?? false,
    preset: saved?.preset ?? "",
    url: saved?.url ?? "",
    username: saved?.username ?? "",
    password: saved?.password ?? "",
    indexers: saved?.indexers ?? true,
    stremio: saved?.stremio ?? true,
    liveTV: saved?.liveTV ?? true,
    debrid: saved?.debrid ?? true,
    usenet: saved?.usenet ?? true,
    metadata: saved?.metadata ?? false,
    plextv: saved?.plextv ?? false,
    extras: saved?.extras ?? false,
    bypass: saved?.bypass ?? [],
  };
}

const ipAddress = /^(?:\d{1,3}\.){3}\d{1,3}$|^[0-9a-f:]+$/i;

/** What the check result means, so the page can show one translated sentence. */
export function outboundVerdict(r: OutboundCheck): "split" | "same" | "down" | "source" | "off" {
  if (!r.proxyEnabled) return "off";
  const plexReported = r.plexTvIp !== undefined || r.plexTvError !== undefined;
  const routedIp = plexReported ? r.plexTvIp : r.sourceIp;
  const routedError = plexReported ? r.plexTvError : r.sourceError;
  if (routedError || !routedIp) return "down";
  if (r.publishedIp && ipAddress.test(routedIp) && ipAddress.test(r.publishedIp)) {
    return routedIp === r.publishedIp ? "same" : "split";
  }
  return "source";
}

export function OutboundInternet({ hidden = false }: { hidden?: boolean }) {
  const boot = useAppOptional()?.boot;
  const locked = boot?.locked ?? [];
  const environment = boot?.environmentLocks ?? {};
  const sources = new Set(
    Object.entries(environment)
      .filter(([path]) => path.startsWith("outbound.") && !path.startsWith("outbound.rules."))
      .map(([, variable]) => variable),
  );
  const fixed = (field: string) => locked.includes(`outbound.${field}`);
  const policyLocked = locked.some(
    (path) =>
      path.startsWith("outbound.") && !path.startsWith("outbound.rules.") && !environment[path],
  );
  const config = useAsync(() => api.getConfig(), []);
  const saved = useMemo(() => (config.data ? defaults(config.data.outbound) : null), [config.data]);
  const { draft, setDraft, dirty, reset } = useDraft(saved);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [check, setCheck] = useState<OutboundCheck | null>(null);
  const [checking, setChecking] = useState(false);
  const checkGeneration = useRef(0);
  const [imported, setImported] = useState(false);

  const saveBar = (
    <SaveBar
      dirty={dirty}
      saving={saving}
      error={error}
      onDiscard={() => {
        reset();
        setError(null);
        setFields({});
      }}
      onSave={async () => {
        if (!draft) return;
        setSaving(true);
        setError(null);
        setFields({});
        try {
          await api.putSection("outbound", draft);
          toast.success(t("Saved"));
          await config.reload();
        } catch (e) {
          if (e instanceof ApiError && e.fields?.length) {
            const next: Record<string, string> = {};
            for (const f of e.fields) next[f.field] = f.message;
            setFields(next);
          }
          setError(e);
        } finally {
          setSaving(false);
        }
      }}
    />
  );
  if (hidden) return saveBar;
  if (config.error) return <ErrorPanel error={config.error} onRetry={() => void config.reload()} />;
  if (!draft) {
    return (
      <div className="py-6 text-center">
        <Spinner size={20} label={t("Loading settings")} />
      </div>
    );
  }

  const patch = (part: Partial<OutboundConfig>) => {
    checkGeneration.current++;
    setCheck(null);
    setDraft({ ...draft, ...part });
  };
  const runCheck = async () => {
    if (dirty || saving || checking) return;
    const generation = ++checkGeneration.current;
    setChecking(true);
    setCheck(null);
    try {
      // An empty body makes the server test its persisted configuration.
      const result = await api.checkOutbound(undefined);
      if (generation === checkGeneration.current) setCheck(result);
    } catch (e) {
      if (generation !== checkGeneration.current) return;
      setCheck({
        proxyEnabled: draft.enabled,
        sourceError: e instanceof Error ? e.message : t("Couldn't check the proxy"),
      });
    } finally {
      setChecking(false);
    }
  };

  return (
    <SettingsSection title={t("How Ether reaches the internet")}>
      {Array.from(sources, (variable) => (
        <p key={variable} className="border-b border-border px-4 py-2 text-xs text-fg-muted">
          {variable === "ETHER_OUTBOUND_PROXY_FILE"
            ? t("Set from the outbound proxy file (ETHER_OUTBOUND_PROXY_FILE).")
            : environmentLockNote(variable)}
        </p>
      ))}
      {policyLocked ? (
        <p className="border-b border-border px-4 py-2 text-xs text-fg-muted">
          {t("Fixed by operator policy")}
        </p>
      ) : null}
      <SettingsRow
        setting="send-indexers-debrid-and-usenet-through-a-proxy"
        title={t("Send sources through a proxy")}
        description={t(
          "Off until you turn it on. A proxy that is down is not replaced by a direct connection.",
        )}
        control={
          <Switch
            aria-label={t("Send sources through a proxy")}
            checked={draft.enabled}
            disabled={fixed("enabled")}
            onChange={(e) => patch({ enabled: e.currentTarget.checked })}
          />
        }
      />
      <div className="space-y-3 border-t border-border p-4">
        <label
          htmlFor="outbound-proxy"
          className="block text-sm font-medium"
          data-setting="proxy-address"
        >
          {t("Proxy address")}
        </label>
        <div className="flex flex-wrap items-center gap-2">
          <Input
            id="outbound-proxy"
            className="min-w-48 flex-1"
            aria-label={t("Proxy address")}
            aria-invalid={Boolean(fields["outbound.url"]) || undefined}
            value={draft.url}
            disabled={fixed("url")}
            placeholder="http://127.0.0.1:8888"
            spellCheck={false}
            onPaste={(e) => {
              try {
                const proxy = importProxyAddress(e.clipboardData.getData("text"));
                if (!proxy) return;
                e.preventDefault();
                patch({ ...proxy, preset: "custom" });
                setImported(true);
                setCheck(null);
                setFields({});
              } catch {
                e.preventDefault();
                setFields({
                  "outbound.url": L(
                    "URL de proxy invalide. Vérifiez le protocole, le port et l’encodage des identifiants.",
                    "Invalid proxy URL. Check the protocol, port and credential encoding.",
                  ),
                });
              }
            }}
            onChange={(e) => {
              patch({ url: e.currentTarget.value, preset: draft.preset || "custom" });
              setFields({});
              setCheck(null);
            }}
          />
          <SearchSelect
            ariaLabel={t("Common proxy setups")}
            value=""
            placeholder={t("Common setups")}
            searchable={false}
            disabled={fixed("url")}
            onChange={(url) => patch({ url, preset: "gluetun" })}
            options={[
              { value: "http://127.0.0.1:8888", label: t("VPN container on this computer") },
              {
                value: "http://gluetun:8888",
                label: t("VPN container (Gluetun) on a shared Docker network"),
              },
              { value: "socks5://gluetun:1080", label: t("Gluetun with SOCKS enabled") },
            ]}
          />
        </div>
        <p className="text-sm text-fg-muted">
          {L(
            "Vous pouvez coller une URL complète de proxy HTTP, HTTPS ou SOCKS5 (SSDV2, Gluetun…). Ses identifiants seront placés dans les champs séparés. Ce réglage est distinct du relais MediaFlow ; les conteneurs doivent pouvoir se joindre sur leur réseau Docker.",
            "Paste a complete HTTP, HTTPS or SOCKS5 proxy URL (SSDV2, Gluetun…). Its credentials will be moved into separate fields. This setting is separate from the MediaFlow relay; containers must be reachable on their Docker network.",
          )}
        </p>
        {imported && (
          <p role="status" className="text-sm">
            {L(
              "Identifiants importés dans Plus d’options. Vérifiez puis enregistrez la connexion.",
              "Credentials imported into More options. Review and save the connection.",
            )}
          </p>
        )}
        {fields["outbound.url"] ? (
          <p role="alert" className="text-sm">
            {fields["outbound.url"]}
          </p>
        ) : null}
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={checking || dirty || saving}
          onClick={() => void runCheck()}
        >
          {checking ? t("Checking…") : t("Test connection")}
        </Button>
        {dirty && (
          <p role="status" className="text-sm">
            {L(
              "Enregistrez les modifications avant de tester la connexion.",
              "Save your changes before testing the connection.",
            )}
          </p>
        )}
        <p className="text-sm text-fg-muted">
          {L(
            "Ce test vérifie l’IP de sortie générale enregistrée. Il ne valide ni la connexion AllDebrid ni la lecture d’une vidéo.",
            "This test checks the saved general exit IP. It does not validate AllDebrid connectivity or video playback.",
          )}
        </p>
        {!dirty && check ? <CheckResult result={check} /> : null}
        {config.data && <AllDebridRoutes config={config.data} />}
      </div>
      <ProxyRules
        rules={config.data?.outbound?.rules ?? []}
        locked={locked}
        environment={environment}
        onSaved={config.setData}
      />
      <MoreOptions
        reveal={imported}
        setting="how-ether-reaches-the-internet"
        label={t("More options: How Ether reaches the internet")}
      >
        <SettingsRow
          setting="username"
          title={t("Username")}
          control={
            <Input
              aria-label={t("Username")}
              value={draft.username ?? ""}
              disabled={fixed("username")}
              autoComplete="off"
              spellCheck={false}
              onChange={(e) => patch({ username: e.currentTarget.value })}
            />
          }
        />
        <SettingsRow
          setting="password"
          title={t("Password")}
          control={
            <SecretInput
              ariaLabel={t("Password")}
              value={draft.password ?? ""}
              disabled={fixed("password")}
              onChange={(password) => patch({ password })}
            />
          }
        />
        <RouteSwitch
          setting="proxy-route-indexers"
          label={t("Indexers and built-in sites")}
          checked={draft.indexers}
          disabled={fixed("indexers")}
          onChange={(indexers) => patch({ indexers })}
        />
        <RouteSwitch
          setting="proxy-route-addons"
          label={t("Stremio addons and plugins")}
          checked={draft.stremio}
          disabled={fixed("stremio")}
          onChange={(stremio) => patch({ stremio })}
        />
        <RouteSwitch
          setting="proxy-route-live-tv"
          label={t("Live TV and IPTV channels")}
          checked={draft.liveTV}
          disabled={fixed("liveTV")}
          onChange={(liveTV) => patch({ liveTV })}
        />
        <RouteSwitch
          setting="proxy-route-debrid"
          label={t("Debrid services and streams")}
          checked={draft.debrid}
          disabled={fixed("debrid")}
          onChange={(debrid) => patch({ debrid })}
        />
        <RouteSwitch
          setting="proxy-route-usenet"
          label={t("Usenet")}
          checked={draft.usenet}
          disabled={fixed("usenet")}
          onChange={(usenet) => patch({ usenet })}
        />
        <RouteSwitch
          setting="proxy-route-metadata"
          label={t("Metadata, artwork, subtitles and the language model")}
          checked={draft.metadata}
          disabled={fixed("metadata")}
          onChange={(metadata) => patch({ metadata })}
        />
        <RouteSwitch
          setting="proxy-route-plex-tv"
          label={t("Plex account services (plex.tv)")}
          checked={draft.plextv}
          disabled={fixed("plextv")}
          onChange={(plextv) => patch({ plextv })}
        />
        <RouteSwitch
          setting="proxy-route-extras"
          label={t("Trailers and extras")}
          checked={draft.extras}
          disabled={fixed("extras")}
          onChange={(extras) => patch({ extras })}
        />
        <SettingsRow
          setting="names-that-stay-on-this-network"
          title={t("Names that stay on this network")}
          description={t(
            "Hostnames or addresses, separated by commas. This computer and private addresses always stay here.",
          )}
          control={
            <ListInput
              ariaLabel={t("Names that stay on this network")}
              value={draft.bypass ?? []}
              onChange={(bypass) => patch({ bypass: bypass.map(String) })}
            />
          }
        />
      </MoreOptions>
      {saveBar}
    </SettingsSection>
  );
}

function RouteSwitch({
  setting,
  label,
  checked,
  disabled,
  onChange,
}: {
  setting: string;
  label: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <SettingsRow
      setting={setting}
      title={label}
      control={
        <Switch
          aria-label={label}
          checked={checked}
          disabled={disabled}
          onChange={(e) => onChange(e.currentTarget.checked)}
        />
      }
    />
  );
}

function CheckResult({ result }: { result: OutboundCheck }) {
  const verdict = outboundVerdict(result);
  return (
    <div className="space-y-2 rounded-lg border border-border bg-surface p-3 text-sm" role="status">
      <Badge>
        {verdict === "down"
          ? t("Connection failed")
          : verdict === "off"
            ? t("Proxy is off")
            : L("Sonde IP réussie", "IP probe successful")}
      </Badge>
      {result.publishedIp ? <p>{t("Plex publishes {ip}", { ip: result.publishedIp })}</p> : null}
      {result.publishedError ? <p>{result.publishedError}</p> : null}
      {result.sourceIp ? (
        <p>{L("IP de la sonde générale : ", "General probe IP: ") + result.sourceIp}</p>
      ) : null}
      {verdict === "split" ? (
        <p>
          {L(
            "La sonde et Plex utilisent deux IP différentes.",
            "The probe and Plex use different IPs.",
          )}
        </p>
      ) : null}
      {result.plexTvIp ? (
        <p>{t("Plex account services will use {ip}", { ip: result.plexTvIp })}</p>
      ) : null}
      {result.plexTvError ? <p>{result.plexTvError}</p> : null}
      {verdict === "same" ? (
        <p>
          {L(
            "La sonde et Plex utilisent la même IP. Vérifiez les routes enregistrées si vous attendiez une autre sortie.",
            "The probe and Plex use the same IP. Check the saved routes if you expected a different exit.",
          )}
        </p>
      ) : null}
      {verdict === "down" ? (
        <p>
          {result.plexTvError ||
            result.sourceError ||
            t("The proxy did not answer. Sources stay off that route until it does.")}
        </p>
      ) : null}
    </div>
  );
}

export function AllDebridRoutes({ config }: { config: EtherConfig }) {
  const accounts =
    config.debrid?.providers?.filter((p) => p.enabled && p.kind === "alldebrid") ?? [];
  if (!accounts.length) return null;
  const outbound = config.outbound;
  return (
    <div className="space-y-2 rounded-lg border border-border p-3 text-sm">
      <p className="font-medium">{L("Routes AllDebrid enregistrées", "Saved AllDebrid routes")}</p>
      {accounts.map((account) => (
        <p key={account.id}>
          {account.name || "AllDebrid"} :{" "}
          {account.proxy?.enabled
            ? L(
                "proxy du compte prioritaire sur MediaFlow et le proxy global.",
                "account proxy takes precedence over MediaFlow and the global proxy.",
              )
            : outbound?.allDebridMediaFlow?.enabled
              ? L(
                  "MediaFlow prioritaire sur le proxy global. L’IP de la sonde ci-dessus ne vérifie pas la sortie de MediaFlow.",
                  "MediaFlow takes precedence over the global proxy. The probe IP above does not check MediaFlow’s exit.",
                )
              : outbound?.enabled
                ? outbound.debrid
                  ? L(
                      "proxy global pour l’API et les flux, sauf les destinations exclues ci-dessous.",
                      "global proxy for API and streams, except bypassed destinations below.",
                    )
                  : L(
                      "proxy global non utilisé : activez Services et flux de débridage dans Plus d’options si vous souhaitez cette route.",
                      "global proxy is not used: enable Debrid services and streams under More options to use this route.",
                    )
                : L(
                    "proxy global désactivé ; la connexion suit l’environnement du serveur.",
                    "global proxy is disabled; the connection follows the server environment.",
                  )}
        </p>
      ))}
      <p className="text-fg-muted">
        {L(
          "Le proxy du compte et MediaFlow se règlent dans Sources > Debrid. Un relais inaccessible provoque une erreur, sans repli direct. Testez aussi le compte dans Sources > Debrid, puis une lecture réelle.",
          "Configure the account proxy and MediaFlow under Sources > Debrid. An unreachable relay fails without direct fallback. Also test the account under Sources > Debrid, then actual playback.",
        )}
      </p>
    </div>
  );
}
