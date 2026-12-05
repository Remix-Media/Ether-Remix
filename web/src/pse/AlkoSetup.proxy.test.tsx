import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { api } from "../lib/api";
import type { DebridProvider } from "../lib/types";
import { AlkoSource, type AlkoDraft, type AlkoTest } from "./AlkoSetup";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("opens the account proxy, keeps what is typed and tests AllDebrid through it", async () => {
  const testDebrid = vi.spyOn(api, "testDebrid").mockResolvedValue({ ok: true, durationMs: 1 });
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(JSON.stringify({ ok: true, message: "" }), { status: 200 })),
  );
  let saved: DebridProvider | undefined;
  function Host() {
    const [account, setAccount] = useState<DebridProvider>({
      id: "a",
      name: "",
      kind: "alldebrid",
      apiKey: "",
      priority: 0,
      enabled: true,
    });
    const [draft, setDraft] = useState<AlkoDraft>({
      url: "http://sfr:8080",
      key: "r",
      keySet: false,
    });
    const [test, setTest] = useState<AlkoTest>();
    saved = account;
    return (
      <AlkoSource
        account={account}
        onAccount={(patch) => setAccount((a) => ({ ...a, ...patch }))}
        draft={draft}
        onDraft={setDraft}
        test={test}
        onTest={setTest}
      />
    );
  }
  render(<Host />);
  fireEvent.change(screen.getByLabelText("AllDebrid API key"), { target: { value: "k" } });
  expect(screen.getByText(/Account proxy · API and playback/).closest("details")).toHaveAttribute(
    "open",
  );
  fireEvent.click(screen.getByRole("switch", { name: "Account proxy · API and playback" }));
  fireEvent.change(screen.getByLabelText("Proxy address"), {
    target: { value: "http://proxy:8888" },
  });
  fireEvent.change(screen.getByLabelText("Proxy username"), { target: { value: "u" } });
  expect(screen.getByText(/Account proxy · API and playback · Custom/)).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: /Test/ }));
  await waitFor(() => expect(testDebrid).toHaveBeenCalled());
  const proxy = { enabled: true, url: "http://proxy:8888", username: "u", password: "" };
  expect(testDebrid.mock.calls[0]![0].proxy).toEqual(proxy);
  expect(saved?.proxy).toEqual(proxy);
  expect(saved?.apiKey).toBe("k");
});
