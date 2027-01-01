import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { NuvioAddons } from "./NuvioAddons";
vi.mock("../lib/api", () => ({ apiFetch: vi.fn(), errorMessage: (e: unknown) => String(e) }));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

const off = { files: false, catalogs: false, options: "", installed: false, shared: false };

function mount(initial: typeof off) {
  let state = initial;
  vi.mocked(apiFetch).mockImplementation(async (path: string, init?: RequestInit) => {
    if (path.endsWith("/apps/stremio")) return { url: "https://ether.example/stremio/s" };
    if (path.endsWith("/collections")) return { rows: [] };
    if (init?.method === "PUT") {
      const body = JSON.parse(String(init.body)) as { enabled: boolean; options?: string };
      const key = path.endsWith("/fichiers") ? "files" : "catalogs";
      state = {
        ...state,
        [key]: body.enabled,
        installed: true,
        options: body.options ?? state.options,
      };
    }
    return state;
  });
  render(<NuvioAddons viewerId={7} path="/n" profile={4} />);
}

const puts = () =>
  vi
    .mocked(apiFetch)
    .mock.calls.filter((c) => c[1]?.method === "PUT")
    .map((c) => [c[0], JSON.parse(String(c[1]?.body))]);
const issued = () =>
  vi.mocked(apiFetch).mock.calls.filter((c) => c[0] === "/viewers/7/apps/stremio").length;

it("turns each part on by itself and issues a single link", async () => {
  mount(off);
  const catalogs = await screen.findByRole("switch", { name: "Catalogues" });
  fireEvent.click(screen.getByRole("switch", { name: "Playback" }));
  await waitFor(() =>
    expect(puts()).toEqual([
      ["/n/addons/fichiers", { enabled: true, profile: 4, url: "https://ether.example/stremio/s" }],
    ]),
  );
  expect(await screen.findByRole("radio", { name: "Compact" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Save and send to Nuvio" })).toBeNull();
  await waitFor(() => expect(catalogs).toHaveProperty("disabled", false));
  fireEvent.click(catalogs);
  await waitFor(() =>
    expect(puts()[1]).toEqual(["/n/addons/catalogues", { enabled: true, profile: 4 }]),
  );
  expect(await screen.findByRole("button", { name: "Save and send to Nuvio" })).toBeTruthy();
  expect(issued()).toBe(1);
});

it("applies the display to the files only", async () => {
  mount({ ...off, files: true, installed: true, options: "compact-2160.5-1080.0-720.1" });
  expect(await screen.findByLabelText("4K")).toHaveProperty("value", "5");
  fireEvent.click(screen.getByRole("radio", { name: "Direct" }));
  fireEvent.click(screen.getByRole("button", { name: "Apply the display" }));
  await waitFor(() =>
    expect(puts()).toEqual([["/n/addons/fichiers", { enabled: true, profile: 4, options: "" }]]),
  );
});

it("turns catalogues off only after the in-panel confirmation", async () => {
  mount({ ...off, files: true, catalogs: true, installed: true });
  fireEvent.click(await screen.findByRole("switch", { name: "Catalogues" }));
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));
  expect(puts()).toHaveLength(0);
  fireEvent.click(screen.getByRole("switch", { name: "Catalogues" }));
  fireEvent.click(await screen.findByRole("button", { name: "Turn off" }));
  await waitFor(() =>
    expect(puts()).toEqual([["/n/addons/catalogues", { enabled: false, profile: 4 }]]),
  );
});

it("explains a profile that borrows the main profile's add-ons", async () => {
  mount({ ...off, shared: true });
  expect(await screen.findByText(/main profile/)).toBeTruthy();
  expect(screen.queryByRole("switch")).toBeNull();
});
