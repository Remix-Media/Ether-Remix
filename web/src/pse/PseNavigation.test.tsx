import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import PsePage from "./PsePage";

const apiFetch = vi.fn();
vi.mock("../lib/api", async (original) => ({
  ...(await original<typeof import("../lib/api")>()),
  apiFetch: (...args: unknown[]) => apiFetch(...args),
}));
vi.mock("../i18n", async (original) => ({
  ...(await original<typeof import("../i18n")>()),
  getLocale: () => "fr",
}));
vi.mock("./VostfrTitles", () => ({ VostfrTitles: () => <div>Titres en VOSTFR à la demande</div> }));
vi.mock("./RemixSources", () => ({
  RemixSources: ({ indexing, music }: { indexing: React.ReactNode; music: React.ReactNode }) => (
    <>
      {indexing}
      {music}
    </>
  ),
}));
vi.mock("./IndexerDetails", () => ({ IndexerDetails: () => <div>Tableau statistiques</div> }));
vi.mock("./IndexerActivity", () => ({ IndexerActivity: () => null }));
vi.mock("./SearchPriority", () => ({ SearchPriority: () => null }));
vi.mock("./LibraryLanguages", () => ({ LibraryLanguages: () => null }));
vi.mock("./OwnedMedia", () => ({ IBroadcastSource: () => null }));
vi.mock("./MusicAccess", () => ({ MusicAccess: () => null }));
vi.mock("./MusicExplorer", () => ({ MusicExplorer: () => <div>Catalogue musical exploré</div> }));
vi.mock("./MusicPlaylists", () => ({ MusicPlaylists: () => null }));
vi.mock("./SourceOrder", () => ({ SourceOrder: () => null }));
vi.mock("./ThemeLibraries", () => ({ ThemeLibraries: () => null }));
// Ces scénarios décrivent le mode expert : le mode simple a ses propres tests (RemixSimpleMode.test.tsx).
beforeEach(() => window.localStorage.setItem("remix.mode", "expert"));
const txt = (s: string) => ({ fr: s, en: s });

it("orders tabs and lets vertically listed imported sources be selected and saved", async () => {
  const data = {
    features: [
      {
        id: "indexer",
        title: txt("Indexation"),
        description: txt(""),
        fields: [
          {
            key: "PSE_INDEXER_SOURCES",
            kind: "multi",
            label: txt("Sources importées"),
            help: txt("Sources sélectionnées"),
            default: "",
            value: "",
            source: "console",
            options: [
              { value: "a", label: txt("Prowlarr") },
              { value: "b", label: txt("AIOStreams") },
            ],
          },
        ],
      },
    ],
  };
  apiFetch.mockResolvedValue(data);
  render(
    <MemoryRouter initialEntries={["/remix/sources?source=indexation"]}>
      <Routes>
        <Route path="/remix/:tab" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  const source = await screen.findByLabelText("Prowlarr");
  fireEvent.click(source.closest("details")!.querySelector("summary")!);
  expect(screen.getByRole("table")).toBeTruthy();
  fireEvent.click(screen.getByLabelText("Mode de sélection"));
  fireEvent.click(await screen.findByRole("option", { name: /Personnalis/ }));
  fireEvent.click(screen.getByLabelText("Prowlarr"));
  fireEvent.click(screen.getByRole("button", { name: /Save|Enregistrer/ }));
  await waitFor(() =>
    expect(
      apiFetch.mock.calls.some(
        ([path, init]) =>
          path === "/pse/" &&
          (init as RequestInit)?.method === "PUT" &&
          String((init as RequestInit)?.body).includes('"PSE_INDEXER_SOURCES":"a"'),
      ),
    ).toBe(true),
  );
});

it("redirects the former on-demand tab to the Playback VOSTFR view", async () => {
  apiFetch.mockResolvedValue({ features: [] });
  render(
    <MemoryRouter initialEntries={["/remix/demande"]}>
      <Routes>
        <Route path="/remix/:tab" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(await screen.findByText("Titres en VOSTFR à la demande")).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Lecture", level: 1 })).toBeTruthy();
  expect(screen.getByRole("button", { name: "VOSTFR" }).getAttribute("aria-pressed")).toBe("true");
});

it("redirects a legacy indexing anchor to its new source category", async () => {
  apiFetch.mockResolvedValue({
    features: [{ id: "indexer", title: txt("Indexation"), description: txt(""), fields: [] }],
  });
  render(
    <MemoryRouter initialEntries={["/remix/films#pse-indexer"]}>
      <Routes>
        <Route path="/remix/:tab" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(await screen.findByRole("heading", { name: "Indexation", level: 1 })).toBeTruthy();
});

it("opens the overview statistics when entering Remix without a tab", async () => {
  apiFetch.mockResolvedValue({ features: [] });
  render(
    <MemoryRouter initialEntries={["/remix"]}>
      <Routes>
        <Route path="/remix/:tab?" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(await screen.findByText("Tableau statistiques")).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Statistiques", level: 1 })).toBeTruthy();
});

it("redirige les anciens favoris en conservant paramètres et ancre", async () => {
  apiFetch.mockResolvedValue({ features: [] });
  render(
    <MemoryRouter
      initialEntries={["/accent/sources?source=musique&musicGroup=ibroadcast#music-ibroadcast"]}
    >
      <Routes>
        <Route path="/accent/:tab?" element={<PsePage />} />
        <Route path="/remix/:tab?" element={<LocationProbe />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(
    await screen.findByText("/remix/sources?source=musique&musicGroup=ibroadcast#music-ibroadcast"),
  ).toBeTruthy();
});

function LocationProbe() {
  const l = useLocation();
  return <p>{l.pathname + l.search + l.hash}</p>;
}
it("réserve les informations Subsonic et bibliothèque aux contenus musicaux", async () => {
  apiFetch.mockResolvedValue({
    features: [
      {
        id: "music",
        title: txt("Musique"),
        description: txt(""),
        fields: [],
        status: { active: true, library: { artist: 2, album: 3, track: 4 } },
      },
    ],
  });
  const page = (path: string) => (
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/remix/:tab" element={<PsePage />} />
      </Routes>
    </MemoryRouter>
  );
  const sources = render(page("/remix/sources?source=musique"));
  await screen.findByRole("tab", { name: "Eclipse" });
  expect(screen.queryByText(/Adresse Subsonic/)).toBeNull();
  expect(screen.queryByText(/2 artistes, 3 albums, 4 titres/)).toBeNull();
  sources.unmount();
  render(page("/remix/contenus?content=musique"));
  expect(await screen.findByText(/Adresse Subsonic/)).toBeTruthy();
  const library = screen.getByText(/2 artistes, 3 albums, 4 titres/);
  expect(library.closest("details")).not.toHaveAttribute("open");
});

it("regroupe cartes et affiches dans Visuels sans charger les cartes avant l’ouverture", async () => {
  apiFetch.mockReset();
  apiFetch.mockResolvedValue({
    features: [
      {
        id: "posters",
        title: txt("Affiches dans les applications"),
        description: txt(""),
        fields: [],
      },
    ],
  });
  const page = (path: string) => (
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/remix/:tab" element={<PsePage />} />
      </Routes>
    </MemoryRouter>
  );
  const cards = render(page("/remix/visuels"));
  expect(await screen.findByText("Cartes inspirées de Nuvio")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Cartes" }).getAttribute("aria-pressed")).toBe("true");
  expect(screen.queryByText("Affiches dans les applications")).toBeNull();
  expect(apiFetch.mock.calls.some(([path]) => String(path).startsWith("/pse/discovery"))).toBe(
    false,
  );
  cards.unmount();
  const posters = render(page("/remix/visuels?view=affiches"));
  expect(await screen.findByText("Affiches dans les applications")).toBeTruthy();
  expect(screen.getByRole("link", { name: "Configurer les fournisseurs" })).toHaveAttribute(
    "href",
    "/services",
  );
  posters.unmount();
  render(page("/remix/contenus"));
  await screen.findByRole("heading", { name: "Contenus", level: 1 });
  expect(screen.queryByText("Cartes inspirées de Nuvio")).toBeNull();
  expect(screen.queryByText("Affiches dans les applications")).toBeNull();
});

it("ouvre l’explorateur musical et conserve les accès existants dans leur onglet", async () => {
  apiFetch.mockResolvedValue({
    features: [{ id: "music", title: txt("Musique"), description: txt(""), fields: [] }],
  });
  render(
    <MemoryRouter initialEntries={["/remix/contenus?content=musique&music=explorer"]}>
      <Routes>
        <Route path="/remix/:tab" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(await screen.findByText("Catalogue musical exploré")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Playlists et accès" }));
  expect(screen.queryByText("Catalogue musical exploré")).toBeNull();
  expect(
    screen.getByRole("button", { name: "Playlists et accès" }).getAttribute("aria-pressed"),
  ).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: "Explorer la musique" }));
  expect(await screen.findByText("Catalogue musical exploré")).toBeTruthy();
});
