import { render, screen, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { LibnupFields, emptyLibnup } from "./LibnupFields";
import type { DebridProvider } from "../lib/types";
const provider: DebridProvider = {
  id: "libnup",
  name: "",
  kind: "libnup",
  apiKey: "",
  priority: 0,
  enabled: false,
};
describe("Libnup settings", () => {
  it("keeps independent protocols and retention disabled by default", () => {
    const onChange = vi.fn();
    render(<LibnupFields provider={provider} onChange={onChange} saved={false} />);
    expect(screen.getByText(/disabled by default/i)).toBeTruthy();
    expect(emptyLibnup.torrent || emptyLibnup.usenet || emptyLibnup.ddl).toBe(false);
    expect(emptyLibnup.torrentRetention).toBe("keep");
    expect(emptyLibnup.usenetRetention).toBe("keep");
    expect(screen.getByRole("button", { name: /Refresh storage/i })).toBeDisabled();
    fireEvent.click(screen.getByLabelText("BitTorrent / Magnet"));
    expect(onChange).toHaveBeenLastCalledWith({ ...emptyLibnup, torrent: true });
  });
  it("shows account-local availability and the indexer flow", () => {
    render(<LibnupFields provider={provider} onChange={() => {}} saved={false} />);
    expect(screen.getByText(/never a global cache/)).toBeTruthy();
    expect(screen.getByText(/Prowlarr, Jackett and NZBHydra2/)).toBeTruthy();
  });
});
