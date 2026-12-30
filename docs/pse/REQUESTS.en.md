# Connect Seerr or SeerrNG to Remix

[Français](REQUESTS.fr.md) · [Existing SeerrCatalog integration](SEERRCATALOG.en.md)

Remix checks the index for approved requests and searches its providers for missing items. Typing in Seerr's TMDB search box does not submit a request. The connector is optional and disabled by default.

## One library per requester

Use separate Seerr or SeerrNG accounts to request titles and one shared Remix profile for playback. Everyone using that profile sees the same libraries and shares playback history.

1. Enable import and wait for an available title. Under themed libraries, create a **Custom library** per person, for example "Sam’s requests". Select movies and shows and add the available "Demandes · Seerr et SeerrCatalog" collections. Enable all languages to include subtitled titles.
2. Open **Visible content**, click **Load requesters** and choose a Seerr account. Check the ID for duplicate names. Preview and save. Choose the same Remix viewer for both libraries.
3. You can also filter the existing "Demandes" library for one person and create only the second library. Without a filter, "Demandes" stays shared. Plex separates movies and shows, including anime. Browse the titles or rows in these filtered libraries. The Collections tab stays empty because its links would open the shared collection. A mixed library containing the first native requests collection picks up the second media type when it appears.

The filter keeps titles available to that requester in the selected collections. When both accounts have eligible requests for a title, both see it. SeerrCatalog entries without matching native requests stay in the shared view. Stopping import or changing the server URL leaves filtered libraries empty. After changing servers, reload the accounts and select the requester again.

Music uses playlists. When confirming an album, Remix compares its MusicBrainz ID and edition against approved or completed SeerrNG requests. If the requester is unambiguous, you can select **Include the requester in the playlist name**. Choose the Remix recipient separately. Existing playlists stay unchanged.

Sync leaves libraries with 60 collections untouched. Free a slot to add the second request collection. Before reverting to a version without requester filtering, remove the filtered libraries from affected profiles. Older versions display the shared collection. Restart any pending album confirmation after a version change.

## Display a SeerrNG watchlist

Create a library for each SeerrNG account. Remix reads its watchlist without changing it or creating requests. Only movies and shows in the local catalogue can appear. Visibility rules, availability filters and parental controls still apply.

1. Under **Sources > Request management**, [set up SeerrNG](#setup) and enable **Import requests**. The sync API key needs read access to accounts and their watchlists.
2. Under **Libraries > Remix libraries**, open **Custom library**. Set **Library content** to **SeerrNG watchlist**. Click **Load accounts** and choose the **SeerrNG account**. The watchlist replaces any rows and sources in this library.
3. Name the library and choose **Movies**, **Shows** or **Movies & shows**. Select **Any language** to include original audio and subtitled titles in this library. Under **Visible content**, click **Preview** to check how many titles Remix recognizes.
4. Under **Library access**, select the viewers and click **Create library**. Everyone sharing a Remix profile sees the same watchlists. To keep a list private, share it only with an individual profile.

In Plex, the **Recommended** tab shows watchlist titles in a dedicated row. Open **Library** to browse the full list. The **Collections** tab stays empty. Plex splits a mixed library into separate movie and show sections. Jellyfin groups them together and Stremio offers a catalogue for each visible media type.

Remix syncs the watchlist when you save the library and then at the configured import interval, every five minutes by default. To refresh it, click **Sync** under **Request management**. The library shows the date of the last successful sync. Disabling import hides the watchlists.

During a temporary outage, Remix keeps the last complete watchlist. If SeerrNG denies access or returns fewer items than reported, for example after applying an age filter, Remix hides the titles until the next complete sync. A confirmed empty list clears the linked libraries and leaves the titles in the catalogue.

SeerrNG can combine its watchlist with the linked Plex account’s list. During a Plex outage, SeerrNG may return a valid list without the Plex titles. They disappear from the library until they reappear in the list.

## Without a Plex account, using emulated Jellyfin

Start here when setting up Seerr or SeerrNG without Plex. No additional Jellyfin server is required. You can prepare the index before you have a Seerr API key.

1. In **Sources > Request management**, open the **Connection guide**. Under "Availability before requests", select "Emulated Jellyfin, no Plex account". Save a separate random password of at least 32 characters. Do not reuse any connector key.
2. Refresh the monitor and wait for "Ready for Jellyfin scan". If you already use a media server, back up your settings and test separately before changing the existing setup.
3. In the Seerr or SeerrNG setup wizard, select **Jellyfin** and use the values below. Use HTTPS to protect the password. The service account signs in during setup and can become the Seerr administrator. Keep its credentials private.
4. Sync libraries, enable the **Index Remix** sections, run a full scan and keep recently added scans enabled. Search for a known indexed movie without submitting a request.
5. To process requests as well, return to Remix and follow Setup with your Seerr API key. Import and status publishing are separate settings.

| Seerr or SeerrNG setting | Value |
| --- | --- |
| Host and port | Remix host accessible from Seerr and main port, without /ether |
| Base URL path | `/api/integrations/seerr/jellyfin` |
| Username | `remix-index` |
| Password | Dedicated secret saved in step 1 |

![Jellyfin connection guide in Remix](assets/seerr-guide-en.png)

**Automatic catch-up.** Once the initial index is ready, Remix queues changes by section in SQLite. Each recent scan offers up to 12 items. A burst of 26 changes in one section takes three passes of 12, 12 and 2. The monitor shows the number of items waiting for the Jellyfin scanner. After the first Jellyfin connection, the queue survives restarts and continues to record changes while Plex is selected only if import is enabled and the Plex digest is valid. A new revision of a title replaces its previous version.

Movies leave the queue after their details are served. A series stays queued until Remix serves the episodes of every indexed regular season. Specials (S00) remain accessible without blocking regular seasons. If only specials are indexed, enable special episode tracking in Seerr or SeerrNG so the scanner can retrieve them and clear the queue. This cannot guarantee that Seerr saved the badge. Run a full scan if remote processing failed. Recent additions do not include removals or expiry. Review stale badge reconciliation on the server. Each queue is designed for one consuming server. A full scan can request many items. Reserve it for setup and recovery.

**Scope.** The service account exposes the entire video index to Seerr even with request import off. It has no access to the Remix console. This scanner interface provides no streaming or general Jellyfin player support. Remix still manages viewer profiles and playback restrictions. A scan can change global badges even if SeerrCatalog import blocks native API status writes.

To stop emulation, disable the sections in Seerr, restore the previous media server if needed and choose "Disabled" in Remix. Turning off request import alone does not disable Jellyfin. Rotating the secret invalidates connector tokens and requires reconnecting the scanner. Seerr manages accounts already created there.

## Setup

1. Configure Remix sources and verify they respond. In Sources > Request management, enter the Seerr or SeerrNG base URL without /api/v1 and the server API key. Use HTTPS. HTTP is accepted only if all resolved addresses are private, for example for a Docker service on a trusted network. When using a hostname through an outbound proxy, use HTTPS so the connection targets an address verified by Remix. Redirects and loopback addresses are rejected.
2. Save and select Test. The key must allow reading users and requests. Enable Import requests, select Sync and refresh the monitor. Requests submitted in Seerr require no account mapping.
3. Request an indexed movie and a missing title. After approval, check the index label for the first and the search count for the second. The first available result creates a shared mixed library named "Demandes". Plex clients show separate movie and TV sections. Review library access, which defaults to all users.
4. To let Remix update global statuses, stop other writers, disable SeerrCatalog import and enable Report availability to Seerr or SeerrNG. Allow French subtitles separately if appropriate. Remix reads the request before and after each write. It never automatically downgrades a remote status.

Both scanners track new observations incrementally. Enabling or disabling a source makes Remix revisit index keys in batches of 80, even without new additions. Processing resumes after a restart. Unchanged items keep their timestamps and stay out of the Jellyfin queue. Wait for preparation to finish before starting a full scan.

## With a Plex account

This option is for Seerr and SeerrNG instances using Plex. The scanner reads a technical view of the Remix index. Available movies and series can then show badges in search. Missing titles remain requestable. Typing in search never calls Remix indexers.

1. Verify that the scanner owner has a valid Plex token. Calculate the digest of the exact token sent by this instance locally. This Bash example hides input and keeps the value out of the command.

```bash
read -rs -p "Scanner Plex token " plex_token
printf '\n'
printf '%s' "$plex_token" | sha256sum
unset plex_token
```

2. Under Sources > Request management, enable import, select "Plex" or "Plex if a digest is configured" (auto) under "Availability before requests", then enter the 64 hexadecimal characters without the trailing dash in "Plex scanner digest". Save and refresh until the monitor shows "Ready for Plex scan". It shows title and section counts. Clear the field to disable the view. Update the digest after token rotation.
3. In the Seerr media server settings, use the main Remix Plex host and port without an extra path. Use HTTPS on a trusted network because the scanner sends its Plex token in a header. Sync libraries, enable the "Index Remix" sections and run a full scan. Keep recently added scans enabled. Verify one known and one missing title in search. Separate 4K detection also depends on Seerr's 4K configuration.
4. If Seerr already uses Jellyfin, Emby or another Plex server, test separately before switching. The view provides neither playback nor Plex authentication. The connector does not switch your media server.

Remix verifies the token with Plex.tv and caches validation for up to one minute. If Plex.tv rejects the token or is unreachable after expiry, the scanner loses access to the index. Disable the scanner in Remix to cut off access immediately. Jellyfin remains independent of Plex.tv.

This option operates independently of PUBLISH. A library scan can change global availability even during SeerrCatalog import. Enable only if the entire index may be disclosed to that server. One digest is supported. Only Seerr and SeerrNG presenting the paired token see these sections. Scanning does not add titles to "Demandes". The equivalent variable is PSE_REQUESTS_PLEX_SHA256.

Remix initially processes up to 80 keys per batch, then follows the last observation index using a persistent cursor. Batches are separated by 500 ms, with a 15-second idle wait. Unchanged availability and metadata keep their original timestamp. Deferred checks revisit removals and expiry in batches of 20 starting after 24 hours. Recent scans do not clear stale remote badges. Review server reconciliation settings before cleanup.

Sections hold at most 50,000 titles. Sync libraries and enable new sections when the count increases. Both tested clients request at most 500 recent additions per section. Run a full catch-up scan if the monitor reports overflow. To roll back, disable the sections in Seerr, restore the previous server settings and clear the digest in Remix. Existing badges remain under Seerr's control.

## Modes and evidence

| Mode | Behavior |
| --- | --- |
| Remix alone or with SeerrCatalog | Leave the connector off. Existing collections remain independent. |
| Connector alone | Read requests, verify availability, populate the library and optionally publish. |
| Both | Merge by media type and TMDB ID in "Demandes". Existing collections remain accessible. SeerrCatalog import blocks native status writes. |

One recent positive record from an active source in pse_releases is enough. An empty scan, metadata or an imported status cannot confirm availability. UHD requires 4K evidence. Remix checks aired episodes of requested seasons separately. When SeerrNG specifies individual episodes, Remix checks only that selection and never marks the entire show as available on that basis. Declined seasons are ignored. Ongoing or incomplete shows may stay partial. Unknown or future air dates cannot confirm an episode.

Outside the index, Remix checks cached references. For further searches, enable "Automatically search for releases" and disable passive mode. Under "Sources used for indexing", automatic mode uses enabled Stremio addons. Custom mode searches only selected sources. The index and cache remain available with automatic searches off.

Defaults require two distinct releases of known quality with French audio or subtitles. One result triggers checks on days 1 and 3, then daily if still unique. Qualifying cached French-subtitled results remain available when search is blocked. Remix continues checking for French audio when searches are allowed again. Subtitle-only titles also appear in VOSTFR. An unknown indexed language does not count as French audio. Viewer playback policies still apply.

## Seerr and SeerrNG settings

Polling is sufficient. For faster updates, send POST /api/integrations/seerr/v1/events with Authorization: Bearer followed by the secret. Use polling if custom authorization is unavailable. The body is ignored and triggers are limited to one every 30 seconds.

SeerrNG can mark requests failed if dispatch has no receiver. Optionally set a dedicated DISPATCH key and configure the Remix host in Radarr and Sonarr settings with base paths /api/integrations/seerr/dispatch/radarr and /api/integrations/seerr/dispatch/sonarr respectively. Use the dedicated key, Remix profile and virtual root /requests. The client adds /api/v3. Seerr sends the key in the apikey parameter and SeerrNG uses the X-Api-Key header. Use HTTPS and redact query parameters in proxy logs. Monitoring stays linked to the server URL across API key and threshold changes. Test in isolation before changing any existing setup. The limited receiver records standard monitoring and seasons. It provides no files or Jellyfin scans. Sonarr needs a TVDB mapping. Review past failures before enabling ADOPT.

When replacing the server, rotate the configured API, AUDIO_KEY, DISPATCH and HOOK keys and clear account mappings when saving the new URL. Verify the accounts on the new server before restoring the mappings, even if the IDs are identical. For SeerrNG, obtain a new personal key on the destination server for each account and replace its Key field before restoring the mappings. Once used, a DISPATCH key is bound to one server URL, even across restarts. This also applies to environment settings.

## Albums and books in SeerrNG

SeerrNG can send approved requests directly to Remix. Classic Seerr keeps its movie and TV workflow. Remix emulates the request endpoints of DroppedNeedle and BookOrbit, so neither service needs to be installed. The private audio queue is independent of the Demandes video library, Plex, Jellyfin and SeerrCatalog.

1. In **Sources > Request management**, enable imports and enter the server address and API key. Save a separate key under **SeerrNG: dedicated album and book key**. Use `bok_` followed by 49 random letters or digits. You can generate a private key with `python3 -c 'import secrets, string; print("bok_" + "".join(secrets.choice(string.ascii_letters + string.digits) for _ in range(49)))'`.
2. Add the desired services in SeerrNG. Use the Remix host and main port without `/ether`, the audio key and the base paths below. Leave the BookOrbit username blank for key authentication. Test and save each destination, then set it as default for the desired formats. Keep your Radarr and Sonarr settings.

| SeerrNG request | Destination | Base path |
| --- | --- | --- |
| Album | DroppedNeedle | `/api/integrations/seerr/dispatch/droppedneedle` |
| Ebook, audiobook or both | BookOrbit | `/api/integrations/seerr/dispatch/bookorbit` |

3. After approval in SeerrNG, open **Albums and books · SeerrNG** in Remix and refresh the queue. Only new submissions to these destinations appear here. Receiving a request triggers no purchase or download. The owner confirms each action. Requesting both formats creates two independent entries.

- **Album**. Find editions, choose a Remix profile and create a personal playlist using the Deezer catalogue. Artist and title must match. Playback depends on your configured music sources. Individual tracks and album downloads are unsupported.
- **Audiobook**. For an external service, configure [ReadMeABook or Shelfmark](AUDIOBOOKS.en.md) and enable downloads. To offer Remix audio streams and Libnup and VPN1 options, [enable stream-first mode](#stream-first) with `PSE_STREAM_FIRST=on`. The `PSE_INDEXER_STAGED=on` setting controls video discovery. Choose a French edition and check the narrator. Track the request in Audiobooks.
- **Ebook conversion**. Configure [EbookRequest and local Piper](AUDIOBOOKS.en.md), enable downloads, check the voice and select **Request and convert**. EbookRequest uses title and author and cannot guarantee an ISBN. Remix reuses an existing matching EPUB request. While waiting, Remix checks completed books at the sync interval and starts at most one conversion per cycle. The original connection and voice are required after a restart. You can stop waiting in Remix while keeping the external request. Track conversion and export the M4B in Audiobooks. No text goes to a remote speech engine.

SeerrNG may refuse BookOrbit dispatch when a language restriction is active. A title needs an identifiable author or artist. Check the source if no edition matches. For an uncertain submission, inspect the destination before taking action. Remix will not resend automatically. Creating a playlist or starting a conversion does not establish file availability in SeerrNG. Clear the audio key in Remix to suspend these endpoints and EPUB polling. Work already sent to other services continues there.

## Staged discovery and playback

Enable automatic search and "PRE and Alkodiques, then RSS, then Prowlarr" in **Indexing → Settings**. Disable passive mode, which takes precedence. Select the permitted Prowlarr indexers and set their budgets. The corresponding environment setting is `PSE_INDEXER_STAGED=on`.

Two distinct release names for the same movie or episode at the requested quality end monitoring. For file requests, PRE announcements do not count toward this threshold. When Alkodiques and RSS references are insufficient, Remix may query permitted Prowlarr indexers even if there are already two PRE announcements. An empty selection or an unknown [Prowlarr quota](SETUP.en.md#prowlarr-quotas) blocks the corresponding background calls. Only UHD results count for 4K requests.

Local stages work without a Prowlarr indexer. Native requests and delegated SeerrCatalog searches share this budget. Remix checks RSS entries already collected by feed monitoring and active collections. It keeps the RSS playback link even if PRE already lists the release. PRE notices are not playback links.

Old observations remain stored. Automatic debrid checks stop. Playback and manual actions remain available.

<a id="stream-first"></a>

With `PSE_STREAM_FIRST=on`, select Alkodiques, addons, debrid, Usenet and the torrent client in quick settings, in that order. Allow queuing only if downloads are wanted. The addon stage accepts HTTP streams only. Set Libnup Usenet video retention to delete watched files. Remix sends torrents to Libnup first, including video releases offered by a plugin during playback. Only confirmed insufficient storage including the reserve allows Hydranos fallback. API failures and throttling do not qualify. If Hydranos does not acknowledge the submission, Remix [checks the original transfer](LIBNUP.en.md) before submitting again, even after a restart. Music skips download clients and peer transfers. If HiFi is the only active source after filtering, Remix uses it for both playback and diagnostics.

Check the author and edition in SeerrNG requests. Enabled local books remain available even if you disable remote streaming. "Select for playback" selects an existing book without requesting a download. "Request this edition" submits an acquisition request. Audiobook listings do not guarantee a playable stream. If the search is incomplete, try again shortly and check your audiobook sources. Music results are excluded. For a generic category, the release name must identify an audiobook or the M4B format. If playback fails, search Usenet and use BitTorrent as a last resort. Choose an EPUB release or EbookRequest. Both options appear when available. Slow transfers no longer delay EbookRequest checks. Keep local Piper and the same voice configured until conversion finishes. Check uncertain submissions manually before retrying.

For direct book downloads, enable downloads and the appropriate Libnup protocol. These choices are hidden in cached-only mode or when the account only allows files it already holds. Configure Hydranos 4.10.0 or later as the first client with an API key, the "Remix Ebooks" category and a separate video category, each targeting VPN1 only. Mount their directories read-only and map the client paths in Remix. Set `PSE_BOOK_MOUNT` to the mounted book directory and `PSE_BOOK_AUDIO_ROOT` to a writable local audiobook library root. The latter must support hard links. Remix checks this before starting an audiobook download. Archives and multi-file editions require manual handling. Remix checks the stable version reported by Hydranos, the category and the VPN1 engine, then explicitly selects that engine when submitting. A failed check prevents submission to that client.

While a direct transfer is in progress, another request for the same file stays in review. Keep the same Hydranos address and key until the transfer finishes. Changing either pauses tracking for the book. Restore the original settings to resume. For older transfers without a recorded destination, check the account and file manually.

A new request stays pending while Remix checks Libnup storage. If Remix stops during this check, you can confirm the request again. If one account is unreachable before submission or explicitly rejects the book for lack of space, Remix tries the other eligible accounts. For torrents, Hydranos takes over only when all eligible accounts lack space. If the submission outcome is unclear, Remix keeps the reservation and waits for confirmation before sending anything else. Account pauses also suspend remote book checks.

If a transfer acknowledgement is lost, Remix checks at the next sync whether the service accepted the book. For torrents it looks up the hash on the Libnup account or in the "Remix Ebooks" category on Hydranos. Remix also checks the actual engine holding the torrent, including before import. If multiple engines hold a copy or the only copy is outside VPN1, check the transfer in Hydranos. The category alone is insufficient. For an NZB it needs the Libnup job ID. If the service never returned this ID, the request stays flagged for review. Check the account history before retrying.

Remix verifies the local catalog entry before confirming an import. If the audio probe fails, Remix retries once on the same copy at the next sync. A second failure flags the file for manual review and preserves the previous metadata. Newly imported audiobooks without an embedded title use the title from the SeerrNG request. Before copying an audiobook, Remix records the temporary filename. After an interruption, Remix finishes publishing the complete file or cleans up its own partial copy before reading the existing transfer again. If Remix cannot verify ownership of the partial copy, it leaves the file in place for inspection. This includes an empty file created just before a crash without its `.owner` hard link. If file names conflict, Remix preserves the existing file. If the library later rejects hard links, Remix flags the request for manual review. Check the mount and staged file before requesting another download.

Piper accepts EPUBs up to 25 MiB. Remix reserves a job ID with the local worker before sending the EPUB. If Piper rejects the file, the request and all requests linked to the same EPUB and voice return to review. Check the file and voice before confirming it again. If Piper runs out of queue slots or storage, free up space. Remix keeps the request and resumes processing once Piper confirms the reserved ID was unused. If the ID conflicts with another job, check Audiobooks manually. If the reply is lost, Remix looks for the job by ID and voice. After an interrupted upload, the worker must confirm the ID was never used and retire it before a retry. An EbookRequest subscription then returns to waiting. You can stop it before the next sync. Remix never recreates an accepted job, even after deletion. If the worker does not recognize the ID, check the jobs in Audiobooks. If the database cannot save the acknowledgement, Remix tries to store an encrypted receipt in its data directory. Restore the selected Piper voice if it becomes unavailable. Other books continue to be processed. Check the destination before retrying an uncertain submission.

Wait for pending acquisitions and imports before disabling this mode or downgrading. Disabling it pauses tracking while external jobs may continue. Older versions can report approval before completion. Restore a compatible version and the same settings to resume tracking without resubmitting requests.

### Fallback subtitles with Whisper

This optional local extension requires Python 3.10 or later and FFmpeg. Mount `workers/whisper-fr/captions.py`, `whisper-cli` and the multilingual `ggml-small-q5_1.bin` read-only under `/opt/remix-whisper/voice`. Mount the OpenRouter key separately at `/opt/remix-whisper/router.key`, readable only by the Remix service account. Keep the key out of Git. Enable SubMaker and `PSE_WHISPER_FR=on` after reviewing the allowed titles.

Whisper waits for at least one minute of actual playback and for any pending SubMaker search for French subtitles to finish. A search in another language does not block transcription. The VOSTFR page always checks for French audio and subtitles, regardless of the SubMaker translation language. When you reopen the video, you can choose between the other language and French. If SubMaker already has French subtitles for this release, they take priority over Whisper. If there is no identified French track and no matching result, it transcribes the first audio track locally, preserving its initial offset. One worker reads the playback source at a time. This can increase server load and bandwidth. If playback stops, Whisper can resume on the next eligible playback. If SubMaker retries or finds subtitles, Whisper stops at its next check, which runs every 20 seconds. Videos lasting four hours or more are unsupported. The player must report one minute watched or, without a playback timeline, have received at least 1 MiB with recent activity after the first minute.

Only dialogue text requiring translation goes to OpenRouter. The worker uses free routes with a zero price ceiling. Remix limits translation to 48 requests across all files in any rolling 24-hour period. OpenRouter also applies its own quotas. Remix publishes only complete subtitles.

If playback continues and the video remains eligible, Whisper waits six hours between attempts on the same file. The delay starts when the last attempt begins and survives a Remix restart. It also applies to decoding and OpenRouter errors and to the four-hour processing timeout. Check the error before trying again. If the quota ran out, wait for it to reset as well. Then play the same file again to resume translation. If you stop playback or FFmpeg reports a truncated HTTP response or a connection reset, starting playback again allows an immediate retry. Remix does not publish partial subtitles or repeatedly retry the interrupted stream.

Remix keeps translated lines and timestamps in private files under `/config/whisper-fr`. It reads the audio again to verify the source before resuming translation. Progress files are removed on completion or at the next run after seven days of inactivity. Reopen the video to load the finished subtitles. Automatic transcription and translation may contain errors.

## Optional portal

Map each Remix ID to a unique remote ID using JSON such as {"7":{"Remote":12}} for Seerr. For SeerrNG, enable NG and use {"7":{"Remote":12,"Key":"sngc_EXAMPLE"}} with a private personal key scoped for request and discover. Enable CREATE for submissions from /ether/me even when ON is disabled. With import off, the portal hides previous history. Check Seerr for current status. Show submissions remain unconfirmed if the server returns a different season selection. Refresh the portal after changing servers or accounts. If submission or cancellation is unconfirmed, check your Seerr requests before trying again to avoid duplicates. Check permissions, quotas and 4K rights on the remote server. Personal tracking is owner-filtered. Restricted profiles cannot access this workflow.

## Docker Compose

Merge into the existing service. Console overrides take precedence. Keep secrets outside version control.

```yaml
environment:
  PSE_REQUESTS_ON: "on"
  PSE_REQUESTS_URL: "http://seerr:5055"
  PSE_REQUESTS_KEY: "${SEERR_API_KEY}"
  PSE_REQUESTS_PUBLISH: "off"
  PSE_REQUESTS_SCANNER: "jellyfin"
  PSE_REQUESTS_JELLYFIN_SECRET: "${REMIX_JELLYFIN_SECRET}"
```

Prefix all names with PSE_REQUESTS_. Toggles default to off.

| Suffixes | Effect |
| --- | --- |
| SCANNER | auto preserves Plex if a digest exists. off disables both scanners. plex and jellyfin select the protocol. |
| JELLYFIN_SECRET | Dedicated service password, minimum 32 characters |
| PLEX_SHA256 | Plex owner token digest |
| ON, URL, KEY | Import, base address and server key |
| MINUTES, BATCH | Poll every 5 minutes, up to 5 searches per cycle |
| MIN, PROVIDERS, HOURS | Outside the index, 2 releases, 1 provider and a 24-hour retry interval |
| APPROVED, ADOPT, KEEP | Active only, include failed, keep missing requests. After sync, removed pending requests remain visible without a cancel button only when KEEP is on and APPROVED is off. The portal hides them by default |
| PUBLISH, VOST, NOTIFY | Write statuses, accept French subtitles, notify through title.available |
| NG, LINKS, CREATE | Require personal key, map accounts, allow submissions |
| AUDIO_KEY | Dedicated key for DroppedNeedle and BookOrbit. Empty by default |
| HOOK, DISPATCH | Separate secrets of at least 32 characters, distinct from the server key |

## Migration and rollback

Back up settings and use a SQLite-aware backup tool. Leave publishing off, enable both imports and compare results. Run Preview migration, review exceptions and select Import compatible confirmations. If the SeerrCatalog source, affected requests or classifications change between steps, Remix rejects the entire import. Run the preview again and check the results. Only unambiguous standard movies without native confirmation qualify. Review series and 4K separately. Streams are not transferred. Verify playback independently of imported sources before switching.

To roll back, turn off publishing and select Undo migration before changing keys or thresholds. Disable the connector, remove optional dispatch settings and re-enable historical import. Existing data remains. Managed collections are disabled and the library may remain empty. Review already published statuses in Seerr.

## FAQ

- Still seeing Request? Check the scanner mode, base path, selected sections and completion of the initial scan. Seerr 4K settings determine whether UHD availability appears separately.
- Empty list? Check connectivity, permissions, approval and last sync. Inconsistent pagination stops a sync. HTTP 429 delays the next attempt.
- Waiting for a search? Budgets, active playback and release dates can defer it. Manual retries still consult the index.
- Does availability guarantee playback? No. Check source, language, playback client and rights. A standalone NZB is not a video stream.
- Why did my list change after key rotation? URL, key and confidence settings scope the history. Resync the requests. Each collection holds up to 5,000 titles.
