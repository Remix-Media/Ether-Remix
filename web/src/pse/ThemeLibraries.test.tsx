import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { getLocale, loadLocale } from "../i18n";
import {
  collectionsFor,
  ThemeLibraries,
  type ThemeCollection,
  type ThemeLibrary,
} from "./ThemeLibraries";

const apiFetch = vi.fn();
vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  apiFetch: (...args: unknown[]) => apiFetch(...args),
}));

const cols: ThemeCollection[] = [
  { id: "1", name: "Netflix", mediaType: "movie", items: 120, builtIn: false },
  { id: "2", name: "HBO", mediaType: "show", items: 40, builtIn: false },
  { id: "3", name: "Concerts", mediaType: "mixed", items: 12, builtIn: false },
];

it("offers collections of the library's type", () => {
  expect(collectionsFor(cols, "movie", ["1"]).map((c) => c.id)).toEqual(["3"]);
  expect(collectionsFor(cols, "show", []).map((c) => c.id)).toEqual(["2", "3"]);
  expect(collectionsFor(cols, "mixed", ["3"]).map((c) => c.id)).toEqual(["1", "2"]);
});

it("lists libraries, applies a preset and creates a library", async () => {
  const calls: { path: string; init?: RequestInit }[] = [];
  apiFetch.mockImplementation(async (path: string, init?: RequestInit) => {
    calls.push({ path, init });
    return {
      libraries: [
        { id: 1, name: "Services", type: "movie", collections: ["1"], position: 0, section: 5101 },
      ],
      collections: cols,
      presets: [
        {
          id: "studios-movie",
          name: "Studios",
          type: "movie",
          summary: "Une rangée par studio",
          rows: ["Pixar"],
        },
      ],
      max: 99,
    };
  });
  render(<ThemeLibraries />);
  expect(await screen.findByText(/1\. Netflix/)).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: /^(Create|Créer)$/ }));
  await waitFor(() => expect(calls.some((c) => c.path === "/pse/themes/preset")).toBe(true));
  const preset = calls.find((c) => c.path === "/pse/themes/preset")!;
  expect(JSON.parse(String(preset.init!.body))).toEqual({ preset: "studios-movie", name: "" });

  const names = screen.getAllByLabelText(/Library name|Nom de la bibliothèque/);
  fireEvent.change(names[names.length - 1]!, { target: { value: "Concerts" } });
  const adds = screen.getAllByLabelText(/^(Add a collection|Ajouter une collection)$/);
  fireEvent.click(adds[adds.length - 1]!);
  fireEvent.click(await screen.findByRole("option", { name: /Concerts/ }));
  fireEvent.click(screen.getByRole("button", { name: /Create library|Créer la bibliothèque/ }));
  await waitFor(() =>
    expect(calls.some((c) => c.path === "/pse/themes/" && c.init?.method === "POST")).toBe(true),
  );
  const created = calls.find((c) => c.path === "/pse/themes/" && c.init?.method === "POST")!;
  expect(JSON.parse(String(created.init!.body))).toEqual({
    name: "Concerts",
    type: "movie",
    collections: ["3"],
  });
});

it("renames a library and turns it into a Movies & shows library", async () => {
  const calls: { path: string; init?: RequestInit }[] = [];
  apiFetch.mockImplementation(async (path: string, init?: RequestInit) => {
    calls.push({ path, init });
    return {
      libraries: [
        { id: 1, name: "Services", type: "movie", collections: ["1"], position: 0, section: 5101 },
      ],
      collections: cols,
      presets: [],
      max: 99,
    };
  });
  render(<ThemeLibraries />);
  expect(await screen.findByText(/1\. Netflix/)).toBeTruthy();
  const names = screen.getAllByLabelText(/Library name|Nom de la bibliothèque/);
  fireEvent.change(names[0]!, { target: { value: "Plateformes" } });
  fireEvent.click(screen.getAllByLabelText(/^Type$/)[0]!);
  fireEvent.click(await screen.findByRole("option", { name: /Movies & shows|Films & séries/ }));
  const adds = screen.getAllByLabelText(/^(Add a collection|Ajouter une collection)$/);
  fireEvent.click(adds[0]!);
  fireEvent.click(await screen.findByRole("option", { name: /HBO/ }));
  fireEvent.click(screen.getAllByRole("button", { name: /^(Save|Enregistrer)$/ })[0]!);
  await waitFor(() => expect(calls.some((c) => c.init?.method === "PUT")).toBe(true));
  const put = calls.find((c) => c.init?.method === "PUT")!;
  expect(put.path).toBe("/pse/themes/1");
  expect(JSON.parse(String(put.init!.body))).toEqual({
    name: "Plateformes",
    users: "all",
    type: "mixed",
    collections: ["1", "2"],
    allLanguages: false,
    contentMode: "collections",
  });
});

it("saves language exceptions", async () => {
  const calls: { path: string; init?: RequestInit }[] = [];
  apiFetch.mockImplementation(async (path: string, init?: RequestInit) => {
    calls.push({ path, init });
    return { libraries: [], collections: cols, presets: [], max: 99, exceptions: ["2"] };
  });
  render(<ThemeLibraries exceptionsOnly />);
  expect(await screen.findByText("HBO")).toBeTruthy();
  fireEvent.click(screen.getByLabelText(/^(Add an exception|Ajouter une exception)$/));
  fireEvent.click(await screen.findByRole("option", { name: /Concerts/ }));
  const saves = screen.getAllByRole("button", { name: /^(Save|Enregistrer)$/ });
  fireEvent.click(saves[saves.length - 1]!);
  await waitFor(() => expect(calls.some((c) => c.path === "/pse/themes/exceptions")).toBe(true));
  const put = calls.find((c) => c.path === "/pse/themes/exceptions")!;
  expect(put.init?.method).toBe("PUT");
  expect(JSON.parse(String(put.init!.body))).toEqual({ collections: ["2", "3"] });
});

it("keeps renamed anime libraries in the anime tab and excludes other libraries", async () => {
  apiFetch.mockResolvedValue({
    libraries: [
      {
        id: 1,
        name: "Mes séries japonaises",
        preset: "anime",
        type: "mixed",
        collections: ["2"],
        position: 0,
      },
      {
        id: 2,
        name: "Services",
        preset: "services",
        type: "movie",
        collections: ["1"],
        position: 1,
      },
    ],
    collections: cols,
    presets: [],
    max: 99,
  });
  render(<ThemeLibraries preset="anime" />);
  expect(await screen.findByDisplayValue("Mes séries japonaises")).toBeTruthy();
  expect(screen.queryByDisplayValue("Services")).toBeNull();
  for (const mode of screen.getAllByRole("button", { name: "Library content" })) {
    fireEvent.click(mode);
    expect(screen.queryByRole("option", { name: "SeerrNG watchlist" })).toBeNull();
    fireEvent.click(screen.getByRole("option", { name: "Collection titles" }));
  }
  const adds = screen.getAllByLabelText(/^(Add a collection|Ajouter une collection)$/);
  fireEvent.click(adds[adds.length - 1]!);
  fireEvent.click(await screen.findByRole("option", { name: /Concerts/ }));
  fireEvent.click(screen.getByRole("button", { name: /Create library|Créer la bibliothèque/ }));
  await waitFor(() =>
    expect(
      apiFetch.mock.calls.some(
        ([path, init]) =>
          path === "/pse/themes/" &&
          init?.method === "POST" &&
          JSON.parse(init.body).preset === "anime",
      ),
    ).toBe(true),
  );
});

it("creates a source-only library shared with selected viewers", async () => {
  const calls: { path: string; init?: RequestInit }[] = [];
  apiFetch.mockImplementation(async (path: string, init?: RequestInit) => {
    calls.push({ path, init });
    if (path === "/pse/owned/viewers")
      return [
        { id: 7, name: "Alice" },
        { id: 8, name: "Bob" },
      ];
    return {
      libraries: [],
      collections: cols,
      presets: [],
      max: 99,
      sources: [{ id: "indexer:lumio", name: "Lumio", kind: "stremio" }],
    };
  });
  render(<ThemeLibraries />);
  fireEvent.change(await screen.findByLabelText("Library name"), { target: { value: "Films" } });
  fireEvent.click(screen.getByLabelText(/Lumio/));
  fireEvent.click(screen.getByLabelText("Share library"));
  fireEvent.click(screen.getByRole("option", { name: "Selected users" }));
  fireEvent.click(await screen.findByLabelText("Alice"));
  fireEvent.click(screen.getByRole("button", { name: "Create library" }));
  await waitFor(() => expect(calls.some((call) => call.init?.method === "POST")).toBe(true));
  const body = JSON.parse(String(calls.find((call) => call.init?.method === "POST")!.init!.body));
  expect(body.sourceIds).toEqual(["indexer:lumio"]);
  expect(body.users).toEqual([7]);
});

it("creates a full Alkodiques library without recommendation collections", async () => {
  const calls: { path: string; init?: RequestInit }[] = [];
  apiFetch.mockImplementation(async (path: string, init?: RequestInit) => {
    calls.push({ path, init });
    return { libraries: [], collections: cols, presets: [], max: 99, alkoEnabled: true };
  });
  render(<ThemeLibraries />);
  fireEvent.change(await screen.findByLabelText(/Library name|Nom de la bibliothèque/), {
    target: { value: "Alkodiques" },
  });
  const create = screen.getByRole("button", { name: /Create library|Créer la bibliothèque/ });
  expect(create).toBeDisabled();
  fireEvent.click(
    screen.getByRole("button", { name: /Library content|Contenu de la bibliothèque/ }),
  );
  fireEvent.click(
    await screen.findByRole("option", {
      name: /Full Alkodiques catalogue|Catalogue Alkodiques intégral/,
    }),
  );
  expect(create).toBeEnabled();
  fireEvent.click(create);
  await waitFor(() => expect(calls.some((c) => c.init?.method === "POST")).toBe(true));
  expect(JSON.parse(String(calls.find((c) => c.init?.method === "POST")!.init!.body))).toEqual({
    name: "Alkodiques",
    type: "movie",
    collections: [],
    contentMode: "alko",
  });
});

const account = { id: 21, server: "a".repeat(64) };
const watchlistLibrary: ThemeLibrary = {
  id: 9,
  name: "À voir",
  type: "show",
  collections: [],
  users: [7],
  section: 5109,
  position: 0,
  contentMode: "seerrWatchlist",
  visibility: { watchlist: account, rules: [], default: "show" },
};

function renderWatchlists(...libraries: ThemeLibrary[]) {
  const writes: { path: string; method: string; body: unknown }[] = [];
  apiFetch.mockImplementation(async (path: string, init?: RequestInit) => {
    if (path === "/pse/requests?requesters") return [{ ...account, name: "Mika" }];
    if (path === "/pse/owned/viewers") return [{ id: 7, name: "Shared profile" }];
    if (init?.method)
      writes.push({ path, method: init.method, body: JSON.parse(String(init.body)) });
    if (path === "/pse/themes/visibility/preview") return { visible: 2, hidden: 1, total: 3 };
    return {
      libraries,
      collections: cols,
      presets: [],
      max: 99,
      alkoEnabled: true,
      sources: [{ id: "indexer:lumio", name: "Lumio", kind: "stremio" }],
    };
  });
  render(<ThemeLibraries />);
  return writes;
}

async function selectFirst(label: string, option: string) {
  fireEvent.click((await screen.findAllByRole("button", { name: label }))[0]!);
  fireEvent.click(await screen.findByRole("option", { name: option }));
}

async function chooseWatchlistAccount() {
  fireEvent.click(screen.getByRole("button", { name: "Load accounts" }));
  fireEvent.click(screen.getByLabelText("SeerrNG account"));
  const option = await screen.findByRole("option", { name: "Mika #21" });
  expect(screen.queryByRole("option", { name: "All titles" })).toBeNull();
  fireEvent.click(option);
}

it("previews and creates a mixed watchlist only after choosing an account and viewers", async () => {
  const writes = renderWatchlists();
  await selectFirst("Library content", "SeerrNG watchlist");
  fireEvent.change(screen.getByLabelText("Library name"), { target: { value: "À voir" } });
  await selectFirst("Type", "Movies & shows");
  expect(screen.queryByLabelText("Add a collection")).toBeNull();
  expect(screen.queryByLabelText(/Lumio/)).toBeNull();
  expect(screen.getByLabelText("Shared profile")).not.toBeChecked();
  fireEvent.click(screen.getByText("Visible content"));
  expect(screen.queryByLabelText("Seerr / SeerrNG requester")).toBeNull();
  const create = screen.getByRole("button", { name: "Create library" });
  const preview = screen.getByRole("button", { name: "Preview" });
  expect(create).toBeDisabled();
  expect(preview).toBeDisabled();
  await chooseWatchlistAccount();
  expect(create).toBeDisabled();
  fireEvent.click(screen.getByLabelText("Shared profile"));
  fireEvent.click(screen.getByRole("checkbox", { name: /Alkodiques/ }));
  fireEvent.click(screen.getByRole("button", { name: "Reset filters" }));
  fireEvent.click(preview);
  expect(await screen.findByRole("status")).toHaveTextContent("3 watchlist titles");
  const body = {
    collections: [],
    contentMode: "seerrWatchlist",
    type: "mixed",
    visibility: { watchlist: account, rules: [], default: "show" },
  };
  expect(writes).toEqual([{ path: "/pse/themes/visibility/preview", method: "POST", body }]);
  fireEvent.click(create);
  await waitFor(() =>
    expect(writes[1]).toEqual({
      path: "/pse/themes/",
      method: "POST",
      body: { ...body, name: "À voir", users: [7] },
    }),
  );
});

it("asks before replacing rows, sources and requester, preserving other filters", async () => {
  const writes = renderWatchlists({
    ...watchlistLibrary,
    contentMode: "collections",
    collections: ["1"],
    type: "movie",
    visibility: { requester: account, rules: [], default: "hide", availability: "alko" },
    allLanguages: true,
    users: "all",
  });
  const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
  try {
    fireEvent.click((await screen.findAllByLabelText(/Lumio/))[0]!);
    await selectFirst("Library content", "SeerrNG watchlist");
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(screen.getByText(/1\. Netflix/)).toBeInTheDocument();
    expect(screen.getAllByLabelText(/Lumio/)[0]).toBeChecked();
    await selectFirst("Library content", "SeerrNG watchlist");
    expect(screen.queryByText(/1\. Netflix/)).toBeNull();
    const save = screen.getByRole("button", { name: "Save" });
    expect(save).toBeDisabled();
    await chooseWatchlistAccount();
    expect(save).toBeDisabled();
    await selectFirst("Share library", "All users");
    fireEvent.click(save);
    await waitFor(() =>
      expect(writes).toEqual([
        {
          path: "/pse/themes/9",
          method: "PUT",
          body: {
            name: "À voir",
            type: "movie",
            contentMode: "seerrWatchlist",
            collections: [],
            allLanguages: true,
            users: "all",
            visibility: { watchlist: account, rules: [], default: "hide", availability: "alko" },
          },
        },
      ]),
    );
  } finally {
    confirm.mockRestore();
  }
});

it("ties sync status to the saved server and account and keeps viewer choices on edit", async () => {
  const writes = renderWatchlists({
    ...watchlistLibrary,
    visibility: {
      ...watchlistLibrary.visibility!,
      watchlist: { ...account, server: "b".repeat(64) },
    },
    watchlistStatus: { lastSync: 1700000000, error: "sync" },
  });
  expect(await screen.findByText(/Last import failed.*Last successful sync/)).toBeInTheDocument();
  expect(screen.getByLabelText("Shared profile")).toBeChecked();
  await chooseWatchlistAccount();
  expect(screen.queryByText(/Last successful sync/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(writes[0]).toEqual({
      path: "/pse/themes/9",
      method: "PUT",
      body: {
        name: "À voir",
        type: "show",
        contentMode: "seerrWatchlist",
        collections: [],
        allLanguages: false,
        users: [7],
        visibility: watchlistLibrary.visibility,
      },
    }),
  );
});

it("asks before detaching a watchlist and requires a collection when switching back", async () => {
  const writes = renderWatchlists(watchlistLibrary);
  const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
  try {
    await selectFirst("Library content", "Collection titles");
    expect(screen.getByLabelText("SeerrNG account")).toBeInTheDocument();
    await selectFirst("Library content", "Collection titles");
    expect(screen.queryByLabelText("SeerrNG account")).toBeNull();
    const save = screen.getByRole("button", { name: "Save" });
    expect(save).toBeDisabled();
    await selectFirst("Add a collection", "HBO (40)");
    fireEvent.click(save);
    await waitFor(() =>
      expect(writes[0]).toEqual({
        path: "/pse/themes/9",
        method: "PUT",
        body: {
          name: "À voir",
          type: "show",
          contentMode: "collections",
          collections: ["2"],
          users: [7],
          allLanguages: false,
          visibility: { rules: [], default: "show" },
        },
      }),
    );
  } finally {
    confirm.mockRestore();
  }
});

it("explains French recovery steps if the import cannot load SeerrNG accounts", async () => {
  const locale = getLocale();
  await loadLocale("fr", async () => ({}));
  try {
    renderWatchlists({
      ...watchlistLibrary,
      watchlistStatus: { lastSync: 0, error: "configuration" },
    });
    expect(
      await screen.findByText(/Liste indisponible.*rechargez les comptes/),
    ).toBeInTheDocument();
    expect(screen.getByText(/plusieurs personnes partagent un profil Remix/)).toBeInTheDocument();
    apiFetch.mockRejectedValueOnce(new Error("network error"));
    fireEvent.click(screen.getByRole("button", { name: "Charger les comptes" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Vérifiez l’import et la connexion");
    expect(screen.getByLabelText("Compte SeerrNG")).toHaveTextContent("#21");
  } finally {
    await loadLocale(locale);
  }
});

it("lets an owner hide a saved watchlist from all viewers", async () => {
  const writes = renderWatchlists(watchlistLibrary);
  fireEvent.click(await screen.findByLabelText("Shared profile"));
  expect(screen.getByText("No viewers will see this watchlist.")).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(writes[0]?.body).toMatchObject({ users: [], visibility: { watchlist: account } }),
  );
});

it.each([
  ["account", { ...account, id: 76 }],
  ["server", { ...account, server: "b".repeat(64) }],
] as const)(
  "requires a fresh sharing choice after changing the %s of a public watchlist",
  async (_, previous) => {
    const writes = renderWatchlists({
      ...watchlistLibrary,
      users: "all",
      visibility: { ...watchlistLibrary.visibility!, watchlist: previous },
    });
    const save = await screen.findByRole("button", { name: "Save" });
    await chooseWatchlistAccount();
    expect(save).toBeDisabled();
    expect(screen.getByText(/Select at least one viewer/)).toBeInTheDocument();
    expect(screen.getByLabelText("Shared profile")).not.toBeChecked();
    fireEvent.click(screen.getByLabelText("Shared profile"));
    fireEvent.click(save);
    await waitFor(() =>
      expect(writes[0]?.body).toMatchObject({ users: [7], visibility: { watchlist: account } }),
    );
  },
);

it("keeps a draft on delete failure and discards it before reusing a deleted library ID", async () => {
  renderWatchlists(watchlistLibrary);
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
  const base = { collections: cols, presets: [], max: 99 };
  try {
    fireEvent.change(await screen.findByDisplayValue("À voir"), { target: { value: "Old draft" } });
    const remove = screen.getByRole("button", { name: "Delete À voir" });
    apiFetch.mockRejectedValueOnce(new Error("delete failed"));
    fireEvent.click(remove);
    await waitFor(() => expect(remove).toBeEnabled());
    expect(screen.getByDisplayValue("Old draft")).toBeInTheDocument();
    apiFetch.mockResolvedValueOnce({ ...base, libraries: [] });
    fireEvent.click(remove);
    await waitFor(() => expect(remove).not.toBeInTheDocument());
    fireEvent.change(screen.getByLabelText("Library name"), { target: { value: "Replacement" } });
    await selectFirst("Add a collection", "Netflix (120)");
    apiFetch.mockResolvedValueOnce({
      ...base,
      libraries: [
        { id: watchlistLibrary.id, name: "Replacement", type: "movie", collections: ["1"] },
      ],
    });
    fireEvent.click(screen.getByRole("button", { name: "Create library" }));
    await screen.findByRole("button", { name: "Delete Replacement" });
    expect(screen.getByDisplayValue("Replacement")).toBeInTheDocument();
    expect(screen.queryByDisplayValue("Old draft")).toBeNull();
    expect(screen.queryByLabelText("SeerrNG account")).toBeNull();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  } finally {
    confirm.mockRestore();
  }
});

it("keeps viewer changes made while an earlier save is pending", async () => {
  renderWatchlists(watchlistLibrary);
  fireEvent.change(await screen.findByDisplayValue("À voir"), { target: { value: "Renamed" } });
  const save = screen.getByRole("button", { name: "Save" });
  let finish!: (data: unknown) => void;
  apiFetch.mockReturnValueOnce(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  fireEvent.click(save);
  expect(save).toBeDisabled();
  fireEvent.click(screen.getByLabelText("Shared profile"));
  finish({
    libraries: [{ ...watchlistLibrary, name: "Renamed" }],
    collections: cols,
    presets: [],
    max: 99,
  });
  await screen.findByRole("button", { name: "Delete Renamed" });
  expect(screen.getByLabelText("Shared profile")).not.toBeChecked();
  expect(save).toBeEnabled();
});
