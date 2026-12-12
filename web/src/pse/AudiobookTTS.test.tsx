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
  expect(screen.getByText("Tester et préparer la conversion")).toBeDisabled();
});

test("local install uses the managed endpoint without sending external credentials", async () => {
  apiFetch.mockImplementation((path: string) =>
    Promise.resolve(
      path.endsWith("/local")
        ? { supported: true, phase: "not_installed" }
        : { enabled: false, mode: "local", voice: "fr_FR-siwis-medium", url: "", hasToken: false },
    ),
  );
  render(<AudiobookTTS settingsOnly />);
  await waitFor(() => expect(screen.getByText("Installer et activer Piper")).toBeEnabled());
  fireEvent.click(screen.getByText("Installer et activer Piper"));
  await waitFor(() =>
    expect(apiFetch).toHaveBeenCalledWith("/pse/audiobook-tts/local", {
      method: "POST",
      body: JSON.stringify({ voice: "fr_FR-siwis-medium" }),
    }),
  );
  expect(screen.queryByText("Jeton du worker")).not.toBeInTheDocument();
});
test("external mode exposes worker settings and Compose documentation", async () => {
  render(<AudiobookTTS settingsOnly />);
  await waitFor(() => expect(screen.getByText("Jeton du worker")).toBeInTheDocument());
  expect(screen.getByText("Compose et documentation")).toHaveAttribute(
    "href",
    "https://github.com/Remix-Media/Ether-Remix/tree/main/workers/audiobook-tts",
  );
});
