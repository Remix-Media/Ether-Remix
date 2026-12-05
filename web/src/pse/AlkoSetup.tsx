import { Input } from "@braedonsaunders/appkit-ui";
import { ExternalLink } from "lucide-react";
import { Field, SecretInput, TestButton, type TestState } from "../components/fields";
import { getLocale } from "../i18n";
import { api, apiFetch, errorMessage } from "../lib/api";
import type { DebridProvider, EtherConfig } from "../lib/types";
import { SourceProxyFields } from "./SourceProxyFields";
import { DEBRID_TOKEN_URL } from "../pages/sources/cards";

/** Alkodiques au premier lancement (Ether-Remix) : compte AllDebrid et API de StreamFusion. */
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export interface AlkoDraft {
  url: string;
  /** Vide : garder la clé déjà fournie au serveur. */
  key: string;
  keySet: boolean;
}

export interface AlkoTest {
  /** Valeurs essayées : toute modification périme le résultat. */
  signature: string;
  debrid: TestState;
  sfr: TestState;
}

/** Résume les valeurs essayées ou enregistrées. */
export const alkoSignature = (account: DebridProvider, draft: AlkoDraft) =>
  JSON.stringify([account.apiKey, account.proxy ?? null, draft.url.trim(), draft.key]);

export function alkoReady(account: DebridProvider | undefined, draft: AlkoDraft, test?: AlkoTest) {
  return Boolean(
    account &&
    test &&
    test.signature === alkoSignature(account, draft) &&
    test.debrid.status === "ok" &&
    test.sfr.status === "ok",
  );
}

async function run(
  call: () => Promise<{ ok: boolean; error?: string; message?: string; durationMs?: number }>,
): Promise<TestState> {
  const start = Date.now();
  try {
    const r = await call();
    return r.ok
      ? { status: "ok", durationMs: r.durationMs ?? Date.now() - start }
      : { status: "fail", message: r.error ?? r.message ?? L("Échec", "Failed") };
  } catch (e) {
    return { status: "fail", message: errorMessage(e) };
  }
}

export function AlkoSource({
  account,
  onAccount,
  draft,
  onDraft,
  test,
  onTest,
}: {
  account: DebridProvider;
  onAccount: (patch: Partial<DebridProvider>) => void;
  draft: AlkoDraft;
  onDraft: (draft: AlkoDraft) => void;
  test?: AlkoTest;
  onTest: (test: AlkoTest) => void;
}) {
  const current = test?.signature === alkoSignature(account, draft) ? test : undefined;
  const start = async () => {
    const tried = alkoSignature(account, draft);
    const running: TestState = { status: "running" };
    onTest({ signature: tried, debrid: running, sfr: running });
    const [debrid, sfr] = await Promise.all([
      run(() => api.testDebrid(account)),
      run(() =>
        apiFetch<{ ok: boolean; message: string }>("/pse/alko/test", {
          method: "POST",
          body: JSON.stringify({ url: draft.url.trim(), key: draft.key }),
        }),
      ),
    ]);
    onTest({ signature: tried, debrid, sfr });
  };
  const results: [string, TestState | undefined][] = [
    ["AllDebrid", current?.debrid],
    ["StreamFusion", current?.sfr],
  ];
  const state: TestState = !current
    ? { status: "idle" }
    : results.some(([, r]) => r?.status === "running")
      ? { status: "running" }
      : results.every(([, r]) => r?.status === "ok")
        ? { status: "ok", durationMs: 0 }
        : {
            status: "fail",
            message: results
              .flatMap(([name, r]) => (r?.status === "fail" ? [`${name} : ${r.message}`] : []))
              .join(" — "),
          };
  return (
    <div className="space-y-3">
      <Field label={L("Clé API AllDebrid", "AllDebrid API key")}>
        <SecretInput
          ariaLabel={L("Clé API AllDebrid", "AllDebrid API key")}
          value={account.apiKey}
          onChange={(apiKey) => onAccount({ apiKey })}
        />
        <a
          className="text-sm text-primary underline"
          href={DEBRID_TOKEN_URL.alldebrid}
          target="_blank"
          rel="noreferrer"
        >
          {L("Trouver ma clé AllDebrid", "Find my AllDebrid key")}{" "}
          <ExternalLink size={12} className="inline" aria-hidden />
        </a>
      </Field>
      <SourceProxyFields
        defaultOpen
        title={L("Proxy du compte · API et lecture", "Account proxy · API and playback")}
        value={account.proxy}
        onChange={(proxy) => onAccount({ proxy })}
      />
      <Field label={L("Adresse de StreamFusion", "StreamFusion address")}>
        <Input
          aria-label={L("Adresse de StreamFusion", "StreamFusion address")}
          value={draft.url}
          onChange={(e) => onDraft({ ...draft, url: e.target.value })}
        />
        <p className="text-sm text-fg-muted">
          {L(
            "L’adresse proposée convient si Remix et StreamFusion partagent un réseau Docker.",
            "The suggested address works when Remix and StreamFusion share a Docker network.",
          )}
        </p>
      </Field>
      <Field label={L("Clé de lecture StreamFusion", "StreamFusion read key")}>
        <SecretInput
          ariaLabel={L("Clé de lecture StreamFusion", "StreamFusion read key")}
          value={draft.key}
          onChange={(key) => onDraft({ ...draft, key })}
        />
        <p className="text-sm text-fg-muted">
          {draft.keySet
            ? L(
                "Une clé est déjà fournie au serveur : laissez vide pour la garder.",
                "The server already has a key: leave empty to keep it.",
              )
            : L(
                "Dans l’administration de StreamFusion, page /admin/api-keys#alko.",
                "In StreamFusion’s administration, page /admin/api-keys#alko.",
              )}
        </p>
      </Field>
      <TestButton state={state} onTest={() => void start()} />
      {current ? (
        <ul className="text-sm" aria-live="polite">
          {results.map(([name, r]) => (
            <li key={name} className={r?.status === "fail" ? "text-danger" : "text-fg-muted"}>
              {name} :{" "}
              {r?.status === "ok"
                ? L("connexion réussie", "connected")
                : r?.status === "fail"
                  ? r.message
                  : L("test en cours…", "testing…")}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

/** À l'enregistrement, Alkodiques garde son seul compte AllDebrid ; rien n'est supprimé. */
export function alkoOnly(cfg: EtherConfig, accountId: string): EtherConfig {
  const off = <T extends { enabled: boolean }>(rows: T[] | null | undefined) =>
    (rows ?? []).map((row) => ({ ...row, enabled: false }));
  return {
    ...cfg,
    usenet: { ...cfg.usenet, providers: off(cfg.usenet.providers) },
    indexers: off(cfg.indexers),
    ...(cfg.debrid && {
      debrid: {
        ...cfg.debrid,
        providers: (cfg.debrid.providers ?? []).map((d) => ({ ...d, enabled: d.id === accountId })),
      },
    }),
  };
}

/** Autres sources actives, qu'Alkodiques désactivera. */
export function alkoOtherSources(cfg: EtherConfig, accountId: string): number {
  return (
    (cfg.usenet.providers ?? []).filter((p) => p.enabled && p.host.trim()).length +
    (cfg.indexers ?? []).filter((i) => i.enabled && i.url.trim()).length +
    (cfg.debrid?.providers ?? []).filter((d) => d.enabled && d.id !== accountId && d.apiKey.trim())
      .length
  );
}

export const alkoConfirm = (count: number) =>
  L(
    `Alkodiques sera la seule source : les autres sources actives (${count}) seront désactivées, sans être supprimées. Continuer ?`,
    `Alkodiques will be the only source: the other enabled sources (${count}) will be turned off, not deleted. Continue?`,
  );

export const alkoLeaving = () =>
  L(
    "La source Alkodiques sera désactivée à l’enregistrement. Vérifiez que les sources voulues sont activées.",
    "Alkodiques will be turned off when you save. Check that the sources you want are enabled.",
  );

/**
 * Réglages posés quand Alkodiques est choisi. Une reprise avec la source déjà
 * active ne les réécrit pas : les choix faits ensuite dans la console restent.
 */
export function alkoFrench(...languages: (string | undefined)[]): boolean {
  return languages.some((language) => language?.toLowerCase().startsWith("fr"));
}

export function alkoDefaults(french: boolean): Record<string, string> {
  return {
    PSE_ALKO_ONLY_MOVIES: "on",
    PSE_ALKO_ONLY_SHOWS: "on",
    PSE_ALKO_ONLY_SEARCH_MOVIES: "on",
    PSE_ALKO_ONLY_SEARCH_SHOWS: "on",
    PSE_ALKO_LANG_FR: french ? "on" : "off",
    PSE_INDEXER: "off",
  };
}
