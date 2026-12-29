import { act, fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { AudiobookReader } from "./AudiobookReader";

const fixture = vi.hoisted(() => ({
  chapters: "normal",
  reload: null as Promise<void> | null,
  signal: null as AbortSignal | null,
  prepares: 0,
  saveOffline: false,
  saving: null as Promise<void> | null,
  saveSignal: null as AbortSignal | null,
  sentRevision: 0,
  changed: false,
  position: 0,
  ApiError: class extends Error {
    status = 409;
  },
}));
vi.mock("../../i18n", () => ({ getLocale: () => "fr" }));
vi.mock("../../lib/api", () => ({
  ApiError: fixture.ApiError,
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
        state: { revision: 1, part: 0, position: fixture.position, speed: 1, bookmarks: [] },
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
    if (path.includes("/state?") && fixture.changed) throw new fixture.ApiError();
    if (path.includes("/state?") && fixture.saveOffline) throw new Error("offline");
    if (path.includes("/state?")) {
      fixture.sentRevision = JSON.parse(String(init?.body)).revision;
      fixture.saveSignal = init?.signal ?? null;
      await fixture.saving;
      return { revision: 2, updated: Date.now() };
    }
    return [];
  },
  errorMessage: () => "Erreur",
}));

it("garde le réessai de sauvegarde après une préparation réussie", async () => {
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  try {
    fixture.saveOffline = true;
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    fireEvent.click(await screen.findByText("Écouter / reprendre"));
    await screen.findByRole("combobox", { name: /Chapitres du fichier/ });
    expect(screen.getByRole("alert")).toHaveTextContent("Erreur");
    fixture.saveOffline = false;
    fireEvent.click(screen.getByText("Réessayer la sauvegarde"));
    await screen.findByText("Reprise enregistrée");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(view.container.querySelector("audio")).toHaveAttribute("src", "/test/audio");
  } finally {
    fixture.saveOffline = false;
    view.unmount();
    pause.mockRestore();
  }
});

it("recharge malgré une sauvegarde bloquée et ignore sa révision tardive", async () => {
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  let finish!: () => void;
  try {
    fixture.saveOffline = true;
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    fireEvent.click(await screen.findByText("Écouter / reprendre"));
    const retry = await screen.findByText("Réessayer la sauvegarde");
    const reload = screen.getByText("Recharger la reprise du serveur");
    fixture.saveOffline = false;
    fixture.saving = new Promise<void>((resolve) => {
      finish = resolve;
    });
    vi.useFakeTimers();
    fireEvent.click(retry);
    await act(() => vi.advanceTimersByTimeAsync(1));
    const signal = fixture.saveSignal;
    fireEvent.click(retry);
    fireEvent.click(reload);
    await act(() => vi.advanceTimersByTimeAsync(9_998));
    expect(reload).toBeDisabled();
    await act(() => vi.advanceTimersByTimeAsync(2));
    expect(signal?.aborted).toBe(true);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByText("Écouter / reprendre")).toBeEnabled();

    // The test transport can still deliver a response after cancellation.
    await act(async () => finish());
    expect(screen.queryByText("Reprise enregistrée")).toBeNull();
    fixture.saving = null;
    fixture.sentRevision = 0;
    await act(async () => {
      fireEvent.click(screen.getByText("Écouter / reprendre"));
    });
    expect(fixture.sentRevision).toBe(1);
  } finally {
    finish?.();
    fixture.saving = null;
    fixture.saveOffline = false;
    vi.useRealTimers();
    view.unmount();
    pause.mockRestore();
  }
});

it("conserve le contrôle de révision après expiration de la sauvegarde", async () => {
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  try {
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    const start = await screen.findByText("Écouter / reprendre");
    vi.useFakeTimers();
    fixture.saving = new Promise<void>(() => {});
    fireEvent.click(start);
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(screen.getByRole("alert")).toHaveTextContent("Sauvegarde non confirmée");
    fixture.saving = null;
    fixture.changed = true;
    await act(async () => {
      fireEvent.click(screen.getByText("Réessayer la sauvegarde"));
    });
    expect(screen.getByText(/La position a changé/)).toBeInTheDocument();
    expect(screen.queryByText("Réessayer la sauvegarde")).toBeNull();
  } finally {
    fixture.saving = null;
    fixture.changed = false;
    vi.useRealTimers();
    view.unmount();
    pause.mockRestore();
  }
});

it("demande de recharger une reprise modifiée sur un autre appareil", async () => {
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  try {
    fixture.changed = true;
    const before = fixture.prepares;
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    fireEvent.click(await screen.findByText("Écouter / reprendre"));
    await screen.findByText(/La position a changé/);
    expect(screen.queryByText("Réessayer la sauvegarde")).toBeNull();
    expect(fixture.prepares).toBe(before);
    fixture.changed = false;
    await act(async () => {
      fireEvent.click(screen.getByText("Recharger la reprise du serveur"));
    });
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByText(/La position a changé/)).toBeNull();
  } finally {
    fixture.changed = false;
    view.unmount();
    pause.mockRestore();
  }
});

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

it("conserve le décalage quand les métadonnées arrivent pendant un rechargement en échec", async () => {
  fixture.position = 157;
  const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
  const play = vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
  const view = render(<AudiobookReader itemRef="book" onOpenItem={() => {}} />);
  try {
    fireEvent.click(screen.getByText("Ouvrir le lecteur"));
    fixture.saveOffline = true;
    fireEvent.click(await screen.findByText("Écouter / reprendre"));
    await screen.findByRole("combobox", { name: /Chapitres du fichier/ });
    const audio = view.container.querySelector("audio")!;
    let fail!: (e: Error) => void;
    fixture.reload = new Promise<void>((_, reject) => {
      fail = reject;
    });
    const previous = fixture.signal;
    await act(async () => {
      fireEvent.click(screen.getByText("Recharger la reprise du serveur"));
    });
    expect(fixture.signal).not.toBe(previous);
    fireEvent.loadedMetadata(audio);
    expect(audio.currentTime).toBe(0);
    await act(async () => fail(new Error("offline")));
    expect(audio.currentTime).toBe(157);
    expect(play).not.toHaveBeenCalled();
  } finally {
    fixture.position = 0;
    fixture.reload = null;
    fixture.saveOffline = false;
    view.unmount();
    pause.mockRestore();
    play.mockRestore();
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
