import { RSSProxyFields } from "./RSSProxyFields";
import { useEffect, useState } from "react";
import { Button, Input, Switch, confirmDialog } from "@braedonsaunders/appkit-ui";
import { Link } from "react-router-dom";
import { api, errorMessage } from "../../lib/api";
import type { CollectionSpec, Source, CollectionPreview } from "../../lib/contract";
import { blankSpec } from "../../lib/rules";
import { t } from "../../i18n";

export function newRSSCatalogue(): CollectionSpec {
  return {
    ...blankSpec("mixed"),
    name: t("What’s new"),
    sources: [{ kind: "rss", url: "" }],
    sort: "source",
    sortDesc: true,
    refresh: "hourly",
    limit: 100,
    localOnly: false,
    browseInApps: false,
    enabled: true,
    rssHome: true,
    rssCatalog: {},
  };
}

export default function RSSCatalogues() {
  const [items, setItems] = useState<CollectionSpec[]>([]);
  const [draft, setDraft] = useState<CollectionSpec | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [tests, setTests] = useState<
    Record<number, { preview?: CollectionPreview; error?: string }>
  >({});
  const [testing, setTesting] = useState(false);
  async function testFeeds(indices: number[]) {
    if (!draft) return;
    setBusy(true);
    setTesting(true);
    setError("");
    setTests((previous) =>
      Object.fromEntries(Object.entries(previous).filter(([i]) => !indices.includes(Number(i)))),
    );
    try {
      for (const i of indices) {
        try {
          const preview = await api.previewCollection(
            { ...draft, sources: [draft.sources[i]!], rssHome: false, rssCatalog: undefined },
            undefined,
            20,
          );
          setTests((previous) => ({ ...previous, [i]: { preview } }));
        } catch (e) {
          setTests((previous) => ({ ...previous, [i]: { error: errorMessage(e) } }));
        }
      }
    } finally {
      setTesting(false);
      setBusy(false);
    }
  }
  async function load() {
    try {
      setItems(
        (await api.collections()).filter(
          (s) => s.sources.length > 0 && s.sources.every((x) => x.kind === "rss"),
        ),
      );
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }
  useEffect(() => {
    void load();
  }, []);
  const pendingBuild = items.some((s) => s.enabled && !s.lastBuiltAt && !s.warnings?.length);
  useEffect(() => {
    if (!pendingBuild || busy) return;
    const timer = window.setInterval(() => {
      void load();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [pendingBuild, busy]);
  function patch(change: Partial<CollectionSpec>) {
    setTests({});
    setDraft((d) => (d ? { ...d, ...change } : d));
  }
  function destination(change: NonNullable<CollectionSpec["rssCatalog"]>) {
    if (draft) patch({ rssCatalog: { ...draft.rssCatalog, ...change } });
  }
  async function save() {
    if (!draft) return;
    setBusy(true);
    setError("");
    try {
      const spec = { ...draft, rssCatalog: draft.rssCatalog ?? {}, browseInApps: false };
      const saved = draft.id
        ? await api.updateCollection(draft.id, spec)
        : await api.createCollection(spec);
      setDraft(saved);
      await load();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  async function remove(sp: CollectionSpec) {
    if (
      !sp.id ||
      !(await confirmDialog({
        title: t("Delete"),
        message: sp.name,
        confirmLabel: t("Delete"),
        tone: "danger",
      }))
    )
      return;
    setBusy(true);
    setError("");
    try {
      await api.deleteCollection(sp.id);
      if (draft?.id === sp.id) setDraft(null);
      await load();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  const toggle = (label: string, value: boolean | undefined, change: (on: boolean) => void) => (
    <label className="flex items-center justify-between gap-4 py-2">
      <span>{label}</span>
      <Switch checked={!!value} onChange={(e) => change(e.currentTarget.checked)} disabled={busy} />
    </label>
  );
  return (
    <main className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div
        data-rss-scroll
        role="region"
        aria-label={t("RSS catalogues")}
        tabIndex={0}
        className="app-scroll min-h-0 flex-1 overflow-y-auto"
      >
        <div className="mx-auto max-w-5xl space-y-5 p-6">
          <div className="flex items-center justify-between">
            <h1 className="text-xl font-semibold">{t("RSS catalogues")}</h1>
            <Button
              disabled={busy}
              onClick={() => {
                setError("");
                setTests({});
                setDraft(newRSSCatalogue());
              }}
            >
              {t("Create")}
            </Button>
          </div>
          <p className="text-fg-muted">
            {t("Group RSS feeds and publish them as libraries or recommendation rows.")}
          </p>
          {error && (
            <p role="alert" className="text-danger">
              {error}
            </p>
          )}
          {loading && <p role="status">{t("Loading…")}</p>}
          {!loading && items.length === 0 && !draft && <p>{t("No results")}</p>}
          <div className="space-y-2">
            {items.map((sp) => (
              <div
                key={sp.id}
                className="flex items-center gap-3 rounded-lg border border-line p-3"
              >
                <button
                  className="flex-1 text-left"
                  disabled={busy}
                  onClick={() => {
                    setError("");
                    setTests({});
                    setDraft(structuredClone(sp));
                  }}
                >
                  {sp.name} <span className="text-fg-muted">({sp.itemCount})</span>
                </button>
                <Button
                  disabled={busy}
                  onClick={async () => {
                    if (!sp.id) return;
                    setBusy(true);
                    setError("");
                    try {
                      await api.rebuildCollection(sp.id);
                      await load();
                    } catch (e) {
                      setError(errorMessage(e));
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  {t("Refresh")}
                </Button>
                <Button disabled={busy} onClick={() => void remove(sp)}>
                  {t("Delete")}
                </Button>
              </div>
            ))}
          </div>
          {draft && (
            <form
              id="rss-catalogue-form"
              className="space-y-5 rounded-xl border border-line p-5"
              onSubmit={(e) => {
                e.preventDefault();
                void save();
              }}
            >
              <fieldset disabled={busy} className="space-y-4">
                <label className="block">
                  {t("Name")}
                  <Input
                    required
                    value={draft.name}
                    onChange={(e) => patch({ name: e.target.value })}
                  />
                </label>
                <label className="block">
                  {t("Content")}
                  <select
                    className="ml-3 rounded border border-line bg-surface p-2"
                    value={draft.mediaType}
                    onChange={(e) =>
                      patch({ mediaType: e.target.value as CollectionSpec["mediaType"] })
                    }
                  >
                    <option value="mixed">{`${t("Movies")} + ${t("TV Shows")}`}</option>
                    <option value="movie">{t("Movies")}</option>
                    <option value="show">{t("TV Shows")}</option>
                  </select>
                </label>
                {draft.sources.map((src, i) => (
                  <div key={i} className="space-y-2 rounded border border-line p-3">
                    <label className="block">
                      {t("Feed name")}
                      <Input
                        value={src.kind === "rss" ? (src.label ?? "") : ""}
                        onChange={(e) =>
                          patch({
                            sources: draft.sources.map((s, j) =>
                              j === i ? ({ ...s, label: e.target.value } as Source) : s,
                            ),
                          })
                        }
                      />
                    </label>
                    {src.kind === "rss" && (
                      <label className="block">
                        {t("RSS feed URL")}
                        <Input
                          type="password"
                          autoComplete="off"
                          required={!src.url?.startsWith("ether-sealed:")}
                          value={src.url?.startsWith("ether-sealed:") ? "" : (src.url ?? "")}
                          placeholder={
                            src.url?.startsWith("ether-sealed:")
                              ? t("Saved securely; enter a new URL to replace it")
                              : "https://…"
                          }
                          onChange={(e) =>
                            patch({
                              sources: draft.sources.map((s, j) =>
                                j === i ? ({ ...s, url: e.target.value } as Source) : s,
                              ),
                            })
                          }
                        />
                      </label>
                    )}
                    {src.kind === "rss" && (
                      <RSSProxyFields
                        value={src.rssProxy}
                        disabled={busy}
                        onChange={(rssProxy) =>
                          patch({
                            sources: draft.sources.map((s, j) =>
                              j === i ? { ...src, rssProxy } : s,
                            ),
                          })
                        }
                      />
                    )}
                    <Button
                      type="button"
                      disabled={busy || (src.kind === "rss" && !src.url)}
                      onClick={() => void testFeeds([i])}
                    >
                      {t("Test feed")}
                    </Button>
                    {tests[i]?.error && (
                      <p role="alert" className="text-danger">
                        {tests[i].error}
                      </p>
                    )}
                    {tests[i]?.preview && (
                      <div role="status" className="space-y-1 text-sm">
                        <p>
                          {t("Preview: {count} identified titles", {
                            count: tests[i].preview!.total,
                          })}
                        </p>
                        {tests[i].preview!.total === 0 && (
                          <p>
                            {t(
                              "No titles identified. Check the feed contents and selected media type.",
                            )}
                          </p>
                        )}
                        <ul>
                          {tests[i].preview!.warnings.map((w, j) => (
                            <li key={j}>{w}</li>
                          ))}
                        </ul>
                        <ul>
                          {tests[i].preview!.items.slice(0, 5).map((item, j) => (
                            <li key={j}>{item.title}</li>
                          ))}
                        </ul>
                      </div>
                    )}
                    <Button
                      type="button"
                      disabled={draft.sources.length <= 1}
                      onClick={() => patch({ sources: draft.sources.filter((_, j) => j !== i) })}
                    >
                      {t("Remove")}
                    </Button>
                  </div>
                ))}
                <Button
                  type="button"
                  disabled={draft.sources.length >= 25}
                  onClick={() => patch({ sources: [...draft.sources, { kind: "rss", url: "" }] })}
                >
                  {t("Add RSS feed")}
                </Button>
                <h2 className="font-semibold">{t("Destinations")}</h2>
                <p className="text-sm text-fg-muted">
                  {t("Leave library names empty to hide them.")}
                </p>
                {toggle(t("Home"), draft.rssHome, (on) => patch({ rssHome: on }))}
                {draft.mediaType !== "show" &&
                  toggle(
                    `${t("Movies")} — ${t("Recommendations")}`,
                    draft.rssCatalog?.movies,
                    (on) => destination({ movies: on }),
                  )}
                {draft.mediaType !== "movie" &&
                  toggle(
                    `${t("TV Shows")} — ${t("Recommendations")}`,
                    draft.rssCatalog?.shows,
                    (on) => destination({ shows: on }),
                  )}
                {draft.mediaType !== "show" && (
                  <label className="block">
                    {`${t("Movies")} — ${t("Library name")}`}
                    <Input
                      value={draft.rssCatalog?.movieLibrary ?? ""}
                      onChange={(e) => destination({ movieLibrary: e.target.value })}
                    />
                  </label>
                )}
                {draft.mediaType !== "movie" && (
                  <label className="block">
                    {`${t("TV Shows")} — ${t("Library name")}`}
                    <Input
                      value={draft.rssCatalog?.showLibrary ?? ""}
                      onChange={(e) => destination({ showLibrary: e.target.value })}
                    />
                  </label>
                )}
                <p className="text-sm text-fg-muted">
                  {t("Rows are added at the top once. Reorder them in Recommendations.")}{" "}
                  <Link to="/recommendations" className="underline">
                    {t("Recommendations")}
                  </Link>
                </p>
                <label className="block">
                  {t("Refresh")}
                  <select
                    className="ml-3 rounded border border-line bg-surface p-2"
                    value={draft.refresh}
                    onChange={(e) =>
                      patch({ refresh: e.target.value as CollectionSpec["refresh"] })
                    }
                  >
                    <option value="hourly">{t("Hourly")}</option>
                    <option value="daily">{t("Daily")}</option>
                    <option value="weekly">{t("Weekly")}</option>
                  </select>
                </label>
                <label className="block">
                  {t("Limit")}
                  <Input
                    type="number"
                    min={1}
                    max={500}
                    required
                    value={draft.limit}
                    onChange={(e) => patch({ limit: Number(e.target.value) })}
                  />
                </label>
                {toggle(t("Enabled"), draft.enabled, (on) => patch({ enabled: on }))}
                {!!draft.warnings?.length && (
                  <ul role="status">
                    {draft.warnings.map((w, i) => (
                      <li key={i}>{w}</li>
                    ))}
                  </ul>
                )}
              </fieldset>
            </form>
          )}
        </div>
      </div>
      {draft && (
        <footer className="shrink-0 border-t border-border bg-surface px-6 py-3">
          <div className="mx-auto flex max-w-5xl flex-wrap items-center gap-3">
            <Button
              type="button"
              disabled={busy || draft.sources.some((s) => s.kind === "rss" && !s.url)}
              onClick={() => void testFeeds(draft.sources.map((_, i) => i))}
            >
              {testing ? t("Testing…") : t("Test RSS feeds")}
            </Button>
            <Button type="submit" form="rss-catalogue-form" disabled={busy}>
              {t("Save")}
            </Button>
            <Button type="button" disabled={busy} onClick={() => setDraft(null)}>
              {t("Close")}
            </Button>
            <span className="text-sm text-fg-muted">
              {t(
                "Preview only: no catalogue is saved and no media is downloaded (up to 20 releases per feed).",
              )}
            </span>
          </div>
        </footer>
      )}
    </main>
  );
}
