import { Button } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { getLocale } from "../i18n";
import { api } from "../lib/api";
import { designerAddCollectionHref } from "../lib/recommendations";
import { normalizeSpec } from "../lib/rules";
import rows from "./readyRows.json";

const L = (fr: string, en: string) => (getLocale() === "fr" ? fr : en);
const text = (value: { fr: string; en: string }) => L(value.fr, value.en);
// Clé d'un film dans Ether (core.MovieKey) : identique sur tous les serveurs.
const movieKey = (tmdbId: number) => String(1_000_000_000_000_000 + tmdbId);

/** Rangées proposées par le projet : la collection est créée, l'emplacement se choisit dans l'éditeur. */
export function ReadyRows({ disabled, onDone }: { disabled: boolean; onDone: () => void }) {
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const add = async (row: (typeof rows)[number]) => {
    setBusy(true);
    setError("");
    try {
      const collection =
        (await api.collections()).find((item) => item.templateId === row.id) ??
        (await api.createCollection(
          normalizeSpec({
            name: text(row.name),
            description: text(row.description),
            templateId: row.id,
            mediaType: "movie",
            sources: [{ kind: "titles", keys: row.tmdbIds.map(movieKey) }],
            sort: "source",
            sortDesc: false,
            limit: 0,
          }),
        ));
      onDone();
      navigate(designerAddCollectionHref("home", collection.id!) + "&editing=everyone");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  };
  return (
    <section className="space-y-2">
      <h3 className="font-semibold">{L("Rangées à ajouter", "Rows to add")}</h3>
      <p className="text-fg-muted">
        {L(
          "Ajoute une rangée à l’accueil sans toucher aux autres. Vous choisissez son emplacement et son public, puis vous enregistrez.",
          "Adds one row to the home screen and leaves the others alone. Choose its position and audience, then save.",
        )}
      </p>
      {error && (
        <p role="alert" className="break-words text-danger">
          {error}
        </p>
      )}
      {rows.map((row) => (
        <div
          key={row.id}
          className="flex flex-wrap items-center gap-2 rounded-lg border border-border p-2"
        >
          <div className="mr-auto min-w-0 flex-1 break-words">
            <p>{text(row.name)}</p>
            <p className="text-fg-muted">{text(row.description)}</p>
          </div>
          <Button size="sm" disabled={busy || disabled} onClick={() => void add(row)}>
            {L("Ajouter", "Add")}
          </Button>
        </div>
      ))}
    </section>
  );
}
