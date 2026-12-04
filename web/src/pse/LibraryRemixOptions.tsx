import { Select, toast } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { SettingsSection } from "../components/CollapsibleSections";
import { SettingsRow } from "../components/SettingsRow";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import { useAsync } from "../lib/hooks";
import type { Library } from "../pages/libraries/api";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

type Options = { sources: "" | "alko" | "all" };

/**
 * Réglages Ether-Remix d'une bibliothèque Ether (internal/pse/libopts),
 * enregistrés à part du formulaire d'Ether, dès le choix.
 */
export function LibraryRemixOptions({ library }: { library: Library }) {
  if (library.source !== "catalogue" && library.source !== "collection") return null;
  return <SourcesChoice id={library.id} />;
}

function SourcesChoice({ id }: { id: number }) {
  const path = `/pse/library-options/${id}`;
  const options = useAsync(() => apiFetch<Options>(path), [path]);
  const [saved, setSaved] = useState<Options["sources"]>();
  const [saving, setSaving] = useState(false);
  if (!options.data) return null;
  const save = async (sources: Options["sources"]) => {
    setSaving(true);
    try {
      const next = await apiFetch<Options>(path, {
        method: "PUT",
        body: JSON.stringify({ sources }),
      });
      setSaved(next.sources);
      toast.success(L("Réglage enregistré", "Setting saved"));
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setSaving(false);
    }
  };
  return (
    <SettingsSection title="Ether-Remix">
      <SettingsRow
        title={L("Sources des titres", "Title sources")}
        description={L(
          "Les titres montrés dans la grille de cette bibliothèque. Les priorités de lecture ne changent pas. Enregistré dès le choix.",
          "Which titles this library's grid shows. Playback priorities are unchanged. Saved as soon as you choose.",
        )}
        control={
          <Select
            aria-label={L("Sources des titres", "Title sources")}
            disabled={saving}
            value={saved ?? options.data.sources}
            onChange={(e) => void save(e.target.value as Options["sources"])}
          >
            <option value="">{L("Suivre le réglage global", "Follow the global setting")}</option>
            <option value="alko">{L("Alkodiques uniquement", "Alkodiques only")}</option>
            <option value="all">{L("Toutes les sources", "All sources")}</option>
          </Select>
        }
      />
    </SettingsSection>
  );
}
