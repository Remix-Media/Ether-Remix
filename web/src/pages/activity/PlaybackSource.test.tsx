import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PlaybackSource, playbackSourceText } from "./PlaybackSource";
import { normalizeSessions } from "../../lib/health";
import { combineHistory } from "../../pse/MusicHistory";

it("shows the source and actual debrid together", () => {
  render(<PlaybackSource value={{ sourceIndexer: "Alkodiques", origin: "AllDebrid" }} />);
  expect(screen.getByText("Source : Alkodiques · Debrid : AllDebrid")).toBeInTheDocument();
});
describe("delivery labels", () => {
  it.each(["Usenet", "HTTP", "local", "Audius", "HiFi / TIDAL"])(
    "does not label %s as debrid",
    (origin) => {
      expect(playbackSourceText({ origin })).toBe(`Source : ${origin}`);
    },
  );
  it("keeps unknown sources explicit and accepts music account labels", () => {
    expect(playbackSourceText({})).toBe("Unknown source");
    expect(playbackSourceText({ debrid: "TorBox #1", sourceIndexer: "Indexer" })).toBe(
      "Source : Indexer · Debrid : TorBox #1",
    );
  });
  it("normalizes source provenance from live and music sessions", () => {
    expect(
      normalizeSessions([{ SourceIndexer: "Indexer", Origin: "Real-Debrid" }])[0],
    ).toMatchObject({ sourceIndexer: "Indexer", origin: "Real-Debrid" });
    expect(
      normalizeSessions([{ isMusic: true, sourceIndexer: "Torrent", debrid: "TorBox #2" }])[0],
    ).toMatchObject({ sourceIndexer: "Torrent", debrid: "TorBox #2" });
  });
  it("preserves music provenance in unified history", () => {
    expect(
      combineHistory(
        [],
        [
          {
            id: 1,
            viewerId: 7,
            title: "Song",
            artist: "Artist",
            album: "Album",
            duration: 30,
            playedAt: 100,
            source: "Indexer",
            debrid: "TorBox",
          },
        ],
        [],
      )[0],
    ).toMatchObject({ sourceIndexer: "Indexer", debrid: "TorBox" });
  });
});
