import { Badge, Button, Checkbox, Input, Select, Spinner, toast } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import { useAsync } from "../lib/hooks";

/**
 * Rangement des catalogues d'Ether dans Nuvio : chaque catalogue publié par
 * l'addon est une rangée de l'accueil ou une tuile d'une collection au nom
 * libre. Ether propose un rangement ; le propriétaire le change ici.
 */

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export type NuvioRow = { type: string; id: string; name: string; collection: string };

const HOME = "home";
const NEW = "new";
const refOf = (r: NuvioRow) => `${r.type}/${r.id}`;
const clean = (name: string) => name.trim().replace(/\s+/g, " ");

function typeLabel(type: string): string {
  if (type === "movie") return L("Films", "Movies");
  if (type === "series") return L("Séries", "Shows");
  return L("Chaînes", "Channels");
}

export function NuvioCollections({ path }: { path: string }) {
  const rows = useAsync((signal) => apiFetch<{ rows: NuvioRow[] }>(path, { signal }), [path]);
  // Places changées ici, pas encore envoyées.
  const [moved, setMoved] = useState<Record<string, string>>({});
  const [selected, setSelected] = useState<string[]>([]);
  const [target, setTarget] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);

  if (!rows.data) {
    return rows.error ? (
      <div role="alert" className="space-y-2 text-sm text-fg-muted">
        <p>{errorMessage(rows.error)}</p>
        <Button onClick={() => void rows.reload()}>{L("Réessayer", "Try again")}</Button>
      </div>
    ) : (
      <Spinner size={18} label={L("Chargement des catalogues", "Loading catalogues")} />
    );
  }

  const list = (rows.data.rows ?? []).map((r) => ({
    ...r,
    collection: moved[refOf(r)] ?? r.collection,
  }));
  const groups = new Map<string, NuvioRow[]>([["", []]]);
  for (const r of list) groups.set(r.collection, [...(groups.get(r.collection) ?? []), r]);
  const names = [...groups.keys()].filter((n) => n !== "");
  const destination = target === HOME ? "" : target === NEW ? clean(name) : target.slice(2);
  const ready = selected.length > 0 && target !== "" && (target !== NEW || destination !== "");

  const move = () => {
    // Même nom, autre casse : la collection existante est reprise.
    const same = names.find((n) => n.toLowerCase() === destination.toLowerCase());
    const place = same ?? destination;
    setMoved((m) => ({ ...m, ...Object.fromEntries(selected.map((ref) => [ref, place])) }));
    setSelected([]);
    setTarget("");
    setName("");
  };

  const toggle = (refs: string[], on: boolean) =>
    setSelected((s) => [...s.filter((ref) => !refs.includes(ref)), ...(on ? refs : [])]);

  const send = async () => {
    setBusy(true);
    try {
      const res = await apiFetch<{ collections: number; folders: number }>(path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ rows: list.filter((r) => refOf(r) in moved) }),
      });
      rows.setData({ rows: list });
      setMoved({});
      toast.success(
        res.collections
          ? L(
              `Collections envoyées à Nuvio : ${res.collections} (tuiles : ${res.folders}).`,
              `Collections sent to Nuvio: ${res.collections} (tiles: ${res.folders}).`,
            )
          : L("Tout reste en rangées dans Nuvio.", "Everything stays as rows in Nuvio."),
      );
    } catch (e) {
      toast.error(L("Envoi des collections impossible", "Could not send the collections"), {
        description: errorMessage(e),
      });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-3">
      <p className="text-sm text-fg-muted">
        {L(
          "Voici tout ce qu'Ether envoie à Nuvio. Cochez des catalogues pour les laisser en rangées ou les ranger dans une collection. L'addon Ether doit être installé dans Nuvio ; vos collections Nuvio personnelles ne sont pas modifiées.",
          "This is everything Ether sends to Nuvio. Tick catalogues to keep them as rows or put them in a collection. The Ether add-on must be installed in Nuvio; your own Nuvio collections are left unchanged.",
        )}
      </p>
      <div className="divide-y divide-border rounded-lg border border-border">
        {[...groups].map(([group, items]) => {
          const title = group || L("Rangées de l'accueil", "Home rows");
          const refs = items.map(refOf);
          const all = refs.length > 0 && refs.every((ref) => selected.includes(ref));
          return (
            <details key={group || HOME} className="px-3 py-2">
              <summary className="cursor-pointer text-sm font-medium text-fg">
                {title} <Badge variant="secondary">{items.length}</Badge>
              </summary>
              <div className="space-y-2 py-2 pl-4">
                {refs.length > 1 ? (
                  <label className="flex items-center gap-2 text-sm text-fg-muted">
                    <Checkbox
                      checked={all}
                      onChange={(e) => toggle(refs, e.currentTarget.checked)}
                    />
                    {L(`Tout cocher : ${title}`, `Tick all: ${title}`)}
                  </label>
                ) : null}
                {items.map((r) => (
                  <label key={refOf(r)} className="flex items-center gap-2 text-sm">
                    <Checkbox
                      checked={selected.includes(refOf(r))}
                      onChange={(e) => toggle([refOf(r)], e.currentTarget.checked)}
                    />
                    <span className="min-w-0 flex-1 break-words">{r.name}</span>
                    <span className="text-xs text-fg-muted">{typeLabel(r.type)}</span>
                  </label>
                ))}
              </div>
            </details>
          );
        })}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Select
          aria-label={L("Destination", "Destination")}
          className="w-full sm:w-56"
          triggerClassName="text-base"
          placeholder={L("Déplacer vers…", "Move to…")}
          disabled={busy || selected.length === 0}
          value={target}
          onChange={(e) => setTarget(e.currentTarget.value)}
        >
          <option value={HOME}>{L("Rangées de l'accueil", "Home rows")}</option>
          {names.map((n) => (
            <option key={n} value={`c:${n}`}>
              {n}
            </option>
          ))}
          <option value={NEW}>{L("Nouvelle collection…", "New collection…")}</option>
        </Select>
        {target === NEW ? (
          <Input
            aria-label={L("Nom de la collection", "Collection name")}
            className="w-full text-base sm:w-56"
            maxLength={60}
            value={name}
            onChange={(e) => setName(e.currentTarget.value)}
          />
        ) : null}
        <Button disabled={busy || !ready} onClick={move}>
          {L(`Déplacer (${selected.length})`, `Move (${selected.length})`)}
        </Button>
      </div>
      <Button disabled={busy} onClick={() => void send()}>
        {L("Enregistrer et envoyer à Nuvio", "Save and send to Nuvio")}
      </Button>
    </div>
  );
}
