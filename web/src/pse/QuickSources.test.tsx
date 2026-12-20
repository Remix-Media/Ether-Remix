import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { SourceOrder } from "./SourceOrder";
import { QuickSources } from "./QuickSources";
import { api } from "../lib/api";
import type { EtherConfig } from "../lib/types";

vi.mock("../i18n", () => ({ getLocale: () => "fr" }));

describe("Limiter le recours aux débrideurs, voire préférer le téléchargement & streaming BitTorrent/Usenet", () => {
  it("reste désactivée par défaut et sauvegarde sélection, ordre et instance sans effacer les priorités", async () => {
    const cfg = {
      indexers: [
        { id: "seed", name: "Mon Seedstrem", kind: "stremio", enabled: true, priority: 1 },
      ],
      resolver: { sourceOrder: { families: ["torrent", "usenet"], content: { movie: ["seed"] } } },
      usenet: { providers: [] },
      debrid: { providers: [] },
    } as unknown as EtherConfig;
    vi.spyOn(api, "getConfig").mockResolvedValue(cfg);
    const save = vi.spyOn(api, "putConfig").mockResolvedValue(cfg);
    render(
      <MemoryRouter>
        <SourceOrder />
      </MemoryRouter>,
    );
    await screen.findAllByText("Mon Seedstrem");
    await screen.findByRole("button", { name: "Revenir au choix automatique" });
    const mode = await screen.findByRole("switch", { name: "Configuration rapide" });
    expect(mode).not.toBeChecked();
    expect(screen.queryByLabelText("Usenet")).not.toBeInTheDocument();
    fireEvent.click(mode);
    fireEvent.click(screen.getByLabelText("Usenet"));
    fireEvent.click(screen.getByLabelText("BitTorrent — Seedstrem"));
    fireEvent.change(screen.getByLabelText("Instance Seedstrem"), { target: { value: "seed" } });
    fireEvent.click(screen.getByRole("button", { name: "Monter BitTorrent — Seedstrem" }));
    fireEvent.click(screen.getByRole("button", { name: "Monter BitTorrent — Seedstrem" }));
    expect(screen.getAllByText(/Non configurée — manque/)).toHaveLength(5);
    expect(screen.getAllByRole("link", { name: "Paramètres" })).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "Enregistrer" }));
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0]?.[0].resolver?.sourceOrder).toEqual({
      families: ["torrent", "usenet"],
      content: { movie: ["seed"] },
      quick: {
        enabled: true,
        order: ["seedstrem", "usenet"],
        explicit: true,
        rank: ["alko", "seedstrem", "usenet", "torrent", "debrid", "addons"],
        seedstremId: "seed",
      },
    });
    fireEvent.click(mode);
    fireEvent.click(screen.getByRole("button", { name: "Enregistrer" }));
    await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
    expect(save.mock.calls[1]?.[0].resolver?.sourceOrder?.quick).toEqual({
      enabled: false,
      order: ["seedstrem", "usenet"],
      explicit: true,
      rank: ["alko", "seedstrem", "usenet", "torrent", "debrid", "addons"],
      seedstremId: "seed",
    });
  });

  it("permet de réordonner librement toutes les sources, cochées ou non", async () => {
    const cfg = {
      indexers: [],
      resolver: { sourceOrder: { quick: { enabled: true, order: ["usenet", "alko"] } } },
      usenet: { providers: [] },
      debrid: { providers: [] },
    } as unknown as EtherConfig;
    vi.spyOn(api, "getConfig").mockResolvedValue(cfg);
    const save = vi.spyOn(api, "putConfig").mockResolvedValue(cfg);
    render(
      <MemoryRouter>
        <SourceOrder />
      </MemoryRouter>,
    );
    const torrent = "BitTorrent — client distant Ether-Remix";
    await screen.findByLabelText(torrent);
    // Une source non cochée peut monter tout en haut, puis être cochée à cette place.
    fireEvent.click(screen.getByRole("button", { name: `Monter ${torrent}` }));
    fireEvent.click(screen.getByRole("button", { name: `Monter ${torrent}` }));
    fireEvent.click(screen.getByLabelText(torrent));
    // Intervertir les deux premières sources cochées.
    fireEvent.click(screen.getByRole("button", { name: "Descendre Usenet" }));
    expect(screen.getByRole("button", { name: `Monter ${torrent}` })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Enregistrer" }));
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0]?.[0].resolver?.sourceOrder?.quick).toEqual({
      enabled: true,
      order: ["torrent", "alko", "usenet", "addons"],
      explicit: true,
      rank: ["torrent", "alko", "usenet", "seedstrem", "debrid", "addons"],
    });
  });
});

it("enregistre le profil de lecture sans ajouter de secours ou de mise en file implicite", async () => {
  const cfg = {
    indexers: [],
    resolver: { sourceOrder: { families: ["torrent", "usenet"] } },
  } as unknown as EtherConfig;
  vi.spyOn(api, "getConfig").mockResolvedValue(cfg);
  const save = vi.spyOn(api, "putConfig").mockResolvedValue(cfg);
  render(
    <MemoryRouter>
      <SourceOrder />
    </MemoryRouter>,
  );
  // Les profils sont visibles avant que l’effet de SourceOrder applique les réglages.
  await screen.findByRole("button", { name: "Revenir au choix automatique" });
  fireEvent.click(screen.getByRole("button", { name: "Alkodiques, Usenet, torrents, BitTorrent" }));
  const queue = screen.getByLabelText(/Autoriser la mise en file/);
  expect(queue).not.toBeChecked();
  fireEvent.click(queue);
  fireEvent.click(screen.getByRole("button", { name: "Stremio uniquement" }));
  expect(screen.queryByLabelText(/Autoriser la mise en file/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Alkodiques, Usenet, torrents, BitTorrent" }));
  fireEvent.click(screen.getByRole("button", { name: "Enregistrer" }));
  await waitFor(() => expect(save).toHaveBeenCalled());
  expect(save.mock.calls.at(-1)?.[0].resolver?.sourceOrder?.quick).toMatchObject({
    enabled: true,
    explicit: true,
    allowQueue: false,
    order: ["alko", "usenet", "debrid", "torrent", "seedstrem"],
  });
});

it("dit où chaque étape cherche, qui la lit et ce qui manque, avec le lien vers le bon onglet", () => {
  const cfg = {
    indexers: [{ id: "uwu", name: "uwu", kind: "stremio", enabled: true, priority: 1 }],
    debrid: { providers: [{ id: "d", name: "Mon AllDebrid", kind: "alldebrid", enabled: true }] },
    usenet: { providers: [] },
  } as unknown as EtherConfig;
  render(
    <MemoryRouter>
      <QuickSources
        value={{ enabled: true, explicit: true, order: ["alko", "debrid", "addons"] }}
        onChange={() => {}}
        config={cfg}
        values={{ PSE_SFR: "on", PSE_SFR_URL: "https://sfr.example", PSE_SFR_KEY: "x" }}
      />
    </MemoryRouter>,
  );
  // Noms par source : ni « StreamFusion Reborn — Alkodiques uniquement », ni « via débrideur » seul.
  expect(screen.getByLabelText("Alkodiques")).toBeTruthy();
  expect(screen.getByLabelText("Torrents (StreamFusion, indexeurs)")).toBeTruthy();
  expect(screen.getByText("Cherche dans StreamFusion Reborn, lit via Mon AllDebrid")).toBeTruthy();
  expect(screen.getByText("Flux de uwu")).toBeTruthy();
  // Alkodiques désactivés : l’étape dit ce qui manque et renvoie à son onglet.
  expect(screen.getByRole("link", { name: "les Alkodiques" })).toHaveAttribute(
    "href",
    "/remix/sources?source=alko",
  );
});
