import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, it, vi } from "vitest";
import { createFakeServer } from "../mock/server";
import Setup, { SETUP_STEP_KEY } from "../pages/Setup";

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  localStorage.clear();
  vi.unstubAllGlobals();
});

it("opens each setup step at the top", async () => {
  localStorage.setItem("ether.locale", "en");
  sessionStorage.setItem(SETUP_STEP_KEY, "1");
  const fake = createFakeServer();
  vi.stubGlobal("fetch", vi.fn(fake.fetch));
  render(
    <MemoryRouter>
      <Setup />
    </MemoryRouter>,
  );
  const heading = await screen.findByRole("heading", { name: "Where will your household watch?" });
  const body = heading.closest(".app-scroll")!;
  body.scrollTop = 400;
  fireEvent.click(screen.getByRole("button", { name: "Back" }));
  await screen.findByRole("heading", { name: "Choose a language" });
  expect(body.scrollTop).toBe(0);
});
