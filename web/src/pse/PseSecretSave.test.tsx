import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import PsePage from "./PsePage";

const apiFetch = vi.fn();
vi.mock("../lib/api", async (original) => ({
  ...(await original<typeof import("../lib/api")>()),
  apiFetch: (...args: unknown[]) => apiFetch(...args),
}));
vi.mock("../app-context", () => ({
  useAppOptional: () => undefined,
  useApp: () => ({ dashboard: null, health: [], refreshDashboard: vi.fn() }),
}));
vi.mock("../i18n", async (original) => ({
  ...(await original<typeof import("../i18n")>()),
  getLocale: () => "en",
}));

const settings = {
  features: [
    {
      id: "sfr",
      title: { fr: "StreamFusion Reborn", en: "StreamFusion Reborn" },
      description: { fr: "", en: "" },
      fields: [
        {
          key: "PSE_SFR_KEY",
          kind: "secret",
          label: { fr: "Clé API", en: "API key" },
          help: { fr: "", en: "" },
          default: "",
          value: "••••••",
          source: "console",
        },
      ],
    },
  ],
};

beforeEach(() => {
  window.localStorage.clear();
  apiFetch.mockReset();
  apiFetch.mockResolvedValue(settings);
});

it("referme la barre après l’enregistrement d’un secret renvoyé masqué", async () => {
  render(
    <MemoryRouter initialEntries={["/remix/sources?source=sfr"]}>
      <Routes>
        <Route path="/remix/:tab?" element={<PsePage />} />
      </Routes>
    </MemoryRouter>,
  );
  fireEvent.change(await screen.findByLabelText("API key"), { target: { value: "cle-fictive" } });
  expect(await screen.findByText("You have unsaved changes")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
  await waitFor(() =>
    expect(apiFetch.mock.calls.some(([, init]) => (init as RequestInit)?.method === "PUT")).toBe(
      true,
    ),
  );
  await waitFor(() => expect(screen.queryByText("You have unsaved changes")).toBeNull());
});
