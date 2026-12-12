import { useEffect, useState } from "react";
import { Button } from "@braedonsaunders/appkit-ui";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
type Cache = {
  enabled: boolean;
  entries: number;
  loadedAt: string;
  loading: boolean;
  ttlHours: number;
};
type Result = { database: string; id: number; episode: number; matched: boolean };
export function AnimeMetadata({ expert }: { expert: boolean }) {
  const [cache, setCache] = useState<Cache>();
  const [tmdb, setTMDB] = useState("");
  const [season, setSeason] = useState("1");
  const [episode, setEpisode] = useState("1");
  const [results, setResults] = useState<Result[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let active = true;
    apiFetch<Cache>("/pse/anime-metadata/status")
      .then((c) => {
        if (active) setCache(c);
      })
      .catch((e) => {
        if (active) setError(String(e));
      });
    return () => {
      active = false;
    };
  }, []);
  return (
    <section className="space-y-3 rounded border border-border p-4">
      <h3 className="font-semibold">
        {L("Diagnostic des correspondances", "Mapping diagnostics")}
      </h3>
      <p className="text-sm text-fg-muted">
        {L(
          "Les métadonnées décrivent un titre ; les correspondances identifient un épisode. Elles ne garantissent pas une source de lecture. Les résumés et illustrations restent ceux du catalogue.",
          "Metadata describes a title; mappings identify an episode. Neither guarantees a playback source. Summaries and artwork remain supplied by the catalogue.",
        )}
      </p>
      {cache && (
        <p className="text-sm">
          {L("Entrées détaillées en mémoire", "Detailed entries in memory")}: {cache.entries}.{" "}
          {L("Validité du cache", "Cache lifetime")}: {cache.ttlHours} h.{" "}
          {cache.loading ? L("Chargement en cours", "Loading") : ""}
        </p>
      )}
      {expert && (
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy(true);
            setError("");
            setResults([]);
            try {
              const r = await apiFetch<{ results: Result[]; cache: Cache }>(
                "/pse/anime-metadata/lookup",
                {
                  method: "POST",
                  body: JSON.stringify({
                    tmdb: Number(tmdb),
                    season: Number(season),
                    episode: Number(episode),
                  }),
                },
              );
              setResults(r.results);
              setCache(r.cache);
            } catch (e) {
              setError(String(e));
            } finally {
              setBusy(false);
            }
          }}
        >
          {[
            {
              label: L("Identifiant TMDB de la série", "Show TMDB ID"),
              value: tmdb,
              set: setTMDB,
              min: 1,
            },
            { label: L("Saison", "Season"), value: season, set: setSeason, min: 0 },
            { label: L("Épisode", "Episode"), value: episode, set: setEpisode, min: 1 },
          ].map((f) => (
            <label key={f.label} className="grid gap-1 text-sm">
              {f.label}
              <input
                className="w-36 rounded border border-border bg-surface p-2"
                type="number"
                min={f.min}
                required
                value={f.value}
                onChange={(e) => {
                  f.set(e.target.value);
                  setResults([]);
                }}
              />
            </label>
          ))}
          <Button type="submit" disabled={busy}>
            {busy
              ? L("Vérification…", "Checking…")
              : L("Vérifier cet épisode", "Check this episode")}
          </Button>
          <p className="w-full text-sm text-fg-muted">
            {L(
              "Ce test peut actualiser le cache expiré. Il ne lance aucune recherche de release. Une absence de résultat peut signaler une ambiguïté ou un format non pris en charge, notamment les spéciaux AniDB.",
              "This test may refresh expired cache data. It never searches for releases. No match can mean ambiguity or an unsupported format, including AniDB specials.",
            )}
          </p>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
      {results.length > 0 && (
        <ul className="space-y-1">
          {results.map((r) => (
            <li key={r.database}>
              {r.database}:{" "}
              {r.matched
                ? `${r.id} · ${L("épisode", "episode")} ${r.episode}`
                : L("Aucune correspondance exploitable", "No usable mapping")}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
