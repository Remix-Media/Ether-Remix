import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  AllDebridRoutes,
  OutboundInternet,
  type OutboundCheck,
} from "../pages/settings/OutboundInternet";
import { api } from "../lib/api";
import type { EtherConfig } from "../lib/types";

afterEach(() => vi.restoreAllMocks());

const outbound = { enabled: true, url: "http://proxy:8888", debrid: true, indexers: true };

describe("saved outbound diagnostics", () => {
  it("tests persisted settings, rejects unsaved changes and drops late results", async () => {
    let persisted = { outbound } as EtherConfig;
    vi.spyOn(api, "getConfig").mockImplementation(async () => persisted);
    vi.spyOn(api, "putSection").mockImplementation(async (_section, value) => {
      persisted = { ...persisted, outbound: value } as EtherConfig;
      return undefined as never;
    });
    let finish!: (value: OutboundCheck) => void;
    const check = vi.spyOn(api, "checkOutbound").mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    render(<OutboundInternet />);
    const button = await screen.findByRole("button", { name: "Test connection" });
    await waitFor(() => expect(button).toBeEnabled());
    fireEvent.click(button);
    expect(check).toHaveBeenCalledWith(undefined);
    fireEvent.change(screen.getByLabelText("Proxy address"), {
      target: { value: "http://new:8888" },
    });
    await act(async () =>
      finish({ proxyEnabled: true, sourceIp: "198.51.100.1", publishedIp: "203.0.113.1" }),
    );
    expect(screen.queryByText(/198.51.100.1/)).not.toBeInTheDocument();
    expect(button).toBeDisabled();
    fireEvent.click(button);
    expect(check).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(button).toBeEnabled());
    check.mockResolvedValueOnce({
      proxyEnabled: true,
      sourceIp: "198.51.100.2",
      publishedIp: "203.0.113.2",
    });
    fireEvent.click(button);
    expect(await screen.findByText(/General probe IP: 198.51.100.2/)).toBeInTheDocument();
    expect(screen.queryByText("Split tunnel working")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("switch", { name: "Send sources through a proxy" }));
    expect(screen.queryByText(/198.51.100.2/)).not.toBeInTheDocument();
  });

  it.each([
    [true, true, true, true, /account proxy takes precedence/],
    [false, true, true, true, /MediaFlow takes precedence/],
    [false, false, true, true, /global proxy for API and streams/],
    [false, false, true, false, /global proxy is not used/],
    [false, false, false, true, /global proxy is disabled/],
  ])(
    "explains account=%s relay=%s global=%s debrid=%s",
    (account, relay, global, debrid, message) => {
      render(
        <AllDebridRoutes
          config={
            {
              outbound: {
                ...outbound,
                enabled: global,
                debrid,
                allDebridMediaFlow: { enabled: relay },
              },
              debrid: {
                providers: [
                  {
                    id: "ad",
                    name: "AD",
                    kind: "alldebrid",
                    enabled: true,
                    proxy: { enabled: account, url: "http://user:private-secret@proxy:8888" },
                  },
                  { id: "off", name: "Disabled account", kind: "alldebrid", enabled: false },
                ],
              },
            } as EtherConfig
          }
        />,
      );
      expect(screen.getByText(message as RegExp)).toBeInTheDocument();
      expect(screen.queryByText(/private-secret|Disabled account/)).not.toBeInTheDocument();
    },
  );
});
