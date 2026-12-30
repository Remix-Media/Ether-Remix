import { fireEvent, render, screen, cleanup, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { compareUpdateVersions, REMIX_UPDATES, RemixUpdates } from "./RemixUpdates";

// Always newer than published notes, independent of the next Docker build number.
const publishedBuild = Math.max(
  ...REMIX_UPDATES.map((entry) => Number(entry.version.match(/-remix\.(\d+)\./)?.[1] ?? 0)),
);
const version = `0.2.37-remix.${publishedBuild + 1}.1`;
const newerVersion = `0.2.37-remix.${publishedBuild + 2}.1`;
const readKey = "ether-remix.updates.read";
const legacyKey = "ether-remix.updates.seen";
beforeEach(() => {
  localStorage.clear();
  Object.defineProperty(HTMLDialogElement.prototype, "showModal", {
    configurable: true,
    value: function (this: HTMLDialogElement) {
      this.setAttribute("open", "");
    },
  });
  Object.defineProperty(HTMLDialogElement.prototype, "close", {
    configurable: true,
    value: function (this: HTMLDialogElement) {
      this.removeAttribute("open");
    },
  });
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  localStorage.clear();
});
const dismiss = () => fireEvent.click(screen.getByRole("button", { name: /Got it|J’ai compris/ }));
const openManually = () =>
  fireEvent.click(screen.getByRole("button", { name: /what's new|Nouveautés Ether-Remix/i }));

it("remembers read versions, shows no previously read notes on reopening, and keeps explicit history", async () => {
  const first = render(<RemixUpdates version={version} />);
  expect(await screen.findByRole("dialog")).toHaveAttribute("open");
  dismiss();
  const progress = JSON.parse(localStorage.getItem(readKey)!);
  expect(progress.version).toBe(version);
  expect(progress.ids).toEqual(REMIX_UPDATES.map((r) => r.id));
  expect(localStorage.getItem(legacyKey)).toBe(REMIX_UPDATES[0].id);
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
  openManually();
  expect(await screen.findByText(/already read all|déjà lu toutes/)).toBeTruthy();
  expect(screen.queryByRole("heading", { name: REMIX_UPDATES[1].title[1] })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /Full history|Historique complet/ }));
  expect(screen.getByRole("heading", { name: REMIX_UPDATES[1].title[1] })).toBeTruthy();
});

it("migrates the old delivery ID and only shows newer notes, including releases skipped between upgrades", async () => {
  localStorage.setItem(legacyKey, "2026-11-09-animes");
  render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(screen.getByRole("heading", { name: REMIX_UPDATES[0].title[1] })).toBeTruthy();
  expect(screen.getByRole("heading", { name: REMIX_UPDATES[1].title[1] })).toBeTruthy();
  expect(screen.getByRole("heading", { name: REMIX_UPDATES[2].title[1] })).toBeTruthy();
  expect(screen.getByRole("heading", { name: REMIX_UPDATES[3].title[1] })).toBeTruthy();
  expect(
    screen.queryByRole("heading", {
      name: REMIX_UPDATES.find((r) => r.id === "2026-11-09-animes")!.title[1],
    }),
  ).toBeNull();
  fireEvent(dialog, new Event("cancel", { bubbles: true, cancelable: true }));
  await waitFor(() => expect(dialog).not.toHaveAttribute("open"));
  expect(JSON.parse(localStorage.getItem(readKey)!).version).toBe(version);
});

it("does not show the IPTV delivery again when migrating the latest legacy marker", async () => {
  localStorage.setItem(legacyKey, "2026-11-09-iptv-editor");
  render(<RemixUpdates version={version} />);
  expect(await screen.findByRole("dialog")).toHaveAttribute("open");
  expect(screen.getAllByRole("heading", { level: 3 })).toHaveLength(
    REMIX_UPDATES.findIndex((entry) => entry.id === "2026-11-09-iptv-editor"),
  );
  expect(screen.getByText((text) => text.includes(`v${version}`))).toBeTruthy();
});

it("does not repeat the same notes when a Docker build is retried or rebuilt", async () => {
  const first = render(<RemixUpdates version={version} />);
  await screen.findByRole("dialog");
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version.replace(/\.1$/, ".2")} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("preserves a newer read version after rolling back and consulting history", async () => {
  localStorage.setItem(readKey, JSON.stringify({ version: newerVersion, ids: [] }));
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
  openManually();
  expect(await screen.findByText(/already read all|déjà lu toutes/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /Full history|Historique complet/ }));
  dismiss();
  expect(JSON.parse(localStorage.getItem(readKey)!).version).toBe(newerVersion);
});

it("excludes notes from a version newer than the running server", async () => {
  localStorage.setItem(legacyKey, "2026-11-09-animes");
  render(<RemixUpdates version="0.2.37-remix.4.1" />);
  await screen.findByRole("dialog");
  expect(screen.queryByRole("heading", { name: REMIX_UPDATES[1].title[1] })).toBeNull();
  expect(
    screen.getByRole("heading", {
      name: REMIX_UPDATES.find((r) => r.id === "2026-11-09-sources-sync")!.title[1],
    }),
  ).toBeTruthy();
});

it("keeps manual access available when browser storage is blocked", async () => {
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw new Error("blocked");
  });
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("blocked");
  });
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
  openManually();
  expect(await screen.findByRole("dialog")).toHaveAttribute("open");
  dismiss();
  openManually();
  expect(await screen.findByText(/already read all|déjà lu toutes/)).toBeTruthy();
});

it("compares versions numerically and reserves the running version for the newest delivery", () => {
  expect(compareUpdateVersions("v0.2.37-remix.10.1", "0.2.37-remix.9.2")).toBe(1);
  expect(compareUpdateVersions("0.2.38-remix.1.1", "0.2.37-remix.99.1")).toBe(1);
  expect(compareUpdateVersions("0.2.37-remix.5.2", "0.2.37-remix.5.1")).toBe(1);
  expect(compareUpdateVersions("dev", version)).toBeNull();
  expect(REMIX_UPDATES.filter((r) => r.version === "current")).toEqual([REMIX_UPDATES[0]]);
});

it("keeps the migrated read version in development previews with a non-release version", async () => {
  localStorage.setItem(legacyKey, "2026-11-09-iptv-editor");
  const first = render(<RemixUpdates version="0.9.0-mock" />);
  await screen.findByRole("dialog");
  dismiss();
  first.unmount();
  expect(JSON.parse(localStorage.getItem(readKey)!).version).toBe("0.2.37-remix.5.1");
  render(<RemixUpdates version="0.9.0-mock" />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("treats a legacy newest-note marker as acknowledging its entire previous history", () => {
  localStorage.setItem(legacyKey, REMIX_UPDATES[0].id);
  render(<RemixUpdates version="0.9.0-mock" />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("shows the SeerrNG audio guide after the original video notice was read", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.265.1", ids: ["2026-12-23-seerr-native"] }),
  );
  render(<RemixUpdates version={newerVersion} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent("DroppedNeedle");
  expect(dialog).toHaveTextContent("BookOrbit");
  expect(dialog).toHaveTextContent("Piper");
  expect(dialog).not.toHaveTextContent("Seerr and SeerrNG with or without Plex");
  fireEvent.click(screen.getByRole("button", { name: /Full history|Historique complet/ }));
  expect(dialog).toHaveTextContent("Seerr and SeerrNG with or without Plex");
});

it("annonce la bêta après la lecture de la note audio et conserve le repère", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.266.1", ids: ["2026-12-26-seerrng-audio"] }),
  );
  const first = render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent(/beta assistant|assistant en bêta/i);
  expect(dialog).toHaveTextContent(/feedback on GitHub|avis sur GitHub/i);
  expect(dialog).not.toHaveTextContent("DroppedNeedle");
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("shows the indexing and quota changes after the requester update", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.268.1", ids: ["2026-12-26-requester-libraries"] }),
  );
  render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent(/Prowlarr quotas|quotas Prowlarr/i);
  expect(dialog).toHaveTextContent("Alkodiques");
  expect(dialog).not.toHaveTextContent(/A library for each|Une bibliothèque par demandeur/);
});

it("précise quand réessayer un plugin après la lecture de la note sur les quotas", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.269.1", ids: ["2026-12-27-assistant-quotas"] }),
  );
  const first = render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent(/retry only if|relancez-la uniquement si/i);
  expect(dialog).toHaveTextContent(/wait for a Remix update|attendez une mise à jour de Remix/i);
  expect(dialog).not.toHaveTextContent(/Prowlarr quotas|quotas Prowlarr/i);
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("présente Ether 0.4.2 sans répéter la note sur les collections déjà lue", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.275.1", ids: ["2026-12-29-listes-collections-rapides"] }),
  );
  const first = render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent("Ether 0.4.2");
  expect(dialog).toHaveTextContent("Silo");
  expect(dialog).not.toHaveTextContent(/listes de collections|collection lists/i);
  fireEvent.click(screen.getByRole("button", { name: /Full history|Historique complet/ }));
  expect(dialog).toHaveTextContent(/listes de collections|collection lists/i);
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("annonce la protection PostgreSQL sans répéter la note sur les images et Silo", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.285.1", ids: ["2026-12-30-images-silo-vostfr"] }),
  );
  const first = render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent("PostgreSQL");
  expect(dialog).toHaveTextContent(/maintenance/i);
  expect(dialog).not.toHaveTextContent("VOSTFR");
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("réunit les quatre changements sans répéter la note sur les listes SeerrNG", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.284.1", ids: ["2026-12-30-seerrng-watchlists"] }),
  );
  render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent(/logos/i);
  expect(dialog).toHaveTextContent(/filmograph/i);
  expect(dialog).toHaveTextContent(/photo/i);
  expect(dialog).toHaveTextContent("VOSTFR");
  expect(dialog).not.toHaveTextContent(/listes de suivi SeerrNG|SeerrNG watchlists/i);
});

it("présente les listes de suivi une seule fois après la mise à jour Ether 0.4.2", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.276.1", ids: ["2026-12-29-ether-042"] }),
  );
  const first = render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent(/listes de suivi SeerrNG|SeerrNG watchlists/i);
  expect(dialog).not.toHaveTextContent("Ether 0.4.2");
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("affiche les nouveautés des collections sans répéter la note SeerrNG déjà lue", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.274.1", ids: ["2026-12-28-seerrng-playback"] }),
  );
  const first = render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent(/listes de collections|collection lists/i);
  expect(dialog).toHaveTextContent("foXaCe");
  expect(dialog).toHaveTextContent("MULTi");
  expect(dialog).not.toHaveTextContent("M4B");
  fireEvent.click(screen.getByRole("button", { name: /Full history|Historique complet/ }));
  expect(dialog).toHaveTextContent("M4B");
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("conserve la note VFQ dans l’historique après sa lecture et présente les nouveautés SeerrNG", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.271.1", ids: ["2026-12-28-films-vfq-seulement"] }),
  );
  const first = render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent("SeerrNG");
  expect(dialog).toHaveTextContent("base32");
  expect(dialog).toHaveTextContent("PostgreSQL");
  expect(dialog).not.toHaveTextContent(/VFQ|Québec French/);
  fireEvent.click(screen.getByRole("button", { name: /Full history|Historique complet/ }));
  expect(dialog).toHaveTextContent(/VFQ|Québec French/);
  dismiss();
  first.unmount();
  render(<RemixUpdates version={version} />);
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("shows the M4B and subtitle changes after the plugin compatibility update", async () => {
  localStorage.setItem(
    readKey,
    JSON.stringify({ version: "0.2.37-remix.270.1", ids: ["2026-12-28-plugin-min-ether"] }),
  );
  render(<RemixUpdates version={version} />);
  const dialog = await screen.findByRole("dialog");
  expect(dialog).toHaveTextContent("PSE_STREAM_FIRST=on");
  expect(dialog).toHaveTextContent("HiFi");
  expect(dialog).toHaveTextContent("NZB");
  expect(dialog).toHaveTextContent("SeerrNG");
  expect(dialog).toHaveTextContent("M4B");
  expect(dialog).toHaveTextContent("whisper.cpp");
  expect(dialog).toHaveTextContent("OpenRouter");
  expect(dialog).not.toHaveTextContent(/Plugin compatibility|Compatibilité des plugins/i);
  expect(dialog).not.toHaveTextContent(/Prowlarr quotas|quotas Prowlarr/i);
  fireEvent.click(screen.getByRole("button", { name: /Full history|Historique complet/ }));
  expect(dialog).toHaveTextContent(/Plugin compatibility|Compatibilité des plugins/i);
  expect(dialog).toHaveTextContent(/Prowlarr quotas|quotas Prowlarr/i);
});

it("indique les trois réglages de la recherche par étapes dans les deux langues", () => {
  const update = REMIX_UPDATES.find((entry) => entry.id === "2026-12-28-seerrng-playback")!;
  const fr = update.items.map(([text]) => text).join(" ");
  const en = update.items.map(([, text]) => text).join(" ");
  expect(fr).toContain("en conservant votre base");
  expect(en).toContain("keep your database");
  expect(fr).toContain("dossiers partagés");
  expect(en).toContain("folders shared");
  expect(fr).toContain("vérifiez le compte d’origine");
  expect(en).toContain("check the original account");
  expect(fr).toContain("transferts Libnup par titre ou épisode");
  expect(en).toContain("Libnup transfers by title or episode");
  expect(fr).toContain("reprendre la traduction");
  expect(en).toContain("resume translation");
  expect(fr).toContain("la page VOSTFR");
  expect(en).toContain("VOSTFR page");
  expect(fr).toContain("première piste audio");
  expect(en).toContain("first audio track");
  expect(fr).toContain("Si Piper manque de place");
  expect(fr).toContain("réessayer la sauvegarde");
  expect(en).toContain("retry saving");
  expect(fr).toContain("une copie du torrent, sur VPN1");
  expect(en).toContain("only one copy of the torrent");
  expect(fr).toContain("livres locaux autorisés");
  expect(en).toContain("local books remain available");
  expect(fr).toContain("les demandes liées");
  expect(en).toContain("linked requests");
  expect(fr).toContain("10 secondes sans confirmation");
  expect(en).toContain("10 seconds without a save confirmation");
  expect(fr).toContain("l’auteur corrigé avec Audnexus");
  expect(en).toContain("selected in Audnexus");
  expect(fr).toContain("une autre édition du même titre");
  expect(en).toContain("another edition of the same title");
  expect(fr).toContain("30 secondes");
  expect(en).toContain("30 seconds");
  expect(en).toContain("If Piper runs out of space");
  expect(fr).toContain("coupure du flux");
  expect(en).toContain("stream interruption");
  expect(fr).toContain("six heures");
  expect(en).toContain("six hours");
  expect(fr).toContain("second envoi à Libnup");
  expect(en).toContain("second submission to Libnup");
  expect(fr).toContain("Indexation → Réglages");
  expect(fr).toContain("indexeurs Prowlarr");
  expect(fr).toContain("quota de recherche");
  expect(fr).toContain("Rechercher automatiquement des releases");
  expect(fr).toContain("PRE et Alkodiques, puis RSS, puis Prowlarr");
  expect(fr).toContain('Désactivez "Indexation passive sans débrideur"');
  expect(en).toContain("Indexing → Settings");
  expect(en).toContain("Prowlarr indexers");
  expect(en).toContain("search quotas");
  expect(en).toContain("Automatically search for releases");
  expect(en).toContain("PRE and Alkodiques, then RSS, then Prowlarr");
  expect(en).toContain('Disable "Passive indexing without debrid"');
});
