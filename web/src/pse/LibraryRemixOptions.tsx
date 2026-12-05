import { Select, Switch, confirmDialog, toast } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { SettingsSection } from "../components/CollapsibleSections";
import { SettingsRow } from "../components/SettingsRow";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import { useAsync } from "../lib/hooks";
import type { Library } from "../pages/libraries/api";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const N = (n: number) => n.toLocaleString(getLocale());

type Options = {
  sources: "" | "alko" | "all";
  allLanguages: boolean;
  count?: number;
  limit: number;
  indexer: { enabled: boolean; daily: number };
};

/**
 * Réglages Ether-Remix d'une bibliothèque Ether (internal/pse/libopts),
 * enregistrés à part du formulaire d'Ether, dès le choix.
 */
export function LibraryRemixOptions({ library }: { library: Library }) {
  if (library.source !== "catalogue" && library.source !== "collection") return null;
  return <RemixChoices id={library.id} />;
}

/** Ce qu'implique « toutes langues », selon l'état de l'indexeur. */
function Consequences({ options }: { options: Options & { count: number } }) {
  return (
    <div style={{ display: "grid", gap: "0.75rem" }}>
      <p>
        {L(
          `Cette bibliothèque contient ${N(options.count)} titres. Ceux sans version française (VO, VOSTFR) y apparaîtront aussi. Films, Séries et l’accueil ne changent pas.`,
          `This library holds ${N(options.count)} titles. Those without a French version will show here too. Movies, TV shows and Home do not change.`,
        )}
      </p>
      {options.indexer.enabled ? (
        <p>
          {L(
            `La recherche automatique de releases est active : ces titres seront cherchés, dans la limite de ${N(options.indexer.daily)} requêtes par jour et par source. Seuls les ${N(2000)} premiers titres prioritaires du serveur passent avant le reste du catalogue. Cela représente des appels externes et peut durer plusieurs jours pour une grande bibliothèque.`,
            `Automatic release search is on: these titles will be searched, within ${N(options.indexer.daily)} requests per day per source. Only the first ${N(2000)} priority titles of the server go ahead of the rest of the catalogue. This means external calls and can take several days for a large library.`,
          )}
        </p>
      ) : (
        <>
          <p>
            {L(
              "La recherche automatique de releases est désactivée : aucune recherche ne sera lancée. Avec « lisible uniquement », seuls les titres ayant déjà une source connue apparaîtront : la bibliothèque peut sembler incomplète.",
              "Automatic release search is off: nothing will be searched. With “playable only”, only titles with an already known source will show, so the library may look incomplete.",
            )}
          </p>
          <p>
            {L(
              "Si vous l’activez plus tard, ces titres seront cherchés en priorité, sans nouvelle confirmation.",
              "If you turn it on later, these titles will be searched first, without asking again.",
            )}
          </p>
        </>
      )}
      <p>
        {L(
          `Au-delà de ${N(options.limit)} titres, l’option est suspendue jusqu’à ce que la bibliothèque repasse sous cette limite.`,
          `Above ${N(options.limit)} titles, the option is suspended until the library falls back under that limit.`,
        )}
      </p>
    </div>
  );
}

function RemixChoices({ id }: { id: number }) {
  const path = `/pse/library-options/${id}`;
  const loaded = useAsync(() => apiFetch<Options>(path), [path]);
  const [saved, setSaved] = useState<Options>();
  const [saving, setSaving] = useState(false);
  const options = saved ?? loaded.data;
  if (!options) return null;
  const save = async (change: Partial<Pick<Options, "sources" | "allLanguages">>) => {
    setSaving(true);
    try {
      setSaved(await apiFetch<Options>(path, { method: "PUT", body: JSON.stringify(change) }));
      toast.success(L("Réglage enregistré", "Setting saved"));
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setSaving(false);
    }
  };
  const tooLarge = (options.count ?? 0) > options.limit;
  const toggleLanguages = async (allLanguages: boolean) => {
    if (!allLanguages) return save({ allLanguages });
    setSaving(true);
    let current: Options;
    try {
      // Compté à l'instant : la bibliothèque ou l'indexeur ont pu changer.
      current = await apiFetch<Options>(`${path}?count=1`);
      setSaved(current);
    } catch (e) {
      toast.error(errorMessage(e));
      return;
    } finally {
      setSaving(false);
    }
    const count = current.count ?? 0;
    if (count > current.limit) return;
    const ok = await confirmDialog({
      title: L("Activer « toutes langues » ?", "Turn on “all languages”?"),
      message: <Consequences options={{ ...current, count }} />,
      confirmLabel: L("Activer", "Turn on"),
      cancelLabel: L("Annuler", "Cancel"),
    });
    if (ok) await save({ allLanguages });
  };
  return (
    <SettingsSection title="Ether-Remix">
      <SettingsRow
        title={L("Sources des titres", "Title sources")}
        description={L(
          "Les titres montrés dans la grille et les rangées recommandées de cette bibliothèque. Les priorités de lecture ne changent pas. Enregistré dès le choix.",
          "Which titles this library's grid and recommended rows show. Playback priorities are unchanged. Saved as soon as you choose.",
        )}
        control={
          <Select
            aria-label={L("Sources des titres", "Title sources")}
            disabled={saving}
            value={options.sources}
            onChange={(e) => void save({ sources: e.target.value as Options["sources"] })}
          >
            <option value="">{L("Suivre le réglage global", "Follow the global setting")}</option>
            <option value="alko">{L("Alkodiques uniquement", "Alkodiques only")}</option>
            <option value="all">{L("Toutes les sources", "All sources")}</option>
          </Select>
        }
      />
      <SettingsRow
        title={L("Toutes langues", "All languages")}
        description={
          tooLarge
            ? options.allLanguages
              ? L(
                  `Suspendu : la bibliothèque dépasse la limite de ${N(options.limit)} titres.`,
                  `Suspended: the library is above the ${N(options.limit)}-title limit.`,
                )
              : L(
                  `Indisponible : la bibliothèque dépasse la limite de ${N(options.limit)} titres.`,
                  `Unavailable: the library is above the ${N(options.limit)}-title limit.`,
                )
            : L(
                "Montre aussi les titres sans version française dans cette bibliothèque. Une confirmation explique les effets.",
                "Also show titles without a French version in this library. A confirmation explains the effects.",
              )
        }
        control={
          <Switch
            aria-label={L("Toutes langues", "All languages")}
            disabled={saving || (tooLarge && !options.allLanguages)}
            checked={options.allLanguages}
            onChange={(e) => void toggleLanguages(e.currentTarget.checked)}
          />
        }
      />
    </SettingsSection>
  );
}
