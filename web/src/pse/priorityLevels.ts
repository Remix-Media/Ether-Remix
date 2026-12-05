import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export type TargetKind = "collection" | "library" | "ether";

export const levelOptions = () => [
  { value: 0, label: L("Normale", "Normal") },
  {
    value: 1,
    label: L(
      "Prioritaire (sans release : retente après 1 jour)",
      "High (no release: retry after 1 day)",
    ),
  },
  {
    value: 2,
    label: L(
      "Maximale (sans release : retente après 6 h)",
      "Maximum (no release: retry after 6 h)",
    ),
  },
];
