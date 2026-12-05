import { Button, Checkbox, Select, confirmDialog, toast } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import { levelOptions, type TargetKind } from "./priorityLevels";

/** Actions sur plusieurs collections ou bibliothèques cochées. */

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export type BulkTarget = { kind: TargetKind; id: string; name: string };

export const targetKey = (t: { kind: TargetKind; id: string }) => `${t.kind}:${t.id}`;

export function BulkActions<T extends BulkTarget>({
  targets,
  checked,
  setChecked,
  isOff,
  refresh,
  onDone,
  disabled,
  onBusy,
}: {
  /** Toutes les cibles de la liste, y compris celles non affichées. */
  targets: T[];
  checked: Set<string>;
  setChecked: (next: Set<string>) => void;
  isOff: (t: T) => boolean;
  refresh: (selected: T[]) => Promise<void>;
  onDone: () => void;
  disabled?: boolean;
  /** Bloque les boutons des lignes pendant une action groupée. */
  onBusy: (busy: boolean) => void;
}) {
  const [busy, setBusy] = useState(false);
  // Seules les cibles encore listées (filtre compris) sont concernées.
  const selected = targets.filter((t) => checked.has(targetKey(t)));
  const all = targets.length > 0 && selected.length === targets.length;
  const n = selected.length;
  const idle = disabled || busy || n === 0;

  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    onBusy(true);
    try {
      const done = await action();
      if (done) toast.success(done);
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      // Une action interrompue a pu s'appliquer en partie.
      onDone();
      setBusy(false);
      onBusy(false);
    }
  };
  const send = <R,>(path: string, method: string, list: T[], extra: object = {}) =>
    apiFetch<R>("/pse/themes/" + path, {
      method,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ targets: list.map(({ kind, id }) => ({ kind, id })), ...extra }),
    });
  const confirm = (title: string, message: string, confirmLabel: string) =>
    confirmDialog({ title, message, confirmLabel, cancelLabel: L("Annuler", "Cancel") });

  const setOff = (off: boolean) =>
    run(async () => {
      if (
        off &&
        !(await confirm(
          L(`Désactiver la recherche (${n}) ?`, `Disable search (${n})?`),
          L(
            "L’indexeur ne cherchera plus aucun titre de la sélection, y compris ceux présents aussi ailleurs. Ils restent affichés, la lecture et la recherche d’un spectateur restent actives, et les imports ne changent pas.",
            "The indexer will no longer search any title of the selection, including those also found elsewhere. They stay visible, playback and viewer searches still run and imports are unchanged.",
          ),
          L("Désactiver", "Disable"),
        ))
      )
        return "";
      await send("priority/off", "PUT", selected, { off });
      return off
        ? L(`Recherche désactivée (${n})`, `Search disabled (${n})`)
        : L(`Recherche activée (${n})`, `Search enabled (${n})`);
    });
  const setLevel = (level: number) =>
    run(async () => {
      await send("priority", "PUT", selected, { level });
      return L(`Priorité enregistrée (${n})`, `Priority saved (${n})`);
    });
  const searchNow = () =>
    run(async () => {
      const on = selected.filter((t) => !isOff(t));
      if (!on.length)
        return L(
          "La recherche est désactivée sur toute la sélection.",
          "Search is disabled on the whole selection.",
        );
      const res = await send<{ queued: number }>("priority/search", "POST", on);
      return L(`${res.queued} titre(s) en tête de file`, `${res.queued} title(s) queued first`);
    });
  const refreshAll = () =>
    run(async () => {
      if (
        !(await confirm(
          L(`Actualiser la sélection (${n}) ?`, `Refresh the selection (${n})?`),
          L(
            "Le contenu est reconstruit l’un après l’autre, ce qui peut interroger les services externes.",
            "Content is rebuilt one at a time, which may query external services.",
          ),
          L("Actualiser", "Refresh"),
        ))
      )
        return "";
      await refresh(selected);
      return L(`Actualisation lancée (${n})`, `Refresh started (${n})`);
    });

  return (
    <div className="flex flex-wrap items-center gap-2">
      <label className="flex items-center gap-2 text-sm">
        <Checkbox
          checked={all}
          disabled={disabled || busy || !targets.length}
          onChange={(e) =>
            setChecked(e.currentTarget.checked ? new Set(targets.map(targetKey)) : new Set())
          }
        />
        {L(`Tout sélectionner (${targets.length})`, `Select all (${targets.length})`)}
      </label>
      <span className="text-xs text-fg-muted" role="status">
        {L(`${n} sélectionné(s)`, `${n} selected`)}
      </span>
      <Button size="sm" variant="outline" disabled={idle} onClick={() => void setOff(true)}>
        {L("Désactiver la sélection", "Disable selection")}
      </Button>
      <Button size="sm" variant="outline" disabled={idle} onClick={() => void setOff(false)}>
        {L("Activer la sélection", "Enable selection")}
      </Button>
      <Select
        className="h-9 w-72 max-w-full text-sm"
        aria-label={L("Priorité de la sélection", "Selection priority")}
        value=""
        disabled={idle}
        onChange={(e) => {
          if (e.target.value !== "") void setLevel(Number(e.target.value));
        }}
      >
        <option value="">{L("Priorité de la sélection…", "Selection priority…")}</option>
        {levelOptions().map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </Select>
      <Button size="sm" disabled={idle} onClick={() => void searchNow()}>
        {L("Chercher la sélection", "Search selection")}
      </Button>
      <Button size="sm" variant="outline" disabled={idle} onClick={() => void refreshAll()}>
        {L("Actualiser la sélection", "Refresh selection")}
      </Button>
    </div>
  );
}
