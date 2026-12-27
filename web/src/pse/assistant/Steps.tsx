import { useState } from "react";
import { Clapperboard, Tv, Radio, Music, Headphones, Sparkles } from "lucide-react";
import { guides, type Tool } from "./guides";
import {
  translate,
  checkKey,
  clients,
  countClients,
  L,
  limit,
  mediaIds,
  repeatable,
  suggest,
  toggle,
  usage,
  usages,
  type Plan,
  type Status,
  type Medium,
} from "./model";
import {
  Guide,
  groups,
  label,
  Mounts,
  name,
  NewTab,
  Editor,
  Pick,
  Question,
  Tools,
  type Choices,
} from "./controls";
import { titles, type Result, type PathId } from "./paths";
const icons = {
  movie: Clapperboard,
  show: Tv,
  anime: Sparkles,
  music: Music,
  book: Headphones,
  tv: Radio,
};
const feedback = "https://github.com/Remix-Media/Ether-Remix/issues/new";
export function Feedback() {
  return (
    <div className="ra-between ra-feedback">
      <div>
        <strong>
          {L("Assistant de configuration", "Setup assistant")}{" "}
          <span className="ra-badge">{L("Bêta", "Beta")}</span>
        </strong>
        <p>
          {L(
            "Une étape manque ou vous semble confuse ? Indiquez votre usage et l’étape concernée, sans clés ni liens privés.",
            "Missing or confusing step? Tell us your goal and the step, without keys or private links.",
          )}
        </p>
      </div>
      <NewTab to={feedback}>{L("Donner mon avis sur GitHub", "Send feedback on GitHub")}</NewTab>
    </div>
  );
}
export function Contents({ c }: { c: Choices }) {
  const s = c.plan;
  return (
    <>
      <p>
        {L(
          "Remix réunit vos fichiers et vos services dans une même bibliothèque. Retrouvez vos titres sur vos appareils. Vous choisissez les sources qui fournissent les contenus.",
          "Remix brings your files and services into one library. Find your titles across your devices. You choose the sources that provide the content.",
        )}
      </p>
      <h3>
        {L(
          "Que souhaitez-vous regarder ou écouter ?",
          "What would you like to watch or listen to?",
        )}
      </h3>
      <div className="ra-tiles">
        {mediaIds.map((k) => {
          const Icon = icons[k];
          return (
            <Pick
              key={k}
              on={s.media.includes(k)}
              click={() => c.update({ media: toggle(s.media, k) })}
            >
              <Icon aria-hidden size={22} />
              {label(k)}
            </Pick>
          );
        })}
      </div>
      <Question
        c={c}
        id="setup"
        title={L("Où en êtes-vous ?", "Where are you starting?")}
        items={{
          new: L("Je débute avec Remix", "New to Remix"),
          existing: L("Remix est déjà configuré en partie", "Some services already configured"),
        }}
      />
      {s.answers.setup === "existing" && (
        <p>
          {L(
            "Les accès reconnus seront signalés dans Mes accès. Gardez vos bibliothèques et vérifiez les connexions existantes avant d’en créer d’autres.",
            "Recognised services are flagged under My access. Keep your libraries and check current connections before adding new ones.",
          )}
        </p>
      )}
    </>
  );
}
export function Habits({ c }: { c: Choices }) {
  const s = c.plan,
    options = {
      yes: L("Oui", "Yes"),
      no: L("Non", "No"),
      unknown: L("Je ne sais pas", "Not sure"),
    };
  const fill = suggest(s);
  const choose = (k: Medium) => (s.uses[k]?.length ? s.uses[k] : fill);
  return (
    <>
      <p>
        {L(
          "Combinez plusieurs usages par contenu. Le streaming peut utiliser un cache temporaire. Le téléchargement conserve une copie locale ou distante. Déjà stockés désigne vos dossiers ou votre serveur.",
          "Combine multiple uses per medium. Streaming may use temporary cache. Downloads keep local or remote copies. Already stored covers your folders and servers.",
        )}
      </p>
      {s.media.map((k) => (
        <fieldset key={k}>
          <legend>{label(k)}</legend>
          {k === "tv" ? (
            <p>{L("Direct et guide des programmes", "Live TV and programme guide")}</p>
          ) : (
            <div className="ra-row">
              {usages.map((u) => (
                <Pick
                  key={u}
                  on={!!s.uses[k]?.includes(u)}
                  click={() => c.update({ uses: { ...s.uses, [k]: toggle(s.uses[k] ?? [], u) } })}
                >
                  {translate(usage[u])}
                </Pick>
              ))}
            </div>
          )}
        </fieldset>
      ))}
      {s.media.some((k) => k !== "tv") && (
        <details>
          <summary>{L("Je ne sais pas quoi choisir", "Help me decide")}</summary>
          <Question
            c={c}
            id="own"
            title={L(
              "Avez-vous déjà des fichiers ou un serveur ?",
              "Do you already have files or a server?",
            )}
            items={options}
          />
          <Question
            c={c}
            id="keep"
            title={L(
              "Souhaitez-vous garder les prochains fichiers ?",
              "Do you want to keep future files?",
            )}
            items={options}
          />
          {s.answers.own && s.answers.keep && (
            <div className="ra-row">
              <span>{fill.map((u) => translate(usage[u])).join(" + ")}</span>
              <button
                type="button"
                onClick={() =>
                  c.update({
                    uses: {
                      ...s.uses,
                      ...Object.fromEntries(
                        s.media.filter((k) => k !== "tv").map((k) => [k, choose(k)]),
                      ),
                    },
                  })
                }
              >
                {L("Compléter les lignes vides", "Fill empty rows")}
              </button>
            </div>
          )}
        </details>
      )}
    </>
  );
}
export function Settings({ c, result }: { c: Choices; result: Result }) {
  const s = c.plan,
    a = s.answers;
  function move(k: Tool, delta: number) {
    const priority = [...result.priority];
    const i = priority.indexOf(k);
    priority.splice(i, 1);
    priority.splice(i + delta, 0, k);
    c.update({ priority });
  }
  return (
    <>
      <p>
        {L(
          "Sélectionnez les applications à connecter. Une même application peut servir à plusieurs usages.",
          "Choose the apps to connect. One app may serve multiple purposes.",
        )}
      </p>
      {result.readers.map((r) => (
        <section className="ra-panel" key={r.label}>
          <h3>{r.label}</h3>
          <p>{r.help}</p>
          <Tools c={c} ids={r.ids} />
        </section>
      ))}
      {result.v && (
        <>
          <Question
            c={c}
            id="language"
            title={L("Quelles langues pour les vidéos ?", "Video languages")}
            items={{
              any: L("Sans préférence", "No preference"),
              fr: L("En français", "French audio"),
              vo: L("VO sous-titrée en français", "Original with French subtitles"),
              exceptions: L("VF avec exceptions VOSTFR", "French with original-audio exceptions"),
            }}
          />
          {(a.language === "vo" || a.language === "exceptions") && (
            <>
              <p>
                {L(
                  "Essayez les sous-titres intégrés avant de connecter un fournisseur. Vérifiez séparément les filtres de recherche et les pistes du lecteur.",
                  "Try embedded subtitles before adding a provider. Check search filters separately from player tracks.",
                )}
              </p>
              <Question
                c={c}
                id="strict"
                title={L(
                  "Exiger une piste française pour la recherche principale ?",
                  "Require French audio in the main search?",
                )}
                items={{ yes: L("Oui", "Yes"), no: L("Non", "No") }}
              />
            </>
          )}
          <Question
            c={c}
            id="quality"
            title={L("Qualité souhaitée", "Preferred quality")}
            items={{
              auto: L("Automatique", "Automatic"),
              hd: "HD",
              uhd: "4K",
              low: L("Débit limité", "Limited bandwidth"),
            }}
          />
        </>
      )}
      <Question
        c={c}
        id="sharing"
        title={L("Qui utilisera Remix ?", "Who will use Remix?")}
        items={{
          single: L("Seulement moi", "Just me"),
          family: L("Plusieurs personnes", "Several people"),
        }}
      />
      <Question
        c={c}
        id="remote"
        title={L("Depuis où ?", "Where?")}
        items={{ no: L("À la maison", "At home"), yes: L("Aussi à distance", "Also remotely") }}
      />
      <Question
        c={c}
        id="layout"
        title={L("Bibliothèques", "Libraries")}
        items={{
          keep: L("Garder les choix actuels", "Keep existing choices"),
          custom: L("Examiner les modèles", "Review templates"),
        }}
      />
      {result.priority.length > 1 && (
        <>
          <Question
            c={c}
            id="order"
            title={L("Ordre de vos essais", "Order of checks")}
            items={{
              keep: L("Ordre proposé", "Suggested order"),
              custom: L("Personnaliser", "Customise"),
            }}
          />
          <p>
            {L(
              "Cet ordre organise vos vérifications. Les priorités de lecture se règlent dans Lecture puis Priorités.",
              "This order organises your checks. Set actual playback priorities in Playback, then Priorities.",
            )}
          </p>
          {a.order === "custom" &&
            result.priority.map((k, i) => (
              <div className="ra-between ra-entry" key={k}>
                {i + 1}. {name(k)}
                <div className="ra-row">
                  <button type="button" disabled={!i} onClick={() => move(k, -1)}>
                    {L("Monter", "Move up")}
                  </button>
                  <button
                    type="button"
                    disabled={i === result.priority.length - 1}
                    onClick={() => move(k, 1)}
                  >
                    {L("Descendre", "Move down")}
                  </button>
                </div>
              </div>
            ))}
        </>
      )}
      <h3>{L("Autres réglages facultatifs", "Optional settings")}</h3>
      {groups.map(([id, fr, en]) => {
        const ids = result.extra.filter(
          (k) => guides[k].group === id && !["idx", "passive"].includes(k),
        );
        return ids.length ? (
          <details key={id}>
            <summary>{L(fr, en)}</summary>
            <Tools c={c} ids={ids} />
          </details>
        ) : null;
      })}
      {result.warnings.map((w) => (
        <p className="ra-warning" key={w}>
          {w}
        </p>
      ))}
    </>
  );
}
function targets(s: Plan, result: Result) {
  const ordered = [...result.tasks];
  if (s.answers.order === "custom") {
    let i = 0;
    for (const [index, k] of ordered.entries())
      if (result.priority.includes(k)) ordered[index] = result.priority[i++]!;
  }
  return ordered.flatMap((k) =>
    Array.from({ length: s.counts[k] ?? 1 }, (_, i) => ({ k, i: i + 1, key: checkKey(k, i + 1) })),
  );
}
export function Connections({
  c,
  result,
  review,
  fix,
}: {
  c: Choices;
  result: Result;
  review: boolean;
  fix: (p: PathId) => void;
}) {
  const s = c.plan;
  const list = targets(s, result);
  const [filter, setFilter] = useState("all");
  const pending = list.filter((t) => s.checks[t.key] !== "checked");
  const selected = review
    ? pending
    : list.filter(
        (t) =>
          filter === "all" ||
          (filter === "todo" ? s.checks[t.key] !== "checked" : s.checks[t.key] === filter),
      );
  const status: Record<Status, string> = {
    checked: L("J’ai vérifié", "I checked this"),
    failed: L("À corriger", "Needs fixing"),
    later: L("Plus tard", "Later"),
  };
  const change = (key: string, v: Status) => {
    const checks = { ...s.checks };
    if (checks[key] === v) delete checks[key];
    else checks[key] = v;
    c.update({ checks });
  };
  const language = {
    any: L("Sans préférence", "No preference"),
    fr: "VF",
    vo: "VOSTFR",
    exceptions: L("VF avec exceptions VOSTFR", "French with exceptions"),
  };
  const quality = {
    auto: L("Automatique", "Automatic"),
    hd: "HD",
    uhd: "4K",
    low: L("Débit limité", "Limited bandwidth"),
  };
  const videoIntent = [
    language[s.answers.language as keyof typeof language],
    quality[s.answers.quality as keyof typeof quality],
    s.answers.strict === "yes" && ["vo", "exceptions"].includes(s.answers.language ?? "")
      ? L("Piste française requise", "French audio required")
      : "",
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <>
      <p>
        {review
          ? L(
              "Testez chaque usage sur votre appareil. Les coches rappellent vos essais précédents. Si vous avez remplacé un compte ou un serveur, vérifiez-le à nouveau.",
              "Test each use on your device. Checkmarks record previous tests. If you have replaced an account or server, check it again.",
            )
          : L(
              'Ouvrez un réglage, enregistrez-le dans son onglet et testez-le. De retour ici, indiquez le résultat. Rouvrir la fiche avec "Configurer" remet sa vérification en attente.',
              "Open each setting, save and test it in its own tab. Return here and record the result. Reopening the editor resets this check.",
            )}
      </p>
      {result.paths.map((r) => {
        if (!review && !r.missing) return null;
        return (
          <section key={r.id} className={r.missing ? "ra-warning" : "ra-panel"}>
            <h3>
              {translate(titles[r.id])} · {r.media.map(label).join(", ")}
            </h3>
            <p>{r.missing ? r.advice : r.test}</p>
            {r.missing && (
              <button type="button" onClick={() => fix(r.id)}>
                {L("Compléter mes accès", "Complete my access")}
              </button>
            )}
          </section>
        );
      })}
      {(result.warnings.length > 0 || result.needs.length > 0) && (
        <section className="ra-warning">
          {result.warnings.map((w) => (
            <p key={w}>{w}</p>
          ))}
          {result.needs.map((r) => (
            <p key={r.label}>
              {r.label} · {L("Choisissez un lecteur.", "Choose a player.")}
            </p>
          ))}
          <button type="button" onClick={() => c.update({ step: 3 })}>
            {L("Revoir mes réglages", "Review preferences")}
          </button>
        </section>
      )}
      <div className="ra-between">
        <h3>
          {list.length - pending.length} / {list.length}{" "}
          {L("vérifications personnelles", "manual checks")}
        </h3>
        {!review && (
          <div className="ra-row">
            {Object.entries({
              all: L("Tout", "All"),
              todo: L("À vérifier", "Pending"),
              failed: status.failed,
            }).map(([id, t]) => (
              <button
                type="button"
                key={id}
                aria-pressed={id === filter}
                onClick={() => setFilter(id)}
              >
                {t}
              </button>
            ))}
          </div>
        )}
      </div>
      {review && list.length > pending.length && (
        <details>
          <summary>
            {L(
              "Essais déjà notés à revérifier en cas de changement",
              "Past checks to repeat after changes",
            )}
          </summary>
          {list
            .filter((t) => s.checks[t.key] === "checked")
            .map(({ k, i, key }) => (
              <div className="ra-between" key={key}>
                <span>
                  {name(k)}
                  {(s.counts[k] ?? 1) > 1 ? " · " + i : ""}
                </span>
                <button type="button" onClick={() => change(key, "checked")}>
                  {L("À revérifier", "Check again")}
                </button>
              </div>
            ))}
        </details>
      )}
      {selected.map(({ k, i, key }) => {
        const n = s.counts[k] ?? 1;
        const setCount = (v: number) => c.update({ counts: { ...s.counts, [k]: v } });
        return (
          <section key={key} className="ra-panel">
            <div className="ra-between">
              <h3>
                {name(k)}
                {n > 1 ? " · " + i : ""}{" "}
                {c.enabled.includes(k) && <small>{L("Activé", "Enabled")}</small>}
              </h3>
              <Editor c={c} id={k} index={i} />
            </div>
            {k === "lang" && <p>{videoIntent}</p>}
            {k === "disk" && <Mounts s={s} ids={result.local} />}
            {k === "audio" && <Mounts s={s} ids={["book"]} />}
            {clients.includes(k) && (
              <p>
                {L(
                  "Exemple de volume en lecture seule côté Remix. Adaptez les deux chemins au client.",
                  "Example read-only mount for Remix. Adapt both paths to your client.",
                )}{" "}
                <code>/srv/torrents:/downloads:ro</code>
              </p>
            )}
            {k === "prio" && s.answers.order === "custom" && (
              <p>{result.priority.map(name).join(" → ")}</p>
            )}
            <details>
              <summary>{L("Étapes et prérequis", "Steps and prerequisites")}</summary>
              <Guide id={k} />
            </details>
            <div className="ra-between">
              <div className="ra-row">
                {(Object.keys(status) as Status[]).map((v) => (
                  <button
                    key={v}
                    type="button"
                    aria-pressed={s.checks[key] === v}
                    onClick={() => change(key, v)}
                  >
                    {status[v]}
                  </button>
                ))}
              </div>
              {repeatable.includes(k) && i === n && (
                <div className="ra-row">
                  {n > 1 && (
                    <button type="button" onClick={() => setCount(n - 1)}>
                      {L("Retirer la dernière", "Remove last")}
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={n >= limit(k) || (clients.includes(k) && countClients(s) >= 3)}
                    onClick={() => setCount(n + 1)}
                  >
                    {L("+ Autre instance", "+ Another instance")}
                  </button>
                </div>
              )}
            </div>
            {s.checks[key] === "failed" && (
              <p className="ra-warning">
                {L(
                  "Reprenez les prérequis puis consultez le diagnostic avant de réessayer.",
                  "Check prerequisites and diagnostics before retrying.",
                )}
              </p>
            )}
          </section>
        );
      })}
      {review && (
        <>
          <h3>{L("Votre parcours", "Your plan")}</h3>
          {s.media.map((k) => (
            <p key={k}>
              {label(k)} ·{" "}
              {k === "tv"
                ? L("Direct", "Live")
                : s.uses[k]?.map((u) => translate(usage[u])).join(" + ")}
            </p>
          ))}
          {result.v && <p>{videoIntent}</p>}
          <p>{result.tasks.map(name).join(" · ")}</p>
          <button type="button" onClick={() => window.print()}>
            {L("Imprimer le bilan", "Print report")}
          </button>
        </>
      )}
      <div className="ra-row">
        <NewTab to="/remix/diagnostic">{L("Diagnostic", "Diagnostics")}</NewTab>
        <NewTab to="/remix/sources">{L("Gérer les sources", "Manage sources")}</NewTab>
      </div>
    </>
  );
}
