<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/ether-remix-signature-dark.svg">
    <img src=".github/assets/ether-remix-signature-light.svg" width="560" alt="Ether Remix">
  </picture>
</p>

# Ether-Remix

**Movies, shows, anime, music and audiobooks in the applications you already use.**

Ether-Remix brings remote sources and local files together in an on-demand media server based on [Ether](https://github.com/braedonsaunders/ether). It adds a French-oriented catalogue, custom libraries and per-viewer tracking. It can coexist with an existing Plex, Jellyfin or Emby server.

[Ether 0.4.1](release-notes/v0.4.1.md) adds per-profile viewing limits and more detailed playback history. Automatic checks reuse cached results. Configured Remix scans keep their search budget.

**[Français](README.md) · English** · Docker **amd64 / arm64** · **GPL-3.0**

[Installation](#get-started) · [Updating](#updating) · [Features](#features) · [Sources](#sources) · [Apps](#apps) · [Screenshots](#screenshots) · [Documentation](#documentation)

> **Remix Média includes no content sources by default.** Add your own services, accounts or folders. Debrid and Usenet support on-demand playback; other connectors download files to disk. A catalogue entry does not guarantee playback.

<a id="nav-get-started"></a>
<a id="get-started"></a>

## Quick installation

1. Install `ghcr.io/remix-media/ether-remix:latest` using the [guide's Compose file](docs/pse/GUIDE.en.md#installation). Persist `/config` and `/cache`.
2. Open `http://<host>:32400/ether/` and follow the wizard. Change the port with `ETHER_PORT` if needed.
3. Add accounts and providers under **Remix → Sources**; set language, quality and priorities under **Playback**.
4. Optionally enable **Automatically search for releases** under **Indexing**, then browse **Releases**. Turning it off retains the index and its use at playback.
5. Enable apps and connect viewers. For token-based Subsonic clients: **Apps → Subsonic / OpenSubsonic** or **Content → Music → Music clients**. **Expert** mode exposes additional settings; **Diagnostics** helps explain playback failures.

<a id="updating"></a>

<a id="migrate-from-ether"></a>

### Update Remix or migrate from Ether

1. Stop the server and back up the entire `/config` volume, including the SQLite database, configuration and credential key.
2. Start Remix with the same volumes. The upgrade to Ether 0.4.0 migrates the database and imports existing local folders. Settings and manually added IPTV channels are preserved.
3. To roll back, restore the backup with the matching image.

[Read the changelog](CHANGELOG.md)

Themed libraries only open titles of their own type and keep their Collections tab limited to their rows.

With a large local music library, opening movies and shows could exceed the 15-second timeout on SQLite. Remix now uses a dedicated video index. The update is automatic. Keep your folders and files in place.

On SQLite, the French catalogue filter checks release languages faster. The first startup after the update may take longer while the database index is rebuilt. You don’t need to reindex your sources.

Large Plex libraries open faster when local episodes are linked to shows. Remix respects viewer permissions for cached pages and totals from startup. No configuration changes are needed.

Collection cards respect private local folders, and library access is read fresh after a revocation.

Remix filters for playable titles available in French before applying collection rotation and limits. A row capped at four titles shows two if only two qualify.

Collection migrations now accept a database coming from official Ether or an older Remix, and create the rebuild queue a new installation was missing. Hidden collections stay hidden.

Recommendation rows imported from Ether 0.3.32 are adapted automatically to unblock Jukebox creation. Trend lists have a per-source timeout and a failed source is not retried during the same rebuild.

The old `ghcr.io/aerya/ether-remix:latest` image remains maintained through a mirror. Use HTTPS for remote access. [Migration guide and automatic repairs](docs/pse/DOCKER-MIGRATION.en.md).

<a id="nav-remix-features"></a>
<a id="features"></a>
<a id="nav-movies-shows-and-anime-your-way"></a>
<a id="nav-your-local-movies-and-personal-videos"></a>
<a id="nav-external-subtitles-and-translation-with-submaker"></a>
<a id="nav-personal-libraries-and-collections"></a>
<a id="nav-music-in-your-applications"></a>
<a id="nav-your-playlists-and-new-discoveries"></a>
<a id="nav-statistics-and-tracking"></a>
<a id="nav-an-interface-that-fits-your-habits"></a>
<a id="nav-ether-extended-by-remix"></a>
<a id="ether-at-a-glance"></a>
<a id="remix-at-a-glance"></a>
<a id="what-remix-does"></a>

<a id="what-you-can-do"></a>

## Features

### <img src="docs/assets/icons/movie.svg" width="24" height="24" alt=""> Watch your way

- **Movies, shows, anime, concerts and stage performances**: one catalogue in the applications you already use.
- **Anime**: optional detailed Anime-Lists mappings and per-episode diagnostics. [Guide](docs/pse/ANIME.en.md).
- **Languages and quality**: VF, VFF, VFQ, MULTi and VOSTFR exceptions; profiles per library or collection, resolution, codecs, HDR and size.
- **Filtered catalogues**: "playable only" mode, Alkodiques libraries and visibility rules for each library.
- **Subtitles**: search existing files with [SubSense (FR)](docs/pse/SUBSENSE.fr.md) or [Addic7ed](docs/pse/ADDIC7ED.en.md), external providers and optional French translation with [SubMaker](docs/pse/SUBMAKER.en.md).

### <img src="docs/assets/icons/books.svg" width="24" height="24" alt=""> Build your libraries and home screen

- Under **Libraries**, add local movie, TV or personal video folders. Titles stay in the catalogue when a drive is offline.
- Each console account can mark its own **favourite collections**.
- **Themed collections**: genres, studios, services, anime, documentaries or personal selections; genre categories in Plex.
- **Quick setup**: JukeBox lists, Xperience imports and Stremio catalogues; adjustable collection refresh intervals.
- **RSS catalogues**: multiple deduplicated feeds, tests before saving, Movies/Shows libraries and recommendation rows.
- **Your presentation**: ordered rows, shareable per-profile layout templates, navigation cards, artwork packs and custom posters.

### <img src="docs/assets/icons/vinyl.svg" width="24" height="24" alt=""> Listen, explore and create playlists

- **Your music together**: the Deezer catalogue, local files and iBroadcast accounts, depending on configured sources.
- **Plexamp** reports remote tracks as MP3 by default when the only active sources are OpenDeezer, Audius or both. With an OpenDeezer ARL and a Deezer Premium subscription, enable `PSE_MUSIC_OPENDEEZER_FLAC` to request FLAC. The reported format then follows `PSE_MUSIC_QUALITY`, even when OpenDeezer falls back to MP3 because FLAC is unavailable. The waveform stays flat. [Compatibility and limits](docs/pse/MUSIC-FLOWS.en.md#plexamp).
- An artist page shows similar artists, popular tracks and, for Deezer artists, an enriched profile based on available data (biography, genres, country, background image, in the catalogue language).
- Series that only exist as a season 1 pack in the StreamFusion Reborn database are indexed and play episode by episode: each episode plays the numbered file of the pack; a crash when loading a plugin list is fixed.
- **Discovery**: genres, country charts, new releases and similar artists; optional AudioMuse and Digarr recommendations.
- **Personal playlists**: Deezer, Spotify, ListenBrainz and CSV/XSPF imports; scheduled syncs and mixes per viewer.
- **Subsonic access**: named credentials per viewer, individual revocation and Naviamp-compatible portraits. [Settings and compatibility](docs/pse/SUBSONIC-RADIO-SONIC.en.md).
- **Listening habits**: favourites, history, Last.fm scrobbling and statistics; Plexamp, Jellyfin clients and Subsonic apps.
- **Song lyrics**: plain or synchronized lyrics from LRCLIB, on demand in Feishin and compatible OpenSubsonic/Jellyfin clients.
- **Internet radio and Sonic**: persistent Subsonic stations per viewer; OpenSubsonic audio similarity and paths through AudioMuse for accessible, analysed local tracks. [Configuration and limits](docs/pse/SUBSONIC-RADIO-SONIC.en.md).

### <img src="docs/assets/icons/books.svg" width="24" height="24" alt=""> Listen to audiobooks

- **Dedicated web player**: chapters, per-viewer resume, bookmarks, playback speed, sleep timer and book suggestions. [Behavior and limits](docs/pse/AUDIOBOOKS.en.md#native-web-player).
- **[EbookRequest](docs/pse/AUDIOBOOKS.en.md#ebookrequest-and-local-piper)** lets you search for, request and track an EPUB in Content > Audiobooks. You can then convert the attachment with local Piper without a shared volume.
- **Optional EPUB to audio conversion**: install Piper from the WebUI, or use an external worker with Piper and Kokoro; French and English voices, M4B export. [Setup and limits](workers/audiobook-tts/README.en.md).
- **Audio activity**: new audiobook plays are identified in Now Playing and History; Listening includes separate book / chapter counts and rankings with period and viewer filters.
- **Dedicated paths**: under Content > Audiobooks, combine streaming, download requests and local playback, with library shortcuts and server enforcement of disabled paths.
- **Your libraries**: dedicated plugins or local M4B and multipart books, with sharing controls and resume support.
- **Your applications**: albums and tracks in Plex, audiobook type in Jellyfin.
- **Optional local metadata**: French Audnexus editions, targeted ASIN/evidence matching and manual correction without modifying files. [Guide](docs/pse/AUDIOBOOKS.en.md#local-metadata).
- **Optional requests**: French search and tracking with ReadMeABook or Shelfmark; these services manage downloads and release selection. [Setup](docs/pse/AUDIOBOOKS.en.md).

### <img src="docs/assets/icons/plug.svg" width="24" height="24" alt=""> Connect sources and prepare playback

- **Choose your sources**: debrid, Usenet, Stremio addons, indexers and optional connectors listed [below](#sources).
- **Advance searching**: a shared release index, priorities, per-source budgets and searches paused during playback.
- **Controlled selection**: media identity, language and quality checks; fallback sources according to your settings.
- **Your files**: personal videos and local music, folders or network mounts, missing-file diagnostics without deleting originals.

### <img src="docs/assets/icons/users.svg" width="24" height="24" alt=""> Keep your progress and choose what to share

- **Per-viewer access**: permitted libraries, private or shared sources, parental controls and stream limits.
- **Resume across apps**: history and Continue Watching, including new episodes of followed shows.
- **Restricted profiles** can resume titles in custom libraries without access to the main sections. Publish each library to the apps in use, including Vela and Stremio for Nuvio. Collection rows are limited to the titles of those libraries. Filters and age limits still apply.
- When syncing watch history with Plex.tv, Remix also checks the original and English titles. If the GUID is missing, Remix waits at least 15 minutes before the next automatic lookup. In Connected accounts, click Retry to resend failed changes without importing your history again.
- **External tracking**: add a Plex server with "Sign in with Plex"; Plex history and watched movie/episode imports, including marks without playback history, with no token to paste: each person’s access comes from plex.tv shares or a "Sign in with Plex" link; Scrob sync and per-viewer Nuvio linking.
- Console search finds Remix sections in French or English, even without accents. Try "AIOSources", "SubMaker", "EbookRequest" or "Repair".
- **Repair a Plex import**. In console search, type "Repair" and choose "Repair Plex history". In Integrations > Media servers > Plex, choose "Change" on the mapped viewer’s row. The account marked "Server owner" serves as the reference and cannot be repaired. Set sync to Off on all servers for this viewer, save and reopen the panel without removing the mapping. The owner can [preview, back up and remove suspected imports](docs/pse/plex-history-repair.md#english). Individual plays can be restored while the corresponding watch state remains unchanged.
- **Video and music activity**: current sessions, history, trends and errors; source and debrid service shown when known. Older sessions without provenance remain marked as unknown.

### <img src="docs/assets/icons/adjustments-horizontal.svg" width="24" height="24" alt=""> Manage everything from the WebUI

- **Setup assistant**: eight steps and a change preview before applying.
- **Simple and Expert modes**: settings organised by task, connection and playback diagnostics.
- **Appearance**: French/English, six light and dark palettes, custom artwork.
- **Ether foundation**: multiple client protocols, live TV and EPG, transcoding and cache management.

<details>
<summary><strong>Catalogue, availability and searching: key distinctions</strong></summary>

- A catalogue entry does not guarantee playback. "Playable only" uses known releases and your criteria; search, watchlists and resume keep their own rules.
- **Sources per library**: each Ether library can follow that setting, stick to Alkodiques or show all sources, in its grid and recommended rows. "All languages" option with confirmation, limited to 20,000 titles, with priority and search controls in the Indexing tab. Indexing: bulk actions on ticked rows.
- **Alkodiques filenames** — Remix recognises titles like *1923*, edition years, episode labels like `05E08` and audio channels joined to the codec. [See how Remix checks matches](docs/pse/ALKODIQUES.fr.md#rapprochement-et-réévaluation).
- **Alkodiques metadata** — Under Sources → Alkodiques, enable [Import missing titles](docs/pse/ALKODIQUES.fr.md#import) to fetch missing movies and shows without hiding other sources. Remix also checks season years and recognises French episode labels. Importing a film with the same title triggers a new check of adjacent release years.
- **Alkodiques at first setup**: dedicated choice on the Sources step, testing AllDebrid and StreamFusion, with no indexer, then a summary and first-sync progress.
- **Alkodiques-only movies and shows**: optional per-type setting for libraries, Home, recommendations and search, with import of missing metadata.
- **Full Alkodiques catalogue**: separates Remix library content from optional recommendations, without a 5,000-title library cap. Covers locally recognized titles, with existing filters and permissions.
- Alkodiques includes accepted references from synchronization and SFR searches; titles without a file remain prioritized for search. StreamFusion checks the links. A show may appear as soon as one episode is available.
- Automatic searching prepares references without downloading or debriding files; external addons may make their own calls. Initial show searches cover S01E01, not a whole season.
- Disabling automatic searching keeps the index. Changing its budgets, timing or sources preserves playback caches.

[Catalogue](docs/pse/CATALOGUE.en.md) · [Index and limits](docs/pse/RELEASE_LIBRARY.en.md) · [Alkodiques (FR)](docs/pse/ALKODIQUES.fr.md) · [Illustrated first Alkodiques setup (FR)](docs/pse/ALKODIQUES-SETUP.fr.md)

</details>

<details>
<summary><strong>Customisation, sharing and local files</strong></summary>

- Compose home and library recommendation rows, then save layout templates: preview before applying, per-profile application, undo, export and import. A template can carry a whole setup (libraries to create, collections, adult and kids home screens); a "Famille" template is included, and [anyone can propose theirs](internal/pse/layouts/gallery/README.md).
- Remix library permissions apply to Plex, Stremio and Jellyfin. Jellyfin also supports exclusions from latest additions.
- A separately published folder requires its own access grant. Otherwise its matched movies and episodes can appear in the viewer’s permitted libraries.
- Local folders and iBroadcast accounts are private by default, with optional sharing. Lightweight lists load details when opening a title or starting playback.
- Card packs, galleries and poster providers have their own requirements. Row and card presentation depends on the client.

[Detailed features](docs/pse/FEATURES.en.md) · [Customisation guide](docs/pse/GUIDE.en.md)

</details>

<a id="alldebrid-on-a-vps-mediaflow-and-gluetun"></a>
<a id="nav-alldebrid-on-a-vps-mediaflow-and-gluetun"></a>
<a id="nav-unified-sources-and-searches-ahead-of-playback"></a>
<a id="sources"></a>
<a id="one-release-index"></a>

## Sources and integrations

**Music**. When two tracks share an ISRC, Remix rejects the result if both artist names are present and differ after normalization. A missing artist alone does not rule out a match.

**Passive indexing without debrid**. In Remix > Indexing, pause automatic per-title searches and availability checks while keeping scheduled imports. Use "Add AIOSources" for a public or private Torznab connection. The Stremio tab links to [StremioFR](https://stremiofr.me/). [How it works and limitations](docs/pse/SETUP.en.md#passive-indexing).

**Sources page**. A left navigation separates “Where to look” (Stremio, Alkodiques, StreamFusion Reborn, indexers) from “Who plays” (debrid, Usenet), then download and sharing, music, audiobooks, files and TV. Each tab says who plays its files. A green dot marks an active source and a red one an error. “Add a source” sits at the top right, and indexers share a single tab. On phones, the navigation becomes a list at the top of the page.

**Playback priorities**. Playback > Priorities offers four customizable profiles. The “Alkodiques, Usenet, torrents, BitTorrent” profile tries Alkodiques, Usenet, the StreamFusion and indexer torrents played by your debrid, the BitTorrent client and finally Seedstrem. Each step in Playback > Priorities says where it searches, who plays it and what it is missing.

**RemuxDB** — Enable the service under Integrations > RemuxDB, then choose either or both options. Both default to off.

- **Persistent cache** keeps torrent analyses across restarts (128 MiB, refresh after 6 hours, reuse for up to 30 days during outages).
- **Rank by audio tracks** favors sources with tracks matching profile or viewer preferences. Local probes take precedence. Sources without analyses remain eligible.

Background lookups send the IMDb ID, season and episode when applicable, and a random ID per startup to the RemuxDB instance. [Details and settings](docs/user-guide.md#track-details-from-remuxdb).

**Jackett and NZBHydra2**: in Expert mode, open Sources > Indexers. Use **Add a Jackett tracker** with its Torznab URL and Jackett API key (one entry per tracker, no automatic import), or **Add NZBHydra2** with its API URL and key. Protocols are preselected. These choices also appear in **Add a source**; settings search finds these services by name. Prowlarr keeps its dedicated import.

Catalogue sources describe content; playback sources provide access to it. Choose only the integrations your setup needs.

| Source or service | Purpose and requirements |
| --- | --- |
| **Debrid / Usenet** | On-demand playback with your accounts and providers; configurable priorities, quotas and fallbacks. |
| **Prowlarr, Jackett, NZBHydra2 / Stremio addons** | Release searches and, depending on the addon, stream access. A compatible playback route is still required. One proxy per addon covers requests and playback. |
| **StreamFusion Reborn / SeerrCatalog / Pre** | StreamFusion: live reading of its torrents API (1.15.6 or later, read key) and one summary per title for the lists, without copying the catalogue; the old PostgreSQL reading is obsolete. Settings are in the **Sources → StreamFusion Reborn** tab; a green (active) or red (error) dot appears on the Sources tabs whose state is known. Catalogue and reference enrichment. SeerrCatalog requires its external service; Pre, in beta, supplies announcements, not playback links. |
| **Alkodiques (StreamFusion API)** | Source-guaranteed French audio. Already verified AllDebrid files from your StreamFusion, read through its read-only API (local copy kept up to date, every episode of catalogue titles, a single link unlock). Requires an AllDebrid account and StreamFusion's read key. Optional. [Guide, in French](docs/pse/ALKODIQUES.fr.md). |
| **Libnup** | Optional BitTorrent, Usenet and DDL provider: uploads `.torrent`/`.nzb` files supplied by indexers, job tracking, storage, API/Stremio playback and protected retention. Account panel restricted to the owner. [Guide](docs/pse/LIBNUP.en.md). |
| **Torrent client / Seedstrem / XDCC Grabscher** | Downloads to disk; Seedstrem and Grabscher require their external services. Optional sources. |
| **FTP / SFTP** | Remote playback without a full copy is possible, with caching; requires a server and credentials. Optional. |
| **aMule / Soulseek (slskd)** | Video/music search, manual or on-playback transfers; playback after the download finishes. External services and a shared directory required. |
| **Local files / iBroadcast** | Your videos and audio from folders or network mounts; iBroadcast music libraries through your accounts. |
| **Music sources** | Deezer catalogue with playback through enabled sources, including Eclipse, Audius, DMM/debrid and OpenDeezer with your own Deezer account. |
| **Deezer / Spotify / ListenBrainz / Last.fm** | Playlist browsing, import or synchronization depending on the service; scheduled playlist following and personal mixes. |
| **AudioMuse / Digarr** | AudioMuse suggests already analysed local tracks; Digarr recommends artists/albums and lets you create playlists from matched albums. Optional external services; no guarantee of audio availability. |

Torrent, XDCC, FTP/SFTP, aMule and slskd connectors are off by default. **Priorities** let you prefer Usenet or BitTorrent and limit debrid usage. **Background search** prepares the index without downloading or unrestricting files; remote addons may make their own requests. Initial show indexing covers S01E01, not a whole season. [Priorities](docs/pse/QUICK_SOURCES.en.md) · [Index and limits](docs/pse/RELEASE_LIBRARY.en.md).

**BitTorrent clients**: Hydranos is available under Sources > BitTorrent clients, with an API key or admin credentials. [Official project](https://github.com/Kheopsian/Hydranos) · [Aerya fork](https://github.com/Aerya/Hydranos) with client spoofing and a gateway to existing Gluetun instances per engine. The official project also has per-engine VPN features. [Setup](docs/pse/TORRENT.en.md).

<details>
<summary><strong>Source routing and diagnostics</strong></summary>

- **Per-source networking**: RSS and PRE can use the global route, a direct connection, an HTTP/HTTPS/SOCKS5 proxy or MediaFlow, without direct fallback on failure. [RSS](docs/pse/RSS.en.md) · [PRE](docs/pse/PRE.en.md).
- **AllDebrid protection** is on by default. Remix waits for playback (including the Plex playback decision) to unlock links, including Alkodiques, combines concurrent unlocks and spaces calls per account. [Counters and limits](docs/alldebrid-mediaflow.md#alldebrid-protection).
- **AllDebrid**: check the account route, then test the account and actual playback. Diagnostics distinguish the general probe, the API-domain measurement and `NO_SERVER` refusals; an IP measurement does not prove the address used by an earlier request. [Network guide](docs/alldebrid-mediaflow.md).
- **Ether engine**: compatibility and synchronization rules are collected in the [fork guide (FR)](docs/pse/FORK.fr.md).

</details>

<a id="nav-compatible-apps"></a>
<a id="apps"></a>
<a id="applications"></a>

## Compatible applications

| Access | Examples and specifics |
| --- | --- |
| **Plex** | Plex apps, Plexamp and Kodi with PM4K. After changing the catalogue language, open a title to refresh the Plex summary and tagline. The catalogue text appears while they load. |
| **Jellyfin / Emby** | Infuse, Swiftfin, Findroid, Streamyfin and compatible TV clients. Emby for TV 2.x on Apple TV is not supported. |
| **Silo** | Desktop, mobile and TV clients. |
| **Vela** | The server installs the signed web client compatible with the Ether version integrated into Remix. |
| **Stremio** | Personal HTTPS addon, with catalogues or files only; version and quality choices. |
| **Nuvio** | Per-viewer linking (**Connect apps** row, side panel in two steps: sign-in then profile), Stremio link installation, two-way resume and history synchronization. |
| **WebDAV** | Infuse, VLC, Kodi and rclone. |
| **IPTV / local network** | M3U, XMLTV, Xtream and DLNA, depending on enabled access. |
| **Subsonic** | Naviamp, Symfonium, Feishin, Supersonic, DSub and other compatible music clients. |

Enable access under **Console → Apps**. Each viewer finds their links in **Your account**. Features and presentation depend on the client. [Compatibility and Stremio/Nuvio settings](docs/pse/FEATURES.en.md#compatible-apps).

<a id="in-your-applications"></a>

## Screenshots

Screenshots from a real installation with its configured sources and libraries.

**Service libraries and custom posters in Plex.**

[![Service libraries in Plex](docs/screenshots/plex.png)](docs/screenshots/plex.png)

<details>
<summary><strong>Jellyfin and Feishin</strong></summary>

**Show catalogue in Jellyfin Desktop.**

[![Show catalogue in Jellyfin Desktop](docs/screenshots/jellyfin.png)](docs/screenshots/jellyfin.png)

**Playlists and music library in Feishin.**

[![Playlists and music library in Feishin](docs/screenshots/feishin.png)](docs/screenshots/feishin.png)

</details>

<details>
<summary><strong>Explore the Ether-Remix console</strong></summary>

**Catalogue statistics.**

[![Catalogue statistics](docs/screenshots/console-statistiques.png)](docs/screenshots/console-statistiques.png)

**Customisable navigation cards.**

[![Customisable navigation cards](docs/screenshots/console-visuels.png)](docs/screenshots/console-visuels.png)

**Source configuration.**

[![Source configuration](docs/screenshots/console-sources.png)](docs/screenshots/console-sources.png)

**Playback preferences.**

[![Playback preferences](docs/screenshots/console-lecture.png)](docs/screenshots/console-lecture.png)

**Content organisation.**

[![Content organisation](docs/screenshots/console-contenus.png)](docs/screenshots/console-contenus.png)

**Tracking and Nuvio synchronisation.**

[![Tracking and Nuvio synchronisation](docs/screenshots/console-suivi.png)](docs/screenshots/console-suivi.png)

</details>

<details>
<summary><strong>Audiobook player and EPUB conversion</strong></summary>

**Mobile player: resume, parts, playback speed and bookmarks.**

<img src="docs/assets/screenshots/audiobook-reader-mobile.png" width="360" alt="Mobile audiobook player">

**Install local Piper from the WebUI.**

![Install local Piper from Remix](docs/assets/screenshots/piper-local-install-en.png)

**EPUB conversion: voices, progress, text and M4B export.**

![EPUB to audio conversion](docs/assets/screenshots/audiobook-tts-en.png)

</details>

<a id="nav-documentation"></a>
<a id="documentation"></a>

## Documentation by need

| Need | Guides |
| --- | --- |
| Installation, console and local media | [User guide](docs/pse/GUIDE.en.md) · [Setup assistant](docs/pse/SETUP.en.md) · [Folders and iBroadcast](docs/pse/GUIDE.en.md#local-media-and-ibroadcast) |
| Features, libraries, sharing and clients | [Detailed features](docs/pse/FEATURES.en.md) |
| Catalogue, search and priorities | [Catalogue](docs/pse/CATALOGUE.en.md) · [Release index](docs/pse/RELEASE_LIBRARY.en.md) · [Priorities](docs/pse/QUICK_SOURCES.en.md) |
| Catalogue enrichment | [StreamFusion (FR)](docs/pse/STREAMFUSION.fr.md) · [SeerrCatalog](docs/pse/SEERRCATALOG.en.md) · [Pre](docs/pse/PRE.en.md) |
| Downloads and remote sources | [Libnup](docs/pse/LIBNUP.en.md) · [Torrent](docs/pse/TORRENT.en.md) · [Seedstrem](docs/pse/SEEDSTREM.en.md) · [XDCC](docs/pse/XDCC.en.md) · [FTP/SFTP](docs/pse/FTP.en.md) · [aMule/slskd](docs/pse/PEER.en.md) |
| Music, playlists and discovery | [Audio sources (FR)](docs/pse/AUDIO-SOURCES.fr.md) · [Playlists/AudioMuse](docs/pse/MUSIC-FLOWS.en.md) · [Digarr](docs/pse/DIGARR.en.md) · [Explore music](docs/pse/MUSIC-EXPLORE.en.md) · [Radios, Sonic and Subsonic portraits](docs/pse/SUBSONIC-RADIO-SONIC.en.md) |
| Audiobooks and requests | [Local/plugin libraries, ReadMeABook and Shelfmark](docs/pse/AUDIOBOOKS.en.md) |
| Subtitles | [SubSense (FR)](docs/pse/SUBSENSE.fr.md) · [Addic7ed](docs/pse/ADDIC7ED.en.md) · [SubMaker](docs/pse/SUBMAKER.en.md) |
| Network | [AllDebrid/MediaFlow/proxies](docs/alldebrid-mediaflow.md) |

Detailed release notes are available in the console. The guides retain each feature's settings, requirements and limitations.

<a id="nav-origin-and-license"></a>
<a id="origin-and-license"></a>

## Origin and contributing

Ether-Remix is a fork of [Ether](https://github.com/braedonsaunders/ether) by Braedon Saunders, licensed under **GPL-3.0**.

Thanks to **[JukeBox](https://mdblist.com/lists/jukebox8786/)** for the MDBList lists used in quick setup and automatic selections.

Inspirations: [Remux](https://github.com/lostb1t/remux), [Eclipse](https://eclipsemusic.app/), [Monochrome](https://monochrome.st/), [Polyfin](https://github.com/moodiness/polyfin) and [Silo Server](https://github.com/Silo-Server/silo-server). Tracking integration: [Scrob](https://github.com/Aerya/scrob). XDCC source: [XDCC Grabscher](https://github.com/CaptainEpix/xdcc-grabscher) by CaptainEpix. FTP / SFTP source: [pkg/sftp](https://github.com/pkg/sftp), [jlaffaye/ftp](https://github.com/jlaffaye/ftp). Video metadata uses [TMDB](https://www.themoviedb.org/), without endorsement or certification by TMDB.

[License](LICENSE) · [Legal information](LEGAL.md) · [Third-party notices](THIRD_PARTY_NOTICES.md)

Contributions use a pull request to `main`, with required CI and secret detection. PRs authored by `kesurof` from `kesurof/Ether-Remix` merge automatically after validation. [Contribution and synchronization rules](docs/pse/FORK.fr.md).
