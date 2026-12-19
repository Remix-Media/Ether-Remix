import { CATEGORIES } from "./navigation";
import { SourceSteps } from "./SourceSteps";
import { ActionMenu } from "../components/ActionMenu";
import { Segmented } from "../components/fields";
import { SourceNav } from "./sources/SourceNav";
import { SourcePanel } from "./sources/SourcePanel";
import type { TabState } from "./sources/StateDot";
import { ReleaseHealthSection } from "../pages/sources/ReleaseHealthSettings";
import { AudiobookTTS } from "./AudiobookTTS";
import { AudiobookSourceGuide } from "./audiobook/SourceGuide";
import { BookAcquisition } from "./BookAcquisition";
import { IndexerGroups } from "./IndexerGroups";
import { LocalMediaHealth } from "./LocalMediaHealth";
import { LocalMedia } from "./OwnedMedia";
import { CollapsibleSections, CollapsibleBlock } from "../components/CollapsibleSections";
import { AddSourceGallery, type GalleryChoice } from "../pages/sources/cards";
import type { DebridKind } from "../lib/types";
import { Button } from "@braedonsaunders/appkit-ui";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { api } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { useSearchParams } from "react-router-dom";
import { getLocale } from "../i18n";
import { ProviderImportDrawer } from "../pages/sources/ProviderImport";
import { useAppOptional } from "../app-context";
import { AddonStreamsSection, IndexerList } from "../pages/sources/Indexers";
import { DebridSources } from "../pages/sources/Debrid";
import { UsenetProviders } from "../pages/sources/Usenet";
import { IPTVProviders } from "../pages/sources/IPTV";
import { ProwlarrImport } from "../components/ProwlarrImport";
import { Drawer } from "../components/Drawer";
import { NewReleaseBudgetSection } from "../pages/libraries/browser/NewReleasesSettings";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
/** Catégories regroupées par usage ; celles de `expert` n’apparaissent qu’en mode Expert. */
const GROUPS = [
  {
    fr: "Sources de films et séries",
    en: "Movie and show sources",
    ids: ["stremio", "alko", "sfr", "indexeurs"],
  },
  { fr: "Comptes de lecture", en: "Playback accounts", ids: ["debrid", "usenet"] },
  {
    fr: "Téléchargement et partage",
    en: "Download and sharing",
    ids: ["torrent", "xdcc", "ftp", "amule", "slskd"],
  },
  { fr: "Musique", en: "Music", ids: ["musique"] },
  { fr: "Livres audio", en: "Audiobooks", ids: ["books"] },
  { fr: "Fichiers et télévision", en: "Files and TV", ids: ["local", "iptv"] },
] as const;
const EXPERT_ONLY = new Set(["indexeurs", "torrent", "xdcc", "ftp", "amule", "slskd"]);

export function RemixSources({
  simple = false,
  tabStatus,
  music,
  stremio,
  torrent,
  amule,
  slskd,
  xdcc,
  ftp,
  alko,
  sfr,
}: {
  simple?: boolean;
  /** État connu des catégories alko, sfr, torrent, xdcc, amule, slskd et ftp (calculé par la page). */
  tabStatus?: Record<string, TabState>;
  music: ReactNode;
  stremio?: ReactNode;
  torrent?: ReactNode;
  amule?: ReactNode;
  slskd?: ReactNode;
  xdcc?: ReactNode;
  ftp?: ReactNode;
  alko?: ReactNode;
  sfr?: ReactNode;
}) {
  const app = useAppOptional();
  const [providerImport, setProviderImport] = useState(false);
  const [providerVersion, setProviderVersion] = useState(0);
  const [version, setVersion] = useState(0);
  const [params, setParams] = useSearchParams();
  const raw = params.get("source");
  const category = CATEGORIES.find(([id]) => id === raw)?.[0] ?? "stremio";
  // Les ajouts et retraits se font dans des composants d'Ether qui ne préviennent
  // pas la page : les points d'état relisent la configuration à chaque changement
  // d'onglet et toutes les 20 secondes.
  const [tick, setTick] = useState(0);
  useEffect(() => {
    const timer = window.setInterval(() => setTick((t) => t + 1), 20_000);
    return () => window.clearInterval(timer);
  }, []);
  const config = useAsync(() => api.getConfig(), [providerVersion, version, category, tick]).data;
  const protocol = params.get("protocol");
  const [add, setAdd] = useState<{
    nonce: number;
    type: "stremio" | "site" | "newznab";
    aioSources?: boolean;
    protocol?: "torrent" | "usenet";
    name?: string;
  } | null>(null);
  const stremioList = useRef<HTMLDivElement>(null);
  const [savedSource, setSavedSource] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);
  const [gallery, setGallery] = useState(false);
  const [debridAdd, setDebridAdd] = useState<{ nonce: number; kind: DebridKind } | null>(null);
  const [usenetAdd, setUsenetAdd] = useState<number | null>(null);
  const indexers = config?.indexers?.filter((i) => i.enabled) ?? [];
  const known: Record<string, TabState | undefined> = { ...tabStatus };
  if (config) {
    if (indexers.some((i) => i.kind === "stremio")) known.stremio = "on";
    if (indexers.some((i) => i.kind !== "stremio")) known.indexeurs = "on";
    if (config.debrid?.providers?.some((p) => p.enabled)) known.debrid = "on";
    if (config.usenet?.providers?.some((p) => p.enabled)) known.usenet = "on";
  }
  const summary = CATEGORIES.filter(([id]) => known[id] && (!simple || !EXPERT_ONLY.has(id)));
  function select(id: string) {
    setParams((p) => {
      const next = new URLSearchParams(p);
      next.set("source", id);
      next.delete("iptvSource");
      next.delete("new");
      return next;
    });
  }
  function pick(choice: GalleryChoice) {
    const nonce = Date.now();
    setGallery(false);
    const target =
      choice.type === "debrid"
        ? "debrid"
        : choice.type === "usenet"
          ? "usenet"
          : choice.type === "iptv"
            ? "iptv"
            : choice.type === "stremio"
              ? "stremio"
              : "indexeurs";
    setParams((p) => {
      const n = new URLSearchParams(p);
      n.set("source", target);
      if (choice.type === "newznab" && choice.protocol) n.set("protocol", choice.protocol);
      n.delete("iptvSource");
      n.delete("new");
      if (choice.type === "iptv") n.set("new", choice.kind);
      return n;
    });
    if (choice.type === "debrid") setDebridAdd({ nonce, kind: choice.kind });
    else if (choice.type === "usenet") setUsenetAdd(nonce);
    else if (choice.type === "prowlarr") setImporting(true);
    else if (choice.type !== "iptv") setAdd({ nonce, ...choice });
  }
  return (
    <section className="space-y-5" aria-label={L("Gestion des sources", "Source management")}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-3xl text-sm text-fg-muted">
          {simple
            ? L(
                "Ajoutez ici d’où viennent vos films, séries et musique. Commencez par « Ajouter une source ».",
                "Add where your movies, shows and music come from. Start with “Add a source”.",
              )
            : L(
                "Une configuration unique pour Ether et Remix. Les comptes, manifests et priorités sont partagés avec la lecture ; l’indexation en arrière-plan se règle séparément.",
                "One configuration shared by Ether and Remix. Accounts, manifests and priorities are shared with playback; background indexing is configured separately.",
              )}
        </p>
        <div className="flex flex-wrap gap-2">
          {(category === "debrid" || category === "usenet") && (
            <Button variant="outline" onClick={() => setProviderImport(true)}>
              {L("Importer des fournisseurs", "Import providers")}
            </Button>
          )}
          <Button onClick={() => setGallery(true)}>
            {L("Ajouter une source", "Add a source")}
          </Button>
        </div>
      </div>
      <SourceSteps current="sources" compact />
      {providerImport && (
        <ProviderImportDrawer
          open
          onClose={() => setProviderImport(false)}
          onImported={() => {
            setProviderVersion((v) => v + 1);
            void app?.refreshDashboard();
          }}
        />
      )}
      <div className="grid gap-5 lg:grid-cols-[14rem_minmax(0,1fr)] lg:items-start">
        <SourceNav
          groups={GROUPS.map((group) => ({
            fr: group.fr,
            en: group.en,
            items: group.ids
              .map((id) => CATEGORIES.find(([key]) => key === id)!)
              .filter(([id]) => !simple || !EXPERT_ONLY.has(id) || id === category),
          })).filter((group) => group.items.length)}
          summary={summary}
          current={category}
          known={known}
          onSelect={select}
        />
        <div className="min-w-0 space-y-5">
          {simple ? null : (
            <p className="text-xs text-fg-muted">
              {L("Contenus concernés : ", "Relevant content: ")}
              {(category === "local"
                ? [L("Vidéos", "Videos"), L("Musique", "Music")]
                : category === "musique"
                  ? [L("Musique", "Music")]
                  : category === "iptv"
                    ? [L("Télévision en direct", "Live TV")]
                    : ["xdcc", "ftp", "alko", "amule", "slskd"].includes(category)
                      ? [
                          L("Films", "Movies"),
                          L("Séries (épisodes SxxEyy)", "Shows (SxxEyy episodes)"),
                        ]
                      : [
                          L("Films", "Movies"),
                          L("Séries", "Shows"),
                          L("Animes", "Anime"),
                          ...(category === "debrid" ||
                          (category === "indexeurs" && protocol !== "usenet")
                            ? [L("Musique via debrid", "Music via debrid")]
                            : category === "torrent"
                              ? [L("Musique", "Music")]
                              : []),
                        ]
              ).join(", ")}
              {". "}
              {L(
                "Selon les contenus disponibles chez le fournisseur.",
                "Subject to the provider’s available content.",
              )}
            </p>
          )}
          <CollapsibleSections.Provider value={false}>
            {category === "stremio" ? (
              <>
                <a
                  href="https://stremiofr.me/"
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-sm underline"
                >
                  {L(
                    "Trouver une instance publique sur StremioFR",
                    "Find a public instance on StremioFR",
                  )}
                </a>
                <div ref={stremioList}>
                  {savedSource ? (
                    <p role="status" className="mb-3 text-sm text-fg-muted">
                      {L(
                        `Source « ${savedSource} » enregistrée dans Modules Stremio.`,
                        `Source “${savedSource}” saved in Stremio addons.`,
                      )}
                    </p>
                  ) : null}
                  <IndexerList
                    view="stremio"
                    addRequest={add}
                    onSaved={(name) => {
                      setSavedSource(name);
                      const panel = stremioList.current?.querySelector("details");
                      if (panel) panel.open = true;
                      stremioList.current?.scrollIntoView?.({
                        block: "nearest",
                        behavior: "smooth",
                      });
                    }}
                  />
                </div>
                {simple ? null : (
                  <h2 className="pt-2 text-sm font-semibold text-fg">
                    {L("Intégrations complémentaires", "Complementary integrations")}
                  </h2>
                )}
                {!simple && <AddonStreamsSection />}
                {simple ? null : (
                  <CollapsibleBlock title="Seedstrem" id="seedstrem-integration">
                    <div className="space-y-4 p-4 text-sm">
                      <p className="text-fg-muted">
                        {L(
                          "Addon auto-hébergé pour les films, séries et animés : Seedstrem recherche via Prowlarr et diffuse les fichiers pendant leur téléchargement avec qBittorrent ou Deluge. Le client torrent et les fichiers restent sur l’hôte Seedstrem ; aucun volume de téléchargement à monter dans Remix.",
                          "Self-hosted addon for movies, shows and anime: Seedstrem searches Prowlarr and streams files while qBittorrent or Deluge downloads them. The torrent client and files stay on the Seedstrem host; Remix needs no download volume.",
                        )}
                      </p>
                      <p className="text-fg-muted">
                        {L(
                          "Ajoutez le manifeste de votre instance, accessible depuis Remix. Une fois enregistrée, elle apparaît dans « Modules Stremio » ci-dessus, où vous pouvez la modifier. La recherche ne lance pas de téléchargement ; l’ouverture du flux peut en lancer un. Les liens Seedstrem ne sont ouverts qu’à la lecture, sauf si vous autorisez explicitement leur ouverture pour vérifier la disponibilité. L’option « Source de dernier recours à la lecture » garde les recherches et l’indexation actives.",
                          "Add your instance’s manifest, reachable from Remix. Once saved, it appears in “Stremio addons” above, where you can edit it. Searching does not start downloads; opening a stream can. Seedstrem links open for playback, or for availability checks if explicitly enabled. The “Last-resort playback source” option keeps search and indexing enabled.",
                        )}
                      </p>
                      <div className="flex flex-wrap items-center gap-4">
                        <Button
                          variant="outline"
                          onClick={() =>
                            setAdd({ nonce: Date.now(), type: "stremio", name: "Seedstrem" })
                          }
                        >
                          {L("Ajouter mon instance Seedstrem", "Add my Seedstrem instance")}
                        </Button>
                        <a
                          className="underline"
                          href="https://github.com/kipsilabs/seedstrem"
                          target="_blank"
                          rel="noreferrer"
                        >
                          {L("GitHub / auto-hébergement", "GitHub / self-hosting")}
                        </a>
                      </div>
                    </div>
                  </CollapsibleBlock>
                )}
                {simple ? null : stremio}
              </>
            ) : null}
            {category === "indexeurs" ? (
              <>
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <Segmented
                    ariaLabel={L("Protocoles des indexeurs", "Indexer protocols")}
                    value={(protocol ?? "all") as "all" | "torrent" | "usenet"}
                    onChange={(id) =>
                      setParams((p) => {
                        const n = new URLSearchParams(p);
                        n.set("protocol", id);
                        return n;
                      })
                    }
                    options={[
                      { value: "all", label: L("Tous", "All") },
                      { value: "torrent", label: "BitTorrent" },
                      { value: "usenet", label: L("Fournisseurs Usenet", "Usenet providers") },
                    ]}
                  />
                  <ActionMenu
                    variant="outline"
                    size="md"
                    label={L("Ajouter un indexeur", "Add an indexer")}
                    items={[
                      {
                        key: "prowlarr",
                        label: L("Importer depuis Prowlarr", "Import from Prowlarr"),
                        onSelect: () => setImporting(true),
                      },
                      {
                        key: "aiosources",
                        label: L("Ajouter AIOSources", "Add AIOSources"),
                        onSelect: () =>
                          pick({ type: "newznab", protocol: "torrent", aioSources: true }),
                      },
                      {
                        key: "jackett",
                        label: L("Ajouter un tracker Jackett", "Add a Jackett tracker"),
                        onSelect: () => pick({ type: "newznab", protocol: "torrent" }),
                      },
                      {
                        key: "nzbhydra",
                        label: L("Ajouter NZBHydra2", "Add NZBHydra2"),
                        onSelect: () => pick({ type: "newznab", protocol: "usenet" }),
                      },
                    ]}
                  >
                    {L("Ajouter un indexeur", "Add an indexer")}
                  </ActionMenu>
                </div>
                <IndexerGroups
                  key={protocol ?? "all"}
                  view={
                    protocol === "torrent"
                      ? "bittorrent"
                      : protocol === "usenet"
                        ? "usenet-indexers"
                        : "indexers"
                  }
                  version={version}
                  addRequest={add}
                />
                <NewReleaseBudgetSection />
              </>
            ) : null}
            {category === "debrid" ? (
              <SourcePanel title="Debrid">
                <DebridSources addKind={debridAdd} importVersion={providerVersion} />
              </SourcePanel>
            ) : null}
            {category === "usenet" ? (
              <>
                <SourcePanel title="Usenet">
                  <UsenetProviders addNonce={usenetAdd} importVersion={providerVersion} />
                </SourcePanel>
                <CollapsibleBlock
                  title={L("État des publications", "Release health")}
                  open={params.get("section") === "release-health"}
                >
                  <ReleaseHealthSection part="hub" />
                </CollapsibleBlock>
              </>
            ) : null}
            {category === "iptv" ? (
              <SourcePanel title="IPTV">
                <IPTVProviders sourceParam="iptvSource" />
              </SourcePanel>
            ) : null}
            {category === "torrent" ? torrent : null}
            {category === "amule" ? amule : null}
            {category === "slskd" ? slskd : null}
            {category === "xdcc" ? xdcc : null}
            {category === "ftp" ? ftp : null}
            {category === "alko" ? alko : null}
            {category === "sfr" ? sfr : null}
            {category === "musique" ? <>{music}</> : null}
            {category === "books" ? (
              <>
                <SourcePanel title={L("Catalogues", "Catalogues")}>
                  <AudiobookSourceGuide />
                </SourcePanel>
                <SourcePanel title={L("Acquisition", "Acquisition")}>
                  <BookAcquisition />
                </SourcePanel>
                <SourcePanel title={L("Conversion EPUB", "EPUB conversion")}>
                  <AudiobookTTS settingsOnly />
                </SourcePanel>
              </>
            ) : null}
            {category === "local" ? (
              <>
                <SourcePanel title={L("Dossiers", "Folders")}>
                  <LocalMedia />
                </SourcePanel>
                <CollapsibleBlock
                  id="local-media-health"
                  lazy
                  title={L("Santé des médias locaux", "Local media health")}
                >
                  <LocalMediaHealth />
                </CollapsibleBlock>
              </>
            ) : null}
          </CollapsibleSections.Provider>
        </div>
      </div>
      <AddSourceGallery open={gallery} onClose={() => setGallery(false)} onPick={pick} />
      <Drawer
        open={importing}
        onClose={() => setImporting(false)}
        title={L("Importer depuis Prowlarr", "Import from Prowlarr")}
        size="lg"
      >
        <ProwlarrImport onImported={() => setVersion((v) => v + 1)} />
      </Drawer>
    </section>
  );
}
