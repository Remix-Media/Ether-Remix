export interface Bookmark {
  id: string;
  name: string;
  part: number;
  position: number;
}
export interface AudioState {
  revision: number;
  part: number;
  position: number;
  globalPosition: number;
  speed: number;
  updated: number;
  bookmarks: Bookmark[];
}
export interface Part {
  name: string;
  duration: number;
}
export interface Chapter {
  title: string;
  start: number;
  end: number;
}
export interface Book {
  ref: string;
  title: string;
  parts: Part[];
  state: AudioState;
}
export function resumeOffset(state: AudioState, now: number, rewind = true): number {
  if (!rewind) return state.position;
  const elapsed = now - state.updated;
  return Math.max(0, state.position - (elapsed > 3600000 ? 30 : elapsed > 30000 ? 10 : 0));
}
export function globalPosition(parts: Part[], part: number, position: number): number | null {
  if (part < 0 || part >= parts.length || parts.slice(0, part).some((p) => !(p.duration > 0)))
    return null;
  return parts.slice(0, part).reduce((n, p) => n + p.duration, position);
}
export function clock(seconds: number): string {
  const s = Math.floor(Math.max(0, seconds));
  return (
    `${Math.floor(s / 3600)
      .toString()
      .padStart(2, "0")}:${Math.floor(s / 60) % 60}`.replace(/:(\d)$/, ":0$1") +
    `:${(s % 60).toString().padStart(2, "0")}`
  );
}
