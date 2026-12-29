import { render, screen, fireEvent } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { apiFetch } from "../lib/api";
import { SeerrAudio } from "./SeerrAudio";

vi.mock("../lib/api", () => ({ apiFetch: vi.fn() }));

it("uses the action type even if the labels suggest the opposite", async () => {
  vi.mocked(apiFetch)
    .mockReset()
    .mockResolvedValueOnce([
      {
        ID: 6,
        Kind: "audiobook",
        Title: "Streaming",
        Creator: "Test",
        State: "review",
        Source: "paper/one/",
      },
    ])
    .mockResolvedValueOnce({
      choices: [
        { Label: "Streaming · Test · Narrator · 1", Token: "edition", Playback: false },
        { Label: "Local · Streaming", Token: "play", Playback: true },
      ],
    });
  const result = render(<SeerrAudio enabled />);
  try {
    fireEvent.click(await screen.findByRole("button", { name: "Find editions" }));
    expect(
      (await screen.findByText("Streaming · Test · Narrator · 1")).parentElement,
    ).toHaveTextContent("Request this edition");
    expect(screen.getByText("Local · Streaming").parentElement).toHaveTextContent(
      "Select for playback",
    );
  } finally {
    result.unmount();
    vi.mocked(apiFetch).mockReset();
  }
});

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
    .mockResolvedValueOnce({
      choices: [{ Label: "Streaming · Test", Token: "edition", Playback: false }],
    })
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
