import { useState } from "react";
import { Button } from "@braedonsaunders/appkit-ui";
import { Link } from "react-router-dom";
import { AddAddonDrawer } from "../components/addons/AddAddonDrawer";
import { addonsApi } from "../components/addons/addons";
import { getLocale } from "../i18n";
import { useAsync } from "../lib/hooks";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export function Subsense() {
  const [open, setOpen] = useState(false);
  const addons = useAsync(() => addonsApi.list(), []);
  const installed = (addons.data ?? []).filter((a) => a.name.toLowerCase() === "subsense");
  return (
    <div className="space-y-4 p-4">
      <p className="text-sm text-fg-muted">
        {L(
          "SubSense recherche des sous-titres existants pour les films et séries auprès de plusieurs sources. Il ne crée ni ne traduit de sous-titres.",
          "SubSense searches multiple sources for existing movie and series subtitles. It does not create or translate subtitles.",
        )}
      </p>
      <p className="text-sm text-fg-muted">
        {L(
          "Ouvrez la configuration de l'instance publique ou de votre serveur SubSense, choisissez vos langues et sources, puis copiez le lien du manifeste personnel avec Copy Manifest URL. Ajoutez ce lien ci-dessous en activant le rôle Sous-titres.",
          "Open the public instance or your own SubSense server, choose languages and sources, then use Copy Manifest URL to copy your personal manifest. Add that link below with the Subtitles role enabled.",
        )}
      </p>
      <div className="flex flex-wrap gap-4 text-sm underline">
        <a href="https://subsense.nepiraw.com/" target="_blank" rel="noreferrer">
          {L("Configurer l'instance publique", "Configure the public instance")}
        </a>
        <a href="https://github.com/NepiRaw/Stremio-SubSense" target="_blank" rel="noreferrer">
          {L("GitHub / auto-hébergement", "GitHub / self-hosting")}
        </a>
      </div>
      <p className="text-sm text-fg-muted">
        {L(
          "Les résultats sont disponibles dans la recherche de sous-titres à la lecture et dans la recherche automatique si elle est activée. Les langues doivent aussi être sélectionnées dans SubSense. Le téléchargement passe par le cache de sous-titres de Remix.",
          "Results are available in playback subtitle search and in automatic search when enabled. Languages must also be selected in SubSense. Downloads use the Remix subtitle cache.",
        )}
      </p>
      {addons.error ? (
        <p role="alert">
          {L("Impossible de charger les addons installés.", "Could not load installed addons.")}{" "}
          <Button onClick={() => void addons.reload()}>{L("Réessayer", "Retry")}</Button>
        </p>
      ) : null}
      {installed.map((a) => (
        <p key={a.id} className="text-sm">
          <strong>SubSense</strong> {a.host ? `· ${a.host} ` : ""}·{" "}
          {a.enabled && a.roles?.some((r) => r.role === "subtitles" && r.on)
            ? L("Actif", "Active")
            : L("Désactivé", "Disabled")}
          {" · "}
          <Link
            className="underline"
            to={
              a.enabled && a.roles?.some((r) => r.role === "subtitles" && r.on)
                ? `/services/subtitle-${encodeURIComponent(a.id)}`
                : "/services"
            }
          >
            {L("Gérer", "Manage")}
          </Link>
        </p>
      ))}
      <Button onClick={() => setOpen(true)}>
        {L("Ajouter ou modifier SubSense", "Add or update SubSense")}
      </Button>
      <AddAddonDrawer
        open={open}
        role="subtitles"
        title={L("Ajouter SubSense", "Add SubSense")}
        onClose={() => setOpen(false)}
        onAdded={() => void addons.reload()}
      />
    </div>
  );
}
