import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { expect, it } from "vitest";
import type { RSSProxy } from "../../lib/contract";
import { RSSProxyFields } from "./RSSProxyFields";
function Form() {
  const [value, setValue] = useState<RSSProxy>({
    mode: "mediaflow",
    url: "ether-sealed:url",
    auth: "ether-sealed:auth",
  });
  return (
    <>
      <RSSProxyFields value={value} onChange={setValue} />
      <output>{JSON.stringify(value)}</output>
    </>
  );
}
it("clears saved authentication when changing the relay and clears settings when disabling", () => {
  render(<Form />);
  fireEvent.change(screen.getByLabelText("Proxy or relay address"), {
    target: { value: "https://relay.example" },
  });
  expect(screen.getByRole("status").textContent).not.toContain("ether-sealed:auth");
  fireEvent.change(screen.getByLabelText("Proxy for this RSS feed"), {
    target: { value: "direct" },
  });
  expect(screen.queryByLabelText("Proxy or relay address")).toBeNull();
  expect(screen.getByRole("status").textContent).toBe('{"mode":"direct"}');
});
