import { Button } from "@braedonsaunders/appkit-ui";
import { useEffect, useState, type ReactNode } from "react";
import { MutationError } from "../components/feedback";
import { apiFetch } from "../lib/api";
import { plexPersonText as p } from "./plexPersonText";

type Login = { id: string; url: string };
type Choice = { machineId: string; name: string; url: string };
type State = { done: boolean; session?: string; servers?: Choice[] };

/** « Se connecter avec Plex » for adding a linked server, or renewing its access. */
export function PlexServerLogin({
  machineId,
  picked,
  onPick,
}: {
  /** Set when editing: only this server can be picked. */
  machineId?: string;
  picked?: string;
  onPick: (session: string, choice: Choice) => void;
}) {
  const [login, setLogin] = useState<Login | null>(null);
  const [result, setResult] = useState<{ session: string; servers: Choice[] } | null>(null);
  const [chosen, setChosen] = useState<Choice | null>(null);
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!login) return;
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const res = await apiFetch<State>("/plex-servers/plex-login/check", {
          method: "POST",
          body: JSON.stringify({ login: login.id }),
        });
        if (stopped) return;
        if (res.done && res.session) {
          setLogin(null);
          setResult({ session: res.session, servers: res.servers ?? [] });
          return;
        }
      } catch {
        if (stopped) return;
        setLogin(null);
        setFailed(true);
        return;
      }
      timer = setTimeout(() => void poll(), 2500);
    };
    timer = setTimeout(() => void poll(), 2500);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [login]);

  const start = async () => {
    // Opened during the click, or the browser blocks it.
    const popup = window.open("", "_blank");
    if (popup) popup.opener = null;
    setBusy(true);
    setFailed(false);
    setResult(null);
    setChosen(null);
    try {
      const next = await apiFetch<Login>("/plex-servers/plex-login", {
        method: "POST",
        body: "{}",
      });
      if (popup) popup.location.href = next.url;
      setLogin(next);
    } catch {
      popup?.close();
      setFailed(true);
    } finally {
      setBusy(false);
    }
  };

  const choices = (result?.servers ?? []).filter((s) => !machineId || s.machineId === machineId);
  return (
    <div className="space-y-2 text-sm">
      {failed ? <MutationError error={new Error(p("owner_failed"))} /> : null}
      {login ? (
        <>
          <p className="text-fg-muted">{p("owner_waiting")}</p>
          <div className="flex gap-2">
            <Button asChild size="sm" variant="outline">
              <a href={login.url} target="_blank" rel="noreferrer">
                {p("open_plex")}
              </a>
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setLogin(null)}>
              {p("cancel")}
            </Button>
          </div>
        </>
      ) : (
        <Button type="button" size="sm" disabled={busy} onClick={() => void start()}>
          {p("sign_in")}
        </Button>
      )}
      {result ? (
        choices.length ? (
          <>
            <p>{p("pick_server")}</p>
            <div className="flex flex-wrap gap-2">
              {choices.map((s) => (
                <Button
                  key={s.machineId}
                  type="button"
                  size="sm"
                  variant={picked === s.machineId ? "default" : "outline"}
                  onClick={() => {
                    setChosen(s);
                    onPick(result.session, s);
                  }}
                >
                  {s.name}
                </Button>
              ))}
            </div>
          </>
        ) : (
          <p className="text-fg-muted">{p("no_server")}</p>
        )
      ) : null}
      {chosen && picked === chosen.machineId ? (
        <p className="text-fg-muted">{p(chosen.url ? "picked" : "no_address")}</p>
      ) : null}
    </div>
  );
}

export function PlexServerAdvanced({ children }: { children: ReactNode }) {
  return (
    <details>
      <summary className="cursor-pointer text-sm text-fg-muted">{p("advanced")}</summary>
      <div className="pt-3">{children}</div>
    </details>
  );
}
