import { eligibleGateway, indexTypes, isProwlarr, isOn, quotaInfo } from "../indexingPlan";
import { useEffect, useState } from "react";
import { api, apiFetch } from "../../lib/api";
import type { EtherConfig } from "../../lib/types";
import type { Tool } from "./guides";
import { unique } from "./model";

const kinds = new Map<string, Tool>([
  ["torbox", "db-tb"],
  ["realdebrid", "db-rd"],
  ["alldebrid", "db-ad"],
  ["premiumize", "db-premium"],
  ["debridlink", "db-dl"],
  ["offcloud", "db-oc"],
  ["torrin", "db-tr"],
  ["debridge", "db-bridge"],
  ["libnup", "lib"],
]);
const flags = new Map<string, Tool>([
  ["PSE_SFR", "sf"],
  ["PSE_ALKO", "alk"],
  ["PSE_FTP", "ftp"],
  ["PSE_XDCC", "xd"],
  ["PSE_AMULE", "am"],
  ["PSE_SLSKD", "sl"],
  ["PSE_SEERRCATALOG", "seerr"],
  ["PSE_SEERRCATALOG_SEARCH", "scsearch"],
  ["PSE_REQUESTS_PUBLISH", "publish"],
  ["PSE_REQUESTS_CREATE", "portal"],
  ["PSE_INDEXER_PASSIVE", "passive"],
  ["PSE_MUSIC_DMM", "mu_2"],
  ["PSE_MUSIC_REALDEBRID", "netmusic"],
  ["PSE_MUSIC_ALLDEBRID", "netmusic"],
  ["PSE_MUSIC_TORBOX", "netmusic"],
  ["PSE_MUSIC_OPENDEEZER", "mu_3"],
]);
interface Fields {
  features: {
    id?: string;
    status?: { stats?: { today?: Record<string, number> } };
    fields: { key: string; value: string }[];
  }[];
}
export function installed(config?: EtherConfig, settings?: Fields): Tool[] {
  const ids: Tool[] = [];
  for (const provider of config?.debrid?.providers ?? []) {
    const k = kinds.get(provider.kind);
    if (provider.enabled && k) ids.push(k);
  }
  if (config?.usenet?.providers?.some((p) => p.enabled)) ids.push("nn");
  for (const src of config?.indexers ?? []) {
    if (!src.enabled || src.prowlarrTagStopped || (isProwlarr(src) && config?.prowlarr?.disabled))
      continue;
    if (isProwlarr(src)) {
      ids.push("pro");
      continue;
    }
    if (src.kind === "stremio") ids.push("st");
    else if (src.kind === "cardigann") ids.push("sites");
    else if (src.kind && src.kind !== "newznab" && src.kind !== "zilean") continue;
    else if (src.aioSources) ids.push("aio");
    else if (src.kind === "zilean") ids.push("zilean");
    else ids.push(src.protocol === "torrent" ? "torz" : "newz");
  }
  const fields = settings?.features?.flatMap((f) => f.fields ?? []) ?? [];
  const get = (key: string) => fields.find((f) => f.key === key)?.value;
  for (const [key, id] of flags)
    if (key === "PSE_INDEXER_PASSIVE" ? isOn(get(key)) : get(key) === "on") ids.push(id);
  if (
    !ids.includes("passive") &&
    isOn(get("PSE_INDEXER")) &&
    get("PSE_INDEXER_STAGED")?.trim().toLowerCase() === "on"
  )
    ids.push("idx");
  if (get("PSE_REQUESTS_ON") === "on") ids.push(get("PSE_REQUESTS_NG") === "on" ? "ng" : "native");
  if (get("PSE_REQUESTS_SCANNER") === "jellyfin") ids.push("jscan");
  if (get("PSE_REQUESTS_SCANNER") === "plex") ids.push("pscan");
  if (["first", "last"].includes(get("PSE_MUSIC_AUDIUS") ?? "")) ids.push("mu_0");
  // Mirror torrentclient.LoadSettings. A secondary client also needs the global switch.
  const enabled = (key: string) =>
    ["on", "1", "true", "yes", "oui"].includes(get(key)?.trim().toLowerCase() ?? "");
  if (enabled("PSE_TORRENT")) {
    for (const prefix of ["PSE_TORRENT", "PSE_TORRENT2", "PSE_TORRENT3"]) {
      if (!enabled(prefix) || !get(prefix + "_URL")?.trim()) continue;
      const client = get(prefix + "_CLIENT")
        ?.trim()
        .toLowerCase();
      ids.push(client === "hydranos" ? "bt_1" : client === "rtorrent" ? "bt_2" : "bt_0");
    }
  }
  return unique(ids);
}

export function indexingState(config?: EtherConfig, settings?: Fields) {
  const values = new Map(
    (settings?.features ?? []).flatMap((f) =>
      (f.fields ?? []).map((field) => [field.key, field.value] as const),
    ),
  );
  const selected = new Set(
    values
      .get("PSE_INDEXER_SOURCES")
      ?.split(",")
      .map((id) => id.trim())
      .filter(Boolean),
  );
  const passive = isOn(values.get("PSE_INDEXER_PASSIVE"));
  const automatic = isOn(values.get("PSE_INDEXER"));
  const staged = values.get("PSE_INDEXER_STAGED")?.trim().toLowerCase() === "on";
  const today = settings?.features?.find((f) => f.id === "indexer")?.status?.stats?.today;
  const gateways = (config?.indexers ?? []).filter(eligibleGateway).map((ix) => ({
    id: ix.id,
    name: ix.name || ix.id,
    torrent: ix.protocol === "torrent",
    enabled: !!ix.enabled && !ix.prowlarrTagStopped && !config?.prowlarr?.disabled,
    selected: selected.has(ix.id),
    today: today ? (today[ix.id] ?? 0) : undefined,
    ...quotaInfo(ix, Number(values.get("PSE_INDEXER_DAILY") || 1000)),
  }));
  const quick = config?.resolver?.sourceOrder?.quick;
  return {
    passive,
    automatic,
    staged,
    types: indexTypes(values.get("PSE_INDEXER_TYPES")),
    gateways,
    known: !!settings && values.has("PSE_INDEXER"),
    pre: isOn(values.get("PSE_PREDB")),
    quick: quick?.enabled
      ? {
          queue: !!quick.allowQueue,
          order: unique([...(quick.order ?? []), ...(!quick.explicit ? ["addons"] : [])]),
        }
      : undefined,
  };
}

// Project the configuration to public identifiers only. No account data, URLs or
// keys in the draft. A configured source is not proof of successful playback.
export function useInventory() {
  const [snapshot, setSnapshot] = useState<{
    ids: Tool[];
    partial: boolean;
    indexing: ReturnType<typeof indexingState>;
  }>();
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let stale = false;
    const refresh = async () => {
      const [config, settings] = await Promise.allSettled([
        api.getConfig(),
        apiFetch<Fields>("/pse/"),
      ]);
      if (stale) return;
      setSnapshot({
        indexing: indexingState(
          config.status === "fulfilled" ? config.value : undefined,
          settings.status === "fulfilled" ? settings.value : undefined,
        ),
        ids: installed(
          config.status === "fulfilled" ? config.value : undefined,
          settings.status === "fulfilled" ? settings.value : undefined,
        ),
        partial: config.status === "rejected" || settings.status === "rejected",
      });
    };
    void refresh();
    const reload = () => setTick((t) => t + 1);
    window.addEventListener("focus", reload);
    return () => {
      stale = true;
      window.removeEventListener("focus", reload);
    };
  }, [tick]);
  return {
    ids: snapshot?.ids ?? [],
    partial: snapshot?.partial,
    indexing: snapshot?.indexing,
    refresh: () => setTick((t) => t + 1),
  };
}
