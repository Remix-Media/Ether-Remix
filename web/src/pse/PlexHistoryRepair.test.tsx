import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { PlexHistoryRepair } from "./PlexHistoryRepair";
vi.mock("../lib/api", () => ({ apiFetch: vi.fn() }));
const props = { server: 1, account: 2, user: 8, name: "Sam", paused: true };
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});
it.each([
  ["preview", "apply"],
  ["backups", "restore"],
])("requires explicit selection and viewer confirmation for %s", async (action, write) => {
  vi.mocked(apiFetch)
    .mockResolvedValueOnce([
      { id: "a", title: "Silo", at: 123 },
      { id: "b", title: "Matrix", at: 456 },
    ])
    .mockResolvedValueOnce([]);
  render(<PlexHistoryRepair {...props} />);
  fireEvent.click(screen.getByText(/Réparer|Repair/));
  fireEvent.click(
    screen.getByText(action === "preview" ? /Prévisualiser|Preview/ : /Sauvegardes|Backups/),
  );
  const box = await screen.findByText("Silo");
  const submit = screen.getByRole("button", {
    name: /Sauvegarder et retirer|Back up and remove|Restaurer la sélection|Restore selected/,
  }) as HTMLButtonElement;
  expect(submit.disabled).toBe(true);
  fireEvent.click(box);
  const input = screen.getByRole("textbox");
  fireEvent.change(input, { target: { value: "7" } });
  expect(submit.disabled).toBe(true);
  fireEvent.change(input, { target: { value: "8" } });
  expect(submit.disabled).toBe(false);
  fireEvent.click(submit);
  await screen.findByText(/Lectures|Plays/);
  expect(apiFetch).toHaveBeenCalledTimes(2);
  expect(apiFetch).toHaveBeenLastCalledWith("/plex-servers/1/accounts/2/history-repair", {
    method: "POST",
    body: JSON.stringify({ action: write, userId: 8, selected: ["a"], confirm: "8" }),
  });
});
