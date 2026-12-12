import { DashboardPanel } from "@braedonsaunders/appkit-dashboard/primitives";
import { Disc3, Headphones, Music2, Users } from "lucide-react";
import { RankedBars, TimeBars, WeekHeatmap } from "../components/charts";
import { Kpi, KpiRow } from "../components/Kpi";
import { ErrorPanel, LoadingRows } from "../components/feedback";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";
import { useAsync, useInterval } from "../lib/hooks";
import type { EtherUser } from "../lib/types";
export const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
export interface ListeningBucket {
  key: string;
  label: string;
  plays: number;
}
export interface ListeningSummary {
  audiobookPlays?: number;
  audiobooks?: number;
  audiobookTitles?: ListeningBucket[];
  plays: number;
  tracks: number;
  artists: number;
  listeners: number;
  daily: ListeningBucket[];
  titles: ListeningBucket[];
  artistsRanked: ListeningBucket[];
  albums: ListeningBucket[];
  users: ListeningBucket[];
  heatmap: { weekday: number; hour: number; plays: number }[];
}
export function Listening({ query, viewers }: { query: string; viewers: EtherUser[] }) {
  const state = useAsync(
    (signal) => apiFetch<ListeningSummary>(`/pse/music/listening${query}`, { signal }),
    [query],
  );
  useInterval(() => void state.reload(), 30_000);
  if (state.error) return <ErrorPanel error={state.error} onRetry={() => void state.reload()} />;
  if (!state.data) return <LoadingRows rows={4} />;
  const s = state.data;
  const count = (v: number) => v.toLocaleString(getLocale());
  const ranks = (items: ListeningBucket[], users = false) =>
    items.map((b) => {
      const user = users ? viewers.find((v) => String(v.id) === b.key) : undefined;
      return {
        key: b.key,
        label: users ? user?.title || user?.username || `#${b.key}` : b.label,
        value: b.plays,
      };
    });
  return (
    <>
      <KpiRow>
        <Kpi
          label={L("Écoutes de livres audio", "Audiobook listens")}
          value={count(s.audiobookPlays ?? 0)}
          icon={<Headphones size={18} />}
        />
        <Kpi
          label={L("Livres / chapitres écoutés", "Books / chapters heard")}
          value={count(s.audiobooks ?? 0)}
          icon={<Headphones size={18} />}
        />
        <Kpi
          label={L("Écoutes", "Listens")}
          value={count(s.plays)}
          icon={<Headphones size={18} />}
        />
        <Kpi
          label={L("Morceaux", "Tracks")}
          value={count(s.tracks)}
          icon={<Music2 size={18} />}
          tone="info"
        />
        <Kpi
          label={L("Artistes", "Artists")}
          value={count(s.artists)}
          icon={<Disc3 size={18} />}
          tone="success"
        />
        <Kpi
          label={L("Auditeurs", "Listeners")}
          value={count(s.listeners)}
          icon={<Users size={18} />}
          tone="info"
        />
      </KpiRow>
      <DashboardPanel title={L("Écoutes par jour", "Daily listens")}>
        <TimeBars
          ariaLabel={L("Écoutes par jour", "Daily listens")}
          height={180}
          valueFormat={count}
          data={s.daily.map((b) => ({ key: b.key, label: b.label, value: b.plays }))}
        />
      </DashboardPanel>
      <DashboardPanel title={L("Quand écoutez-vous ?", "When people listen")}>
        <WeekHeatmap
          ariaLabel={L("Écoutes par jour et heure", "Listens by weekday and hour")}
          cells={s.heatmap.map((c) => ({ ...c, value: c.plays }))}
          valueFormat={count}
        />
      </DashboardPanel>
      <div className="grid gap-6 lg:grid-cols-2">
        {[
          {
            title: L("Livres audio les plus écoutés", "Top audiobooks"),
            items: s.audiobookTitles ?? [],
            color: "viz-4" as const,
          },
          {
            title: L("Morceaux les plus écoutés", "Top tracks"),
            items: s.titles,
            color: "viz-1" as const,
          },
          {
            title: L("Artistes les plus écoutés", "Top artists"),
            items: s.artistsRanked,
            color: "viz-2" as const,
          },
          {
            title: L("Albums les plus écoutés", "Top albums"),
            items: s.albums,
            color: "viz-3" as const,
          },
          {
            title: L("Auditeurs les plus actifs", "Top listeners"),
            items: s.users,
            color: "viz-5" as const,
            users: true,
          },
        ].map((p) => (
          <DashboardPanel key={p.title} title={p.title}>
            <RankedBars
              ariaLabel={p.title}
              color={p.color}
              data={ranks(p.items, p.users)}
              valueFormat={count}
              empty={
                <p className="py-4 text-fg-muted">
                  {L("Aucune écoute sur cette période.", "No listens in this period.")}
                </p>
              }
            />
          </DashboardPanel>
        ))}
      </div>
      <p className="text-xs text-fg-muted">
        {L(
          "Musique déclarée par les clients et sessions de livres audio ayant livré du contenu, sur toute la période sélectionnée. Un chapitre peut constituer une écoute distincte. Les anciennes lectures sans type de média ne sont pas reclassées. Les jours et heures utilisent le fuseau du navigateur. La durée réelle d’écoute n’est pas mesurée.",
          "Client-reported music listens and audiobook sessions with delivered content across the entire selected period. A chapter may count as a separate listen. Older plays without a media class are not reclassified. Days and hours use the browser time zone. Actual listening time is not measured.",
        )}
      </p>
    </>
  );
}
