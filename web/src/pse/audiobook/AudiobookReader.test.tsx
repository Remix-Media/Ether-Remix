import { act, fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { AudiobookReader } from "./AudiobookReader";

const fixture = vi.hoisted(() => ({
  chapters: "normal",
  reload: null as Promise<void> | null,
  signal: null as AbortSignal | null,
  prepares: 0,
}));
vi.mock("../../i18n", () => ({ getLocale: () => "fr" }));
vi.mock("../../lib/api", () => ({
  apiFetch: async (path: string, init?: RequestInit) => {
    if (path.includes("/book?")) {
      fixture.signal = init?.signal ?? null;
      await fixture.reload;
      return {
        title: "Test",
        parts: [
          { name: "Livre", duration: 7200 },
          { name: "Suite", duration: 30 },
        ],
        state: { revision: 1, part: 0, position: 0, speed: 1, bookmarks: [] },
      };
    }
    if (path.includes("/prepare?")) fixture.prepares++;
    if (path.includes("/prepare?") && path.includes("part=1")) throw new Error("offline");
    if (path.includes("/prepare?") && path.includes("chapters=1")) {
      const firstEnd =
        fixture.chapters === "absent" ? 0 : fixture.chapters === "normal" ? 3600 : 7200;
      const chapters =
        fixture.chapters === "même départ"
          ? [
              { title: "Départ", start: 0, end: 120 },
              { title: "Arrivée", start: 0, end: 60 },
            ]
          : [
              { title: "Départ", start: 0, end: firstEnd },
              {
                title: "Arrivée",
                start: 3600,
                end: fixture.chapters === "absent" ? undefined : 7200,
              },
            ];
      return {
        url: "/test/audio",
        chapters: fixture.chapters === "inversé" ? chapters.reverse() : chapters,
      };
    }
    if (path.includes("/state?")) return { revision: 2, updated: Date.now() };
    return [];
  },
  errorMessage: () => "Erreur",
}));

it.each(["normal", "absent", "chevauchement", "inversé", "même départ"])(
  "suit le chapitre en cours et permet de changer de chapitre (%s)",
  async (scenario) => {
    fixture.chapters = scenario;
    const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
    const play = vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
    const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
    try {
      fireEvent.click(screen.getByText("Ouvrir le lecteur"));
      fireEvent.click(await screen.findByText("Écouter / reprendre"));
      const select = await screen.findByRole("combobox", { name: /Chapitres du fichier/ });
      const audio = view.container.querySelector("audio")!;
      fireEvent.loadedMetadata(audio);
      if (scenario === "même départ") {
        audio.currentTime = 30;
        fireEvent.timeUpdate(audio);
        expect(select).toHaveDisplayValue(/Arrivée/);
        audio.currentTime = 90;
        fireEvent.timeUpdate(audio);
        expect(select).toHaveDisplayValue(/Départ/);
        return;
      }
      expect(select).toHaveValue("0");
      audio.currentTime = 3601;
      fireEvent.timeUpdate(audio);
      expect(select).toHaveValue("1");
      fireEvent.change(select, { target: { value: "0" } });
      expect(audio.currentTime).toBe(0);
      expect(select).toHaveValue("0");
      fireEvent.change(select, { target: { value: "1" } });
      expect(audio.currentTime).toBe(3600);
      expect(select).toHaveValue("1");
    } finally {
      view.unmount();
      pause.mockRestore();
      play.mockRestore();
    }
  },
);

it("garde les chapitres de la partie ouverte si la suivante est indisponible", async () => {
  fixture.chapters = "normal";
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const play = vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  try {
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    fireEvent.click(await screen.findByText("Écouter / reprendre"));
    const select = await screen.findByRole("combobox", { name: /Chapitres du fichier/ });
    const audio = view.container.querySelector("audio")!;
    fireEvent.loadedMetadata(audio);
    fireEvent.change(screen.getByRole("combobox", { name: /Partie/ }), {
      target: { value: "1" },
    });
    await screen.findByText("Erreur");
    fireEvent.change(select, { target: { value: "1" } });
    expect(audio.currentTime).toBe(3600);
    expect(select).toHaveValue("1");
  } finally {
    view.unmount();
    pause.mockRestore();
    play.mockRestore();
  }
});

it("bloque les changements de partie pendant la reprise du serveur", async () => {
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  let finish!: () => void;
  try {
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    const part = await screen.findByRole("combobox", { name: /Partie/ });
    fireEvent.change(part, { target: { value: "1" } });
    const reload = await screen.findByText("Recharger la reprise du serveur");
    fixture.reload = new Promise<void>((resolve) => {
      finish = resolve;
    });
    const before = fixture.prepares;
    fireEvent.click(reload);
    expect(part).toBeDisabled();
    expect(reload).toBeDisabled();
    // A media event can still arrive even when the controls are disabled.
    fireEvent.ended(view.container.querySelector("audio")!);
    finish();
    expect(await screen.findByText("Écouter / reprendre")).toBeEnabled();
    expect(part).toHaveValue("0");
    expect(fixture.prepares).toBe(before);
  } finally {
    finish?.();
    fixture.reload = null;
    view.unmount();
    pause.mockRestore();
  }
});

it("rend la main après un rechargement bloqué et ignore sa réponse tardive", async () => {
  fixture.chapters = "normal";
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const play = vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  let finish!: () => void;
  try {
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    fireEvent.click(await screen.findByText("Écouter / reprendre"));
    const chapters = await screen.findByRole("combobox", { name: /Chapitres du fichier/ });
    const audio = view.container.querySelector("audio")!;
    fireEvent.loadedMetadata(audio);
    const part = screen.getByRole("combobox", { name: /Partie/ });
    fireEvent.change(part, { target: { value: "1" } });
    const reload = await screen.findByText("Recharger la reprise du serveur");
    const before = fixture.prepares;
    vi.useFakeTimers();
    fixture.reload = new Promise<void>((resolve) => {
      finish = resolve;
    });
    fireEvent.click(reload);
    await act(() => vi.advanceTimersByTimeAsync(29_999));
    expect(part).toBeDisabled();
    expect(reload).toBeDisabled();
    fireEvent.ended(audio);
    expect(fixture.prepares).toBe(before);
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(reload).toBeEnabled();
    expect(fixture.signal?.aborted).toBe(true);
    expect(part).toBeEnabled();
    expect(chapters).toBeEnabled();
    fireEvent.change(chapters, { target: { value: "1" } });
    await act(async () => finish());
    expect(chapters).toHaveValue("1");
    expect(audio.currentTime).toBe(3600);
    fixture.reload = null;
    await act(async () => {
      fireEvent.click(reload);
    });
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByText("Écouter / reprendre")).toBeEnabled();
  } finally {
    finish?.();
    fixture.reload = null;
    vi.useRealTimers();
    view.unmount();
    pause.mockRestore();
    play.mockRestore();
  }
});

it("permet de relancer une ouverture expirée et annule la relance à la fermeture", async () => {
  vi.useFakeTimers();
  fixture.reload = new Promise<void>(() => {});
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  try {
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    await act(() => vi.advanceTimersByTimeAsync(30_000));
    expect(screen.getByRole("alert")).toHaveTextContent("Le serveur ne répond pas. Réessayez.");
    const reload = screen.getByText("Recharger la reprise du serveur");
    expect(reload).toBeEnabled();
    await act(async () => {
      fireEvent.click(reload);
    });
    expect(reload).toBeDisabled();
    expect(fixture.signal?.aborted).toBe(false);
  } finally {
    fixture.reload = null;
    view.unmount();
    vi.useRealTimers();
  }
  expect(fixture.signal?.aborted).toBe(true);
});
