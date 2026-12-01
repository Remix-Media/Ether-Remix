import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { MusicExplorer } from "./MusicExplorer";
const api = vi.fn();
vi.mock("../lib/api", () => ({ apiFetch: (...args: unknown[]) => api(...args) }));
vi.mock("../i18n", () => ({ getLocale: () => "fr" }));
beforeEach(() => {
  api.mockReset();
  api.mockImplementation(async (path: string) => {
    if (path.endsWith("/options"))
      return { genres: [{ id: 132, name: "Pop" }], countries: [{ code: "WW", name: "Top Monde" }] };
    if (path === "/pse/music/playlists/") return { viewers: [{ id: 7, name: "Moi" }] };
    if (path.includes("/detail"))
      return {
        name: "Artiste · Album",
        tracks: [{ id: 10, title: "Morceau", artist: { name: "Artiste" } }],
      };
    if (path.endsWith("/save")) return { id: 123 };
    if (path.includes("mode=releases"))
      return { items: [], more: false, next: 24, note: "release-playlists" };
    if (path.includes("offset=24"))
      return {
        items: [
          { id: 1, kind: "album", title: "Album" },
          { id: 2, kind: "album", title: "Suite" },
        ],
        more: false,
        next: 48,
      };
    return {
      items: [{ id: 1, kind: "album", title: "Album", artist: "Artiste" }],
      more: true,
      next: 24,
    };
  });
});
it("loads the next page, deduplicates albums and saves the preview for the selected viewer", async () => {
  render(<MusicExplorer />);
  fireEvent.click(await screen.findByText("Album"));
  await screen.findByText("Artiste · Morceau");
  fireEvent.click(screen.getByText("Créer une playlist de cette sélection"));
  await screen.findByText("Playlist enregistrée");
  expect(api).toHaveBeenCalledWith(
    expect.stringContaining("/save"),
    expect.objectContaining({ body: JSON.stringify({ viewer: 7, kind: "album", id: 1 }) }),
  );
  fireEvent.click(screen.getByText("Fermer"));
  fireEvent.click(screen.getByText("Charger la suite"));
  await screen.findByText("Suite");
  expect(screen.getAllByText("Album")).toHaveLength(1);
  expect(screen.queryByText("Charger la suite")).toBeNull();
});
it("explains the new-release playlist fallback without claiming a complete catalogue", async () => {
  render(<MusicExplorer />);
  await screen.findByText("Album");
  fireEvent.click(screen.getByText("Nouveautés"));
  await screen.findByText(/Deezer ne fournit pas d’albums/);
  expect(screen.queryByText("Album")).toBeNull();
});
it("shows source failures and allows retry", async () => {
  api.mockRejectedValueOnce(new Error("options unavailable"));
  render(<MusicExplorer />);
  await screen.findByText("Album");
  api.mockImplementation(async () => {
    throw new Error("quota atteint");
  });
  fireEvent.click(screen.getByText("Nouveautés"));
  await screen.findByText(/quota atteint/);
  expect(screen.getByText("Réessayer")).toBeInTheDocument();
  await waitFor(() => expect(screen.queryByText("Chargement…")).toBeNull());
});

it("conserve les résultats quand on reclique sur l’onglet actif", async () => {
  render(<MusicExplorer />);
  await screen.findByText("Album");
  fireEvent.click(screen.getByText("Genres et tendances"));
  expect(screen.getByText("Album")).toBeInTheDocument();
});
