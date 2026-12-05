import { cleanup, render, screen, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { BookAcquisition } from "./BookAcquisition";
const apiFetch = vi.fn();
vi.mock("../lib/api", () => ({ apiFetch: (...args: unknown[]) => apiFetch(...args) }));
afterEach(() => {
  cleanup();
  apiFetch.mockReset();
});
it("searches without submitting and sends only the selected server ticket", async () => {
  apiFetch.mockImplementation(async (path: string, options?: { method?: string }) => {
    if (path.endsWith("settings"))
      return { provider: "readmeabook", url: "https://books.example.com", hasToken: true };
    if (path.includes("search?"))
      return [
        {
          ticket: "opaque-choice",
          id: "FR1",
          title: "Dune",
          author: "Frank Herbert",
          language: "fr",
        },
      ];
    if (options?.method === "POST") return { id: "r1", status: "requested" };
    return [];
  });
  render(<BookAcquisition />);
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: /Search in French|Rechercher en français/ }),
    ).not.toBeDisabled(),
  );
  fireEvent.change(screen.getByRole("textbox", { name: /Title or author|Titre ou auteur/ }), {
    target: { value: "Dune" },
  });
  fireEvent.click(screen.getByRole("button", { name: /Search in French|Rechercher en français/ }));
  expect(await screen.findByText("Dune")).toBeTruthy();
  expect(apiFetch.mock.calls.filter(([, o]) => o?.method === "POST")).toHaveLength(0);
  fireEvent.click(
    screen.getByRole("button", { name: /Request this audiobook|Demander ce livre audio/ }),
  );
  await waitFor(() =>
    expect(apiFetch).toHaveBeenCalledWith("/pse/books/requests", {
      method: "POST",
      body: JSON.stringify({ ticket: "opaque-choice" }),
    }),
  );
});
