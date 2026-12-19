import { CATEGORIES } from "./navigation";
import { SourceSteps } from "./SourceSteps";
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

type TabState = "on" | "error";

/** Point d’état d’un onglet ; le texte masqué le rend lisible hors couleur. */
function StateDot({ state }: { state: TabState }) {
  return (
    <>
      <span
        aria-hidden="true"
        className={`ml-1.5 size-2 shrink-0 rounded-full ${state === "error" ? "bg-destructive" : "bg-success"}`}
      />
      <span className="sr-only">
        {state === "error" ? L("erreur", "error") : L("actif", "active")}
      </span>
    </>
  );
}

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
      <div>
        <p className="text-sm text-fg-muted">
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
      </div>
      <SourceSteps current="sources" />
      <Button onClick={() => setGallery(true)}>{L("Ajouter une source", "Add a source")}</Button>
      {(category === "debrid" || category === "usenet") && (
        <Button variant="outline" onClick={() => setProviderImport(true)}>
          {L("Importer des fournisseurs", "Import providers")}
        </Button>
      )}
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
      {summary.length ? (
        <div className="space-y-1" aria-label={L("Mes sources", "My sources")} role="group">
          <p className="text-xs uppercase tracking-wide text-fg-muted">
            {L("Mes sources", "My sources")}
          </p>
          <div className="flex flex-wrap gap-2">
            {summary.map(([id, fr, en]) => (
              <Button key={id} variant="ghost" size="sm" onClick={() => select(id)}>
                {L(fr, en)}
                <StateDot state={known[id]!} />
              </Button>
            ))}
          </div>
        </div>
      ) : null}
      <nav
        role="tablist"
        className="flex flex-wrap gap-x-6 gap-y-3"
        aria-label={L("Catégories de sources", "Source categories")}
      >
        {GROUPS.map((group) => {
          const items = group.ids
            .map((id) => CATEGORIES.find(([key]) => key === id)!)
            .filter(([id]) => !simple || !EXPERT_ONLY.has(id) || id === category);
          return items.length ? (
            <div
              key={group.fr}
              role="group"
              aria-label={L(group.fr, group.en)}
              className="space-y-1"
            >
              <p aria-hidden="true" className="text-xs uppercase tracking-wide text-fg-muted">
                {L(group.fr, group.en)}
              </p>
              <div role="presentation" className="flex flex-wrap gap-2">
                {items.map(([id, fr, en]) => (
                  <Button
                    key={id}
                    variant={id === category ? "default" : "outline"}
                    size="sm"
                    role="tab"
                    aria-selected={id === category}
                    aria-pressed={id === category}
                    onClick={() => select(id)}
                  >
                    {L(fr, en)}
                    {known[id] ? <StateDot state={known[id]} /> : null}
                  </Button>
                ))}
              </div>
            </div>
          ) : null;
        })}
      </nav>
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
                  ? [L("Films", "Movies"), L("Séries (épisodes SxxEyy)", "Shows (SxxEyy episodes)")]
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
      <CollapsibleSections.Provider value={true}>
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
                  stremioList.current?.scrollIntoView?.({ block: "nearest", behavior: "smooth" });
                }}
              />
            </div>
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
            <div className="flex flex-wrap gap-2">
              <Button variant="outline" onClick={() => setImporting(true)}>
                {L("Importer depuis Prowlarr", "Import from Prowlarr")}
              </Button>
              <Button
                variant="outline"
                onClick={() => pick({ type: "newznab", protocol: "torrent", aioSources: true })}
              >
                {L("Ajouter AIOSources", "Add AIOSources")}
              </Button>
              <Button
                variant="outline"
                onClick={() => pick({ type: "newznab", protocol: "torrent" })}
              >
                {L("Ajouter un tracker Jackett", "Add a Jackett tracker")}
              </Button>
              <Button
                variant="outline"
                onClick={() => pick({ type: "newznab", protocol: "usenet" })}
              >
                {L("Ajouter NZBHydra2", "Add NZBHydra2")}
              </Button>
            </div>
            <nav
              className="flex gap-2"
              aria-label={L("Protocoles des indexeurs", "Indexer protocols")}
            >
              {[
                ["all", "Tous", "All"],
                ["torrent", "BitTorrent", "BitTorrent"],
                ["usenet", "Fournisseurs Usenet", "Usenet providers"],
              ].map(([id, fr, en]) => (
                <Button
                  key={id}
                  variant={(protocol ?? "all") === id ? "default" : "outline"}
                  onClick={() =>
                    setParams((p) => {
                      const n = new URLSearchParams(p);
                      n.set("protocol", id!);
                      return n;
                    })
                  }
                >
                  {L(fr!, en!)}
                </Button>
              ))}
            </nav>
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
          <CollapsibleBlock title="Debrid">
            <DebridSources addKind={debridAdd} importVersion={providerVersion} />
          </CollapsibleBlock>
        ) : null}
        {category === "usenet" ? (
          <>
            <CollapsibleBlock title="Usenet" open={params.get("section") !== "release-health"}>
              <UsenetProviders addNonce={usenetAdd} importVersion={providerVersion} />
            </CollapsibleBlock>
            <CollapsibleBlock
              title={L("État des publications", "Release health")}
              open={params.get("section") === "release-health"}
            >
              <ReleaseHealthSection part="hub" />
            </CollapsibleBlock>
          </>
        ) : null}
        {category === "iptv" ? (
          <CollapsibleBlock title="IPTV">
            <IPTVProviders sourceParam="iptvSource" />
          </CollapsibleBlock>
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
            <AudiobookSourceGuide />
            <BookAcquisition />
            <AudiobookTTS settingsOnly />
          </>
        ) : null}
        {category === "local" ? (
          <>
            <CollapsibleBlock title={L("Fichiers locaux", "Local files")}>
              <LocalMedia />
            </CollapsibleBlock>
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
