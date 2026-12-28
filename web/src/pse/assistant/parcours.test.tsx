import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { expect, it, vi } from "vitest";
import { Access } from "./Access";
import { Editor, forPath, type Choices } from "./controls";
import { guides, type Tool } from "./guides";
import { blank, restore, toggleAccess, type Medium, type PathId, type Plan } from "./model";
import { build } from "./paths";

vi.mock("../../i18n", async (original) => ({
  ...(await original<typeof import("../../i18n")>()),
  getLocale: () => "fr",
}));

function plan(uses: Plan["uses"], selected: Tool[] = [], answers: Plan["answers"] = {}): Plan {
  const s = blank();
  return {
    ...s,
    uses,
    media: Object.keys(uses) as Medium[],
    selected,
    answers: { ...s.answers, ...answers },
  };
}

function choices(initial: Plan) {
  const c: Choices = {
    plan: initial,
    enabled: [],
    update(patch) {
      c.plan = { ...c.plan, ...patch };
    },
    toggleTool(k) {
      c.update(toggleAccess(c.plan, k));
    },
  };
  return c;
}
function route(c: Choices, id: PathId) {
  const { paths } = build(c.plan);
  return forPath(
    c,
    paths.find((p) => p.id === id)!,
    paths,
  );
}

it("keeps video playback independent of torrent downloads, including flat drafts", () => {
  for (const indexer of ["jack", "pro"] as const) {
    const s = plan({ movie: ["stream"], music: ["download"] }, ["st-public", indexer, "bt_0"], {
      "st-public": "direct",
      pro: "torrent",
    });
    expect(build(s).paths.map((p) => p.missing)).toEqual([false, false]);
    expect(build(s).paths[0]?.selected).toEqual(["st-public"]);
  }
  const c = choices(plan({ show: ["stream"], music: ["download"] }, ["alk", "db-ad"]));
  route(c, "tracks").toggleTool("bt_0");
  route(c, "tracks").toggleTool("pro");
  const tracks = route(c, "tracks");
  tracks.update({ answers: { ...tracks.plan.answers, pro: "torrent" } });
  const result = build(c.plan);
  expect(result.paths[0]?.selected).not.toContain("pro");
  expect(result.paths.map((p) => p.missing)).toEqual([false, false]);
  expect(build({ ...c.plan, media: ["show"] }).tasks).not.toContain("pro");
});

it("allows a different protocol per use and preserves other uses after removal and reload", () => {
  const c = choices(plan({ movie: ["stream"], music: ["stream"] }, ["netmusic"]));
  for (const [id, provider, protocol] of [
    ["stream", "nn", "usenet"],
    ["music", "db-rd", "torrent"],
  ] as const) {
    route(c, id).toggleTool("pro");
    route(c, id).toggleTool(provider);
    const scope = route(c, id);
    scope.update({ answers: { ...scope.plan.answers, pro: protocol } });
  }
  expect(c.plan.answers.pro).toBeUndefined();
  expect(c.plan.protocols).toEqual({ stream: { pro: "usenet" }, music: { pro: "torrent" } });
  c.plan = restore(JSON.stringify(c.plan));
  expect(build(c.plan).paths.map((p) => p.missing)).toEqual([false, false]);
  route(c, "music").toggleTool("pro");
  expect(c.plan.scopes.pro).toEqual(["stream"]);
  expect(c.plan.protocols).toEqual({ stream: { pro: "usenet" } });
  expect(build(c.plan).paths.map((p) => p.missing)).toEqual([false, true]);
  c.toggleTool("pro");
  expect(c.plan.protocols).toEqual({});
  expect(c.plan.scopes.pro).toBeUndefined();
});

it("removes a shared service from only the current route of an older draft", () => {
  const c = choices(plan({ movie: ["stream"], tv: [] }, ["tv_2"]));
  route(c, "tv").toggleTool("tv_2");
  expect(c.plan.scopes.tv_2).toEqual(["stream"]);
  expect(build(c.plan).paths.map((p) => p.missing)).toEqual([false, true]);
});

it("rejects unknown path and protocol data from browser storage", () => {
  const s = plan({ movie: ["stream"] }, ["pro"]);
  const safe = restore(
    JSON.stringify({
      ...s,
      scopes: { pro: ["stream", "stream", "private"], sites: ["local"] },
      protocols: { stream: { pro: "private", lib: "ddl" }, music: { pro: "torrent" } },
    }),
  );
  expect(safe.scopes).toEqual({ pro: ["stream"] });
  expect(safe.protocols).toEqual({});
});

it("requires a compatible receiver for each of the two protocols", () => {
  for (const ix of ["pro", "sites"] as const) {
    const path = (uses: Plan["uses"], receivers: Tool[]) =>
      build(plan(uses, [ix, ...receivers], { [ix]: "both" })).paths[0]!;
    for (const uses of [{ book: ["stream"] }, { movie: ["stream"] }] as Plan["uses"][]) {
      expect(path(uses, ["nn"]).next).toContain("db-tb");
      expect(path(uses, ["db-tb"]).next).toContain("nn");
      expect(path(uses, ["db-tb", "nn"]).missing).toBe(false);
    }
    expect(path({ movie: ["download"] }, ["bt_0"]).next).toEqual(["lib"]);
    expect(path({ movie: ["download"] }, ["bt_0", "lib"]).missing).toBe(false);
  }
  expect(build(plan({ movie: ["download"] }, ["jack", "sl", "am"])).paths[0]?.next).toContain(
    "bt_0",
  );
});

it("checks music indexers and supports standalone music clients", () => {
  for (const usage of ["stream", "download"] as const) {
    const s = plan(
      { music: [usage] },
      usage === "stream" ? ["pro", "netmusic", "db-tb"] : ["pro", "bt_0"],
    );
    for (const pro of [undefined, "both", "usenet", "torrent"]) {
      s.answers.pro = pro;
      expect(build(s).paths[0]?.missing).toBe(pro !== "torrent");
    }
  }
  for (const client of ["sl", "am"] as const) {
    const local = build(plan({ music: ["download"] }, [client]));
    expect(local.paths[0]?.missing).toBe(false);
    expect(local.tasks).toEqual(expect.arrayContaining(["limits", client]));
  }
});

it("offers Xtream VOD without requiring live TV and lists live TV clients", () => {
  const video = build(plan({ movie: ["stream"] }, ["tv_2"]));
  expect(video.paths[0]).toMatchObject({ missing: false, advice: expect.stringMatching(/Xtream/) });
  expect(video.paths[0]?.allowed).not.toContain("tv_0");
  expect(build(plan({ tv: [] }, ["virtual"])).readers[0]?.ids).toEqual(
    expect.arrayContaining(["silo", "web"]),
  );
});

it("offers requester-specific libraries only for video with a native server", () => {
  const s = plan({ movie: ["stream"] }, ["perRequester"], { requests: "yes" });
  expect(build(s).paths.at(-1)?.next).toEqual(["native", "ng"]);
  s.selected.push("native");
  expect(build(s).paths.at(-1)?.missing).toBe(false);
  expect(guides.perRequester.to).toBe("/libraries?view=remix");
  expect(
    build(plan({ music: ["stream"] }, ["ng", "perRequester"], { requests: "yes" })).tasks,
  ).not.toContain("perRequester");
});

it("keeps audiobook streaming independent from BookOrbit requests", () => {
  const playback = build(plan({ book: ["stream"] }, ["ng", "orbit"], { requests: "yes" }));
  expect(playback.requestable).toBe(false);
  expect(playback.tasks).toEqual(["books"]);
  const s = plan({ book: ["download"] }, ["ng", "orbit", "pro", "lib", "bt_1"], {
    requests: "yes",
  });
  const downloads = build(s);
  expect(downloads.paths[0]?.allowed).toEqual(["req_0", "req_1", "piper", "audn"]);
  expect(downloads.paths.at(-1)?.next).toEqual(["req_0", "req_1"]);
  expect(downloads.tasks).toContain("audioKey");
  for (const k of ["pro", "lib", "bt_1"]) expect(downloads.tasks).not.toContain(k);
  for (const provider of ["req_0", "req_1"] as const) {
    const recorded = build({ ...s, selected: [...s.selected, provider] });
    expect(recorded.paths.every((p) => !p.missing)).toBe(true);
    expect(recorded.tasks).toContain("audio");
  }
});
it("requires local Piper conversion for EPUBs and an acquisition service for both formats", () => {
  const s = plan({ book: ["download"] }, ["ng", "orbit"], { requests: "yes", format: "epub" });
  expect(build(s).paths.at(-1)?.next).toEqual(["piper"]);
  s.selected.push("piper");
  expect(build(s).paths.every((p) => !p.missing)).toBe(true);
  s.answers.format = "both";
  expect(build(s).paths.at(-1)?.next).toEqual(["req_0", "req_1"]);
  s.selected.push("req_0");
  expect(build(s).paths.every((p) => !p.missing)).toBe(true);
});

it("links to the correct settings in a new tab for each selected account", () => {
  const c = choices(plan({ music: ["stream"] }, ["netmusic", "db-rd", "jf"]));
  const ui = () => (
    <MemoryRouter>
      <Editor id="netmusic" c={c} />
      <Editor id="remote" c={c} />
    </MemoryRouter>
  );
  const { rerender } = render(ui());
  const links = () => screen.getAllByRole("link").map((a) => a.getAttribute("href"));
  expect(links()).toEqual([guides.mu_2.to, "/apps/overview"]);
  c.plan.selected.push("db-ad", "px");
  rerender(ui());
  expect(links()).toEqual([guides.netmusic.to, guides.mu_2.to, "/apps/plex/remote"]);
  for (const a of screen.getAllByRole("link")) expect(a.getAttribute("target")).toBe("_blank");
  expect(guides.proxy_0.to).toContain("source=debrid");
  expect(guides.proxy_2.to).toBe("/server");
});

it("applies the guided protocol choice only to the route shown on screen", () => {
  const c = choices(plan({ movie: ["stream"], music: ["stream"] }, ["netmusic"]));
  const ui = () => (
    <MemoryRouter>
      <Access c={c} result={build(c.plan)} current="music" setCurrent={() => {}} />
    </MemoryRouter>
  );
  const { rerender } = render(ui());
  fireEvent.click(screen.getByText("Prowlarr"));
  rerender(ui());
  fireEvent.click(screen.getByRole("button", { name: "BitTorrent" }));
  expect(c.plan.protocols.music?.pro).toBe("torrent");
  expect(c.plan.scopes.pro).toEqual(["music"]);
  expect(build(c.plan).paths[0]?.selected).not.toContain("pro");
});

it("keeps iBroadcast separate from local book folders and supports a second music folder", () => {
  const s = plan({ book: ["local"], music: ["local"] }, ["ib"], { mount: "host" });
  expect(build(s).local).toEqual(["book"]);
  expect(build(s).tasks).not.toContain("localmusic");
  s.answers.musicFolders = "yes";
  expect(build(s).tasks).toContain("localmusic");
  expect(build(s).local).toEqual(["book", "music"]);
});
it("offers only Torznab-compatible indexers for music", () => {
  for (const p of build(plan({ music: ["stream", "download"] })).paths) {
    expect(p.allowed).not.toContain("sites");
    expect(p.allowed).not.toContain("zilean");
    expect(p.allowed).toEqual(expect.arrayContaining(["torz", "jack", "pro"]));
  }
});

it("keeps a legacy direct music source independent of mixed video protocols", () => {
  const s = plan(
    { movie: ["stream", "download"], music: ["stream"] },
    ["pro", "nn", "db-ad", "alk", "bt_0", "mu_0", "passive", "web"],
    { pro: "both" },
  );
  const result = build(s);
  expect(result.paths.map((p) => p.missing)).toEqual([false, true, false]);
  expect(result.paths[1]?.next).toEqual(["lib"]);
  expect(result.paths[2]?.selected).not.toContain("pro");
});
it("offers the right next step after an account, a directory or a channel plugin", () => {
  expect(build(plan({ music: ["stream"] }, ["db-rd"])).paths[0]?.next).toEqual([
    "netmusic",
    "mu_2",
  ]);
  expect(build(plan({ book: ["stream"] }, ["db-tb"])).paths[0]?.next).toContain("pro");
  expect(build(plan({ movie: ["stream"] }, ["stfr"])).paths[0]?.next).toContain("st-self");
  expect(build(plan({ tv: [] }, ["tvAddon"])).paths[0]?.missing).toBe(false);
});
it("offers only download automation for the media actually being saved", () => {
  const { tasks } = build(plan({ movie: ["stream"], show: ["download"] }, ["arr_0", "arr_1"]));
  expect(tasks).toContain("arr_1");
  expect(tasks).not.toContain("arr_0");
});
