import { Button, Input } from "@braedonsaunders/appkit-ui";
import { useEffect, useRef, useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";

const BASE = "/pse/music/playlists/explore";
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
type Mode = "charts" | "releases" | "country" | "search";
interface Item {
  id: number;
  kind: "album" | "playlist";
  title: string;
  artist?: string;
  cover?: string;
  date?: string;
}
interface Page {
  items: Item[];
  more: boolean;
  next: number;
  note?: string;
}
interface Options {
  genres: { id: number; name: string }[];
  countries: { code: string; name: string }[];
}
interface Detail {
  name: string;
  tracks: { id: number; title: string; artist: { name: string } }[];
  truncated: boolean;
}
const modes: [Mode, string, string][] = [
  ["charts", "Genres et tendances", "Genres and trending"],
  ["releases", "Nouveautés", "New releases"],
  ["country", "Pays", "Countries"],
  ["search", "Rechercher", "Search"],
];

export function MusicExplorer() {
  const [options, setOptions] = useState<Options>({ genres: [], countries: [] });
  const [viewers, setViewers] = useState<{ id: number; name: string }[]>([]);
  const [viewer, setViewer] = useState(0);
  const [mode, setMode] = useState<Mode>("charts");
  const [genre, setGenre] = useState("0");
  const [country, setCountry] = useState("WW");
  const [query, setQuery] = useState("");
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [page, setPage] = useState<Page | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [setupError, setSetupError] = useState("");
  const [selected, setSelected] = useState<Item | null>(null);
  const [detail, setDetail] = useState<Detail | null>(null);
  const [detailError, setDetailError] = useState("");
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const detailVersion = useRef(0);
  const previewRef = useRef<HTMLElement>(null);

  useEffect(() => {
    const controller = new AbortController();
    setSetupError("");
    const failed = (e: unknown) => {
      if (!controller.signal.aborted) setSetupError(e instanceof Error ? e.message : String(e));
    };
    void apiFetch<Options>(BASE + "/options", { signal: controller.signal })
      .then((r) => {
        if (!controller.signal.aborted) setOptions(r);
      })
      .catch(failed);
    void apiFetch<{ viewers: { id: number; name: string }[] }>("/pse/music/playlists/", {
      signal: controller.signal,
    })
      .then((r) => {
        if (controller.signal.aborted) return;
        setViewers(r.viewers);
        setViewer((previous) =>
          r.viewers.some((v) => v.id === previous) ? previous : (r.viewers[0]?.id ?? 0),
        );
      })
      .catch(failed);
    return () => controller.abort();
  }, [refresh]);

  useEffect(() => {
    const controller = new AbortController();
    setError("");
    if (offset === 0) setPage(null);
    if (mode === "search" && !search) {
      setBusy(false);
      return () => controller.abort();
    }
    setBusy(true);
    const params = new URLSearchParams({ mode, genre, country, q: search, offset: String(offset) });
    void apiFetch<Page>(BASE + "?" + params, { signal: controller.signal })
      .then((p) => {
        if (controller.signal.aborted) return;
        setPage((old) => {
          if (!offset || !old) return p;
          const seen = new Set(old.items.map((i) => `${i.kind}:${i.id}`));
          return {
            ...p,
            items: [...old.items, ...p.items.filter((i) => !seen.has(`${i.kind}:${i.id}`))],
          };
        });
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => {
        if (!controller.signal.aborted) setBusy(false);
      });
    return () => controller.abort();
  }, [mode, genre, country, search, offset, refresh]);

  useEffect(() => {
    const controller = new AbortController();
    detailVersion.current++;
    setDetail(null);
    setDetailError("");
    setSaved(false);
    previewRef.current?.scrollIntoView?.({ block: "nearest" });
    if (selected)
      void apiFetch<Detail>(`${BASE}/detail?kind=${selected.kind}&id=${selected.id}`, {
        signal: controller.signal,
      })
        .then((d) => {
          if (!controller.signal.aborted) setDetail(d);
        })
        .catch((e) => {
          if (!controller.signal.aborted)
            setDetailError(e instanceof Error ? e.message : String(e));
        });
    return () => controller.abort();
  }, [selected]);

  const reset = () => {
    setOffset(0);
    setSelected(null);
  };
  const save = async () => {
    if (!selected || !viewer) return;
    const version = detailVersion.current;
    setSaving(true);
    setDetailError("");
    try {
      await apiFetch(BASE + "/save", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ viewer, kind: selected.kind, id: selected.id }),
      });
      if (version === detailVersion.current) setSaved(true);
    } catch (e) {
      if (version === detailVersion.current)
        setDetailError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };
  return (
    <section
      className="space-y-4 border-t border-border p-4"
      aria-label={L("Explorer la musique", "Explore music")}
    >
      <div>
        <h2 className="text-lg font-semibold">{L("Explorer la musique", "Explore music")}</h2>
        <p className="text-sm text-fg-muted">
          {L(
            "Des découvertes indépendantes de vos écoutes. Parcourez les sélections Deezer, puis retrouvez vos choix en playlist dans Feishin, Plex ou Jellyfin.",
            "Discover beyond your listening history. Browse Deezer selections, then find your picks as playlists in Feishin, Plex or Jellyfin.",
          )}
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        {modes.map(([id, fr, en]) => (
          <Button
            key={id}
            size="sm"
            variant={mode === id ? "default" : "outline"}
            aria-pressed={mode === id}
            onClick={() => {
              reset();
              setMode(id);
            }}
          >
            {L(fr, en)}
          </Button>
        ))}
        <Button
          size="sm"
          variant="outline"
          disabled={!options.genres.length}
          onClick={() => {
            reset();
            setMode("charts");
            const other = options.genres.filter((g) => String(g.id) !== genre);
            const pick = (other.length ? other : options.genres)[
              Math.floor(Math.random() * (other.length || options.genres.length))
            ]!;
            setGenre(String(pick.id));
          }}
        >
          {L("Surprenez-moi", "Surprise me")}
        </Button>
      </div>
      {(mode === "charts" || mode === "releases") && (
        <label className="block text-sm">
          {L("Genre musical", "Music genre")}
          <select
            className="ml-2 rounded-md border border-border bg-surface p-2"
            value={genre}
            onChange={(e) => {
              reset();
              setGenre(e.target.value);
            }}
          >
            <option value="0">{L("Tous les genres", "All genres")}</option>
            {options.genres.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>
        </label>
      )}
      {mode === "country" && (
        <label className="block text-sm">
          {L("Écouté dans ce pays", "Popular in this country")}
          <select
            className="ml-2 rounded-md border border-border bg-surface p-2"
            value={country}
            onChange={(e) => {
              reset();
              setCountry(e.target.value);
            }}
          >
            {options.countries.map((c) => (
              <option key={c.code} value={c.code}>
                {c.name}
              </option>
            ))}
          </select>
        </label>
      )}
      {mode === "search" && (
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            reset();
            setSearch(query.trim());
            setRefresh((n) => n + 1);
          }}
        >
          <Input
            aria-label={L("Artiste ou album", "Artist or album")}
            placeholder={L("Artiste ou album…", "Artist or album…")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <Button size="sm" disabled={!query.trim()}>
            {L("Rechercher", "Search")}
          </Button>
        </form>
      )}
      <p className="text-xs text-fg-muted">
        {mode === "country"
          ? L(
              "Albums présents dans le top de ce pays : cela ne désigne pas le pays d’origine des artistes.",
              "Albums featured in this country's chart, not the artists' country of origin.",
            )
          : mode === "releases"
            ? L(
                "Sélection de nouveautés du fournisseur, sans garantie d’exhaustivité.",
                "The provider's new release selection, not an exhaustive catalogue.",
              )
            : L(
                "Sélections du catalogue, pas le nombre total d’albums existants. La suite apparaît lorsqu’elle est fournie par Deezer.",
                "Catalogue selections, not the total number of existing albums. More results appear when supplied by Deezer.",
              )}
      </p>
      {page?.note === "release-playlists" && (
        <p className="rounded-md border border-border p-3 text-sm">
          {L(
            "Deezer ne fournit pas d’albums dans son flux de nouveautés pour cette sélection. Voici des playlists recherchées autour des nouveautés ; leur contenu dépend de leurs auteurs.",
            "Deezer's new release feed returned no albums for this selection. These playlists are searched around new releases; their content depends on their authors.",
          )}
        </p>
      )}
      {setupError && (
        <p role="alert" className="text-sm text-danger">
          {setupError}{" "}
          <Button size="sm" variant="outline" onClick={() => setRefresh((n) => n + 1)}>
            {L("Recharger les genres et les spectateurs", "Reload genres and viewers")}
          </Button>
        </p>
      )}
      {error && (
        <div role="alert" className="text-sm text-danger">
          {error}{" "}
          <Button size="sm" variant="outline" onClick={() => setRefresh((n) => n + 1)}>
            {L("Réessayer", "Retry")}
          </Button>
        </div>
      )}
      {selected && (
        <section
          className="space-y-3 rounded-lg border border-border p-4"
          aria-label={L("Aperçu de la sélection", "Selection preview")}
          ref={previewRef}
        >
          <div className="flex items-center justify-between gap-2">
            <h3 className="font-semibold">{selected.title}</h3>
            <Button size="sm" variant="outline" onClick={() => setSelected(null)}>
              {L("Fermer", "Close")}
            </Button>
          </div>
          {!detail && !detailError && (
            <p role="status">{L("Chargement des titres…", "Loading tracks…")}</p>
          )}
          {detailError && (
            <p role="alert" className="text-danger">
              {detailError}
            </p>
          )}
          {detail && (
            <>
              <p className="text-sm">
                {detail.name} · {detail.tracks.length} {L("titres", "tracks")}
              </p>
              {detail.truncated && (
                <p className="text-sm">
                  {L(
                    "Aperçu et enregistrement limités aux 100 premiers éléments de cette playlist.",
                    "Preview and save are limited to the first 100 entries of this playlist.",
                  )}
                </p>
              )}
              <ol className="max-h-60 list-inside list-decimal overflow-auto text-sm">
                {detail.tracks.map((t, i) => (
                  <li key={`${t.id}:${i}`}>
                    {t.artist.name} · {t.title}
                  </li>
                ))}
              </ol>
              <label className="block text-sm">
                {L("Enregistrer pour", "Save for")}
                <select
                  disabled={saving}
                  className="ml-2 rounded-md border border-border bg-surface p-2"
                  value={viewer}
                  onChange={(e) => {
                    setViewer(Number(e.target.value));
                    setSaved(false);
                  }}
                >
                  {viewers.map((v) => (
                    <option key={v.id} value={v.id}>
                      {v.name}
                    </option>
                  ))}
                </select>
              </label>
              <Button
                size="sm"
                disabled={saving || saved || !viewer || !detail.tracks.length}
                onClick={() => void save()}
              >
                {saving
                  ? L("Enregistrement…", "Saving…")
                  : saved
                    ? L("Playlist enregistrée", "Playlist saved")
                    : L(
                        "Créer une playlist de cette sélection",
                        "Create a playlist from this selection",
                      )}
              </Button>
              <p className="text-xs text-fg-muted">
                {saved
                  ? L(
                      "Actualisez les playlists de votre client pour la retrouver.",
                      "Refresh your client's playlists to find it.",
                    )
                  : L(
                      "La lecture dépend de vos sources audio configurées. Aucun fichier audio n’est téléchargé ici.",
                      "Playback depends on your configured audio sources. No audio files are downloaded here.",
                    )}
              </p>
            </>
          )}
        </section>
      )}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6">
        {page?.items.map((i) => (
          <button
            key={`${i.kind}:${i.id}`}
            type="button"
            className="overflow-hidden rounded-lg border border-border bg-surface text-left hover:border-fg-muted focus-visible:outline-2"
            onClick={() => {
              setSelected(i);
            }}
          >
            {i.cover && /^[a-f0-9]{32}$/i.test(i.cover) ? (
              <img
                loading="lazy"
                alt=""
                className="aspect-square w-full object-cover"
                src={`https://cdn-images.dzcdn.net/images/${i.kind === "playlist" ? "playlist" : "cover"}/${i.cover}/250x250-000000-80-0-0.jpg`}
              />
            ) : (
              <div
                className="flex aspect-square items-center justify-center bg-surface-hover text-4xl"
                aria-hidden="true"
              >
                ♪
              </div>
            )}
            <div className="space-y-1 p-3">
              <p className="line-clamp-2 text-sm font-medium">{i.title}</p>
              <p className="text-xs text-fg-muted">{i.artist || L("Playlist", "Playlist")}</p>
              {i.date && <p className="text-xs text-fg-muted">{i.date}</p>}
            </div>
          </button>
        ))}
      </div>
      {busy && (
        <p role="status" className="text-sm">
          {L("Chargement…", "Loading…")}
        </p>
      )}
      {!busy && !error && page && !page.items.length && (
        <p>{L("Aucun résultat pour cette sélection.", "No results for this selection.")}</p>
      )}
      {page?.more && (
        <Button size="sm" variant="outline" disabled={busy} onClick={() => setOffset(page.next)}>
          {L("Charger la suite", "Load more")}
        </Button>
      )}
    </section>
  );
}
