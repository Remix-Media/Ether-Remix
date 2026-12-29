import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { wizardSteps } from "../pages/Setup";
import { AlkoProgress, alkoProgressText, AlkoSummary, TmdbTestHint } from "./AlkoFinish";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("replaces indexers, cache and catalogue with one summary", () => {
  expect(wizardSteps(false, true).map((s) => s.id)).toEqual([
    "language",
    "apps",
    "account",
    "database",
    "sources",
    "summary",
  ]);
  expect(wizardSteps(false).map((s) => s.id)).not.toContain("summary");
});

it("describes each phase of the first synchronisation", () => {
  const state = { state: "idle", files: 1, movies: 1, episodes: 0, published: 3 } as never;
  expect(alkoProgressText({})).toMatch(/Starting/);
  expect(alkoProgressText({ active: true, state })).toMatch(/Waiting/);
  expect(
    alkoProgressText({ active: true, state: { ...(state as object), last: 1 } as never }),
  ).toMatch(/3 files published/);
});

it("follows the source status", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      Response.json({
        features: [
          {
            id: "alko",
            status: { active: true, state: { state: "syncing", phase: "full", read: 42 } },
          },
        ],
      }),
    ),
  );
  render(<AlkoProgress />);
  expect(await screen.findByText(/42 files read/)).toBeInTheDocument();
});

it("says why finishing is blocked when no TMDB key is available", () => {
  const { rerender } = render(<AlkoSummary french needsTmdbKey />);
  expect(screen.getByText(/needs a TMDB key/)).toBeInTheDocument();
  rerender(<AlkoSummary french />);
  expect(screen.queryByText(/needs a TMDB key/)).not.toBeInTheDocument();
});

it("asks for the TMDB test as long as it has not succeeded", () => {
  const { rerender } = render(<TmdbTestHint typed={false} tested={false} needed />);
  expect(screen.getByText(/Enter your TMDB key/)).toBeInTheDocument();
  rerender(<TmdbTestHint typed tested={false} needed={false} />);
  expect(screen.getByText(/Now click/)).toBeInTheDocument();
  rerender(<TmdbTestHint typed tested needed />);
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});
