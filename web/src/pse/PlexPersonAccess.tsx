import { Button } from "@braedonsaunders/appkit-ui";
import { useEffect, useState } from "react";
import { MutationError } from "../components/feedback";
import { t } from "../i18n";
import { apiFetch } from "../lib/api";

type Login = { pin: number; code: string; url: string };

function loginErrorText(e: unknown): string {
  return (e as { code?: string })?.code === "wrong_account"
    ? t("That sign-in was made with another Plex account. Send the link to this person.")
    : t("Plex sign-in didn't work. Try again.");
}

/** How Ether reaches one person's watch state on a linked Plex server. */
export function PlexPersonAccess({
  serverId,
  accountId,
  mapped,
  source,
  onConnected,
}: {
  serverId: number;
  accountId: number;
  mapped: boolean;
  source: string;
  onConnected: () => void;
}) {
  const [login, setLogin] = useState<Login | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const path = `/plex-servers/${serverId}/accounts/${accountId}/plex-login`;

  useEffect(() => {
    if (!login) return;
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const res = await apiFetch<{ done: boolean }>(`${path}/check`, {
          method: "POST",
          body: JSON.stringify({ pin: login.pin, code: login.code }),
        });
        if (stopped) return;
        if (res.done) {
          setLogin(null);
          onConnected();
          return;
        }
      } catch (e) {
        if (stopped) return;
        setLogin(null);
        setError(e);
        return;
      }
      timer = setTimeout(() => void poll(), 3000);
    };
    timer = setTimeout(() => void poll(), 3000);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
    // onConnected changes on every parent render; the poll belongs to the PIN.
  }, [login, path]);

  const start = async () => {
    setBusy(true);
    setError(null);
    try {
      setLogin(await apiFetch<Login>(path, { method: "POST" }));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-2 text-sm">
      <p className="text-fg-muted">
        {source === "auto"
          ? t("Ether gets this person's access from plex.tv automatically. Nothing to enter.")
          : source === "saved"
            ? t("This person's access to this server is saved.")
            : t(
                "plex.tv lists no share of this server for this person. To import their watched library or send to Plex, they need to sign in with Plex once. Playback history is read without it.",
              )}
      </p>
      {error ? <MutationError error={new Error(loginErrorText(error))} /> : null}
      {source === "auto" ? null : !mapped ? (
        <p className="text-fg-muted">{t("Save this match first, then sign in with Plex here.")}</p>
      ) : login ? (
        <div className="space-y-2">
          <p>{t("Send this link to this person. Ether is waiting for them to approve it.")}</p>
          <a
            className="block break-all text-primary hover:underline"
            href={login.url}
            target="_blank"
            rel="noreferrer"
          >
            {login.url}
          </a>
          <Button size="sm" variant="ghost" onClick={() => setLogin(null)}>
            {t("Cancel")}
          </Button>
        </div>
      ) : (
        <Button size="sm" variant="outline" disabled={busy} onClick={() => void start()}>
          {t("Sign in with Plex")}
        </Button>
      )}
    </div>
  );
}
