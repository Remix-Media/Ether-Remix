<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/ether-remix-signature-dark.svg">
    <img src=".github/assets/ether-remix-signature-light.svg" width="560" alt="Ether Remix">
  </picture>
</p>

# Ether-Remix

[Français](README.md) · **English** · Docker amd64 / arm64 · [GPL-3.0](LICENSE)

Ether-Remix is a self-hosted media server. It brings local files and online sources together in apps you already use, including Plex, Jellyfin, Stremio and Feishin.

Remix is a fork of Braedon Saunders’ [Ether](https://github.com/braedonsaunders/ether). It focuses on French-language content, custom libraries and control over playback sources. You can run it alongside an existing Plex, Jellyfin or Emby server.

[Explore Remix](#features) · [Install](#get-started) · [Update](#updating) · [Sources](#sources) · [Apps](#apps) · [Screenshots](#screenshots) · [Guides](#documentation)

> **Remix comes without content.** Start with a media folder or connect your own services. A title can appear in the catalogue even when no playable source is available.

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

## What you can do with Remix

### Choose the version you want to watch

Prefer French dubbing for movies and original audio with French subtitles for anime? Set language and quality preferences for each library or collection. Remix compares available versions and tries sources in your preferred order. VOSTFR and SUBFRENCH indicate French subtitles. These labels alone do not count as French audio.

- **Movies, TV shows and anime**. Bring local files and online catalogues together in one library. For anime, check how episode numbers match across sources.
- **Subtitles**. Find subtitles with SubSense or Addic7ed and translate them with SubMaker. If there is no suitable French track, [whisper.cpp](docs/pse/REQUESTS.en.md#fallback-subtitles-with-whisper) can transcribe the first audio track on your server. OpenRouter receives the dialogue text for French translation. If decoding or translation fails, retry six hours after the attempt started for that file. If Whisper detects an interrupted stream, you can restart playback immediately. If you also ran out of quota, wait for it to reset. Play the same file again to resume translation.
- **Live TV**. Add IPTV channels and browse the programme guide in compatible apps.

### Give each viewer a personal home screen

Build a documentary library, group your concerts or share family videos with selected profiles. Arrange rows, artwork and collections using your own selections, JukeBox lists, RSS feeds or Stremio catalogues.

- **Ready-made rows**. In “Layout templates” (from Collections or Home Screens), “Rows to add” offers selections from the project, such as a Clint Eastwood tribute. The row is added to the home screen without replacing the others: you choose its position and audience. To suggest one, add it to [the list](web/src/pse/readyRows.json) in a pull request.
- **Sharing**. Choose which libraries and sources each profile can access, set age restrictions and limit simultaneous streams.
- **Watch history**. Each viewer can resume playback, browse their history and find the next episode of a show they follow.
- **Plex**. Sync watch history with your Plex.tv account, including titles with translated names. You can also import history from a Plex Media Server.
- **Activity**. Monitor active streams, statistics and errors in the console.

### Listen to music and audiobooks

- **Music**. Browse the Deezer catalogue, local files and iBroadcast accounts. In Plex, the [artist page](docs/pse/MUSIC-EXPLORE.en.md#artist-pages-in-plex) groups releases by type and links to public Deezer playlists. Play tracks in [Plexamp](docs/pse/MUSIC-FLOWS.en.md#plexamp) or a Subsonic client, depending on your enabled sources. Plexamp can display waveforms for tracks that FFmpeg can decode as a stream.
- **Playlists and discovery**. Import lists from Deezer, Spotify or ListenBrainz, discover similar artists and track listening habits with Last.fm. AudioMuse and Digarr offer additional recommendations.
- **Audiobooks**. The web player remembers your position and supports chapters, bookmarks, playback speed and a sleep timer. Books also appear in Jellyfin and as albums in Plex.
- **Requests and conversion**. For [SeerrNG requests](docs/pse/REQUESTS.en.md#staged-discovery-and-playback), choose a streaming audiobook or an edition to download in Remix. For an ebook requested through SeerrNG, confirm the edition and local Piper voice. If you already have the EPUB, select the file and voice under **EPUB to audio conversion**. The limit is 25 MiB per EPUB. EbookRequest, ReadMeABook and Shelfmark remain available depending on your settings.

<a id="nav-get-started"></a>
<a id="get-started"></a>

## Install with Docker

1. Use the [Compose configuration from the guide](docs/pse/GUIDE.en.md#installation) in Dockge-Enhanced. Select `ghcr.io/remix-media/ether-remix:latest` and persist both `/config` and `/cache`.
2. Open `http://<server-address>:32400/ether/` and follow the setup wizard. If Plex already uses port 32400, set `ETHER_PORT` to an available port in the host networking example and adjust the URL.
3. In **Remix → Start**, the [beta setup assistant](docs/pse/SETUP.en.md) adapts the steps to your content and existing services. Use guided mode to get started or expert mode to browse all tools. For video, check Alkodiques coverage and choose imports only or search for missing releases with per-source quotas. Settings open in a separate tab.
4. Set languages, quality and source order under **Playback**. Enable access for your player under **Apps**, then play a title.

Use HTTPS for internet access. The [installation guide](docs/pse/GUIDE.en.md) covers networking and transcoding options.

<a id="updating"></a>
<a id="migrate-from-ether"></a>

### Update Remix or migrate from Ether

<a id="ether-042"></a>

**[Ether 0.4.2](https://github.com/braedonsaunders/ether/releases/tag/v0.4.2)** lets you mix folders and catalogue sources in a library. Plex on Apple TV can play 4K and Dolby Vision again on compatible devices. Remix retains the PIN-protected Silo profiles, recent channels and language settings contributed by [foXaCe](https://github.com/foXaCe).

Before the first start, allow about twice the database size in free space for the SQLite upgrade. **On PostgreSQL, also back up the database separately.** The catalogue upgrade continues in the background. To roll back, use the backup taken before the upgrade.

Stop the server and back up **the entire `/config` volume**, including the database and credential encryption key. Pull the Remix image, recreate the container with the same volumes, paths, ports and environment variables, then let the migrations finish.

After this update, PostgreSQL servers with a previous snapshot and scheduled backups enabled schedule a fresh snapshot for the next maintenance window. Active playback may delay it. See [PostgreSQL backups and older archives](docs/install.md#remix-postgresql-backups).

To roll back, restore your backup with the matching image. If you still use `ghcr.io/aerya/ether-remix:latest`, the mirror remains available.

[Migration and image changes](docs/pse/DOCKER-MIGRATION.en.md) · [Changelog (FR)](CHANGELOG.md)

<a id="alldebrid-on-a-vps-mediaflow-and-gluetun"></a>
<a id="nav-alldebrid-on-a-vps-mediaflow-and-gluetun"></a>
<a id="nav-unified-sources-and-searches-ahead-of-playback"></a>
<a id="sources"></a>
<a id="one-release-index"></a>

## Sources and integrations

Under **Sources**, choose where to look for files and which service can play them. For example, Prowlarr might find several versions of a movie. Remix applies your preferences and passes the selected version to a debrid service or compatible client.

| Goal | Options |
| --- | --- |
| Play your files | Local folders, network mounts, FTP, SFTP and iBroadcast for music |
| [Seerr and SeerrNG requests](docs/pse/REQUESTS.en.md) | Show availability before requests using emulated Jellyfin without a Plex account, or use Plex with a token verified by Plex.tv. Remix checks its index and groups available items with SeerrCatalog in the Demandes library. On a shared Remix profile, use the Seerr / SeerrNG requester filter to create one library per person. [Staged discovery](docs/pse/REQUESTS.en.md#staged-discovery-and-playback) checks PRE, Alkodiques and local RSS entries before querying selected Prowlarr indexers within their quotas. Two distinct PRE announcements for the same movie or episode at the requested quality can stop monitoring. For file requests, only usable file references count toward this threshold. This mode reserves debrid services and addons for playback and manual actions. SeerrNG can also send albums and books through the emulated DroppedNeedle and BookOrbit endpoints. Confirm the personal playlist, audiobook edition or EPUB conversion with local Piper in Remix. |
| [Display a SeerrNG watchlist](docs/pse/REQUESTS.en.md#display-a-seerrng-watchlist) | With request import enabled, create a library for each SeerrNG account. Choose who can see movies and shows already in the Remix catalogue. Watchlist sync creates no requests. |
| Populate the catalogue | MDBList lists, RSS feeds, SeerrCatalog, Pre and Stremio catalogues |
| Find files | Prowlarr, Jackett, NZBHydra2, StreamFusion Reborn and Stremio addons. A [compatible StreamFusion API](docs/pse/STREAMFUSION.en.md#catalogue-filters) also supports catalogue filters for resolution, codec and cache availability. |
| Stream on demand | Debrid services, Usenet or addons that provide streams. Alkodiques requires AllDebrid and a StreamFusion read key. |
| Download to disk | BitTorrent clients including Hydranos, Seedstrem, XDCC Grabscher, aMule and Soulseek via slskd |
| Use an external transfer service | Libnup for BitTorrent, Usenet and direct downloads |

**Optional indexing.** Remix can look for versions ahead of time without downloading files or unlocking links. You can pause searches and keep using the existing index. The playable-only filter relies on known sources.

**Audio tracks.** When French is your preferred language, Remix prioritises the main French dub. You can still select audio description and commentary in the player. Enable [RemuxDB](docs/user-guide.md#track-details-from-remuxdb) to prioritise tracks in your preferred languages. Requests send the IMDb ID, season and episode where applicable, and a random identifier that changes each time the server starts.

<a id="nav-compatible-apps"></a>
<a id="apps"></a>
<a id="applications"></a>

## Compatible apps

Enable access under **Console → Apps**. Each viewer can find their links under **Your account**. Features and presentation vary by player.

| Access | Apps and uses |
| --- | --- |
| Plex | Plex apps, Plexamp and Kodi with PM4K |
| Jellyfin and Emby | Infuse, Swiftfin, Findroid, Streamyfin and TV clients depending on the protocol. Emby for TV 2.x on Apple TV is unsupported. |
| Vela and Silo | Vela web player and Silo desktop, mobile and TV clients. In Silo, you can rename your profile, see its photo and browse an actor's filmography. Stopping an episode during its final credits can mark it as watched before the 90% threshold. [Household profiles, history, audio languages and live TV in Silo](docs/pse/SILO.fr.md) (in French) |
| Stremio and Nuvio | Personal HTTPS addon, version selection and two-way history and resume sync with Nuvio, Nuvio collections created from your genres, services and libraries |
| Subsonic and OpenSubsonic | Feishin, Symfonium, Supersonic, Naviamp and DSub |
| WebDAV | Infuse, VLC, Kodi and rclone |
| IPTV and local network | M3U, XMLTV, Xtream and DLNA |

[App compatibility and setup](docs/pse/FEATURES.en.md#compatible-apps)

<a id="screenshots"></a>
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

## Guides and troubleshooting

| Need | Guides |
| --- | --- |
| Installation, console and local media | [User guide](docs/pse/GUIDE.en.md) · [Setup assistant](docs/pse/SETUP.en.md) · [Folders and iBroadcast](docs/pse/GUIDE.en.md#local-media-and-ibroadcast) |
| Features, libraries, sharing and clients | [Detailed features](docs/pse/FEATURES.en.md) |
| Catalogue, search and priorities | [Catalogue](docs/pse/CATALOGUE.en.md) · [Release index](docs/pse/RELEASE_LIBRARY.en.md) · [Priorities](docs/pse/QUICK_SOURCES.en.md) |
| Catalogue enrichment | [StreamFusion](docs/pse/STREAMFUSION.en.md) · [SeerrCatalog](docs/pse/SEERRCATALOG.en.md) · [Pre](docs/pse/PRE.en.md) |
| Downloads and remote sources | [Libnup](docs/pse/LIBNUP.en.md) · [Torrent](docs/pse/TORRENT.en.md) · [Seedstrem](docs/pse/SEEDSTREM.en.md) · [XDCC](docs/pse/XDCC.en.md) · [FTP/SFTP](docs/pse/FTP.en.md) · [aMule/slskd](docs/pse/PEER.en.md) |
| Music, playlists and discovery | [Audio sources (FR)](docs/pse/AUDIO-SOURCES.fr.md) · [Playlists/AudioMuse](docs/pse/MUSIC-FLOWS.en.md) · [Digarr](docs/pse/DIGARR.en.md) · [Explore music](docs/pse/MUSIC-EXPLORE.en.md) · [Radios, Sonic and Subsonic portraits](docs/pse/SUBSONIC-RADIO-SONIC.en.md) |
| Audiobooks and requests | [Local/plugin libraries, ReadMeABook and Shelfmark](docs/pse/AUDIOBOOKS.en.md) |
| Subtitles | [SubSense (FR)](docs/pse/SUBSENSE.fr.md) · [Addic7ed](docs/pse/ADDIC7ED.en.md) · [SubMaker](docs/pse/SUBMAKER.en.md) |
| Network | [AllDebrid/MediaFlow/proxies](docs/alldebrid-mediaflow.md) |
| Anime and numbering | [Episode matching](docs/pse/ANIME.en.md) |
| French-language sources | [Alkodiques (FR)](docs/pse/ALKODIQUES.fr.md) · [RSS feeds](docs/pse/RSS.en.md) |
| Plex history | [Check and repair an import](docs/pse/plex-history-repair.md#english) |

When TMDB rejects a page beyond its pagination limit for a single day, Remix processes the available changes and continues syncing. The log shows the date and first unavailable page. Some titles may remain out of date.

<a id="nav-origin-and-license"></a>
<a id="origin-and-license"></a>

## Origin and contributions

Ether-Remix builds on [Ether](https://github.com/braedonsaunders/ether), the open-source media server by **Braedon Saunders**. Thanks to the Ether contributors and to [JukeBox](https://mdblist.com/lists/jukebox8786/) for the MDBList selections.

To contribute, open a PR against `main` and follow the [fork guidelines (FR)](docs/pse/FORK.fr.md). Tests and secret scanning are required.

Related projects and credits

- Inspiration · [Remux](https://github.com/lostb1t/remux) · [Eclipse](https://eclipsemusic.app/) · [Monochrome](https://monochrome.st/) · [Polyfin](https://github.com/moodiness/polyfin) · [Silo Server](https://github.com/Silo-Server/silo-server)
- Integrations · [Scrob](https://github.com/Aerya/scrob) · [XDCC Grabscher](https://github.com/CaptainEpix/xdcc-grabscher) (CaptainEpix)
- FTP / SFTP · [pkg/sftp](https://github.com/pkg/sftp) · [jlaffaye/ftp](https://github.com/jlaffaye/ftp)

This product uses the [TMDB](https://www.themoviedb.org/) API but is not endorsed or certified by TMDB.

[License](LICENSE) · [Legal information](LEGAL.md) · [Third-party notices](THIRD_PARTY_NOTICES.md)
