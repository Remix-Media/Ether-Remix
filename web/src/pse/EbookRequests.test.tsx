import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { expect, it, vi, beforeEach } from "vitest";
import { EbookRequests } from "./EbookRequests";

const apiFetch = vi.hoisted(() => vi.fn());
vi.mock("../lib/api", () => ({ apiFetch }));
vi.mock("../i18n", () => ({ getLocale: () => "fr" }));
const book = { title: "Mon livre", author: "Test" };
const click = (s: string) => fireEvent.click(screen.getByText(s));
beforeEach(() => {
  apiFetch.mockReset();
  render(
    <MemoryRouter>
      <EbookRequests />
    </MemoryRouter>,
  );
  click("Demander un ebook avec EbookRequest");
});

it("préremplit le formulaire sans envoi et redemande confirmation après modification", async () => {
  expect(apiFetch).not.toHaveBeenCalled();
  apiFetch
    .mockResolvedValueOnce([book])
    .mockResolvedValueOnce({ revision: "a" })
    .mockResolvedValueOnce({ revision: "b" })
    .mockResolvedValueOnce({ ...book, status: "pending", id: "123" });
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "A & B" } });
  click("Rechercher dans EbookRequest");
  fireEvent.click(await screen.findByText("Mon livre · Test"));
  expect(apiFetch).toHaveBeenCalledWith("/pse/audiobook-tts/ebookrequest/search?q=A%20%26%20B");
  expect(screen.getByLabelText("Auteur du livre")).toHaveValue("Test");
  click("Demander en EPUB");
  await screen.findByText("Confirmer l’envoi");
  fireEvent.change(screen.getByLabelText("Titre du livre"), { target: { value: "Mon livre " } });
  expect(screen.queryByText("Confirmer l’envoi")).toBeNull();
  click("Demander en EPUB");
  await screen.findByText("Confirmer l’envoi");
  expect(apiFetch).toHaveBeenCalledTimes(3);
  click("Confirmer l’envoi");
  expect(await screen.findByText("Demande envoyée · Mon livre · En attente")).toBeTruthy();
  expect(apiFetch).toHaveBeenLastCalledWith("/pse/audiobook-tts/ebookrequest/requests", {
    method: "POST",
    body: JSON.stringify({ ...book, revision: "b" }),
  });
});
it("conserve la saisie manuelle en cas d’erreur et permet de vérifier l’historique", async () => {
  apiFetch
    .mockResolvedValueOnce({ revision: "a" })
    .mockResolvedValueOnce({ revision: "b" })
    .mockRejectedValueOnce(new Error("Envoi non confirmé"))
    .mockResolvedValueOnce([{ ...book, status: "completed", id: "123" }]);
  fireEvent.change(screen.getByLabelText("Titre du livre"), { target: { value: book.title } });
  fireEvent.change(screen.getByLabelText("Auteur du livre"), { target: { value: book.author } });
  click("Demander en EPUB");
  await screen.findByText("Confirmer l’envoi");
  click("Annuler");
  expect(apiFetch).toHaveBeenCalledTimes(1);
  click("Demander en EPUB");
  await screen.findByText("Confirmer l’envoi");
  click("Confirmer l’envoi");
  expect(await screen.findByRole("alert")).toHaveTextContent("Envoi non confirmé");
  expect(screen.getByLabelText("Titre du livre")).toHaveValue(book.title);
  click("Actualiser mes demandes");
  await waitFor(() => expect(screen.getByText("Mon livre · Test · Terminée")).toBeTruthy());
  expect(apiFetch).toHaveBeenCalledTimes(4);
});
