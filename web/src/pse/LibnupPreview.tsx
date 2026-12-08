// Documentation fixture. This entry is never imported by the production app.
import { createRoot } from "react-dom/client";
import { useState } from "react";
import { LibnupFields, emptyLibnup, type LibnupStatus } from "./LibnupFields";
import { SourceProxyFields } from "./SourceProxyFields";
import { loadLocale } from "../i18n";
import type { LibnupOptions } from "../lib/types";
import "../styles.css";
const example: LibnupStatus = {
  account: {
    plan: { id: "s500", expires_at: "2027-01-08" },
    storage: { used: 128e9, total: 500e9 },
    key: { scope: "full" },
    quotas: {
      link: { used: 2, remaining: 3, unlimited: false },
      torrent: { used: 4, remaining: null, unlimited: true },
      nzb: { used: 2, remaining: null, unlimited: true },
    },
  },
  jobs: [
    {
      key: "example-nzb",
      release: "Film de démonstration · 1080p",
      source: "Prowlarr · Indexeur NZB",
      protocol: "nzb",
      protected: false,
      job: { id: "fixture-1", status: "downloading", progress: 68, speed: 32e6, eta: 18 },
    },
    {
      key: "example-torrent",
      release: "Animation libre · 2160p",
      source: "Prowlarr · Source torrent",
      protocol: "torrent",
      protected: true,
      job: { id: "fixture-2", status: "completed", progress: 100, speed: null, eta: null },
    },
  ],
  deletions: [],
};
function Preview() {
  const [options, setOptions] = useState<LibnupOptions>({
    ...emptyLibnup,
    torrent: true,
    usenet: true,
    ddl: true,
    freeSpaceGB: 10,
  });
  return (
    <main className="mx-auto max-w-5xl space-y-5 p-8 text-fg">
      <header className="space-y-2">
        <p className="text-sm text-fg-muted">Ether-Remix / Sources / Debrid</p>
        <h1 className="text-2xl font-semibold">Mon compte Libnup</h1>
        <p className="rounded border border-border p-3 text-sm">
          Aperçu de documentation · données fictives · aucune action sur un compte réel
        </p>
      </header>
      <div className="grid grid-cols-2 gap-4 text-sm">
        <p>Fournisseur : Libnup · Bêta</p>
        <p>Priorité : 1 · Désactivé</p>
        <p>Clé API Bearer : ••••••••</p>
        <button className="rounded border border-border px-3 py-1" disabled>
          Tester le compte
        </button>
      </div>
      <LibnupFields
        provider={{
          id: "documentation",
          name: "Mon compte Libnup",
          kind: "libnup",
          apiKey: "",
          enabled: false,
          priority: 0,
          libnup: options,
        }}
        onChange={setOptions}
        saved
        preview={example}
      />
      <SourceProxyFields
        title="Proxy du compte · API et lecture"
        value={{ enabled: false, url: "", username: "", password: "" }}
        onChange={() => {}}
      />
      <footer className="flex gap-4 text-sm text-fg-muted">
        <a href="https://github.com/braedonsaunders/ether">Ether</a>
        <a href="https://github.com/Remix-Media/Ether-Remix">Ether-Remix</a>
        <span>Version injectée par la construction officielle</span>
      </footer>
    </main>
  );
}
void loadLocale("fr").then(() => createRoot(document.getElementById("root")!).render(<Preview />));
