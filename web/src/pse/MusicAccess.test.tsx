import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { MusicAccess } from "./MusicAccess";
import { apiFetch } from "../lib/api";
vi.mock("../lib/api", () => ({ apiFetch: vi.fn() }));
vi.mock("../i18n", () => ({ getLocale: () => "fr" }));
let entries: { username: string; label: string }[];
beforeEach(() => {
  entries = [
    { username: "music-7", label: "" },
    { username: "music-7-phone", label: "Téléphone" },
  ];
  vi.mocked(apiFetch).mockReset();
  vi.mocked(apiFetch).mockImplementation(async (_path, options) => {
    const body = options?.body ? JSON.parse(String(options.body)) : {};
    if (options?.method === "POST") {
      if (body.action === "reveal") return { password: `secret-${body.username}` };
      entries = [...entries, { username: "music-7-new", label: body.label }];
      return { username: "music-7-new", password: "new-secret" };
    }
    if (options?.method === "DELETE") {
      entries = entries.filter((entry) => entry.username !== body.username);
      return { ok: true };
    }
    return [{ id: 7, name: "Alice", accesses: entries }];
  });
});
async function open() {
  const result = render(<MusicAccess />);
  expect(result.container.querySelector("details")?.open).toBe(false);
  fireEvent.click(screen.getByText("Clients musicaux · Arpeggi / Subsonic"));
  await screen.findByDisplayValue("music-7");
  return result;
}
it("réaffiche un secret existant sans le remplacer, puis le masque", async () => {
  await open();
  expect(screen.queryByDisplayValue("secret-music-7")).toBeNull();
  fireEvent.click(screen.getAllByRole("button", { name: "Afficher le mot de passe" })[0]!);
  expect(await screen.findByDisplayValue("secret-music-7")).toHaveAttribute("type", "text");
  expect(apiFetch).toHaveBeenCalledWith("/pse/music/access", {
    method: "POST",
    body: '{"viewer":7,"username":"music-7","action":"reveal"}',
  });
  fireEvent.click(screen.getByRole("button", { name: "Masquer le mot de passe" }));
  expect(screen.queryByDisplayValue("secret-music-7")).toBeNull();
  expect(entries).toHaveLength(2);
});
it("ajoute un accès nommé en conservant les identifiants existants", async () => {
  await open();
  expect(screen.getByRole("button", { name: "Créer un accès" })).toBeDisabled();
  fireEvent.change(screen.getByLabelText("Nom du nouvel accès"), {
    target: { value: "  Feishin PC  " },
  });
  fireEvent.click(screen.getByRole("button", { name: "Créer un accès" }));
  await screen.findByDisplayValue("music-7-new");
  expect(screen.getByDisplayValue("music-7")).toBeInTheDocument();
  expect(screen.getByDisplayValue("music-7-phone")).toBeInTheDocument();
  expect(screen.queryByDisplayValue("new-secret")).toBeNull();
  expect(apiFetch).toHaveBeenCalledWith("/pse/music/access", {
    method: "POST",
    body: '{"viewer":7,"action":"create","label":"Feishin PC"}',
  });
});
it("confirme une révocation individuelle et retire seulement le secret concerné", async () => {
  await open();
  fireEvent.click(screen.getAllByRole("button", { name: "Afficher le mot de passe" })[0]!);
  await screen.findByDisplayValue("secret-music-7");
  fireEvent.click(screen.getAllByRole("button", { name: "Révoquer" })[0]!);
  expect(entries).toHaveLength(2);
  fireEvent.click(screen.getByRole("button", { name: "Confirmer la révocation" }));
  await waitFor(() => expect(screen.queryByDisplayValue("music-7")).toBeNull());
  expect(screen.queryByDisplayValue("secret-music-7")).toBeNull();
  expect(screen.getByDisplayValue("music-7-phone")).toBeInTheDocument();
  expect(apiFetch).toHaveBeenCalledWith("/pse/music/access", {
    method: "DELETE",
    body: '{"viewer":7,"username":"music-7"}',
  });
});
it("oublie les secrets affichés quand le panneau est refermé", async () => {
  const { container } = await open();
  fireEvent.click(screen.getAllByRole("button", { name: "Afficher le mot de passe" })[0]!);
  await screen.findByDisplayValue("secret-music-7");
  const panel = container.querySelector("details")!;
  panel.open = false;
  fireEvent(panel, new Event("toggle"));
  await waitFor(() => expect(screen.queryByDisplayValue("secret-music-7")).toBeNull());
});
it("signale un échec de lecture sans modifier les accès", async () => {
  await open();
  vi.mocked(apiFetch).mockRejectedValueOnce(new Error("unavailable"));
  fireEvent.click(
    within(screen.getByRole("region", { name: "Alice" })).getAllByRole("button", {
      name: "Afficher le mot de passe",
    })[0]!,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Impossible de gérer cet accès musical",
  );
  expect(entries).toHaveLength(2);
});
