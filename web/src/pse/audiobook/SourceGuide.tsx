import { Link } from "react-router-dom";
import { getLocale } from "../../i18n";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
export function AudiobookSourceGuide() {
  return (
    <section className="space-y-3 rounded-xl border border-border p-4">
      <h3 className="font-semibold">
        {L("Catalogues et sources audio", "Catalogues and audio sources")}
      </h3>
      <p>
        {L(
          "Ether Books 1.1 propose LibriVox. La version 1.2 en préparation ajoute Littérature Audio, Internet Archive, Audiocité, les flux Radio France, Audiobookshelf et les addons audiobook directs, chacun désactivé par défaut. Les réglages, tests de connexion, langues, priorités et permissions réseau se trouvent dans le plugin.",
          "Ether Books 1.1 offers LibriVox. The proposed 1.2 release adds Littérature Audio, Internet Archive, Audiocité, Radio France feeds, Audiobookshelf and direct audiobook addons, each off by default. Configure sources, connection tests, languages, priorities and network permissions in the plugin.",
        )}
      </p>
      <p>
        {L(
          "Audible fournit des métadonnées ; une fiche ne garantit pas une version lisible. AudioBookBay et Knaben passent par votre Jackett/Prowlarr, catégorie 3030. Aucun scraper dédié ni addon vidéo Stremio n’est nécessaire.",
          "Audible provides metadata; an entry does not guarantee playable audio. AudioBookBay and Knaben use your Jackett/Prowlarr, category 3030. No dedicated scraper or video Stremio addon is required.",
        )}
      </p>
      <div className="flex flex-wrap gap-4">
        <Link className="underline" to="/plugins/ether.books">
          {L("Configurer Ether Books", "Configure Ether Books")}
        </Link>
        <Link className="underline" to="/remix/sources?source=indexeurs">
          {L("Configurer les indexeurs", "Configure indexers")}
        </Link>
        <Link className="underline" to="/libraries">
          {L("Parcourir et écouter", "Browse and listen")}
        </Link>
      </div>
    </section>
  );
}
