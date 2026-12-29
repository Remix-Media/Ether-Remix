import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { MyRequests, RequestAdmin } from "./Requests";
const apiFetch = vi.hoisted(() => vi.fn());
vi.mock("../lib/api", () => ({ apiFetch }));
vi.mock("../i18n", () => ({ getLocale: () => "fr" }));
const movie = {
  ID: 1,
  Type: "movie",
  Title: "Les îles de verre",
  TMDB: 123,
  State: "VF",
  Date: "2026-01-01",
  Last: 0,
  Next: 0,
  Ready: 1,
  Total: 1,
  Remote: 5,
};
it("masque les actions sans autorisation et filtre mes demandes", async () => {
  const call = vi.fn().mockResolvedValue({ cards: [movie], create: false, permissions: 0 });
  render(<MyRequests call={call} />);
  fireEvent.click(await screen.findByText(/Mes demandes/));
  expect(screen.queryByText("Demander")).toBeNull();
  expect(screen.getByText(movie.Title)).toBeTruthy();
  fireEvent.change(screen.getByPlaceholderText("Titre ou TMDB"), { target: { value: "456" } });
  expect(screen.queryByText(movie.Title)).toBeNull();
});
it("transmet le TMDB choisi et cache la 4K sans permission", async () => {
  const call = vi
    .fn()
    .mockResolvedValue({ cards: [], target: "account", create: true, permissions: 32 });
  render(<MyRequests call={call} />);
  fireEvent.click(await screen.findByText(/Mes demandes/));
  expect(screen.queryByText("4K")).toBeNull();
  fireEvent.change(screen.getByPlaceholderText("ID TMDB"), { target: { value: "123" } });
  fireEvent.click(screen.getByText("Demander"));
  await waitFor(() =>
    expect(call).toHaveBeenCalledWith({
      target: "account",
      mediaType: "movie",
      mediaId: 123,
      is4k: false,
      seasons: undefined,
    }),
  );
});
it("propose l'import après simulation et affiche le verrou de coexistence", async () => {
  apiFetch.mockResolvedValue({ jobs: [], blocked: true, running: false, last: 0 });
  apiFetch
    .mockResolvedValueOnce({ jobs: [], blocked: true })
    .mockResolvedValueOnce({ snapshot: "checked", report: { 1: "VF" } });
  render(<RequestAdmin />);
  await screen.findByText(/Publication bloquée/);
  expect(screen.queryByText("Importer les confirmations compatibles")).toBeNull();
  fireEvent.click(screen.getByText("Simuler la reprise"));
  await screen.findByText("Importer les confirmations compatibles");
  expect(apiFetch).toHaveBeenCalledWith("/pse/requests", {
    method: "POST",
    body: JSON.stringify({ action: "preview" }),
  });
  expect(screen.getByText("#1 · VF")).toBeTruthy();
  fireEvent.click(screen.getByText("Importer les confirmations compatibles"));
  await waitFor(() =>
    expect(apiFetch).toHaveBeenCalledWith("/pse/requests", {
      method: "POST",
      body: JSON.stringify({ action: "import", target: "checked" }),
    }),
  );
});

it("explique la connexion sans Plex et distingue le rattrapage des demandes", async () => {
  apiFetch.mockResolvedValue({
    jobs: [],
    feed: { mode: "jellyfin", state: "ready", titles: 38, sections: 2, pending: 14 },
  });
  const original = Object.getOwnPropertyDescriptor(HTMLDialogElement.prototype, "showModal");
  Object.defineProperty(HTMLDialogElement.prototype, "showModal", {
    configurable: true,
    value: function (this: HTMLDialogElement) {
      this.setAttribute("open", "");
    },
  });
  try {
    render(<RequestAdmin />);
    expect(await screen.findByText(/Prêt pour le scan Jellyfin/)).toHaveTextContent("14");
    fireEvent.click(screen.getByText("Guide de connexion"));
    expect(screen.getByRole("dialog")).toHaveTextContent("remix-index");
    expect(screen.getByRole("dialog")).toHaveTextContent("/api/integrations/seerr/jellyfin");
    fireEvent.click(screen.getByRole("button", { name: "Plex" }));
    expect(screen.getByRole("dialog")).toHaveTextContent("SHA-256");
    expect(screen.getByRole("dialog")).not.toHaveTextContent("remix-index");
  } finally {
    if (original) Object.defineProperty(HTMLDialogElement.prototype, "showModal", original);
    else Reflect.deleteProperty(HTMLDialogElement.prototype, "showModal");
  }
});

it("retire l'erreur de lecture après une actualisation réussie sans effacer le résultat", async () => {
  apiFetch
    .mockRejectedValueOnce(new Error())
    .mockResolvedValueOnce({ Server: "Seerr", Version: "1", Users: [2] })
    .mockResolvedValue({ jobs: [] });
  render(<RequestAdmin />);
  await screen.findByText("Lecture impossible");
  fireEvent.click(screen.getByText("Tester"));
  await screen.findByText(/Seerr · 1/);
  await waitFor(() => expect(screen.queryByText("Lecture impossible")).toBeNull());
});
it("actualise le portail après une indisponibilité", async () => {
  const call = vi.fn().mockResolvedValue({ cards: [], create: false });
  render(<MyRequests call={call} />);
  fireEvent.click(await screen.findByText(/Mes demandes/));
  call.mockRejectedValueOnce(new Error());
  fireEvent.click(screen.getByText("Actualiser"));
  await screen.findByText("Indisponible");
  fireEvent.click(screen.getByText("Actualiser"));
  await waitFor(() => expect(screen.queryByText("Indisponible")).toBeNull());
});

it("permet de réessayer après une panne initiale du portail", async () => {
  const call = vi
    .fn()
    .mockRejectedValueOnce(new Error())
    .mockResolvedValue({ cards: [movie] });
  render(<MyRequests call={call} />);
  fireEvent.click(await screen.findByText("Réessayer"));
  expect(await screen.findByText(movie.Title)).toBeTruthy();
  expect(screen.queryByText("Réessayer")).toBeNull();
});
it("masque les demandes quand le compte ne dispose pas du portail", async () => {
  const call = vi.fn().mockRejectedValue({ code: "requests_hidden" });
  const { container } = render(<MyRequests call={call} />);
  await waitFor(() => expect(call).toHaveBeenCalled());
  expect(container).toBeEmptyDOMElement();
});
it("invite à vérifier Seerr si la relecture échoue après création", async () => {
  const call = vi
    .fn()
    .mockResolvedValueOnce({ cards: [], create: true, target: "account", permissions: 32 })
    .mockResolvedValueOnce({ unconfirmed: true });
  render(<MyRequests call={call} />);
  fireEvent.click(await screen.findByText(/Mes demandes/));
  fireEvent.change(screen.getByPlaceholderText("ID TMDB"), { target: { value: "123" } });
  fireEvent.click(screen.getByText("Demander"));
  await screen.findByText(/avant de réessayer/);
  expect(call).toHaveBeenCalledTimes(2);
});

it("retire le bouton dès la confirmation de Seerr", async () => {
  const call = vi
    .fn()
    .mockResolvedValueOnce({ cards: [{ ...movie, Remote: 1, Target: "request" }], cancel: true })
    .mockResolvedValueOnce(true);
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
  try {
    render(<MyRequests call={call} />);
    fireEvent.click(await screen.findByText(/Mes demandes/));
    fireEvent.click(screen.getByText("Annuler ma demande"));
    await screen.findByText(/Annulation confirmée/);
    expect(screen.queryByText("Annuler ma demande")).toBeNull();
    expect(call).toHaveBeenCalledTimes(2);
  } finally {
    confirm.mockRestore();
  }
});

it("signale une annulation incertaine sans la répéter", async () => {
  const call = vi
    .fn()
    .mockResolvedValueOnce({ cards: [{ ...movie, Remote: 1, Target: "request" }], cancel: true })
    .mockResolvedValueOnce({ unconfirmed: true });
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
  try {
    render(<MyRequests call={call} />);
    fireEvent.click(await screen.findByText(/Mes demandes/));
    fireEvent.click(screen.getByText("Annuler ma demande"));
    await screen.findByText(/Annulation non confirmée/);
    expect(call).toHaveBeenCalledTimes(2);
  } finally {
    confirm.mockRestore();
  }
});

it.each([
  [new TypeError("fetch failed"), "Annulation non confirmée"],
  [{ status: 503 }, "Annulation non confirmée"],
  [{ status: 409 }, "Annulation refusée"],
])("distingue une réponse perdue d'un refus (%j)", async (error, message) => {
  const call = vi
    .fn()
    .mockResolvedValueOnce({ cards: [{ ...movie, Remote: 1, Target: "request" }], cancel: true })
    .mockRejectedValueOnce(error);
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
  try {
    render(<MyRequests call={call} />);
    fireEvent.click(await screen.findByText(/Mes demandes/));
    fireEvent.click(screen.getByText("Annuler ma demande"));
    await screen.findByText(message, { exact: false });
    expect(call).toHaveBeenCalledTimes(2);
  } finally {
    confirm.mockRestore();
  }
});

it("affiche les épisodes sélectionnés dans SeerrNG", async () => {
  const call = vi.fn().mockResolvedValue({
    cards: [{ ...movie, Type: "tv", Seasons: [1, 2], Episodes: { 1: [2, 4], 2: null } }],
  });
  render(<MyRequests call={call} />);
  fireEvent.click(await screen.findByText(/Mes demandes/));
  expect(screen.getByText(/S1 E2, 4 · S2/)).toBeTruthy();
});
it("masque les actions administratives sur les demandes retirées", async () => {
  apiFetch.mockResolvedValue({
    jobs: [
      {
        Title: "Ancien film",
        State: "removed",
        Editable: false,
        Request: { ID: 1, Type: "movie", RequestedBy: { ID: 2 }, Media: { TMDBID: 123 } },
      },
    ],
  });
  render(<RequestAdmin />);
  await screen.findByText(/Ancien film/);
  expect(screen.queryByText("Valider en VF")).toBeNull();
  expect(screen.queryByText("Relancer")).toBeNull();
});

it("attend le choix du profil avant de créer une playlist SeerrNG", async () => {
  const entry = {
    ID: 20,
    Title: "Venelle",
    Creator: "Améthyste",
    Source: "mbid/",
    State: "review",
    Kind: "music",
  };
  apiFetch
    .mockReset()
    .mockResolvedValueOnce({ jobs: [], audio: true })
    .mockResolvedValueOnce([entry])
    .mockResolvedValueOnce({
      choices: [{ Label: "Venelle 2026", Token: "selection" }],
      viewers: [{ ID: 5, Name: "Profil test" }],
    })
    .mockResolvedValueOnce(true)
    .mockResolvedValueOnce([{ ...entry, State: "playlist" }]);
  render(<RequestAdmin />);
  fireEvent.click(await screen.findByText("Rechercher les éditions"));
  const button = await screen.findByRole("button", { name: "Créer la playlist" });
  expect(button).toBeDisabled();
  fireEvent.click(screen.getByLabelText("Destinataire"));
  fireEvent.click(screen.getByRole("option", { name: "Profil test" }));
  expect(button).toBeEnabled();
  fireEvent.click(button);
  expect(await screen.findByText("Playlist personnelle créée")).toBeTruthy();
  expect(apiFetch).toHaveBeenCalledWith("/pse/requests/audio", {
    method: "POST",
    body: JSON.stringify({ action: "confirm", id: 20, token: "selection", viewer: 5 }),
  });
});
it("précise le rôle de Piper avant de confirmer l’EPUB", async () => {
  apiFetch
    .mockReset()
    .mockResolvedValueOnce({ jobs: [], audio: true })
    .mockResolvedValueOnce([
      { ID: 21, Title: "Essai", Creator: "Lou", Source: "//", State: "review", Kind: "ebook" },
    ])
    .mockResolvedValueOnce({ choices: [{ Label: "Piper · voix", Token: "revision" }] });
  render(<RequestAdmin />);
  fireEvent.click(await screen.findByText("Chercher un EPUB et vérifier la voix"));
  expect(await screen.findByText(/Piper lit le texte localement/)).toBeTruthy();
  expect(screen.getByText("Demander et convertir")).toBeTruthy();
  expect(apiFetch).toHaveBeenCalledTimes(3);
});

it("ajoute le demandeur de l’album uniquement sur choix explicite", async () => {
  const entry = {
    ID: 26,
    Source: "mbid/",
    Title: "Venelle",
    State: "review",
    Kind: "music",
    Creator: "Test",
  };
  apiFetch
    .mockReset()
    .mockResolvedValueOnce({ jobs: [], audio: true })
    .mockResolvedValueOnce([entry])
    .mockResolvedValueOnce({
      choices: [{ Label: "Venelle", Token: "selection" }],
      viewers: [{ ID: 5, Name: "Salon" }],
      requester: "Mika #7",
    })
    .mockResolvedValueOnce(true)
    .mockResolvedValueOnce([{ ...entry, State: "playlist" }]);
  render(<RequestAdmin />);
  fireEvent.click(await screen.findByText("Rechercher les éditions"));
  const label = await screen.findByRole("checkbox", { name: /Mika #7/ });
  expect(label).not.toBeChecked();
  fireEvent.click(label);
  fireEvent.click(screen.getByLabelText("Destinataire"));
  fireEvent.click(screen.getByRole("option", { name: "Salon" }));
  fireEvent.click(screen.getByRole("button", { name: "Créer la playlist" }));
  await screen.findByText("Playlist personnelle créée");
  expect(apiFetch).toHaveBeenCalledWith("/pse/requests/audio", {
    method: "POST",
    body: JSON.stringify({
      action: "confirm",
      id: 26,
      token: "selection",
      viewer: 5,
      labelRequester: true,
    }),
  });
});
