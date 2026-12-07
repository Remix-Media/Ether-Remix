import { getLocale } from "../i18n";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export function HydranosHelp() {
  return (
    <p className="px-4 py-3 text-sm text-fg-muted">
      <strong>Hydranos</strong> ·{" "}
      {L(
        "Client BitTorrent compatible avec Remix via son API qBittorrent. Sélectionnez ",
        "BitTorrent client compatible with Remix through its qBittorrent API. Select ",
      )}
      <a
        className="underline"
        href="https://github.com/Kheopsian/Hydranos"
        target="_blank"
        rel="noreferrer"
      >
        Hydranos
      </a>
      {L(
        " ci-dessous, puis renseignez son adresse et sa clé d’API ou les identifiants administrateur. ",
        " below, then enter its address and API key or admin credentials. ",
      )}
      <a
        className="underline"
        href="https://github.com/Aerya/Hydranos"
        target="_blank"
        rel="noreferrer"
      >
        {L("Fork avec options.", "Fork with options.")}
      </a>
    </p>
  );
}
