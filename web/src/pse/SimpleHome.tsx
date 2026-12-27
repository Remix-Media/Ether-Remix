import { ReleasePath } from "./assistant/ReleasePath";
import { isTool } from "./assistant/guides";
import { useEffect, useRef, useState } from "react";
import { LoadingRows } from "../components/feedback";
import { useApp } from "../app-context";
import { setSetupFlag } from "./remixMode";
import { Access } from "./assistant/Access";
import { Feedback, Contents, Habits, Settings, Connections } from "./assistant/Steps";
import { NewTab, Tools, forPath, label, type Choices } from "./assistant/controls";
import {
  translate,
  blank,
  toggleAccess,
  keyFor,
  L,
  maxStep,
  missingUsage,
  restore,
  type Plan,
} from "./assistant/model";
import { build, isRequest, titles, type PathId } from "./assistant/paths";
import { useInventory } from "./assistant/inventory";
import "./assistant/style.css";

const steps = [
  ["Mes contenus", "My content"],
  ["Mes habitudes", "My habits"],
  ["Mes accès", "My access"],
  ["Mes réglages", "Preferences"],
  ["Mes connexions", "Connections"],
  ["Premier essai", "First test"],
] as const;

export function SimpleHome() {
  const { boot } = useApp();
  // The shell can mount between login and the authenticated bootstrap.
  if (!boot || (boot.authRequired && !boot.authenticated)) return <LoadingRows rows={3} />;
  const storage = keyFor(boot.serverName ?? "", boot.admins?.id);
  return <Assistant key={storage} storage={storage} />;
}
function readPlan(storage: string) {
  try {
    const raw = localStorage.getItem(storage);
    return { raw, plan: restore(raw), temporary: false };
  } catch {
    return { raw: null, plan: blank(), temporary: true };
  }
}

// Never write on mount or replay a stale tab over a newer plan or a reset.
function useLocalPlan(storage: string) {
  const [draft, setDraft] = useState(() => readPlan(storage));
  useEffect(() => {
    if (draft.temporary) return;
    function sync() {
      const current = readPlan(storage);
      if (!current.temporary && current.raw !== draft.raw) setDraft(current);
    }
    const changed = (event: StorageEvent) => {
      if (event.key === storage || event.key === null) sync();
    };
    window.addEventListener("storage", changed);
    window.addEventListener("pageshow", sync);
    sync();
    return () => {
      window.removeEventListener("storage", changed);
      window.removeEventListener("pageshow", sync);
    };
  }, [storage, draft.raw, draft.temporary]);
  function setPlan(update: Plan | ((old: Plan) => Plan)) {
    const plan = typeof update === "function" ? update(draft.plan) : update;
    if (!draft.temporary) {
      try {
        const previous = localStorage.getItem(storage);
        if (previous !== draft.raw) {
          setDraft({ raw: previous, plan: restore(previous), temporary: false });
          return;
        }
        const raw = JSON.stringify(plan);
        localStorage.setItem(storage, raw);
        setDraft({ raw, plan, temporary: false });
        return;
      } catch {
        // Retain the current choices in memory when storage is blocked.
      }
    }
    setDraft({ raw: null, plan, temporary: true });
  }
  return { plan: draft.plan, temporary: draft.temporary, setPlan };
}
function Assistant({ storage }: { storage: string }) {
  const top = useRef<HTMLHeadingElement>(null);
  const { plan, setPlan, temporary } = useLocalPlan(storage);
  const [current, setCurrent] = useState<PathId>();
  const [reset, setReset] = useState(false);
  const inventory = useInventory();
  const legacy = inventory.ids.includes("seerr");
  const result = build(plan, legacy);
  const step = plan.step;
  const allowed = maxStep(plan);
  const missing = missingUsage(plan);
  useEffect(() => {
    setSetupFlag("wizard");
  }, []);
  const previous = useRef(step);
  useEffect(() => {
    if (previous.current !== step) {
      previous.current = step;
      top.current?.focus({ preventScroll: true });
      top.current?.closest(".remix-assistant")?.scrollIntoView?.({ block: "start" });
    }
  }, [step]);
  function update(patch: Partial<Plan>) {
    setPlan((old) => {
      const next = { ...old, ...patch };
      next.step = Math.min(maxStep(next), next.step);
      // A previous check must not certify a changed setup. Preserve checks on navigation.
      if (patch.counts) {
        // One extra instance must not erase the checks of every other provider.
        next.checks = Object.fromEntries(
          Object.entries(old.checks).filter(([id]) => {
            const [key, index] = id.split(".");
            return isTool(key) && Number(index) <= (next.counts[key] ?? 1);
          }),
        );
      } else if (patch.answers || patch.media || patch.uses || patch.selected || patch.priority)
        next.checks = {};
      return next;
    });
    setReset(false);
  }
  const c: Choices = {
    plan,
    update,
    enabled: inventory.ids,
    toggleTool: (k) => {
      const patch = toggleAccess(plan, k);
      const { selected, answers } = patch;
      if (selected.includes(k) && isRequest(k)) {
        answers.requests = "yes";
        if (plan.expert && current !== "requests") setCurrent("requests");
      }
      update(patch);
    },
  };
  const active = result.paths.find((p) => p.id === current) ?? result.paths[0];
  const detected = inventory.ids.filter(
    (k) =>
      step === 2 &&
      (plan.expert
        ? !plan.selected.includes(k)
        : !!active?.allowed.includes(k) && !active.selected.includes(k)),
  );
  const next = result.paths.find((p) => p !== active && p.missing);
  const jump = (id: PathId | undefined) => {
    setCurrent(id);
    top.current?.closest(".remix-assistant")?.scrollIntoView?.({ block: "start" });
  };
  const fix = (id: PathId) => {
    setCurrent(id);
    update({ step: 2 });
  };
  return (
    <div className="remix-assistant">
      <Feedback />
      <div className="ra-between">
        <div className="ra-row">
          {[false, true].map((expert) => (
            <button
              type="button"
              key={String(expert)}
              aria-pressed={plan.expert === expert}
              onClick={() => update({ expert })}
            >
              {expert ? L("Expert", "Expert") : L("Guidé", "Guided")}
            </button>
          ))}
        </div>
        <small>
          {temporary
            ? L(
                "Stockage local indisponible. Gardez cet onglet ouvert.",
                "Browser storage unavailable. Keep this tab open.",
              )
            : L("Parcours enregistré sur ce navigateur.", "Plan saved in this browser.")}
        </small>
      </div>
      <nav aria-label={L("Étapes de configuration", "Setup steps")} className="ra-row">
        {steps.map(([fr, en], i) => (
          <button
            type="button"
            key={fr}
            disabled={i > allowed}
            aria-current={step === i ? "step" : undefined}
            onClick={() => update({ step: i })}
          >
            {i + 1}. {L(fr, en)}
          </button>
        ))}
      </nav>
      <h2 tabIndex={-1} ref={top}>
        {step === 0 ? L("Bienvenue dans Remix", "Welcome to Remix") : translate(steps[step]!)}
      </h2>
      {step === 0 && <Contents c={c} />}
      {step === 1 && <Habits c={c} />}
      {step === 2 && (
        <>
          {detected.length > 0 && (
            <div className="ra-panel">
              <h3>{L("Déjà activés dans Remix", "Already enabled in Remix")}</h3>
              <p>
                {L(
                  "Sélectionnez les accès à réutiliser. Leur activation ne garantit pas la lecture.",
                  "Choose which connections to reuse. Enabled does not guarantee playback.",
                )}
              </p>
              <Tools c={plan.expert ? c : forPath(c, active)} ids={detected} />
            </div>
          )}
          <Access c={c} result={result} current={current} setCurrent={jump} />
        </>
      )}
      {(step === 3 || step === 5) && (
        <ReleasePath c={c} result={result} state={inventory.indexing} review={step === 5} />
      )}
      {step === 3 && <Settings c={c} result={result} />}
      {step >= 4 && <Connections key={step} c={c} result={result} review={step === 5} fix={fix} />}
      {(step === 2 || step === 4) && (
        <div className="ra-row">
          <button type="button" onClick={inventory.refresh}>
            {L("Actualiser les accès", "Refresh access")}
          </button>
          <small>
            {inventory.partial
              ? L(
                  "Détection partielle. Vérifiez vos accès dans les éditeurs.",
                  "Partial detection. Check the editors.",
                )
              : L(
                  "Les accès reconnus sont relus au retour dans cet onglet.",
                  "Recognised connections refresh when you return to this tab.",
                )}
          </small>
        </div>
      )}
      {step < 2 && step === allowed && (
        <p>
          {step === 0
            ? L("Sélectionnez au moins un contenu.", "Choose at least one type of content.")
            : missing &&
              label(missing) +
                " · " +
                L(
                  "Choisissez un usage ou ouvrez le conseil ci-dessus.",
                  "Pick a use or open the help above.",
                )}
        </p>
      )}
      <footer className="ra-between">
        <div className="ra-row">
          {step > 0 && (
            <button type="button" onClick={() => update({ step: step - 1 })}>
              ← {L("Retour", "Back")}
            </button>
          )}
          {step >= 2 && (
            <small>
              {result.tasks.length} {L("fiches", "guides")}
            </small>
          )}
        </div>
        {step === 2 && next && !active?.missing ? (
          <button className="ra-primary" type="button" onClick={() => jump(next.id)}>
            {L("Compléter", "Complete")} · {translate(titles[next.id])} →
          </button>
        ) : (
          step < 5 && (
            <button
              className="ra-primary"
              type="button"
              disabled={step >= allowed}
              onClick={() => update({ step: step + 1 })}
            >
              {step === 2 && active?.missing
                ? L("Compléter plus tard", "Complete later")
                : L("Continuer", "Continue")}{" "}
              →
            </button>
          )
        )}
      </footer>
      <details>
        <summary>{L("Autres options", "Other options")}</summary>
        <p>
          {L(
            "Le mode expert du parcours ne change pas le menu général. Les réglages groupés avec aperçu et confirmation restent disponibles dans l’assistant classique. Recommencer efface seulement les réponses et vérifications sur ce navigateur.",
            "Expert guidance leaves the main menu unchanged. The classic assistant still provides reviewed bulk changes. Starting over clears only answers and checks in this browser.",
          )}
        </p>
        <div className="ra-row">
          <NewTab to="/remix/assistant">{L("Assistant classique", "Classic assistant")}</NewTab>
          {reset ? (
            <>
              <button
                type="button"
                onClick={() => {
                  setPlan(blank());
                  setCurrent(undefined);
                  setReset(false);
                }}
              >
                {L("Effacer mon parcours", "Clear my plan")}
              </button>
              <button type="button" onClick={() => setReset(false)}>
                {L("Annuler", "Cancel")}
              </button>
            </>
          ) : (
            <button type="button" onClick={() => setReset(true)}>
              {L("Recommencer", "Start over")}
            </button>
          )}
        </div>
      </details>
    </div>
  );
}
