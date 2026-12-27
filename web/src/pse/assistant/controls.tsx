import { ArrowUpRight, Check } from "lucide-react";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { CATEGORIES } from "../navigation";
import { guides, type Tool } from "./guides";
import { build, type Path } from "./paths";
import {
  translate,
  L,
  media,
  inPath,
  answersFor,
  protocolKeys,
  scopedPlan,
  sharedAccess,
  toggleAccess,
  type Plan,
  type Medium,
} from "./model";

export const name = (key: Tool) => translate(guides[key].name);
export const label = (id: Medium) => translate(media[id]);
export const groups: [string, string, string][] = [
  ...CATEGORIES.map(([id, fr, en]): [string, string, string] => [id, fr, en]),
  ["servers", "Serveurs et imports", "Servers and imports"],
  ["players", "Applications et lecteurs", "Apps and players"],
  ["library", "Bibliothèques et découverte", "Libraries and discovery"],
  ["automation", "Automatisation et transferts", "Automation and transfers"],
  ["playback", "Lecture, langues et qualité", "Playback, languages and quality"],
  ["playlists", "Playlists et radios", "Playlists and radio"],
  ["access", "Accès et réseau", "Access and network"],
  ["tracking", "Suivi et outils Plex", "History and Plex tools"],
  ["visual", "Affiches et apparence", "Artwork and appearance"],
  ["notifications", "Notifications", "Notifications"],
  ["admin", "Administration", "Administration"],
  ["ai", "Modèles de langage", "Language models"],
];
export function NewTab({
  to,
  children,
  onOpen,
}: {
  to: string;
  children: ReactNode;
  onOpen?: () => void;
}) {
  const props = {
    onClick: onOpen,
    onAuxClick: (event: { button: number }) => {
      if (event.button === 1) onOpen?.();
    },
    className: "ra-button",
    target: "_blank",
    rel: "noopener noreferrer",
  };
  const content = (
    <>
      {children}
      <ArrowUpRight size={15} aria-hidden />
      <span className="sr-only">{L("Nouvel onglet", "New tab")}</span>
    </>
  );
  return to.startsWith("https://") ? (
    <a href={to} {...props}>
      {content}
    </a>
  ) : (
    <Link to={to} {...props}>
      {content}
    </Link>
  );
}
export function Pick({
  on,
  click,
  children,
}: {
  on: boolean;
  click: () => void;
  children: ReactNode;
}) {
  return (
    <button type="button" aria-pressed={on} onClick={click}>
      <span className="ra-tick">{on && <Check size={13} aria-hidden />}</span>
      {children}
    </button>
  );
}
export interface Choices {
  plan: Plan;
  update: (patch: Partial<Plan>) => void;
  toggleTool: (id: Tool) => void;
  enabled: Tool[];
}
export function forPath(c: Choices, path?: Path, paths?: Path[]): Choices {
  if (!path) return c;
  const { id, selected } = path;
  const plan = scopedPlan(c.plan);
  const answers = answersFor(plan, id);
  return {
    ...c,
    plan: { ...plan, answers, selected },
    toggleTool(k) {
      if (!sharedAccess.includes(k)) return c.toggleTool(k);
      // Old drafts and unscoped expert selections can be active in several
      // workflows. Removing one of those uses must preserve the other ones.
      if (selected.includes(k) && !plan.scopes[k]) {
        const ids = (paths ?? build(plan).paths)
          .filter((p) => p.selected.includes(k))
          .map((p) => p.id);
        return c.update(toggleAccess({ ...plan, scopes: { ...plan.scopes, [k]: ids } }, k, id));
      }
      c.update(toggleAccess(plan, k, id));
    },
    update(patch) {
      if (!patch.answers) return c.update(patch);
      const global = { ...patch.answers };
      const route = { ...plan.protocols[id] };
      for (const key of protocolKeys) {
        if (patch.answers[key] !== answers[key]) route[key] = patch.answers[key];
        if (plan.answers[key] !== undefined) global[key] = plan.answers[key];
        else delete global[key];
      }
      c.update({ ...patch, answers: global, protocols: { ...plan.protocols, [id]: route } });
    },
  };
}
// These are personal notes, not an API test. Reopening an editor can replace
// the account behind the same tool. Never carry its old success into the report.
export function Editor({ c, id, index }: { c: Choices; id: Tool; index?: number }) {
  const reopen = () => {
    const checks = { ...c.plan.checks };
    let changed = false;
    for (const [key, status] of Object.entries(checks)) {
      if (
        status !== "checked" ||
        !(index === undefined ? key.startsWith(id + ".") : key === id + "." + index)
      )
        continue;
      delete checks[key];
      changed = true;
    }
    if (changed) c.update({ checks });
  };
  const rd = id === "netmusic" && inPath(c.plan, "db-rd", "music");
  const mixed = rd && (inPath(c.plan, "db-ad", "music") || inPath(c.plan, "db-tb", "music"));
  const plex =
    id === "remote" && (c.plan.selected.includes("px") || c.plan.selected.includes("plexamp"));
  const to = plex ? "/apps/plex/remote" : rd && !mixed ? guides.mu_2.to : guides[id].to;
  return (
    <>
      <NewTab to={to} onOpen={reopen}>
        {L("Configurer", "Configure")}
      </NewTab>
      {mixed && (
        <NewTab to={guides.mu_2.to} onOpen={reopen}>
          {L("Configurer Real-Debrid", "Configure Real-Debrid")}
        </NewTab>
      )}
    </>
  );
}
export function Tools({
  ids,
  c,
  labels = {},
}: {
  ids: Tool[];
  c: Choices;
  labels?: Partial<Record<Tool, string>>;
}) {
  return (
    <div className="ra-row">
      {ids.map((k) => (
        <Pick key={k} on={c.plan.selected.includes(k)} click={() => c.toggleTool(k)}>
          {labels[k] ?? name(k)}
          {c.enabled.includes(k) && <small>{L("Activé", "Enabled")}</small>}
        </Pick>
      ))}
    </div>
  );
}
export function Question({
  id,
  title,
  items,
  c,
}: {
  id: keyof Plan["answers"];
  title: string;
  items: Record<string, string>;
  c: Choices;
}) {
  return (
    <fieldset>
      <legend>{title}</legend>
      <div className="ra-row">
        {Object.entries(items).map(([v, n]) => (
          <button
            type="button"
            key={v}
            aria-pressed={c.plan.answers[id] === v}
            onClick={() => c.update({ answers: { ...c.plan.answers, [id]: v } })}
          >
            {n}
          </button>
        ))}
      </div>
    </fieldset>
  );
}
const documentation = "https://github.com/Remix-Media/Ether-Remix/blob/main/docs/";
const accounts: Partial<Record<Tool, string>> = {
  "db-ad": "https://alldebrid.com/apikeys",
  "db-tb": "https://torbox.app/settings",
  "db-rd": "https://real-debrid.com/apitoken",
  "db-tr": "https://torrin.app/app/settings",
  "db-premium": "https://www.premiumize.me/account",
  "db-dl": "https://debrid-link.com/webapp/apikey",
  "db-oc": "https://offcloud.com/#/account",
  lib: "https://libnup.com/api",
};
export function Guide({ id }: { id: Tool }) {
  const g = guides[id];
  const en = L("fr", "en") === "en";
  const englishFallback = [
    "ALKODIQUES-SETUP",
    "AUDIO-SOURCES",
    "STREAMFUSION",
    "SUBSENSE",
  ].includes(g.doc);
  const doc =
    g.doc === "user-guide"
      ? "user-guide.md"
      : "pse/" + g.doc + "." + (en && !englishFallback ? "en" : "fr") + ".md";
  const link = accounts[id];
  return (
    <div className="ra-guide">
      {en ? (
        <p>{g.en}</p>
      ) : (
        <ol>
          {g.steps.map((t, i) => (
            <li key={i}>{t}</li>
          ))}
        </ol>
      )}
      <div className="ra-row">
        {link && (
          <NewTab to={link}>
            {L("Mon compte", "My account")} {name(id)}
          </NewTab>
        )}
        <NewTab to={documentation + doc}>{en && englishFallback ? "Guide (FR)" : "Guide"}</NewTab>
      </div>
    </div>
  );
}
export function Mounts({ s, ids }: { s: Plan; ids: Medium[] }) {
  const folders = {
    movie: "films",
    show: "series",
    anime: "animes",
    book: "livres-audio",
    music: "musique",
    tv: "tv",
  };
  return (
    <details>
      <summary>
        {L("Comment monter les dossiers dans Docker ?", "How do I mount folders in Docker?")}
      </summary>
      <p>
        {L(
          "Exemple à adapter dans Dockge ou Compose. Pour un NAS, montez le partage SMB ou NFS sur la machine Docker avant de lancer le conteneur. Conservez les volumes de configuration et de cache.",
          "Adapt this example in Dockge or Compose. Mount NAS shares on the Docker host before starting the container. Keep existing config and cache volumes.",
        )}
      </p>
      <pre>
        {"volumes:\n" +
          [...new Set(ids)]
            .map(
              (f) =>
                "  - " +
                (s.answers.mount === "nas" ? "/mnt/nas/" : "/srv/media/") +
                folders[f] +
                ":/media/" +
                folders[f] +
                ":ro",
            )
            .join("\n")}
      </pre>
      <p>
        {L(
          "À gauche, le dossier existant sur l’hôte. Dans Remix, saisissez le chemin de droite sans :ro. Ce suffixe limite l’accès à la lecture. Vérifiez les permissions avant l’analyse.",
          "The host folder is on the left. In Remix, enter the path on the right without :ro. This suffix makes the mount read-only. Check permissions before scanning.",
        )}
      </p>
    </details>
  );
}
