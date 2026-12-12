import { useEffect, useRef, useState } from "react";
import { Button } from "@braedonsaunders/appkit-ui";
import { API_BASE, apiFetch, getToken, SESSION_HEADER } from "../lib/api";
import { getLocale } from "../i18n";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const jobStatus = (status: string) =>
  ({
    queued: L("En attente", "Queued"),
    running: L("En cours", "Running"),
    paused: L("En pause", "Paused"),
    complete: L("Terminé", "Complete"),
    error: L("Erreur", "Error"),
  })[status] ?? status;
const base = "/pse/audiobook-tts";
const field = "w-full rounded border border-border bg-surface p-2";
type Settings = { enabled: boolean; url: string; hasToken: boolean };
type Voice = { engine: string; voice: string; language: string; remote?: boolean };
type Health = {
  remoteProvider?: string;
  remoteModel?: string;
  voices: Voice[];
  storageBytes: number;
  storageLimitBytes: number;
};
type Segment = {
  idx: number;
  chapter: number;
  title: string;
  text: string;
  status: string;
  duration: number;
};
type Job = {
  id: string;
  title: string;
  status: string;
  engine: string;
  voice: string;
  spent: number;
  budget: number;
  error: string;
  segments?: Segment[];
  ready?: number;
  total?: number;
  exportReady?: boolean;
};
async function binary(path: string, init: RequestInit = {}) {
  const response = await fetch(API_BASE + base + path, {
    ...init,
    headers: { [SESSION_HEADER]: getToken(), "X-Ether-Request": "1", ...init.headers },
  });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error?.message || `HTTP ${response.status}`);
  }
  return response;
}
export function AudiobookTTS({ settingsOnly = false }: { settingsOnly?: boolean }) {
  const [settings, setSettings] = useState<Settings>({ enabled: false, url: "", hasToken: false });
  const [token, setToken] = useState("");
  const [open, setOpen] = useState(settingsOnly);
  const [health, setHealth] = useState<Health>();
  const [voices, setVoices] = useState<Voice[]>([]);
  const [selection, setSelection] = useState("");
  const [consent, setConsent] = useState(false);
  const [budget, setBudget] = useState("0");
  const [jobs, setJobs] = useState<Job[]>([]);
  const [job, setJob] = useState<Job>();
  const [active, setActive] = useState<number>();
  const [src, setSrc] = useState("");
  const objectURL = useRef("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [file, setFile] = useState<File>();
  const voice = voices.find((v) => v.engine + ":" + v.voice === selection);
  const voiceBody = {
    engine: voice?.engine,
    voice: voice?.voice,
    remoteConsent: consent,
    budget: Number(budget),
  };
  useEffect(() => {
    if (!open) return;
    let live = true;
    apiFetch<Settings>(base + "/settings")
      .then((s) => {
        if (live) setSettings(s);
      })
      .catch((e) => {
        if (live) setError(String(e));
      });
    return () => {
      live = false;
    };
  }, [open]);
  useEffect(
    () => () => {
      if (objectURL.current) URL.revokeObjectURL(objectURL.current);
    },
    [],
  );
  async function run(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }
  async function refresh(id = job?.id) {
    setJobs(await apiFetch<Job[]>(base + "/jobs"));
    if (id) setJob(await apiFetch<Job>(base + "/jobs/" + id));
  }
  async function connect() {
    const h = await apiFetch<Health>(base + "/health");
    setHealth(h);
    setVoices(h.voices);
    setSelection((s) =>
      h.voices.some((v) => v.engine + ":" + v.voice === s)
        ? s
        : h.voices[0]
          ? h.voices[0].engine + ":" + h.voices[0].voice
          : "",
    );
    await refresh();
  }
  // Poll only an opened, explicitly connected panel while a job is active.
  useEffect(() => {
    if (!health || !jobs.some((j) => ["queued", "running"].includes(j.status))) return;
    const timer = setInterval(() => {
      void refresh().catch((e) => setError(String(e)));
    }, 5000);
    return () => clearInterval(timer);
  }, [health, jobs, job?.id]);
  async function listen(segment: Segment) {
    if (!job) return;
    const blob = await (await binary(`/jobs/${job.id}/segments/${segment.idx}`)).blob();
    if (objectURL.current) URL.revokeObjectURL(objectURL.current);
    objectURL.current = URL.createObjectURL(blob);
    setSrc(objectURL.current);
    setActive(segment.idx);
  }
  async function action(value: string, chapter?: number) {
    if (!job) return;
    await apiFetch(base + `/jobs/${job.id}/action`, {
      method: "POST",
      body: JSON.stringify({ action: value, chapter }),
    });
    await refresh();
  }
  if (!open)
    return (
      <Button onClick={() => setOpen(true)}>
        {L("Conversion EPUB en audio", "EPUB to audio conversion")}
      </Button>
    );
  return (
    <section className="space-y-4 rounded border border-border p-4">
      <h3 className="font-semibold">{L("Conversion EPUB en audio", "EPUB to audio conversion")}</h3>
      <p className="text-sm text-fg-muted">
        {L(
          "Worker facultatif. Importez uniquement des EPUB que vous êtes autorisé à convertir. Les voix produites sont synthétiques.",
          "Optional worker. Import only EPUBs you are authorized to convert. Generated voices are synthetic.",
        )}
      </p>
      {settingsOnly && (
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            void run(async () => {
              setSettings(
                await apiFetch<Settings>(base + "/settings", {
                  method: "PUT",
                  body: JSON.stringify({ ...settings, token }),
                }),
              );
              setToken("");
              setHealth(undefined);
            });
          }}
        >
          <label className="flex gap-2">
            <input
              type="checkbox"
              checked={settings.enabled}
              onChange={(e) => setSettings({ ...settings, enabled: e.target.checked })}
            />
            {L("Activer le worker", "Enable worker")}
          </label>
          <label className="block">
            URL
            <input
              className={field}
              value={settings.url}
              placeholder="http://audiobook-tts:8080"
              onChange={(e) => setSettings({ ...settings, url: e.target.value })}
            />
          </label>
          <label className="block">
            {L("Jeton du worker", "Worker token")}
            <input
              className={field}
              type="password"
              autoComplete="new-password"
              value={token}
              placeholder={settings.hasToken ? L("Déjà enregistré", "Already saved") : ""}
              onChange={(e) => setToken(e.target.value)}
            />
          </label>
          <Button type="submit" disabled={busy}>
            {L("Enregistrer", "Save")}
          </Button>
          <p className="text-sm text-fg-muted">
            {L(
              "Le jeton reste côté serveur. Pour une machine distante, utilisez HTTPS. Les moteurs, voix, quotas et autorisations d'API distante se configurent dans la stack du worker.",
              "The token stays server-side. Use HTTPS for a remote machine. Engines, voices, quotas and remote API permission are configured in the worker stack.",
            )}
          </p>
        </form>
      )}
      <Button disabled={busy || !settings.enabled} onClick={() => void run(connect)}>
        {L("Tester et charger le worker enregistré", "Test and load saved worker")}
      </Button>
      {!settings.enabled && (
        <p>
          {L(
            "Activez le worker dans Sources > Livres audio.",
            "Enable the worker under Sources > Audiobooks.",
          )}
        </p>
      )}
      {health && (
        <p className="text-sm">
          {L("Connexion établie. Stockage", "Connected. Storage")}:{" "}
          {(health.storageBytes / 1048576).toFixed(1)} /{" "}
          {(health.storageLimitBytes / 1048576).toFixed(0)} MiB
        </p>
      )}
      {health && !settingsOnly && (
        <>
          <div className="grid gap-3 sm:grid-cols-2">
            <label>
              {L("Moteur et voix", "Engine and voice")}
              <select
                className={field}
                value={selection}
                onChange={(e) => {
                  setSelection(e.target.value);
                  setConsent(false);
                }}
              >
                {voices.map((v) => (
                  <option key={v.engine + v.voice} value={v.engine + ":" + v.voice}>
                    {v.engine} · {v.voice} · {v.language}
                  </option>
                ))}
              </select>
            </label>
            <label>
              EPUB
              <input
                className={field}
                type="file"
                accept=".epub,application/epub+zip"
                onChange={(e) => setFile(e.target.files?.[0])}
              />
            </label>
          </div>
          {voice?.remote && (
            <div className="space-y-2">
              <p>
                {health.remoteProvider} · {health.remoteModel}
              </p>
              <label className="flex gap-2">
                <input
                  type="checkbox"
                  checked={consent}
                  onChange={(e) => setConsent(e.target.checked)}
                />
                {L(
                  "J'autorise l'envoi du texte au fournisseur configuré pour cette conversion ou préécoute.",
                  "I authorize sending text to the configured provider for this conversion or preview.",
                )}
              </label>
              <label>
                {L(
                  "Budget estimatif maximal (devise du tarif configuré)",
                  "Maximum estimated budget (configured price currency)",
                )}
                <input
                  className={field}
                  type="number"
                  min="0"
                  step="0.01"
                  value={budget}
                  onChange={(e) => setBudget(e.target.value)}
                />
              </label>
            </div>
          )}
          <div className="flex flex-wrap gap-2">
            <Button
              disabled={busy || !voice || (!!voice.remote && !consent)}
              onClick={() =>
                void run(async () => {
                  const created = await apiFetch<Job>(base + "/preview", {
                    method: "POST",
                    body: JSON.stringify(voiceBody),
                  });
                  await refresh(created.id);
                })
              }
            >
              {L("Préécouter la voix", "Preview voice")}
            </Button>
            <Button
              disabled={busy || !file || !voice || (!!voice.remote && !consent)}
              onClick={() =>
                void run(async () => {
                  if (!file || file.size > 25 * 1048576)
                    throw new Error(L("EPUB limité à 25 MiB", "EPUB limited to 25 MiB"));
                  const query = new URLSearchParams(
                    Object.entries(voiceBody).map(([k, v]) => [k, String(v)]),
                  );
                  const created = (await (
                    await binary("/jobs?" + query, {
                      method: "POST",
                      body: file,
                      headers: { "Content-Type": "application/epub+zip" },
                    })
                  ).json()) as Job;
                  await refresh(created.id);
                })
              }
            >
              {L("Convertir", "Convert")}
            </Button>
            <Button disabled={busy} onClick={() => void run(() => refresh())}>
              {L("Actualiser", "Refresh")}
            </Button>
          </div>
          <ul className="space-y-2">
            {jobs.map((j) => (
              <li key={j.id}>
                <button
                  className="text-left underline"
                  onClick={() => {
                    setSrc("");
                    setActive(undefined);
                    void run(() => refresh(j.id));
                  }}
                >
                  {j.title} · {jobStatus(j.status)} · {j.engine}/{j.voice}
                </button>
              </li>
            ))}
          </ul>
          {job && (
            <div className="space-y-3">
              <h4 className="font-semibold">
                {job.title} · {job.ready}/{job.total}
              </h4>
              {job.error && <p role="alert">{job.error}</p>}
              {job.engine === "compatible" && (
                <p className="text-sm">
                  {L("Réservation estimative API", "Estimated API reservation")}:{" "}
                  {job.spent.toFixed(5)} / {job.budget}
                </p>
              )}
              <div className="flex flex-wrap gap-2">
                <Button disabled={busy} onClick={() => void run(() => action("pause"))}>
                  {L("Pause", "Pause")}
                </Button>
                <Button disabled={busy} onClick={() => void run(() => action("resume"))}>
                  {L("Reprendre / réessayer", "Resume / retry")}
                </Button>
                <Button
                  disabled={busy || !voice || (!!voice.remote && !consent)}
                  onClick={() =>
                    void run(async () => {
                      const created = await apiFetch<Job>(base + `/jobs/${job.id}/voice`, {
                        method: "POST",
                        body: JSON.stringify(voiceBody),
                      });
                      await refresh(created.id);
                    })
                  }
                >
                  {L("Nouvelle version avec cette voix", "New version with this voice")}
                </Button>
                <Button
                  disabled={busy || job.ready !== job.total}
                  onClick={() =>
                    void run(async () => {
                      await apiFetch(base + `/jobs/${job.id}/export`, { method: "POST" });
                      await refresh();
                    })
                  }
                >
                  {L("Préparer le M4B", "Prepare M4B")}
                </Button>
                {job.exportReady && (
                  <Button
                    disabled={busy}
                    onClick={() =>
                      void run(async () => {
                        const blob = await (await binary(`/jobs/${job.id}/export`)).blob();
                        const url = URL.createObjectURL(blob);
                        const a = document.createElement("a");
                        a.href = url;
                        a.download = "audiobook.m4b";
                        a.click();
                        setTimeout(() => URL.revokeObjectURL(url), 10000);
                      })
                    }
                  >
                    {L("Télécharger le M4B", "Download M4B")}
                  </Button>
                )}
              </div>
              {src && (
                <audio
                  className="w-full"
                  controls
                  autoPlay
                  src={src}
                  onEnded={() => {
                    const next = job.segments?.find((s) => s.idx === (active ?? -1) + 1);
                    if (next?.status === "ready") void run(() => listen(next));
                  }}
                />
              )}
              <p className="text-sm text-fg-muted">
                {L(
                  "Le passage actif suit les segments générés, sans alignement mot à mot. L'écoute s'arrête si le segment suivant n'est pas encore prêt.",
                  "The active passage follows generated segments, without word-level alignment. Playback stops when the next segment is not ready yet.",
                )}
              </p>
              <div className="max-h-96 space-y-3 overflow-y-auto">
                {job.segments?.map((s) => (
                  <article
                    key={s.idx}
                    className={
                      "rounded border p-3 " +
                      (active === s.idx ? "border-accent bg-accent/10" : "border-border")
                    }
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <strong>
                        {s.title} · {s.idx + 1}
                      </strong>
                      <Button
                        disabled={busy || s.status !== "ready"}
                        onClick={() => void run(() => listen(s))}
                      >
                        {L("Écouter", "Listen")}
                      </Button>
                      <Button
                        disabled={busy}
                        onClick={() => void run(() => action("priority", s.chapter))}
                      >
                        {L("Prioriser le chapitre", "Prioritize chapter")}
                      </Button>
                    </div>
                    <p className="mt-2 whitespace-pre-wrap text-sm">{s.text}</p>
                  </article>
                ))}
              </div>
            </div>
          )}
        </>
      )}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}
