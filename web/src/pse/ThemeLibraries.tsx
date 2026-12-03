import {
  ThemeVisibility,
  validThemeVisibility,
  type ThemeVisibilityPolicy,
} from "./ThemeVisibility";
import { Badge, Button, Input, Select, toast } from "@braedonsaunders/appkit-ui";
import { SettingsSection } from "../components/CollapsibleSections";
import { ArrowDown, ArrowUp, Plus, Trash2, X } from "lucide-react";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { LayoutTemplates } from "./LayoutTemplates";
import { PseAddonCatalogImport } from "./AddonCatalogImport";

/**
 * Bibliothèques à thème (internal/pse/themes, api.go) : des bibliothèques
 * Plex supplémentaires dont chaque rangée est une collection d'Ether.
 */

type Kind = "movie" | "show" | "mixed";

export interface ThemeLibrary {
  contentMode?: "collections" | "alko";
  visibility?: ThemeVisibilityPolicy;
  users?: "all" | number[];
  id: number;
  preset?: string;
  name: string;
  type: Kind;
  collections: string[];
  position: number;
  section: number;
  showSection?: number;
  allLanguages?: boolean;
}

export interface ThemeCollection {
  id: string;
  name: string;
  mediaType: string;
  items: number;
  builtIn: boolean;
}

interface Preset {
  id: string;
  name: string;
  type: Kind;
  summary: string;
  rows: string[];
  allLanguages?: boolean;
}

interface LibrarySource {
  id: string;
  name: string;
  kind: string;
  collection?: string;
}

export interface ThemeData {
  alkoEnabled?: boolean;
  sources?: LibrarySource[];
  libraries: ThemeLibrary[];
  collections: ThemeCollection[];
  presets: Preset[];
  max: number;
  exceptions?: string[];
  maxExceptions?: number;
  warnings?: string[];
}

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const ENDPOINT = "/pse/themes/";
const kindLabel = (k: Kind) =>
  k === "show"
    ? L("Séries", "Shows")
    : k === "mixed"
      ? L("Films & séries", "Movies & shows")
      : L("Films", "Movies");

const fits = (c: ThemeCollection, type: Kind) =>
  type === "mixed" || c.mediaType === type || c.mediaType === "mixed";

/** Collections proposées pour une bibliothèque d'un type. */
export function collectionsFor(all: ThemeCollection[], type: Kind, taken: string[]) {
  return all.filter((c) => fits(c, type) && !taken.includes(c.id));
}

const mixedHint = () =>
  L(
    "Dans Plex, une bibliothèque Films & séries apparaît en deux parties : « Nom · Films » et « Nom · Séries ».",
    "In Plex, a Movies & shows library shows up in two parts: “Name · Films” and “Name · Séries”.",
  );

interface Draft {
  contentMode?: "collections" | "alko";
  visibility?: ThemeVisibilityPolicy;
  sourceIds?: string[];
  users?: "all" | number[];
  name: string;
  type: Kind;
  collections: string[];
  allLanguages?: boolean;
}

function Editor({
  draft,
  setDraft,
  collections,
  sources = [],
  viewers = [],
  alkoEnabled = false,
}: {
  alkoEnabled?: boolean;
  draft: Draft;
  setDraft: (d: Draft) => void;
  collections: ThemeCollection[];
  sources?: LibrarySource[];
  viewers?: { id: number; name: string }[];
}) {
  const byId = new Map(collections.map((c) => [c.id, c]));
  const choices = collectionsFor(collections, draft.type, draft.collections);
  return (
    <div className="space-y-2">
      <label className="flex flex-wrap items-center gap-2 text-sm">
        {L("Contenu de la bibliothèque", "Library content")}
        <Select
          aria-label={L("Contenu de la bibliothèque", "Library content")}
          value={draft.contentMode ?? "collections"}
          onChange={(e) =>
            setDraft({ ...draft, contentMode: e.target.value as "collections" | "alko" })
          }
        >
          <option value="collections">{L("Titres des collections", "Collection titles")}</option>
          <option value="alko">
            {L("Catalogue Alkodiques intégral", "Full Alkodiques catalogue")}
          </option>
        </Select>
      </label>
      {draft.contentMode === "alko" && (
        <p className="text-xs text-fg-muted">
          {L(
            "Tous les titres Alkodiques reconnus localement, sans plafond de 5 000 titres. Les collections ci-dessous servent uniquement aux recommandations et sont facultatives. Les règles de visibilité, de langue et le contrôle parental restent appliqués. Une série peut n’avoir qu’un épisode disponible.",
            "All locally recognized Alkodiques titles, without the 5,000-title cap. The collections below are optional and used only for recommendations. Visibility rules, language settings and parental controls still apply. A show may have only one available episode.",
          )}
          {!alkoEnabled &&
            " " +
              L(
                "La bibliothèque reste vide tant que la source Alkodiques est inactive.",
                "The library stays empty while the Alkodiques source is disabled.",
              )}
        </p>
      )}
      <ThemeVisibility
        alkoEnabled={alkoEnabled}
        contentMode={draft.contentMode}
        policy={draft.visibility}
        onChange={(visibility) => setDraft({ ...draft, visibility })}
        collections={draft.collections}
        type={draft.type}
      />
      <div className="flex flex-wrap gap-2">
        <Input
          className="h-9 w-56"
          aria-label={L("Nom de la bibliothèque", "Library name")}
          placeholder={L("Nom (ex. Concerts)", "Name (e.g. Concerts)")}
          value={draft.name}
          maxLength={60}
          onChange={(e) => setDraft({ ...draft, name: e.target.value })}
        />
        <Select
          className="h-9 w-40 text-sm"
          aria-label={L("Type", "Type")}
          value={draft.type}
          onChange={(e) => {
            const type = e.target.value as Kind;
            // Les rangées qui ne conviennent plus au type sont retirées.
            const keep = draft.collections.filter((id) => {
              const c = byId.get(id);
              return !c || fits(c, type);
            });
            setDraft({ ...draft, type, collections: keep });
          }}
        >
          <option value="movie">{kindLabel("movie")}</option>
          <option value="show">{kindLabel("show")}</option>
          <option value="mixed">{kindLabel("mixed")}</option>
        </Select>
      </div>
      {draft.type === "mixed" ? <p className="text-xs text-fg-muted">{mixedHint()}</p> : null}
      <label className="flex items-start gap-2 text-xs text-fg-muted">
        <input
          type="checkbox"
          className="mt-0.5 size-4 accent-primary"
          checked={!!draft.allLanguages}
          onChange={(e) => setDraft({ ...draft, allLanguages: e.currentTarget.checked })}
        />
        <span>
          <span className="font-medium text-fg">{L("Toutes langues", "Any language")}</span>
          {" — "}
          {L(
            "ses titres ignorent le filtre de langue du catalogue (VO, VOSTFR…), dans cette bibliothèque seulement : sans VF, ils n'apparaissent pas dans Films et Séries. Adapté aux animés, concerts et spectacles.",
            "its titles skip the catalogue's language filter (original, subtitled…) in this library only: without a French version they do not show in Movies and Shows. Suitable for anime, concerts and shows.",
          )}
        </span>
      </label>
      <fieldset className="space-y-2 rounded border border-border p-3">
        <legend className="text-sm font-medium">
          {L("Accès à la bibliothèque", "Library access")}
        </legend>
        <Select
          aria-label={L("Partager la bibliothèque", "Share library")}
          value={draft.users === undefined || draft.users === "all" ? "all" : "selected"}
          onChange={(e) => setDraft({ ...draft, users: e.target.value === "all" ? "all" : [] })}
        >
          <option value="all">{L("Tous les utilisateurs", "All users")}</option>
          <option value="selected">{L("Utilisateurs sélectionnés", "Selected users")}</option>
        </Select>
        {Array.isArray(draft.users) && (
          <div className="flex flex-wrap gap-3">
            {viewers.map((viewer) => (
              <label key={viewer.id} className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={Array.isArray(draft.users) && draft.users.includes(viewer.id)}
                  onChange={(e) => {
                    const ids = Array.isArray(draft.users) ? draft.users : [];
                    setDraft({
                      ...draft,
                      users: e.target.checked
                        ? [...ids, viewer.id]
                        : ids.filter((id) => id !== viewer.id),
                    });
                  }}
                />
                {viewer.name}
              </label>
            ))}
          </div>
        )}
        <p className="text-xs text-fg-muted">
          {L(
            "Chaque utilisateur voit uniquement les contenus autorisés. Partager cette bibliothèque ne partage pas les dossiers privés. La lecture conserve vos priorités et les sources autorisées de chaque utilisateur.",
            "Each user sees only authorized content. Sharing this library does not share private folders. Playback keeps your priorities and each user's authorized sources.",
          )}
        </p>
      </fieldset>
      {sources.length > 0 && (
        <fieldset className="space-y-2 rounded border border-border p-3">
          <legend className="text-sm font-medium">{L("Ajouter des sources", "Add sources")}</legend>
          <p className="text-xs text-fg-muted">
            {L(
              "Choisissez un ou plusieurs dossiers ou sources indexées. Vous pouvez aussi ajouter des collections ci-dessous. Les sources en ligne utilisent les résultats déjà indexés, sans téléchargement ; une source pas encore indexée peut être vide.",
              "Choose one or more folders or indexed sources. You can also add collections below. Online sources use existing indexed results without downloading; a source not yet indexed may be empty.",
            )}
          </p>
          <div className="flex flex-wrap gap-3">
            {sources
              .filter(
                (source) => !source.collection || !draft.collections.includes(source.collection),
              )
              .map((source) => (
                <label key={source.id} className="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={(draft.sourceIds ?? []).includes(source.id)}
                    onChange={(e) =>
                      setDraft({
                        ...draft,
                        sourceIds: e.target.checked
                          ? [...(draft.sourceIds ?? []), source.id]
                          : (draft.sourceIds ?? []).filter((id) => id !== source.id),
                      })
                    }
                  />
                  {source.name} ·{" "}
                  {source.kind === "local"
                    ? L("Dossier local", "Local folder")
                    : L("Source indexée", "Indexed source")}
                </label>
              ))}
          </div>
        </fieldset>
      )}
      {draft.collections.length ? (
        <ol className="flex flex-wrap gap-1.5">
          {draft.collections.map((id, i) => (
            <li key={id}>
              <Badge variant="outline" className="gap-1">
                {i + 1}. {byId.get(id)?.name ?? `#${id}`}
                {draft.type === "mixed" && byId.get(id) && byId.get(id)!.mediaType !== "mixed" ? (
                  <span className="text-fg-muted">
                    · {kindLabel(byId.get(id)!.mediaType as Kind)}
                  </span>
                ) : null}
                <button
                  type="button"
                  className="text-fg-muted hover:text-fg"
                  aria-label={L(
                    `Retirer ${byId.get(id)?.name ?? id}`,
                    `Remove ${byId.get(id)?.name ?? id}`,
                  )}
                  onClick={() =>
                    setDraft({ ...draft, collections: draft.collections.filter((x) => x !== id) })
                  }
                >
                  <X size={12} aria-hidden />
                </button>
              </Badge>
            </li>
          ))}
        </ol>
      ) : (
        <p className="text-xs text-fg-muted">
          {draft.contentMode === "alko"
            ? L(
                "Aucune recommandation : le catalogue intégral reste accessible.",
                "No recommendations: the full catalogue remains available.",
              )
            : L("Aucune rangée : ajoutez une collection.", "No rows yet: add a collection.")}
        </p>
      )}
      <Select
        className="h-9 w-full max-w-md text-sm"
        aria-label={L("Ajouter une collection", "Add a collection")}
        value=""
        onChange={(e) => {
          if (e.target.value)
            setDraft({ ...draft, collections: [...draft.collections, e.target.value] });
        }}
      >
        <option value="">
          {L("+ Ajouter une collection en rangée…", "+ Add a collection as a row…")}
        </option>
        {choices.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
            {draft.type === "mixed" && c.mediaType !== "mixed"
              ? ` · ${kindLabel(c.mediaType as Kind)}`
              : ""}{" "}
            ({c.items})
          </option>
        ))}
      </Select>
    </div>
  );
}

export function ThemeLibraries({
  preset,
  mediaType,
  exceptionsOnly = false,
}: { preset?: string; mediaType?: "movie" | "show"; exceptionsOnly?: boolean } = {}) {
  const viewerDoc = useAsync(
    () => apiFetch<{ id: number; name: string }[]>("/pse/owned/viewers"),
    [],
  );
  const viewers = Array.isArray(viewerDoc.data) ? viewerDoc.data : [];
  const doc = useAsync(() => apiFetch<ThemeData>(ENDPOINT), []);
  const [data, setData] = useState<ThemeData | null>(null);
  const [edits, setEdits] = useState<Record<number, Draft>>({});
  const [creating, setCreating] = useState<Draft>({
    name: preset === "anime" ? "Animes" : "",
    type: preset ? "mixed" : (mediaType ?? "movie"),
    collections: [],
  });
  const [busy, setBusy] = useState(false);
  const current = data ?? doc.data ?? null;
  if (!current) return null;

  const send = async (path: string, method: string, body: object | null, ok: string) => {
    setBusy(true);
    try {
      const next = await apiFetch<ThemeData>(ENDPOINT + path, {
        method,
        headers: body ? { "Content-Type": "application/json" } : undefined,
        body: body ? JSON.stringify(body) : undefined,
      });
      setData(next);
      if (next.warnings?.length) toast.warning(next.warnings.join(" · "));
      else toast.success(ok);
      return true;
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
      return false;
    } finally {
      setBusy(false);
    }
  };

  if (exceptionsOnly)
    return (
      <SettingsSection
        title={L("Exceptions de langue par collection", "Language exceptions by collection")}
      >
        <LanguageExceptions
          current={current}
          busy={busy}
          save={(ids) =>
            send(
              "exceptions",
              "PUT",
              { collections: ids },
              L("Exceptions de langue enregistrées", "Language exceptions saved"),
            )
          }
        />
      </SettingsSection>
    );
  const full = current.libraries.length >= current.max;
  const libraries = current.libraries.filter(
    (l) =>
      (!mediaType || l.type === mediaType || l.type === "mixed") &&
      (!preset ||
        l.preset === preset ||
        (!l.preset && preset === "anime" && /^(anime|animes)$/i.test(l.name))),
  );

  return (
    <div id="pse-themes">
      <LayoutTemplates
        dirty={Object.keys(edits).some((id) => {
          const lib = current.libraries.find((l) => l.id === Number(id));
          const d = edits[Number(id)];
          return (
            !!d &&
            (!lib ||
              d.name !== lib.name ||
              d.type !== lib.type ||
              (d.contentMode ?? "collections") !== (lib.contentMode ?? "collections") ||
              JSON.stringify(d.collections) !== JSON.stringify(lib.collections) ||
              JSON.stringify(d.users ?? "all") !== JSON.stringify(lib.users ?? "all") ||
              !!d.sourceIds?.length)
          );
        })}
      />
      <SettingsSection
        title={
          preset === "anime"
            ? L("Bibliothèques et collections Animes", "Anime libraries and collections")
            : L("Bibliothèques", "Libraries")
        }
        description={
          preset === "anime"
            ? L(
                "Films et séries d’animation japonaise, classés par popularité et par note. Les collections se mettent à jour automatiquement ; personnalisez leurs rangées ou ajoutez vos listes AniList, MDBList, Trakt et catalogues Stremio.",
                "Japanese animated movies and series, sorted by popularity and rating. Collections refresh automatically; customize their rows or add AniList, MDBList, Trakt lists and Stremio catalogs.",
              )
            : L(
                "Des bibliothèques Plex en plus de Films et Séries (Services, Studios & labels, Animes, Concerts…). Chaque rangée est une collection d'Ether : MDBList, Trakt, catalogue d'addon Stremio, service de streaming, studio… L'onglet Bibliothèque regroupe leurs titres, ou le catalogue Alkodiques intégral selon le mode choisi. Seuls les titres disponibles selon vos réglages VF apparaissent, les plus récents d'abord. Rien n'est téléchargé.",
                "Plex libraries on top of Movies and Shows (Services, Studios & labels, Anime, Concerts…). Each row is an Ether collection: MDBList, Trakt, Stremio add-on catalog, streaming service, studio… The Library tab gathers their titles, or the full Alkodiques catalogue depending on the selected mode. Only titles available under your French settings show up, newest first. Nothing is downloaded.",
              )
        }
      >
        <div className="space-y-4 px-4 py-4">
          <div className="space-y-2">
            <div className="text-sm font-medium">
              {L("Créer en un clic", "One-click libraries")}
            </div>
            <p className="text-xs text-fg-muted">
              {L(
                "Les collections nécessaires sont créées automatiquement. Le nom et les rangées restent modifiables ensuite.",
                "The needed collections are created for you. Name and rows stay editable afterwards.",
              )}
            </p>
            <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
              {current.presets
                .filter(
                  (p) =>
                    (!preset || p.id === preset) &&
                    (!mediaType || p.type === mediaType || p.type === "mixed"),
                )
                .map((p) => {
                  const exists = current.libraries.some((l) => l.name === p.name);
                  return (
                    <div
                      key={p.id}
                      className="flex flex-col gap-2 rounded-lg border border-border bg-bg-subtle p-3"
                    >
                      <div className="flex items-center gap-2">
                        <span className="font-medium">{p.name}</span>
                        <Badge>{kindLabel(p.type)}</Badge>
                        {p.allLanguages ? (
                          <Badge>{L("Toutes langues", "Any language")}</Badge>
                        ) : null}
                      </div>
                      <p className="flex-1 text-xs text-fg-muted" title={p.rows.join(", ")}>
                        {p.summary}
                      </p>
                      <Button
                        size="sm"
                        variant={exists ? "outline" : undefined}
                        disabled={busy || full}
                        onClick={() =>
                          void send(
                            "preset",
                            "POST",
                            { preset: p.id, name: "" },
                            L(
                              `Bibliothèque ${p.name} créée ; ses collections se remplissent`,
                              `${p.name} library created; its collections are filling`,
                            ),
                          )
                        }
                      >
                        <Plus size={14} aria-hidden />{" "}
                        {exists ? L("Créer une autre", "Create another") : L("Créer", "Create")}
                      </Button>
                    </div>
                  );
                })}
            </div>
          </div>

          <div className="space-y-2 rounded-lg border border-border p-3">
            <div className="text-sm font-medium">
              {L("Depuis un addon Stremio", "From a Stremio add-on")}
            </div>
            <p className="text-xs text-fg-muted">
              {L(
                "Choisissez un addon installé ou collez le lien de son manifest : chaque catalogue coché devient une rangée. Films et séries vont dans la même bibliothèque.",
                "Pick an installed add-on or paste its manifest link: each ticked catalog becomes a row. Movies and shows go in the same library.",
              )}
            </p>
            {full ? null : (
              <PseAddonCatalogImport
                onImported={() => {}}
                theme={{
                  label: L("Choisir un addon", "Pick an add-on"),
                  onCreated: (addon, ids, types) =>
                    void send(
                      "",
                      "POST",
                      {
                        name: addon.slice(0, 60),
                        type: types.length === 1 ? types[0] : "mixed",
                        collections: ids.slice(0, 60),
                        preset,
                      },
                      L(
                        `Bibliothèque « ${addon} » créée ; ses rangées se remplissent`,
                        `“${addon}” library created; its rows are filling`,
                      ),
                    ),
                }}
              />
            )}
          </div>

          {libraries.map((lib, i) => {
            const draft = edits[lib.id] ?? {
              name: lib.name,
              type: lib.type,
              collections: lib.collections,
              allLanguages: !!lib.allLanguages,
              users: lib.users ?? "all",
              visibility: lib.visibility,
              contentMode: lib.contentMode ?? "collections",
            };
            const changed =
              JSON.stringify(draft.visibility) !== JSON.stringify(lib.visibility) ||
              JSON.stringify(draft.users ?? "all") !== JSON.stringify(lib.users ?? "all") ||
              (draft.sourceIds?.length ?? 0) > 0 ||
              draft.name !== lib.name ||
              draft.type !== lib.type ||
              (draft.contentMode ?? "collections") !== (lib.contentMode ?? "collections") ||
              !!draft.allLanguages !== !!lib.allLanguages ||
              draft.collections.join(",") !== lib.collections.join(",");
            return (
              <div key={lib.id} className="space-y-2 rounded-lg border border-border p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="flex items-center gap-2 text-sm font-medium">
                    {lib.name} <Badge variant="secondary">{kindLabel(lib.type)}</Badge>
                    {lib.allLanguages ? (
                      <Badge variant="outline">{L("Toutes langues", "Any language")}</Badge>
                    ) : null}
                  </span>
                  <span className="flex gap-1">
                    {!preset ? (
                      <>
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-label={L("Monter", "Move up")}
                          disabled={busy || i === 0}
                          onClick={() =>
                            void send(
                              `${lib.id}/move`,
                              "POST",
                              { dir: -1 },
                              L("Ordre enregistré", "Order saved"),
                            )
                          }
                        >
                          <ArrowUp size={14} aria-hidden />
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-label={L("Descendre", "Move down")}
                          disabled={busy || i === current.libraries.length - 1}
                          onClick={() =>
                            void send(
                              `${lib.id}/move`,
                              "POST",
                              { dir: 1 },
                              L("Ordre enregistré", "Order saved"),
                            )
                          }
                        >
                          <ArrowDown size={14} aria-hidden />
                        </Button>
                      </>
                    ) : null}
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={L(`Supprimer ${lib.name}`, `Delete ${lib.name}`)}
                      disabled={busy}
                      onClick={() => {
                        if (
                          window.confirm(
                            L(
                              `Supprimer la bibliothèque « ${lib.name} » ? Ses collections restent.`,
                              `Delete the “${lib.name}” library? Its collections stay.`,
                            ),
                          )
                        )
                          void send(
                            String(lib.id),
                            "DELETE",
                            null,
                            L("Bibliothèque supprimée", "Library deleted"),
                          );
                      }}
                    >
                      <Trash2 size={14} aria-hidden />
                    </Button>
                  </span>
                </div>
                <Editor
                  draft={draft}
                  setDraft={(d) => setEdits({ ...edits, [lib.id]: d })}
                  collections={current.collections}
                  sources={current.sources}
                  alkoEnabled={current.alkoEnabled}
                  viewers={viewers}
                />
                <Button
                  size="sm"
                  disabled={busy || !changed || !validThemeVisibility(draft.visibility)}
                  onClick={() =>
                    void send(
                      String(lib.id),
                      "PUT",
                      draft,
                      L("Bibliothèque enregistrée", "Library saved"),
                    ).then((ok) => {
                      if (!ok) return;
                      const next = { ...edits };
                      delete next[lib.id];
                      setEdits(next);
                    })
                  }
                >
                  {L("Enregistrer", "Save")}
                </Button>
              </div>
            );
          })}

          <div className="space-y-2 rounded-lg border border-dashed border-border p-3">
            <div className="text-sm font-medium">
              {L("Bibliothèque personnalisée", "Custom library")}
            </div>
            <p className="text-xs text-fg-muted">
              {L(
                "Créez d'abord les collections voulues dans Collections (liste MDBList ou Trakt, catalogue d'addon Stremio…), puis ajoutez-les ici comme rangées.",
                "First create the collections you want under Collections (MDBList or Trakt list, Stremio add-on catalog…), then add them here as rows.",
              )}
            </p>
            <Editor
              draft={creating}
              setDraft={setCreating}
              collections={current.collections}
              sources={current.sources}
              alkoEnabled={current.alkoEnabled}
              viewers={viewers}
            />
            <Button
              size="sm"
              disabled={
                busy ||
                full ||
                !creating.name.trim() ||
                !validThemeVisibility(creating.visibility) ||
                (creating.contentMode !== "alko" &&
                  creating.collections.length === 0 &&
                  !creating.sourceIds?.length)
              }
              onClick={() =>
                void send(
                  "",
                  "POST",
                  { ...creating, preset },
                  L("Bibliothèque créée", "Library created"),
                ).then(
                  (ok) => ok && setCreating({ name: "", type: creating.type, collections: [] }),
                )
              }
            >
              <Plus size={14} aria-hidden /> {L("Créer la bibliothèque", "Create library")}
            </Button>
          </div>
        </div>
      </SettingsSection>
    </div>
  );
}

/**
 * Collections dont les titres échappent au filtre de langue du catalogue :
 * le catalogue reste en VF, sauf ces titres (une sélection en VOSTFR…).
 */
function LanguageExceptions({
  current,
  busy,
  save,
}: {
  current: ThemeData;
  busy: boolean;
  save: (ids: string[]) => Promise<boolean>;
}) {
  const saved = current.exceptions ?? [];
  const [draft, setDraft] = useState<string[] | null>(null);
  const ids = draft ?? saved;
  const byId = new Map(current.collections.map((c) => [c.id, c]));
  const choices = current.collections.filter((c) => !ids.includes(c.id));
  const changed = draft !== null && draft.join(",") !== saved.join(",");
  return (
    <div className="space-y-2 rounded-lg border border-border p-3">
      <div className="text-sm font-medium">
        {L("Exceptions de langue (VO, VOSTFR…)", "Language exceptions (original, subtitled…)")}
      </div>
      <p className="text-xs text-fg-muted">
        {L(
          "Le catalogue garde son filtre de langue (ex. VF uniquement), sauf pour les titres de ces collections, acceptés dans n'importe quelle langue. Pour quelques titres précis, le plus simple : onglet Films & séries › Titres en VOSTFR.",
          "The catalogue keeps its language filter (e.g. French only), except for the titles of these collections, accepted in any language. For a few specific titles, simplest: Movies & shows tab › Titles in original version.",
        )}
      </p>
      {ids.length ? (
        <ul className="flex flex-wrap gap-1.5">
          {ids.map((id) => (
            <li key={id}>
              <Badge variant="outline" className="gap-1">
                {byId.get(id)?.name ?? `#${id}`}
                <button
                  type="button"
                  className="text-fg-muted hover:text-fg"
                  aria-label={L(
                    `Retirer ${byId.get(id)?.name ?? id}`,
                    `Remove ${byId.get(id)?.name ?? id}`,
                  )}
                  onClick={() => setDraft(ids.filter((x) => x !== id))}
                >
                  <X size={12} aria-hidden />
                </button>
              </Badge>
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-xs text-fg-muted">{L("Aucune exception.", "No exception.")}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <Select
          className="h-9 w-full max-w-md text-sm"
          aria-label={L("Ajouter une exception", "Add an exception")}
          value=""
          onChange={(e) => {
            if (e.target.value) setDraft([...ids, e.target.value]);
          }}
        >
          <option value="">{L("+ Ajouter une collection…", "+ Add a collection…")}</option>
          {choices.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name} ({c.items})
            </option>
          ))}
        </Select>
        <Button
          size="sm"
          disabled={busy || !changed}
          onClick={() => void save(ids).then((ok) => ok && setDraft(null))}
        >
          {L("Enregistrer", "Save")}
        </Button>
      </div>
    </div>
  );
}
