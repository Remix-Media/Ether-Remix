# Audiobooks

Library searches of at least three characters can discover additional metadata through a live-search audiobook plugin (Audible France / LibriVox for Ether Books). Results arrive in the background and the list refreshes. Discovery does not resolve audio files or create download requests.

## Activity and listening

Audio sessions show "Audiobook" in `/ether/activity/now`, and new plays retain this type in `/ether/activity/history` even after the catalogue is removed. `/ether/activity/listening` combines reported music listens and audiobook sessions that delivered content, with separate book / chapter counts and rankings. Period, viewer and timezone filters remain available. A part can count separately; a listen does not mean a completed book. Older records without a media class are not automatically reclassified. Resume and actual listening time depend on client progress reports.

Selecting a path does not configure its network. If indexers must use a VPN, verify Prowlarr/Jackett routing or the outbound indexer proxy before searching. The HTTPS reverse proxy used to access Remix is independent of this outbound route.


## Choose a path

Under **Remix > Content > Audiobooks**, independently save **Streaming**, **Download requests** and **Local folder playback**. For streaming only, enable the first and disable the other two. Installed audiobook libraries link directly to browsing/search and client presentation settings.

The server enforces disabled paths for new remote/local audiobook opens and new ReadMeABook/Shelfmark requests. Files, catalog entries, resume positions and sharing permissions are preserved; previously submitted requests are not cancelled. Existing installations retain their paths until explicitly disabled.

[French Ether Books](https://github.com/Remix-Media/ether-plugin-books) uses Audible France for metadata and LibriVox for directly playable audio. Select French and sync. Release searches use the configured Newznab/Torznab indexers, including Prowlarr/Jackett, with audiobook category `3030`. BitTorrent needs a compatible playback source (such as debrid); Usenet needs a configured engine/provider. An indexer result alone is not a playable stream; availability and French language must still be verified.

On-demand streaming may use local buffering/cache and prepare a file at a debrid provider. This differs from persistent acquisition requests to ReadMeABook/Shelfmark: disabling those requests does not disable preparation required for playback.

**Stremio and Seedstrem:** Ether Books does not query video addons. Being installed in Sources does not establish audiobook compatibility; an addon supporting audio identifiers and an explicit bridge would be required. This path does not claim automatic support for those addons.


Install a catalogue plugin declaring the `audiobook` media class, such as [French Ether Books](https://github.com/Remix-Media/ether-plugin-books). Select French in its settings and sync. Catalogue entries and playable sources are separate: an entry does not guarantee availability.

The plugin library stays separate from movies and music. Enable Plex and/or Jellyfin/Emby in its presentation settings. Existing explicit opt-outs remain respected and must be changed manually.

Plex exposes books as albums and files as ordered tracks. A single-file book receives one playable track. Jellyfin retains the `audiobooks` collection and `AudioBook` book type; part presentation follows the plugin declaration.

Books and spoken tracks retain server-side resume support, subject to client progress reports. Embedded M4B chapters and application-specific features are not guaranteed. Automated tests cover library presentation, single-file tracks, multipart tracks and resume policy; actual client playback still requires verification after installation. No plugin is installed and no book downloaded automatically.

## Local folders

In Sources > Local files, add a container-mounted folder and select "Audiobooks". Use one subdirectory per book; audio files in that directory become its parts. Each file directly in the root becomes an individual book. M4B, MP3 and other scanner-supported audio formats are accepted. Disc/track tags set the order when available; otherwise filenames use natural ordering (2 before 10).

Remix creates a managed content library separate from music. It also appears in the plugin list; manage its contents through the local source. Titles use tags or filenames, without automatic Audible matching. Progress is per file and viewer. An M4B stays a single file; embedded chapters depend on the client and media probing.

Folder sharing is checked for visibility and every file open. Changed files require a rescan. Missing mounts retain catalogue entries; removing the source removes its catalogue, never the files on disk. Moving or renaming files changes their identity; tag-only changes preserve progress keys.

## ReadMeABook

This optional connection is administrator-only. Configure ReadMeABook separately, including its Plex or Audiobookshelf backend, indexers, download client and output directory. Remix does not impersonate an Audnexus-tagged Plex library.

Select Audible France and enable the French language filter in ReadMeABook. Create an API token for the account owning the requests. Under Remix > Sources > Audiobooks, select ReadMeABook, enter its base URL and token, save and test. Tokens are sealed at rest and never returned to the UI; changing the URL requires entering a token again.

Search by title/author, then explicitly request a book. Only metadata marked French is offered; this is not proof of downloaded audio language. The selection preserves the ASIN, author and narrator. Searching never submits requests. Duplicate requests to the same instance are suppressed. If receipt is uncertain, check ReadMeABook directly: ambiguous writes are never retried automatically. The 50 most recent local requests can be refreshed by remote ID.

Mount the final output directory in Remix and add it as a local Audiobooks source. Hourly/manual scans import the files. External `available` status means availability in ReadMeABook, not necessarily in Remix. The connection uses `/api/auth/me`, `/api/audiobooks/search` and `/api/requests`; connection tests never download or change remote settings. Remote actions use the token account, without creating users. Use HTTPS outside trusted networks.

## Shelfmark

Shelfmark is an alternative to ReadMeABook in the same panel; only one service is active. Enable its request workflow, create an administrator account and configure `SHELFMARK_API_KEY`. The read-only key is insufficient. Enter the base URL and key in Remix, save and test. The test checks the request workflow and its required admin identity.

Search uses Shelfmark's audiobook metadata provider (`content_type=audiobook`), sends a French preference where supported, and keeps only records explicitly marked French. Metadata can describe a print book rather than a specific audio edition; unknown languages are excluded.

The button sends a book-level audiobook request. It does not choose a torrent/NZB or call the direct download API. Select and approve the release in Shelfmark, under its request policies. Actions use the first admin associated with the API key. Configure French acquisition preferences there before downloading.

Status refresh follows requests sent from Remix. If the remote history exceeds the read limit (2,000 entries without finding the tracked IDs), Remix reports the limit instead of inventing a status. `fulfilled` does not prove a local import. Mount the output directory in Remix and scan it as a local Audiobooks source.

Switching services invalidates current selections and requires the new key; previous requests keep their originating service label. Deduplication is scoped to the instance and metadata provider identity. Requests are not automatically matched between ReadMeABook and Shelfmark.

<a id="local-metadata"></a>
## Local file metadata

In **Content → Audiobooks**, enable and save **Audnexus** (off by default, `PSE_AUDIOBOOK_METADATA=off`). This optional provider enriches already scanned local M4B/MP3 files. Ether Books keeps its French Audible catalogue; ReadMeABook and Shelfmark keep their acquisition workflows. No Plex installation or extra container is required.

1. Select a local book. "Automatically identify this book" uses an explicit ASIN or a title/author search. Without an ASIN, title, author, narrator and duration must agree with one unique result. Conflicting tags or known duration, and ambiguous editions prevent automatic assignment. Duration tolerance is the greater of one minute or 1%.
2. When uncertain, search an edition or check its ASIN. Review author, narrator, duration, publisher and date. Check the confirmation and apply it to the selected local book. Print/ebook editions and unknown/foreign languages are not accepted as French audio editions.
3. Expert mode can "Refresh this record" for the entered ASIN without bypassing provider backoff. "Remove match" restores descriptions derived from local files.

Enrichment adds title, summary, cover, authors, narrators, language, genres, publisher, release date and series/order when available. Playback duration remains local. Book, part and library IDs do not change; resume, sharing and Plex/Jellyfin permissions retain their existing mechanisms. Matches belong to a root folder and a book; copies in different libraries are never merged.

Additional scanner fields read `album_artist`/`artist`, `composer`/`narrator`, `asin`/`audible_asin` and `language`. Older scan results gain these tags on the next normal local scan. Enabling triggers no scan or global remote lookup. Identification and searches are targeted administrator actions; opening a page or running a normal scan never queries Audnexus. Files are never rewritten, renamed or downloaded. Disabling blocks new remote requests but preserves saved matches until explicitly removed.

If you correct the author with Audnexus, Plex displays the same credit on the book and each of its tracks. For an existing library, rescan the local folder to update the credits. You can also select a match that does not list a narrator.

### Cache, network and outages

Requests use region `fr` and retain only explicitly French audio records. `/books/search` provides searches and exact ASIN verification. During the audit, `/books/{ASIN}?region=fr` could return a cached `us` record; the regional search path was checked independently. Coverage depends on Audible and Audnexus and is not guaranteed complete.

The persistent SQLite/PostgreSQL provider cache lasts seven days and retains at most 1,000 queries after a successful response. Only one network request runs at a time, at least one second apart; identical requests reuse cached results. Requests time out after 20 seconds; responses are limited to 2 MiB. Failures back off for five minutes. HTTP 429 also establishes a shared, persistent provider backoff across searches. Numeric and HTTP-date `Retry-After` values are honored, with a minimum one-minute pause. Saved metadata remains usable. Stale fallback results can be displayed but cannot create new matches.

Queries transmit title/author or ASIN to the public provider, never local paths or audio. The client follows Ether `CapMetadata` routing, proxy and `safefetch` protections. No API key is required. Allowed covers come from `m.media-amazon.com` through normal library artwork mechanisms. Cache statistics do not prove audio availability.

### Chapters and limitations

External chapters are not imported or substituted for embedded chapters. The real audit of ASIN `B00YN5VOVM` returned 27 chapters labeled `us` despite a `fr` request. This does not verify the edition of a local file. Multipart audio remains ordered local parts with resume per file.

Missing or older tags can prevent automatic identification; use manual correction. ASIN never replaces a canonical key. Provider metadata cannot prove actual file language or content. This extension does not offer foreign-language metadata; existing catalogue entries and files remain usable.

### Alternatives studied

| Solution | Role and decision |
| --- | --- |
| [Audnexus](https://github.com/laxamentumtech/audnexus) / [API](https://audnex.us/) | Selected for regional searches, ASIN, narrators, duration and audio metadata. GPL-3.0 server; separately written Remix HTTP client with no copied code. Server defaults to 100 requests/minute, configurable by its operator; Remix stays at 60/minute maximum. |
| [Audnexus.bundle](https://github.com/laxamentumtech/Audnexus.bundle) and [Docker Mod](https://github.com/linuxserver/docker-mods/tree/plex-audnexus) | Legacy Plex agents studied, not installed. The old djdembeck URL redirects to laxamentumtech. |
| [Incipit](https://github.com/Healzangels/incipit-api) | Historical Audnexus fork visible in the web index, but inaccessible through Git and GitHub API on 12 December 2026. No dependency on an unverified service. |
| [French Ether Books](https://github.com/Remix-Media/ether-plugin-books) | Already supplies Audible France catalogue metadata including ASIN and narrators; no duplicated catalogue or automatic merging with local files. |
| [Audiobookshelf](https://github.com/advplyr/audiobookshelf) | Reference for tags and edition matching; its library/player functions are not duplicated. |
| [ReadMeABook](https://github.com/kikootwo/ReadMeABook), [Shelfmark](https://github.com/calibrain/shelfmark) | Existing acquisition integrations. Enrichment does not invoke their requests, renaming or tag-writing operations. |

Audnexus can be self-hosted with MongoDB; Redis and Audible device credentials serve some server features. Remix uses only the public API here and deploys none of those dependencies. Project source licenses do not provide a blanket license for publisher artwork and text; service terms still apply.

Console screenshots: [options](../assets/screenshots/audiobook-options.jpg) and [manual correction](../assets/screenshots/audiobook-correction.jpg). The latter uses a synthetic silent file to verify the mechanism; it does not demonstrate identification of actual book content.

## EbookRequest and local Piper

This optional integration uses the [EbookRequest](https://github.com/zlimteck/ebookrequest_app) 1.7.5 API. It is restricted to Remix administrators and independent of ReadMeABook and Shelfmark.

1. In Sources > Audiobooks, open "Configure EbookRequest". Enter the instance base URL without an API suffix and the personal token under Settings > Access token. Use a dedicated account. HTTPS is required outside loopback. Changing the instance requires a new token.
2. Enable book downloads in Content > Audiobooks and open "Request an ebook with EbookRequest". Search by title, author or ISBN and select a result, or enter the title and author manually. Review both fields, click "Request EPUB" and then "Confirm request". This may use your quota and trigger the connectors on your instance.
3. Click "Refresh my requests" to track EPUB requests for the connected account. History remains available when downloads are disabled. Remix does not poll in the background. Concurrent submissions are guarded within each Remix process. Before submitting, it checks for an existing request with the same title and author unless canceled. If submission is uncertain, check the history before trying again. Files stay in EbookRequest.
4. For optional conversion, install local Piper in Sources > Audiobooks. In Content > Audiobooks, open conversion, test the Piper connection and choose a voice. Click "List my EbookRequest EPUBs". The title and author filter searches completed requests for the connected account. External links, PDFs and requests without an attached EPUB are excluded.
5. Choose a book you have permission to convert and click "Import and convert with Piper". Book downloads must be allowed. EbookRequest records the download. Remix checks the selection again and transfers the file in memory to local Piper. Redirects are rejected. Limits are 25 MiB per EPUB and 4 MiB for the request list response.
6. Check chapters and export the M4B. The original EPUB stays in EbookRequest storage. No shared volume is required. Local Piper stores tasks, extracted text, segments and exports in `audiobook-tts/data` under the Remix data directory. Download the M4B before automatic cleanup of completed jobs. Disconnecting EbookRequest removes the connection and token while keeping existing jobs.

## EPUB to audio conversion

Under Sources > Audiobooks, enable local Piper from the console or configure the optional external Docker worker. Conversion is available in Content > Audiobooks, Playback > Audio and Activity > Listening. [Worker guide](../../workers/audiobook-tts/README.en.md): setup, FR/EN voices, resume, export, resources, remote consent and estimated budgets.
## Native web player

Open a book in an audiobook library, then choose "Open player". The player runs on demand in the console, with no background task while closed. Plugin libraries and local books grouped into parts share this path. Native browser controls remain available on smartphones.

Server-side resume is scoped by viewer and book, retaining part and position, speed (0.5–3×), and up to 200 bookmarks. Global position is shown only when preceding part durations are known. If another device changed your position, reload server progress before resuming. After a network failure, "Retry saving" remains available even if playback starts. It disappears when the save succeeds. After 10 seconds without confirmation of a save, the player lets you reload server progress. Check the position before resuming because the server may have saved it even if the response never reached you. If reloading takes more than 30 seconds, the player keeps your local position and lets you retry. The player saves every ten seconds during playback and on pause. Abruptly closing the browser can lose recent unsent seconds.

The local sleep timer offers 5–120 minutes. Smart rewind removes ten seconds after a pause exceeding thirty seconds, or thirty seconds after an hour; it can be disabled. M4B embedded chapters are read on part preparation using Ether's bounded native MP4 probe. Unsupported chapter layouts do not prevent playback and do not produce invented chapter markers. Part changes preserve book-level progress.

Suggestions use a bounded sample of the accessible library, combining authors, narrators, genres and twelve recent books from this player, without remote searches. Rights are rechecked for metadata, state and media. Audio uses existing short-lived tickets, never provider credentials. `/ether/api/audiobook-reader/` accepts console and viewer-portal sessions in headers; the current UI is integrated into the console. Specialized player resume is not claimed to synchronize with Vox, VyseTV or other clients; general Ether progress is also updated when durations are known.

Ether Books 1.1 offers LibriVox. The [proposed 1.2 release](https://github.com/Remix-Media/ether-plugin-books/pull/2) adds Littérature Audio, Archive/LibriVox, Audiocité/Radio France feeds, Audiobookshelf and direct audiobook addons. All remain optional; provider capabilities and terms are documented in the [plugin](https://github.com/Remix-Media/ether-plugin-books). AudioBookBay and Knaben exclusively use your Jackett/Prowlarr indexers and category 3030.

Thanks to [Ether](https://github.com/braedonsaunders/ether) for the reused resolver, access control and stream tickets, and [Vox](https://github.com/fspecii/vox-audiobooks) for the functional player reference. No client code is copied and no Vox/VyseTV fork is required.

In Plex, open the audiobook library as the owner or with a profile allowed to access the folder. In Remix, select "Open player", then "Listen / resume". The "File chapters" menu tracks playback and lets you jump to a chapter. The player skips large audio sample tables to read chapters without downloading the entire book.

Audio-only M4B files with Nero chapter tables (`udta/chpl`, including the worker's FFmpeg exports) use the bounded native parser. Files containing only a QuickTime chapter track without that table remain playable, but their chapters are not extracted. Opening a local part shares resume state with the whole book.

![Actual navigation within a synthetic two-chapter M4B](../assets/screenshots/audiobook-m4b-chapters.png)
