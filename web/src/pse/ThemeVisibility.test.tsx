import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { expect, it, vi } from "vitest";
import {
  ThemeVisibility,
  validThemeVisibility,
  type ThemeVisibilityPolicy,
} from "./ThemeVisibility";
const apiFetch = vi.fn();
vi.mock("../lib/api", async (original) => ({
  ...(await original<typeof import("../lib/api")>()),
  apiFetch: (...args: unknown[]) => apiFetch(...args),
}));
function Editor() {
  const [policy, setPolicy] = useState<ThemeVisibilityPolicy>({ default: "show", rules: [] });
  return <ThemeVisibility policy={policy} onChange={setPolicy} collections={["1"]} type="mixed" />;
}
it("previews the draft without saving and invalidates a stale preview", async () => {
  apiFetch.mockResolvedValue({ visible: 4, hidden: 2, total: 6 });
  render(<Editor />);
  fireEvent.click(screen.getByText(/Visible content|Contenus visibles/));
  fireEvent.click(screen.getByRole("button", { name: /^(Preview|Prévisualiser)$/ }));
  await screen.findByRole("status");
  expect(apiFetch).toHaveBeenCalledWith(
    "/pse/themes/visibility/preview",
    expect.objectContaining({ method: "POST" }),
  );
  expect(JSON.parse(apiFetch.mock.calls[0]![1].body)).toEqual({
    collections: ["1"],
    type: "mixed",
    visibility: { default: "show", rules: [] },
  });
  fireEvent.click(screen.getByLabelText(/Default visibility|Visibilité par défaut/));
  fireEvent.click(await screen.findByRole("option", { name: /^(Hide|Masquer)$/ }));
  expect(screen.queryByRole("status")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /^(Add rule|Ajouter une règle)$/ }));
  expect(screen.getByRole("button", { name: /^(Preview|Prévisualiser)$/ })).toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: /^(Show all|Tout afficher)$/ }));
  await waitFor(() =>
    expect(screen.getByRole("button", { name: /^(Preview|Prévisualiser)$/ })).not.toBeDisabled(),
  );
});

it("disables the Alkodiques filter until its source is configured", () => {
  render(<Editor />);
  expect(screen.getByRole("checkbox", { name: /Alkodiques/ })).toBeDisabled();
});
it("keeps visibility rules when selecting Alkodiques availability", () => {
  const onChange = vi.fn();
  const policy: ThemeVisibilityPolicy = { default: "hide", rules: [] };
  render(
    <ThemeVisibility
      policy={policy}
      onChange={onChange}
      collections={["1"]}
      type="mixed"
      alkoEnabled
    />,
  );
  fireEvent.click(screen.getByRole("checkbox", { name: /Alkodiques/ }));
  expect(onChange).toHaveBeenCalledWith({ ...policy, availability: "alko" });
});

it("filters a shared library by server and requester without saving the display name", async () => {
  apiFetch
    .mockReset()
    .mockResolvedValueOnce([{ id: 7, server: "a".repeat(64), name: "Mika" }])
    .mockResolvedValueOnce({ visible: 1, hidden: 2, total: 3 });
  render(<Editor />);
  fireEvent.click(screen.getByText(/Visible content|Contenus visibles/));
  fireEvent.click(screen.getByRole("button", { name: /Load requesters|Charger les demandeurs/ }));
  await waitFor(() => expect(apiFetch).toHaveBeenCalledWith("/pse/requests?requesters"));
  fireEvent.click(screen.getByLabelText(/SeerrNG/));
  fireEvent.click(await screen.findByRole("option", { name: /Mika/ }));
  fireEvent.click(screen.getByRole("button", { name: /^(Preview|Prévisualiser)$/ }));
  await screen.findByRole("status");
  expect(JSON.parse(apiFetch.mock.calls[1]![1].body).visibility.requester).toEqual({
    id: 7,
    server: "a".repeat(64),
  });
  fireEvent.click(screen.getByLabelText(/SeerrNG/));
  fireEvent.click(screen.getByRole("option", { name: /All titles|Tous les titres/ }));
  expect(screen.queryByRole("status")).toBeNull();
});

it("accepts exactly one valid SeerrNG account in watchlist mode only", () => {
  const account = { id: 8, server: "b".repeat(64) };
  const policy = { rules: [], default: "show", watchlist: account };
  expect(validThemeVisibility(policy, "seerrWatchlist")).toBe(true);
  expect(validThemeVisibility(policy, "collections")).toBe(false);
  expect(validThemeVisibility(policy, "alko")).toBe(false);
  expect(validThemeVisibility(undefined, "seerrWatchlist")).toBe(false);
  expect(validThemeVisibility({ ...policy, requester: account }, "seerrWatchlist")).toBe(false);
  for (const watchlist of [
    { ...account, id: 0 },
    { ...account, server: "invalid" },
  ]) {
    expect(validThemeVisibility({ ...policy, watchlist }, "seerrWatchlist")).toBe(false);
  }
});

it("discards old watchlist counts after a failed preview and clears errors on account change", async () => {
  apiFetch
    .mockReset()
    .mockResolvedValueOnce({ total: 3, visible: 2, hidden: 1 })
    .mockRejectedValueOnce(new Error("import unavailable"));
  const view = (id: number) => (
    <ThemeVisibility
      policy={{ default: "show", rules: [], watchlist: { id, server: "a".repeat(64) } }}
      contentMode="seerrWatchlist"
      type="movie"
      collections={[]}
      onChange={vi.fn()}
    />
  );
  const { rerender } = render(view(7));
  fireEvent.click(screen.getByText("Visible content"));
  const preview = screen.getByRole("button", { name: "Preview" });
  fireEvent.click(preview);
  expect(await screen.findByRole("status")).toHaveTextContent("3 watchlist titles");
  fireEvent.click(preview);
  expect(await screen.findByRole("alert")).toHaveTextContent("Preview unavailable");
  expect(screen.queryByRole("status")).toBeNull();
  rerender(view(8));
  expect(screen.queryByRole("alert")).toBeNull();
});
