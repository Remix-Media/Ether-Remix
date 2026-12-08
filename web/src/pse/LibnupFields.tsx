import { Button, Input, Select, Switch } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";
import type { DebridProvider, LibnupOptions } from "../lib/types";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
export const emptyLibnup: LibnupOptions = {
  torrent: false,
  usenet: false,
  ddl: false,
  availableOnly: false,
  playback: "native",
  usenetRetention: "keep",
  torrentRetention: "keep",
  freeSpaceGB: 0,
};
export interface LibnupStatus {
  deletions?: { media: string; reason: string; protocol: string; bytes: number; at: number }[];
  account: {
    plan: { id: string; expires_at: string };
    storage: { used: number; total: number };
    quotas: Record<string, { used: number; remaining: number | null; unlimited: boolean }>;
    key: { scope: string };
  };
  jobs: {
    key: string;
    release: string;
    source: string;
    protocol: string;
    protected: boolean;
    file?: string;
    playbackMode?: string;
    job: {
      id: string;
      status: string;
      progress: number | null;
      speed: number | null;
      eta: number | null;
      error?: { code: string } | null;
    };
  }[];
}
const GB = (v: number) => `${(v / 1e9).toFixed(2)} Go`;
export function LibnupFields({
  provider,
  onChange,
  saved,
  preview,
}: {
  provider: DebridProvider;
  onChange: (v: LibnupOptions) => void;
  saved: boolean;
  preview?: LibnupStatus;
}) {
  const value = { ...emptyLibnup, ...provider.libnup };
  const set = (p: Partial<LibnupOptions>) => onChange({ ...value, ...p });
  const [status, setStatus] = useState<LibnupStatus | undefined>(preview);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [ddlLink, setDdlLink] = useState("");
  const [ddlName, setDdlName] = useState("");
  const path = `/libnup/${encodeURIComponent(provider.id)}`;
  async function refresh() {
    setBusy(true);
    setError("");
    try {
      setStatus(await apiFetch<LibnupStatus>(`${path}/status`));
    } catch {
      setError(
        L(
          "Impossible de lire le compte Libnup. Vérifiez la clé et l'abonnement.",
          "Cannot read the Libnup account. Check the key and subscription.",
        ),
      );
    } finally {
      setBusy(false);
    }
  }
  async function protect(key: string, protectedValue: boolean) {
    setBusy(true);
    try {
      await apiFetch(`${path}/protect`, {
        method: "POST",
        body: JSON.stringify({ key, protected: protectedValue }),
      });
      await refresh();
    } catch {
      setError(L("Protection non enregistrée.", "Protection could not be saved."));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="space-y-4 rounded-lg border border-border p-4" aria-label="Libnup">
      <h3 className="font-semibold">
        Libnup · {L("Bêta · désactivé par défaut", "Beta · disabled by default")}
      </h3>
      <p className="text-sm text-fg-muted">
        {L(
          "Prowlarr, Jackett et NZBHydra2 fournissent les releases et les fichiers. Remix envoie le fichier sélectionné à Libnup pour téléchargement distant.",
          "Prowlarr, Jackett and NZBHydra2 provide releases and files. Remix uploads the selected file to Libnup for remote download.",
        )}
      </p>
      <div className="flex flex-wrap gap-5">
        {(
          [
            ["torrent", "BitTorrent / Magnet"],
            ["usenet", "Usenet / NZB"],
            ["ddl", "DDL"],
          ] as const
        ).map(([field, label]) => (
          <label key={field} className="flex items-center gap-2 text-sm">
            <Switch
              checked={value[field]}
              onChange={(e) => set({ [field]: e.currentTarget.checked })}
            />
            {label}
          </label>
        ))}
      </div>
      <label className="flex items-center gap-2 text-sm">
        <Switch
          checked={value.availableOnly}
          onChange={(e) => set({ availableOnly: e.currentTarget.checked })}
        />
        {L(
          "Utiliser uniquement les fichiers déjà disponibles sur ce compte",
          "Use only files already available on this account",
        )}
      </label>
      <p className="text-xs text-fg-muted">
        {L(
          "La disponibilité concerne ce compte, jamais un cache global. Pour un NZB, seuls les jobs déjà suivis par Remix sont réutilisables.",
          "Availability belongs to this account, never a global cache. For NZBs, only jobs already tracked by Remix can be reused.",
        )}
      </p>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="min-w-0 space-y-1 text-sm">
          {L("Lecture", "Playback")}
          <Select
            className="w-full min-w-0 max-w-full"
            aria-label={L("Lecture", "Playback")}
            value={value.playback}
            onChange={(e) => set({ playback: e.target.value })}
          >
            <option value="native">API native Libnup</option>
            <option value="stremio">Stremio</option>
            <option value="hybrid">{L("Hybride", "Hybrid")}</option>
          </Select>
        </label>
        {value.playback !== "native" ? (
          <label className="min-w-0 space-y-1 text-sm">
            {L(
              "Identifiant de la source Stremio Libnup personnelle",
              "Personal Libnup Stremio source ID",
            )}
            <Input
              value={value.stremioSourceId ?? ""}
              onChange={(e) => set({ stremioSourceId: e.target.value })}
            />
            <span className="text-xs text-fg-muted">
              {L(
                "Ajoutez d'abord votre manifeste personnel dans Sources → Indexeurs. Seul un flux identifiant le même fichier distant est accepté.",
                "First add your personal manifest in Sources → Indexers. Only a stream identifying the same remote file is accepted.",
              )}
            </span>
          </label>
        ) : null}
        <label className="min-w-0 space-y-1 text-sm">
          {L("Marge libre (Go)", "Free space margin (GB)")}
          <Input
            type="number"
            min="0"
            value={value.freeSpaceGB}
            onChange={(e) => set({ freeSpaceGB: Math.max(0, Number(e.target.value)) })}
          />
        </label>
        <label className="min-w-0 space-y-1 text-sm">
          {L("Conservation Usenet", "Usenet retention")}
          <Select
            className="w-full min-w-0 max-w-full"
            aria-label={L("Conservation Usenet", "Usenet retention")}
            value={value.usenetRetention}
            onChange={(e) => set({ usenetRetention: e.target.value })}
          >
            <option value="keep">{L("Conserver", "Keep")}</option>
            <option value="watched">
              {L("Supprimer après visionnage complet", "Delete after complete viewing")}
            </option>
          </Select>
        </label>
        <label className="min-w-0 space-y-1 text-sm">
          {L("Conservation BitTorrent", "BitTorrent retention")}
          <Select
            className="w-full min-w-0 max-w-full"
            aria-label={L("Conservation BitTorrent", "BitTorrent retention")}
            value={value.torrentRetention}
            onChange={(e) => set({ torrentRetention: e.target.value })}
          >
            <option value="keep">{L("Conserver et seeder", "Keep and seed")}</option>
            <option value="watched">
              {L("Supprimer après visionnage complet", "Delete after complete viewing")}
            </option>
            <option value="fifo">
              {L(
                "Supprimer les plus anciens si espace insuffisant",
                "Delete oldest when storage is full",
              )}
            </option>
          </Select>
        </label>
      </div>
      <p className="text-xs text-fg-muted">
        {L(
          "Les suppressions concernent uniquement les fichiers uniques ajoutés par Remix, jamais une lecture active, un pack ou un élément protégé.",
          "Deletion only applies to single-file items added by Remix, never an active stream, pack or protected item.",
        )}
      </p>
      {value.ddl ? (
        <div className="space-y-2 rounded border border-border p-3">
          <h4 className="font-medium">{L("Envoyer un lien DDL", "Submit a DDL link")}</h4>
          <Input
            aria-label={L("Nom du téléchargement DDL", "DDL download name")}
            value={ddlName}
            onChange={(e) => setDdlName(e.target.value)}
            placeholder={L("Nom du média", "Media name")}
          />
          <Input
            type="password"
            autoComplete="off"
            aria-label={L("Lien DDL", "DDL link")}
            value={ddlLink}
            onChange={(e) => setDdlLink(e.target.value)}
            placeholder="https://…"
          />
          <Button
            variant="outline"
            disabled={!saved || busy || !ddlName || !ddlLink || Boolean(preview)}
            onClick={async () => {
              setBusy(true);
              try {
                await apiFetch(`${path}/add-link`, {
                  method: "POST",
                  body: JSON.stringify({ name: ddlName, link: ddlLink }),
                });
                setDdlLink("");
                await refresh();
              } catch {
                setError(
                  L(
                    "Envoi DDL refusé. Consultez le compte avant de réessayer.",
                    "DDL submission refused. Check the account before retrying.",
                  ),
                );
              } finally {
                setBusy(false);
              }
            }}
          >
            {L("Envoyer à Libnup", "Send to Libnup")}
          </Button>
        </div>
      ) : null}
      <Button
        variant="outline"
        className="h-auto whitespace-normal text-left"
        disabled={!saved || busy || Boolean(preview)}
        onClick={() => void refresh()}
      >
        {L(
          "Actualiser stockage, quotas et téléchargements",
          "Refresh storage, quotas and downloads",
        )}
      </Button>
      {!saved ? (
        <p className="text-xs text-fg-muted">
          {L(
            "Enregistrez le compte avant de lire son stockage.",
            "Save the account before reading its storage.",
          )}
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      ) : null}
      {status ? (
        <>
          <div className="rounded border border-border p-3 text-sm space-y-2">
            <p>
              <strong>
                {L("Abonnement", "Plan")}: {status.account.plan.id}
              </strong>{" "}
              · {L("Expiration", "Expires")}: {status.account.plan.expires_at}
            </p>
            <p>
              {L("Stockage utilisé", "Used storage")}: {GB(status.account.storage.used)} /{" "}
              {GB(status.account.storage.total)} · {L("Disponible", "Available")}:{" "}
              {GB(Math.max(0, status.account.storage.total - status.account.storage.used))}
            </p>
            <progress
              className="w-full"
              max={status.account.storage.total || 1}
              value={status.account.storage.used}
            />
            <div className="flex flex-wrap gap-4">
              {Object.entries(status.account.quotas).map(([key, q]) => (
                <p key={key}>
                  {key}: {q.used} {L("utilisés", "used")} ·{" "}
                  {q.unlimited
                    ? L("illimité", "unlimited")
                    : `${q.remaining ?? "?"} ${L("restants", "remaining")}`}
                </p>
              ))}
            </div>
          </div>
          <h4 className="font-medium">{L("Téléchargements Libnup", "Libnup downloads")}</h4>
          <div className="space-y-2">
            {status.jobs.length === 0 ? (
              <p className="text-sm text-fg-muted">
                {L("Aucun job suivi par Remix.", "No jobs tracked by Remix.")}
              </p>
            ) : (
              status.jobs.map((j) => (
                <article key={j.key} className="space-y-2 rounded border border-border p-3 text-sm">
                  <p className="font-medium">{j.release}</p>
                  <p className="text-fg-muted">
                    {j.source} · {j.protocol} · Libnup · {j.playbackMode === "stremio" ? "Stremio" : "API"}
                  </p>
                  <p>
                    {j.job.status} · {j.job.progress ?? "?"}% ·{" "}
                    {j.job.speed == null ? "—" : `${(j.job.speed / 1e6).toFixed(1)} MB/s`} · ETA{" "}
                    {j.job.eta == null ? "—" : `${j.job.eta}s`}
                  </p>
                  {j.file ? <p className="break-all text-fg-muted">{j.file}</p> : null}
                  <progress className="w-full" max="100" value={j.job.progress ?? 0} />
                  {j.job.error ? <p role="alert">{j.job.error.code}</p> : null}
                  <div className="flex flex-wrap gap-2">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={busy || Boolean(preview)}
                      onClick={() => void protect(j.key, !j.protected)}
                    >
                      {j.protected
                        ? L("Épinglé · retirer la protection", "Pinned · remove protection")
                        : L("Protéger / épingler", "Protect / pin")}
                    </Button>
                    <Button size="sm" variant="outline" disabled>
                      {L("Suppression désactivée", "Deletion disabled")}
                    </Button>
                  </div>
                </article>
              ))
            )}
          </div>
          <details className="rounded border border-border p-3 text-sm">
            <summary>{L("Journal des suppressions", "Deletion log")}</summary>
            {status.deletions?.length ? (
              status.deletions.map((d, i) => (
                <p key={i}>
                  {new Date(d.at * 1000).toLocaleString()} · {d.media} · {d.protocol} · {d.reason} ·{" "}
                  {GB(d.bytes)}
                </p>
              ))
            ) : (
              <p>{L("Aucune suppression enregistrée.", "No deletions recorded.")}</p>
            )}
          </details>
        </>
      ) : null}
    </section>
  );
}
