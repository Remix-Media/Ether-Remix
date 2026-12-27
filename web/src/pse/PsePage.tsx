import { indexingDraft, indexTypes, isOn } from "./indexingPlan";
import { LayoutTemplates } from "./LayoutTemplates";
import { AnimeMetadata } from "./AnimeMetadata";
import { AudiobookPaths } from "./AudiobookPaths";
import { AudiobookMetadata } from "./AudiobookMetadata";
import { Subsense } from "./Subsense";
import { HydranosHelp } from "./HydranosHelp";
import { PeerStatus } from "./PeerStatus";
import { ReleaseLibraryDashboard } from "./ReleaseLibraryDashboard";
import { DiscoveryCardsSetup } from "./DiscoveryCardsSetup";
import { QuickStartHint } from "./QuickStart";
import { PreFeeds } from "./PreFeeds";
import { PreFeedsControl } from "./PreFeedsControl";
import { PreTest } from "./PreTest";
import { IndexedReleases } from "./IndexedReleases";
import type { PreStatus } from "./PreStats";
import { XperienceImport } from "./XperienceImport";
import { JukeboxQuickSetup } from "./JukeboxQuickSetup";
import { Submaker } from "./Submaker";
import { QualityProfiles } from "./QualityProfiles";
import {
  CollapsibleBlock,
  CollapsibleSections,
  SettingsSection,
} from "../components/CollapsibleSections";
import { SourceHosting } from "./SourceHosting";
import { Badge, Button, Checkbox, Input, Select, Switch, toast } from "@braedonsaunders/appkit-ui";
import { RotateCcw } from "lucide-react";
import { lazy, Suspense, useState, type ReactNode } from "react";
import { ErrorPanel, LoadingRows } from "../components/feedback";
import { DomainPage, useRouteTab } from "../components/layout";
import { SaveBar, useDraft, useUnsavedGuard } from "../components/SaveBar";
import { SettingsRow } from "../components/SettingsRow";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { MusicAccess } from "./MusicAccess";
import { MusicExplorer } from "./MusicExplorer";
import { MusicPlaylists } from "./MusicPlaylists";
import { IndexerDetails } from "./IndexerDetails";
import { MusicSourceSettings } from "./MusicSourceSettings";
import { SourceOrder } from "./SourceOrder";
import { SfrHelp } from "./SfrHelp";
import { RequestAdmin } from "./Requests";
import { SeerrCatalogHelp } from "./SeerrCatalogHelp";
import { TorrentStatus } from "./TorrentStatus";
import { XdccStatus } from "./XdccStatus";
import { AlkoStatus } from "./AlkoStatus";
import { FtpStatus } from "./FtpStatus";
import { ScrobLinks } from "./ScrobLinks";
import { ThemeLibraries } from "./ThemeLibraries";
import { LibraryLanguages } from "./LibraryLanguages";
import { SearchPriority } from "./SearchPriority";
import { RemixSources } from "./RemixSources";
import { CONTENT_TYPES, REMIX_TABS, visibleRemixViews, legacyRemixRoute } from "./navigation";
import { RemixFrame } from "./RemixFrame";
import { RemixWizard } from "./RemixWizard";
import { RemixDiagnostic } from "./RemixDiagnostic";
import { getRemixMode, useRemixMode } from "./remixMode";
import { Link, Navigate, useLocation, useParams, useSearchParams } from "react-router-dom";
import { SourceStatistics, StatisticsPeriod } from "../pages/sources/statistics/Statistics";
import { ImportedSources } from "./ImportedSources";
import { VostfrTitles } from "./VostfrTitles";
import { JellyfinLatestFilters } from "./JellyfinLatestFilters";

/**
 * Page « Ether-Remix » de la console (nom public du fork), en sept onglets : Vue
 * d’ensemble, Sources, Indexation, Lecture, Contenus, Visuels et Suivi, certains découpés
 * en vues `?view=`. Réglages des ajouts du fork, enregistrés par
 * /ether/api/pse/ (internal/pse/console). Les textes viennent du serveur en
 * français et en anglais ; la page choisit selon la langue de la console.
 * Voir docs/pse/FORK.fr.md.
 */

interface Text {
  fr: string;
  en: string;
}

interface Option {
  value: string;
  label: Text;
}

interface Field {
  key: string;
  kind:
    | "toggle"
    | "number"
    | "duration"
    | "select"
    | "multi"
    | "countries"
    | "filter"
    | "feeds"
    | "url"
    | "json"
    | "secret";
  label: Text;
  help: Text;
  default: string;
  placeholder?: string;
  advanced?: boolean;
  community?: boolean;
  min?: number;
  max?: number;
  value: string;
  source: "console" | "env" | "";
  env?: string;
  options?: Option[];
}

interface Feature {
  id: string;
  title: Text;
  description: Text;
  fields: Field[];
  status?: Record<string, unknown>;
}

interface PseData {
  features: Feature[];
}

const fr = () => getLocale().toLowerCase().startsWith("fr");
const L = (frText: string, enText: string) => (fr() ? frText : enText);
const T = (text: Text) => (fr() ? text.fr : text.en);

const BASE = "/remix";

/** Anciennes vues de Statistiques : « Activité » est devenue « Recherches ». */
const legacyView = (view: string | null) => (view === "indexation" ? "recherches" : view);

/** Onglets de la page ; une section inconnue va dans le dernier. */
const TABS = REMIX_TABS;
type TabKey = (typeof TABS)[number]["key"];

/**
 * Fonctions d’un onglet, d’après la table `REMIX_TABS`. Chaque fonction a un seul
 * emplacement : une fonction absente de la table n’est affichée nulle part, et le
 * test de navigation échoue tant qu’elle n’a pas d’onglet.
 */
export function featuresOfTab(tab: TabKey, features: Feature[]): Feature[] {
  const def = TABS.find((t) => t.key === tab)!;
  return [...def.features].flatMap((id) => features.filter((f) => f.id === id));
}

const SimpleHome = lazy(() =>
  import("./SimpleHome").then(({ SimpleHome }) => ({ default: SimpleHome })),
);

function valuesOf(data: PseData | null): Record<string, string> | null {
  if (!data) return null;
  const out: Record<string, string> = {};
  for (const f of data.features) for (const fd of f.fields) out[fd.key] = fd.value;
  return out;
}

export default function PsePage() {
  const { tab } = useParams();
  const location = useLocation();
  if (location.pathname.startsWith("/accent"))
    return (
      <Navigate
        replace
        to={location.pathname.replace(/^\/accent/, "/remix") + location.search + location.hash}
      />
    );
  if (!tab)
    return (
      <Navigate
        replace
        to={
          (getRemixMode() === "expert" ? "/remix/apercu" : "/remix/accueil") +
          location.search +
          location.hash
        }
      />
    );
  if (tab === "accueil")
    return (
      <RemixFrame tab={tab}>
        <Suspense fallback={<LoadingRows rows={3} />}>
          <SimpleHome />
        </Suspense>
      </RemixFrame>
    );
  if (tab === "assistant")
    return (
      <RemixFrame tab={tab}>
        <RemixWizard />
      </RemixFrame>
    );
  if (tab === "diagnostic")
    return (
      <RemixFrame tab={tab}>
        <RemixDiagnostic />
      </RemixFrame>
    );
  if (tab === "expert") return <Navigate replace to="/remix/accueil" />;
  if (tab === "apercu" && new URLSearchParams(location.search).get("view") === "demarrage")
    return <Navigate replace to="/remix/accueil" />;
  let legacy = legacyRemixRoute(tab, location.search);
  if (tab === "sources" && new URLSearchParams(location.search).get("source") === "indexation")
    legacy = "/remix/indexation";
  const field = location.hash.match(/^#pse-(pse_[a-z_]+)$/i)?.[1]?.toUpperCase();
  if (tab === "films" && (field?.startsWith("PSE_INDEXER") || location.hash === "#pse-indexer"))
    legacy = "/remix/indexation";
  if (tab === "musique" && field)
    legacy =
      musicFieldPlacement(field) === "source"
        ? "/remix/sources?source=musique"
        : musicFieldPlacement(field) === "tracking"
          ? "/remix/suivi"
          : "/remix/contenus?content=musique";
  return legacy ? (
    <Navigate replace to={legacy.includes("#") ? legacy : legacy + location.hash} />
  ) : (
    <PseSettings />
  );
}

const MUSIC_CONTENT = new Set([
  "PSE_MUSIC_PLAYLISTS_HOURS",
  "PSE_MUSIC_CHARTS",
  "PSE_MUSIC_DISCOVER",
  "PSE_MUSIC_COVERS_URL",
]);
const MUSIC_TRACKING = new Set(["PSE_LASTFM_API_KEY", "PSE_LASTFM_SECRET"]);
export function musicFieldPlacement(key: string) {
  return MUSIC_TRACKING.has(key) ? "tracking" : MUSIC_CONTENT.has(key) ? "content" : "source";
}

/** La musique se règle à quatre endroits ; ce plan dit lequel sert à quoi. */
const MUSIC_MAP = [
  {
    title: ["Sources › Streaming musical", "Sources › Music streaming"],
    text: [
      "Comptes et services qui fournissent la musique (debrid, Deezer, Audius…).",
      "Accounts and services that supply music (debrid, Deezer, Audius…).",
    ],
    to: "/remix/sources?source=musique",
  },
  {
    title: ["Sources › Fichiers locaux, BitTorrent", "Sources › Local files, BitTorrent"],
    text: [
      "Vos dossiers audio, vos comptes iBroadcast et le téléchargement de musique.",
      "Your audio folders, iBroadcast accounts and music downloads.",
    ],
    to: "/remix/sources?source=local",
  },
  {
    title: ["Contenus › Musique (cette page)", "Content › Music (this page)"],
    text: [
      "Accès Subsonic, playlists, classements et découvertes.",
      "Subsonic access, playlists, charts and discoveries.",
    ],
    to: "",
  },
  {
    title: ["Suivi", "Tracking"],
    text: ["Liaison Last.fm et envoi des écoutes.", "Last.fm link and play reporting."],
    to: "/remix/suivi",
  },
] as const;

function MusicMap() {
  return (
    <aside className="rounded-xl border border-border p-4 text-sm">
      <h2 className="font-semibold">{L("Musique : où régler quoi", "Music: where to set what")}</h2>
      <ul className="mt-2 space-y-1">
        {MUSIC_MAP.map((row) => (
          <li key={row.title[0]}>
            {row.to ? (
              <Link className="underline" to={row.to}>
                {L(row.title[0], row.title[1])}
              </Link>
            ) : (
              <strong>{L(row.title[0], row.title[1])}</strong>
            )}
            <span className="text-fg-muted">
              {" — "}
              {L(row.text[0], row.text[1])}
            </span>
          </li>
        ))}
      </ul>
    </aside>
  );
}

function PseSettings() {
  const [qualityActive, setQualityActive] = useState(false);
  const [params, setParams] = useSearchParams();
  const content = params.get("content") ?? "bibliotheques";
  const { tab: routeTab } = useParams();
  const routed = useRouteTab(TABS);
  // « Langues et qualité » : la page Qualité de Lecture, sous sa propre adresse.
  const isLangues = routeTab === "langues";
  const tab = isLangues ? "lecture" : routed;
  const [menuMode] = useRemixMode();
  const mode = params.get("from") === "assistant" ? "expert" : menuMode;
  const doc = useAsync(() => apiFetch<PseData>("/pse/"), []);
  const [data, setData] = useState<PseData | null>(null);
  const current = data ?? doc.data ?? null;
  const saved = valuesOf(current);
  const { draft, setDraft, dirty, reset } = useDraft(saved);
  const [resets, setResets] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const changed = dirty || resets.length > 0;
  useUnsavedGuard(changed);

  if (doc.error && !current)
    return (
      <DomainPage title="Ether-Remix" base={BASE}>
        <ErrorPanel error={doc.error} onRetry={() => void doc.reload()} />
      </DomainPage>
    );
  if (!current || !draft || !saved)
    return (
      <DomainPage title="Ether-Remix" base={BASE}>
        <LoadingRows rows={6} />
      </DomainPage>
    );

  const save = async () => {
    const values: Record<string, string | null> = {};
    for (const key of Object.keys(draft))
      if (draft[key] !== saved[key]) values[key] = draft[key] ?? "";
    for (const key of resets) values[key] = null;
    setSaving(true);
    setError(null);
    try {
      const next = await apiFetch<PseData>("/pse/", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ values }),
      });
      setResets([]);
      setData(next);
      // Un secret renvoyé masqué ne change pas la valeur enregistrée : sans ce
      // rappel, le brouillon garde la saisie et la barre reste « non enregistré ».
      const nv = valuesOf(next);
      if (nv)
        setDraft((d) =>
          d ? { ...d, ...Object.fromEntries(Object.keys(values).map((k) => [k, nv[k] ?? ""])) } : d,
        );
      toast.success(L("Réglages enregistrés", "Settings saved"));
    } catch (e) {
      setError(e);
    } finally {
      setSaving(false);
    }
  };

  const renderFeature = (
    feature: Feature,
    placement: "source" | "content" | "tracking" = "content",
  ) => (
    <FeatureSection
      key={feature.id + placement}
      feature={
        qualityActive
          ? { ...feature, fields: feature.fields.filter((fd) => fd.key !== "PSE_PLAYABLE_FILTER") }
          : feature
      }
      placement={placement}
      draft={draft}
      resets={resets}
      onChange={(key, value) => {
        if (
          key === "PSE_INDEXER_STAGED" &&
          value === "on" &&
          draft.PSE_INDEXER_STAGED?.trim().toLowerCase() !== "on"
        ) {
          // Switching from classic to staged indexing requires fresh consent.
          setResets(resets.filter((k) => k !== key && k !== "PSE_INDEXER_SOURCES"));
          setDraft({ ...draft, [key]: value, PSE_INDEXER_SOURCES: "__none__" });
        } else {
          setResets(resets.filter((k) => k !== key));
          setDraft({ ...draft, [key]: value });
        }
      }}
      onReset={(fd) => {
        setResets([...resets.filter((k) => k !== fd.key), fd.key]);
        setDraft({ ...draft, [fd.key]: fd.env ?? fd.default });
      }}
    />
  );
  const proposed = params.get("indexing");
  const preset =
    params.get("from") === "assistant" && (proposed === "passive" || proposed === "staged")
      ? proposed
      : null;
  const music = current.features.find((f) => f.id === "music");
  const seerrStatus = current.features.find((f) => f.id === "seerrcatalog")?.status;
  const seerrActive =
    seerrStatus && "active" in seerrStatus ? seerrStatus.active === true : undefined;
  const musicPart = (placement: "source" | "content" | "tracking") =>
    music
      ? renderFeature(
          {
            ...music,
            fields: music.fields.filter((fd) => musicFieldPlacement(fd.key) === placement),
          },
          placement,
        )
      : null;
  const views =
    tab === "apercu" || tab === "indexation" || tab === "lecture" || tab === "visuels"
      ? visibleRemixViews(tab)
      : [];
  const view = isLangues
    ? "qualite"
    : (views.find((v) => v.key === legacyView(params.get("view")))?.key ?? views[0]?.key);
  const viewNav = (
    items: readonly { key: string; fr: string; en: string }[],
    active: string | undefined,
    param: string,
    label: string,
  ) =>
    items.length > 1 ? (
      <nav className="flex flex-wrap gap-1.5" aria-label={label}>
        {items.map((v) => (
          <Button
            key={v.key}
            size="sm"
            variant={active === v.key ? "default" : "outline"}
            aria-pressed={active === v.key}
            onClick={() =>
              setParams((p) => {
                const n = new URLSearchParams(p);
                n.set(param, v.key);
                return n;
              })
            }
          >
            {L(v.fr, v.en)}
          </Button>
        ))}
      </nav>
    ) : null;
  return (
    <RemixFrame tab={routeTab}>
      <CollapsibleSections.Provider key={tab + (view ?? "")} value={tab !== "apercu"}>
        <div className="space-y-6">
          {isLangues ? null : viewNav(views, view, "view", L("Vues de l’onglet", "Tab views"))}
          {tab === "apercu" &&
          view === "resume" &&
          saved.PSE_INDEXER === "off" &&
          !isOn(saved.PSE_INDEXER_PASSIVE) ? (
            <QuickStartHint />
          ) : null}
          {tab === "sources" ? (
            <RemixSources
              simple={mode === "simple"}
              tabStatus={sourceTabStatus(current.features)}
              music={musicPart("source")}
              torrent={current.features
                .filter((f) => ["torrent", "torrent2", "torrent3"].includes(f.id))
                .map((f) => renderFeature(f))}
              amule={current.features.filter((f) => f.id === "amule").map((f) => renderFeature(f))}
              slskd={current.features.filter((f) => f.id === "slskd").map((f) => renderFeature(f))}
              xdcc={current.features.filter((f) => f.id === "xdcc").map((f) => renderFeature(f))}
              ftp={current.features.filter((f) => f.id === "ftp").map((f) => renderFeature(f))}
              alko={current.features.filter((f) => f.id === "alko").map((f) => renderFeature(f))}
              sfr={current.features.filter((f) => f.id === "sfr").map((f) => renderFeature(f))}
              requests={
                <>
                  {current.features.filter((f) => f.id === "requests").map((f) => renderFeature(f))}
                  <RequestAdmin />
                </>
              }
              stremio={
                <>
                  <CollapsibleBlock
                    title={
                      <>
                        SeerrCatalog
                        {seerrActive === undefined ? null : (
                          <Badge variant={seerrActive ? "success" : "secondary"} className="ml-2">
                            {seerrActive ? L("Actif", "On") : L("Inactif", "Off")}
                          </Badge>
                        )}
                      </>
                    }
                    id="seerrcatalog-integration"
                  >
                    <div className="space-y-4 p-4">
                      <a
                        className="text-sm underline"
                        href="https://github.com/Aerya/Stremio-Seerr-Catalog"
                        target="_blank"
                        rel="noreferrer"
                      >
                        {L("GitHub / auto-hébergement", "GitHub / self-hosting")}
                      </a>
                      <p className="text-sm text-fg-muted">
                        {L(
                          "Deux fonctions indépendantes, chacune avec sa propre clé. Configurez-les aussi dans SeerrCatalog → Paramètres → Intégration Ether Remix.",
                          "Two independent features, each with its own token. Also configure them in SeerrCatalog → Settings → Ether Remix integration.",
                        )}
                      </p>
                      {current.features
                        .filter((f) => ["seerrcatalog", "seerrcatalog_search"].includes(f.id))
                        .map((f) => renderFeature(f))}
                    </div>
                  </CollapsibleBlock>
                </>
              }
            />
          ) : null}
          {tab === "indexation" && view === "releases" ? <ReleaseLibraryDashboard /> : null}
          {tab === "indexation" && view === "pre" ? (
            <>
              <p className="text-sm text-fg-muted">
                {L(
                  "Fonction facultative en bêta : lire les annonces de releases (pre) françaises, MULTi et VOSTFR pour alimenter l’index. Désactivée par défaut.",
                  "Optional beta feature: read French, MULTi and VOSTFR release announcements (pre) to feed the index. Off by default.",
                )}
              </p>
              <PreFeeds />
              {current.features.filter((f) => f.id === "predb").map((f) => renderFeature(f))}
              <PreTest values={draft} />
            </>
          ) : null}
          {tab === "indexation" && view !== "releases" && view !== "pre" ? (
            <>
              <p className="text-sm text-fg-muted">
                {L(
                  "Choisissez quelles sources interroger à l’avance, à quelle cadence et pour quels titres. Ces choix ne désactivent pas les sources à la lecture.",
                  "Choose which sources to query in advance, how often and for which titles. These choices do not disable playback sources.",
                )}
              </p>
              {preset && "PSE_INDEXER_STAGED" in saved && (
                <section className="space-y-2 rounded border border-border p-3 text-sm">
                  <h3 className="font-semibold">
                    {L("Proposition de l’assistant", "Assistant suggestion")}
                  </h3>
                  <p>
                    {preset === "passive"
                      ? L(
                          "Garder les imports configurés et arrêter la recherche automatique par titre. Les sélections existantes restent enregistrées.",
                          "Keep configured imports and stop automatic title searches. Existing selections are retained.",
                        )
                      : L(
                          "Activer la recherche par étapes, désactiver le mode passif et repartir sans indexeur sélectionné. Choisissez ensuite chaque source à autoriser. Vérifiez les types de contenus et la cadence.",
                          "Enable staged search, turn off passive mode and start with no indexer selected. Choose each source to allow, then review content types and pace.",
                        )}
                  </p>
                  <Button
                    size="sm"
                    onClick={() => {
                      const patch = indexingDraft(preset, params.get("types"));
                      setDraft({ ...draft, ...patch });
                      setResets(resets.filter((k) => !(k in patch)));
                      const next = new URLSearchParams(params);
                      next.delete("indexing");
                      next.delete("types");
                      setParams(next, { replace: true });
                    }}
                  >
                    {L("Préparer ces réglages", "Prepare settings")}
                  </Button>
                  <p>
                    {L(
                      "Vérifiez les changements puis enregistrez pour les appliquer à ce serveur.",
                      "Review the changes, then save to apply them to this server.",
                    )}
                  </p>
                </section>
              )}
              <CollapsibleSections.Provider value={params.get("from") !== "assistant"}>
                {featuresOfTab(tab, current.features)
                  .filter((f) => f.id !== "predb")
                  .map((f) => renderFeature(f))}
              </CollapsibleSections.Provider>
              {isOn(draft.PSE_INDEXER_PASSIVE) ? (
                <div className="rounded border border-border p-3 text-sm">
                  {L(
                    "Mode passif. Les recherches par titre et la vérification des comptes sont suspendues. Les imports configurés restent actifs.",
                    "Passive mode. Per-title searches and account checks are paused. Configured imports remain active.",
                  )}{" "}
                  <Link className="underline" to="/remix/indexation?view=pre">
                    {L("Gérer les flux PRE et RSS", "Manage PRE and RSS feeds")}
                  </Link>
                </div>
              ) : (
                <SearchPriority />
              )}
              <LibraryLanguages />
              <p className="text-sm text-fg-muted">
                {L(
                  "Les recherches en cours et récentes se suivent dans Statistiques → Recherches.",
                  "Ongoing and recent searches are tracked in Statistics → Searches.",
                )}{" "}
                <Link className="underline" to="/remix/apercu?view=recherches">
                  {L("Voir l’activité", "View activity")}
                </Link>
              </p>
            </>
          ) : null}
          {tab === "lecture" && view === "priorites" ? (
            <>
              <p className="text-sm text-fg-muted">
                {L(
                  "La configuration rapide essaie les sources sélectionnées dans l’ordre. Les réglages avancés ci-dessous s’appliquent lorsqu’elle est désactivée. La sélection d’indexation se règle dans l’onglet Indexation.",
                  "Quick setup tries selected sources in order. Advanced settings below apply when quick setup is off. Indexing selection belongs in the Indexing tab.",
                )}
              </p>
              <SourceOrder values={saved ?? {}} />
              <div className="rounded-xl border border-border p-4 text-sm space-y-2">
                <h2 className="font-semibold">
                  {L("Secours et autres sources", "Fallback and other sources")}
                </h2>
                <p>
                  {L(
                    "L’option Dernier recours des addons Stremio agit après l’échec des sources normales à la lecture. Les fichiers locaux, clients torrent, XDCC et FTP gardent leurs réglages propres ; ce classement ne définit pas un ordre universel entre ces modes de lecture.",
                    "The Stremio last-resort option applies after normal playback sources fail. Local files, torrent clients, XDCC and FTP retain their own settings; this ranking does not define a universal order between playback modes.",
                  )}
                </p>
                <Link className="underline" to="/remix/sources">
                  {L("Configurer les sources et leur secours", "Configure sources and fallback")}
                </Link>
              </div>
            </>
          ) : null}
          {tab === "contenus" ? (
            <>
              {viewNav(CONTENT_TYPES, content, "content", L("Types de contenus", "Content types"))}
              {content === "livres-audio" ? (
                <>
                  {current.features
                    .filter((f) => f.id === "audiobookpath")
                    .map((f) => renderFeature(f))}
                  <AudiobookPaths
                    streaming={saved?.PSE_AUDIOBOOK_STREAMING !== "off"}
                    downloads={saved?.PSE_AUDIOBOOK_DOWNLOADS !== "off"}
                    local={saved?.PSE_AUDIOBOOK_LOCAL !== "off"}
                  />
                  {current.features
                    .filter((f) => f.id === "audiobookmetadata")
                    .map((f) => renderFeature(f))}
                  <AudiobookMetadata
                    enabled={saved?.PSE_AUDIOBOOK_METADATA === "on"}
                    expert={mode === "expert"}
                  />
                </>
              ) : null}
              {content === "animes" ? (
                <>
                  {current.features
                    .filter((f) => f.id === "animemetadata")
                    .map((f) => renderFeature(f))}
                  <AnimeMetadata expert={mode === "expert"} />
                  <p className="text-sm text-fg-muted">
                    {L(
                      "Les animés utilisent vos critères de langue habituels. Les addons Stremio se configurent dans Sources.",
                      "Anime uses your usual language criteria. Configure Stremio addons in Sources.",
                    )}{" "}
                    <Link className="underline" to="/remix/sources?source=stremio">
                      {L("Gérer les sources Stremio", "Manage Stremio sources")}
                    </Link>
                  </p>
                </>
              ) : null}
              {content !== "musique" &&
              content !== "livres-audio" &&
              content !== "bibliotheques" ? (
                <JukeboxQuickSetup />
              ) : null}
              {content !== "musique" && content !== "livres-audio" && content !== "bibliotheques"
                ? current.features
                    .filter((f) => f.id === "librarysort" || f.id === "jellyfinlatest")
                    .map((f) => renderFeature(f))
                : null}
              {content !== "musique" &&
              content !== "livres-audio" &&
              content !== "bibliotheques" &&
              mode === "expert" ? (
                <XperienceImport />
              ) : null}
              {content === "bibliotheques" ? (
                <div className="space-y-3 rounded-lg border border-border bg-bg-subtle p-4">
                  <h2 className="text-base font-semibold">
                    {L(
                      "Un espace commun pour les bibliothèques",
                      "One workspace for all libraries",
                    )}
                  </h2>
                  <p className="text-sm text-fg-muted">
                    {L(
                      "Les bibliothèques Ether filtrent les sources et montrent les titres qui apparaîtront. Les bibliothèques Remix associent ces collections aux bibliothèques publiées dans Plex et les autres applications. Les deux réglages restent distincts, mais se gèrent maintenant au même endroit.",
                      "Ether libraries filter sources and show which titles will appear. Remix libraries associate those collections with libraries published to Plex and other apps. The two settings stay distinct, but are now managed from one place.",
                    )}
                  </p>
                  <Link
                    to="/libraries?view=remix"
                    className="inline-flex w-fit items-center rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-fg hover:bg-primary/90"
                  >
                    {L("Gérer les bibliothèques", "Manage libraries")}
                  </Link>
                </div>
              ) : null}
              {content === "musique" ? (
                <>
                  {viewNav(
                    [
                      { key: "explorer", fr: "Explorer la musique", en: "Explore music" },
                      { key: "gestion", fr: "Playlists et accès", en: "Playlists and access" },
                    ],
                    params.get("music") === "explorer" ? "explorer" : "gestion",
                    "music",
                    L("Navigation musicale", "Music navigation"),
                  )}
                  {params.get("music") !== "explorer" ? (
                    <>
                      <MusicMap />
                      {musicPart("content")}
                    </>
                  ) : (
                    <MusicExplorer />
                  )}
                </>
              ) : content !== "livres-audio" && content !== "bibliotheques" ? (
                <ThemeLibraries
                  key={content}
                  preset={content === "animes" ? "anime" : undefined}
                  mediaType={
                    content === "films" ? "movie" : content === "series" ? "show" : undefined
                  }
                />
              ) : null}
            </>
          ) : null}
          {tab === "lecture" && view === "vostfr" ? <VostfrTitles /> : null}
          {tab === "lecture" && view === "soustitres" ? (
            <>
              <CollapsibleBlock
                title={L("SubSense : recherche de sous-titres", "SubSense: subtitle search")}
                id="subsense-integration"
              >
                <Subsense />
              </CollapsibleBlock>
              <CollapsibleBlock title="SubMaker" id="submaker-integration">
                {current.features.filter((f) => f.id === "submaker").map((f) => renderFeature(f))}
                <Submaker />
              </CollapsibleBlock>
            </>
          ) : null}
          {tab === "lecture" && view === "qualite" ? (
            <>
              <div hidden={mode !== "expert"}>
                <CollapsibleBlock
                  title={L("Profils de qualité des releases", "Release quality profiles")}
                >
                  <QualityProfiles onMode={setQualityActive} />
                </CollapsibleBlock>
              </div>
              {qualityActive ? (
                <p className="rounded border border-border p-3 text-sm">
                  {L(
                    "Critères simples désactivés : les profils de qualité les remplacent. Le nombre minimum de releases reste applicable.",
                    "Simple criteria disabled: quality profiles replace them. The minimum release count still applies.",
                  )}
                </p>
              ) : null}
              {mode === "expert" ? <ThemeLibraries exceptionsOnly /> : null}
            </>
          ) : null}
          {tab === "apercu" ? (
            view === "resume" ? (
              <>
                <IndexerDetails part="summary" />
                <IndexedReleases
                  pre={
                    current.features.find((f) => f.id === "predb")?.status as PreStatus | undefined
                  }
                />
              </>
            ) : view === "catalogue" ? (
              <>
                <IndexerDetails part="catalogue" />
                <ReleaseLibraryDashboard compact />
              </>
            ) : view === "recherches" ? (
              <IndexerDetails part="searches" />
            ) : (
              <>
                <StatisticsPeriod />
                <SourceStatistics view={view === "usage" ? "usage" : "statistics"} />
              </>
            )
          ) : null}
          {tab !== "sources" &&
          tab !== "contenus" &&
          tab !== "indexation" &&
          (tab !== "lecture" || view === "qualite" || view === "continuer") &&
          (tab !== "visuels" || view === "affiches")
            ? featuresOfTab(tab, current.features)
                .filter(
                  (f) =>
                    tab !== "lecture" ||
                    (f.id !== "submaker" && (f.id === "continuewatch") === (view === "continuer")),
                )
                .map((f) => renderFeature(f))
            : null}
          {tab === "visuels" && view === "cartes" ? (
            <>
              <div className="flex justify-end">
                <LayoutTemplates />
              </div>
              <DiscoveryCardsSetup />
            </>
          ) : null}
          {tab === "visuels" && view === "affiches" ? (
            <p className="text-sm text-fg-muted">
              {L(
                "Les fournisseurs d’affiches (PostersPlus, XRDB, RPDB, BetterPosters, Pictorium, TOP Posters…) se connectent dans Intégrations. Le thème de la console reste dans le bouton Apparence, en haut de l’écran.",
                "Poster providers (PostersPlus, XRDB, RPDB, BetterPosters, Pictorium, TOP Posters…) are connected in Integrations. The console theme stays under the Appearance button at the top of the screen.",
              )}{" "}
              <Link className="underline" to="/services">
                {L("Configurer les fournisseurs", "Configure providers")}
              </Link>
            </p>
          ) : null}
          {tab === "suivi" ? musicPart("tracking") : null}
        </div>
      </CollapsibleSections.Provider>
      <SaveBar
        dirty={changed}
        saving={saving}
        error={error}
        onSave={save}
        onDiscard={() => {
          reset();
          setResets([]);
          setError(null);
        }}
      />
    </RemixFrame>
  );
}

function FeatureSection({
  feature,
  placement = "content",
  draft,
  resets,
  onChange,
  onReset,
}: {
  feature: Feature;
  placement?: "source" | "content" | "tracking";
  draft: Record<string, string>;
  resets: string[];
  onChange: (key: string, value: string) => void;
  onReset: (field: Field) => void;
}) {
  const visibleFields = isOn(draft.PSE_INDEXER_PASSIVE)
    ? feature.fields.filter(
        ({ key }) => !key.startsWith("PSE_INDEXER") || key === "PSE_INDEXER_PASSIVE",
      )
    : feature.fields;
  const basic = visibleFields.filter(
    (fd) => !fd.advanced && !fd.community && !alkoSearchHidden(fd.key, feature.fields, draft),
  );
  const advanced = visibleFields.filter((fd) => fd.advanced);
  const row = (fd: Field) => (
    <SettingsRow
      key={fd.key}
      setting={`pse-${fd.key.toLowerCase()}`}
      stacked={
        fd.kind === "multi" ||
        (fd.kind === "filter" && fd.key === "PSE_PLAYABLE_FILTER") ||
        fd.kind === "feeds" ||
        (fd.kind === "url" && feature.id !== "seerrcatalog")
      }
      title={
        <span className="flex flex-wrap items-center gap-2" title={fd.key}>
          {T(fd.label)}
          <SourceBadge field={fd} pendingReset={resets.includes(fd.key)} />
        </span>
      }
      description={
        <>
          {T(fd.help)}
          <SourceHosting source={fd.key} />
        </>
      }
      control={
        <div
          className={
            feature.id === "seerrcatalog"
              ? "flex w-full items-center gap-2 sm:w-auto"
              : "flex flex-wrap items-center gap-2"
          }
        >
          <Control
            draft={draft}
            field={fd}
            value={draft[fd.key] ?? ""}
            onChange={(v) => onChange(fd.key, v)}
          />
          {fd.source === "console" && !resets.includes(fd.key) ? (
            <Button
              variant="ghost"
              size="sm"
              title={L(
                "Revenir à la variable d'environnement ou à la valeur par défaut",
                "Go back to the environment variable or the default",
              )}
              onClick={() => onReset(fd)}
            >
              <RotateCcw size={14} />
            </Button>
          ) : null}
          {fd.community ||
          fd.key === "PSE_MUSIC_HIFI_URL" ||
          fd.key === "PSE_MUSIC_ECLIPSE_URL" ||
          fd.key === "PSE_MUSIC_ALLDEBRID" ||
          fd.key === "PSE_MUSIC_REALDEBRID" ||
          fd.key === "PSE_MUSIC_DMM" ||
          fd.key === "PSE_MUSIC_TORBOX" ? (
            <MusicTest field={fd.key} url={draft[fd.key] ?? fd.value ?? ""} />
          ) : null}
        </div>
      }
    />
  );
  if (feature.id === "music" && placement === "source")
    return (
      <MusicSourceSettings
        fields={feature.fields.map((fd) => ({
          key: fd.key,
          value: draft[fd.key] ?? fd.value ?? "",
          advanced: fd.advanced,
          community: fd.community,
          control: row(fd),
        }))}
      />
    );
  if (feature.id === "jellyfinlatest")
    return (
      <div id="pse-jellyfinlatest">
        <SettingsSection title={T(feature.title)} description={T(feature.description)}>
          <JellyfinLatestFilters />
        </SettingsSection>
      </div>
    );
  if (feature.id === "sfr")
    return (
      <div id="pse-sfr">
        <SettingsSection title={T(feature.title)} description={T(feature.description)}>
          <StatusLine feature={feature} />
          {basic.map(row)}
          <SfrHelp />
          {advanced.length ? (
            <details className="border-t border-border">
              <summary className="cursor-pointer select-none px-4 py-3 text-sm font-medium text-fg-muted hover:text-fg">
                {L("Options avancées", "Advanced options")} ({advanced.length})
              </summary>
              {advanced.map(row)}
            </details>
          ) : null}
        </SettingsSection>
      </div>
    );
  return (
    <div id={`pse-${feature.id}`}>
      <SettingsSection title={T(feature.title)} description={T(feature.description)}>
        {feature.id === "torrent" ? <HydranosHelp /> : null}
        {feature.id !== "music" || placement === "content" ? (
          <StatusLine feature={feature} />
        ) : null}
        {basic.map(row)}
        {feature.id === "seerrcatalog" ? <SeerrCatalogHelp status={feature.status} /> : null}
        {feature.id === "torrent" ? <TorrentStatus status={feature.status} /> : null}
        {feature.id === "amule" || feature.id === "slskd" ? <PeerStatus kind={feature.id} /> : null}
        {feature.id === "xdcc" ? <XdccStatus status={feature.status} /> : null}
        {feature.id === "ftp" ? <FtpStatus status={feature.status} /> : null}
        {feature.id === "alko" ? <AlkoStatus status={feature.status} /> : null}
        {feature.id === "scrob" ? <ScrobLinks /> : null}
        {feature.id === "music" && placement === "content" ? (
          <>
            <MusicAccess />
            <MusicPlaylists />
          </>
        ) : null}
        {advanced.length ? (
          <details className="border-t border-border">
            <summary className="cursor-pointer select-none px-4 py-3 text-sm font-medium text-fg-muted hover:text-fg">
              {L("Options avancées", "Advanced options")} ({advanced.length})
            </summary>
            {advanced.map(row)}
          </details>
        ) : null}
      </SettingsSection>
    </div>
  );
}

// « Appliquer aussi à la recherche » n'est montré que si « uniquement les
// Alkodiques » est coché pour le même type.
function alkoSearchHidden(key: string, fields: Field[], draft: Record<string, string>) {
  if (!key.startsWith("PSE_ALKO_ONLY_SEARCH_")) return false;
  const parent = key.replace("_SEARCH", "");
  return (draft[parent] ?? fields.find((f) => f.key === parent)?.value) !== "on";
}

function SourceBadge({ field, pendingReset }: { field: Field; pendingReset: boolean }) {
  if (pendingReset)
    return <Badge variant="warning">{L("Réinitialisé à l'enregistrement", "Reset on save")}</Badge>;
  if (field.source === "console") return <Badge variant="info">{L("Console", "Console")}</Badge>;
  if (field.source === "env")
    return <Badge variant="secondary">{L("Variable d'environnement", "Environment")}</Badge>;
  return null;
}

function Control({
  draft,
  field,
  value,
  onChange,
}: {
  draft: Record<string, string>;
  field: Field;
  value: string;
  onChange: (value: string) => void;
}) {
  const label = T(field.label);
  if (field.key === "PSE_INDEXER_SOURCES")
    return (
      <ImportedSources
        key={draft.PSE_INDEXER_STAGED}
        staged={draft.PSE_INDEXER_STAGED?.trim().toLowerCase() === "on"}
        daily={Number(draft.PSE_INDEXER_DAILY || 1000)}
        value={value}
        options={field.options ?? []}
        onChange={onChange}
      />
    );
  switch (field.kind) {
    case "toggle":
      return (
        <Switch
          aria-label={label}
          checked={
            field.key === "PSE_INDEXER_PASSIVE" || field.key === "PSE_INDEXER"
              ? isOn(value)
              : value === "on"
          }
          onChange={(e) => onChange(e.currentTarget.checked ? "on" : "off")}
        />
      );
    case "select":
      return (
        <Select
          aria-label={label}
          className="h-9 w-auto min-w-56 max-w-full text-sm sm:max-w-md"
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          {(field.options ?? []).map((o) => (
            <option key={o.value} value={o.value}>
              {T(o.label)}
            </option>
          ))}
        </Select>
      );
    case "feeds":
      return <PreFeedsControl value={value} onChange={onChange} label={label} />;
    case "multi":
      return <MultiControl field={field} value={value} onChange={onChange} />;
    case "number":
      return (
        <Input
          aria-label={label}
          type="number"
          className="h-9 w-32"
          min={field.min}
          max={field.max}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    case "filter":
      // Seul le critère de lecture a le panneau Langues / Résolution ; les autres
      // champs « filter » (hôte, dossiers, ratio…) sont du texte libre.
      if (field.key === "PSE_PLAYABLE_FILTER")
        return <FilterControl value={value} onChange={onChange} />;
      return (
        <Input
          aria-label={label}
          className="h-9 w-full min-w-48 text-base sm:w-72 sm:text-base"
          placeholder={field.placeholder}
          value={value}
          spellCheck={false}
          autoComplete="off"
          onChange={(e) => onChange(e.target.value)}
        />
      );
    case "secret":
      // Mot de passe : le serveur ne renvoie qu'un masque, jamais la valeur.
      return (
        <Input
          aria-label={label}
          type="password"
          className="h-9 w-full min-w-48 text-base sm:w-72 sm:text-base"
          value={value}
          autoComplete="new-password"
          spellCheck={false}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    default:
      return (
        <Input
          aria-label={label}
          className={
            field.key.startsWith("PSE_SEERRCATALOG_")
              ? "h-9 min-w-0 flex-1 sm:w-96 sm:flex-none"
              : field.kind === "url"
                ? "h-9 w-full min-w-72"
                : "h-9 w-full min-w-48 text-base sm:w-72 sm:text-base"
          }
          placeholder={field.placeholder}
          value={value}
          spellCheck={false}
          autoComplete="off"
          onChange={(e) => onChange(e.target.value)}
        />
      );
  }
}

const splitList = (v: string) =>
  v
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);

function MultiControl({
  field,
  value,
  onChange,
}: {
  field: Field;
  value: string;
  onChange: (value: string) => void;
}) {
  const indexedTypes = field.key === "PSE_INDEXER_TYPES";
  const selected = splitList(indexedTypes ? indexTypes(value) : value);
  const options = [...(field.options ?? [])];
  // Un identifiant enregistré mais absent de la configuration reste visible.
  for (const v of selected)
    if (!options.some((o) => o.value === v)) options.push({ value: v, label: { fr: v, en: v } });
  if (options.length === 0)
    return (
      <span className="text-sm text-fg-muted">
        {L("Aucun indexeur configuré.", "No indexer configured.")}
      </span>
    );
  return (
    <div
      className={
        field.key === "PSE_INDEXER_SOURCES"
          ? "flex flex-col items-start gap-2"
          : "flex flex-wrap gap-x-5 gap-y-2"
      }
    >
      {options.map((o) => (
        <label key={o.value} className="flex items-center gap-2 text-sm">
          <Checkbox
            checked={selected.includes(o.value)}
            disabled={indexedTypes && selected.length === 1 && selected[0] === o.value}
            onChange={(e) => {
              const on = e.currentTarget.checked;
              const next = on ? [...selected, o.value] : selected.filter((s) => s !== o.value);
              // Conserve l'ordre des options pour une valeur stable.
              onChange(
                options
                  .map((x) => x.value)
                  .filter((x) => next.includes(x))
                  .join(","),
              );
            }}
          />
          {T(o.label)}
        </label>
      ))}
    </div>
  );
}

// --- critères du catalogue « lisible uniquement » ---

interface Criteria {
  lang: string[];
  min: string;
  max: string;
  codec: string[];
  cached: boolean;
  other: string[];
}

const LANGS: [string, string, string][] = [
  [
    "fr",
    "Français (toute VF : FRENCH, TRUEFRENCH, VFF, VFQ, VFi, VF, VOF, VF2)",
    "French (any dub: FRENCH, TRUEFRENCH, VFF, VFQ, VFi, VF, VOF, VF2)",
  ],
  ["vff", "VFF / TRUEFRENCH (France)", "VFF / TRUEFRENCH (France)"],
  ["vfq", "VFQ (Québec)", "VFQ (Québec)"],
  ["vfi", "VFi (internationale)", "VFi (international)"],
  ["multi", "MULTi", "MULTi"],
  ["en", "Anglais", "English"],
  ["vostfr", "VOSTFR / SUBFRENCH (sous-titres français)", "VOSTFR / SUBFRENCH (French subtitles)"],
  ["vo", "VO (sans doublage annoncé)", "Original (no dub announced)"],
];
const CODECS: [string, string][] = [
  ["h264", "H.264"],
  ["hevc", "HEVC"],
  ["av1", "AV1"],
];
const HEIGHTS = ["", "480", "720", "1080", "2160"];

export function parseCriteria(raw: string): Criteria {
  const c: Criteria = { lang: [], min: "", max: "", codec: [], cached: false, other: [] };
  for (const part of raw.split(";")) {
    const p = part.trim();
    if (!p) continue;
    const [k = "", v = ""] = p.split("=", 2).map((s) => s.trim());
    switch (k.toLowerCase()) {
      case "lang":
      case "langs":
      case "languages":
        c.lang = splitList(v.toLowerCase()).map((l) => (l === "qc" ? "vfq" : l));
        break;
      case "min":
      case "minheight":
        c.min = v.replace(/p$/i, "");
        break;
      case "max":
      case "maxheight":
        c.max = v.replace(/p$/i, "");
        break;
      case "codec":
      case "codecs":
        c.codec = splitList(v.toLowerCase()).map((x) =>
          x === "x265" || x === "h265" ? "hevc" : x === "x264" ? "h264" : x,
        );
        break;
      case "cached":
        c.cached = ["1", "true", "yes", "on", "oui"].includes(v.toLowerCase());
        break;
      default:
        c.other.push(p);
    }
  }
  return c;
}

export function formatCriteria(c: Criteria): string {
  const parts: string[] = [];
  if (c.lang.length) parts.push(`lang=${c.lang.join(",")}`);
  if (c.min) parts.push(`min=${c.min}`);
  if (c.max) parts.push(`max=${c.max}`);
  if (c.codec.length) parts.push(`codec=${c.codec.join(",")}`);
  if (c.cached) parts.push("cached=1");
  parts.push(...c.other);
  return parts.join(";");
}

function toggle(list: string[], v: string, on: boolean, order: string[]): string[] {
  const next = on ? [...list.filter((x) => x !== v), v] : list.filter((x) => x !== v);
  return [...order.filter((x) => next.includes(x)), ...next.filter((x) => !order.includes(x))];
}

function FilterControl({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const c = parseCriteria(value);
  const set = (patch: Partial<Criteria>) => onChange(formatCriteria({ ...c, ...patch }));
  const height = (v: string) => (v ? `${v}p` : L("Indifférent", "Any"));
  return (
    <div className="space-y-3 text-sm">
      <Group label={L("Langues", "Languages")}>
        {LANGS.map(([code, f, e]) => (
          <label key={code} className="flex items-center gap-2">
            <Checkbox
              checked={c.lang.includes(code)}
              onChange={(ev) =>
                set({
                  lang: toggle(
                    c.lang,
                    code,
                    ev.currentTarget.checked,
                    LANGS.map((l) => l[0]),
                  ),
                })
              }
            />
            {L(f, e)}
          </label>
        ))}
      </Group>
      <Group label={L("Résolution", "Resolution")}>
        <Select
          aria-label={L("Résolution minimum", "Minimum resolution")}
          className="h-8 w-36 text-sm"
          value={c.min}
          onChange={(e) => set({ min: e.target.value })}
        >
          {HEIGHTS.map((h) => (
            <option key={h} value={h}>
              {L("min. ", "min. ") + height(h)}
            </option>
          ))}
        </Select>
        <Select
          aria-label={L("Résolution maximum", "Maximum resolution")}
          className="h-8 w-36 text-sm"
          value={c.max}
          onChange={(e) => set({ max: e.target.value })}
        >
          {HEIGHTS.map((h) => (
            <option key={h} value={h}>
              {L("max. ", "max. ") + height(h)}
            </option>
          ))}
        </Select>
      </Group>
      <Group label={L("Codecs", "Codecs")}>
        {CODECS.map(([code, name]) => (
          <label key={code} className="flex items-center gap-2">
            <Checkbox
              checked={c.codec.includes(code)}
              onChange={(ev) =>
                set({
                  codec: toggle(
                    c.codec,
                    code,
                    ev.currentTarget.checked,
                    CODECS.map((x) => x[0]),
                  ),
                })
              }
            />
            {name}
          </label>
        ))}
      </Group>
      <label className="flex items-center gap-2">
        <Checkbox checked={c.cached} onChange={(ev) => set({ cached: ev.currentTarget.checked })} />
        {L(
          "Uniquement les releases annoncées en cache (marqueur de l'addon, non vérifié auprès du debrid)",
          "Only releases announced as cached (addon mark, not checked against the debrid service)",
        )}
      </label>
      <p className="text-xs text-fg-muted">
        {L(
          "Rien de coché : toutes les releases comptent.",
          "Nothing checked: every release counts.",
        )}{" "}
        {value ? <code>{value}</code> : null}
      </p>
    </div>
  );
}

function Group({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid gap-2 sm:grid-cols-[6rem_1fr]">
      <span className="w-24 shrink-0 text-fg-muted">{label}</span>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 [&>label]:min-w-36">
        {children}
      </div>
    </div>
  );
}

function MusicTest({ field, url }: { field: string; url: string }) {
  const [busy, setBusy] = useState(false);
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={busy || !url || url === "off"}
      onClick={async () => {
        setBusy(true);
        try {
          const r = await apiFetch<{ ok: boolean; message: string }>("/pse/music/test", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ key: field, url }),
          });
          if (r.ok) toast.success(r.message);
          else toast.error(r.message);
        } catch (e) {
          toast.error(e instanceof Error ? e.message : String(e));
        } finally {
          setBusy(false);
        }
      }}
    >
      {L("Tester", "Test")}
    </Button>
  );
}

// --- état de chaque fonction ---

/** Point d’état des onglets de Sources : seulement pour les catégories dont la fonction est connue. */
function sourceTabStatus(features: Feature[]): Record<string, "on" | "error"> {
  const out: Record<string, "on" | "error"> = {};
  const of = (ids: string[]) => features.filter((f) => ids.includes(f.id));
  const one = (id: string, failed: (s: Record<string, unknown>) => boolean) => {
    const live = of([id]).filter((f) => f.status?.active === true);
    if (live.length) out[id] = live.some((f) => failed(f.status!)) ? "error" : "on";
  };
  one("alko", (s) => (s.state as { state?: string } | undefined)?.state === "error");
  one("sfr", (s) => (s.import as { state?: string } | undefined)?.state === "error");
  for (const id of ["xdcc", "amule", "slskd", "ftp"]) one(id, () => false);
  if (of(["torrent", "torrent2", "torrent3"]).some((f) => f.status?.active === true))
    out.torrent = "on";
  return out;
}

const num = (v: unknown) => (typeof v === "number" ? v.toLocaleString(getLocale()) : "0");

function StatusLine({ feature }: { feature: Feature }) {
  const s = feature.status;
  if (!s || feature.id === "scrob") return null;
  const active = s.active === true;
  const items: ReactNode[] = [];
  if ("active" in s)
    items.push(
      <Badge key="state" variant={active ? "success" : "secondary"}>
        {active ? L("Actif", "On") : L("Inactif", "Off")}
      </Badge>,
    );
  if (feature.id === "sfr" && s.import && typeof s.import === "object") {
    const run = s.import as {
      state?: string;
      last?: number;
      releases?: number;
      titles?: number;
      error?: string;
      api?: boolean;
    };
    if (run.api && !active) {
      // Source arrêtée : ses résumés sont effacés, rien à afficher en plus de « Inactif ».
    } else if (run.api) {
      const when = run.last ? new Date(run.last * 1000).toLocaleString(getLocale()) : "";
      items.push(
        <span key="sfr">
          {run.last
            ? L(
                `${num(run.titles)} titres suivis, ${num(run.releases)} releases annoncées · dernière synchronisation : ${when}`,
                `${num(run.titles)} titles tracked, ${num(run.releases)} releases announced · last sync: ${when}`,
              )
            : L("Pas encore synchronisé", "Not synced yet")}
        </span>,
      );
      if (run.state === "error")
        items.push(
          <span key="sfr-error">{L(`Échec : ${run.error}`, `Failed: ${run.error}`)}</span>,
        );
    } else {
      if (run.state === "running")
        items.push(
          <span key="sfr">
            {L(
              `Import en cours : ${num(run.releases)} releases`,
              `Importing: ${num(run.releases)} releases`,
            )}
          </span>,
        );
      if (run.state === "ok")
        items.push(
          <span key="sfr">
            {L(
              `${num(run.releases)} releases importées pour ${num(run.titles)} titres`,
              `${num(run.releases)} releases imported for ${num(run.titles)} titles`,
            )}
          </span>,
        );
      if (run.state === "error")
        items.push(<span key="sfr">{L(`Échec : ${run.error}`, `Failed: ${run.error}`)}</span>);
    }
  }
  if (feature.id === "notify")
    items.push(
      <span key="lang">
        {s.language === "fr"
          ? L("Notifications en français", "Notifications in French")
          : L("Notifications en anglais", "Notifications in English")}
      </span>,
    );
  if (feature.id === "playable" && typeof s.titles === "number")
    items.push(
      <span key="titles">
        {L(
          `${num(s.titles)} titres lisibles (≥ ${num(s.min)} releases)`,
          `${num(s.titles)} playable titles (≥ ${num(s.min)} releases)`,
        )}
      </span>,
    );
  if (feature.id === "music") {
    const lib = (s.library ?? {}) as Record<string, number>;
    if (s.source === "eclipse" || s.source === "hifi")
      items.push(
        <span key="src">
          {s.source === "eclipse"
            ? L("Source : Deezer + addon Eclipse", "Source: Deezer + Eclipse addon")
            : L("Source : HiFi API", "Source: HiFi API")}
        </span>,
      );
    if (active)
      items.push(
        <span key="path">
          {L("Adresse Subsonic : ", "Subsonic address: ")}
          <code>{window.location.origin}</code>
        </span>,
      );
    items.push(
      <span key="lib">
        {L(
          `Bibliothèques : ${num(lib.artist)} artistes, ${num(lib.album)} albums, ${num(lib.track)} titres`,
          `Libraries: ${num(lib.artist)} artists, ${num(lib.album)} albums, ${num(lib.track)} tracks`,
        )}
      </span>,
    );
  }
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-border px-4 py-3 text-sm text-fg-muted">
      {items}
    </div>
  );
}
