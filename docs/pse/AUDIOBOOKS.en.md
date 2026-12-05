# Audiobooks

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
