import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, it, vi } from "vitest";
import { createFakeServer } from "../mock/server";
import Setup, { SETUP_STEP_KEY } from "../pages/Setup";

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function reopen(enabled: boolean) {
  sessionStorage.setItem(SETUP_STEP_KEY, "3");
  const fake = createFakeServer();
  fake.state.config.debrid!.providers = [
    { id: "a", name: "", kind: "alldebrid", apiKey: "stored", priority: 0, enabled: true },
    { id: "r", name: "", kind: "realdebrid", apiKey: "other", priority: 1, enabled: !enabled },
  ];
  const settings: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/pse/alko/setup"))
        return Response.json({ enabled, url: "http://sfr:8080", keySet: enabled });
      if (url.endsWith("/pse/") && init?.method === "PUT") {
        settings.push(JSON.parse(String(init.body)).values);
        return Response.json({});
      }
      return fake.fetch(input, init);
    }),
  );
  render(
    <MemoryRouter>
      <Setup />
    </MemoryRouter>,
  );
  return { fake, settings };
}
const next = () => screen.getByRole("button", { name: "Save and continue" });
const card = (name: RegExp) => screen.getByRole("button", { name });

it("shows the active source again and accepts its stored values", async () => {
  reopen(true);
  const alko = await screen.findByRole("button", { name: /Alkodiques/ });
  expect(alko).toHaveAttribute("aria-pressed", "true");
  expect(card(/Debrid service/)).toHaveAttribute("aria-pressed", "false");
  expect(screen.queryByRole("button", { name: /Indexers/ })).not.toBeInTheDocument();
  expect(next()).toBeEnabled();
});

it("turns Alkodiques off when another source is saved", async () => {
  const { settings } = reopen(true);
  await screen.findByRole("button", { name: /Alkodiques/ });
  fireEvent.click(card(/Debrid service/));
  expect(screen.getByText(/Alkodiques will be turned off/)).toBeInTheDocument();
  fireEvent.click(screen.getByLabelText(/Skip the connection test/));
  fireEvent.click(next());
  await waitFor(() => expect(settings).toEqual([{ PSE_ALKO: "off" }]));
});

it("asks before turning other sources off, and saves nothing if refused", async () => {
  const { fake, settings } = reopen(false);
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
  vi.stubGlobal("confirm", confirm);
  fireEvent.click(await screen.findByRole("button", { name: /Alkodiques/ }));
  expect(next()).toBeDisabled();
  expect(confirm).not.toHaveBeenCalled();
  expect(settings).toEqual([]);
  expect(fake.state.config.debrid!.providers!.map((d) => d.enabled)).toEqual([true, true]);
});
