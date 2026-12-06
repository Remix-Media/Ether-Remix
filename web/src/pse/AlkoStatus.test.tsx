import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { AlkoStatus, alkoErrorText } from "./AlkoStatus";
vi.mock("../lib/api", () => ({ apiFetch: vi.fn() }));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});
const state = {
  state: "idle",
  files: 382058,
  movies: 90000,
  episodes: 292058,
  published: 120,
  last: 1795000000,
  journal: "ok",
  langFR: true,
  every: 600,
};
it("tests a disabled source with the saved settings", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ ok: false, message: "Clé refusée", code: "key" });
  render(<AlkoStatus status={{ active: false, problem: "clé de lecture manquante" }} />);
  expect(screen.getByText(/clé de lecture manquante|read key missing/i)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /Test connection|Tester la connexion/ }));
  expect(await screen.findByText("Clé refusée")).toBeTruthy();
  expect(vi.mocked(apiFetch).mock.calls[0]?.[0]).toBe("/pse/alko/test");
});
it("shows the mirror, the journal and the language filter", () => {
  render(<AlkoStatus status={{ active: true, state }} />);
  expect(screen.getByText(/382058 (fichiers|files)/)).toBeTruthy();
  expect(screen.getByText(/120 (retenus|retained)/)).toBeTruthy();
  expect(screen.getByText(/Journal à jour|Journal up to date/)).toBeTruthy();
  expect(
    screen.getByText(/VF garantie par la source Alkodiques|French audio guaranteed by Alkodiques/),
  ).toBeTruthy();
});
it("shows the progress of a full read and disables the sync button", () => {
  render(
    <AlkoStatus
      status={{ active: true, state: { ...state, state: "syncing", phase: "full", read: 4000 } }}
    />,
  );
  expect(screen.getByText(/4000/)).toBeTruthy();
  const button = screen.getByRole("button", { name: /Synchronisation…|Syncing…/ });
  expect((button as HTMLButtonElement).disabled).toBe(true);
});
it("explains a generic error code without any address or key", () => {
  render(
    <AlkoStatus status={{ active: true, state: { ...state, state: "error", error: "key" } }} />,
  );
  expect(screen.getByRole("alert").textContent).toMatch(/api-keys#alko/);
  for (const code of ["key", "old", "views", "unreachable", "protocol", "internal"]) {
    expect(alkoErrorText(code)).not.toMatch(/https?:\/\/|alko-key/);
  }
});
it("starts a sync", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ ok: true, message: "Synchronisation lancée" });
  render(<AlkoStatus status={{ active: true, state }} />);
  fireEvent.click(screen.getByRole("button", { name: /Sync now|Synchroniser maintenant/ }));
  await vi.waitFor(() => expect(apiFetch).toHaveBeenCalled());
  expect(vi.mocked(apiFetch).mock.calls[0]?.[0]).toBe("/pse/alko/sync");
});
it("shows the import progress and says when the filter is not applied", () => {
  const progress = {
    running: true,
    pending: 41,
    imported: 7,
    notFound: 1,
    failed: 0,
    unmatched: 2,
  };
  render(
    <AlkoStatus
      status={{ active: true, state, only: { movie: true, show: false }, import: progress }}
    />,
  );
  expect(screen.getByRole("alert").textContent).toMatch(/séries|shows/);
  expect(screen.getByText(/41 (à importer|to import)/)).toBeTruthy();
});
it("refreshes the import counters, not only the sync state", async () => {
  const progress = {
    running: false,
    pending: 41,
    imported: 7,
    notFound: 0,
    failed: 0,
    unmatched: 0,
  };
  const status = { active: true, state, only: { movie: true }, import: progress };
  vi.mocked(apiFetch).mockResolvedValue({
    features: [{ id: "alko", status: { ...status, import: { ...progress, pending: 12 } } }],
  });
  render(<AlkoStatus status={status} />);
  fireEvent.click(screen.getByRole("button", { name: /^(Refresh|Actualiser)$/ }));
  expect(await screen.findByText(/12 (à importer|to import)/)).toBeTruthy();
});
it("distinguishes pending, retained and rejected files with safe reasons", () => {
  render(
    <AlkoStatus
      status={{
        active: true,
        state: {
          ...state,
          pending: 12,
          rejected: 3,
          reasons: { year_conflict: 2, quality_policy: 1 },
        },
      }}
    />,
  );
  expect(screen.getByText(/12 en attente de rapprochement|12 awaiting association/)).toBeTruthy();
  expect(screen.getByText(/Année contradictoire : 2|Conflicting year : 2/)).toBeTruthy();
  expect(screen.getByText(/Règles de qualité : 1|Quality rules : 1/)).toBeTruthy();
});
