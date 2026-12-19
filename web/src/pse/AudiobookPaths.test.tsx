import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import { AudiobookPaths } from "./AudiobookPaths";
const list = vi.hoisted(() => vi.fn());
vi.mock("../pages/libraries/api", () => ({ librariesApi: { list } }));
vi.mock("../i18n", () => ({ getLocale: () => "fr" }));
vi.mock("./BookAcquisition", () => ({ BookAcquisition: () => <div>ACQUISITION</div> }));
beforeEach(() => {
  list.mockReset();
  list.mockResolvedValue([
    { id: 8, name: "Audio FR", presentations: { mediaClass: "audiobook" } },
    { id: 9, name: "Musique privée", presentations: { mediaClass: "music" } },
  ]);
});
it("streaming-only shows audio libraries and no acquisition or local controls", async () => {
  render(
    <MemoryRouter>
      <AudiobookPaths streaming downloads={false} local={false} />
    </MemoryRouter>,
  );
  expect(await screen.findByRole("link", { name: "Audio FR" })).toHaveAttribute(
    "href",
    "/libraries/8",
  );
  expect(screen.queryByText("Musique privée")).toBeNull();
  expect(screen.queryByText("ACQUISITION")).toBeNull();
  expect(screen.getByText("Mes demandes EbookRequest")).toBeTruthy();
  expect(screen.queryByText("Demander un ebook avec EbookRequest")).toBeNull();
  expect(screen.queryByText("Gérer les dossiers locaux")).toBeNull();
  expect(screen.getByText(/aucun pont automatique/)).toBeTruthy();
});
it("local and download paths work independently of streaming", async () => {
  render(
    <MemoryRouter>
      <AudiobookPaths streaming={false} downloads local />
    </MemoryRouter>,
  );
  await screen.findByRole("link", { name: "Audio FR" });
  expect(screen.getByText("ACQUISITION")).toBeTruthy();
  expect(screen.getByText("Demander un ebook avec EbookRequest")).toBeTruthy();
  expect(screen.getByText("Gérer les dossiers locaux")).toBeTruthy();
  expect(screen.queryByText("Configurer le plugin")).toBeNull();
});
it("reports unavailable library listing instead of claiming no library exists", async () => {
  list.mockRejectedValue(new Error("indisponible"));
  render(
    <MemoryRouter>
      <AudiobookPaths streaming downloads={false} local />
    </MemoryRouter>,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent("indisponible");
  expect(screen.queryByText(/Aucune bibliothèque/)).toBeNull();
});
