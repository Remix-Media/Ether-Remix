import { Button, Select } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";

export type Requester = { id: number; server: string };
type Option = Requester & { name: string };
const key = (r?: Requester) => (r ? r.server + "/" + r.id : "");
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export function RequesterSelect({
  value,
  onChange,
}: {
  value?: Requester;
  onChange: (value?: Requester) => void;
}) {
  const [users, setUsers] = useState<Option[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  async function load() {
    setBusy(true);
    setError(false);
    try {
      const options = await apiFetch<Option[]>("/pse/requests?requesters");
      setUsers(options);
      setError(!options.length);
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  }
  const label = L("Demandeur Seerr / SeerrNG", "Seerr / SeerrNG requester");
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span>{label}</span>
        <Select
          aria-label={label}
          value={key(value)}
          onChange={(e) => {
            const selected = users.find((u) => key(u) === e.target.value);
            if (selected) onChange({ id: selected.id, server: selected.server });
            else if (!e.target.value) onChange(undefined);
          }}
        >
          <option value="">{L("Tous les titres", "All titles")}</option>
          {value && !users.some((u) => key(u) === key(value)) && (
            <option value={key(value)}>#{value.id}</option>
          )}
          {users.map((u) => (
            <option key={key(u)} value={key(u)}>
              {u.name} #{u.id}
            </option>
          ))}
        </Select>
        <Button
          size="sm"
          variant="outline"
          type="button"
          disabled={busy}
          onClick={() => void load()}
        >
          {L("Charger les demandeurs", "Load requesters")}
        </Button>
      </div>
      <p className="text-xs text-fg-muted">
        {L(
          "Sélectionnez les collections Demandes et filtrez par compte Seerr. Plusieurs bibliothèques peuvent partager le même profil Remix. Si l’import est arrêté, une bibliothèque filtrée reste vide.",
          "Select the Requests collections and filter by Seerr account. Multiple libraries can share one Remix profile. Filtered libraries stay empty while import is off.",
        )}
      </p>
      {error && (
        <p role="alert">
          {L(
            "Vérifiez l’import et la connexion à Seerr.",
            "Check your Seerr import and connection.",
          )}
        </p>
      )}
    </div>
  );
}
