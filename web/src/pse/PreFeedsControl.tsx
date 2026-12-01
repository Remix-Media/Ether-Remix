import { Button, Input, Select } from "@braedonsaunders/appkit-ui";
import { Plus, Trash2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

interface Row {
  name?: string;
  url: string;
  key?: string;
  proxyType?: string;
  proxyUrl?: string;
  proxyAuth?: string;
}

const blank = (r: Row) => !r.url.trim() && !(r.name ?? "").trim() && !(r.key ?? "").trim();

function parse(value: string): Row[] {
  if (!value.trim()) return [];
  try {
    const list = JSON.parse(value) as Row[];
    return Array.isArray(list)
      ? list.map((r) => ({
          name: r.name ?? "",
          url: r.url ?? "",
          key: r.key ?? "",
          proxyType: r.proxyType ?? "",
          proxyUrl: r.proxyUrl ?? "",
          proxyAuth: r.proxyAuth ?? "",
        }))
      : [];
  } catch {
    return [];
  }
}

/** Les lignes vides ne sont pas enregistrées ; une clé vide n’est pas écrite. */
function serialize(rows: Row[]): string {
  const kept = rows
    .filter((r) => !blank(r))
    .map((r) => ({
      ...(r.name?.trim() ? { name: r.name.trim() } : {}),
      url: r.url.trim(),
      ...(r.proxyType ? { proxyType: r.proxyType } : {}),
      ...(["proxy", "mediaflow"].includes(r.proxyType ?? "")
        ? { proxyUrl: (r.proxyUrl ?? "").trim(), proxyAuth: (r.proxyAuth ?? "").trim() }
        : {}),
      ...(r.key?.trim() ? { key: r.key.trim() } : {}),
    }));
  return kept.length ? JSON.stringify(kept) : "";
}

/**
 * Liste de sites (flux RSS ou API) : autant de lignes que l’on veut, chacune avec un
 * nom facultatif, l’adresse et une clé d’API facultative. Une clé déjà enregistrée
 * s’affiche masquée ; la laisser telle quelle la conserve.
 */
export function PreFeedsControl({
  value,
  onChange,
  label,
}: {
  value: string;
  onChange: (value: string) => void;
  label: string;
}) {
  const [rows, setRows] = useState<Row[]>(() => parse(value));
  const last = useRef(serialize(rows));
  useEffect(() => {
    // Valeur changée de l’extérieur (annuler, enregistrement) : on repart d’elle.
    if (value !== last.current) {
      last.current = value;
      setRows(parse(value));
    }
  }, [value]);
  const update = (next: Row[]) => {
    setRows(next);
    last.current = serialize(next);
    onChange(last.current);
  };
  const edit = (i: number, patch: Partial<Row>) =>
    update(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  return (
    <div className="w-full space-y-3" role="group" aria-label={label}>
      {rows.length === 0 ? (
        <p className="text-sm text-fg-muted">
          {L("Aucun site ajouté pour le moment.", "No site added yet.")}
        </p>
      ) : null}
      {rows.map((r, i) => (
        <div
          key={i}
          className="grid gap-2 rounded-xl border border-border p-3 md:grid-cols-[10rem_minmax(0,1fr)_11rem_auto]"
        >
          <Input
            aria-label={L(`Nom du site ${i + 1}`, `Site ${i + 1} name`)}
            placeholder={L("Nom (facultatif)", "Name (optional)")}
            value={r.name ?? ""}
            onChange={(e) => edit(i, { name: e.target.value })}
          />
          <Input
            aria-label={L(`Adresse du site ${i + 1}`, `Site ${i + 1} address`)}
            placeholder="https://…"
            value={r.url}
            spellCheck={false}
            onChange={(e) => edit(i, { url: e.target.value })}
          />
          <Input
            aria-label={L(`Clé d’API du site ${i + 1}`, `Site ${i + 1} API key`)}
            type="password"
            placeholder={L("Clé d’API (facultatif)", "API key (optional)")}
            autoComplete="new-password"
            value={r.key ?? ""}
            spellCheck={false}
            onChange={(e) => edit(i, { key: e.target.value })}
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            aria-label={L(`Retirer le site ${i + 1}`, `Remove site ${i + 1}`)}
            onClick={() => update(rows.filter((_, j) => j !== i))}
          >
            <Trash2 className="h-4 w-4" aria-hidden="true" />
          </Button>
          <div className="space-y-2 md:col-span-4">
            <label className="block text-sm">
              {L("Sortie réseau de cette source", "Network route for this source")}
              <Select
                aria-label={L(`Proxy du site ${i + 1}`, `Site ${i + 1} proxy`)}
                value={r.proxyType ?? ""}
                onChange={(e) =>
                  edit(i, { proxyType: e.target.value, proxyUrl: "", proxyAuth: "" })
                }
              >
                <option value="">{L("Réglage global PRE", "Global PRE setting")}</option>
                <option value="direct">
                  {L("Connexion directe depuis Remix", "Direct connection from Remix")}
                </option>
                <option value="proxy">
                  {L(
                    "Proxy HTTP / HTTPS / SOCKS5 propre à cette source",
                    "HTTP / HTTPS / SOCKS5 proxy for this source",
                  )}
                </option>
                <option value="mediaflow">
                  {L("Relais MediaFlow propre à cette source", "MediaFlow relay for this source")}
                </option>
              </Select>
            </label>
            {["proxy", "mediaflow"].includes(r.proxyType ?? "") && (
              <div className="grid gap-2 md:grid-cols-2">
                <Input
                  aria-label={L(`Adresse du proxy du site ${i + 1}`, `Site ${i + 1} proxy address`)}
                  placeholder="https://…"
                  value={r.proxyUrl ?? ""}
                  spellCheck={false}
                  onChange={(e) =>
                    edit(i, {
                      proxyUrl: e.target.value,
                      proxyAuth: r.proxyAuth?.includes("••") ? "" : r.proxyAuth,
                    })
                  }
                />
                <Input
                  aria-label={L(
                    `Identifiants du proxy du site ${i + 1}`,
                    `Site ${i + 1} proxy credentials`,
                  )}
                  type="password"
                  autoComplete="new-password"
                  placeholder={L(
                    "utilisateur:mot de passe ou mot de passe API MediaFlow",
                    "user:password or MediaFlow API password",
                  )}
                  value={r.proxyAuth ?? ""}
                  onChange={(e) => edit(i, { proxyAuth: e.target.value })}
                />
              </div>
            )}
            <p className="text-sm text-fg-muted">
              {!r.proxyType || r.proxyType === "global"
                ? L(
                    "Cette source utilise la sortie globale ci-dessous, y compris si vous la modifiez. Elle verra l’IP de cette sortie.",
                    "This source uses the global route below, including future changes. It will see that route’s IP.",
                  )
                : r.proxyType === "direct"
                  ? L(
                      "Cette source voit l’IP de sortie du serveur Remix. Le proxy global PRE ne s’applique pas.",
                      "This source sees the Remix server’s outbound IP. The global PRE proxy does not apply.",
                    )
                  : L(
                      "Cette source voit l’IP de sortie de ce proxy ou relais. Aucun repli direct en cas d’échec.",
                      "This source sees this proxy or relay’s outbound IP. No direct fallback on failure.",
                    )}
            </p>
          </div>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => setRows([...rows, { name: "", url: "", key: "", proxyType: "direct" }])}
      >
        <Plus className="mr-1.5 h-4 w-4" aria-hidden="true" />
        {L("Ajouter un site", "Add a site")}
      </Button>
    </div>
  );
}
