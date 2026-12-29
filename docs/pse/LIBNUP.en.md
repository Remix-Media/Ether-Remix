# Libnup

Libnup is an optional native provider under **Sources > Debrid**, disabled by default. Remote additions require a paid subscription and a Bearer key with `full` scope. Keys use the existing debrid encryption and redaction mechanisms.

The Libnup panel is restricted to the Remix owner: storage, quotas, downloads, DDL submissions and file protection. Other accounts cannot access this information or perform these actions.

## Indexer workflow

Prowlarr, Jackett and NZBHydra2 remain the sources of releases, `.torrent` and `.nzb` files. Remix selects a release, retrieves its file from the original instance/source and uploads that **payload** to Libnup using `POST /add`. Libnup downloads and stores the remote content; it does not replace an indexer. Indexer download URLs containing API keys are not forwarded. A private torrent may itself contain tracker credentials, so uploading it from a native indexer is an explicit choice when enabling the Libnup account. In stream-first mode, Remix rejects private torrent files supplied by plugins.

Other debrid providers retain their existing private-torrent cache restrictions. Torrent account priority is preserved. Usenet works through Libnup without a local NNTP provider. Public magnets and DDL links are also supported; DDL submission is available in the account panel.

## Account settings

Enable BitTorrent/Magnet, Usenet/NZB and DDL independently. **Test** checks API access; refresh reads plan, expiration, storage and quotas. An explicit account proxy covers API requests and media reads, with no direct fallback.

**Only use files already available on this account** disables additions. `/check` concerns this account's torrents and supported links, never a global cache. Tracked NZBs are reused by job ID without inventing NZB availability checks.

Torrent uploads are bounded to 2 MiB and NZBs to 32 MiB. Authentication, quotas, HTTP 507 `STORAGE_FULL`, full queues and `Retry-After` delays are classified. An interrupted mutation is never blindly repeated.

## Jobs and playback

On the same account, SeerrNG books and playback share a Libnup reservation by torrent hash or exact NZB content. Remix keeps the accepted ID even if the player disconnects, then tracks the final transfer ID. In stream-first mode, switching the account to `AvailableOnly` blocks new submissions. Remix can still play a previously accepted NZB tracked on the same account, even after a restart and without an NNTP server.

When a book falls back to Hydranos, its torrent reservation prevents a second submission to Libnup even if you disable stream-first mode or storage frees up. The reservation ends when the import completes, conversion starts or a confirmed refusal sends the request back for review. If a book reuses a video transfer managed by Remix, automatic cleanup protects that transfer during import. Before downgrading, finish pending imports and leave the displayed protections in place. Manual protection stays in effect after import.

In stream-first mode, Remix reserves the title or episode in the database before submitting it to Libnup. The reservation survives a restart and prevents a second submission when switching editions or moving between Usenet and BitTorrent. It remains in effect if you disable stream-first mode. Restore the original account and key to resume tracking after an account change. Remix releases it when the transfer fails or Libnup returns the completed file list. If Libnup returns no transfer ID and the submission remains uncertain, check the original account’s queue and history. Changing the API key or account does not resubmit the same torrent or NZB file. This also applies when you play another episode from the same pack. A confirmed refusal releases the reservation.

Older jobs retain their source reservations. Check active transfers before choosing another edition after upgrading. Retry playback of the same edition to associate an older pending job with its title. Remix compares the protocol and the stored indexer and release IDs. For torrents it also checks the info hash. For older NZBs with no stored digest, Remix also checks the original key when the ID and links are unchanged. If the indexer has renewed those references and no title is associated with the job, Remix cannot reliably identify the same file. Check your Libnup history before retrying playback.

For video fallback to Hydranos over VPN1, Remix also saves a reservation in the database before submission. If several clients are downloading the same torrent, Remix checks the category and the actual engine for each transfer. Only a client with a single copy of that hash on VPN1 qualifies. The Hydranos key must allow `GET /api/torrents/{hash}/limits` to list all copies. It does not start another download. A confirmed reservation lasts six hours. Cancellation before connecting releases the reservation. After an unconfirmed submission, the reservation survives restarts and prevents a second submission to Libnup or another torrent client even if you disable streaming priority. Retry playback with the same server, key and category to check the original transfer. An interruption just before submission and a lost reply can both leave the same unconfirmed reservation. It does not expire automatically. If the client cannot find the torrent, check the Hydranos queue and history before taking manual action.

With `PSE_STREAM_FIRST=on`, checking space for a new torrent never triggers FIFO cleanup. If the configured fallback cannot take over, free space manually. Deletion after playback is a separate policy.

The database stores account identity, release, target and job. The panel displays `queued`, `downloading`, `processing`, `completed`, `failed`, progress, speed, available ETA and error code. Restart resumes monitoring; initial job-ID changes are followed. Completion associates the remote file directly with the saved target. Unique reservations prevent concurrent duplicate submissions per account/content. An uncertain POST outcome requires reconciliation instead of automatic resubmission.

Playback modes:

1. **Native API** (default): `/dl` returns the original bytes with a signed URL and expiration. The existing Range/seek engine renews links.
2. **Stremio**: save the personal manifest as a Stremio indexer, then enter that source ID in the Libnup account. Existing source encryption protects the manifest.
3. **Hybrid**: native API first, with Stremio fallback when native link generation fails.

The actual manifest must expose `stream`, type `movie` and prefix `libnup:`. Account-item lookups use `libnup:<item ID>` without assuming a general movie/series catalogue. Only an original stream naming the **same file**, with the same size after probing, is accepted. Stremio links are resolved again during renewal. Missing resources or ambiguous files fail safely.

Playback uses the engine shared by Plex, Jellyfin, Emby and Stremio. Activity history and current playback retain the source and show Libnup, protocol and playback mode. Range/seek or FFmpeg decoding alone does not validate every client application.

## Retention

Usenet defaults to **keep**, with optional deletion after confirmed complete viewing. BitTorrent defaults to **keep and seed**, with optional deletion after complete viewing or deletion of the oldest items when a **new torrent** needs space. The latter applies only outside stream-first mode and uses FIFO, "first in, first out". The free-space margin uses decimal GB.

Confirmation requires measured duration, at least 98% actual viewing time and progress, without release failover. Opening, seeking, interruption, estimated duration and imported history are insufficient.

Deletion is restricted to **single-file** items identified as added by Remix. If Libnup replaces the original transfer ID, Remix keeps the file because it may have been on the account before submission. Preexisting content, protected/pinned items, active streams/downloads, packs and other accounts are preserved. Cluster deletion remains disabled until atomic distributed exclusion is available. Content added outside Remix is never deleted.

A book request can reuse a video transfer. Remix protects it from FIFO and watched-item cleanup until the import completes or conversion starts. Book submissions also respect account pauses after authentication or quota errors.

FIFO sorts tracked jobs by addition date, rereads real storage and stops once required space plus the margin is available. Unknown source size never justifies deletion. The account deletion log records date, reason, protocol, media and released size without secrets or signed URLs.

## Visuals and validation

The screenshots use the real components with **fictional data**, rather than claiming successful live downloads:

![Configuration, storage and jobs](visuals/libnup-configuration.png)

![Playback and retention](visuals/libnup-conservation.png)

[Mobile view](visuals/libnup-mobile.png). Run Vite in mock mode and open `/ether/libnup-preview.html` to reproduce them. The production app never imports this documentation entry.

Mocked Go tests cover API requests, uploads, account isolation, persistent deduplication, link renewal and retention protections. Optional acceptance tests use the `libnup_live` build tag and operator-supplied private paths. No credentials are included. The [Fish validation script](../../scripts/libnup-validation.fish) requires an explicit proxy and approved release list; search-only mode uploads nothing. Live-test retention stays on `keep`.

The harness also accepts `LIBNUP_TEST_PROTOCOL=torrent` or `nzb`, `LIBNUP_TEST_QUERY`, and the pair `LIBNUP_TEST_TORRENT_INDEXER` (Prowlarr ID) / `LIBNUP_TEST_TORRENT_SOURCE` (name). This lets the operator resume only missing tests with another explicitly authorized source, without resubmitting validated NZBs.

References: [official API](https://libnup.com/api), [OpenAPI](https://api.libnup.com/openapi.json), [streaming](https://libnup.com/features/streaming).
