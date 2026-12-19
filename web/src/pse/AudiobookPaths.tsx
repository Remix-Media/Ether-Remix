import { EbookRequests } from "./EbookRequests";
import { AudiobookTTS } from "./AudiobookTTS";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getLocale } from "../i18n";
import { librariesApi, type Library } from "../pages/libraries/api";
import { BookAcquisition } from "./BookAcquisition";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
export function AudiobookPaths({
  streaming,
  downloads,
  local,
}: {
  streaming: boolean;
  downloads: boolean;
  local: boolean;
}) {
  const [libraries, setLibraries] = useState<Library[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    const abort = new AbortController();
    librariesApi
      .list(abort.signal)
      .then((items) => {
        if (!abort.signal.aborted)
          setLibraries(items.filter((l) => l.presentations?.mediaClass === "audiobook"));
      })
      .catch((e) => {
        if (!abort.signal.aborted) setError(String(e));
      })
      .finally(() => {
        if (!abort.signal.aborted) setLoading(false);
      });
    return () => abort.abort();
  }, []);
  return (
    <section className="space-y-4 rounded border border-border p-4">
      <h3 className="font-semibold">
        {L("Rechercher et écouter en français", "Find and listen in French")}
      </h3>
      <p>
        {L(
          "Les choix ci-dessus prennent effet après enregistrement. Une fiche de catalogue ne garantit pas une version audio disponible.",
          "The options above take effect after saving. A catalog entry does not guarantee an available audio edition.",
        )}
      </p>
      {streaming && (
        <div className="space-y-2">
          <h4 className="font-medium">{L("Streaming à la demande", "On-demand streaming")}</h4>
          <p>
            {L(
              "Ether Books Remix conserve Audible France pour les fiches et LibriVox pour les lectures directes, avec des sources supplémentaires facultatives. Installez le fork Remix-Media, choisissez Français dans ses réglages et synchronisez sa bibliothèque. Recherchez ensuite un titre ou un auteur dans cette bibliothèque : le plugin peut ajouter de nouvelles fiches, au-delà de la sélection initiale.",
              "Ether Books Remix retains Audible France for metadata and LibriVox for direct playback, with optional additional sources. Install the Remix-Media fork, select French in its settings and sync its library. Then search for a title or author in that library: the plugin can discover entries beyond its initial selection.",
            )}
          </p>
          <p>
            {L(
              "Prowlarr, Jackett et les indexeurs Newznab/Torznab recherchent les versions audio (catégorie 3030). La lecture dépend ensuite du débrideur ou du moteur Usenet configuré. Le plugin exige un nom de version marqué français ; la présence réelle de livres FR dépend des indexeurs.",
              "Prowlarr, Jackett and Newznab/Torznab indexers search audio releases (category 3030). Playback then depends on the configured debrid or Usenet engine. The plugin requires French-labelled release names; actual French availability depends on your indexers.",
            )}
          </p>
          <p>
            {L(
              "Stremio / Seedstrem : Ether Books n'interroge pas les addons vidéo. Un addon doit explicitement prendre en charge les livres audio et leurs identifiants ; aucun pont automatique avec ces addons n'est actuellement proposé ici.",
              "Stremio / Seedstrem: Ether Books does not query video addons. An addon must explicitly support audiobooks and their identifiers; no automatic bridge to these addons is currently provided here.",
            )}
          </p>
          <div className="flex flex-wrap gap-4">
            <Link className="underline" to="/plugins">
              {L("Configurer le plugin", "Configure plugin")}
            </Link>
            <Link className="underline" to="/remix/sources?source=indexeurs">
              {L("Indexeurs", "Indexers")}
            </Link>
            <Link className="underline" to="/remix/sources?source=debrid">
              {L("Débrideurs", "Debrid")}
            </Link>
            <Link className="underline" to="/remix/sources?source=usenet">
              Usenet
            </Link>
          </div>
        </div>
      )}
      <p>
        {L(
          "Ouvrez une fiche de livre audio dans la bibliothèque puis son lecteur : reprise par livre, parties, marque-pages, vitesse et minuterie. Les chapitres M4B apparaissent lorsque le fichier permet leur analyse.",
          "Open an audiobook entry in its library, then its player: per-book resume, parts, bookmarks, speed and sleep timer. M4B chapters appear when the file can be probed.",
        )}
      </p>
      {local && (
        <div className="space-y-2">
          <h4 className="font-medium">{L("Vos fichiers", "Your files")}</h4>
          <p>
            {L(
              "Ajoutez le dossier monté comme source locale Livres audio. Un sous-dossier par livre permet de regrouper les parties ; M4B et MP3 sont reconnus.",
              "Add the mounted folder as an Audiobooks local source. One subfolder per book groups its parts; M4B and MP3 are supported.",
            )}
          </p>
          <Link className="underline" to="/remix/sources?source=local">
            {L("Gérer les dossiers locaux", "Manage local folders")}
          </Link>
        </div>
      )}
      <h4 className="font-medium">{L("Bibliothèques de livres audio", "Audiobook libraries")}</h4>
      {loading && <p>{L("Chargement…", "Loading…")}</p>}
      {error && <p role="alert">{error}</p>}
      {!loading && !error && libraries.length === 0 && (
        <p>
          {L(
            "Aucune bibliothèque de livres audio installée. Configurez Ether Books ou ajoutez un dossier local.",
            "No audiobook library installed. Configure Ether Books or add a local folder.",
          )}
        </p>
      )}
      <ul className="space-y-2">
        {libraries.map((lib) => (
          <li key={lib.id}>
            <Link className="underline" to={`/libraries/${lib.id}`}>
              {lib.name}
            </Link>
            {" · "}
            {lib.hidden
              ? L("masquée", "hidden")
              : L("rechercher et parcourir", "search and browse")}
            {" · "}
            <Link className="underline" to={`/libraries/${lib.id}/settings`}>
              {L("Affichage dans les clients", "Show in clients")}
            </Link>
          </li>
        ))}
      </ul>
      <EbookRequests downloads={downloads} />
      {downloads ? (
        <BookAcquisition />
      ) : (
        <p>
          {L(
            "Demandes de téléchargement désactivées. Les demandes antérieures restent consultables dans Sources > Livres audio ; toute nouvelle demande est refusée par le serveur.",
            "Download requests disabled. Earlier requests remain visible under Sources > Audiobooks; the server rejects new requests.",
          )}
        </p>
      )}
      <AudiobookTTS />
    </section>
  );
}
