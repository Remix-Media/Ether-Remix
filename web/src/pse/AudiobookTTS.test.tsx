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

test("EbookRequest attend la sélection avant de transmettre le livre à Piper", async () => {
  const id = "0123456789abcdef01234567";
  const voice = "fr_FR-siwis-medium";
  apiFetch.mockImplementation(async (path: string) => {
    if (path.endsWith("/settings")) return { enabled: true, mode: "local", voice };
    if (path.endsWith("/health"))
      return {
        voices: [{ engine: "piper", voice, language: "fr" }],
        storageBytes: 0,
        storageLimitBytes: 1,
      };
    if (path.endsWith("/ebookrequest/books"))
      return [{ id, revision: "rev", title: "Le Voyage", author: "Camille" }];
    if (path.endsWith("/ebookrequest/jobs")) return { id: "test" };
    if (path.endsWith("/jobs/test"))
      return { id: "test", title: "Le Voyage", status: "complete", segments: [] };
    return [];
  });
  render(<AudiobookTTS />);
  fireEvent.click(screen.getByText("Conversion EPUB en audio"));
  const connect = screen.getByText("Tester et préparer la conversion");
  await waitFor(() => expect(connect).toBeEnabled());
  fireEvent.click(connect);
  const list = await screen.findByText("Lister mes EPUB EbookRequest");
  await waitFor(() => expect(list).toBeEnabled());
  expect(apiFetch.mock.calls.some(([path]) => path.includes("ebookrequest"))).toBe(false);
  fireEvent.click(list);
  const select = await screen.findByLabelText("EPUB à convertir");
  const button = screen.getByText("Importer et convertir avec Piper");
  expect(button).toBeDisabled();
  fireEvent.change(select, { target: { value: id } });
  fireEvent.change(screen.getByLabelText("Filtrer par titre ou auteur"), {
    target: { value: "Camille" },
  });
  expect(button).toBeDisabled();
  fireEvent.change(select, { target: { value: id } });
  fireEvent.click(button);
  await waitFor(() =>
    expect(apiFetch).toHaveBeenCalledWith("/pse/audiobook-tts/ebookrequest/jobs", {
      method: "POST",
      body: JSON.stringify({ id, voice, revision: "rev" }),
    }),
  );
  await waitFor(() => expect(select).toHaveValue(""));
});

test("la configuration EbookRequest est séparée des identifiants du worker", async () => {
  render(<AudiobookTTS settingsOnly />);
  fireEvent.click(screen.getByText("Configurer EbookRequest"));
  const url = await screen.findByLabelText("URL de l’instance EbookRequest");
  fireEvent.change(url, { target: { value: "https://books.example.org" } });
  fireEvent.change(screen.getByLabelText("Jeton personnel EbookRequest"), {
    target: { value: "test-only" },
  });
  fireEvent.click(screen.getByText("Enregistrer EbookRequest"));
  await waitFor(() =>
    expect(apiFetch).toHaveBeenCalledWith("/pse/audiobook-tts/ebookrequest/settings", {
      method: "PUT",
      body: JSON.stringify({ url: "https://books.example.org", token: "test-only" }),
    }),
  );
  await waitFor(() =>
    expect(screen.getByLabelText("Jeton personnel EbookRequest")).toHaveValue(""),
  );
});
