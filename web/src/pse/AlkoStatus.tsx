import { useEffect, useState } from "react";
import { Badge, Button, toast } from "@braedonsaunders/appkit-ui";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export function alkoRejectionText(reason: string): string {
  const labels: Record<string, [string, string]> = {
    invalid_file: ["Fichier ou lien invalide", "Invalid file or link"],
    episode_out_of_bounds: ["Numéro d'épisode hors limites", "Episode number out of bounds"],
    missing_catalogue_identity: [
      "Identité du catalogue indisponible",
      "Catalogue identity unavailable",
    ],
    identifier_conflict: ["Identifiants contradictoires", "Conflicting identifiers"],
    year_conflict: ["Année contradictoire", "Conflicting year"],
    episode_conflict: ["Épisode contradictoire", "Conflicting episode"],
    media_type_conflict: ["Type de média contradictoire", "Conflicting media type"],
    ambiguous_collection: ["Collection ambiguë", "Ambiguous collection"],
    placeholder: ["Résultat factice", "Placeholder result"],
    quality_policy: ["Règles de qualité", "Quality rules"],
    playable_filter: ["Filtre de disponibilité", "Availability filter"],
    french_catalogue_filter: ["Filtre français du catalogue", "French catalogue filter"],
    unconfirmed_title: ["Titre non confirmé", "Unconfirmed title"],
    unconfirmed_year: ["Année non confirmée", "Unconfirmed year"],
    unconfirmed_series_year: ["Année de série non confirmée", "Unconfirmed series year"],
  };
  const label = labels[reason];
  return label ? L(...label) : L("Autre rejet", "Other rejection");
}

export interface AlkoState {
  state: "idle" | "syncing" | "error";
  phase?: "full" | "incremental" | "publish";
  read?: number;
  files: number;
  movies: number;
  episodes: number;
  published: number;
  pending?: number;
  rejected?: number;
  reasons?: Record<string, number>;
  last?: number;
  lastFull?: number;
  journal?: "ok" | "waiting" | "inactive";
  seq?: number;
  langFR: boolean;
  every: number;
  error?: string;
}

export interface AlkoImport {
  running: boolean;
  pending: number;
  imported: number;
  notFound: number;
  failed: number;
  unmatched: number;
  problem?: "tmdb" | "unavailable";
}

interface TestResult {
  ok: boolean;
  message: string;
  code?: string;
}

/** Messages génériques : le serveur ne renvoie qu'un code, jamais l'adresse, la clé ni un lien. */
export function alkoErrorText(code: string): string {
  switch (code) {
    case "key":
      return L(
        "Clé de lecture refusée : recopiez celle de la page /admin/api-keys#alko de StreamFusion.",
        "Read key refused: copy the one from StreamFusion’s /admin/api-keys#alko page.",
      );
    case "old":
      return L(
        "API absente : StreamFusion est trop ancien ou la lecture ALKO est désactivée (SFR_ALKO_ENABLED).",
        "API not found: StreamFusion is too old or ALKO reading is disabled (SFR_ALKO_ENABLED).",
      );
    case "views":
      return L(
        "Les vues Alkodiques de StreamFusion sont indisponibles (migration non appliquée ?).",
        "StreamFusion’s Alkodiques views are unavailable (migration not applied?).",
      );
    case "unreachable":
      return L(
        "StreamFusion injoignable : vérifiez l’adresse et le réseau Docker commun.",
        "StreamFusion unreachable: check the address and the shared Docker network.",
      );
    case "params":
    case "protocol":
      return L("Réponse inattendue de StreamFusion.", "Unexpected response from StreamFusion.");
  }
  return L("Synchronisation interrompue (voir les journaux).", "Sync interrupted (see the logs).");
}

function when(unix?: number): string {
  if (!unix) return "—";
  return new Date(unix * 1000).toLocaleString(getLocale());
}

function phaseText(s: AlkoState): string {
  if (s.phase === "full")
    return L(
      `Lecture complète du catalogue : ${s.read ?? 0} fichiers lus`,
      `Full catalogue read: ${s.read ?? 0} files read`,
    );
  if (s.phase === "publish")
    return L("Publication dans le catalogue…", "Publishing to the catalogue…");
  return L("Suivi des modifications…", "Following changes…");
}

function journalText(j?: string): [string, "success" | "warning" | "secondary"] {
  switch (j) {
    case "ok":
      return [L("Journal à jour", "Journal up to date"), "success"];
    case "waiting":
      return [
        L(
          "Journal en retard : relecture complète si l’écart dure",
          "Journal behind: full re-read if it persists",
        ),
        "warning",
      ];
    case "inactive":
      return [
        L(
          "Journal inactif côté StreamFusion : relecture complète périodique",
          "Journal inactive on StreamFusion: periodic full re-read",
        ),
        "warning",
      ];
  }
  return [L("Journal inconnu", "Journal unknown"), "secondary"];
}

async function post<T>(path: string): Promise<T> {
  return apiFetch<T>(`/pse/alko/${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
}

// Panneau de la source Alkodiques (API StreamFusion) : test de l'API, fichiers
// du miroir local, état du journal et dernière erreur générique. La clé et
// les liens ne transitent jamais ici.
export function AlkoStatus({ status }: { status?: Record<string, unknown> }) {
  const [fresh, setFresh] = useState<Record<string, unknown>>();
  const [busy, setBusy] = useState(false);
  const [testing, setTesting] = useState(false);
  const [test, setTest] = useState<TestResult>();
  // Tout l'état relu remplace celui de la page : synchronisation, filtre et import.
  const current = fresh ?? status;
  const state = current?.state as AlkoState | undefined;
  useEffect(() => setFresh(undefined), [status]);
  const active = current?.active === true;
  const problem = typeof current?.problem === "string" ? current.problem : "";
  const only = current?.only as { movie?: boolean; show?: boolean } | undefined;
  const imported = current?.import as AlkoImport | undefined;
  const working = imported?.running === true || state?.state === "syncing";

  async function refresh() {
    setBusy(true);
    try {
      const doc = await apiFetch<{ features: { id: string; status?: Record<string, unknown> }[] }>(
        "/pse/",
      );
      const next = doc.features.find((f) => f.id === "alko")?.status;
      if (next) setFresh(next);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function runTest() {
    setTesting(true);
    try {
      setTest(await post<TestResult>("test"));
    } catch (e) {
      setTest({ ok: false, message: (e as Error).message });
    } finally {
      setTesting(false);
    }
  }

  async function sync() {
    try {
      const res = await post<{ ok: boolean; message?: string }>("sync");
      if (!res.ok) toast.error(res.message ?? L("Synchronisation impossible", "Sync failed"));
      else toast.success(L("Synchronisation lancée", "Sync started"));
      setTimeout(() => void refresh(), 1500);
    } catch (e) {
      toast.error((e as Error).message);
    }
  }

  // Suivi sans clic tant qu'un import ou une synchronisation tourne.
  useEffect(() => {
    if (!working) return;
    const timer = setInterval(() => void refresh(), 10_000);
    return () => clearInterval(timer);
  }, [working]);

  const [journalLabel, journalVariant] = journalText(state?.journal);
  return (
    <div className="space-y-4 border-b border-border px-4 py-3 text-sm">
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="secondary" disabled={testing} onClick={() => void runTest()}>
          {testing ? L("Test…", "Testing…") : L("Tester la connexion", "Test connection")}
        </Button>
        {active ? (
          <>
            <Button
              size="sm"
              variant="secondary"
              disabled={state?.state === "syncing"}
              onClick={() => void sync()}
            >
              {state?.state === "syncing"
                ? L("Synchronisation…", "Syncing…")
                : L("Synchroniser maintenant", "Sync now")}
            </Button>
            <Button size="sm" variant="secondary" disabled={busy} onClick={() => void refresh()}>
              {busy ? L("Actualisation…", "Refreshing…") : L("Actualiser", "Refresh")}
            </Button>
          </>
        ) : null}
        {!test ? (
          <span className="text-fg-muted">
            {L("Le test utilise les réglages enregistrés.", "The test uses the saved settings.")}
          </span>
        ) : null}
      </div>
      {test ? (
        <p role="status" className={test.ok ? "text-fg-muted" : "text-destructive"}>
          {test.message}
        </p>
      ) : null}
      {!active && problem ? (
        <p className="text-fg-muted">
          {L(`Source inactive : ${problem}.`, `Source inactive: ${problem}.`)}
        </p>
      ) : null}
      {only ? <AlkoOnly only={only} progress={imported} /> : null}
      {active && state ? (
        <ul className="space-y-1">
          <li className="flex flex-wrap items-center gap-2">
            <Badge
              variant={
                state.state === "error"
                  ? "destructive"
                  : state.state === "syncing"
                    ? "warning"
                    : "success"
              }
            >
              {state.state === "syncing"
                ? L("En cours", "Running")
                : state.state === "error"
                  ? L("Erreur", "Error")
                  : L("À jour", "Up to date")}
            </Badge>
            <span className="text-fg-muted">
              {state.state === "syncing"
                ? phaseText(state)
                : L(
                    `Dernière synchronisation : ${when(state.last)}`,
                    `Last sync: ${when(state.last)}`,
                  )}
            </span>
          </li>
          {state.error ? (
            <li className="text-destructive" role="alert">
              {alkoErrorText(state.error)}
            </li>
          ) : null}
          <li className="flex flex-wrap items-center gap-2">
            <Badge variant={state.files ? "success" : "warning"}>{L("Miroir", "Mirror")}</Badge>
            <span className="text-fg-muted">
              {L(
                `${state.files} fichiers (${state.movies} films, ${state.episodes} épisodes) · ${state.published} retenus pour votre catalogue`,
                `${state.files} files (${state.movies} movies, ${state.episodes} episodes) · ${state.published} retained for your catalogue`,
              )}
            </span>
          </li>
          <li className="text-fg-muted">
            {L(
              `${state.pending ?? 0} en attente de rapprochement · ${state.rejected ?? 0} rejetés`,
              `${state.pending ?? 0} awaiting association · ${state.rejected ?? 0} rejected`,
            )}
          </li>
          {Object.entries(state.reasons ?? {}).map(([reason, count]) => (
            <li key={reason} className="text-fg-muted">
              {alkoRejectionText(reason)} : {count}
            </li>
          ))}
          <li className="flex flex-wrap items-center gap-2">
            <Badge variant={journalVariant}>{L("Journal", "Journal")}</Badge>
            <span className="text-fg-muted">{journalLabel}</span>
          </li>
          <li className="flex flex-wrap items-center gap-2">
            <Badge variant="secondary">{L("Langue", "Language")}</Badge>
            <span className="text-fg-muted">
              {L("VF garantie par la source Alkodiques", "French audio guaranteed by Alkodiques")}
              {" · "}
              {L(
                `intervalle : ${Math.round(state.every / 60)} min · dernière relecture complète : ${when(state.lastFull)}`,
                `interval: ${Math.round(state.every / 60)} min · last full read: ${when(state.lastFull)}`,
              )}
            </span>
          </li>
        </ul>
      ) : null}
    </div>
  );
}

/** « Uniquement les Alkodiques » : types encore sans effet et import des fiches. */
function AlkoOnly({
  only,
  progress,
}: {
  only: { movie?: boolean; show?: boolean };
  progress?: AlkoImport;
}) {
  const waiting = [
    only.movie === false ? L("films", "movies") : "",
    only.show === false ? L("séries", "shows") : "",
  ].filter(Boolean);
  return (
    <div className="space-y-1">
      {waiting.length ? (
        <p role="alert" className="text-destructive">
          {L(
            `Filtre sans effet pour les ${waiting.join(", ")} : aucun titre Alkodiques publié pour le moment.`,
            `Filter not applied to ${waiting.join(", ")}: no Alkodiques title published yet.`,
          )}
        </p>
      ) : null}
      {progress ? (
        <p className="flex flex-wrap items-center gap-2">
          <Badge variant={progress.problem ? "warning" : progress.pending ? "info" : "success"}>
            {L("Fiches", "Metadata")}
          </Badge>
          <span className="text-fg-muted">
            {L(
              `${progress.pending} à importer · ${progress.imported} importées · ${progress.notFound} introuvables · ${progress.failed} en erreur · ${progress.unmatched} importées sans fichier retenu`,
              `${progress.pending} to import · ${progress.imported} imported · ${progress.notFound} not found · ${progress.failed} failed · ${progress.unmatched} imported with no accepted file`,
            )}
          </span>
        </p>
      ) : null}
      {progress?.problem ? (
        <p className="text-destructive">
          {progress.problem === "tmdb"
            ? L("Import en pause : TMDB n’est pas configuré.", "Import paused: TMDB is not set up.")
            : L(
                "Import en pause : TMDB ne répond pas, nouvel essai plus tard.",
                "Import paused: TMDB is not responding, will retry later.",
              )}
        </p>
      ) : null}
    </div>
  );
}
