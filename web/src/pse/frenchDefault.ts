/**
 * Ether-Remix : une première installation propose le français, quelle que soit
 * la langue du navigateur. Rend la liste de langues à utiliser, ou null quand
 * le serveur a déjà un choix à respecter.
 */
export function freshInstallLanguages(input: {
  setupComplete: boolean;
  remembered: string | null;
  browserLanguages: readonly string[];
  catalogLanguage: string;
  audioLanguages: readonly string[];
  subtitleLanguages: readonly string[];
  preferOriginal: boolean;
}): string[] | null {
  const catalog = input.catalogLanguage.trim();
  if (
    input.setupComplete ||
    input.preferOriginal ||
    input.audioLanguages.length > 0 ||
    input.subtitleLanguages.length > 0 ||
    (catalog !== "" && catalog !== "en-US")
  )
    return null;
  // Une langue déjà choisie dans ce navigateur l'emporte.
  if (input.remembered) return [input.remembered];
  const french = input.browserLanguages.filter((tag) => /^fr(-|$)/i.test(tag.trim()));
  return french.length ? french : ["fr-FR"];
}

interface Choice {
  console: string;
  metadata: string;
  region: string;
  audio: string;
  subtitle: string;
}

const french = (tag: string) => /^fr(-|$)/i.test(tag);

/** Français choisi : fiches, région, audio et sous-titres suivent. */
export function allFrench<T extends Choice>(choice: T): T {
  if (!french(choice.console)) return choice;
  const region = choice.region === "US" || !choice.region ? "FR" : choice.region;
  return {
    ...choice,
    region,
    metadata: french(choice.metadata) ? choice.metadata : region === "CA" ? "fr-CA" : "fr-FR",
    audio: "fr",
    subtitle: "fr",
  };
}

/**
 * Interface en français mais tout le reste aux valeurs anglaises d'origine :
 * personne ne les a choisies, on propose le français partout.
 */
export function frenchOverDefaults<T extends Choice>(choice: T): T {
  const untouched =
    choice.metadata === "en-US" && choice.audio === "en" && choice.subtitle === "en";
  return untouched ? allFrench(choice) : choice;
}
