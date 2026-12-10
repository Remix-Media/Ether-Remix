**Libnup**: optional native BitTorrent, Usenet and DDL provider with persistent jobs, storage, API/Stremio playback and protected retention. Prowlarr, Jackett and NZBHydra2 still supply `.torrent`/`.nzb` files; Remix retrieves and uploads those files to Libnup. [Setup and screenshots](docs/pse/LIBNUP.en.md). The account panel is restricted to the owner.

**SubSense**: under Playback > Subtitles, add the personal manifest from the [public instance](https://subsense.nepiraw.com/) or your [self-hosted server](https://github.com/NepiRaw/Stremio-SubSense). Searches existing movie and series subtitles, without creation or translation; SubMaker remains independent. [Setup](docs/pse/SUBSENSE.fr.md).

**Hydranos**: under Sources > BitTorrent clients, links to the official project and the fork with options appear below the client description.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/ether-remix-signature-dark.svg">
    <img src=".github/assets/ether-remix-signature-light.svg" width="560" alt="Ether Remix">
  </picture>
</p>

# Ether-Remix

Migration from Ether preserves configuration, including manually configured IPTV channels. Plugin migrations recognize existing columns and add Remix settings without resetting the database. A dedicated repair also adds `collections_members.origins_json` when missing after migration and requests collection rebuilds without deleting existing members. Back up the entire volume before switching; restore that backup to roll back to Ether.

**Movies, shows, anime and music in the applications you already use.**

Ether-Remix brings remote sources and local files together in an on-demand media server based on [Ether](https://github.com/braedonsaunders/ether). It adds a French-oriented catalogue, custom libraries, music and per-viewer tracking.

**[Français](README.md) · English** · Docker **amd64 / arm64** · **GPL-3.0**

[Features](#features) · [Sources](#sources) · [Apps](#apps) · [Installation](#get-started) · [Documentation](#documentation)

> **Remix Média includes no content sources by default. Each user must add and configure their own sources.** The integrations listed here are connection options, not supplied content.

- **Eclipse compatibility**: manifest, search and stream-resolution requests use the Go HTTP client's standard User-Agent. This avoids rejections caused by the former custom identifier on some hosts, without changing network routing.

- **Playback sources**: Activity > Now playing and History show the selected source and the debrid service used when known, for video and music. Older listens without provenance remain marked as unknown.

- **Updated Ether engine**: upstream improvements integrated with Remix sources and libraries, preserving disabled collections, viewer restrictions and per-source network routing. Backup restoration and Remix worker shutdown are adapted to the new engine. [Fork compatibility](docs/pse/FORK.fr.md).

- **On demand**: debrid and Usenet can stream without mandatory advance downloads, Sonarr/Radarr or a mount to scan.
- **Alongside your setup**: Remix can coexist with an existing Plex, Jellyfin or Emby server.
- **Depending on your sources**: some connectors write to disk. A catalogue entry does not guarantee playback.

- **Alkodiques**: source-guaranteed French audio, TMDB association with contradiction checks (an episode number established by title prevails over the filename, with an up-to-date StreamFusion), retained-file counts and rejection reasons. Previous rejections are automatically reconsidered. [Details](docs/pse/ALKODIQUES.fr.md).

- **Addic7ed subtitles**: TV episodes with your account, encrypted browser session, language and release matching, caching and limit handling. [Setup](docs/pse/ADDIC7ED.en.md).

- **Audiobooks**: separate plugin libraries, albums and tracks in Plex, audiobook type in Jellyfin and resume support. [Setup](docs/pse/AUDIOBOOKS.en.md).

- **Local audiobooks**: select this type in Sources > Local files to import M4B or multipart books, with sharing controls and per-part resume.

- **Audiobook requests**: optional ReadMeABook connection, French search and request tracking under Sources > Audiobooks. Downloads remain managed by that service.

- **Optional Shelfmark**: use it instead of ReadMeABook to send French audiobook requests; release selection remains in Shelfmark.

- **Hydranos** is available under Sources > BitTorrent clients, with an API key or admin credentials. [Official project](https://github.com/Kheopsian/Hydranos) · [Aerya fork](https://github.com/Aerya/Hydranos): per-engine client spoofing and a gateway to existing Gluetun instances per engine (multiple VPNs or direct engines). The official project already has per-engine VPN features. [Setup](docs/pse/TORRENT.en.md).

## Screenshots

Screenshots from a real installation with its configured sources and libraries.

**Service libraries and custom posters in Plex.**

[![Service libraries in Plex](docs/screenshots/plex.png)](docs/screenshots/plex.png)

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

## What you can do

### <img src="docs/assets/icons/movie.svg" width="24" height="24" alt=""> Watch your way

- **Movies, shows, anime, concerts and stage performances**: one catalogue in the applications you already use.
- **Languages and quality**: VF, VFF, VFQ, MULTi and VOSTFR exceptions; profiles per library or collection, resolution, codecs, HDR and size.
- **Filtered catalogues**: “playable only” mode, Alkodiques libraries and visibility rules for each library.
- **Subtitles**: search existing files with SubSense (public or self-hosted instance), external providers and optional French translation with SubMaker.

### <img src="docs/assets/icons/books.svg" width="24" height="24" alt=""> Build your libraries and home screen

- **Themed collections**: genres, studios, services, anime, documentaries or personal selections; genre categories in Plex.
- **Quick setup**: JukeBox lists, Xperience imports and Stremio catalogues; adjustable collection refresh intervals.
- **RSS catalogues**: multiple deduplicated feeds, tests before saving, Movies/Shows libraries and recommendation rows.
- **Your presentation**: ordered rows, reusable layout templates, navigation cards, artwork packs and custom posters.

### <img src="docs/assets/icons/vinyl.svg" width="24" height="24" alt=""> Listen, explore and create playlists

- **Your music together**: the Deezer catalogue, local files and iBroadcast accounts, depending on configured sources.
- **Discovery**: genres, country charts, new releases and similar artists; optional AudioMuse and Digarr recommendations.
- **Personal playlists**: Deezer, Spotify, ListenBrainz and CSV/XSPF imports; scheduled syncs and mixes per viewer.
- **Subsonic access**: multiple named credentials per viewer, revealable passwords and individual revocation from Apps or Content → Music. Existing credentials remain valid.
- **Subsonic portraits**: both portrait IDs and artist IDs can retrieve artist images, including in Naviamp, without changing metadata for other clients.
- **Listening habits**: favourites, history, Last.fm scrobbling and statistics; Plexamp, Jellyfin clients and Subsonic apps.
- **Song lyrics**: plain or synchronized lyrics from LRCLIB, on demand in Feishin and compatible OpenSubsonic/Jellyfin clients.
- **Internet radio and Sonic**: persistent Subsonic stations per viewer; OpenSubsonic audio similarity and paths through AudioMuse for accessible, analysed local tracks. [Configuration and limits](docs/pse/SUBSONIC-RADIO-SONIC.en.md).

### <img src="docs/assets/icons/plug.svg" width="24" height="24" alt=""> Connect sources and prepare playback

- **Choose your sources**: debrid, Usenet, Stremio addons, indexers and optional connectors listed [below](#sources).
- **Advance searching**: a shared release index, priorities, per-source budgets and searches paused during playback.
- **Controlled selection**: media identity, language and quality checks; fallback sources according to your settings.
- **Your files**: personal videos and local music, folders or network mounts, missing-file diagnostics without deleting originals.

### <img src="docs/assets/icons/users.svg" width="24" height="24" alt=""> Keep your progress and choose what to share

- **Per-viewer access**: permitted libraries, private or shared sources, parental controls and stream limits.
- **Resume across apps**: history and Continue Watching, including new episodes of followed shows.
- **External tracking**: Plex history imports, Scrob sync and per-viewer Nuvio linking.
- **Video and music activity**: current sessions, history, trends, errors and search results by source.

### <img src="docs/assets/icons/adjustments-horizontal.svg" width="24" height="24" alt=""> Manage everything from the WebUI

- **Setup assistant**: eight steps and a change preview before applying.
- **Simple and Expert modes**: settings organised by task, connection and playback diagnostics.
- **Appearance**: French/English, six light and dark palettes, custom artwork.
- **Ether foundation**: multiple client protocols, live TV and EPG, transcoding and cache management.

<details>
<summary><strong>Catalogue, availability and searching: key distinctions</strong></summary>

- A catalogue entry does not guarantee playback. “Playable only” uses known releases and your criteria; search, watchlists and resume keep their own rules.
- **Sources per library**: each Ether library can follow that setting, stick to Alkodiques or show all sources, in its grid and recommended rows. “All languages” option with confirmation, limited to 20,000 titles, with priority and search controls in the Indexing tab. Indexing: bulk actions on ticked rows.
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

- Compose home and library recommendation rows, then save and reapply layout templates.
- Remix library permissions apply to Plex, Stremio and Jellyfin. Jellyfin also supports exclusions from latest additions.
- Local folders and iBroadcast accounts are private by default, with optional sharing. Lightweight lists load details when opening a title or starting playback.
- Card packs, galleries and poster providers have their own requirements. Row and card presentation depends on the client.

[Detailed features](docs/pse/FEATURES.en.md) · [Customisation guide](docs/pse/GUIDE.en.md)

</details>


## In your applications

**Show catalogue in Jellyfin Desktop.**

[![Show catalogue in Jellyfin Desktop](docs/screenshots/jellyfin.png)](docs/screenshots/jellyfin.png)

**Playlists and music library in Feishin.**

[![Playlists and music library in Feishin](docs/screenshots/feishin.png)](docs/screenshots/feishin.png)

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

<a id="alldebrid-on-a-vps-mediaflow-and-gluetun"></a>
<a id="nav-alldebrid-on-a-vps-mediaflow-and-gluetun"></a>
<a id="nav-unified-sources-and-searches-ahead-of-playback"></a>
<a id="sources"></a>
<a id="one-release-index"></a>

## Sources and integrations

Catalogue sources describe content; playback sources provide access to it. Choose only the integrations your setup needs.

**None of these sources is supplied with Remix Média: add your own services, accounts or folders.**

| Source or service | Purpose and requirements |
| --- | --- |
| **Debrid / Usenet** | On-demand playback with your accounts and providers; configurable priorities, quotas and fallbacks. |
| **Prowlarr, Jackett, NZBHydra2 / Stremio addons** | Release searches and, depending on the addon, stream access. A compatible playback route is still required. One proxy per addon covers requests and playback. |
| **StreamFusion Reborn / SeerrCatalog / Pre** | Catalogue and reference imports or enrichment. SeerrCatalog requires its external service; Pre, in beta, supplies announcements, not playback links. |
| **Alkodiques (StreamFusion API)** | Already verified AllDebrid files from your StreamFusion, read through its read-only API (local copy kept up to date, every episode of catalogue titles, a single link unlock). Requires an AllDebrid account and StreamFusion's read key. Optional. [Guide, in French](docs/pse/ALKODIQUES.fr.md). |
| **Torrent client / Seedstrem / XDCC Grabscher** | Downloads to disk; Seedstrem and Grabscher require their external services. Optional sources. |
| **FTP / SFTP** | Remote playback without a full copy is possible, with caching; requires a server and credentials. Optional. |
| **aMule / Soulseek (slskd)** | Video/music search, manual or on-playback transfers; playback after the download finishes. External services and a shared directory required. |
| **Local files / iBroadcast** | Your videos and audio from folders or network mounts; iBroadcast music libraries through your accounts. |
| **Music sources** | Deezer catalogue with playback through enabled sources, including Eclipse, Audius, DMM/debrid and OpenDeezer with your own Deezer account. |
| **Deezer / Spotify / ListenBrainz / Last.fm** | Playlist browsing, import or synchronization depending on the service; scheduled playlist following and personal mixes. |
| **AudioMuse / Digarr** | AudioMuse suggests already analysed local tracks; Digarr recommends artists/albums and lets you create playlists from matched albums. Optional external services; no guarantee of audio availability. |

Torrent, XDCC, FTP/SFTP, aMule and slskd connectors are off by default. **Priorities** let you prefer Usenet or BitTorrent and limit debrid usage. **Background search** prepares the index without downloading or unrestricting files; remote addons may make their own requests. Initial show indexing covers S01E01, not a whole season. [Priorities](docs/pse/QUICK_SOURCES.en.md) · [Index and limits](docs/pse/RELEASE_LIBRARY.en.md).

**Per-source networking**: RSS and PRE feeds can use the global route, a direct connection, an HTTP/HTTPS/SOCKS5 proxy or MediaFlow, without direct fallback on failure. [RSS](docs/pse/RSS.en.md) · [PRE](docs/pse/PRE.en.md).

**AllDebrid proxy diagnostics**: the connection test uses saved settings and checks only the general IP probe. General displays each AllDebrid account route: account proxy, otherwise MediaFlow, otherwise the global proxy when debrid routing is enabled. Then test the account and actual playback. [Network guide](docs/alldebrid-mediaflow.md). On an AllDebrid NO_SERVER refusal, Activity > History retains the IP returned by the AllDebrid API domain diagnostic, its timestamp and route. Closely spaced refusals retain the timestamped diagnostic; failures expose a safe cause and retry after five seconds. The probe uses the API domain and route, but rotating exits may differ between requests. External fallback is labelled "IP de sortie mesurée" and does not prove the refused request IP; old refusals are not retroactively enriched.

<a id="nav-compatible-apps"></a>
<a id="apps"></a>
<a id="applications"></a>

## Compatible applications

| Access | Examples and specifics |
| --- | --- |
| **Plex** | Plex apps, Plexamp and Kodi with PM4K. |
| **Jellyfin / Emby** | Infuse, Swiftfin, Findroid, Streamyfin and compatible TV clients. Emby for TV 2.x on Apple TV is not supported. |
| **Silo** | Desktop, mobile and TV clients. |
| **Vela** | The server installs the signed web client compatible with the Ether version integrated into Remix. |
| **Stremio** | Personal HTTPS addon, with catalogues or files only; version and quality choices. |
| **Nuvio** | Per-viewer linking, Stremio link installation, two-way resume and history synchronization. |
| **WebDAV** | Infuse, VLC, Kodi and rclone. |
| **IPTV / local network** | M3U, XMLTV, Xtream and DLNA, depending on enabled access. |
| **Subsonic** | Symfonium, Feishin, Supersonic, DSub and other compatible music clients. |

Enable access under **Console → Apps**. Each viewer finds their links in **Your account**. Features and presentation depend on the client. [Compatibility and Stremio/Nuvio settings](docs/pse/FEATURES.en.md#compatible-apps).

<a id="nav-get-started"></a>
<a id="get-started"></a>

## Quick installation

1. Install `ghcr.io/remix-media/ether-remix:latest` using the [guide's Compose file](docs/pse/GUIDE.en.md#installation). Persist `/config` and `/cache`.
2. Open `http://<host>:32400/ether/` and follow the wizard. Change the port with `ETHER_PORT` if needed.
3. Add accounts and providers under **Remix → Sources**; set language, quality and priorities under **Playback**.
4. Optionally enable **Automatically search for releases** under **Indexing**, then browse **Releases**. Turning it off retains the index and its use at playback.
5. Enable apps and connect viewers. For token-based Subsonic clients: **Apps → Subsonic / OpenSubsonic** or **Content → Music → Music clients**. **Expert** mode exposes additional settings; **Diagnostics** helps explain playback failures.

To migrate from Ether, back up `/config`, stop the old server and reuse its volumes. Use HTTPS for remote access. The old `ghcr.io/aerya/ether-remix:latest` image remains maintained through a mirror: existing installations can keep it. [Docker migration](docs/pse/DOCKER-MIGRATION.en.md).

<a id="nav-documentation"></a>
<a id="documentation"></a>

## Documentation by need

| Need | Guides |
| --- | --- |
| Installation, console and local media | [User guide](docs/pse/GUIDE.en.md) · [Setup assistant](docs/pse/SETUP.en.md) · [Folders and iBroadcast](docs/pse/GUIDE.en.md#local-media-and-ibroadcast) |
| Features, libraries, sharing and clients | [Detailed features](docs/pse/FEATURES.en.md) |
| Catalogue, search and priorities | [Catalogue](docs/pse/CATALOGUE.en.md) · [Release index](docs/pse/RELEASE_LIBRARY.en.md) · [Priorities](docs/pse/QUICK_SOURCES.en.md) |
| Catalogue enrichment | [StreamFusion (FR)](docs/pse/STREAMFUSION.fr.md) · [SeerrCatalog](docs/pse/SEERRCATALOG.en.md) · [Pre](docs/pse/PRE.en.md) |
| Downloads and remote sources | [Torrent](docs/pse/TORRENT.en.md) · [Seedstrem](docs/pse/SEEDSTREM.en.md) · [XDCC](docs/pse/XDCC.en.md) · [FTP/SFTP](docs/pse/FTP.en.md) · [aMule/slskd](docs/pse/PEER.en.md) |
| Music, playlists and discovery | [Audio sources (FR)](docs/pse/AUDIO-SOURCES.fr.md) · [Playlists/AudioMuse](docs/pse/MUSIC-FLOWS.en.md) · [Digarr](docs/pse/DIGARR.en.md) · [Explore music](docs/pse/MUSIC-EXPLORE.en.md) |
| Network and subtitles | [AllDebrid/MediaFlow/proxies](docs/alldebrid-mediaflow.md) · [SubMaker](docs/pse/SUBMAKER.en.md) |

Detailed release notes are available in the console. The guides retain each feature's settings, requirements and limitations.

<a id="nav-origin-and-license"></a>
<a id="origin-and-license"></a>

## Origin and contributing

Ether-Remix is a fork of [Ether](https://github.com/braedonsaunders/ether) by Braedon Saunders, licensed under **GPL-3.0**.

Thanks to **[JukeBox](https://mdblist.com/lists/jukebox8786/)** for the MDBList lists used in quick setup and automatic selections.

Inspirations: [Remux](https://github.com/lostb1t/remux), [Eclipse](https://eclipsemusic.app/), [Monochrome](https://monochrome.st/), [Polyfin](https://github.com/moodiness/polyfin) and [Silo Server](https://github.com/Silo-Server/silo-server). Tracking integration: [Scrob](https://github.com/Aerya/scrob). XDCC source: [XDCC Grabscher](https://github.com/CaptainEpix/xdcc-grabscher) by CaptainEpix. FTP / SFTP source: [pkg/sftp](https://github.com/pkg/sftp), [jlaffaye/ftp](https://github.com/jlaffaye/ftp). Video metadata uses [TMDB](https://www.themoviedb.org/), without endorsement or certification by TMDB.

[License](LICENSE) · [Legal information](LEGAL.md) · [Third-party notices](THIRD_PARTY_NOTICES.md)

Contributions use a pull request to `main`, with required CI and secret detection. PRs authored by `kesurof` from `kesurof/Ether-Remix` merge automatically after validation. [Contribution and synchronization rules](docs/pse/FORK.fr.md).

The Remix-Media logo identifies the console; the version number and Remix footer link open this repository, alongside the Ether credit.
