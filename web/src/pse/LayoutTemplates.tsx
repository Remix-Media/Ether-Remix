import { Button, Input } from "@braedonsaunders/appkit-ui";
import { useEffect, useState } from "react";
import { Drawer } from "../components/Drawer";
import { getLocale } from "../i18n";
import { ApiError, apiFetch } from "../lib/api";
import { formatDateTime } from "../lib/format";
import { useAsync } from "../lib/hooks";
import { ReadyRows } from "./ReadyRows";

type Part = "home" | "rows" | "libraries" | "collections";
type Template = { id: string; name: string; createdAt: number; parts: Part[] };
type Target = { id: number; name: string };
type Options = { parts: Part[]; viewers: number[]; resetPersonal: boolean };
type Application = { id: string; createdAt: number; name: string; summary: Options };
type Change = {
  part: Part;
  page?: string;
  viewer?: number;
  kind: "added" | "moved" | "hidden" | "unchanged" | "changed";
  name: string;
  detail?: string;
};
type Plan = {
  hasChanges: boolean;
  token: string;
  changes: Change[] | null;
  warnings: string[] | null;
};
type Reference = {
  ref: number;
  kind: "library" | "theme" | "collection";
  name: string;
  type: string;
  state: "found" | "ambiguous" | "absent";
  candidates: { id: string; name: string }[];
  canCreate: boolean;
  scopeRefs?: number[];
};
type Analysis = { name: string; references: Reference[]; warnings: string[]; kids?: boolean };
type GalleryEntry = { id: string; name: string; description: string };
type PortableFile = { name?: string; warnings?: string[] };
type ImportResult = { entry: Template; warnings: string[] };
type Action =
  | { kind: "save"; from?: Template }
  | { kind: "delete"; entry: Template }
  | { kind: "apply"; entry: Template }
  | { kind: "export"; entry: Template }
  | { kind: "import"; gallery?: string };

const endpoint = "/pse/layouts/";
const parts: Part[] = ["home", "rows", "libraries", "collections"];
const personalParts: Part[] = ["home", "rows"];
const L = (fr: string, en: string) => (getLocale() === "fr" ? fr : en);
const partName = (part: Part) =>
  ({
    home: L("Écran d’accueil", "Home screen"),
    rows: L("Rangées des bibliothèques", "Library rows"),
    libraries: L("Disposition des bibliothèques (noms, ordre)", "Library layout (names, order)"),
    collections: L(
      "Présentation des collections (noms, visuels, tri)",
      "Collection presentation (names, artwork, sorting)",
    ),
  })[part];
const pathOf = (entry: Template) => encodeURIComponent(entry.id);
const errorText = (error: unknown) => (error instanceof Error ? error.message : String(error));
const conflict = (error: unknown) => error instanceof ApiError && error.status === 409;
const field = "w-full min-w-0 rounded border border-border bg-surface p-2 text-base";
const box = "space-y-3 rounded-lg border border-border p-3";

function post<T>(path: string, body: object) {
  return apiFetch<T>(endpoint + path, { method: "POST", body: JSON.stringify(body) });
}

// Pare-feu applicatifs : un fichier envoyé en JSON compte des milliers de
// paramètres et se fait refuser. Il part en un seul champ base64.
function postPacked<T>(path: string, body: object) {
  let binary = "";
  for (const byte of new TextEncoder().encode(JSON.stringify(body)))
    binary += String.fromCharCode(byte);
  return post<T>(path, { packed: btoa(binary) });
}

function toggle<T>(values: T[], value: T, enabled: boolean) {
  return enabled ? [...values, value] : values.filter((x) => x !== value);
}

function Check({
  label,
  checked,
  onChange,
  disabled,
}: {
  label: string;
  checked: boolean;
  onChange: (enabled: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <label className="flex items-start gap-2 py-1">
      <input
        type="checkbox"
        className="mt-1 size-4 shrink-0"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span>{label}</span>
    </label>
  );
}

function PartPicker({
  available,
  selected,
  onChange,
  personal = false,
}: {
  available: Part[];
  selected: Part[];
  onChange: (parts: Part[]) => void;
  personal?: boolean;
}) {
  return (
    <fieldset>
      <legend className="font-medium">{L("Éléments", "Parts")}</legend>
      {available.map((part) => {
        const disabled = personal && !personalParts.includes(part);
        return (
          <Check
            key={part}
            label={partName(part)}
            checked={!disabled && selected.includes(part)}
            disabled={disabled}
            onChange={(enabled) => onChange(toggle(selected, part, enabled))}
          />
        );
      })}
    </fieldset>
  );
}

function NameInput({ name, onChange }: { name: string; onChange: (name: string) => void }) {
  return (
    <label className="block space-y-1">
      <span>{L("Nom du modèle", "Template name")}</span>
      <Input
        className="sm:text-base"
        maxLength={80}
        value={name}
        onChange={(e) => onChange(e.target.value)}
      />
    </label>
  );
}

function Warnings({ warnings }: { warnings?: string[] | null }) {
  if (!warnings?.length) return null;
  return (
    <ul className="list-disc space-y-1 rounded bg-warning-subtle py-2 pl-7 pr-2" role="status">
      {warnings.map((warning, index) => (
        <li key={index}>{warning}</li>
      ))}
    </ul>
  );
}

export function LayoutTemplates({ dirty = false, profile }: { dirty?: boolean; profile?: Target }) {
  const [open, setOpen] = useState(false);
  const title = L("Modèles", "Layout templates");
  return (
    <>
      <Button size="sm" variant="outline" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        {title}
      </Button>
      <Drawer open={open} title={title} onClose={() => setOpen(false)}>
        {open && <TemplatePanel dirty={dirty} profile={profile} onClose={() => setOpen(false)} />}
      </Drawer>
    </>
  );
}

function TemplatePanel({
  dirty,
  profile,
  onClose,
}: {
  dirty: boolean;
  profile?: Target;
  onClose: () => void;
}) {
  const entries = useAsync(() => apiFetch<Template[]>(endpoint), []);
  const history = useAsync(() => apiFetch<Application[]>(endpoint + "history"), []);
  const viewers = useAsync(() => apiFetch<Target[]>("/pse/owned/viewers"), []);
  const gallery = useAsync(() => apiFetch<GalleryEntry[]>(endpoint + "gallery"), []);
  const [kid, setKid] = useState(0);
  const [action, setAction] = useState<Action>();
  const [menu, setMenu] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [warnings, setWarnings] = useState<string[]>();
  const targets = viewers.data ?? (profile ? [profile] : []);
  const targetName = (id: number) => targets.find((v) => v.id === id)?.name ?? String(id);
  const choose = (next?: Action) => {
    setAction(next);
    setMenu(undefined);
    setError("");
    setNotice("");
    setWarnings(undefined);
  };
  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await fn();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const saved = (list: Template[], message: string) => {
    entries.setData(list);
    choose();
    setNotice(message);
  };
  const exportFile = (entry: Template) =>
    run(async () => {
      const file = await apiFetch<PortableFile>(
        endpoint + pathOf(entry) + "/export" + (kid ? `?kid=${kid}` : ""),
      );
      const url = URL.createObjectURL(
        new Blob([JSON.stringify(file)], { type: "application/json" }),
      );
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = (file.name ?? "ether-remix-layout").replace(/[\\/:*?"<>|]/g, "-") + ".json";
      anchor.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      setWarnings(file.warnings);
    });
  const undo = (entry: Application) =>
    run(async () => {
      try {
        await post<Application[]>("history/" + encodeURIComponent(entry.id) + "/undo", {});
        window.location.reload();
      } catch (e) {
        if (!conflict(e)) throw e;
        setError(
          L(
            "Annulation impossible. Des éléments ont été modifiés depuis cette application.",
            "Cannot undo. Some items were edited after this application.",
          ) +
            " " +
            errorText(e),
        );
      }
    });
  return (
    <div className="space-y-4 text-sm">
      {dirty && (
        <p role="status">
          {L(
            "Enregistrez ou abandonnez les modifications de cet éditeur pour enregistrer un modèle, l’appliquer ou annuler une application.",
            "Save or discard this editor’s changes to save or apply a template, or to undo an application.",
          )}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button disabled={busy || dirty} onClick={() => choose({ kind: "save" })}>
          {L("+ Enregistrer", "+ Save")}
        </Button>
        <Button variant="outline" disabled={busy} onClick={() => choose({ kind: "import" })}>
          {L("Importer", "Import")}
        </Button>
      </div>
      {Boolean(error || entries.error || history.error || viewers.error) && (
        <p role="alert" className="break-words text-danger">
          {error || errorText(entries.error || history.error || viewers.error)}
        </p>
      )}
      {notice && <p role="status">{notice}</p>}
      <Warnings warnings={warnings} />
      {action && (
        <section className={box}>
          {action.kind === "save" && (
            <SaveForm
              key={action.from?.id ?? "new"}
              from={action.from}
              profile={profile}
              targets={targets}
              disabled={busy || dirty}
              onSave={(body) =>
                void run(async () =>
                  saved(
                    await post<Template[]>("", body),
                    L("Modèle enregistré.", "Template saved."),
                  ),
                )
              }
            />
          )}
          {action.kind === "delete" && (
            <>
              <p>
                {L("Supprimer le modèle", "Delete template")} « {action.entry.name} » ?
              </p>
              <Button
                variant="outline"
                disabled={busy}
                onClick={() =>
                  void run(async () =>
                    saved(
                      await apiFetch<Template[]>(endpoint + pathOf(action.entry), {
                        method: "DELETE",
                      }),
                      L("Modèle supprimé.", "Template deleted."),
                    ),
                  )
                }
              >
                {L("Confirmer la suppression", "Confirm delete")}
              </Button>
            </>
          )}
          {action.kind === "apply" && (
            <ApplyForm
              key={action.entry.id}
              entry={action.entry}
              profile={profile}
              targets={targets}
              disabled={busy || dirty}
              run={run}
            />
          )}
          {action.kind === "export" && (
            <>
              <label className="block space-y-1">
                <span>
                  {L("Lequel de vos profils est celui des enfants ?", "Which profile is for kids?")}
                </span>
                <select
                  className={field}
                  value={kid}
                  onChange={(e) => setKid(Number(e.target.value))}
                >
                  <option value={0}>{L("Aucun", "None")}</option>
                  {targets.map((v) => (
                    <option value={v.id} key={v.id}>
                      {v.name}
                    </option>
                  ))}
                </select>
              </label>
              <p className="text-fg-muted">
                {L(
                  "Ses rangées seront proposées aux enfants de la personne qui importe le modèle. Aucun nom de profil n’est exporté.",
                  "Its rows will be offered to the kids of whoever imports the template. No profile name is exported.",
                )}
              </p>
              <Button disabled={busy} onClick={() => void exportFile(action.entry)}>
                {L("Télécharger", "Download")}
              </Button>
            </>
          )}
          {action.kind === "import" && (
            <ImportForm
              key={action.gallery ?? "file"}
              gallery={action.gallery}
              targets={targets}
              busy={busy}
              run={run}
              onImport={(result) => {
                entries.setData((list) => [result.entry, ...(list ?? [])]);
                choose(
                  result.entry.parts.length ? { kind: "apply", entry: result.entry } : undefined,
                );
                setNotice(L("Modèle importé.", "Template imported."));
                setWarnings(result.warnings);
              }}
            />
          )}
          <Button variant="ghost" disabled={busy} onClick={() => choose()}>
            {L("Fermer cette étape", "Close this step")}
          </Button>
        </section>
      )}
      {entries.data?.length === 0 && <p>{L("Aucun modèle enregistré.", "No saved templates.")}</p>}
      <ul className="space-y-2">
        {entries.data?.map((entry) => (
          <li
            key={entry.id}
            className="flex flex-wrap items-center gap-2 rounded-lg border border-border p-2"
          >
            <span className="mr-auto min-w-0 break-words">{entry.name}</span>
            <Button
              size="sm"
              disabled={busy || dirty || !entry.parts.length}
              onClick={() => choose({ kind: "apply", entry })}
            >
              {L("Appliquer", "Apply")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              aria-expanded={menu === entry.id}
              aria-label={L("Actions du modèle", "Template actions")}
              onClick={() => setMenu(menu === entry.id ? undefined : entry.id)}
            >
              ⋯
            </Button>
            {menu === entry.id && (
              <div className="flex w-full flex-wrap gap-1">
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy || dirty}
                  onClick={() => choose({ kind: "save", from: entry })}
                >
                  {L("Dupliquer", "Duplicate")}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() =>
                    targets.length ? choose({ kind: "export", entry }) : void exportFile(entry)
                  }
                >
                  {L("Exporter", "Export")}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => choose({ kind: "delete", entry })}
                >
                  {L("Supprimer", "Delete")}
                </Button>
              </div>
            )}
          </li>
        ))}
      </ul>
      {!profile && <ReadyRows disabled={busy || dirty} onDone={onClose} />}
      {Boolean(gallery.data?.length) && (
        <section className="space-y-2">
          <h3 className="font-semibold">{L("Modèles prêts à l’emploi", "Ready-made templates")}</h3>
          {gallery.data?.map((preset) => (
            <div
              key={preset.id}
              className="flex flex-wrap items-center gap-2 rounded-lg border border-border p-2"
            >
              <div className="mr-auto min-w-0 flex-1 break-words">
                <p>{preset.name}</p>
                {preset.description && <p className="text-fg-muted">{preset.description}</p>}
              </div>
              <Button
                size="sm"
                disabled={busy || dirty}
                onClick={() => choose({ kind: "import", gallery: preset.id })}
              >
                {L("Installer", "Install")}
              </Button>
            </div>
          ))}
        </section>
      )}
      <section className="space-y-2">
        <h3 className="font-semibold">{L("Historique", "History")}</h3>
        {history.data?.length === 0 && <p>{L("Aucune application.", "No applications yet.")}</p>}
        {history.data?.map((entry) => (
          <div
            className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-2"
            key={entry.id}
          >
            <div className="min-w-0 break-words">
              <p>{entry.name}</p>
              <p className="text-fg-muted">
                {formatDateTime(new Date(entry.createdAt))} ·{" "}
                {entry.summary.viewers?.length
                  ? entry.summary.viewers.map(targetName).join(", ")
                  : L("Tout le monde", "Everyone")}
              </p>
            </div>
            <Button
              size="sm"
              variant="outline"
              disabled={busy || dirty}
              onClick={() => void undo(entry)}
            >
              {L("Annuler", "Undo")}
            </Button>
          </div>
        ))}
      </section>
    </div>
  );
}

function SaveForm({
  from,
  profile,
  targets,
  disabled,
  onSave,
}: {
  from?: Template;
  profile?: Target;
  targets: Target[];
  disabled: boolean;
  onSave: (body: object) => void;
}) {
  const suffix = L(" — copie", " — copy");
  const [name, setName] = useState(from ? from.name.slice(0, 80 - suffix.length) + suffix : "");
  const [viewer, setViewer] = useState(profile?.id ?? 0);
  const [selection, setSelection] = useState<Part[]>(personalParts);
  const selected = viewer ? selection.filter((p) => personalParts.includes(p)) : selection;
  return (
    <>
      <NameInput name={name} onChange={setName} />
      {!from && (
        <>
          <label className="block space-y-1">
            <span>{L("Source", "Source")}</span>
            <select
              className={field}
              value={viewer}
              onChange={(e) => setViewer(Number(e.target.value))}
            >
              <option value={0}>{L("Configuration commune", "Shared configuration")}</option>
              {targets.map((v) => (
                <option value={v.id} key={v.id}>
                  {L("Ce que voit", "As seen by")} {v.name}
                </option>
              ))}
            </select>
          </label>
          <PartPicker
            available={viewer ? personalParts : parts}
            selected={selected}
            onChange={setSelection}
          />
        </>
      )}
      <Button
        disabled={disabled || !name.trim() || (!from && !selected.length)}
        onClick={() => onSave(from ? { name, from: from.id } : { name, parts: selected, viewer })}
      >
        {from
          ? L("Enregistrer la copie", "Save copy")
          : L("Enregistrer le modèle", "Save template")}
      </Button>
    </>
  );
}

function ApplyForm({
  entry,
  profile,
  targets,
  disabled,
  run,
}: {
  entry: Template;
  profile?: Target;
  targets: Target[];
  disabled: boolean;
  run: (fn: () => Promise<void>) => Promise<void>;
}) {
  const [personal, setPersonal] = useState(Boolean(profile));
  const [viewers, setViewers] = useState<number[]>(profile ? [profile.id] : []);
  const [selection, setSelection] = useState(entry.parts);
  const [resetPersonal, setResetPersonal] = useState(false);
  const [plan, setPlan] = useState<Plan>();
  const [replanned, setReplanned] = useState(false);
  const options: Options = {
    parts: personal ? selection.filter((p) => personalParts.includes(p)) : selection,
    viewers: personal ? viewers : [],
    resetPersonal: !personal && resetPersonal,
  };
  const canPlan = Boolean(options.parts.length && (!personal || viewers.length));
  const invalidate = () => {
    setPlan(undefined);
    setReplanned(false);
  };
  const path = pathOf(entry);
  const preview = async () => setPlan(await post<Plan>(path + "/plan", options));
  const apply = () =>
    run(async () => {
      if (!plan) return;
      try {
        await post<Application[]>(path + "/apply", { ...options, token: plan.token });
        window.location.reload();
      } catch (e) {
        if (!conflict(e)) throw e;
        setPlan(undefined);
        setReplanned(true);
        await preview();
      }
    });
  const hasChanges = Boolean(plan?.hasChanges);
  return (
    <>
      <h3 className="break-words font-semibold">
        {L("Appliquer", "Apply")} « {entry.name} »
      </h3>
      <fieldset disabled={disabled} className="space-y-3">
        <fieldset className="space-y-1">
          <legend className="font-medium">{L("Cible", "Target")}</legend>
          {[false, true].map((value) => (
            <label className="flex items-center gap-2 py-1" key={String(value)}>
              <input
                type="radio"
                name="layout-target"
                checked={personal === value}
                onChange={() => {
                  setPersonal(value);
                  invalidate();
                }}
              />
              {value
                ? L("Un ou plusieurs profils", "One or more profiles")
                : L("Tout le monde", "Everyone")}
            </label>
          ))}
          {personal ? (
            targets.map((v) => (
              <Check
                key={v.id}
                label={v.name}
                checked={viewers.includes(v.id)}
                onChange={(enabled) => {
                  setViewers(toggle(viewers, v.id, enabled));
                  invalidate();
                }}
              />
            ))
          ) : (
            <Check
              label={L(
                "Remplacer aussi les personnalisations des profils",
                "Also replace profile customizations",
              )}
              checked={resetPersonal}
              onChange={(enabled) => {
                setResetPersonal(enabled);
                invalidate();
              }}
            />
          )}
        </fieldset>
        <PartPicker
          available={entry.parts}
          selected={selection}
          personal={personal}
          onChange={(next) => {
            setSelection(next);
            invalidate();
          }}
        />
      </fieldset>
      <Button
        variant="outline"
        disabled={disabled || !canPlan}
        onClick={() =>
          void run(async () => {
            invalidate();
            await preview();
          })
        }
      >
        {L("Afficher l’aperçu", "Preview changes")}
      </Button>
      {replanned && (
        <p role="status">
          {L(
            "La configuration a changé. Vérifiez le nouvel aperçu avant d’appliquer.",
            "The configuration changed. Review the refreshed preview before applying.",
          )}
        </p>
      )}
      {plan && (
        <>
          {personal && (
            <p>{L("Aucun autre profil n’est modifié.", "No other profile is modified.")}</p>
          )}
          <Warnings warnings={plan.warnings} />
          <Preview plan={plan} targets={targets} />
          {!hasChanges && <p role="status">{L("Rien à changer.", "Nothing to change.")}</p>}
          <Button disabled={disabled || !hasChanges} onClick={() => void apply()}>
            {L("Appliquer les changements", "Apply changes")}
          </Button>
        </>
      )}
    </>
  );
}

function Preview({ plan, targets }: { plan: Plan; targets: Target[] }) {
  const groups = new Map<string, { heading: string; changes: Change[] }>();
  for (const change of plan.changes ?? []) {
    const page = change.page || partName(change.part);
    const viewer =
      change.viewer && (targets.find((v) => v.id === change.viewer)?.name ?? change.viewer);
    const key = JSON.stringify([change.part, change.page, change.viewer]);
    if (!groups.has(key))
      groups.set(key, { heading: viewer ? `${page} · ${viewer}` : page, changes: [] });
    groups.get(key)!.changes.push(change);
  }
  const labels = {
    added: L("+ Ajoutée", "+ Added"),
    moved: L("↕ Déplacée", "↕ Moved"),
    hidden: L("− Masquée", "− Hidden"),
    unchanged: L("= Inchangée", "= Unchanged"),
    changed: L("Modifiée", "Changed"),
  };
  const line = (c: Change, i: number) => (
    <li key={i} className="break-words">
      {labels[c.kind]} · {c.name}
      {c.detail && ` · ${c.detail}`}
    </li>
  );
  return [...groups].map(([key, { heading, changes }]) => {
    const unchanged = changes.filter((c) => c.kind === "unchanged");
    return (
      <section key={key} className="space-y-1 border-t border-border pt-2">
        <h4 className="break-words font-medium">{heading}</h4>
        <ul>{changes.filter((c) => c.kind !== "unchanged").map(line)}</ul>
        {unchanged.length > 0 && (
          <details>
            <summary className="cursor-pointer">
              {L("Inchangées", "Unchanged")} ({unchanged.length})
            </summary>
            <ul>{unchanged.map(line)}</ul>
          </details>
        )}
      </section>
    );
  });
}

function ImportForm({
  gallery,
  targets,
  busy,
  run,
  onImport,
}: {
  gallery?: string;
  targets: Target[];
  busy: boolean;
  run: (fn: () => Promise<void>) => Promise<void>;
  onImport: (result: ImportResult) => void;
}) {
  const [file, setFile] = useState<PortableFile>();
  const [analysis, setAnalysis] = useState<Analysis>();
  const [name, setName] = useState("");
  const [choices, setChoices] = useState<Record<number, string>>({});
  const [kid, setKid] = useState(0);
  const missingScope = (ref: Reference) =>
    ref.scopeRefs?.some((id) => !choices[id] || choices[id] === "skip") ?? false;
  const select = (picked?: File) => {
    setFile(undefined);
    setAnalysis(undefined);
    if (!picked) return;
    load(async () => {
      if (picked.size > 1024 * 1024)
        throw new Error(L("Le fichier dépasse 1 Mo.", "The file exceeds 1 MB."));
      return JSON.parse(await picked.text()) as PortableFile;
    });
  };
  useEffect(() => {
    if (gallery)
      load(() => apiFetch<PortableFile>(endpoint + "gallery/file/" + encodeURIComponent(gallery)));
  }, [gallery]);
  const load = (read: () => Promise<PortableFile>) => {
    void run(async () => {
      const parsed = await read();
      const next = await postPacked<Analysis>("import/analyze", parsed);
      setName(next.name);
      setChoices(
        Object.fromEntries(
          next.references.map((r) => [
            r.ref,
            r.state === "found"
              ? (r.candidates[0]?.id ?? "")
              : r.canCreate
                ? "create"
                : r.state === "absent"
                  ? "skip"
                  : "",
          ]),
        ),
      );
      setFile(parsed);
      setAnalysis(next);
    });
  };
  const found = analysis?.references.filter((r) => r.state === "found") ?? [];
  const referenceRow = (r: Reference) => (
    <div key={r.ref} className="space-y-1 border-t border-border pt-2">
      <p className="break-words">
        {r.state === "found"
          ? L("✓ Trouvé", "✓ Found")
          : r.state === "ambiguous"
            ? L("? Ambigu", "? Ambiguous")
            : L("✗ Absent", "✗ Missing")}{" "}
        · {r.name}
        {" · "}
        {
          {
            library: L("Bibliothèque", "Library"),
            theme: L("Bibliothèque à thème", "Theme library"),
            collection: L("Collection", "Collection"),
          }[r.kind]
        }
        {r.type && ` · ${r.type}`}
      </p>
      {r.state === "absent" ? (
        r.canCreate ? (
          <Check
            label={
              r.kind === "library"
                ? L("Créer la bibliothèque", "Create library")
                : L("Recréer la collection", "Recreate collection")
            }
            checked={choices[r.ref] === "create" && !missingScope(r)}
            disabled={missingScope(r)}
            onChange={(enabled) => setChoices({ ...choices, [r.ref]: enabled ? "create" : "skip" })}
          />
        ) : (
          <p>{L("Ignorer", "Skip")}</p>
        )
      ) : (
        <select
          aria-label={r.name}
          className={field}
          value={choices[r.ref]}
          onChange={(e) => setChoices({ ...choices, [r.ref]: e.target.value })}
        >
          <option value="" disabled>
            {L("Choisir une correspondance", "Choose a match")}
          </option>
          {r.candidates.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
              {r.state === "ambiguous" && ` (#${c.id})`}
            </option>
          ))}
          <option value="skip">{L("Ignorer", "Skip")}</option>
        </select>
      )}
    </div>
  );
  return (
    <>
      {!gallery && (
        <label className="block space-y-1">
          <span>{L("Fichier du modèle (.json)", "Template file (.json)")}</span>
          <input
            type="file"
            accept=".json,application/json"
            className={field}
            disabled={busy}
            onChange={(e) => select(e.target.files?.[0])}
          />
        </label>
      )}
      {analysis && (
        <>
          {analysis.kids && (
            <label className="block space-y-1">
              <span className="font-medium">
                {L("Lequel de vos profils est celui des enfants ?", "Which profile is for kids?")}
              </span>
              <select
                className={field}
                value={kid}
                onChange={(e) => setKid(Number(e.target.value))}
              >
                <option value={0}>
                  {L("Aucun (sans les rangées enfants)", "None (without the kids rows)")}
                </option>
                {targets.map((v) => (
                  <option value={v.id} key={v.id}>
                    {v.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          <Warnings warnings={analysis.warnings} />
          {analysis.references.filter((r) => r.state !== "found").map(referenceRow)}
          {found.length > 0 && (
            <details className="border-t border-border pt-2">
              <summary className="cursor-pointer">
                {found.length === 1
                  ? L("✓ 1 élément déjà présent", "✓ 1 item already present")
                  : L(
                      `✓ ${found.length} éléments déjà présents`,
                      `✓ ${found.length} items already present`,
                    )}
              </summary>
              <div className="space-y-3 pt-2">{found.map(referenceRow)}</div>
            </details>
          )}
          <NameInput name={name} onChange={setName} />
          <Button
            disabled={busy || !name.trim() || Object.values(choices).includes("")}
            onClick={() =>
              void run(async () => {
                const resolvedChoices = { ...choices };
                for (const ref of analysis.references) {
                  if (resolvedChoices[ref.ref] === "create" && missingScope(ref)) {
                    resolvedChoices[ref.ref] = "skip";
                  }
                }
                onImport(
                  await postPacked<ImportResult>("import", {
                    file,
                    name,
                    choices: resolvedChoices,
                    ...(kid ? { kid } : {}),
                  }),
                );
              })
            }
          >
            {L("Importer le modèle", "Import template")}
          </Button>
        </>
      )}
    </>
  );
}
