import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, apiFetch, errorMessage } from "../../lib/api";
import { getLocale } from "../../i18n";
import {
  clock,
  globalPosition,
  resumeOffset,
  type AudioState,
  type Book,
  type Chapter,
} from "./model";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const path = (ref: string, action: string) =>
  `/audiobook-reader/${action}?ref=${encodeURIComponent(ref)}`;
function applySeek(el: HTMLAudioElement, offset: number) {
  el.currentTime = Math.min(
    offset,
    Number.isFinite(el.duration) ? Math.max(0, el.duration - 0.1) : offset,
  );
}

export function AudiobookReader({
  itemRef,
  onOpenItem,
}: {
  itemRef: string;
  onOpenItem: (ref: string) => void;
}) {
  const [enabled, setEnabled] = useState(false);
  return (
    <section
      className="space-y-3 rounded-xl border border-border p-4"
      aria-label={L("Lecteur de livres audio", "Audiobook player")}
    >
      <h3 className="font-semibold">{L("Lecteur de livres audio", "Audiobook player")}</h3>
      {enabled ? (
        <Reader key={itemRef} itemRef={itemRef} onOpenItem={onOpenItem} />
      ) : (
        <button className="rounded border border-border px-4 py-2" onClick={() => setEnabled(true)}>
          {L("Ouvrir le lecteur", "Open player")}
        </button>
      )}
    </section>
  );
}
function Reader({ itemRef, onOpenItem }: { itemRef: string; onOpenItem: (ref: string) => void }) {
  const audio = useRef<HTMLAudioElement>(null);
  const current = useRef<AudioState | null>(null);
  const pending = useRef<Promise<void>>(Promise.resolve());
  const conflict = useRef(false);
  const generation = useRef(0);
  const reloading = useRef<AbortController | null>(null);
  const seek = useRef(0);
  const deferredSeek = useRef(false);
  const switching = useRef(false);
  const [book, setBook] = useState<Book | null>(null);
  const [url, setUrl] = useState("");
  const [chapters, setChapters] = useState<Chapter[]>([]);
  const [position, setPosition] = useState(0);
  const [part, setPart] = useState(0);
  const [speed, setSpeed] = useState(1);
  const [error, setError] = useState("");
  const [saveError, setSaveError] = useState<{ message: string; conflict: boolean } | null>(null);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [rewind, setRewind] = useState(true);
  const [sleep, setSleep] = useState(0);
  const [bookmarks, setBookmarks] = useState<AudioState["bookmarks"]>([]);
  const [recommendations, setRecommendations] = useState<Array<{ ref: string; title: string }>>([]);
  const save = useCallback(() => {
    const snapshot = current.current;
    if (!snapshot || conflict.current || reloading.current) return pending.current;
    // Include time spent in the queue. Multiple saves must not keep a reload
    // waiting for one timeout per click. A lost reply never advances revision.
    const controller = new AbortController();
    const { signal } = controller;
    const timer = window.setTimeout(() => controller.abort(), 10_000);
    pending.current = pending.current.then(async () => {
      try {
        if (conflict.current || !current.current) return;
        if (signal.aborted) throw signal.reason;
        const aborted = new Promise<never>((_, reject) => {
          signal.addEventListener("abort", reject, { once: true });
        });
        const saved = await Promise.race([
          apiFetch<AudioState>(path(itemRef, "state"), {
            method: "PUT",
            body: JSON.stringify({ ...snapshot, revision: current.current.revision }),
            signal,
          }),
          aborted,
        ]);
        current.current = { ...current.current, revision: saved.revision, updated: saved.updated };
        setSaveError(null);
        setNotice(L("Reprise enregistrée", "Resume saved"));
      } catch (e) {
        // A conflict needs a reload, even when the server message is localized.
        const changed = e instanceof ApiError && e.status === 409;
        conflict.current = changed;
        const message = signal.aborted
          ? L("Sauvegarde non confirmée après 10 secondes.", "Save not confirmed after 10 seconds.")
          : errorMessage(e);
        setSaveError({ message, conflict: changed });
        setNotice(
          signal.aborted
            ? L(
                "Rechargez la reprise du serveur pour vérifier la position enregistrée.",
                "Reload server progress to check the saved position.",
              )
            : changed
              ? L(
                  "La position a changé sur un autre appareil. Rechargez la reprise du serveur.",
                  "Progress changed on another device. Reload server progress.",
                )
              : L(
                  "Reprise non enregistrée. Réessayez après rétablissement du réseau.",
                  "Resume not saved. Retry after reconnecting.",
                ),
        );
      } finally {
        clearTimeout(timer);
      }
    });
    return pending.current;
  }, [itemRef]);
  const load = useCallback(async () => {
    const request = ++generation.current;
    reloading.current?.abort();
    const controller = new AbortController();
    reloading.current = controller;
    // Bound the entire reload, including the wait for any queued save.
    // A late book response must not reset playback.
    const timer = window.setTimeout(() => controller.abort(), 30_000);
    const aborted = new Promise<never>((_, reject) => {
      controller.signal.addEventListener("abort", reject, { once: true });
    });
    setBusy(true);
    switching.current = true;
    audio.current?.pause();
    try {
      await Promise.race([pending.current, aborted]);
      if (request !== generation.current) return;
      const b = await Promise.race([
        apiFetch<Book>(path(itemRef, "book"), { signal: controller.signal }),
        aborted,
      ]);
      if (request !== generation.current) return;
      deferredSeek.current = false;
      setUrl("");
      setChapters([]);
      current.current = b.state;
      conflict.current = false;
      setBook(b);
      setPart(b.state.part);
      setPosition(b.state.position);
      setSpeed(b.state.speed);
      setBookmarks(b.state.bookmarks || []);
      setError("");
      setSaveError(null);
      setNotice("");
    } catch (e) {
      if (request !== generation.current) return;
      // Metadata may have arrived while the reload paused playback. Restore
      // the pending position without auto-playing or rewinding an active book.
      if (deferredSeek.current && audio.current) {
        deferredSeek.current = false;
        applySeek(audio.current, seek.current);
      }
      switching.current = false;
      setError(
        controller.signal.aborted
          ? L("Le serveur ne répond pas. Réessayez.", "The server is not responding. Try again.")
          : errorMessage(e),
      );
    } finally {
      clearTimeout(timer);
      if (request === generation.current) {
        reloading.current = null;
        setBusy(false);
      }
    }
  }, [itemRef]);
  useEffect(() => {
    void load();
    void apiFetch<Array<{ ref: string; title: string }>>(path(itemRef, "recommendations"))
      .then(setRecommendations)
      .catch(() => {});
    return () => {
      generation.current++;
      reloading.current?.abort();
      void save();
    };
  }, [load, save, itemRef]);
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (audio.current && !audio.current.paused) void save();
    }, 10000);
    const hide = () => {
      if (document.visibilityState === "hidden") void save();
    };
    document.addEventListener("visibilitychange", hide);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", hide);
    };
  }, [save]);
  useEffect(() => {
    if (!sleep) return;
    const timer = window.setTimeout(() => {
      audio.current?.pause();
      setSleep(0);
      void save();
    }, sleep * 60000);
    return () => clearTimeout(timer);
  }, [sleep, save]);
  async function prepare(index: number, offset = 0) {
    if (reloading.current || !book || index < 0 || index >= book.parts.length) return;
    const request = ++generation.current;
    switching.current = true;
    setBusy(true);
    audio.current?.pause();
    try {
      await save();
      if (request !== generation.current) return;
      if (conflict.current) {
        switching.current = false;
        return;
      }
      setError("");
      const result = await apiFetch<{ url: string; chapters: Chapter[] }>(
        path(itemRef, "prepare") + `&part=${index}&chapters=1`,
        { method: "POST" },
      );
      if (request !== generation.current) return;
      current.current = { ...current.current!, part: index, position: offset };
      seek.current = offset;
      setPart(index);
      setPosition(offset);
      // Plugins may supply overlapping chapters in declaration order.
      setChapters([...(result.chapters ?? [])].sort((a, b) => a.start - b.start));
      setUrl(result.url);
    } catch (e) {
      if (request !== generation.current) return;
      // The old audio and its chapters are still available after a failed switch.
      switching.current = false;
      setError(errorMessage(e));
    } finally {
      if (request === generation.current) setBusy(false);
    }
  }
  function updatePosition() {
    if (!audio.current || !current.current || switching.current) return;
    current.current = { ...current.current, position: audio.current.currentTime };
    setPosition(audio.current.currentTime);
  }
  function addBookmark() {
    if (!current.current) return;
    const b = { id: crypto.randomUUID(), name: clock(position), part, position };
    const next = [...bookmarks, b].slice(0, 200);
    setBookmarks(next);
    current.current = { ...current.current, bookmarks: next };
    void save();
  }
  const reloadButton = (
    <button className="underline" disabled={busy} onClick={() => void load()}>
      {L("Recharger la reprise du serveur", "Reload server progress")}
    </button>
  );
  if (!book)
    return error ? (
      <div role="alert">
        <p>{error}</p>
        {reloadButton}
      </div>
    ) : (
      <p role="status">{L("Chargement…", "Loading…")}</p>
    );
  const global = globalPosition(book.parts, part, position);
  let chapterIndex: number | "" = "";
  for (const [i, c] of chapters.entries()) {
    if (c.start > position) break;
    const end = c.end > c.start ? c.end : (chapters[i + 1]?.start ?? Infinity);
    if (position < end) chapterIndex = i;
  }
  return (
    <div className="space-y-4 min-w-0">
      <p>
        {book.title} · {part + 1}/{book.parts.length} ·{" "}
        {global === null
          ? L("Position de la partie", "Part position")
          : L("Position globale", "Global position")}{" "}
        {clock(global ?? position)}
      </p>
      <audio
        ref={audio}
        className="w-full max-w-full"
        controls
        preload="metadata"
        src={url || undefined}
        onLoadedMetadata={() => {
          const el = audio.current;
          if (!el) return;
          el.playbackRate = speed;
          if (reloading.current) {
            deferredSeek.current = true;
            return;
          }
          applySeek(el, seek.current);
          switching.current = false;
          updatePosition();
          void el.play().catch(() => {});
        }}
        onTimeUpdate={updatePosition}
        onPause={() => {
          if (switching.current) return;
          updatePosition();
          void save();
        }}
        onEnded={() => {
          if (reloading.current) return;
          if (part + 1 < book.parts.length) void prepare(part + 1, 0);
          else void save();
        }}
        onError={() =>
          setError(
            L(
              "Lecture interrompue : réessayez pour renouveler le lien et reprendre.",
              "Playback interrupted: retry to renew the link and resume.",
            ),
          )
        }
      />
      <div className="flex flex-wrap gap-2">
        <button
          className="rounded border border-border px-3 py-2"
          disabled={busy}
          onClick={() => void prepare(part, resumeOffset(current.current!, Date.now(), rewind))}
        >
          {busy
            ? L("Préparation…", "Preparing…")
            : url
              ? L("Réessayer / reprendre", "Retry / resume")
              : L("Écouter / reprendre", "Listen / resume")}
        </button>
        <button
          className="rounded border border-border px-3 py-2"
          disabled={!url || busy}
          onClick={() => {
            if (audio.current)
              audio.current.currentTime = Math.max(0, audio.current.currentTime - 15);
          }}
        >
          -15 s
        </button>
        <button
          className="rounded border border-border px-3 py-2"
          disabled={!url || busy}
          onClick={addBookmark}
        >
          {L("Marque-page", "Bookmark")}
        </button>
      </div>
      <label className="block">
        {L("Partie", "Part")}{" "}
        <select
          className="w-full rounded border border-border bg-bg p-2"
          value={part}
          disabled={busy}
          onChange={(e) => void prepare(Number(e.target.value))}
        >
          {book.parts.map((p, i) => (
            <option key={i} value={i}>
              {i + 1}. {p.name}
            </option>
          ))}
        </select>
      </label>
      <div className="flex flex-wrap gap-4">
        <label>
          {L("Vitesse", "Speed")}{" "}
          <select
            aria-label={L("Vitesse", "Speed")}
            disabled={busy}
            className="rounded border border-border bg-bg p-2"
            value={speed}
            onChange={(e) => {
              const value = Number(e.target.value);
              setSpeed(value);
              if (audio.current) audio.current.playbackRate = value;
              if (current.current) current.current = { ...current.current, speed: value };
              void save();
            }}
          >
            {[0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3].map((n) => (
              <option key={n} value={n}>
                {n}×
              </option>
            ))}
          </select>
        </label>
        <label>
          {L("Sommeil", "Sleep timer")}{" "}
          <select
            aria-label={L("Sommeil", "Sleep timer")}
            className="rounded border border-border bg-bg p-2"
            value={sleep}
            onChange={(e) => setSleep(Number(e.target.value))}
          >
            {[0, 5, 15, 30, 60, 120].map((n) => (
              <option key={n} value={n}>
                {n ? `${n} min` : L("Désactivé", "Off")}
              </option>
            ))}
          </select>
        </label>
      </div>
      <label className="flex gap-2 items-center">
        <input type="checkbox" checked={rewind} onChange={(e) => setRewind(e.target.checked)} />
        {L(
          "Recul de 10 ou 30 secondes selon la durée de la pause",
          "Rewind 10 or 30 seconds depending on pause duration",
        )}
      </label>
      {chapters.length > 0 && (
        <label className="block">
          {L("Chapitres du fichier", "File chapters")}
          <select
            className="w-full rounded border border-border bg-bg p-2"
            value={chapterIndex}
            disabled={busy}
            onChange={(e) => {
              const selected = chapters[Number(e.target.value)];
              if (!audio.current || !selected || e.target.value === "") return;
              seek.current = selected.start;
              audio.current.currentTime = seek.current;
              updatePosition();
            }}
          >
            <option value="" disabled>
              {L("Choisir un chapitre", "Choose a chapter")}
            </option>
            {chapters.map((c, i) => (
              <option key={i} value={i}>
                {clock(c.start)} · {c.title || `${i + 1}`}
              </option>
            ))}
          </select>
        </label>
      )}
      {!!bookmarks.length && (
        <ul className="space-y-2">
          {bookmarks.map((b) => (
            <li className="flex gap-2" key={b.id}>
              <button
                disabled={busy}
                className="underline"
                onClick={() => void prepare(b.part, b.position)}
              >
                {b.part + 1} · {b.name}
              </button>
              <button
                aria-label={L("Supprimer le marque-page", "Remove bookmark")}
                disabled={busy}
                onClick={() => {
                  const next = bookmarks.filter((x) => x.id !== b.id);
                  setBookmarks(next);
                  current.current = { ...current.current!, bookmarks: next };
                  void save();
                }}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      <p className="text-sm text-fg-muted" role="status">
        {notice}
      </p>
      {(error || saveError) && (
        <div role="alert">
          {error && <p>{error}</p>}
          {saveError && <p>{saveError.message}</p>}
          {reloadButton}
          {saveError && !saveError.conflict && (
            <button className="underline ml-3" disabled={busy} onClick={() => void save()}>
              {L("Réessayer la sauvegarde", "Retry saving")}
            </button>
          )}
        </div>
      )}
      {!!recommendations.length && (
        <div>
          <h4>
            {L(
              "À découvrir : auteurs, voix et genres proches",
              "Discover: related authors, narrators and genres",
            )}
          </h4>
          <ul>
            {recommendations.map((r) => (
              <li key={r.ref}>
                <button
                  className="underline"
                  onClick={() => {
                    audio.current?.pause();
                    void save().then(() => onOpenItem(r.ref));
                  }}
                >
                  {r.title}
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
