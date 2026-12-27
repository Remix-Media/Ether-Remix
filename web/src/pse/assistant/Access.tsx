import { useState } from "react";
import { group, guides, type Tool } from "./guides";
import { translate, addons, L } from "./model";
import { titles, type Path, type PathId, type Result } from "./paths";
import {
  groups,
  NewTab,
  forPath,
  Editor,
  Pick,
  Question,
  Tools,
  label,
  name,
  Guide,
  Mounts,
  type Choices,
} from "./controls";

const norm = (s: string) =>
  s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]/g, "");
function Catalogue({ c }: { c: Choices }) {
  const [query, setQuery] = useState("");
  const q = norm(query);
  const found = groups
    .map(([id, fr, en]) => ({
      id,
      title: L(fr, en),
      ids: group(id).filter(
        (k) =>
          !q ||
          norm(
            fr + en + guides[k].name.join(" ") + guides[k].steps.join(" ") + guides[k].en,
          ).includes(q),
      ),
    }))
    .filter((row) => row.ids.length);
  return (
    <section>
      <h3>{L("Toutes les sources et tous les outils", "All sources and tools")}</h3>
      <p>
        {L(
          "Le mode expert inclut également les outils choisis hors de vos usages. Repassez en guidé pour filtrer le plan.",
          "Expert mode includes tools outside your current goals. Switch back to guided mode to filter the plan.",
        )}
      </p>
      <input
        type="search"
        value={query}
        placeholder={L("Rechercher un service ou un protocole", "Search services and protocols")}
        aria-label={L("Rechercher un outil", "Search tools")}
        onChange={(ev) => setQuery(ev.target.value)}
      />
      {!found.length && <p>{L("Aucun outil trouvé.", "No matches.")}</p>}
      {found.map(({ id, title, ids }) => (
        <details key={id + (q ? "filtered" : "all")} open={q ? true : undefined}>
          <summary>
            {title} · {ids.filter((k) => c.plan.selected.includes(k)).length}/{ids.length}
          </summary>
          {ids.map((k) => (
            <div key={k} className="ra-entry">
              <div className="ra-between">
                <Pick on={c.plan.selected.includes(k)} click={() => c.toggleTool(k)}>
                  {name(k)}
                </Pick>
                <Editor c={c} id={k} />
              </div>
              <details>
                <summary>{L("Comment ça marche ?", "How does it work?")}</summary>
                <Guide id={k} />
              </details>
            </div>
          ))}
        </details>
      ))}
    </section>
  );
}
function Questions({ c, r }: { c: Choices; r: Path }) {
  const a = c.plan.answers;
  const yes = L("Oui", "Yes"),
    no = L("Non", "No"),
    unknown = L("Je ne sais pas", "Not sure");
  return (
    <>
      {r.id === "local" && (
        <>
          <Question
            c={c}
            id="access"
            title={L("Avez-vous un serveur multimédia ?", "Do you already have a media server?")}
            items={{
              folders: L("Juste mes dossiers", "Folders only"),
              owner: L("Oui, je le gère", "I manage it"),
              guest: L("On m’a invité", "Guest access"),
              unknown,
            }}
          />
          {a.access === "guest" && (
            <Question
              c={c}
              id="files"
              title={L(
                "Pouvez-vous ouvrir les fichiers directement ?",
                "Can you access the files directly?",
              )}
              items={{ yes, no }}
            />
          )}
          {r.selected.includes("ib") && (
            <Question
              c={c}
              id="musicFolders"
              title={L(
                "Avez-vous aussi des dossiers de musique à monter en plus d’iBroadcast ?",
                "Do you also have music folders to mount alongside iBroadcast?",
              )}
              items={{ yes, no }}
            />
          )}
          {r.required.includes("disk") && (
            <>
              <Question
                c={c}
                id="mount"
                title={L("Où sont les fichiers ?", "Where are the files?")}
                items={{ host: L("Machine Docker", "Docker host"), nas: "NAS", unknown }}
              />
              <Mounts
                s={c.plan}
                ids={r.media.filter((k) => k !== "music" || r.required.includes("localmusic"))}
              />
            </>
          )}
        </>
      )}
      {addons
        .filter((k) => r.selected.includes(k))
        .map((k) => (
          <Question
            key={k}
            c={c}
            id={k}
            title={name(k) + " · " + L("Que fournit cet addon ?", "What does it provide?")}
            items={{
              direct: L("Lien vidéo direct", "Direct stream"),
              torrent: "Torrents",
              catalog: L("Affiches uniquement", "Posters only"),
              unknown,
            }}
          />
        ))}
      {(["pro", "sites"] as const)
        .filter((k) => r.selected.includes(k))
        .map((k) => (
          <Question
            key={k}
            c={c}
            id={k}
            title={name(k) + " · " + L("Quels résultats utilisez-vous ?", "What do you use?")}
            items={
              r.id === "music" || r.id === "tracks"
                ? { torrent: "BitTorrent" }
                : { torrent: "BitTorrent", usenet: "Usenet", both: L("Les deux", "Both") }
            }
          />
        ))}
      {r.selected.includes("lib") && (
        <Question
          c={c}
          id="lib"
          title={L("Comment alimenter Libnup ?", "How will you add files to Libnup?")}
          items={{ search: L("Par recherche", "Search"), ddl: L("Lien direct", "Direct link") }}
        />
      )}
      {r.selected.includes("orbit") && (
        <Question
          c={c}
          id="format"
          title={L("Quel type de livre audio ?", "What kind of audiobook?")}
          items={{
            book: L("Édition enregistrée", "Recorded edition"),
            epub: "EPUB → M4B",
            both: L("Les deux", "Both"),
          }}
        />
      )}
    </>
  );
}
export function Access({
  c,
  result,
  current,
  setCurrent,
}: {
  c: Choices;
  result: Result;
  current: PathId | undefined;
  setCurrent: (id: PathId | undefined) => void;
}) {
  const r = result.paths.find((path) => path.id === current) ?? result.paths[0];
  if (!r) return null;
  const scoped = forPath(c, r, result.paths);
  const next = result.paths.find((p) => p !== r && p.missing);
  const labels: Partial<Record<Tool, string>> = {
    "st-public": L("Instances publiques", "Public instances"),
    "st-self": L("Moi ou un hébergeur privé", "Self-hosted or private instance"),
    st: L("Je ne sais pas", "Not sure"),
  };
  const queue = (on: boolean) => {
    c.update({ answers: { ...c.plan.answers, requests: on ? "yes" : "no" } });
    setCurrent(on ? "requests" : undefined);
  };
  return (
    <>
      <p>
        {L(
          "Cochez ce que vous avez déjà. Plusieurs comptes et sources peuvent fonctionner ensemble. Les choix restent modifiables.",
          "Select what you already have. Multiple accounts and sources can work together. You can revise your choices.",
        )}
      </p>
      <div className="ra-row">
        {result.paths.map((p) => (
          <button type="button" key={p.id} aria-pressed={r === p} onClick={() => setCurrent(p.id)}>
            {translate(titles[p.id])}
            {p.missing ? " · " + L("à compléter", "incomplete") : ""}
          </button>
        ))}
        {result.requestable && c.plan.answers.requests !== "yes" && (
          <button type="button" onClick={() => queue(true)}>
            + {L("Gérer les demandes", "Manage requests")}
          </button>
        )}
      </div>
      <div key={r.id}>
        <section className="ra-coach">
          <small>{r.media.map(label).join(" · ")}</small>
          <h3>{translate(titles[r.id])}</h3>
          <p aria-live="polite">{r.advice}</p>
          <div className="ra-row">
            {r.id === "stream" &&
              addons.some(
                (k) =>
                  r.selected.includes(k) &&
                  (!scoped.plan.answers[k] || scoped.plan.answers[k] === "unknown"),
              ) && (
                <NewTab to={guides.st.to}>
                  {L("Vérifier mes addons Stremio", "Review Stremio add-ons")}
                </NewTab>
              )}
            {r.next.map((k) => (
              <button type="button" key={k} onClick={() => scoped.toggleTool(k)}>
                + {name(k)}
              </button>
            ))}
            {!r.missing && (
              <button
                className="ra-primary"
                type="button"
                onClick={() => (next ? setCurrent(next.id) : c.update({ step: 3 }))}
              >
                {next
                  ? L("Compléter", "Complete") + " · " + translate(titles[next.id])
                  : L("Choisir mes lecteurs", "Choose players")}{" "}
                →
              </button>
            )}
            {r.id === "requests" && (
              <button type="button" onClick={() => queue(false)}>
                {L("Continuer sans les demandes", "Skip requests")}
              </button>
            )}
          </div>
          {!!r.selected.length && (
            <>
              <small>
                {L("Choix retenus · cliquez pour retirer", "Selected · click to remove")}
              </small>
              <Tools c={scoped} ids={r.selected} />
            </>
          )}
        </section>
        {result.paths.length > 1 &&
          r.allowed.some((k) =>
            result.paths.some((p) => p.id !== r.id && p.allowed.includes(k)),
          ) && (
            <p>
              {L(
                "Choisissez vos accès pour cet usage. Pour réutiliser un compte ou un indexeur ailleurs, cochez-le aussi dans le parcours concerné.",
                "Choose services for this use. To reuse an account or indexer elsewhere, select it in that workflow too.",
              )}
            </p>
          )}
        <Questions c={scoped} r={r} />
        {r.id === "requests" && (
          <p>
            {r.allowed.includes("native") &&
              L(
                "Un serveur natif et un scanner à la fois. SeerrCatalog peut rester actif. ",
                "One native server and scanner at a time. SeerrCatalog can remain active. ",
              )}
            {r.allowed.includes("audioKey") &&
              L(
                "Les destinations audio sont émulées par Remix avec une clé SeerrNG dédiée.",
                "Remix emulates audio destinations with a dedicated SeerrNG key.",
              )}
          </p>
        )}
        {r.id === "acquire" && (
          <p>
            {L(
              "ReadMeABook et Shelfmark sont deux alternatives. Choisissez un seul service.",
              "Choose one request service, either ReadMeABook or Shelfmark.",
            )}
          </p>
        )}
        {groups.map(([g, fr, en]) => {
          const ids = r.allowed.filter((k) => guides[k].group === g);
          if (!ids.length) return null;
          const isAddon = g === "stremio" && ids.includes("st-self");
          return (
            <details
              key={g}
              open={
                r.id === "requests" || r.id === "local" || r.allowed.length <= 8 ? true : undefined
              }
            >
              <summary>
                {L(fr, en)} · {ids.filter((k) => r.selected.includes(k)).length}/{ids.length}
              </summary>
              {isAddon ? (
                <>
                  <h4>{L("Qui héberge vos addons ?", "Who hosts your add-ons?")}</h4>
                  <Tools c={scoped} ids={["st-public", "st-self", "st"]} labels={labels} />
                  <h4>{L("Connaissez-vous leur nom ?", "Do you know their name?")}</h4>
                  <Tools c={scoped} ids={ids.filter((k) => !labels[k])} />
                </>
              ) : (
                <Tools c={scoped} ids={ids} />
              )}
            </details>
          );
        })}
      </div>
      {c.plan.expert && <Catalogue c={c} />}
    </>
  );
}
