import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import { calls, renderApp } from "./harness";

it("reactivates a disabled Remix collection without losing its audience", async () => {
  const { fake } = renderApp("/collections/c1", {}, (server) => {
    const collection = server.state.collections.find((item) => item.id === "c1")!;
    collection.enabled = false;
    collection.users = [1];
  });
  fireEvent.click(await screen.findByRole("tab", { name: "Where it shows" }));
  const enabled = await screen.findByRole("switch", { name: "Enabled" });
  expect(enabled).not.toBeChecked();
  fireEvent.click(enabled);
  fireEvent.click(screen.getByRole("button", { name: /^Save changes$/ }));
  await waitFor(() => {
    expect(calls(fake, "PUT", "/collections/c1").at(-1)?.body).toMatchObject({
      enabled: true,
      users: [1],
    });
  });
});
