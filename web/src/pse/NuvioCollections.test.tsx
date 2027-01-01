import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { NuvioCollections } from "./NuvioCollections";
vi.mock("../lib/api", () => ({ apiFetch: vi.fn(), errorMessage: (e: unknown) => String(e) }));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

const rows = [
  { type: "movie", id: "ether-movies", name: "Ether Movies", collection: "" },
  { type: "movie", id: "c1", name: "Comedy", collection: "Genres" },
  { type: "series", id: "c2", name: "Drama", collection: "Genres" },
];

it("lists every catalogue and sends only the places the owner chose, home rows included", async () => {
  vi.mocked(apiFetch).mockImplementation(async (_path: string, init?: RequestInit) =>
    init?.method === "POST" ? { collections: 1, folders: 2 } : { rows },
  );
  render(<NuvioCollections path="/x" profile={4} />);
  for (const r of rows) expect(await screen.findByText(r.name)).toBeTruthy();

  fireEvent.click(screen.getByLabelText(/Ether Movies/)); // déjà en rangée : choix explicite
  fireEvent.click(screen.getByLabelText(/Comedy/));
  const select = screen.getByLabelText("Destination");
  if (select instanceof HTMLSelectElement) {
    fireEvent.change(select, { target: { value: "home" } });
  } else {
    fireEvent.click(select);
    fireEvent.click(await screen.findByRole("option", { name: "Home rows" }));
  }
  fireEvent.click(await screen.findByRole("button", { name: "Move (2)" }));
  fireEvent.click(screen.getByRole("button", { name: "Save and send to Nuvio" }));

  await waitFor(() => {
    const post = vi.mocked(apiFetch).mock.calls.find((c) => c[1]?.method === "POST");
    const sent = JSON.parse(String(post?.[1]?.body)) as { profile: number; rows: typeof rows };
    expect(sent.profile).toBe(4);
    expect(sent.rows.map((r) => [r.id, r.collection])).toEqual([
      ["ether-movies", ""],
      ["c1", ""],
    ]);
  });
});
