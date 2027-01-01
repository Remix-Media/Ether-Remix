import { Button, Spinner, Switch, toast } from "@braedonsaunders/appkit-ui";
import { useState, type ReactNode } from "react";
import { getLocale } from "../i18n";
import { apiFetch, errorMessage } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { NuvioCollections } from "./NuvioCollections";
import {
  StremioFormatChoice,
  stremioOptionsFromSegment,
  stremioOptionsSegment,
  type StremioLinks,
  type StremioOptions,
} from "./StremioLinkChoice";

/**
 * Ce qu'Ether apporte à Nuvio, en parties indépendantes : Lecture (addon des
 * fichiers), Catalogues (addon des rangées et des fiches) et Rangement. Chacune
 * s'active seule, à côté des autres addons du profil (internal/pse/nuvio/addons.go).
 */

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

type Addons = {
  files: boolean;
  catalogs: boolean;
  options: string;
  installed: boolean;
  shared: boolean;
};
type Part = "fichiers" | "catalogues";

function Section({
  id,
  title,
  hint,
  control,
  children,
}: {
  id: string;
  title: string;
  hint: string;
  control?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="space-y-3">
      <div className="flex items-center justify-between gap-4">
        <div className="min-w-0">
          <h3 id={id} className="text-sm font-semibold text-fg">
            {title}
          </h3>
          <p className="text-sm text-fg-muted">{hint}</p>
        </div>
        {control}
      </div>
      {children}
    </section>
  );
}

export function NuvioAddons({
  viewerId,
  path,
  profile,
}: {
  viewerId: number;
  path: string;
  profile: number;
}) {
  const addons = useAsync((signal) => apiFetch<Addons>(`${path}/addons`, { signal }), [path]);
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  // Affichage choisi ici, pas encore appliqué.
  const [draft, setDraft] = useState<StremioOptions | null>(null);

  const state = addons.data;
  if (!state) {
    return (
      <div className="py-4">
        {addons.error ? (
          <div role="alert" className="space-y-2 text-sm text-fg-muted">
            <p>{errorMessage(addons.error)}</p>
            <Button onClick={() => void addons.reload()}>{L("Réessayer", "Try again")}</Button>
          </div>
        ) : (
          <Spinner size={18} label={L("Lecture des addons Nuvio", "Reading Nuvio add-ons")} />
        )}
      </div>
    );
  }
  if (state.shared) {
    return (
      <p role="alert" className="py-4 text-sm text-fg-muted">
        {L(
          "Ce profil reprend les addons du profil principal de Nuvio. Désactivez ce réglage dans Nuvio, ou reliez le profil principal, pour gérer ici la lecture et les catalogues.",
          "This profile uses the add-ons of Nuvio's main profile. Turn that setting off in Nuvio, or link the main profile, to manage playback and catalogues here.",
        )}
      </p>
    );
  }

  const options = draft ?? stremioOptionsFromSegment(state.options);

  const change = async (part: Part, enabled: boolean, display?: StremioOptions) => {
    setBusy(true);
    try {
      // Un lien déjà installé sert aux deux addons ; sinon Ether en crée un.
      const url =
        !state.installed && (enabled || state.files || state.catalogs)
          ? (await apiFetch<StremioLinks>(`/viewers/${viewerId}/apps/stremio`, { method: "POST" }))
              .url
          : undefined;
      const next = await apiFetch<Addons>(`${path}/addons/${part}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          enabled,
          profile,
          url,
          options: display ? (stremioOptionsSegment(display) ?? "") : undefined,
        }),
      });
      addons.setData(next);
      setConfirming(false);
      // Un affichage choisi pendant l'envoi reste à appliquer.
      if (part === "fichiers") setDraft((d) => (d === draft ? null : d));
      toast.success(L("Nuvio mis à jour.", "Nuvio updated."));
    } catch (e) {
      toast.error(L("Nuvio n'a pas été mis à jour", "Nuvio was not updated"), {
        description: errorMessage(e),
      });
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Section
        id="nuvio-files"
        title={L("Lecture", "Playback")}
        hint={L(
          "Nuvio peut lire les fichiers d'Ether, quels que soient les catalogues utilisés.",
          "Nuvio can play Ether's files, whichever catalogues are used.",
        )}
        control={
          <Switch
            aria-label={L("Lecture", "Playback")}
            checked={state.files}
            disabled={busy}
            onChange={(e) => void change("fichiers", e.target.checked)}
          />
        }
      >
        {state.files ? (
          <>
            <StremioFormatChoice options={options} onOptionsChange={setDraft} />
            {draft ? (
              <Button disabled={busy} onClick={() => void change("fichiers", true, draft)}>
                {L("Appliquer l'affichage", "Apply the display")}
              </Button>
            ) : null}
          </>
        ) : null}
      </Section>
      <Section
        id="nuvio-catalogs"
        title={L("Catalogues", "Catalogues")}
        hint={L(
          "Les rangées et les fiches d'Ether s'ajoutent à celles de vos autres addons.",
          "Ether's rows and title pages are added to those of your other add-ons.",
        )}
        control={
          <Switch
            aria-label={L("Catalogues", "Catalogues")}
            checked={state.catalogs}
            disabled={busy}
            onChange={(e) =>
              e.target.checked ? void change("catalogues", true) : setConfirming(true)
            }
          />
        }
      >
        {confirming ? (
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-danger/5 px-3 py-2"
          >
            <p className="min-w-0 flex-1 basis-56 text-sm text-fg">
              {L(
                "Couper les catalogues ? Les collections créées par Ether sont retirées de Nuvio. Votre rangement reste enregistré ici : renvoyez-le après réactivation.",
                "Turn catalogues off? The collections Ether created are removed from Nuvio. Your layout stays saved here: send it again after turning them back on.",
              )}
            </p>
            <div className="flex gap-2">
              <Button autoFocus size="sm" variant="outline" onClick={() => setConfirming(false)}>
                {L("Annuler", "Cancel")}
              </Button>
              <Button
                size="sm"
                variant="destructive"
                disabled={busy}
                onClick={() => void change("catalogues", false)}
              >
                {L("Couper", "Turn off")}
              </Button>
            </div>
          </div>
        ) : null}
      </Section>
      <Section
        id="nuvio-collections"
        title={L("Rangement", "Layout")}
        hint={
          state.catalogs
            ? L(
                "Laissez chaque catalogue d'Ether en rangée ou placez-le dans une collection. Vos collections personnelles et vos autres addons ne sont pas modifiés.",
                "Keep each Ether catalogue as a row or put it in a collection. Your own collections and other add-ons are left unchanged.",
              )
            : L(
                "Activez les catalogues pour ranger les rangées, genres et collections d'Ether.",
                "Turn catalogues on to arrange Ether's rows, genres and collections.",
              )
        }
      >
        {state.catalogs ? (
          <NuvioCollections path={`${path}/collections`} profile={profile} />
        ) : null}
      </Section>
    </>
  );
}
