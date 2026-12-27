import type { Indexer } from "../lib/types";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
export const isOn = (v?: string) =>
  ["on", "1", "true", "yes", "oui"].includes(v?.trim().toLowerCase() ?? "");
export const isProwlarr = (ix: Indexer) => !!ix.prowlarrImport || ix.id.startsWith("prowlarr-");
export const eligibleGateway = (ix: Indexer) =>
  isProwlarr(ix) && !["addon", "cardigann", "stremio"].includes(ix.kind ?? "");

// Match releasedb.LoadSettings, including legacy environment aliases and
// the movie + show default when no value has been configured.
export function indexTypes(value?: string) {
  if (!value?.trim()) return "movie,show";
  const types = value.split(",").map((v) => v.trim().toLowerCase());
  return [
    types.some((v) => ["movie", "movies", "film", "films"].includes(v)) && "movie",
    types.some((v) => ["show", "shows", "series", "série", "séries"].includes(v)) && "show",
  ]
    .filter(Boolean)
    .join(",");
}

export type IndexPreset = "passive" | "staged";
// The URL is only a suggestion. The editor must ask before preparing a draft,
// and never carry a previous source list into an unattended search.
export function indexingDraft(mode: IndexPreset, types: string | null) {
  const values: Record<string, string> = {
    PSE_INDEXER_PASSIVE: mode === "passive" ? "on" : "off",
    PSE_INDEXER: mode === "staged" ? "on" : "off",
    PSE_INDEXER_STAGED: mode === "staged" ? "on" : "off",
  };
  if (mode === "staged") {
    values.PSE_INDEXER_SOURCES = "__none__";
    if (types === "movie" || types === "show" || types === "movie,show")
      values.PSE_INDEXER_TYPES = types;
  }
  return values;
}

export function quotaInfo(ix: Indexer, daily = 1000) {
  const p = ix.prowlarrImport;
  const h = p?.windowHours;
  const period = h === 1 || h === 24 ? h : 0;
  const hits = p?.queryLimit ?? 0;
  const grabs = p?.grabLimit ?? 0;
  const local = !ix.unlimitedDailyLimit && ix.dailyLimit > 0 ? ix.dailyLimit : 0;
  const cap =
    period && hits > 0
      ? Math.max(0, Math.min(daily, Math.floor(Math.min(local || hits, hits) / 20)))
      : 0;
  const unknown = L("inconnu", "unknown");
  const unit = (n: number) => (n > 0 && period ? n + " / " + period + " h" : unknown);
  const remote =
    L("Recherches et RSS", "Searches and RSS") +
    " " +
    unit(hits) +
    " · " +
    "Grabs" +
    " " +
    unit(grabs);
  const own = [
    local ? L("appels", "calls") + " " + local : "",
    ix.dailyGrabs > 0 ? "grabs " + ix.dailyGrabs : "",
  ].filter(Boolean);
  return {
    cap,
    remote,
    local: own.length ? L("Remix par jour UTC", "Remix per UTC day") + " · " + own.join(" · ") : "",
    detail:
      cap > 0
        ? L(
            "Indexation par titre, au plus " + cap + " par jour UTC",
            "Title indexing, at most " + cap + " per UTC day",
          )
        : !period || !hits
          ? L(
              "Fond bloqué, resynchronisez les limites dans Prowlarr.",
              "Background blocked, sync Prowlarr limits again.",
            )
          : L(
              "Indexation bloquée, budget inférieur à une requête.",
              "Indexing blocked, budget below one request.",
            ),
  };
}

export const prowlarrTestNote = () =>
  L(
    "Tester peut consommer une requête. Les limites et les pauses restent actives pendant le test.",
    "Testing may use a request. Limits and cooldowns still apply during tests.",
  );
