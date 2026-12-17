import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { nuvioApi, safeNuvioUrl, ViewerNuvio, type NuvioStatus } from "./ViewerNuvio";
vi.mock("../lib/api", () => ({ apiFetch: vi.fn(), errorMessage: (e: unknown) => String(e) }));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

// L'état est détenu par la ligne de l'application ; ce banc d'essai en tient lieu.
function Panel() {
  const status = useAsync((signal) => apiFetch<NuvioStatus>(nuvioApi(7), { signal }), []);
  return <ViewerNuvio viewerId={7} status={status} />;
}

const linked = {
  linked: true,
  link: {
    profileIndex: 4,
    profileName: "Enfants",
    chosen: true,
    pull: true,
    push: true,
    lastCycle: 0,
    imported: 3,
    sent: 1,
    unknown: 2,
  },
  profiles: [
    { id: "a", profileIndex: 1, name: "Parents" },
    { id: "b", profileIndex: 4, name: "Enfants" },
  ],
};

it("only opens https nuvio.tv links", () => {
  expect(safeNuvioUrl("https://nuvio.tv/tv-login?code=A")).toContain("nuvio.tv");
  expect(safeNuvioUrl("http://nuvio.tv/x")).toBeNull();
  expect(safeNuvioUrl("https://evil.example/x")).toBeNull();
});

it("starts the link and shows the code", async () => {
  vi.mocked(apiFetch).mockImplementation(async (path: string) => {
    if (path.endsWith("/start")) {
      return {
        linked: false,
        login: {
          code: "ABC123",
          webUrl: "https://nuvio.tv/tv-login?code=ABC123",
          expiresAt: "",
          interval: 60,
        },
      };
    }
    return { linked: false };
  });
  render(<Panel />);
  fireEvent.click(await screen.findByRole("button", { name: /^(Relier|Link)$/ }));
  expect(await screen.findByText("ABC123")).toBeTruthy();
  expect(vi.mocked(apiFetch).mock.calls.some((c) => c[0] === "/pse/viewers/7/nuvio/start")).toBe(
    true,
  );
});

it("shows the linked state, counters and syncs on demand", async () => {
  vi.mocked(apiFetch).mockImplementation(async (path: string) => {
    if (path.endsWith("/sync")) return { running: true, status: linked };
    return linked;
  });
  render(<Panel />);
  expect((await screen.findAllByText(/Enfants/)).length).toBeGreaterThan(0);
  expect(screen.getByRole("switch", { name: "Nuvio → Ether" })).toBeTruthy();
  expect(screen.getByRole("switch", { name: "Ether → Nuvio" })).toBeTruthy();
  expect(screen.getByText(/Connecté|Connected/)).toBeTruthy();
  expect(screen.getByText(/^(importés|imported)$/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /Récupérer depuis Nuvio|Fetch from Nuvio/ }));
  await waitFor(() =>
    expect(vi.mocked(apiFetch).mock.calls.some((c) => c[0] === "/pse/viewers/7/nuvio/sync")).toBe(
      true,
    ),
  );
});

it("asks for the profile as the second step before anything else", async () => {
  vi.mocked(apiFetch).mockResolvedValue({
    linked: true,
    link: { ...linked.link, chosen: false },
    profiles: linked.profiles,
  });
  render(<Panel />);
  expect(await screen.findByText(/Profil à choisir|Pick a profile/)).toBeTruthy();
  expect(screen.getAllByLabelText(/Profil Nuvio|Nuvio profile/).length).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Préparer le lien|Prepare the link/ })).toBeNull();
});

it("never saves a profile before an explicit choice", async () => {
  vi.mocked(apiFetch).mockResolvedValue({
    linked: true,
    link: { ...linked.link, chosen: false },
    profiles: linked.profiles,
  });
  render(<Panel />);
  await screen.findByText(/Profil à choisir|Pick a profile/);
  expect(
    vi.mocked(apiFetch).mock.calls.some((c) => (c[1] as { method?: string })?.method === "PUT"),
  ).toBe(false);
});

it("toggles a sync direction from its switch", async () => {
  vi.mocked(apiFetch).mockResolvedValue(linked);
  render(<Panel />);
  fireEvent.click(await screen.findByRole("switch", { name: "Ether → Nuvio" }));
  await waitFor(() =>
    expect(
      vi
        .mocked(apiFetch)
        .mock.calls.some(
          (c) =>
            (c[1] as { method?: string })?.method === "PUT" &&
            String((c[1] as { body?: string }).body).includes('"push":false'),
        ),
    ).toBe(true),
  );
});

it("says the first cycle is pending before any counter", async () => {
  vi.mocked(apiFetch).mockResolvedValue(linked);
  render(<Panel />);
  expect(await screen.findByText(/Premier cycle à venir|First cycle pending/)).toBeTruthy();
  expect(screen.getAllByText("–").length).toBe(3);
});

const unlinkCalls = () =>
  vi.mocked(apiFetch).mock.calls.filter((c) => (c[1] as { method?: string })?.method === "DELETE");

it("unlinks only after the in-panel confirmation", async () => {
  vi.mocked(apiFetch).mockResolvedValue(linked);
  render(<Panel />);
  const ask = async () => {
    fireEvent.click(await screen.findByRole("button", { name: /Actions Nuvio|Nuvio actions/ }));
    fireEvent.click(await screen.findByText(/Délier Nuvio|Unlink Nuvio/));
  };
  await ask();
  fireEvent.click(await screen.findByRole("button", { name: /^(Annuler|Cancel)$/ }));
  expect(unlinkCalls()).toHaveLength(0);
  await ask();
  fireEvent.click(await screen.findByRole("button", { name: /^(Délier|Unlink)$/ }));
  await waitFor(() => expect(unlinkCalls()).toHaveLength(1));
});

it("keeps the last-cycle date visible when the sync failed", async () => {
  vi.mocked(apiFetch).mockResolvedValue({
    ...linked,
    link: { ...linked.link, lastCycle: Math.floor(Date.now() / 1000) - 600, lastError: "boom" },
  });
  render(<Panel />);
  expect(await screen.findByText("boom")).toBeTruthy();
  expect(screen.getByText(/Dernier cycle|Last cycle/)).toBeTruthy();
});

it("explains the generate-link step and the unrecognised counter once a cycle ran", async () => {
  vi.mocked(apiFetch).mockResolvedValue({
    ...linked,
    link: { ...linked.link, lastCycle: Math.floor(Date.now() / 1000) - 60 },
  });
  render(<Panel />);
  expect(
    await screen.findByRole("button", {
      name: /Générer le lien Stremio|Generate the Stremio link/,
    }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: /Seul leur nombre est conservé|Only their count is kept/ }),
  ).toBeTruthy();
});

it("walks the install flow: segmented choices, one preview, QR code on demand", async () => {
  const connection = {
    surface: "stremio",
    url: "https://ether.example/stremio/s/manifest.json",
    qr: "data:image/png;base64,AA==",
    filesUrl: "https://ether.example/stremio/s/fichiers/manifest.json",
    filesQr: "data:image/png;base64,BB==",
    "qr:compact": "data:image/png;base64,CC==",
  };
  vi.mocked(apiFetch).mockImplementation(async (path: string) =>
    path.endsWith("/apps/stremio") ? connection : linked,
  );
  render(<Panel />);
  fireEvent.click(
    await screen.findByRole("button", {
      name: /Générer le lien Stremio|Generate the Stremio link/,
    }),
  );
  // trois formats, un seul aperçu à la fois
  expect(await screen.findByRole("radio", { name: "Direct" })).toBeTruthy();
  expect(screen.getByRole("radio", { name: /Détaillé|Detailed/ })).toBeTruthy();
  expect(screen.queryByText(/2160p · REMUX/)).toBeNull();
  fireEvent.click(screen.getByRole("radio", { name: "Compact" }));
  expect(screen.getAllByText(/2160p · REMUX/)).toHaveLength(1);
  // le QR code n'apparaît qu'à la demande
  expect(screen.queryByAltText(/QR code/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /Afficher le QR code|Show the QR code/ }));
  expect(screen.getByAltText(/QR code/).getAttribute("src")).toBe("data:image/png;base64,CC==");
  // des quantités personnalisées n'ont pas de QR code
  fireEvent.change(screen.getByLabelText("4K"), { target: { value: "5" } });
  expect(
    screen.getByRole("button", { name: /Afficher le QR code|Show the QR code/ }),
  ).toHaveProperty("disabled", true);
  expect(screen.getByText(/Pas de QR code|No QR code/)).toBeTruthy();
});
