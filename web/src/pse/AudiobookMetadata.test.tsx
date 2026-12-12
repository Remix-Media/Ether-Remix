import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import { AudiobookMetadata } from "./AudiobookMetadata";
const api = vi.hoisted(() => vi.fn());
vi.mock("../lib/api", () => ({ apiFetch: api }));
vi.mock("../i18n", () => ({ getLocale: () => "fr" }));
const book = {
  asin: "B00YN5VOVM",
  title: "Le Petit Prince",
  authors: [{ name: "Saint-Exupéry" }],
  narrators: [{ name: "Bernard Giraudeau" }],
  runtimeLengthMin: 108,
  language: "french",
  region: "fr",
  publisherName: "Gallimard",
  releaseDate: "2015-06-01",
  summary: "Résumé",
};
beforeEach(() => {
  api.mockReset();
  api.mockImplementation((path: string) =>
    Promise.resolve(
      path.endsWith("/local")
        ? [{ root: "r", id: "book-1", title: "Local", author: "", narrator: "", duration: 3 }]
        : path.endsWith("/status")
          ? { cache: { cached: 0, matches: 0, backoff: 0 } }
          : { books: [book] },
    ),
  );
});
it("opens without remote lookup and keeps disabled provider inactive", async () => {
  render(
    <MemoryRouter>
      <AudiobookMetadata enabled={false} expert={false} />
    </MemoryRouter>,
  );
  await screen.findByText("Local");
  expect(api.mock.calls.every((c) => c[0].endsWith("/local") || c[0].endsWith("/status"))).toBe(
    true,
  );
  expect(screen.getByRole("button", { name: "Rechercher des éditions" })).toBeDisabled();
});
it("requires edition confirmation before a manual match and never calls acquisition", async () => {
  render(
    <MemoryRouter>
      <AudiobookMetadata enabled expert />{" "}
    </MemoryRouter>,
  );
  await screen.findByText("Local");
  fireEvent.change(screen.getByLabelText("Livre audio local"), { target: { value: "r/book-1" } });
  fireEvent.change(screen.getByLabelText("Titre ou auteur"), {
    target: { value: "Le Petit Prince" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Rechercher des éditions" }));
  await screen.findByText("Le Petit Prince");
  const apply = screen.getByRole("button", { name: "Appliquer cette édition au livre local" });
  expect(apply).toBeDisabled();
  fireEvent.click(screen.getByRole("checkbox"));
  expect(apply).toBeEnabled();
  fireEvent.click(apply);
  await waitFor(() =>
    expect(api).toHaveBeenCalledWith(
      "/pse/audiobook-metadata/apply",
      expect.objectContaining({
        body: JSON.stringify({ root: "r", id: "book-1", asin: book.asin, manual: true }),
      }),
    ),
  );
  expect(api.mock.calls.every((c) => !c[0].includes("requests"))).toBe(true);
});
