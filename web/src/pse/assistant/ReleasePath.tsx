import { useState } from "react";
import { apiFetch } from "../../lib/api";
import { useAsync } from "../../lib/hooks";
import type { UsageReport } from "../../pages/sources/IndexerUsage";
import { NewTab, Pick, label, type Choices } from "./controls";
import { guides } from "./guides";
import { answersFor, L, unique, type Medium } from "./model";
import type { indexingState } from "./inventory";
import type { Result } from "./paths";

type State = ReturnType<typeof indexingState>;
type Video = "movie" | "show" | "anime";
type Counts = { titles: number; alko: number };
type Coverage = {
  movie: Counts;
  anime: Counts;
  show: Counts & { complete: number; unknown: number; missingEpisodes: number };
};
const isVideo = (m: Medium): m is Video => m === "movie" || m === "show" || m === "anime";

function Catalogue({ media, alko }: { media: Video[]; alko: boolean }) {
  const [data, setData] = useState<Coverage>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const measure = async () => {
    setBusy(true);
    setError(false);
    try {
      const current = await apiFetch<Coverage>("/pse/indexer/coverage");
      if (
        !media.every(
          (k) => Number.isFinite(current?.[k]?.titles) && Number.isFinite(current?.[k]?.alko),
        )
      )
        throw new Error();
      setData(current);
    } catch {
      setError(true);
      setData(undefined);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="ra-stack">
      <div className="ra-row">
        <button type="button" disabled={busy} onClick={measure}>
          {busy
            ? L("Calcul en cours…", "Counting…")
            : L("Compter les titres du catalogue", "Count catalogue titles")}
        </button>
        <small>{L("Lecture de la base locale uniquement.", "Local database only.")}</small>
      </div>
      <div aria-live="polite">
        {error && (
          <p>
            {L(
              "Couverture inconnue. Réessayez après la synchronisation.",
              "Unknown coverage. Try again after syncing.",
            )}
          </p>
        )}
        {data && (
          <>
            {media.map((k) => (
              <p key={k}>
                <strong>{label(k)}</strong> · {data[k].titles}{" "}
                {L("titres au catalogue", "catalogue titles")}
                {alko && (
                  <>
                    {" "}
                    · {data[k].alko}{" "}
                    {L("avec référence Alkodiques", "with an Alkodiques reference")} ·{" "}
                    {Math.max(0, data[k].titles - data[k].alko)}{" "}
                    {L("sans référence Alkodiques", "without an Alkodiques reference")}
                  </>
                )}
              </p>
            ))}
            {alko && media.includes("show") && data.show.alko > 0 && (
              <p>
                {L("Parmi les séries référencées, ", "Among shows with references, ")}
                {data.show.complete} {L("complètes", "complete")} · {data.show.unknown}{" "}
                {L("à couverture inconnue", "with unknown coverage")} · {data.show.missingEpisodes}{" "}
                {L(
                  "épisodes manquants confirmés hors spéciaux.",
                  "confirmed missing regular episodes.",
                )}
              </p>
            )}
            <small>
              {L(
                "Catalogue navigable avant les filtres de bibliothèque. Les animés peuvent aussi figurer dans les films et séries. Une référence ne garantit pas la lecture.",
                "Browsable catalogue before library filters. Anime may also appear under movies and shows. A reference does not guarantee playback.",
              )}
            </small>
          </>
        )}
      </div>
    </div>
  );
}

function Budgets({ rows }: { rows: State["gateways"] }) {
  const usage = useAsync((signal) => apiFetch<UsageReport>("/indexer-usage", { signal }), [rows]);
  return (
    <div className="ra-stack">
      <h4>{L("Quels indexeurs autoriser ?", "Which indexers should be allowed?")}</h4>
      <p>
        {L(
          "Cochez uniquement les sources souhaitées dans l’éditeur. Les recherches et la relève RSS partagent une limite glissante. Un grab récupère un fichier torrent ou NZB. Les autres applications peuvent aussi consommer le quota.",
          "Check only the sources you want in the editor. Searches and RSS polling share a rolling limit. A grab retrieves a torrent or NZB file. Other apps may also use this quota.",
        )}
      </p>
      {!rows.length && (
        <p>
          {L(
            "Aucune source compatible importée. Vérifiez le protocole et synchronisez Prowlarr avant de choisir.",
            "No compatible sources imported. Check protocols and sync Prowlarr before choosing.",
          )}
        </p>
      )}
      <div className="ra-budgets">
        {rows.map((row) => {
          const record = usage.data?.indexers?.find((r) => r.id === row.id);
          const window = record?.prowlarrWindow;
          const paused = record?.health === "paused" || record?.health === "rate_limited";
          const headroom =
            window && window.windowHours && window.queryLimit > 0
              ? paused || !row.enabled
                ? 0
                : Math.max(
                    0,
                    Math.min(
                      window.backgroundLimit - window.backgroundQueries,
                      window.queryLimit - window.queries,
                      row.cap - (row.today ?? 0),
                      record?.today && record.totalCap
                        ? record.totalCap - record.today.hits - record.today.grabs
                        : Infinity,
                    ),
                  )
              : undefined;
          return (
            <div className="ra-budget" key={row.id}>
              <strong>
                {row.name} · {row.torrent ? "Torznab" : "Newznab"}
              </strong>
              <span>
                {!row.enabled
                  ? L("Désactivé", "Disabled")
                  : paused
                    ? L("En pause", "Paused")
                    : row.selected
                      ? L("Sélection enregistrée", "Saved selection")
                      : L("Non sélectionné", "Unselected")}
              </span>
              <small>{row.remote}</small>
              {row.local && <small>{row.local}</small>}
              <small>
                {row.detail}
                {row.today !== undefined && (
                  <>
                    {" "}
                    · {row.today} {L("déjà utilisées aujourd’hui", "used today")}
                  </>
                )}
              </small>
              <small>
                {window?.windowHours
                  ? L("Utilisés par Remix sur la période", "Remix usage in this window") +
                    " · " +
                    window.queries +
                    L(" recherches dont ", " searches including ") +
                    window.backgroundQueries +
                    " / " +
                    window.backgroundLimit +
                    L(" en arrière-plan", " in background") +
                    " · " +
                    window.grabs +
                    " grabs"
                  : L("Consommation glissante inconnue", "Rolling usage unknown")}
              </small>
              {headroom !== undefined && (
                <small>
                  {L(
                    "Budget de fond restant estimé, hors autres applications",
                    "Estimated remaining background budget, excluding other apps",
                  )}{" "}
                  · {headroom}
                </small>
              )}
            </div>
          );
        })}
      </div>
      <NewTab to={guides.pro.to}>{L("Vérifier mes indexeurs", "Review indexers")}</NewTab>
    </div>
  );
}

function status(state?: State) {
  if (!state?.known) return L("État inconnu", "Unknown status");
  if (state.passive) return L("Mode passif actif", "Passive mode active");
  if (!state.automatic) return L("Recherche automatique arrêtée", "Automatic search off");
  return state.staged
    ? L("Recherche par étapes active", "Staged search active")
    : L("Recherche classique active", "Classic search active");
}

export function ReleasePath({
  c,
  result,
  state,
  review,
}: {
  c: Choices;
  result: Result;
  state?: State;
  review: boolean;
}) {
  const paths = result.paths.filter((p) => p.id === "stream" || p.id === "download");
  const media = unique(paths.flatMap((p) => p.media)).filter(isVideo);
  if (!media.length) return null;
  const has = (id: (typeof c.plan.selected)[number]) => paths.some((p) => p.selected.includes(id));
  const alko = has("alk") || c.enabled.includes("alk");
  const passive = c.plan.selected.includes("passive");
  const staged = c.plan.selected.includes("idx");
  const mode = passive ? "passive" : staged ? "staged" : null;
  const types =
    media.includes("anime") || media.length > 1
      ? "movie,show"
      : media.includes("movie")
        ? "movie"
        : "show";
  const protocols = paths
    .filter((p) => p.selected.includes("pro"))
    .map((p) => answersFor(c.plan, p.id).pro);
  const all = state?.gateways ?? [];
  const enabled = all.filter((row) => row.selected && row.enabled && row.cap > 0);
  const rows = all.filter(
    (row) =>
      c.plan.expert ||
      protocols.some(
        (value) => !value || value === "both" || value === (row.torrent ? "torrent" : "usenet"),
      ),
  );
  const quick = state?.quick;
  const names: Record<string, string> = {
    alko: "Alkodiques",
    usenet: "Usenet",
    debrid: L("Torrents via débrideur", "Torrents via debrid"),
    torrent: L("Client BitTorrent", "BitTorrent client"),
    seedstrem: "Seedstrem",
    addons: "Stremio",
  };
  const applied = passive
    ? state?.passive
    : staged
      ? state?.staged && state.automatic && !state.passive && state.types === types
      : true;
  const url = guides.idx.to + (mode ? "&indexing=" + mode + (staged ? "&types=" + types : "") : "");
  return (
    <section className="ra-panel ra-release">
      <h3>
        {review
          ? L("Avant votre premier essai", "Before your first test")
          : L("Comment repérer les nouvelles versions ?", "How should Remix find releases?")}
      </h3>
      <p>
        {L("Sur ce serveur", "On this server")} · <strong>{status(state)}</strong>
        {state?.staged && !state.passive && state.automatic && (
          <>
            {" "}
            · {enabled.length}{" "}
            {enabled.length === 1
              ? L("indexeur Prowlarr autorisé", "authorised Prowlarr indexer")
              : L("indexeurs Prowlarr autorisés", "authorised Prowlarr indexers")}
          </>
        )}
      </p>
      {!review && (
        <>
          <p>
            {L(
              "Une release est une version d’un film ou d’un épisode. Remix peut la repérer avant que vous lanciez la lecture. Ce choix concerne tout le serveur.",
              "A release is a version of a movie or episode. Remix can discover it before playback. This setting applies to the whole server.",
            )}
          </p>
          {alko && (
            <p>
              {L(
                "Les Alkodiques fournissent des références déjà vérifiées. La synchronisation utilise la clé de lecture StreamFusion Reborn. Il faudra AllDebrid pour lire ces liens.",
                "Alkodiques provides verified references. Sync uses the StreamFusion Reborn read key. Playing those links requires AllDebrid.",
              )}
            </p>
          )}
          <Catalogue media={media} alko={alko} />
          <div className="ra-row">
            <Pick
              on={passive}
              click={() => {
                if (!passive) c.toggleTool("passive");
              }}
            >
              {L("Imports seuls (conseillé)", "Imports only (recommended)")}
            </Pick>
            <Pick
              on={staged}
              click={() => {
                if (!staged) c.toggleTool("idx");
              }}
            >
              {L("Compléter les manques", "Fill gaps")}
            </Pick>
            <Pick
              on={!mode}
              click={() => {
                if (mode) c.toggleTool(passive ? "passive" : "idx");
              }}
            >
              {L("Garder mes réglages", "Keep current settings")}
            </Pick>
          </div>
        </>
      )}
      {passive && (
        <p>
          {L(
            "Le mode passif garde les imports configurés et suspend les recherches par titre et la veille Prowlarr. Remix n’interroge pas les débrideurs pour cette indexation. La lecture et les tests explicites peuvent les appeler.",
            "Passive mode keeps configured imports and pauses title searches and Prowlarr polling. Remix does not contact debrid providers for this indexing. Playback and explicit tests may contact them.",
          )}
        </p>
      )}
      {staged && (
        <>
          <p>
            {L(
              "Remix consulte les annonces PRE et les références Alkodiques, puis les résultats RSS déjà conservés. Deux noms distincts suffisent à la veille. Une demande de fichier continue si elle n’a que des annonces.",
              "Remix checks PRE announcements and Alkodiques references, then saved RSS results. Two different names suffice for monitoring. A file request continues if it only has announcements.",
            )}
          </p>
          <p>
            {L(
              "En dernier recours, seuls les indexeurs Prowlarr cochés avec un budget sont interrogés. Sans sélection, la recherche reste locale. Aucun addon ni débrideur pour cette recherche.",
              "Only checked Prowlarr indexers with a budget are queried as a last resort. With none selected the search stays local. This search uses no addons or debrid providers.",
            )}
          </p>
          {media.includes("anime") && (
            <small>
              {L(
                "L’indexeur ne sépare pas les animés des autres films et séries. Vérifiez les bibliothèques exclues avant d’autoriser une source.",
                "The indexer does not isolate anime from movies and shows. Check excluded libraries before allowing any source.",
              )}
            </small>
          )}
          {types !== "movie" && (
            <small>
              {L(
                "La veille d’une série peut commencer par son premier épisode. Elle ne valide pas toute la saison.",
                "Show monitoring can start with the first episode. It does not validate the whole season.",
              )}
            </small>
          )}
          {!review && (protocols.length > 0 || c.plan.expert) && <Budgets rows={rows} />}
        </>
      )}
      {!review && mode && (
        <>
          <p>
            {L(
              "Une annonce PRE signale une sortie sans fournir le fichier. Un flux tiers peut effectuer ses propres contrôles de cache. Désactivez-les chez le fournisseur si nécessaire.",
              "A PRE announcement signals a release without supplying the file. Third-party feeds may run their own cache checks. Disable them at the provider if needed.",
            )}
          </p>
          <div className="ra-row">
            <NewTab to={guides.pre.to}>
              {state?.pre
                ? L("Vérifier les annonces PRE", "Review PRE feeds")
                : L("Ajouter des annonces PRE (facultatif)", "Add PRE announcements (optional)")}
            </NewTab>
            {alko && <NewTab to={guides.alk.to}>Alkodiques</NewTab>}
          </div>
        </>
      )}
      {!mode && !review && (
        <p>
          {L(
            "En cas de doute, choisissez les imports seuls. Sans import, vous pourrez toujours chercher un titre à la demande. Le mode classique peut interroger des addons reliés à vos comptes.",
            "If unsure, use imports only. Without imports you can still search on demand. Classic mode may query addons connected to your accounts.",
          )}
        </p>
      )}
      {!applied && (
        <p className="ra-warning">
          {staged &&
            state?.known &&
            state.types !== types &&
            L(
              "Les types de contenus indexés diffèrent de vos choix. ",
              "The indexed content types differ from your choices. ",
            )}
          {L(
            "Choix non confirmé sur le serveur. Dans l’onglet suivant, préparez les réglages, vérifiez-les puis enregistrez.",
            "Choice not confirmed on the server. In the next tab, prepare, review and save your settings.",
          )}
        </p>
      )}
      <div className="ra-row">
        {(!review || !applied) && (
          <NewTab to={url}>
            {L("Ouvrir les réglages d’indexation", "Open indexing settings")}
          </NewTab>
        )}
        <NewTab to="/remix/apercu?view=recherches&from=assistant">
          {L("Voir l’activité", "View activity")}
        </NewTab>
      </div>
      <h4>{L("Au clic sur Lire", "When you press Play")}</h4>
      <p>
        {quick?.order.length
          ? L("Ordre rapide enregistré", "Saved quick order") +
            " · " +
            quick.order.map((id) => names[id] ?? id).join(" → ")
          : L(
              "Vérifiez les priorités de lecture et les solutions de secours. L’ordre des essais dans l’assistant ne les modifie pas.",
              "Check playback priorities and fallbacks. The order of wizard checks does not change them.",
            )}
      </p>
      {quick?.queue && (
        <p className="ra-warning">
          {L(
            "La configuration rapide autorise la mise en file d’un téléchargement.",
            "Quick setup allows queued downloads.",
          )}
        </p>
      )}
      <div className="ra-row">
        <NewTab to={guides.prio.to}>
          {L("Vérifier les priorités de lecture", "Review playback priorities")}
        </NewTab>
      </div>
    </section>
  );
}
