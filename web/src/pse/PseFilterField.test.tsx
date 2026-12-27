import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import PsePage from "./PsePage";

const apiFetch = vi.fn();
vi.mock("./LibraryLanguages", () => ({ LibraryLanguages: () => null }));
vi.mock("./SearchPriority", () => ({ SearchPriority: () => null }));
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

const field = (key: string, label: string) => ({
  key,
  kind: "filter",
  label: { fr: label, en: label },
  help: { fr: "", en: "" },
  default: "",
  value: "",
  source: "",
});

beforeEach(() => {
  window.localStorage.clear();
  window.localStorage.setItem("remix.mode", "expert");
  apiFetch.mockReset();
  apiFetch.mockResolvedValue({
    features: [
      {
        id: "ftp",
        title: { fr: "FTP", en: "FTP" },
        description: { fr: "", en: "" },
        fields: [field("PSE_FTP_HOST", "Server")],
      },
      {
        id: "playable",
        title: { fr: "Lecture", en: "Playback" },
        description: { fr: "", en: "" },
        fields: [field("PSE_PLAYABLE_FILTER", "Release criteria")],
      },
    ],
  });
});

it("shows a plain text field, not the language panel, for technical filter fields", async () => {
  render(
    <MemoryRouter initialEntries={["/remix/sources?source=ftp"]}>
      <Routes>
        <Route path="/remix/:tab?" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(await screen.findByRole("textbox", { name: "Server" })).toBeTruthy();
  expect(screen.queryByText("Languages")).toBeNull();
});

it("keeps the last indexed media type selected until another is enabled", async () => {
  apiFetch.mockResolvedValue({
    features: [
      {
        id: "indexer",
        title: { fr: "Indexation", en: "Indexing" },
        description: { fr: "", en: "" },
        fields: [
          {
            ...field("PSE_INDEXER_TYPES", "Indexed types"),
            kind: "multi",
            value: "films",
            options: [
              { value: "movie", label: { fr: "Films", en: "Movies" } },
              { value: "show", label: { fr: "Séries", en: "Shows" } },
            ],
          },
        ],
      },
    ],
  });
  render(
    <MemoryRouter initialEntries={["/remix/indexation?view=reglages&from=assistant"]}>
      <Routes>
        <Route path="/remix/:tab?" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  const movie = await screen.findByRole("checkbox", { name: "Movies" });
  const show = screen.getByRole("checkbox", { name: "Shows" });
  expect(movie).toBeChecked();
  expect(movie).toBeDisabled();
  fireEvent.click(show);
  expect(movie).toBeEnabled();
  fireEvent.click(movie);
  expect(movie).not.toBeChecked();
  expect(show).toBeChecked();
  expect(show).toBeDisabled();
});
