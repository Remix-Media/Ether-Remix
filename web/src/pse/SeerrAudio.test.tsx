import { render, screen, fireEvent } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { SeerrAudio } from "./SeerrAudio";

vi.mock("../lib/api", () => ({ apiFetch: vi.fn() }));

it("distinguishes unfinished catalog checks and refreshes an uncertain transfer without replay", async () => {
  const request = {
    ID: 7,
    Kind: "audiobook",
    Title: "Volume",
    Creator: "Test",
    Source: "paper/one/",
    State: "review",
  };
  vi.mocked(apiFetch)
    .mockResolvedValueOnce([request])
    .mockResolvedValueOnce({ choices: [], streamFirst: true, incomplete: true })
    .mockResolvedValueOnce({ choices: [{ Label: "Volume", Token: "edition" }] })
    .mockRejectedValueOnce(new Error("lost reply"))
    .mockResolvedValueOnce([{ ...request, State: "uncertain" }]);

  render(<SeerrAudio enabled />);
  fireEvent.click(await screen.findByRole("button", { name: "Find editions" }));
  expect(await screen.findByText(/Search incomplete/)).toBeTruthy();
  expect(screen.queryByText(/No exact title/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /Search Usenet/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Request this edition" }));
  expect(await screen.findByText(/No automatic resend/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Find editions" })).toBeNull();
  expect(apiFetch).toHaveBeenCalledTimes(5);
  expect(apiFetch).toHaveBeenLastCalledWith("/pse/requests/audio");
});
