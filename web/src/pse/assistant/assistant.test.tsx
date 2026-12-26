import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import { SimpleHome } from "../SimpleHome";
import { CATEGORIES } from "../navigation";
import { group, guides, tools, type Tool } from "./guides";
import {
  blank,
  choose,
  mediaIds,
  keyFor,
  restore,
  usages,
  type Medium,
  type Plan,
  type Usage,
} from "./model";
import { build } from "./paths";
import { installed } from "./inventory";
import { groups } from "./controls";

const { apiFetch, getConfig } = vi.hoisted(() => ({ apiFetch: vi.fn(), getConfig: vi.fn() }));
vi.mock("../../lib/api", () => ({ apiFetch, api: { getConfig } }));
const session = vi.hoisted(() => ({
  boot: {
    serverName: "test",
    authRequired: true,
    authenticated: true,
    admins: undefined as { id: number } | undefined,
  },
}));
vi.mock("../../app-context", () => ({ useApp: () => session }));
vi.mock("../../i18n", async (original) => ({
  ...(await original<typeof import("../../i18n")>()),
  getLocale: () => "fr",
}));
const wizard = () =>
  render(
    <MemoryRouter basename="/ether" initialEntries={["/ether/remix/accueil"]}>
      <SimpleHome />
    </MemoryRouter>,
  );
const click = (name: RegExp) => fireEvent.click(screen.getByRole("button", { name }));
beforeEach(() => {
  session.boot.authenticated = true;
  session.boot.admins = undefined;
  localStorage.clear();
  vi.clearAllMocks();
  getConfig.mockResolvedValue({});
  apiFetch.mockResolvedValue({ features: [] });
});
function plan(m: Medium, u: Usage[], selected: Tool[] = [], answers: Plan["answers"] = {}): Plan {
  const s = blank();
  return { ...s, media: [m], uses: { [m]: u }, selected, answers: { ...s.answers, ...answers } };
}
it("covers every source category and routes every guide to a console editor", () => {
  for (const id of ["Jellyfin", "Emby", "Silo"] as const) {
    expect(guides[id].to).toBe("/services/plexservers?type=" + id.toLowerCase());
  }
  for (const [id] of CATEGORIES) expect(group(id).length).toBeGreaterThan(0);
  expect(groups.flatMap(([id]) => group(id)).sort()).toEqual([...tools].sort());
  for (const k of tools) {
    const g = guides[k],
      url = new URL(g.to, "https://console.test");
    expect(url.origin).toBe("https://console.test");
    if (url.pathname === "/remix/sources")
      expect(CATEGORIES.some(([id]) => id === url.searchParams.get("source"))).toBe(true);
    expect(g.steps.length).toBeGreaterThan(0);
    expect(g.en).toBeTruthy();
  }
});
it("covers the 36 single-medium usage combinations with guidance, a player and a test", () => {
  let seen = 0;
  for (const m of mediaIds)
    for (let mask = 1; mask <= (m === "tv" ? 1 : 7); mask++) {
      const modes = m === "tv" ? [] : usages.filter((_, i) => mask & (1 << i));
      const result = build(plan(m, modes));
      expect(result.paths).toHaveLength(modes.length || 1);
      expect(result.readers).toHaveLength(1);
      for (const path of result.paths) {
        expect(path.advice).toBeTruthy();
        expect(path.test).toBeTruthy();
        expect(path.next.every((k) => path.allowed.includes(k))).toBe(true);
      }
      seen++;
    }
  expect(seen).toBe(36);
});
it("uses only allowed stored preferences and never restores links, credentials or arbitrary steps", () => {
  const s = restore(
    JSON.stringify({
      step: 99,
      media: ["movie", "bad"],
      uses: { movie: ["local", "remote"] },
      selected: ["db-tb", "https://invalid", "__proto__", "db-tb"],
      answers: { mount: "host", other: "secret" },
      counts: { bt_0: 4 },
      checks: { "db-tb.1": "checked", "x.1": "checked" },
    }),
  );
  expect(s.step).toBe(5);
  expect(s.selected).toEqual(["db-tb"]);
  expect(s.counts).toEqual({});
  expect(s.checks).toEqual({ "db-tb.1": "checked" });
  expect(JSON.stringify(s)).not.toContain("secret");
  expect(restore("not json")).toEqual(blank());
  expect(restore('{"step":3}').step).toBe(0);
});
it("recommends search after account selection and filters expert-only choices", () => {
  const s = plan(
    "movie",
    ["stream"],
    ["db-ad", "db-rd", "db-tb", "req_1", "sl", "mu_0", "ng", "tv_0"],
  );
  expect(build(s).paths[0]?.next).toContain("torrentio");
  s.selected.push("torrentio", "st-public", "st-self");
  s.answers["st-public"] = "catalog";
  s.answers["st-self"] = "direct";
  const result = build(s);
  expect(result.paths[0]?.missing).toBe(false);
  expect(result.tasks).toEqual(
    expect.arrayContaining(["db-ad", "db-tb", "db-rd", "torrentio", "st-public", "st-self"]),
  );
  for (const k of ["sl", "req_1", "mu_0", "ng", "tv_0"]) expect(result.tasks).not.toContain(k);
  expect(build({ ...s, expert: true }).tasks).toContain("sl");
});
it("distinguishes accounts, search, clients, servers and metadata", () => {
  const incomplete = (s: Plan) => build(s).paths[0]?.missing;
  expect(incomplete(plan("movie", ["stream"], ["alk", "db-tb"]))).toBe(true);
  expect(incomplete(plan("movie", ["stream"], ["alk", "db-ad"]))).toBe(false);
  expect(incomplete(plan("show", ["stream"], ["nn"]))).toBe(true);
  expect(incomplete(plan("show", ["stream"], ["nn", "hydra"]))).toBe(false);
  expect(incomplete(plan("show", ["download"], ["bt_0"]))).toBe(true);
  expect(incomplete(plan("show", ["download"], ["bt_0", "torz"]))).toBe(false);
  expect(incomplete(plan("movie", ["local"], ["plex"], { access: "guest" }))).toBe(true);
  expect(incomplete(plan("music", ["stream"], ["mu_2", "db-tb"]))).toBe(true);
  expect(incomplete(plan("music", ["stream"], ["mu_2", "db-rd"]))).toBe(false);
  expect(incomplete(plan("tv", [], ["tv_1"]))).toBe(true);
  expect(incomplete(plan("tv", [], ["tv_1", "tv_0"]))).toBe(false);
  expect(build(plan("book", ["stream"], ["torrentio"])).tasks).toEqual(["books"]);
  expect(build(plan("book", ["download"], ["req_0"])).tasks).toContain("audio");
  expect(choose(["req_0"], "req_1")).toEqual(["req_1"]);
  expect(
    build(plan("anime", ["stream"], ["seed"], { language: "vo", strict: "yes" })).warnings,
  ).toHaveLength(1);
});
it("checks native request prerequisites, legacy publication and audio destinations", () => {
  const requests = (ids: Tool[]) => plan("movie", ["stream"], ids, { requests: "yes" });
  expect(build(requests(["jscan"])).paths.at(-1)?.missing).toBe(false);
  expect(build(requests(["pscan"])).paths.at(-1)?.missing).toBe(true);
  const conflict = build(requests(["ng", "publish"]), true);
  expect(conflict.paths.at(-1)?.missing).toBe(true);
  expect(conflict.tasks).not.toContain("publish");
  expect(build(requests(["native", "seerr", "publish"])).tasks).not.toContain("publish");
  expect(build(plan("music", ["stream"], ["ng", "drop"], { requests: "yes" })).tasks).toContain(
    "audioKey",
  );
  const book = plan("book", ["download"], ["ng", "orbit", "req_0"], {
    requests: "yes",
    format: "both",
  });
  expect(build(book).paths.at(-1)?.next).toEqual(["piper"]);
  book.selected.push("piper");
  expect(build(book).paths.at(-1)?.missing).toBe(false);
});
it("uses the global torrent switch, runtime toggle values and configured client addresses", () => {
  const read = (enabled: string, url: string) =>
    installed(undefined, {
      features: [
        {
          fields: [
            { key: "PSE_TORRENT", value: enabled },
            { key: "PSE_TORRENT_URL", value: url },
            { key: "PSE_TORRENT2", value: " OUI " },
            { key: "PSE_TORRENT2_CLIENT", value: " Hydranos " },
            { key: "PSE_TORRENT2_URL", value: "http://client2" },
            { key: "PSE_TORRENT3", value: "true" },
            { key: "PSE_TORRENT3_CLIENT", value: "rtorrent" },
            { key: "PSE_TORRENT3_URL", value: "  " },
          ],
        },
      ],
    });
  expect(read("off", "http://client")).toEqual([]);
  expect(read("1", "")).toEqual(["bt_1"]);
  for (const on of ["on", "True", "yes", "oui", "1"])
    expect(read(on, "http://client")).toEqual(["bt_0", "bt_1"]);
});
it("does not read the owner's draft during sign-in", async () => {
  const key = keyFor("test");
  const owner = JSON.stringify(plan("movie", ["stream"]));
  localStorage.setItem(key, owner);
  session.boot.authenticated = false;
  const paused = wizard();
  expect(screen.queryByText("Films")).toBeNull();
  expect(getConfig).not.toHaveBeenCalled();
  paused.unmount();
  session.boot.authenticated = true;
  session.boot.admins = { id: 4 };
  wizard();
  expect(screen.getByRole("button", { name: "Films" })).toHaveAttribute("aria-pressed", "false");
  click(/^Musique$/);
  expect(localStorage.getItem(key)).toBe(owner);
  expect(restore(localStorage.getItem(keyFor("test", 4))).media).toEqual(["music"]);
});
it("syncs a reset across tabs and refuses a stale change before its storage event", () => {
  const key = keyFor("test");
  wizard();
  click(/^Films$/);
  localStorage.setItem(key, JSON.stringify(blank()));
  click(/^Musique$/);
  expect(restore(localStorage.getItem(key)).media).toEqual([]);
  click(/^Films$/);
  localStorage.setItem(key, JSON.stringify(blank()));
  fireEvent(window, new StorageEvent("storage", { key }));
  expect(screen.getByRole("button", { name: "Films" })).toHaveAttribute("aria-pressed", "false");
});
it("reads recognised flags without importing secrets", () => {
  expect(
    installed(undefined, {
      features: [
        {
          fields: [
            { key: "PSE_REQUESTS_ON", value: "on" },
            { key: "PSE_REQUESTS_NG", value: "on" },
            { key: "PSE_REQUESTS_KEY", value: "private" },
          ],
        },
      ],
    }),
  ).toEqual(["ng"]);
});
it("keeps the home tab, revisits a draft, refreshes access without writing, and separates manual checks", async () => {
  const app = wizard();
  const feedback = screen.getByRole("link", { name: /Donner mon avis/ });
  expect(feedback).toHaveAttribute("href", "https://github.com/Remix-Media/Ether-Remix/issues/new");
  expect(feedback).toHaveAttribute("target", "_blank");
  click(/^Films$/);
  click(/Continuer/);
  click(/En streaming/);
  click(/Continuer/);
  click(/^\+ TorBox$/);
  click(/^\+ Torrentio$/);
  click(/Choisir mes lecteurs/);
  click(/^Vela$/);
  click(/Continuer/);
  const editor = screen
    .getAllByRole("link", { name: /Configurer/ })
    .find((el) => el.getAttribute("href")?.includes("source=debrid"))!;
  expect(editor).toHaveAttribute("href", "/ether/remix/sources?source=debrid&from=assistant");
  expect(editor).toHaveAttribute("target", "_blank");
  expect(editor).toHaveAttribute("rel", "noopener noreferrer");
  getConfig.mockResolvedValue({
    debrid: { providers: [{ kind: "torbox", enabled: true, apiKey: "private" }] },
  });
  fireEvent.focus(window);
  await screen.findByText("Activé");
  expect(screen.getByText(/^0 \/ /)).toBeTruthy();
  expect(JSON.stringify(localStorage)).not.toContain("private");
  fireEvent.click(within(editor.closest("section")!).getByRole("button", { name: /J’ai vérifié/ }));
  app.unmount();
  wizard();
  await waitFor(() => expect(screen.getByText(/^1 \/ /)).toBeTruthy());
  expect(apiFetch.mock.calls.every((args) => args.length === 1 && args[0] === "/pse/")).toBe(true);
  expect(localStorage.getItem("remix.mode")).toBeNull();
  click(/Continuer/);
  expect(screen.getByText(/Essais déjà notés/)).toBeTruthy();
  click(/5. Mes connexions/);
  const reopened = screen
    .getAllByRole("link", { name: /Configurer/ })
    .find((el) => el.getAttribute("href")?.includes("source=debrid"))!;
  reopened.addEventListener("click", (e) => e.preventDefault());
  fireEvent.click(reopened);
  expect(screen.getByText(/^0 \/ /)).toBeTruthy();
});
