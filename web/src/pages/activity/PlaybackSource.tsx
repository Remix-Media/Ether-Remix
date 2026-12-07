import { getLocale } from "../../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
// Origin is the opened service, never a guess based on enabled accounts.
const debridNames =
  /^(real-?debrid|alldebrid|torbox|premiumize|debrid-?link|offcloud|debridge|debrid)$/i;
export function playbackSourceText(p: {
  sourceIndexer?: string;
  origin?: string;
  debrid?: string;
}) {
  const origin = p.origin?.trim() || "";
  const debrid = p.debrid?.trim() || (debridNames.test(origin) ? origin : "");
  const source = p.sourceIndexer?.trim() || (!debrid ? origin : "");
  return [
    source ? `${L("Source", "Source")} : ${source}` : L("Source inconnue", "Unknown source"),
    debrid
      ? `${L("Débrideur", "Debrid")} : ${debrid}`
      : source && origin && source !== origin
        ? `${L("Diffusion", "Delivery")} : ${origin}`
        : "",
  ]
    .filter(Boolean)
    .join(" · ");
}
export function PlaybackSource({
  value,
  onScrim = false,
}: {
  value: { sourceIndexer?: string; origin?: string; debrid?: string };
  onScrim?: boolean;
}) {
  return (
    <p
      className={
        onScrim ? "break-words text-xs text-on-scrim/75" : "break-words text-xs text-fg-muted"
      }
    >
      {playbackSourceText(value)}
    </p>
  );
}
