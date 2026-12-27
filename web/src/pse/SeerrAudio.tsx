import { useEffect, useState, useRef } from "react";
import { Button, Select } from "@braedonsaunders/appkit-ui";
import { apiFetch } from "../lib/api";
import { getLocale } from "../i18n";

const L = (fr: string, en: string) => (getLocale().startsWith("fr") ? fr : en);
const url = "/pse/requests/audio";
type Entry = {
  ID: number;
  Kind: "music" | "audiobook" | "ebook";
  Title: string;
  Creator: string;
  Source: string;
  State: string;
};
type Choices = {
  requester?: string;
  streamFirst?: boolean;
  incomplete?: boolean;
  choices: { Label: string; Token: string }[];
  viewers?: { ID: number; Name: string }[];
};
const post = <T,>(body: unknown) =>
  apiFetch<T>(url, { method: "POST", body: JSON.stringify(body) });

function AudioRow({ row, refresh }: { row: Entry; refresh: () => Promise<void> }) {
  const [options, set] = useState<Choices>();
  const [labelRequester, label] = useState(false);
  const [viewer, select] = useState("");
  const [busy, wait] = useState(false);
  const [error, fail] = useState("");
  const music = row.Kind === "music";
  const ebook = row.Kind === "ebook";
  const statuses: Record<string, string> = {
    stream: L(
      "Édition sélectionnée dans Livres audio. La disponibilité se vérifie à la lecture.",
      "Edition selected in Audiobooks. Availability is checked at playback.",
    ),
    importing: L(
      "Vérification du fichier dans la bibliothèque locale",
      "Checking the file in the local library",
    ),
    acquiring: L(
      "Acquisition en cours. Remix vérifie le fichier à chaque synchronisation.",
      "Acquisition in progress. Remix checks the file at each sync.",
    ),
    local: L("Fichier importé dans les livres audio locaux", "File imported into local audiobooks"),
    review: L("À confirmer", "Review required"),
    cancelled: L("Annulée", "Cancelled"),
    uncertain: L(
      "Vérifiez le service cible et, pour un import, la bibliothèque locale. Aucun renvoi automatique.",
      "Check the destination service and, for imports, the local library. No automatic resend.",
    ),
    waiting: L(
      "EPUB en attente. Conservez la connexion EbookRequest et la voix choisie.",
      "Waiting for EPUB. Keep the same EbookRequest connection and voice.",
    ),
    linked: L(
      "Cet EPUB est déjà pris en charge avec cette voix.",
      "This EPUB is already assigned to this voice.",
    ),
    playlist: L("Playlist personnelle créée", "Personal playlist created"),
    requested: L(
      "Demande transmise. Suivi dans Livres audio.",
      "Request sent. Track it in Audiobooks.",
    ),
    conversion: L(
      "Envoyé à Piper. Suivez la conversion et exportez le M4B dans Livres audio.",
      "Sent to Piper. Track conversion and export the M4B in Audiobooks.",
    ),
  };
  async function run(action: string, token?: string) {
    wait(true);
    fail("");
    try {
      if (["choices", "torrent", "download"].includes(action)) {
        select("");
        label(false);
        set(await post<Choices>({ action, id: row.ID }));
      } else {
        await post({
          action,
          id: row.ID,
          token,
          viewer: Number(viewer),
          ...(labelRequester ? { labelRequester: true } : {}),
        });
        set(undefined);
        await refresh();
      }
    } catch {
      set(undefined);
      // A provider can accept a transfer before its confirmation times out.
      // Refresh the persisted state without replaying the POST.
      if (action === "confirm") await refresh();
      fail(
        ["choices", "download", "torrent"].includes(action)
          ? L(
              "Vérifiez les sources et les droits de téléchargement. Pour un livre audio, vérifiez les liens physiques dans la bibliothèque locale. Pour un EPUB, vérifiez Piper.",
              "Check sources and download permissions. For audiobooks, check hard link support in the local library. For EPUBs, check Piper.",
            )
          : L(
              "Vérifiez la file et le service cible avant tout nouvel envoi. Un autre transfert de cette édition peut déjà être en cours.",
              "Check the queue and the destination before retrying. This edition may already be transferring.",
            ),
      );
    } finally {
      wait(false);
    }
  }
  return (
    <li className="space-y-2 border-t border-border py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0 break-words">
          <span className="text-xs text-muted">
            {music ? L("Album", "Album") : ebook ? "EPUB → Piper" : L("Livre audio", "Audiobook")}
          </span>
          <p className="font-medium">
            {row.Title} · {row.Creator}
          </p>
        </div>
        <span>{statuses[row.State] ?? row.State}</span>
      </div>
      {row.Source.replaceAll("/", "") && (
        <p className="break-all text-xs text-muted">
          {row.Source.split("/").filter(Boolean).join(" · ")}
        </p>
      )}
      {row.State === "waiting" && (
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => {
            if (
              window.confirm(
                L(
                  "Arrêter la conversion automatique sans annuler la demande chez EbookRequest ?",
                  "Stop automatic conversion and keep the request in EbookRequest?",
                ),
              )
            )
              void run("stop");
          }}
        >
          {L("Arrêter la conversion automatique", "Stop automatic conversion")}
        </Button>
      )}
      {row.State === "stream" && (
        <Button size="sm" variant="outline" disabled={busy} onClick={() => void run("reopen")}>
          {L("Flux indisponible ? Revoir les sources", "Stream unavailable? Review sources")}
        </Button>
      )}
      {row.State === "review" && (
        <div className="space-y-2">
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="outline" disabled={busy} onClick={() => void run("choices")}>
              {ebook
                ? L("Chercher un EPUB et vérifier la voix", "Find EPUB and check voice")
                : L("Rechercher les éditions", "Find editions")}
            </Button>
            {options?.streamFirst && !music && !ebook && (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => void run("download")}
                >
                  {L("Flux indisponible ? Chercher sur Usenet", "No stream? Search Usenet")}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => void run("torrent")}
                >
                  {L("Dernier recours · BitTorrent", "Last resort · BitTorrent")}
                </Button>
              </>
            )}
            <Button
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => {
                if (
                  window.confirm(
                    L("Annuler cette demande dans Remix ?", "Cancel this request in Remix?"),
                  )
                )
                  void run("dismiss");
              }}
            >
              {L("Annuler", "Cancel")}
            </Button>
          </div>
          {options &&
            (options.choices.length === 0 ? (
              <p>
                {options.incomplete
                  ? L(
                      "Recherche incomplète. Relancez la recherche des éditions dans quelques instants ou vérifiez les sources audio.",
                      "Search incomplete. Try finding editions again in a moment or check your audiobook sources.",
                    )
                  : L(
                      "Aucune correspondance exacte pour ce titre et ce nom. Vérifiez la source ou recherchez manuellement.",
                      "No exact title and creator match. Check the source or search manually.",
                    )}
              </p>
            ) : (
              <>
                <p>
                  {music
                    ? L(
                        "Choisissez le destinataire de la playlist. La lecture dépend des sources musicales configurées.",
                        "Choose a playlist recipient. Playback depends on your configured music sources.",
                      )
                    : ebook
                      ? L(
                          "Choisissez une édition ou EbookRequest selon les options disponibles. Vérifiez la voix avant de confirmer. Piper lit le texte localement.",
                          "Choose an edition or EbookRequest from the available options. Check the voice before confirming. Piper runs locally.",
                        )
                      : L(
                          "Vérifiez la langue et le narrateur. Une fiche ne garantit pas de flux. Confirmez une release uniquement si vous souhaitez la télécharger.",
                          "Check language and narrator. Catalog entries do not guarantee a stream. Only confirm a release if you want to download it.",
                        )}
                </p>
                {music && (
                  <Select
                    className="rounded-md border border-border bg-bg p-2 text-sm text-fg"
                    aria-label={L("Destinataire", "Recipient")}
                    value={viewer}
                    onChange={(e) => select(e.target.value)}
                  >
                    <option value="">
                      {L("Choisir un profil Remix", "Choose a Remix profile")}
                    </option>
                    {options.viewers?.map((v) => (
                      <option key={v.ID} value={v.ID}>
                        {v.Name}
                      </option>
                    ))}
                  </Select>
                )}
                {music && options.requester && (
                  <label className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={labelRequester}
                      onChange={(e) => label(e.target.checked)}
                    />
                    {L(
                      "Inclure le demandeur dans le nom de la playlist",
                      "Include the requester in the playlist name",
                    )}{" "}
                    · {options.requester}
                  </label>
                )}
                {options.choices.map((ch) => (
                  <div key={ch.Token} className="flex flex-wrap items-center gap-2">
                    <span className="break-all">{ch.Label}</span>
                    <Button
                      size="sm"
                      disabled={busy || (music && !viewer)}
                      onClick={() => void run("confirm", ch.Token)}
                    >
                      {music
                        ? L("Créer la playlist", "Create playlist")
                        : ebook
                          ? L("Demander et convertir", "Request and convert")
                          : ch.Label.startsWith("Streaming ·")
                            ? L("Choisir pour la lecture", "Select for playback")
                            : L("Demander cette édition", "Request this edition")}
                    </Button>
                  </div>
                ))}
              </>
            ))}
        </div>
      )}
      {error && <p role="alert">{error}</p>}
    </li>
  );
}

function Destination({ name, label }: { name: string; label: string }) {
  const ref = useRef<HTMLElement>(null);
  const [message, set] = useState("");
  const path = "/api/integrations/seerr/dispatch/" + name.toLowerCase();
  async function copy() {
    try {
      await navigator.clipboard.writeText(path);
      set(L("Copié", "Copied"));
    } catch {
      const text = ref.current;
      if (text) {
        const range = document.createRange();
        range.selectNodeContents(text);
        window.getSelection()?.removeAllRanges();
        window.getSelection()?.addRange(range);
        set(L("Copiez le texte sélectionné", "Copy the selected text"));
      }
    }
  }
  return (
    <div className="space-y-1 rounded-md border border-border p-2">
      <div className="flex flex-wrap items-center justify-between gap-1">
        <b>
          {name} · {label}
        </b>
        <Button
          size="sm"
          variant="outline"
          aria-label={L("Copier le chemin de ", "Copy path for ") + name}
          onClick={() => void copy()}
        >
          {L("Copier", "Copy")}
        </Button>
      </div>
      <code className="break-all text-xs" ref={ref}>
        {path}
      </code>
      {message && (
        <p role="status" className="text-xs">
          {message}
        </p>
      )}
    </div>
  );
}

export function SeerrAudio({ enabled }: { enabled: boolean }) {
  const [rows, set] = useState<Entry[]>([]);
  const [failed, fail] = useState(false);
  const [limit, more] = useState(20);
  const refresh = async () => {
    try {
      set(await apiFetch<Entry[]>(url));
      fail(false);
    } catch {
      fail(true);
      set([]);
    }
  };
  useEffect(() => {
    if (enabled) void refresh();
  }, [enabled]);
  return (
    <section className="space-y-3 rounded-lg border border-border p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h4 className="font-semibold">
          {L("Albums et livres · SeerrNG", "Albums and books · SeerrNG")}
        </h4>
        {enabled && (
          <Button size="sm" variant="outline" onClick={() => void refresh()}>
            {L("Actualiser la file", "Refresh queue")}
          </Button>
        )}
      </div>
      <details className="space-y-2">
        <summary className="cursor-pointer font-medium">
          {L("Guide des destinations audio", "Audio destinations guide")}
        </summary>
        <p>
          {L(
            "Remix émule ces deux services. Activez l’import des demandes, puis enregistrez une clé audio distincte au format bok_ suivi de 49 lettres ou chiffres aléatoires. Dans SeerrNG, utilisez l’hôte et le port principal de Remix, cette clé et le chemin de base correspondant.",
            "Remix emulates both services. Enable request imports and save a separate audio key using bok_ followed by 49 random letters or digits. In SeerrNG use the Remix host, main port, audio key and matching base path.",
          )}
        </p>
        <Destination name="DroppedNeedle" label="albums" />
        <Destination
          name="BookOrbit"
          label={L("ebooks et livres audio", "ebooks and audiobooks")}
        />
        <p>
          {L(
            "Laissez le nom de compte BookOrbit vide. Sélectionnez les formats voulus, testez chaque service et définissez-le par défaut. BookOrbit ne prend pas en charge les restrictions de langue de SeerrNG. Après approbation dans SeerrNG, confirmez ici chaque édition ou destinataire. Les demandes vidéo et SeerrCatalog restent indépendants.",
            "Leave the BookOrbit username empty. Choose the formats, test each service and set it as default. BookOrbit cannot enforce SeerrNG language restrictions. After approval in SeerrNG, confirm each edition or recipient here. Video requests and SeerrCatalog are independent.",
          )}
        </p>
      </details>
      {!enabled ? (
        <p>
          {L(
            "Désactivé. Enregistrez la clé audio et actualisez le suivi pour activer la file.",
            "Disabled. Save the audio key and refresh the monitor to enable the queue.",
          )}
        </p>
      ) : failed ? (
        <p role="alert">{L("File inaccessible.", "Cannot read queue.")}</p>
      ) : rows.length === 0 ? (
        <p>{L("Aucun envoi reçu de SeerrNG.", "No requests received from SeerrNG.")}</p>
      ) : (
        <>
          <ul>
            {rows.slice(0, limit).map((row) => (
              <AudioRow key={row.ID} row={row} refresh={refresh} />
            ))}
          </ul>
          {rows.length > limit && (
            <Button size="sm" onClick={() => more(limit + 20)}>
              {L("Voir la suite", "Show more")}
            </Button>
          )}
        </>
      )}
    </section>
  );
}
