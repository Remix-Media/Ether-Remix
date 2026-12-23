import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { ReadyRows } from "./ReadyRows";
import rows from "./readyRows.json";

const mocks = vi.hoisted(() => ({
  collections: vi.fn(),
  createCollection: vi.fn(),
  navigate: vi.fn(),
}));
vi.mock("react-router-dom", () => ({ useNavigate: () => mocks.navigate }));
vi.mock("../lib/api", () => ({ api: mocks }));

const href = "/recommendations?page=home&add=collection%3A7&editing=everyone";
const done = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  mocks.collections.mockResolvedValue([]);
  mocks.createCollection.mockResolvedValue({ id: "7" });
});

function add() {
  render(<ReadyRows disabled={false} onDone={done} />);
  fireEvent.click(screen.getAllByRole("button", { name: "Add" })[0]!);
}

it("creates the ordered collection and opens the home editor", async () => {
  add();
  await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith(href));
  const spec = mocks.createCollection.mock.calls[0]![0];
  expect(spec).toMatchObject({ templateId: rows[0]!.id, sort: "source", mediaType: "movie" });
  expect(spec.sources[0].keys[0]).toBe("1000000000013223");
  expect(done).toHaveBeenCalled();
});

it("reuses the collection already created from the same row", async () => {
  mocks.collections.mockResolvedValue([{ id: "7", templateId: rows[0]!.id }]);
  add();
  await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith(href));
  expect(mocks.createCollection).not.toHaveBeenCalled();
});

it("shows the error and stays in place", async () => {
  mocks.createCollection.mockRejectedValue(new Error("refused"));
  add();
  expect(await screen.findByRole("alert")).toHaveTextContent("refused");
  expect(mocks.navigate).not.toHaveBeenCalled();
});

it("has unique identifiers and titles in every row", () => {
  expect(new Set(rows.map((row) => row.id)).size).toBe(rows.length);
  for (const row of rows) {
    expect(row.tmdbIds.length).toBeGreaterThan(0);
    expect(new Set(row.tmdbIds).size).toBe(row.tmdbIds.length);
  }
});
