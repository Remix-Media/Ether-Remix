import { useEffect, useRef, useState } from "react";
import { Button, Input } from "@braedonsaunders/appkit-ui";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
interface Credential {
  username: string;
  label: string;
}
interface Access {
  id: number;
  name: string;
  accesses: Credential[];
}
const endpoint = "/pse/music/access";

export function MusicAccess() {
  const [access, setAccess] = useState<Access[]>([]);
  const [secrets, setSecrets] = useState<Record<string, string>>({});
  const [labels, setLabels] = useState<Record<number, string>>({});
  const [revoke, setRevoke] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const panel = useRef<HTMLDetailsElement>(null);
  const refresh = () =>
    apiFetch<Access[]>(endpoint).then((data) => {
      if (!Array.isArray(data)) throw new Error("Invalid music access response");
      setAccess(data);
    });
  useEffect(() => {
    void refresh().catch(() =>
      setError(L("Accès musicaux indisponibles", "Music access unavailable")),
    );
  }, []);
  function hide(username: string) {
    setSecrets((previous) => {
      const next = { ...previous };
      delete next[username];
      return next;
    });
  }
  async function change(viewer: number, action: "create" | "reveal" | "revoke", username?: string) {
    setBusy(true);
    setError("");
    try {
      const result = await apiFetch<{ password?: string }>(endpoint, {
        method: action === "revoke" ? "DELETE" : "POST",
        body: JSON.stringify({
          viewer,
          ...(username ? { username } : {}),
          ...(action !== "revoke" ? { action } : {}),
          ...(action === "create" ? { label: (labels[viewer] ?? "").trim() } : {}),
        }),
      });
      if (action === "reveal" && username && result.password && panel.current?.open) {
        setSecrets((previous) => ({ ...previous, [username]: result.password! }));
      } else if (action === "revoke" && username) {
        hide(username);
        setRevoke(undefined);
      } else if (action === "create") {
        setLabels((previous) => ({ ...previous, [viewer]: "" }));
      }
      if (action !== "reveal") await refresh();
    } catch {
      setError(L("Impossible de gérer cet accès musical", "Could not manage music access"));
    } finally {
      setBusy(false);
    }
  }
  return (
    <details
      ref={panel}
      className="border-t border-border px-4 py-3"
      onToggle={(event) => {
        if (!event.currentTarget.open) {
          setSecrets({});
          setRevoke(undefined);
        }
      }}
    >
      <summary className="cursor-pointer text-sm font-medium">
        {L("Clients musicaux · Arpeggi / Subsonic", "Music clients · Arpeggi / Subsonic")}
      </summary>
      <div className="mt-3 space-y-3 text-sm">
        <p className="text-fg-muted">
          {L(
            "Activez la musique dans Sources → Streaming musical. Dans Arpeggi, Symfonium, Feishin ou un autre client, choisissez Subsonic / OpenSubsonic et recopiez l’adresse du serveur, l’identifiant musical et son mot de passe.",
            "Enable music in Sources → Music streaming. In Arpeggi, Symfonium, Feishin or another client, select Subsonic / OpenSubsonic and copy the server address, music username and its password.",
          )}
        </p>
        <label className="block">
          {L("Adresse du serveur", "Server address")}
          <Input readOnly value={window.location.origin} />
        </label>
        <p className="text-fg-muted">
          {L(
            "Créez plusieurs accès nommés par spectateur, par exemple un par appareil. Chaque accès conserve les droits du spectateur. L’administrateur peut revoir et copier son mot de passe ; révoquer un accès déconnecte seulement les clients qui l’utilisent. Les accès existants sont conservés.",
            "Create multiple named credentials per viewer, for example one per device. Each retains the viewer’s permissions. The administrator can reveal and copy its password; revoking one disconnects only clients using it. Existing credentials are preserved.",
          )}
        </p>
        {error && (
          <p role="alert" className="text-danger">
            {error}
          </p>
        )}
        {access.map((v) => (
          <section
            key={v.id}
            aria-label={v.name}
            className="space-y-3 rounded-lg border border-border p-3"
          >
            <div className="font-medium">{v.name}</div>
            {v.accesses.map((entry) => (
              <div key={entry.username} className="space-y-2 rounded-lg border border-border p-3">
                <div className="font-medium">
                  {entry.label || L("Accès existant", "Existing access")}
                </div>
                <label className="block">
                  {L("Identifiant musical", "Music username")}
                  <Input readOnly value={entry.username} />
                </label>
                {secrets[entry.username] && (
                  <label className="block">
                    {L("Mot de passe musical", "Music password")}
                    <Input
                      readOnly
                      type="text"
                      autoComplete="off"
                      value={secrets[entry.username]}
                      onFocus={(event) => event.currentTarget.select()}
                    />
                  </label>
                )}
                <div className="flex flex-wrap gap-2">
                  <Button
                    disabled={busy}
                    size="sm"
                    variant="outline"
                    onClick={() =>
                      secrets[entry.username]
                        ? hide(entry.username)
                        : void change(v.id, "reveal", entry.username)
                    }
                  >
                    {secrets[entry.username]
                      ? L("Masquer le mot de passe", "Hide password")
                      : L("Afficher le mot de passe", "Show password")}
                  </Button>
                  {secrets[entry.username] && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={async () => {
                        try {
                          await navigator.clipboard.writeText(secrets[entry.username]!);
                        } catch {
                          setError(
                            L(
                              "Copie impossible : sélectionnez et copiez le champ manuellement",
                              "Copy failed: select and copy the field manually",
                            ),
                          );
                        }
                      }}
                    >
                      {L("Copier le mot de passe", "Copy password")}
                    </Button>
                  )}
                  <Button
                    disabled={busy}
                    size="sm"
                    variant="outline"
                    onClick={() => setRevoke(entry.username)}
                  >
                    {L("Révoquer", "Revoke")}
                  </Button>
                </div>
                {revoke === entry.username && (
                  <div className="space-y-2">
                    <p>
                      {L(
                        "Les clients utilisant cet accès seront déconnectés. Confirmer la révocation ?",
                        "Clients using this access will be disconnected. Confirm revocation?",
                      )}
                    </p>
                    <div className="flex flex-wrap gap-2">
                      <Button
                        disabled={busy}
                        size="sm"
                        onClick={() => void change(v.id, "revoke", entry.username)}
                      >
                        {L("Confirmer la révocation", "Confirm revocation")}
                      </Button>
                      <Button
                        disabled={busy}
                        size="sm"
                        variant="outline"
                        onClick={() => setRevoke(undefined)}
                      >
                        {L("Annuler", "Cancel")}
                      </Button>
                    </div>
                  </div>
                )}
              </div>
            ))}
            <label className="block">
              {L("Nom du nouvel accès", "New access name")}
              <Input
                maxLength={80}
                placeholder={L("Ex. : téléphone, Feishin du PC", "E.g. phone, desktop Feishin")}
                value={labels[v.id] ?? ""}
                onChange={(event) => {
                  const value = event.currentTarget.value;
                  setLabels((previous) => ({ ...previous, [v.id]: value }));
                }}
              />
            </label>
            <Button
              disabled={busy || !(labels[v.id] ?? "").trim()}
              size="sm"
              onClick={() => void change(v.id, "create")}
            >
              {L("Créer un accès", "Create access")}
            </Button>
          </section>
        ))}
      </div>
    </details>
  );
}
