import { render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../lib/api";
import type { EtherConfig } from "../lib/types";
import PsePage from "./PsePage";

const apiFetch = vi.fn();
vi.mock("../lib/api", async (original) => ({
  ...(await original<typeof import("../lib/api")>()),
  apiFetch: (...args: unknown[]) => apiFetch(...args),
}));
vi.mock("../app-context", () => ({
  useAppOptional: () => undefined,
  useApp: () => ({ dashboard: null, health: [], refreshDashboard: vi.fn() }),
}));
vi.mock("../i18n", async (original) => ({
  ...(await original<typeof import("../i18n")>()),
  getLocale: () => "en",
}));
vi.mock("../pages/sources/Indexers", () => ({
  AddonStreamsSection: () => null,
  IndexerList: () => null,
}));
vi.mock("../pages/sources/cards", () => ({ AddSourceGallery: () => null }));

const feature = (id: string, status?: Record<string, unknown>) => ({
  id,
  title: { fr: id, en: id },
  description: { fr: "", en: "" },
  fields: [],
  status,
});

function mount(config: unknown, features: unknown[]) {
  vi.spyOn(api, "getConfig").mockResolvedValue(config as EtherConfig);
  apiFetch.mockResolvedValue({ features });
  render(
    <MemoryRouter initialEntries={["/remix/sources"]}>
      <Routes>
        <Route path="/remix/:tab?" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
}
const tab = async (name: RegExp) =>
  within(await screen.findByRole("tablist", { name: "Source categories" })).getByRole("tab", {
    name,
  });

beforeEach(() => {
  window.localStorage.clear();
  window.localStorage.setItem("remix.mode", "expert");
  apiFetch.mockReset();
  vi.restoreAllMocks();
});

it("shows the relevant content as one plain sentence, without badges", async () => {
  mount({}, []);
  const text = await screen.findByText(/^Relevant content:/);
  expect(text.tagName).toBe("P");
  expect(text.textContent).toBe(
    "Relevant content: Movies, Shows, Anime. Subject to the provider’s available content.",
  );
  expect(text.children).toHaveLength(0);
});

it("marks a tab active or in error with hidden text, and leaves unknown tabs bare", async () => {
  mount({ debrid: { providers: [{ id: "d", enabled: true }] }, usenet: { providers: [] } }, [
    feature("alko", { active: true, state: { state: "error" } }),
    feature("sfr", { active: true, import: { state: "ok" } }),
    feature("xdcc", { active: false }),
  ]);
  const sfr = await tab(/StreamFusion Reborn/);
  await within(sfr).findByText("active");
  expect(within(await tab(/Alkodiques/)).getByText("error")).toBeTruthy();
  expect(await within(await tab(/Debrid/)).findByText("active")).toBeTruthy();
  expect(within(await tab(/Usenet/)).queryByText(/active|error/)).toBeNull();
  expect(within(await tab(/XDCC/)).queryByText(/active|error/)).toBeNull();
  expect(sfr.querySelector("[aria-hidden='true']")).toBeTruthy();
  expect(sfr.getAttribute("title")).toBeNull();
});

it("shows the SeerrCatalog state in its block title, only when known", async () => {
  mount({}, [feature("seerrcatalog", { active: true })]);
  const title = await screen.findByRole("heading", { name: /SeerrCatalog/ });
  expect(await within(title).findByText("On")).toBeTruthy();
});

it("shows no SeerrCatalog badge without a status", async () => {
  mount({}, [feature("seerrcatalog")]);
  const title = await screen.findByRole("heading", { name: /SeerrCatalog/ });
  expect(within(title).queryByText(/^(On|Off)$/)).toBeNull();
});

it("re-reads the configuration when the category changes", async () => {
  mount({ debrid: { providers: [] } }, []);
  const xdcc = await tab(/XDCC/);
  const debrid = await tab(/Debrid/);
  expect(within(debrid).queryByText("active")).toBeNull();
  vi.spyOn(api, "getConfig").mockResolvedValue({
    debrid: { providers: [{ id: "d", enabled: true }] },
  } as unknown as EtherConfig);
  xdcc.click();
  expect(await within(await tab(/Debrid/)).findByText("active")).toBeTruthy();
});

it("lists the configured sources in a summary and groups tabs by role", async () => {
  mount({ debrid: { providers: [{ id: "d", enabled: true }] } }, [
    feature("alko", { active: true, state: { state: "error" } }),
  ]);
  const summary = await screen.findByRole("group", { name: "My sources" });
  expect(await within(summary).findByText("Debrid")).toBeTruthy();
  expect(within(summary).getByText(/Alkodiques/)).toBeTruthy();
  expect(within(summary).queryByText("XDCC")).toBeNull();
  const tabs = await screen.findByRole("tablist", { name: "Source categories" });
  expect(within(tabs).getByText("Playback accounts")).toBeTruthy();
  expect(within(tabs).getByText("Download and sharing")).toBeTruthy();
});

it("keeps expert-only sources out of the summary in Simple mode and names the groups", async () => {
  window.localStorage.setItem("remix.mode", "simple");
  mount({ debrid: { providers: [{ id: "d", enabled: true }] } }, [
    feature("xdcc", { active: true }),
  ]);
  const summary = await screen.findByRole("group", { name: "My sources" });
  expect(await within(summary).findByText("Debrid")).toBeTruthy();
  expect(within(summary).queryByText("XDCC")).toBeNull();
  expect(screen.getByRole("group", { name: "Playback accounts" })).toBeTruthy();
});
