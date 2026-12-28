import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { expect, it, vi } from "vitest";
import type { EtherConfig, Indexer } from "../../lib/types";
import { toggleAccess, blank, type Plan } from "./model";
import { build } from "./paths";
import { ReleasePath } from "./ReleasePath";
import { installed, indexingState } from "./inventory";
import { indexingDraft, indexTypes, quotaInfo } from "../indexingPlan";
import { useState } from "react";

const { apiFetch } = vi.hoisted(() => ({ apiFetch: vi.fn() }));
vi.mock("../../lib/api", () => ({ apiFetch }));
const ix = {
  id: "prowlarr-1",
  name: "Public name",
  enabled: true,
  protocol: "torrent",
  url: "https://private.test",
  apiKey: "secret",
  dailyLimit: 100,
  prowlarrImport: { windowHours: 1, queryLimit: 200, grabLimit: 25 },
} as Indexer;
const cfg = { indexers: [ix] } as EtherConfig;
const settings = (flag: string, types = "movie,show") => ({
  features: [
    {
      id: "indexer",
      fields: [
        { key: "PSE_INDEXER", value: "on" },
        { key: "PSE_INDEXER_PASSIVE", value: flag },
        { key: "PSE_INDEXER_STAGED", value: "on" },
        { key: "PSE_INDEXER_SOURCES", value: "prowlarr-1" },
        { key: "PSE_INDEXER_TYPES", value: types },
      ],
    },
  ],
});
it("mirrors the server options, keeping gateway credentials out of the plan", () => {
  for (const flag of ["1", "on", " YES ", "true", "oui"]) {
    const state = indexingState(cfg, settings(flag));
    expect(state.passive).toBe(true);
    expect(installed(cfg, settings(flag))).toEqual(["pro", "passive"]);
    expect(JSON.stringify(state)).not.toMatch(/secret|private/);
    expect(state.gateways[0]).toMatchObject({ name: "Public name", cap: 5, selected: true });
  }
  expect(installed({ ...cfg, prowlarr: { disabled: true } }, settings("off"))).toEqual(["idx"]);
  expect(quotaInfo({ ...ix, prowlarrImport: { queryLimit: 500 } }).cap).toBe(0);
  expect(quotaInfo({ ...ix, dailyLimit: 19 }).cap).toBe(0);
  expect(quotaInfo(ix, 2).cap).toBe(2);
  expect(
    indexingState(cfg, {
      features: [{ id: "indexer", status: { stats: { today: { "prowlarr-1": 3 } } }, fields: [] }],
    }).gateways[0]?.today,
  ).toBe(3);
  expect(indexingDraft("staged", "movie")).toMatchObject({
    PSE_INDEXER: "on",
    PSE_INDEXER_SOURCES: "__none__",
    PSE_INDEXER_TYPES: "movie",
    PSE_INDEXER_PASSIVE: "off",
  });
  expect(indexingDraft("staged", "bad")).not.toHaveProperty("PSE_INDEXER_TYPES");
  expect(indexingDraft("passive", null)).toEqual({
    PSE_INDEXER: "off",
    PSE_INDEXER_PASSIVE: "on",
    PSE_INDEXER_STAGED: "off",
  });
});
function Preview({ initial, types }: { initial: Plan; types?: string }) {
  const [plan, set] = useState(initial);
  const c = {
    plan,
    update: vi.fn(),
    enabled: [],
    toggleTool: (k: Plan["selected"][number]) => set({ ...plan, ...toggleAccess(plan, k) }),
  };
  return (
    <MemoryRouter basename="/ether" initialEntries={["/ether/remix/accueil"]}>
      <ReleasePath
        c={c}
        state={indexingState(cfg, settings("off", types))}
        result={build(plan)}
        review={false}
      />
    </MemoryRouter>
  );
}
it("keeps local files out of online discovery", () => {
  const view = render(
    <Preview initial={{ ...blank(), media: ["movie"], uses: { movie: ["local"] } }} />,
  );
  expect(view.container).toBeEmptyDOMElement();
});
it("opens only the film preset, reads local counts on demand and never saves", async () => {
  apiFetch.mockResolvedValue({ movie: { titles: 140, alko: 112 } });
  render(
    <Preview
      initial={{
        ...blank(),
        media: ["movie"],
        uses: { movie: ["stream"] },
        selected: ["alk", "db-ad"],
      }}
    />,
  );
  expect(apiFetch).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: /Count catalogue|Compter les titres/ }));
  expect(await screen.findByText(/112.*Alkodiques/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /Imports only|Imports seuls/ }));
  const link = () => screen.getByRole("link", { name: /Open indexing|Ouvrir les réglages/ });
  expect(link()).toHaveAttribute("target", "_blank");
  expect(link().getAttribute("href")).toContain("indexing=passive");
  fireEvent.click(screen.getByRole("button", { name: /Fill gaps|Compléter les manques/ }));
  expect(link().getAttribute("href")).toContain("indexing=staged&types=movie");
  expect(screen.queryByText(/Public name/)).toBeNull();
  expect(apiFetch.mock.calls).toEqual([["/pse/indexer/coverage"]]);
});

it("checks actual server media types before confirming staged discovery", () => {
  expect(indexTypes()).toBe("movie,show");
  expect(indexTypes("")).toBe("movie,show");
  expect(indexTypes("Séries, films, SHOW")).toBe("movie,show");
  const plan: Plan = {
    ...blank(),
    media: ["movie"],
    uses: { movie: ["stream"] },
    selected: ["idx"],
  };
  const view = render(<Preview initial={plan} />);
  const mismatch = /indexed content types differ|types de contenus indexés diffèrent/;
  expect(screen.getByText(mismatch)).toBeTruthy();
  view.rerender(<Preview initial={plan} types="films" />);
  expect(screen.queryByText(mismatch)).toBeNull();
  expect(screen.queryByText(/Choix non confirmé|Choice not confirmed/)).toBeNull();
});
