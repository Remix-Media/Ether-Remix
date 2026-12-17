import { Badge, Button, Spinner } from "@braedonsaunders/appkit-ui";
import { useState } from "react";
import { Drawer } from "../components/Drawer";
import { getLocale } from "../i18n";
import nuvioLogo from "./assets/nuvio.png?no-inline";
import { apiFetch } from "../lib/api";
import { useAsync } from "../lib/hooks";
import { ViewerNuvio, nuvioApi, type NuvioStatus } from "./ViewerNuvio";

/**
 * Ligne Nuvio de « Connecter des applications » (profil d'un spectateur,
 * Connexion et appareils › Accès et appareils), sous la forme des autres
 * applications : logo, statut, profil lié, Connecter ou Configurer. Le bouton
 * ouvre un panneau latéral qui porte toute la liaison (ViewerNuvio).
 * Voir docs/pse/FORK.fr.md.
 */

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);

export function NuvioAppRow({ viewerId }: { viewerId: number }) {
  const loaded = useAsync(
    (signal) => apiFetch<NuvioStatus>(nuvioApi(viewerId), { signal }),
    [viewerId],
  );
  const [open, setOpen] = useState(false);
  const st = loaded.data;
  const close = () => setOpen(false);
  const chosen = Boolean(st?.link?.chosen);

  return (
    <li className="flex min-w-0 flex-wrap items-center justify-between gap-3 px-4 py-3">
      <div className="flex min-w-0 items-center gap-3">
        <img
          src={nuvioLogo}
          alt=""
          aria-hidden="true"
          width={28}
          height={28}
          className="block size-7 shrink-0 rounded-md object-contain"
        />
        <div className="min-w-0">
          <div className="truncate font-semibold">Nuvio</div>
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-fg-muted">
            {loaded.error && !st ? (
              <span>{L("Indisponible", "Unavailable")}</span>
            ) : !st ? (
              <Spinner size={12} label={L("Chargement de Nuvio", "Loading Nuvio")} />
            ) : !st.linked ? (
              <Badge variant="secondary">{L("Non connecté", "Not connected")}</Badge>
            ) : !chosen ? (
              <Badge variant="warning">{L("Profil à choisir", "Pick a profile")}</Badge>
            ) : (
              <>
                <Badge variant="success">{L("Connecté", "Connected")}</Badge>
                <span className="truncate">{st.link?.profileName}</span>
              </>
            )}
          </div>
        </div>
      </div>
      <Button
        className="max-w-full whitespace-normal"
        size="sm"
        variant={st?.linked ? "outline" : "default"}
        disabled={!st && Boolean(loaded.error)}
        onClick={() => {
          setOpen(true);
          void loaded.reload(); // état du serveur à chaque ouverture
        }}
      >
        {st?.linked ? L("Configurer", "Configure") : L("Connecter", "Connect")}
      </Button>
      <Drawer
        open={open}
        onClose={close}
        title="Nuvio"
        size="lg"
        footer={<Button onClick={close}>{L("Terminé", "Done")}</Button>}
      >
        <ViewerNuvio viewerId={viewerId} status={loaded} />
      </Drawer>
    </li>
  );
}
