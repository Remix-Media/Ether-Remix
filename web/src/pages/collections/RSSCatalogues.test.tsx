import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../../lib/api";
import RSSCatalogues, { newRSSCatalogue } from "./RSSCatalogues";

afterEach(() => vi.restoreAllMocks());
const mount = () =>
  render(
    <MemoryRouter>
      <RSSCatalogues />
    </MemoryRouter>,
  );
describe("RSS catalogue editor", () => {
  it("saves grouped feeds and all destinations without the collection editor", async () => {
    vi.spyOn(api, "collections").mockResolvedValue([]);
    const save = vi
      .spyOn(api, "createCollection")
      .mockImplementation(async (sp) => ({ ...sp, id: "42" }));
    mount();
    fireEvent.click(screen.getByRole("button", { name: "Create" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Latest releases" } });
    fireEvent.change(screen.getByLabelText("RSS feed URL"), {
      target: { value: "https://example.test/a" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add RSS feed" }));
    fireEvent.change(screen.getAllByLabelText("RSS feed URL")[1]!, {
      target: { value: "https://example.test/b" },
    });
    fireEvent.click(screen.getByLabelText("Movies — Recommendations"));
    fireEvent.click(screen.getByLabelText("TV Shows — Recommendations"));
    fireEvent.change(screen.getByLabelText("Movies — Library name"), {
      target: { value: "New films" },
    });
    fireEvent.change(screen.getByLabelText("TV Shows — Library name"), {
      target: { value: "New series" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(save).toHaveBeenCalledOnce());
    expect(save.mock.calls[0]![0]).toMatchObject({
      name: "Latest releases",
      mediaType: "mixed",
      browseInApps: false,
      rssHome: true,
      rssCatalog: {
        movies: true,
        shows: true,
        movieLibrary: "New films",
        showLibrary: "New series",
      },
      sources: [
        { kind: "rss", url: "https://example.test/a" },
        { kind: "rss", url: "https://example.test/b" },
      ],
    });
  });
  it("preserves a sealed feed URL when renaming and reports save failures", async () => {
    const sp = {
      ...newRSSCatalogue(),
      id: "42",
      name: "News",
      sources: [{ kind: "rss" as const, url: "ether-sealed:fixture" }],
    };
    vi.spyOn(api, "collections").mockResolvedValue([sp]);
    const save = vi.spyOn(api, "updateCollection").mockRejectedValue(new Error("Save failed"));
    mount();
    fireEvent.click(await screen.findByRole("button", { name: /News/ }));
    expect(screen.getByLabelText("RSS feed URL")).toHaveValue("");
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Renamed" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByRole("alert");
    expect(save.mock.calls[0]![1].sources[0]).toMatchObject({ url: "ether-sealed:fixture" });
    expect(screen.getByLabelText("Name")).toHaveValue("Renamed");
  });
  it("keeps Save outside the scroller and tests each feed without saving", async () => {
    vi.spyOn(api, "collections").mockResolvedValue([]);
    const save = vi.spyOn(api, "createCollection");
    const preview = vi
      .spyOn(api, "previewCollection")
      .mockRejectedValueOnce(new Error("RSS unavailable"))
      .mockResolvedValueOnce({
        total: 0,
        items: [],
        warnings: ["No matching releases"],
        tookMs: 12,
      });
    mount();
    fireEvent.click(screen.getByRole("button", { name: "Create" }));
    fireEvent.change(screen.getByLabelText("RSS feed URL"), {
      target: { value: "https://example.test/a" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add RSS feed" }));
    fireEvent.change(screen.getAllByLabelText("RSS feed URL")[1]!, {
      target: { value: "https://example.test/b" },
    });
    const scroll = screen.getByRole("region", { name: "RSS catalogues" });
    expect(scroll).toHaveClass("min-h-0", "flex-1", "overflow-y-auto");
    const saveButton = screen.getByRole("button", { name: "Save" });
    expect(scroll.contains(saveButton)).toBe(false);
    expect(saveButton).toHaveAttribute("form", "rss-catalogue-form");
    fireEvent.click(screen.getByRole("button", { name: "Test RSS feeds" }));
    await screen.findByText("RSS unavailable");
    await screen.findByText("No matching releases");
    expect(preview).toHaveBeenCalledTimes(2);
    expect(preview.mock.calls[0]![0].sources).toEqual([
      { kind: "rss", url: "https://example.test/a" },
    ]);
    expect(preview.mock.calls[1]![0].sources).toEqual([
      { kind: "rss", url: "https://example.test/b" },
    ]);
    expect(save).not.toHaveBeenCalled();
    await waitFor(() => expect(saveButton).not.toBeDisabled());
    fireEvent.change(screen.getAllByLabelText("RSS feed URL")[0]!, {
      target: { value: "https://example.test/c" },
    });
    expect(screen.queryByText("RSS unavailable")).not.toBeInTheDocument();
  });
  it("tests a saved sealed URL individually and shows the identified titles", async () => {
    vi.spyOn(api, "collections").mockResolvedValue([
      {
        ...newRSSCatalogue(),
        id: "42",
        name: "News",
        sources: [{ kind: "rss", url: "ether-sealed:fixture" }],
      },
    ]);
    const preview = vi.spyOn(api, "previewCollection").mockResolvedValue({
      total: 1,
      items: [{ key: "movie:42", title: "Example film", type: "movie", year: 2020 }],
      warnings: [],
      tookMs: 5,
    });
    mount();
    fireEvent.click(await screen.findByRole("button", { name: /News/ }));
    fireEvent.click(screen.getByRole("button", { name: "Test feed" }));
    await screen.findByText("Example film");
    expect(preview.mock.calls[0]![0].sources[0]).toMatchObject({ url: "ether-sealed:fixture" });
  });
});

it("uses each feed proxy for preview and save, retaining masked saved credentials", async () => {
  const sp = {
    ...newRSSCatalogue(),
    id: "42",
    name: "Private feed",
    sources: [
      {
        kind: "rss" as const,
        url: "ether-sealed:feed",
        rssProxy: {
          mode: "mediaflow" as const,
          url: "ether-sealed:relay",
          auth: "ether-sealed:auth",
        },
      },
    ],
  };
  vi.spyOn(api, "collections").mockResolvedValue([sp]);
  const preview = vi
    .spyOn(api, "previewCollection")
    .mockResolvedValue({ items: [], total: 0, warnings: [], tookMs: 1 });
  const save = vi.spyOn(api, "updateCollection").mockResolvedValue(sp);
  mount();
  fireEvent.click(await screen.findByRole("button", { name: /Private feed/ }));
  expect(screen.getByLabelText("Proxy or relay address")).toHaveValue("");
  expect(screen.getByLabelText("MediaFlow API password")).toHaveValue("");
  fireEvent.click(screen.getByRole("button", { name: "Test feed" }));
  await waitFor(() => expect(preview).toHaveBeenCalled());
  expect(preview.mock.calls[0]![0].sources[0]).toMatchObject({ rssProxy: sp.sources[0]!.rssProxy });
  await waitFor(() => expect(screen.getByRole("button", { name: "Save" })).not.toBeDisabled());
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(save).toHaveBeenCalled());
  expect(save.mock.calls[0]![1].sources[0]).toMatchObject({ rssProxy: sp.sources[0]!.rssProxy });
});
