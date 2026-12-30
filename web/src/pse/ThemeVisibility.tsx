import { Button, Select } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { getLocale } from "../i18n";
import { apiFetch } from "../lib/api";
import type { Rule, RuleField } from "../lib/contract";
import { fieldMeta, type FieldMeta, isRuleComplete } from "../lib/rules";
import { RuleRow } from "../pages/collections/RuleRow";
import type { VisibilityRule } from "../pages/libraries/browser/LibraryVisibility";

import { RequesterSelect, type Requester } from "./RequesterSelect";

export type ThemeContentMode = "collections" | "alko" | "seerrWatchlist";

export interface ThemeVisibilityPolicy {
  requester?: Requester;
  watchlist?: Requester;
  availability?: "" | "alko";
  rules: VisibilityRule[];
  default: string;
}
const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const fields: RuleField[] = [
  "title",
  "genre",
  "keyword",
  "studio",
  "country",
  "language",
  "contentRating",
  "year",
  "rating",
  "votes",
  "popularity",
  "runtime",
];
function visibilityMeta(field: RuleField): FieldMeta | undefined {
  const meta = fieldMeta(field);
  if (!meta) return undefined;
  if (field === "keyword" || field === "studio")
    return { ...meta, kind: "facet", facet: field, defaultOp: "in" };
  return meta;
}
export const emptyThemeVisibility = (): ThemeVisibilityPolicy => ({ rules: [], default: "show" });
const validRules = (p?: ThemeVisibilityPolicy) =>
  !p || p.rules.every((r) => r.rules.length > 0 && r.rules.every(isRuleComplete));

export function validThemeVisibility(p?: ThemeVisibilityPolicy, mode?: ThemeContentMode) {
  if (!validRules(p)) return false;
  if (mode !== "seerrWatchlist") return !p?.watchlist;
  const account = p?.watchlist;
  return (
    !!account &&
    !p?.requester &&
    Number.isSafeInteger(account.id) &&
    account.id > 0 &&
    account.id <= 1_000_000_000 &&
    /^[a-f0-9]{64}$/.test(account.server)
  );
}

export function ThemeVisibility({
  policy,
  contentMode,
  alkoEnabled = false,
  onChange,
  collections,
  type,
}: {
  contentMode?: ThemeContentMode;
  alkoEnabled?: boolean;
  policy?: ThemeVisibilityPolicy;
  onChange: (p: ThemeVisibilityPolicy) => void;
  collections: string[];
  type: string;
}) {
  const p = policy ?? emptyThemeVisibility();
  const watchlist = contentMode === "seerrWatchlist";
  const [preview, setPreview] = useState<{
    signature: string;
    total: number;
    visible: number;
    hidden: number;
  } | null>(null);
  const [failedPreview, setFailedPreview] = useState<string>();
  const [busy, setBusy] = useState(false);
  const signature = JSON.stringify({
    collections,
    type,
    visibility: p,
    ...(contentMode ? { contentMode } : {}),
  });
  const change = (i: number, patch: Partial<VisibilityRule>) =>
    onChange({ ...p, rules: p.rules.map((r, j) => (i === j ? { ...r, ...patch } : r)) });
  const move = (i: number, delta: number) => {
    const rules = [...p.rules];
    const j = i + delta;
    [rules[i], rules[j]] = [rules[j]!, rules[i]!];
    onChange({ ...p, rules });
  };
  return (
    <details className="rounded border border-border p-3">
      <summary className="cursor-pointer text-sm font-medium">
        {L("Contenus visibles", "Visible content")}{" "}
        {p.rules.length > 0 ? `(${p.rules.length})` : ""}
      </summary>
      <div className="mt-3 space-y-3">
        <p className="text-xs text-fg-muted">
          {L(
            "Ces règles filtrent uniquement cette bibliothèque et ses rangées. La première règle correspondante s’applique. Les collections d’origine, les autres bibliothèques et le contrôle parental sont conservés.",
            "These rules filter only this library and its rows. The first matching rule applies. Source collections, other libraries and parental controls are preserved.",
          )}
        </p>
        {!watchlist && (
          <RequesterSelect
            value={p.requester}
            onChange={(requester) => onChange({ ...p, requester })}
          />
        )}
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={contentMode === "alko" || p.availability === "alko"}
            disabled={contentMode === "alko" || (!alkoEnabled && p.availability !== "alko")}
            onChange={(e) => onChange({ ...p, availability: e.target.checked ? "alko" : "" })}
          />
          {L(
            "Seulement les titres disponibles sur Alkodiques",
            "Only titles available through Alkodiques",
          )}
        </label>
        <p className="text-xs text-fg-muted">
          {!alkoEnabled
            ? L(
                "Activez la source Alkodiques pour utiliser ce filtre. Une bibliothèque déjà filtrée reste vide tant que la source est inactive.",
                "Enable the Alkodiques source to use this filter. An already filtered library stays empty while the source is disabled.",
              )
            : L(
                "D’après la dernière synchronisation et les références acceptées par Remix. SFR contrôle les liens. Une série apparaît dès qu’un épisode est disponible ; ses autres épisodes restent visibles.",
                "Based on the latest synchronization and references accepted by Remix. SFR checks links. A show appears as soon as one episode is available; its other episodes remain visible.",
              )}
        </p>
        <label className="flex items-center gap-2 text-sm">
          {L("Sans règle correspondante", "When no rule matches")}
          <Select
            aria-label={L("Visibilité par défaut", "Default visibility")}
            value={p.default}
            onChange={(e) => onChange({ ...p, default: e.target.value })}
          >
            <option value="show">{L("Afficher", "Show")}</option>
            <option value="hide">{L("Masquer", "Hide")}</option>
          </Select>
        </label>
        {p.rules.map((r, i) => (
          <div key={i} className="space-y-2 rounded border border-border p-2">
            <div className="flex flex-wrap gap-2">
              <Select
                aria-label={L("Action", "Action")}
                value={r.action || "hide"}
                onChange={(e) => change(i, { action: e.target.value })}
              >
                <option value="hide">{L("Masquer", "Hide")}</option>
                <option value="show">{L("Afficher", "Show")}</option>
              </Select>
              <Select
                aria-label={L("Type de contenu", "Media type")}
                value={r.mediaType}
                onChange={(e) => change(i, { mediaType: e.target.value })}
              >
                <option value="mixed">{L("Films et séries", "Movies and shows")}</option>
                <option value="movie">{L("Films", "Movies")}</option>
                <option value="show">{L("Séries", "Shows")}</option>
              </Select>
              <Select
                aria-label={L("Combinaison", "Match conditions")}
                value={r.match}
                onChange={(e) => change(i, { match: e.target.value })}
              >
                <option value="all">{L("Toutes les conditions", "All conditions")}</option>
                <option value="any">{L("Au moins une condition", "Any condition")}</option>
              </Select>
              <Button
                size="sm"
                variant="outline"
                disabled={i === 0}
                onClick={() => move(i, -1)}
                aria-label={L("Monter la règle", "Move rule up")}
              >
                ↑
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={i === p.rules.length - 1}
                onClick={() => move(i, 1)}
                aria-label={L("Descendre la règle", "Move rule down")}
              >
                ↓
              </Button>
              <Button
                size="sm"
                variant="outline"
                onClick={() => onChange({ ...p, rules: p.rules.filter((_, j) => i !== j) })}
              >
                {L("Supprimer la règle", "Remove rule")}
              </Button>
            </div>
            {r.rules.map((rule, j) => (
              <RuleRow
                key={j}
                rule={rule}
                index={j}
                kind="include"
                mediaType={r.mediaType}
                region="FR"
                allowedFields={fields}
                metaFor={visibilityMeta}
                inline
                onChange={(v: Rule) =>
                  change(i, { rules: r.rules.map((x, k) => (k === j ? v : x)) })
                }
                onRemove={() => change(i, { rules: r.rules.filter((_, k) => j !== k) })}
              />
            ))}
            <Button
              size="sm"
              variant="outline"
              disabled={r.rules.length >= 64}
              onClick={() =>
                change(i, { rules: [...r.rules, { field: "genre", op: "in", value: [] }] })
              }
            >
              {L("Ajouter une condition", "Add condition")}
            </Button>
          </div>
        ))}
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={p.rules.length >= 34}
            onClick={() =>
              onChange({
                ...p,
                rules: [
                  ...p.rules,
                  {
                    name: "",
                    action: "hide",
                    mediaType: type,
                    match: "all",
                    rules: [{ field: "genre", op: "in", value: [] }],
                  },
                ],
              })
            }
          >
            {L("Ajouter une règle", "Add rule")}
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={
              busy ||
              !validThemeVisibility(p, contentMode) ||
              (watchlist ? collections.length !== 0 : collections.length === 0)
            }
            onClick={async () => {
              setBusy(true);
              setPreview(null);
              setFailedPreview(undefined);
              try {
                const result = await apiFetch<{ total: number; visible: number; hidden: number }>(
                  "/pse/themes/visibility/preview",
                  { method: "POST", body: signature },
                );
                setPreview({ ...result, signature });
              } catch {
                setFailedPreview(signature);
              } finally {
                setBusy(false);
              }
            }}
          >
            {L("Prévisualiser", "Preview")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              onChange(
                watchlist
                  ? { ...emptyThemeVisibility(), watchlist: p.watchlist }
                  : emptyThemeVisibility(),
              )
            }
          >
            {watchlist
              ? L("Réinitialiser les filtres", "Reset filters")
              : L("Tout afficher", "Show all")}
          </Button>
        </div>
        {!validRules(p) && (
          <p className="text-xs text-fg-muted">
            {L(
              "Complétez les conditions avant d’enregistrer.",
              "Complete the conditions before saving.",
            )}
          </p>
        )}
        {failedPreview === signature && (
          <p role="alert">{L("Aperçu indisponible", "Preview unavailable")}</p>
        )}
        {preview?.signature === signature && (
          <p role="status" className="text-sm">
            {watchlist
              ? L(
                  `${preview.visible} visibles · ${preview.hidden} masqués · ${preview.total} titres de la liste de suivi reconnus par Remix`,
                  `${preview.visible} visible · ${preview.hidden} hidden · ${preview.total} watchlist titles recognized by Remix`,
                )
              : L(
                  `${preview.visible} visibles · ${preview.hidden} masqués · ${preview.total} titres dans les collections construites`,
                  `${preview.visible} visible · ${preview.hidden} hidden · ${preview.total} titles in built collections`,
                )}
          </p>
        )}
      </div>
    </details>
  );
}
