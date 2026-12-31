import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { NuvioAppRow } from "./NuvioAppRow";
vi.mock("../lib/api", () => ({ apiFetch: vi.fn(), errorMessage: (e: unknown) => String(e) }));
// Les parties Lecture, Catalogues et Rangement ont leur propre test.
vi.mock("./NuvioAddons", () => ({
  NuvioAddons: ({ path }: { path: string }) => <p>parts:{path}</p>,
}));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

const linked = {
  linked: true,
  link: {
    profileIndex: 4,
    profileName: "Enfants",
    chosen: true,
    pull: true,
    push: true,
    lastCycle: 1797500000,
    imported: 3,
    sent: 1,
    unknown: 2,
  },
  profiles: [{ id: "b", profileIndex: 4, name: "Enfants" }],
};

const renderRow = () =>
  render(
    <ul>
      <NuvioAppRow viewerId={7} />
    </ul>,
  );

it("offers Connect when Nuvio is not linked", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ linked: false });
  renderRow();
  expect(await screen.findByRole("button", { name: /^(Connecter|Connect)$/ })).toBeTruthy();
  expect(screen.getByText(/Non connecté|Not connected/)).toBeTruthy();
});

it("shows status and profile, and Configure opens the side panel with everything", async () => {
  vi.mocked(apiFetch).mockResolvedValue(linked);
  renderRow();
  expect(await screen.findByText("Enfants")).toBeTruthy();
  expect(screen.getByText(/Connecté|Connected/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /^(Configurer|Configure)$/ }));
  expect(await screen.findByRole("switch", { name: "Nuvio → Ether" })).toBeTruthy();
  expect(screen.getByRole("switch", { name: "Ether → Nuvio" })).toBeTruthy();
  expect(screen.getByText("parts:/pse/viewers/7/nuvio")).toBeTruthy();
  expect(screen.getByRole("button", { name: /Actions Nuvio|Nuvio actions/ })).toBeTruthy();
});

it("updates the row when Nuvio is unlinked from the panel, even after it closes", async () => {
  vi.mocked(apiFetch).mockResolvedValue(linked);
  renderRow();
  fireEvent.click(await screen.findByRole("button", { name: /^(Configurer|Configure)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: /Actions Nuvio|Nuvio actions/ }));
  fireEvent.click(await screen.findByText(/Délier Nuvio|Unlink Nuvio/));
  fireEvent.click(await screen.findByRole("button", { name: /^(Délier|Unlink)$/ }));
  expect(await screen.findByText(/Non connecté|Not connected/)).toBeTruthy();
});

it("re-reads the server state each time the panel opens", async () => {
  vi.mocked(apiFetch).mockResolvedValue({ linked: false });
  renderRow();
  const open = await screen.findByRole("button", { name: /^(Connecter|Connect)$/ });
  vi.mocked(apiFetch).mockResolvedValue(linked); // lié entre-temps, ailleurs
  fireEvent.click(open);
  expect(await screen.findByRole("button", { name: /^(Configurer|Configure)$/ })).toBeTruthy();
  expect(await screen.findByRole("switch", { name: "Nuvio → Ether" })).toBeTruthy();
});

it("keeps the panel usable when a reload fails but data is already there", async () => {
  vi.mocked(apiFetch).mockResolvedValueOnce(linked);
  renderRow();
  const configure = await screen.findByRole("button", { name: /^(Configurer|Configure)$/ });
  vi.mocked(apiFetch).mockRejectedValue(new Error("réseau"));
  fireEvent.click(configure);
  expect(await screen.findByRole("switch", { name: "Nuvio → Ether" })).toBeTruthy();
});
