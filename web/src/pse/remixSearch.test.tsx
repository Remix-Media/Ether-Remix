import { fireEvent, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { renderApp, settleUi } from "../test/harness";
import { remixSearch } from "./remixSearch";
import { CATEGORIES, CONTENT_TYPES, REMIX_VIEWS, MUSIC_GROUPS } from "./navigation";

const routes = new Set(["/remix", "/services", "/activity"]);
it("opens the media servers tab from the console search without choosing a viewer", async () => {
  renderApp("/");
  await settleUi(() =>
    expect(screen.getAllByRole("link", { name: "Integrations" }).length).toBeGreaterThan(0),
  );
  expect(screen.getAllByTitle("GitHub · Ether")[0]).toHaveAttribute(
    "href",
    "https://github.com/braedonsaunders/ether",
  );
  expect(screen.getAllByTitle("GitHub · Remix-Media / Ether-Remix")[0]).toHaveAttribute(
    "href",
    "https://github.com/Remix-Media/Ether-Remix",
  );
  expect(screen.getAllByTitle("v0.9.0-mock · GitHub")[0]).toBeInTheDocument();
  const input = screen.getByPlaceholderText("Search or jump to…");
  fireEvent.focus(input);
  fireEvent.change(input, { target: { value: "Réparer" } });
  fireEvent.mouseDown(await screen.findByText("Repair Plex history", {}, { timeout: 5000 }));
  expect(
    await screen.findByRole("tab", { name: "Media servers" }, { timeout: 8000 }),
  ).toHaveAttribute("aria-selected", "true");
});
it("matches both languages, punctuation and accents only for available routes", () => {
  for (const q of [
    "reparer",
    "Réparer l'historique Plex",
    "remix repair plex",
    "restauration plex",
  ]) {
    expect(remixSearch(q, true, routes)[0]).toMatchObject({
      title: "Réparer l’historique Plex",
      href: "/services/plexservers",
    });
    expect(remixSearch(q, false, new Set(["/remix"]))).toEqual([]);
    expect(remixSearch(q, false, new Set(["/services"]))).toEqual([]);
  }
  for (const q of ["aiosources", "AIO Sources", "aio-sources"]) {
    for (const fr of [true, false]) {
      expect(remixSearch(q, fr, routes)[0]).toMatchObject({
        title: expect.stringMatching(/^Indexe(ur|r)s$/),
        href: "/remix/sources?source=indexeurs",
      });
    }
  }
  expect(remixSearch("SubMaker", false, routes)[0]?.href).toBe("/remix/lecture?view=soustitres");
  expect(remixSearch("EbookRequest", true, routes).map((h) => h.href)).toContain(
    "/remix/sources?source=books",
  );
});
it("finds every view, source, music group and content type by either label", () => {
  function check(fr: string, en: string, href: string) {
    for (const label of [fr, en])
      expect(
        remixSearch(label, label === fr, routes).map((h) => h.href),
        label,
      ).toContain(href);
  }
  for (const [tab, views] of Object.entries(REMIX_VIEWS))
    for (const v of views) check(v.fr, v.en, "/remix/" + tab + "?view=" + v.key);
  for (const [key, fr, en] of CATEGORIES) check(fr, en, "/remix/sources?source=" + key);
  for (const [key, fr, en] of MUSIC_GROUPS)
    check(fr, en, "/remix/sources?source=musique&musicGroup=" + key);
  for (const v of CONTENT_TYPES) check(v.fr, v.en, "/remix/contenus?content=" + v.key);
});

it("explains the owner exclusion and keeps repair available after pausing a mapped viewer", async () => {
  renderApp("/services/plexservers", {}, (f) => {
    const family = {
      accountId: 2,
      accountName: "family",
      owner: false,
      userId: 2,
      direction: 2,
      interval: 10,
      canSend: false,
    };
    const server = {
      id: 1,
      name: "Home PMS",
      owner: "owner",
      viewers: [{ ...family, accountId: 1, accountName: "owner", owner: true, userId: 1 }, family],
    };
    (f.state as unknown as { plexServers: unknown[] }).plexServers = [server];
    const fetch = f.fetch;
    f.fetch = async (input, init) => {
      if (String(input).endsWith("/plex-servers/1/accounts/2") && init?.method === "PUT") {
        const data = JSON.parse(String(init.body));
        Object.assign(family, data);
        return Response.json(server);
      }
      return fetch(input, init);
    };
  });
  const changes = () => screen.getAllByRole("button", { name: "Change" });
  await screen.findAllByRole("button", { name: "Change" });
  fireEvent.click(changes()[0]!);
  expect(await screen.findByText(/This account owns the Plex server/)).toBeVisible();
  expect(screen.queryByText(/Repair Plex history/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  fireEvent.click(changes()[1]!);
  const direction = await screen.findByLabelText("Sync direction");
  fireEvent.click(direction);
  fireEvent.click(await screen.findByRole("option", { name: "Off" }));
  expect(screen.getByText(/save the mapping and reopen/)).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await settleUi(() => expect(screen.queryByLabelText("Sync direction")).toBeNull());
  fireEvent.click(changes()[1]!);
  expect(await screen.findByLabelText("Sync direction")).toHaveTextContent("Off");
  fireEvent.click(await screen.findByText(/Repair Plex history/));
  expect(screen.getByRole("button", { name: "Preview" })).toBeVisible();
});
