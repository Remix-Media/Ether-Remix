import {
  emptyThemeVisibility,
  ThemeVisibility,
  validThemeVisibility,
  type ThemeContentMode,
  type ThemeVisibilityPolicy,
} from "./ThemeVisibility";
import { RequesterSelect } from "./RequesterSelect";
import { Badge, Button, Input, Select, toast } from "@braedonsaunders/appkit-ui";
import { SettingsSection } from "../components/CollapsibleSections";
import { ArrowDown, ArrowUp, Plus, Trash2, X } from "lucide-react";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";
import { formatDateTime } from "../lib/format";
import { useAsync } from "../lib/hooks";
import { LayoutTemplates } from "./LayoutTemplates";
import { PseAddonCatalogImport } from "./AddonCatalogImport";

/**
 * Bibliothèques à thème (internal/pse/themes, api.go) : des bibliothèques
 * Plex supplémentaires alimentées par des collections, Alkodiques ou SeerrNG.
 */

type Kind = "movie" | "show" | "mixed";

export interface ThemeLibrary {
  contentMode?: ThemeContentMode;
  watchlistStatus?: { lastSync: number; error?: string };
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
    'Dans Plex, une bibliothèque Films & séries apparaît en deux parties, "Nom · Films" et "Nom · Séries".',
    'In Plex, a Movies & shows library appears in two parts, "Name · Films" and "Name · Séries".',
  );

interface Draft {
  contentMode?: ThemeContentMode;
  visibility?: ThemeVisibilityPolicy;
  sourceIds?: string[];
  users?: "all" | number[];
  name: string;
  type: Kind;
  collections: string[];
  allLanguages?: boolean;
}

function validDraft(draft: Draft, saved?: ThemeLibrary) {
  if (!draft.name.trim() || !validThemeVisibility(draft.visibility, draft.contentMode))
    return false;
  const rows = draft.collections.length > 0 || !!draft.sourceIds?.length;
  if (draft.contentMode === "seerrWatchlist") {
    return (
      !rows &&
      draft.users !== undefined &&
      (draft.users === "all" || draft.users.length > 0 || saved?.contentMode === "seerrWatchlist")
    );
  }
  return draft.contentMode === "alko" || rows;
}

function changeMode(draft: Draft, contentMode: ThemeContentMode): Draft {
  if (contentMode === draft.contentMode) return draft;
  if (contentMode === "seerrWatchlist") {
    if (
      (draft.collections.length || draft.sourceIds?.length || draft.visibility?.requester) &&
      !window.confirm(
        L(
          "Utiliser une liste de suivi SeerrNG ? Cette bibliothèque perdra ses rangées, ses sources et son filtre de demandeur lors de l’enregistrement. Les collections d’origine resteront intactes.",
          "Use a SeerrNG watchlist? Saving will remove the rows, sources and requester filter from this library. The original collections will be preserved.",
        ),
      )
    )
      return draft;
    return {
      ...draft,
      contentMode,
      collections: [],
      sourceIds: undefined,
      visibility: draft.visibility?.requester
        ? { ...draft.visibility, requester: undefined }
        : draft.visibility,
      users: Array.isArray(draft.users) ? draft.users : undefined,
    };
  }
  if (draft.visibility?.watchlist) {
    if (
      !window.confirm(
        L(
          "Détacher la liste de suivi de cette bibliothèque ? La liste restera intacte dans SeerrNG.",
          "Detach this watchlist from the library? The watchlist will stay intact in SeerrNG.",
        ),
      )
    )
      return draft;
    return { ...draft, contentMode, visibility: { ...draft.visibility, watchlist: undefined } };
  }
  return { ...draft, contentMode };
}

function watchlistSyncMessage({ error, lastSync }: NonNullable<ThemeLibrary["watchlistStatus"]>) {
  if (error === "configuration")
    return L(
      "Liste indisponible. Vérifiez l’import Seerr, puis rechargez les comptes si le serveur a changé.",
      "Watchlist unavailable. Check Seerr import, then reload accounts if the server has changed.",
    );
  if (error === "storage")
    return L(
      "Impossible de lire l’état de la synchronisation dans Remix.",
      "Remix could not read the sync status.",
    );
  const date =
    lastSync > 0
      ? L("Dernière synchronisation réussie le ", "Last successful sync on ") +
        formatDateTime(new Date(lastSync * 1000))
      : L("En attente de la première synchronisation.", "Waiting for the first sync.");
  if (!error) return date;
  const message =
    error === "incomplete"
      ? L(
          "Réponse incomplète de SeerrNG. La liste reste masquée.",
          "Incomplete response from SeerrNG. The list is hidden.",
        )
      : L(
          "Échec du dernier import. Vérifiez la connexion et les droits du compte SeerrNG.",
          "Last import failed. Check the connection and SeerrNG account permissions.",
        );
  return message + " " + date;
}

function hasThemeChanges(draft: Draft, lib: Draft) {
  return (
    JSON.stringify(draft.visibility) !== JSON.stringify(lib.visibility) ||
    JSON.stringify(draft.users ?? "all") !== JSON.stringify(lib.users ?? "all") ||
    (draft.sourceIds?.length ?? 0) > 0 ||
    draft.name !== lib.name ||
    draft.type !== lib.type ||
    (draft.contentMode ?? "collections") !== (lib.contentMode ?? "collections") ||
    !!draft.allLanguages !== !!lib.allLanguages ||
    draft.collections.join(",") !== lib.collections.join(",")
  );
}

function Editor({
  draft,
  setDraft,
  library,
  preset,
  collections,
  sources = [],
  viewers = [],
  alkoEnabled = false,
}: {
  alkoEnabled?: boolean;
  library?: ThemeLibrary;
  preset?: string;
  draft: Draft;
  setDraft: (d: Draft) => void;
  collections: ThemeCollection[];
  sources?: LibrarySource[];
  viewers?: { id: number; name: string }[];
}) {
  const byId = new Map(collections.map((c) => [c.id, c]));
  const choices = collectionsFor(collections, draft.type, draft.collections);
  const watchlist = draft.contentMode === "seerrWatchlist";
  const account = draft.visibility?.watchlist;
  const savedAccount = library?.visibility?.watchlist;
  const status =
    account && account.id === savedAccount?.id && account.server === savedAccount.server
      ? library?.watchlistStatus
      : undefined;
  const users = draft.users ?? (watchlist ? [] : "all");
  return (
    <div className="space-y-2">
      <label className="flex flex-wrap items-center gap-2 text-sm">
        {L("Contenu de la bibliothèque", "Library content")}
        <Select
          aria-label={L("Contenu de la bibliothèque", "Library content")}
          value={draft.contentMode ?? "collections"}
          onChange={(e) => setDraft(changeMode(draft, e.target.value as ThemeContentMode))}
        >
          <option value="collections">{L("Titres des collections", "Collection titles")}</option>
          <option value="alko">
            {L("Catalogue Alkodiques intégral", "Full Alkodiques catalogue")}
          </option>
          {!preset && !library?.preset && (
            <option value="seerrWatchlist">
              {L("Liste de suivi SeerrNG", "SeerrNG watchlist")}
            </option>
          )}
        </Select>
      </label>
      {watchlist && (
        <div className="space-y-2 rounded border border-border p-3">
          <RequesterSelect
            watchlist
            value={account}
            onChange={(watchlist) =>
              setDraft({
                ...draft,
                users:
                  draft.users === "all" &&
                  account &&
                  (account.id !== watchlist?.id || account.server !== watchlist?.server)
                    ? undefined
                    : draft.users,
                visibility: { ...(draft.visibility ?? emptyThemeVisibility()), watchlist },
              })
            }
          />
          {status && (
            <p className={status.error ? "text-xs text-danger" : "text-xs text-fg-muted"}>
              {watchlistSyncMessage(status)}
            </p>
          )}
        </div>
      )}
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
          {" - "}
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
          value={users === "all" ? "all" : "selected"}
          onChange={(e) => setDraft({ ...draft, users: e.target.value === "all" ? "all" : [] })}
        >
          <option value="all">{L("Tous les utilisateurs", "All users")}</option>
          <option value="selected">{L("Utilisateurs sélectionnés", "Selected users")}</option>
        </Select>
        {Array.isArray(users) && (
          <div className="flex flex-wrap gap-3">
            {viewers.map((viewer) => (
              <label key={viewer.id} className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={users.includes(viewer.id)}
                  onChange={(e) => {
                    setDraft({
                      ...draft,
                      users: e.target.checked
                        ? [...users, viewer.id]
                        : users.filter((id) => id !== viewer.id),
                    });
                  }}
                />
                {viewer.name}
              </label>
            ))}
          </div>
        )}
        {watchlist && Array.isArray(users) && !users.length && (
          <p className="text-xs font-medium">
            {library?.contentMode === "seerrWatchlist" && draft.users !== undefined
              ? L("Aucun spectateur ne verra cette liste.", "No viewers will see this watchlist.")
              : L(
                  "Sélectionnez au moins un spectateur pour enregistrer la liste.",
                  "Select at least one viewer to save the watchlist.",
                )}
          </p>
        )}
        <p className="text-xs text-fg-muted">
          {watchlist
            ? L(
                "Choisissez qui peut voir cette liste dans Remix. Si plusieurs personnes partagent un profil Remix, elles verront toutes la même liste. Créez une bibliothèque par compte SeerrNG pour distinguer leurs listes.",
                "Choose who can see this list in Remix. Everyone sharing a Remix profile will see the same list. Create a separate library for each SeerrNG account to keep their lists distinct.",
              )
            : L(
                "Chaque utilisateur voit uniquement les contenus autorisés. Partager cette bibliothèque ne partage pas les dossiers privés. La lecture conserve vos priorités et les sources autorisées de chaque utilisateur.",
                "Each user sees only authorized content. Sharing this library does not share private folders. Playback keeps your priorities and each user's authorized sources.",
              )}
        </p>
      </fieldset>
      {!watchlist && sources.length > 0 && (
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
      {!watchlist &&
        (draft.collections.length ? (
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
        ))}
      {!watchlist && (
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
      )}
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
  const [createBase, setCreateBase] = useState<Draft>({
    name: preset === "anime" ? "Animes" : "",
    type: preset ? "mixed" : (mediaType ?? "movie"),
    collections: [],
  });
  const [createDraft, setCreateDraft] = useState<Draft>();
  const creating = createDraft ?? createBase;
  const [busy, setBusy] = useState(false);
  const current = data ?? doc.data ?? null;
  if (!current) return null;

  // Deleted IDs can be reused. A pending save must not overwrite newer edits.
  const discardDraft = (id: number, submitted?: Draft) => {
    setEdits((previous) => {
      if (!previous[id] || (submitted && previous[id] !== submitted)) return previous;
      const next = { ...previous };
      delete next[id];
      return next;
    });
  };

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
        (!l.preset &&
          l.contentMode !== "seerrWatchlist" &&
          preset === "anime" &&
          /^(anime|animes)$/i.test(l.name))),
  );

  return (
    <div id="pse-themes">
      <div className="mb-2 flex justify-end">
        <LayoutTemplates
          dirty={
            busy ||
            hasThemeChanges(creating, createBase) ||
            current.libraries.some((lib) => {
              const draft = edits[lib.id];
              return draft && hasThemeChanges(draft, lib);
            })
          }
        />
      </div>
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
                "Ajoutez des bibliothèques Plex à Films et Séries. Regroupez des collections Ether (MDBList, Trakt, catalogues Stremio, studios…), parcourez le catalogue Alkodiques ou affichez une liste de suivi SeerrNG. Vos filtres de langue restent actifs. Rien n’est téléchargé.",
                "Add Plex libraries alongside Movies and Shows. Group Ether collections (MDBList, Trakt, Stremio catalogs, studios…), browse the Alkodiques catalogue or display a SeerrNG watchlist. Your language filters still apply. Nothing is downloaded.",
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
              users: lib.users ?? (lib.contentMode === "seerrWatchlist" ? [] : "all"),
              visibility: lib.visibility,
              contentMode: lib.contentMode ?? "collections",
            };
            const changed = hasThemeChanges(draft, lib);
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
                              `Supprimer la bibliothèque "${lib.name}" ? Ses collections restent.`,
                              `Delete the "${lib.name}" library? Its collections stay.`,
                            ),
                          )
                        )
                          void send(
                            String(lib.id),
                            "DELETE",
                            null,
                            L("Bibliothèque supprimée", "Library deleted"),
                          ).then((ok) => {
                            if (ok) discardDraft(lib.id);
                          });
                      }}
                    >
                      <Trash2 size={14} aria-hidden />
                    </Button>
                  </span>
                </div>
                <Editor
                  draft={draft}
                  library={lib}
                  preset={preset}
                  setDraft={(d) => setEdits((previous) => ({ ...previous, [lib.id]: d }))}
                  collections={current.collections}
                  sources={current.sources}
                  alkoEnabled={current.alkoEnabled}
                  viewers={viewers}
                />
                <Button
                  size="sm"
                  disabled={busy || !changed || !validDraft(draft, lib)}
                  onClick={() =>
                    void send(
                      String(lib.id),
                      "PUT",
                      draft,
                      L("Bibliothèque enregistrée", "Library saved"),
                    ).then((ok) => {
                      if (ok) discardDraft(lib.id, draft);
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
              {!preset
                ? L(
                    "Ajoutez des collections comme rangées, utilisez le catalogue Alkodiques ou sélectionnez la liste de suivi d’un compte SeerrNG.",
                    "Add collections as rows, use the Alkodiques catalogue or select a SeerrNG account’s watchlist.",
                  )
                : L(
                    "Créez d'abord les collections voulues dans Collections (liste MDBList ou Trakt, catalogue d'addon Stremio…), puis ajoutez-les ici comme rangées.",
                    "First create the collections you want under Collections (MDBList or Trakt list, Stremio add-on catalog…), then add them here as rows.",
                  )}
            </p>
            <Editor
              draft={creating}
              preset={preset}
              setDraft={setCreateDraft}
              collections={current.collections}
              sources={current.sources}
              alkoEnabled={current.alkoEnabled}
              viewers={viewers}
            />
            <Button
              size="sm"
              disabled={busy || full || !validDraft(creating)}
              onClick={() =>
                void send(
                  "",
                  "POST",
                  { ...creating, preset },
                  L("Bibliothèque créée", "Library created"),
                ).then((ok) => {
                  if (!ok) return;
                  setCreateBase({ name: "", type: creating.type, collections: [] });
                  setCreateDraft(undefined);
                })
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
