import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, it, vi } from "vitest";
import { Subsense } from "./Subsense";

vi.mock("../i18n", async (original) => ({
  ...(await original<typeof import("../i18n")>()),
  getLocale: () => "fr",
}));
afterEach(() => vi.restoreAllMocks());

it.each([
  "https://subsense.nepiraw.com/personal/manifest.json",
  "http://192.168.0.50:3100/personal/manifest.json",
])("adds the subtitle role using the configured manifest %s", async (manifest) => {
  let installed = false;
  const requests: { path: string; body: unknown }[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const path = String(input);
    const body = init?.body ? JSON.parse(String(init.body)) : undefined;
    if (init?.method === "POST") requests.push({ path, body });
    const addon = {
      id: "stremio-fixture",
      name: "SubSense",
      enabled: true,
      stremioOnly: true,
      host: new URL(manifest).host,
      roles: [{ role: "subtitles", on: true }],
    };
    let data: unknown = {};
    if (path.endsWith("/plugins")) data = { plugins: installed ? [addon] : [] };
    else if (path.endsWith("/plugins/addons/preview"))
      data = { ...addon, configureFirst: false, alreadyInstalled: false };
    else if (path.endsWith("/plugins/addons") && init?.method === "POST") {
      installed = true;
      data = addon;
    }
    return new Response(JSON.stringify(data), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
  });
  render(
    <MemoryRouter>
      <Subsense />
    </MemoryRouter>,
  );
  expect(screen.getByRole("link", { name: "Configurer l'instance publique" })).toHaveAttribute(
    "href",
    "https://subsense.nepiraw.com/",
  );
  expect(screen.getByRole("link", { name: "GitHub / auto-hébergement" })).toHaveAttribute(
    "href",
    "https://github.com/NepiRaw/Stremio-SubSense",
  );
  fireEvent.click(screen.getByRole("button", { name: "Ajouter ou modifier SubSense" }));
  fireEvent.change(screen.getByRole("textbox"), { target: { value: manifest } });
  fireEvent.click(screen.getByRole("button", { name: /Continue|Continuer/ }));
  fireEvent.click(await screen.findByRole("button", { name: /Add plugin|Ajouter le plugin/ }));
  await waitFor(() =>
    expect(requests).toContainEqual({
      path: "/ether/api/plugins/addons",
      body: { url: manifest, lan: false, roles: ["subtitles"] },
    }),
  );
  expect(await screen.findByRole("link", { name: "Gérer" })).toHaveAttribute(
    "href",
    "/services/subtitle-stremio-fixture",
  );
  expect(screen.getByText(/Actif/)).toBeInTheDocument();
  expect(screen.queryByDisplayValue(manifest)).not.toBeInTheDocument();
});
