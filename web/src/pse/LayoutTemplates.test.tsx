import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "../lib/api";
import { LayoutTemplates } from "./LayoutTemplates";

const fetch = vi.fn();
vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  apiFetch: (...args: unknown[]) => fetch(...args),
}));
vi.mock("../components/Drawer", () => ({
  Drawer: ({ open, title, children }: { open: boolean; title: string; children: ReactNode }) =>
    open ? (
      <section role="dialog" aria-label={title}>
        {children}
      </section>
    ) : null,
}));

const endpoint = "/pse/layouts/";
const family = { id: "a", name: "Family", createdAt: 123, parts: ["home", "rows", "libraries"] };
const profile = { id: 8, name: "Ari" };
const application = { id: "h", createdAt: 123, name: "Family", summary: { viewers: [8] } };
const plan = {
  token: "first",
  hasChanges: true,
  changes: [
    { part: "home", page: "Home", viewer: 8, kind: "moved", name: "Drama" },
    { part: "home", page: "Home", viewer: 8, kind: "unchanged", name: "Continue watching" },
  ],
  warnings: ["One row is unavailable."],
};

beforeEach(() => {
  fetch.mockReset();
  fetch.mockImplementation(async (path: string) => {
    if (path === "/pse/owned/viewers") return [profile, { id: 12, name: "Alex" }];
    if (path === endpoint + "history") return [application];
    if (path === endpoint) return [family];
    throw new Error("Unexpected request " + path);
  });
});

async function open(props: React.ComponentProps<typeof LayoutTemplates> = {}) {
  render(<LayoutTemplates {...props} />, { wrapper: MemoryRouter });
  fireEvent.click(screen.getByRole("button", { name: "Layout templates" }));
  await screen.findByText("Family", { selector: "li > span" });
}

function body(path: string) {
  return fetch.mock.calls
    .filter(([url, opts]) => url === endpoint + path && opts?.method === "POST")
    .map(([, opts]) => {
      const sent = JSON.parse(opts.body);
      return sent.packed
        ? JSON.parse(
            new TextDecoder().decode(Uint8Array.from(atob(sent.packed), (c) => c.charCodeAt(0))),
          )
        : sent;
    });
}

it("saves the profile view and duplicates a template without applying it", async () => {
  await open({ profile });
  fireEvent.click(screen.getByRole("button", { name: "+ Save" }));
  expect(screen.getByLabelText("Source")).toHaveValue("8");
  expect(screen.queryByLabelText("Library layout (names, order)")).toBeNull();
  fireEvent.change(screen.getByRole("textbox", { name: "Template name" }), {
    target: { value: "A" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save template" }));
  await screen.findByText("Template saved.");
  expect(body("")).toEqual([{ name: "A", parts: ["home", "rows"], viewer: 8 }]);

  fireEvent.click(screen.getByRole("button", { name: "Template actions" }));
  fireEvent.click(screen.getByRole("button", { name: "Duplicate" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Template name" }), {
    target: { value: "Copy" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save copy" }));
  await waitFor(() => expect(body("")).toHaveLength(2));
  expect(body("")[1]).toEqual({ name: "Copy", from: "a" });
  expect(body("a/apply")).toEqual([]);
});

it("requires a preview, renews it after a conflict and disables an empty application", async () => {
  const fallback = fetch.getMockImplementation()!;
  fetch.mockImplementation(async (path: string) => {
    if (path === endpoint + "a/plan") {
      return body("a/plan").length > 1
        ? { token: "new", hasChanges: false, changes: [], warnings: [] }
        : plan;
    }
    if (path === endpoint + "a/apply") throw new ApiError(409, "http", "stale");
    return fallback(path);
  });
  await open({ profile });
  fireEvent.click(screen.getByRole("button", { name: "Apply" }));
  expect(screen.getByLabelText("Ari", { selector: 'input[type="checkbox"]' })).toBeChecked();
  expect(screen.getByLabelText("Library layout (names, order)")).toBeDisabled();
  expect(screen.queryByRole("button", { name: "Apply changes" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Preview changes" }));
  await screen.findByText("↕ Moved · Drama");
  expect(screen.getByText("Unchanged (1)").closest("details")).not.toHaveAttribute("open");
  expect(screen.getByText("One row is unavailable.")).toBeInTheDocument();
  expect(screen.getByText("No other profile is modified.")).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Apply changes" }));
  await screen.findByText("Nothing to change.");
  expect(screen.getByRole("button", { name: "Apply changes" })).toBeDisabled();
  expect(screen.getByText(/Review the refreshed preview/)).toBeInTheDocument();
  const options = { parts: ["home", "rows"], viewers: [8], resetPersonal: false };
  expect(body("a/plan")).toEqual([options, options]);
  expect(body("a/apply")).toEqual([{ ...options, token: "first" }]);
});

it("guards host drafts and explains a conflicting undo", async () => {
  const fallback = fetch.getMockImplementation()!;
  fetch.mockImplementation(async (path: string) => {
    if (path === endpoint + "history/h/undo") throw new ApiError(409, "http", "Drama");
    return fallback(path);
  });
  const result = render(<LayoutTemplates dirty />, { wrapper: MemoryRouter });
  fireEvent.click(screen.getByRole("button", { name: "Layout templates" }));
  expect(await screen.findByRole("button", { name: "Undo" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Apply" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "+ Save" })).toBeDisabled();
  expect(screen.getByText(/this editor’s changes/)).toBeInTheDocument();

  result.rerender(<LayoutTemplates />);
  fireEvent.click(screen.getByRole("button", { name: "Undo" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Some items were edited after this application",
  );
});

it("imports chosen matches and offers an application without starting it", async () => {
  const fallback = fetch.getMockImplementation()!;
  const imported = { ...family, name: "Imported", id: "b" };
  const file = { format: "ether-remix-layout", version: 1 };
  fetch.mockImplementation(async (path: string) => {
    if (path === endpoint + "import/analyze")
      return {
        name: imported.name,
        warnings: [],
        references: [
          {
            ref: 1,
            kind: "collection",
            name: "Drama",
            type: "movie",
            state: "absent",
            canCreate: true,
            candidates: [],
          },
          {
            ref: 2,
            kind: "library",
            name: "Cinema",
            type: "movie",
            state: "ambiguous",
            canCreate: false,
            candidates: [
              { id: "21", name: "Cinema" },
              { id: "25", name: "Cinema" },
            ],
          },
        ],
      };
    if (path === endpoint + "import") return { entry: imported, warnings: [] };
    return fallback(path);
  });
  await open();
  fireEvent.click(screen.getByRole("button", { name: "Import" }));
  const f = new File([JSON.stringify(file)], "layout.json", { type: "application/json" });
  Object.defineProperty(f, "text", { value: async () => JSON.stringify(file) });
  fireEvent.change(screen.getByLabelText("Template file (.json)"), { target: { files: [f] } });
  expect(await screen.findByLabelText("Recreate collection")).toBeChecked();
  expect(screen.getByRole("button", { name: "Import template" })).toBeDisabled();
  fireEvent.change(screen.getByRole("combobox", { name: "Cinema" }), { target: { value: "25" } });
  fireEvent.click(screen.getByRole("button", { name: "Import template" }));
  await screen.findByText("Template imported.");
  expect(body("import")).toEqual([{ file, name: "Imported", choices: { 1: "create", 2: "25" } }]);
  expect(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Preview changes" }),
  ).toBeInTheDocument();
  expect(body("b/plan")).toEqual([]);
  expect(body("b/apply")).toEqual([]);
});
