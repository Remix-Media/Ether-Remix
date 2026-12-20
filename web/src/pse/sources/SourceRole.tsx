import { getLocale } from "../../i18n";
import { CATEGORIES } from "../navigation";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

/** Phrase de rôle par catégorie : une source trouve, un compte de lecture lit. */
const NOTES: Record<string, { fr: string; en: string; links: readonly string[] }> = {
  alko: {
    fr: "Ses fichiers vérifiés sont lus par votre débrideur.",
    en: "Its verified files are played by your debrid.",
    links: ["debrid"],
  },
  sfr: {
    fr: "Ses torrents sont lus par votre débrideur.",
    en: "Its torrents are played by your debrid.",
    links: ["debrid"],
  },
  indexeurs: {
    fr: "Leurs torrents sont lus par votre débrideur, leurs résultats Usenet par votre fournisseur Usenet.",
    en: "Their torrents are played by your debrid, their Usenet results by your Usenet provider.",
    links: ["debrid", "usenet"],
  },
  debrid: {
    fr: "Lit les torrents trouvés par StreamFusion Reborn et vos indexeurs, et les fichiers des Alkodiques.",
    en: "Plays the torrents found by StreamFusion Reborn and your indexers, and the Alkodiques files.",
    links: ["sfr", "indexeurs", "alko"],
  },
  usenet: {
    fr: "Lit les résultats de vos indexeurs Usenet.",
    en: "Plays the results of your Usenet indexers.",
    links: ["indexeurs"],
  },
};

/** Dit qui fournit et qui lit, avec un lien vers l’autre bout de la chaîne. */
export function SourceRole({
  category,
  onSelect,
}: {
  category: string;
  onSelect: (id: string) => void;
}) {
  const note = NOTES[category];
  if (!note) return null;
  return (
    <p className="text-sm text-fg-muted">
      {L(note.fr, note.en)} {L("Voir :", "See:")}{" "}
      {note.links.map((id, i) => {
        const [, fr, en] = CATEGORIES.find(([key]) => key === id)!;
        return (
          <span key={id}>
            {i ? ", " : ""}
            <button type="button" className="underline" onClick={() => onSelect(id)}>
              {L(fr, en)}
            </button>
          </span>
        );
      })}
      .
    </p>
  );
}
