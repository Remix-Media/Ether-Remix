import { Input } from "@braedonsaunders/appkit-ui";
import { getLocale } from "../../i18n";
import type { RSSProxy } from "../../lib/contract";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const sealed = (s?: string) => s?.startsWith("ether-sealed:");

export function RSSProxyFields({
  value = {},
  onChange,
  disabled = false,
}: {
  value?: RSSProxy;
  onChange: (p: RSSProxy) => void;
  disabled?: boolean;
}) {
  const custom = value.mode === "proxy" || value.mode === "mediaflow";
  return (
    <fieldset disabled={disabled} className="space-y-2 border-t border-line pt-3">
      <label className="block">
        {L("Proxy pour ce flux RSS", "Proxy for this RSS feed")}
        <select
          className="block w-full rounded border border-line bg-surface p-2"
          value={value.mode ?? ""}
          onChange={(e) => onChange({ mode: e.target.value as RSSProxy["mode"] })}
        >
          <option value="">
            {L("Utiliser le réglage global des indexeurs", "Use global indexer settings")}
          </option>
          <option value="direct">
            {L("Aucun proxy — connexion directe", "No proxy — direct connection")}
          </option>
          <option value="proxy">
            {L("Proxy HTTP, HTTPS ou SOCKS5", "HTTP, HTTPS or SOCKS5 proxy")}
          </option>
          <option value="mediaflow">{L("Relais MediaFlow", "MediaFlow relay")}</option>
        </select>
      </label>
      {custom && (
        <>
          <label className="block">
            {L("Adresse du proxy ou du relais", "Proxy or relay address")}
            <Input
              type="password"
              autoComplete="off"
              required={!sealed(value.url)}
              value={sealed(value.url) ? "" : (value.url ?? "")}
              placeholder={
                sealed(value.url)
                  ? L(
                      "Adresse enregistrée ; saisir pour remplacer",
                      "Address saved; type to replace",
                    )
                  : "https://…"
              }
              onChange={(e) =>
                onChange({
                  ...value,
                  url: e.target.value,
                  auth: sealed(value.auth) ? "" : value.auth,
                })
              }
            />
          </label>
          <label className="block">
            {value.mode === "mediaflow"
              ? L("Mot de passe API MediaFlow", "MediaFlow API password")
              : L(
                  "Identifiants du proxy (utilisateur:mot de passe)",
                  "Proxy credentials (user:password)",
                )}
            <Input
              type="password"
              autoComplete="new-password"
              required={value.mode === "mediaflow" && !sealed(value.auth)}
              value={sealed(value.auth) ? "" : (value.auth ?? "")}
              placeholder={
                sealed(value.auth)
                  ? L(
                      "Identifiants enregistrés ; saisir pour remplacer",
                      "Credentials saved; type to replace",
                    )
                  : ""
              }
              onChange={(e) => onChange({ ...value, auth: e.target.value })}
            />
          </label>
          <p className="text-xs text-fg-muted">
            {L(
              "Sans identifiants dans l’adresse. Le test, les actualisations et les liens NZB retenus utilisent cette sortie, sans repli direct en cas d’échec. Adresse et identifiants sont chiffrés après enregistrement.",
              "Do not include credentials in the address. Tests, refreshes and retained NZB links use this route, without direct fallback on failure. Address and credentials are encrypted after saving.",
            )}
          </p>
        </>
      )}
      {value.mode === "direct" && (
        <p className="text-xs text-fg-muted">
          {L(
            "Ce choix ignore le proxy global des indexeurs pour ce flux.",
            "This overrides the global indexer proxy for this feed.",
          )}
        </p>
      )}
    </fieldset>
  );
}
