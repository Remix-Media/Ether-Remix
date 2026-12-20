import { Button, Switch } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { Link } from "react-router-dom";
import { getLocale } from "../i18n";
import type { EtherConfig } from "../lib/types";
import { moved } from "./SourceOrder";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
export const QUICK_SOURCES = ["alko", "usenet", "torrent", "seedstrem", "debrid", "addons"];
export interface QuickSourceSettings {
  enabled: boolean;
  explicit?: boolean;
  allowQueue?: boolean;
  order?: string[];
  /** Ordre d’affichage complet, sources cochées ou non. */
  rank?: string[];
  seedstremId?: string;
}

/** Ordre complet des sources : rang mémorisé, sinon sélection puis reste. */
export function quickRows(value: QuickSourceSettings): string[] {
  const order = value.order ?? [];
  const rank = value.rank ?? [];
  const known = (list: string[]) =>
    list.filter((id, i) => QUICK_SOURCES.includes(id) && list.indexOf(id) === i);
  const base = rank.length ? [...known(rank), ...known(order)] : known(order);
  const head = known(base);
  return [...head, ...QUICK_SOURCES.filter((id) => !head.includes(id))];
}

export function QuickSources({
  value,
  onChange,
  config,
  values,
}: {
  value: QuickSourceSettings;
  onChange: (v: QuickSourceSettings) => void;
  config: EtherConfig;
  values: Record<string, string>;
}) {
  const legacy = !value.explicit && !!config.resolver?.sourceOrder?.quick?.enabled;
  const order = legacy
    ? Array.from(new Set([...(value.order ?? []), "addons"]))
    : (value.order ?? []);
  const rows = quickRows(value);
  const recipes = [
    {
      label: L(
        "Alkodiques, Usenet, torrents, BitTorrent",
        "Alkodiques, Usenet, torrents, BitTorrent",
      ),
      steps: ["alko", "usenet", "debrid", "torrent", "seedstrem"],
    },
    { label: L("Sans débrideur", "No debrid"), steps: ["usenet", "torrent", "seedstrem"] },
    { label: L("Alkodiques puis torrents", "Alkodiques then torrents"), steps: ["alko", "debrid"] },
    { label: L("Stremio uniquement", "Stremio only"), steps: ["addons"] },
  ];
  const apply = (steps: string[]) =>
    onChange({
      ...value,
      enabled: true,
      explicit: true,
      allowQueue: false,
      order: steps,
      rank: [...steps, ...QUICK_SOURCES.filter((id) => !steps.includes(id))],
    });
  const [dragged, setDragged] = useState<number | null>(null);
  // Réordonne la liste complète ; l’ordre de lecture suit l’ordre affiché des sources cochées.
  const reorder = (next: string[], selected: string[] = order) =>
    onChange({
      ...value,
      explicit: true,
      rank: next,
      order: next.filter((id) => selected.includes(id)),
      ...(!selected.includes("torrent") && value.allowQueue ? { allowQueue: false } : {}),
    });
  const moveTo = (from: number, to: number) => {
    if (from === to || to < 0 || to >= rows.length) return;
    const next = [...rows];
    next.splice(to, 0, next.splice(from, 1)[0] as string);
    reorder(next);
  };
  const indexers = (config.indexers ?? []).filter((ix) => ix.enabled);
  const addons = indexers.filter((ix) => ix.kind === "stremio");
  const labels: Record<string, string> = {
    alko: "Alkodiques",
    debrid: L("Torrents (StreamFusion, indexeurs)", "Torrents (StreamFusion, indexers)"),
    addons: L("Addons Stremio", "Stremio addons"),
    usenet: "Usenet",
    torrent: L("BitTorrent — client distant Ether-Remix", "BitTorrent — Ether-Remix remote client"),
    seedstrem: "BitTorrent — Seedstrem",
  };
  const on = (key: string) => ["on", "true", "1"].includes(values[key] ?? "");
  // StreamFusion lu par son API : il fournit des torrents sans indexeur dans la configuration.
  const sfrApi =
    on("PSE_SFR") && /^https?:/i.test(values.PSE_SFR_URL ?? "") && !!values.PSE_SFR_KEY;
  const ready: Record<string, boolean> = {
    alko:
      (on("PSE_ALKO") || (on("PSE_SFR") && /^postgres(ql)?:/i.test(values.PSE_SFR_URL ?? ""))) &&
      !!config.debrid?.providers?.some((p) => p.enabled && p.kind === "alldebrid"),
    debrid:
      !!config.debrid?.providers?.some((p) => p.enabled && p.kind !== "plugin:remix-torrent") &&
      (sfrApi || indexers.some((ix) => ix.kind !== "stremio" && ix.protocol === "torrent")),
    addons: addons.some((ix) => ix.id !== value.seedstremId),
    usenet:
      !!config.usenet?.providers?.some((p) => p.enabled) &&
      indexers.some((ix) => ix.kind !== "stremio" && ix.protocol !== "torrent"),
    torrent:
      on("PSE_TORRENT") &&
      !!values.PSE_TORRENT_URL &&
      indexers.some((ix) => ix.kind !== "stremio" && ix.protocol === "torrent"),
    seedstrem: addons.some((ix) => ix.id === value.seedstremId),
  };
  const links: Record<string, string> = {
    alko: "alko",
    debrid: "debrid",
    addons: "stremio",
    usenet: "usenet",
    torrent: "torrent",
    seedstrem: "stremio",
  };
  const providers = (config.debrid?.providers ?? []).filter(
    (p) => p.enabled && p.kind !== "plugin:remix-torrent",
  );
  const accounts = providers.map((p) => p.name || p.kind).join(", ");
  const alldebrid = providers.some((p) => p.kind === "alldebrid");
  const torrentIndexers = indexers.filter(
    (ix) => ix.kind !== "stremio" && ix.protocol === "torrent",
  );
  const alkoOn =
    on("PSE_ALKO") || (on("PSE_SFR") && /^postgres(ql)?:/i.test(values.PSE_SFR_URL ?? ""));
  /** Une ligne qui dit ce que fait l’étape : où elle cherche, qui la lit. */
  const detail: Record<string, string> = {
    alko: L(
      `Fichiers vérifiés, lus via ${accounts || "votre débrideur"}`,
      `Verified files, played through ${accounts || "your debrid"}`,
    ),
    debrid: L(
      `Cherche dans ${
        [
          sfrApi && "StreamFusion Reborn",
          torrentIndexers.length > 0 &&
            `${torrentIndexers.length} indexeur${torrentIndexers.length > 1 ? "s" : ""} torrent`,
        ]
          .filter(Boolean)
          .join(" et ") || "aucune source de torrents"
      }, lit via ${accounts || "votre débrideur"}`,
      `Searches ${
        [
          sfrApi && "StreamFusion Reborn",
          torrentIndexers.length > 0 &&
            `${torrentIndexers.length} torrent indexer${torrentIndexers.length > 1 ? "s" : ""}`,
        ]
          .filter(Boolean)
          .join(" and ") || "no torrent source"
      }, plays through ${accounts || "your debrid"}`,
    ),
    addons: L(
      `Flux de ${
        addons
          .filter((ix) => ix.id !== value.seedstremId)
          .map((ix) => ix.name)
          .join(", ") || "aucun addon activé"
      }`,
      `Streams from ${
        addons
          .filter((ix) => ix.id !== value.seedstremId)
          .map((ix) => ix.name)
          .join(", ") || "no enabled add-on"
      }`,
    ),
    usenet: L(
      "Indexeurs Usenet, lus via votre fournisseur",
      "Usenet indexers, played through your provider",
    ),
    torrent: L(
      "Torrents lus par le client BitTorrent d’Ether-Remix",
      "Torrents played by the Ether-Remix BitTorrent client",
    ),
    seedstrem: L(
      "Flux Seedstrem de votre addon Stremio",
      "Seedstrem streams from your Stremio add-on",
    ),
  };
  /** Ce qui manque à une étape, chacun avec l’onglet où le régler. */
  const missing = (id: string): [string, string][] =>
    (
      [
        id === "alko" && !alkoOn && [L("les Alkodiques", "Alkodiques"), "alko"],
        id === "alko" && !alldebrid && [L("un compte AllDebrid", "an AllDebrid account"), "debrid"],
        id === "debrid" &&
          !providers.length && [L("un compte débrideur", "a debrid account"), "debrid"],
        id === "debrid" &&
          !(sfrApi || torrentIndexers.length) && [
            L(
              "StreamFusion Reborn ou un indexeur torrent",
              "StreamFusion Reborn or a torrent indexer",
            ),
            "sfr",
          ],
        id === "addons" &&
          !ready.addons && [L("un addon Stremio activé", "an enabled Stremio add-on"), "stremio"],
        id === "usenet" &&
          !config.usenet?.providers?.some((p) => p.enabled) && [
            L("un fournisseur Usenet", "a Usenet provider"),
            "usenet",
          ],
        id === "usenet" &&
          !indexers.some((ix) => ix.kind !== "stremio" && ix.protocol !== "torrent") && [
            L("un indexeur Usenet", "a Usenet indexer"),
            "indexeurs",
          ],
        id === "torrent" &&
          !(on("PSE_TORRENT") && values.PSE_TORRENT_URL) && [
            L("un client BitTorrent", "a BitTorrent client"),
            "torrent",
          ],
        id === "torrent" &&
          !torrentIndexers.length && [L("un indexeur torrent", "a torrent indexer"), "indexeurs"],
        id === "seedstrem" &&
          !ready.seedstrem && [L("une instance Seedstrem", "a Seedstrem instance"), "stremio"],
      ] as (false | [string, string])[]
    ).filter((m): m is [string, string] => !!m);
  return (
    <section className="space-y-3 rounded border border-border p-3">
      <h3 className="font-medium">
        {L("Choisir un parcours de lecture", "Choose a playback path")}
      </h3>
      <p className="text-sm text-fg-muted">
        {L(
          "Choisissez un profil, ajustez les étapes puis enregistrez. Les étapes non configurées restent visibles pour vous guider.",
          "Choose a profile, adjust the steps, then save. Missing setup stays visible to guide you.",
        )}
      </p>
      <div className="flex flex-wrap gap-2">
        {recipes.map((r) => (
          <Button
            key={r.label}
            size="sm"
            variant="outline"
            aria-pressed={value.enabled && order.join() === r.steps.join()}
            onClick={() => apply(r.steps)}
          >
            {r.label}
          </Button>
        ))}
      </div>
      <label className="flex items-center gap-2">
        <Switch
          checked={value.enabled}
          onChange={(e) =>
            onChange({
              ...value,
              enabled: e.currentTarget.checked,
              ...(value.explicit || legacy ? {} : { explicit: true }),
            })
          }
        />
        {L("Configuration rapide", "Quick setup")}
      </label>
      {value.enabled && (
        <>
          <p className="text-sm text-fg-muted">
            {L(
              "Remix suit les étapes cochées de haut en bas et s’arrête au premier succès. Les filtres de langue et de qualité restent obligatoires. Les addons peuvent contacter leurs propres services. Seedstrem utilise l’instance choisie séparément.",
              "Remix follows checked steps from top to bottom and stops at the first success. Language and quality filters still apply. Addons may contact their own services. Seedstrem uses the separately selected instance.",
            )}
          </p>
          {legacy && (
            <p className="text-sm">
              {L(
                "Votre ancien parcours conserve le repli Stremio. Décochez cette étape pour le retirer.",
                "Your existing path keeps Stremio fallback. Uncheck this step to remove it.",
              )}
            </p>
          )}
          <p aria-live="polite" className="text-sm font-medium">
            {order
              .map((id) => labels[id])
              .filter(Boolean)
              .join(" → ")}
          </p>
          <ol className="space-y-2">
            {rows.map((id, at) => (
              <li
                key={id}
                draggable
                onDragStart={(e) => {
                  setDragged(at);
                  e.dataTransfer.effectAllowed = "move";
                }}
                onDragOver={(e) => {
                  if (dragged !== null) e.preventDefault();
                }}
                onDrop={(e) => {
                  e.preventDefault();
                  if (dragged !== null) moveTo(dragged, at);
                  setDragged(null);
                }}
                onDragEnd={() => setDragged(null)}
                className={`rounded border border-border p-2 ${dragged === at ? "opacity-50" : ""} ${order.includes(id) ? "" : "opacity-70"}`}
              >
                <div className="flex items-center gap-2">
                  <span className="cursor-grab select-none text-fg-muted" aria-hidden="true">
                    ⠿
                  </span>
                  <span className="w-5 text-sm text-fg-muted">
                    {order.includes(id) ? order.indexOf(id) + 1 : "–"}
                  </span>
                  <label className="flex flex-1 items-center gap-2">
                    <input
                      type="checkbox"
                      checked={order.includes(id)}
                      onChange={(e) =>
                        reorder(
                          rows,
                          e.target.checked ? [...order, id] : order.filter((x) => x !== id),
                        )
                      }
                    />
                    {labels[id]}
                  </label>
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={L(`Monter ${labels[id]}`, `Move ${labels[id]} up`)}
                    disabled={at === 0}
                    onClick={() => reorder(moved(rows, at, -1))}
                  >
                    ↑
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={L(`Descendre ${labels[id]}`, `Move ${labels[id]} down`)}
                    disabled={at === rows.length - 1}
                    onClick={() => reorder(moved(rows, at, 1))}
                  >
                    ↓
                  </Button>
                </div>
                <p className="text-sm text-fg-muted">{detail[id]}</p>
                <p className="text-sm text-fg-muted">
                  {ready[id] ? (
                    <>
                      {L("Configurée", "Configured")} ·{" "}
                      <Link className="underline" to={`/remix/sources?source=${links[id]}`}>
                        {L("Paramètres", "Settings")}
                      </Link>
                    </>
                  ) : (
                    <>
                      {L("Non configurée — manque ", "Not configured — missing ")}
                      {missing(id).map(([text, tab], i) => (
                        <span key={tab + text}>
                          {i ? " · " : ""}
                          <Link className="underline" to={`/remix/sources?source=${tab}`}>
                            {text}
                          </Link>
                        </span>
                      ))}
                      {missing(id).length ? (
                        ""
                      ) : (
                        <Link className="underline" to={`/remix/sources?source=${links[id]}`}>
                          {L("les réglages", "settings")}
                        </Link>
                      )}
                    </>
                  )}
                </p>
                {id === "seedstrem" && (
                  <label className="text-sm">
                    {L("Instance Seedstrem déjà installée", "Installed Seedstrem instance")}{" "}
                    <select
                      aria-label={L("Instance Seedstrem", "Seedstrem instance")}
                      className="rounded border border-border bg-surface p-1"
                      value={value.seedstremId ?? ""}
                      onChange={(e) => onChange({ ...value, seedstremId: e.target.value })}
                    >
                      <option value="">{L("Choisir l’instance", "Select instance")}</option>
                      {addons.map((ix) => (
                        <option key={ix.id} value={ix.id}>
                          {ix.name}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
              </li>
            ))}
          </ol>
          {value.explicit && order.includes("torrent") && (
            <label className="flex items-start gap-2 text-sm">
              <input
                type="checkbox"
                checked={!!value.allowQueue}
                onChange={(e) => onChange({ ...value, allowQueue: e.currentTarget.checked })}
              />
              {L(
                "Autoriser la mise en file des torrents manquants sur mon client, selon ses propres permissions. Un ajout accepté arrête les essais. Seedstrem conserve ses propres règles.",
                "Allow queuing missing torrents on my client according to its permissions. A successful enqueue stops further attempts. Seedstrem keeps its own rules.",
              )}
            </label>
          )}
          {!order.length && (
            <p className="text-sm">
              {L(
                "Sélectionnez une étape ou désactivez la configuration rapide.",
                "Select a step or disable quick setup.",
              )}
            </p>
          )}
          <p className="text-sm text-fg-muted">
            {L(
              "Les réglages avancés sont conservés. Enregistrez pour appliquer ces choix.",
              "Advanced settings are preserved. Save to apply these choices.",
            )}
          </p>
        </>
      )}
    </section>
  );
}
