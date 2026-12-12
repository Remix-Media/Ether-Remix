import { cleanup, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { AnimeMetadata } from "./AnimeMetadata";
const apiFetch = vi.fn();
vi.mock("../lib/api", () => ({ apiFetch: (...args: unknown[]) => apiFetch(...args) }));
afterEach(() => {
  cleanup();
  apiFetch.mockReset();
});
const cache = { enabled: false, entries: 8, loadedAt: "", loading: false, ttlHours: 24 };
it("opens cache-only and keeps expert diagnostics out of simple mode", async () => {
  apiFetch.mockResolvedValue(cache);
  render(<AnimeMetadata expert={false} />);
  await waitFor(() => expect(apiFetch).toHaveBeenCalledTimes(1));
  expect(apiFetch).toHaveBeenCalledWith("/pse/anime-metadata/status");
  expect(screen.queryByRole("spinbutton")).toBeNull();
});
it("checks only the explicitly requested episode and shows no match honestly", async () => {
  apiFetch.mockImplementation(async (path: string) =>
    path.endsWith("status")
      ? cache
      : { cache, results: [{ database: "anidb", id: 0, episode: 0, matched: false }] },
  );
  render(<AnimeMetadata expert />);
  fireEvent.change(screen.getByRole("spinbutton", { name: /TMDB/ }), {
    target: { value: "37854" },
  });
  fireEvent.click(screen.getByRole("button", { name: /Check this episode|Vérifier cet épisode/ }));
  expect(
    await screen.findByText(/No usable mapping|Aucune correspondance exploitable/),
  ).toBeTruthy();
  expect(apiFetch).toHaveBeenCalledWith("/pse/anime-metadata/lookup", {
    method: "POST",
    body: JSON.stringify({ tmdb: 37854, season: 1, episode: 1 }),
  });
});
