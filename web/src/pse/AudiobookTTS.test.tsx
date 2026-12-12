import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { vi, test, expect, beforeEach } from "vitest";
import { AudiobookTTS } from "./AudiobookTTS";
const apiFetch = vi.fn();
vi.mock("../lib/api", () => ({
  apiFetch: (...args: unknown[]) => apiFetch(...args),
  API_BASE: "/ether/api",
  getToken: () => "test",
  SESSION_HEADER: "X-Ether-Admin-Token",
}));
vi.mock("../i18n", () => ({ getLocale: () => "fr" }));
beforeEach(() => {
  apiFetch.mockReset();
  apiFetch.mockResolvedValue({ enabled: false, url: "", hasToken: false });
});
test("closed optional panel does not fetch or poll the worker", () => {
  render(<AudiobookTTS />);
  expect(apiFetch).not.toHaveBeenCalled();
});
test("disabled worker only loads local settings after opening", async () => {
  render(<AudiobookTTS />);
  fireEvent.click(screen.getByText("Conversion EPUB en audio"));
  await waitFor(() => expect(apiFetch).toHaveBeenCalledTimes(1));
  expect(apiFetch.mock.calls[0]?.[0]).toBe("/pse/audiobook-tts/settings");
  expect(screen.getByText("Tester et charger le worker enregistré")).toBeDisabled();
});
