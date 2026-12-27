import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { ImportedSources } from "./ImportedSources";
vi.mock("../lib/api", () => ({
  api: {
    getConfig: async () => ({
      indexers: [
        { id: "a", name: "Zeta", kind: "stremio", enabled: true },
        { id: "b", name: "Alpha", protocol: "torrent", enabled: true },
        { id: "c", name: "Beta", protocol: "usenet", enabled: true },
      ],
    }),
  },
}));
it("includes newly configured sources and keeps hidden selections when filtering", async () => {
  const change = vi.fn();
  render(
    <ImportedSources
      value="c"
      onChange={change}
      options={["a", "c"].map((value) => ({ value, label: { fr: value, en: value } }))}
    />,
  );
  await screen.findByText("Zeta");
  fireEvent.click(screen.getByLabelText(/Source category|Catégorie de source/));
  fireEvent.click(await screen.findByRole("option", { name: "BitTorrent" }));
  expect(screen.queryByText("Zeta")).toBeNull();
  fireEvent.click(screen.getByLabelText("Alpha"));
  expect(change).toHaveBeenLastCalledWith("b,c");
  fireEvent.click(screen.getByLabelText(/Source category|Catégorie de source/));
  expect(await screen.findByRole("option", { name: "Usenet" })).toBeTruthy();
});

it("filters and sorts by content while retaining selected sources outside the filter", async () => {
  const change = vi.fn();
  render(<ImportedSources value="a,c" options={[]} onChange={change} />);
  await screen.findByText("Zeta");
  fireEvent.click(screen.getByLabelText("Source content"));
  fireEvent.click(await screen.findByRole("option", { name: "Albums via debrid" }));
  expect(screen.queryByText("Zeta")).toBeNull();
  expect(screen.queryByText("Beta")).toBeNull();
  fireEvent.click(screen.getByLabelText("Alpha"));
  expect(change).toHaveBeenLastCalledWith("a,b,c");
  fireEvent.click(screen.getByLabelText("Sort sources"));
  fireEvent.click(await screen.findByRole("option", { name: "Content then name" }));
  expect(screen.getByLabelText("Alpha")).toBeTruthy();
});

it("shows effective automatic addons as checked and makes the mode explicit", async () => {
  render(<ImportedSources value="" options={[]} onChange={vi.fn()} />);
  const addon = await screen.findByLabelText("Zeta");
  expect(addon).toBeChecked();
  expect(addon).toBeDisabled();
  expect(screen.getByLabelText("Alpha")).not.toBeChecked();
});

it("keeps a custom empty selection empty instead of restoring automatic addons", async () => {
  const change = vi.fn();
  render(<ImportedSources value="a" options={[]} onChange={change} />);
  fireEvent.click(await screen.findByLabelText("Zeta"));
  expect(change).toHaveBeenLastCalledWith("__none__");
});

it("offers only eligible Prowlarr rows in staged mode, without implicit consent", async () => {
  const { api } = await import("../lib/api");
  const spy = vi.spyOn(api, "getConfig").mockResolvedValueOnce({
    indexers: [
      { id: "addon", kind: "stremio", enabled: true, name: "Stremio" },
      { id: "prowlarr-2", name: "No budget", enabled: true },
      {
        id: "prowlarr-3",
        name: "Low",
        enabled: true,
        prowlarrImport: { queryLimit: 10, windowHours: 1 },
      },
      {
        id: "prowlarr-4",
        name: "Usable",
        enabled: true,
        prowlarrImport: { queryLimit: 200, grabLimit: 12, windowHours: 24 },
      },
    ],
  } as unknown as Awaited<ReturnType<typeof api.getConfig>>);
  const onChange = vi.fn();
  render(<ImportedSources staged value="" options={[]} onChange={onChange} />);
  const usable = await screen.findByLabelText("Usable");
  expect(screen.queryByLabelText("Stremio")).toBeNull();
  expect(screen.getByLabelText("No budget")).toBeDisabled();
  expect(screen.getByLabelText("Low")).toBeDisabled();
  expect(usable).not.toBeChecked();
  expect(screen.getByText(/200 \/ 24 h.*12 \/ 24 h/)).toBeTruthy();
  fireEvent.click(usable);
  expect(onChange).toHaveBeenLastCalledWith("prowlarr-4");
  spy.mockRestore();
});
