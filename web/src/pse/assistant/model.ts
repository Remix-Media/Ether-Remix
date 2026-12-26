import { group, isTool, type Tool } from "./guides";
import { getLocale } from "../../i18n";
export const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
export const translate = ([fr, en]: readonly [string, string]) => L(fr, en);
export const media = {
  movie: ["Films", "Movies"],
  show: ["Séries", "TV shows"],
  anime: ["Animés", "Anime"],
  music: ["Musique", "Music"],
  book: ["Livres audio", "Audiobooks"],
  tv: ["TV en direct", "Live TV"],
} as const;
export const usage = {
  stream: ["En streaming", "Streaming"],
  download: ["En téléchargement", "Download"],
  local: ["Déjà stockés", "Already stored"],
} as const;
export type Medium = keyof typeof media;
export type Usage = keyof typeof usage;
export const mediaIds = Object.keys(media) as Medium[];
export const usages = Object.keys(usage) as Usage[];
export const toggle = <T>(items: T[], id: T) =>
  items.includes(id) ? items.filter((x) => x !== id) : [...items, id];
export const unique = <T>(items: T[]) => Array.from(new Set(items));
export const addons: Tool[] = ["st-public", "st-self", "st", "comet", "aiostreams"];
export const clients: Tool[] = ["bt_0", "bt_1", "bt_2"];
export const debrid = group("debrid").filter((k) => k !== "importDecypharr");
export const musicAccounts: Tool[] = ["db-ad", "db-rd", "db-tb"];
export const receivers: Tool[] = ["sl", "am"];
export const servers: Tool[] = ["plex", "Emby", "Jellyfin", "Silo"];
export const exclusive: Tool[][] = [
  ["native", "ng"],
  ["pscan", "jscan"],
  ["req_0", "req_1"],
  ["passive", "idx"],
  group("ai"),
];
export const repeatable: Tool[] = [
  ...clients,
  ...servers,
  ...debrid,
  "nn",
  "st-public",
  "st-self",
  "disk",
  "pro",
  "torz",
  "newz",
  "ib",
];
export const options = {
  setup: ["new", "existing"],
  own: ["yes", "no", "unknown"],
  keep: ["yes", "no", "unknown"],
  access: ["folders", "owner", "guest", "unknown"],
  files: ["yes", "no"],
  mount: ["host", "nas", "unknown"],
  pro: ["torrent", "usenet", "both"],
  sites: ["torrent", "usenet", "both"],
  lib: ["search", "ddl"],
  requests: ["yes", "no"],
  format: ["book", "epub", "both"],
  language: ["any", "fr", "vo", "exceptions"],
  strict: ["yes", "no"],
  quality: ["auto", "hd", "uhd", "low"],
  sharing: ["single", "family"],
  remote: ["yes", "no"],
  layout: ["keep", "custom"],
  order: ["keep", "custom"],
};
const roles = ["direct", "torrent", "catalog", "unknown"];
type Answer = keyof typeof options | Tool;
export type Status = "checked" | "later" | "failed";
export interface Plan {
  step: number;
  expert: boolean;
  media: Medium[];
  uses: Partial<Record<Medium, Usage[]>>;
  selected: Tool[];
  answers: Partial<Record<Answer, string>>;
  counts: Partial<Record<Tool, number>>;
  checks: Record<string, Status>;
  priority: Tool[];
}
export function blank(): Plan {
  return {
    step: 0,
    expert: false,
    media: [],
    uses: {},
    selected: [],
    answers: {
      setup: "new",
      language: "any",
      quality: "auto",
      sharing: "single",
      remote: "no",
      layout: "keep",
      order: "keep",
      format: "book",
      strict: "no",
    },
    counts: {},
    checks: {},
    priority: [],
  };
}
export const missingUsage = (s: Plan) => s.media.find((m) => m !== "tv" && !s.uses[m]?.length);
export function maxStep(s: Plan) {
  return !s.media.length ? 0 : missingUsage(s) ? 1 : 5;
}
export const checkKey = (k: Tool, i: number) => k + "." + i;
export function restore(raw: string | null): Plan {
  const s = blank();
  if (!raw) return s;
  try {
    const v: Plan = JSON.parse(raw);
    const pick = <T>(a: T[], allowed: T[]) =>
      Array.isArray(a) ? unique(a.filter((x) => allowed.includes(x))) : [];
    s.media = pick(v.media, mediaIds);
    for (const m of mediaIds) if (v.uses?.[m]) s.uses[m] = pick(v.uses[m], usages);
    const tools = (a: Tool[]) => (Array.isArray(a) ? unique(a.filter(isTool)) : []);
    for (const k of tools(v.selected)) s.selected = choose(s.selected, k);
    s.priority = tools(v.priority);
    for (const k of [...(Object.keys(options) as (keyof typeof options)[]), ...addons]) {
      const allowed = Object.hasOwn(options, k) ? options[k as keyof typeof options] : roles;
      const val = v.answers?.[k];
      if (val && allowed.includes(val)) s.answers[k] = val;
    }
    for (const k of repeatable) {
      const n = v.counts?.[k];
      if (n && Number.isInteger(n) && n > 1 && n <= limit(k)) s.counts[k] = n;
    }
    for (const [key, val] of Object.entries(v.checks ?? {})) {
      const [k, i] = key.split(".");
      if (
        isTool(k) &&
        i &&
        String(Number(i)) === i &&
        Number.isInteger(+i) &&
        +i >= 1 &&
        +i <= (s.counts[k] ?? 1) &&
        key === checkKey(k, +i) &&
        ["checked", "later", "failed"].includes(val)
      )
        s.checks[key] = val;
    }
    s.expert = v.expert === true;
    if (Number.isInteger(v.step)) s.step = Math.min(maxStep(s), Math.max(0, v.step));
    return s;
  } catch {
    return blank();
  }
}
export const limit = (k: Tool) => (clients.includes(k) ? 3 : 50);
export function choose(list: Tool[], id: Tool) {
  if (list.includes(id)) return list.filter((k) => k !== id);
  const incompatible = exclusive.find((g) => g.includes(id));
  return [...list.filter((k) => !incompatible?.includes(k)), id];
}
export const countClients = (s: Plan) =>
  clients.reduce((n, k) => n + (s.selected.includes(k) ? (s.counts[k] ?? 1) : 0), 0);
export function suggest(s: Plan): Usage[] {
  const out: Usage[] = [];
  if (s.answers.own === "yes") out.push("local");
  if (s.answers.keep === "yes") out.push("download");
  if (!out.length) out.push("stream");
  return out;
}
export const keyFor = (server: string, admin?: number) =>
  "remix.setup.beta.v1." + JSON.stringify([server, admin ?? "owner"]);
