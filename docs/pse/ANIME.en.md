# Anime metadata and episode mappings

In **Content → Anime**, "Detailed episode mappings" enables explicit Anime-Lists rules. It is off by default (`PSE_ANIME_EPISODE_MAPPINGS=off`). Expert mode accepts a show TMDB ID, season and episode to inspect supplementary IDs without searching releases or downloading media.

## Existing functionality

Ether already uses Fribb, Anime-Lists and anime-offline-database for AniDB, AniList, MyAnimeList and Kitsu IDs, alternative titles, offsets and cours. Summaries, artwork and translations remain supplied by the configured catalogue. Language and quality profiles, source budgets and playable-only mode still apply.

## Detailed rules

The existing XML download now retains explicit episode lists. The engine distinguishes TMDB, TVDB and AniDB coordinates, handles finite ranges and explicit pairs, and checks uniqueness in both directions. Canonical IDs and playback histories stay unchanged. Ambiguous, merged or split episodes do not yield usable mappings. AniDB specials are never converted into ordinary episodes: numeric addon contracts cannot represent S/C/T/O prefixes.

Mappings feed Stremio addon IDs and the coordinate conversion used by the Newznab/Torznab engine (Prowlarr, Jackett, NZBHydra2). They add no source or search budget. Explicit conversion can also apply to episode one while enabled. Without detailed rules for the requested season, existing Ether behavior remains. Within a covered season, missing or ambiguous episodes do not fall back to guessed offsets.

## Cache and privacy

The shared cache retains its 24-hour lifetime, deduplicated downloads, 90-second timeout, bounded response size and one-hour retry backoff. Usable cached data remains available when a provider fails. Downloads follow Ether metadata routing and network protections. No direct AniDB or AniList API requests, extra keys or containers are required.

Opening the section performs no download. Diagnostics can load or refresh expired data. Older disk caches remain readable and gain detailed rules on normal expiry; enabling does not reindex the catalogue. The counter shows XML entries loaded in memory, not a match success rate. Disabling immediately restores the existing path while preserving the shared cache.

## Sources and limitations

- [Anime-Lists](https://github.com/Anime-Lists/anime-lists): community rules consumed at runtime; the dataset is not redistributed with Remix. Catalogue errors and delays remain possible.
- [Fribb](https://github.com/Fribb/anime-lists) and [anime-offline-database](https://github.com/manami-project/anime-offline-database): existing ID/title sources. The manami repository is archived; this change does not replace historical sources.
- [HAMA](https://github.com/ZeroQI/Hama.bundle) and [Absolute Series Scanner](https://github.com/ZeroQI/Absolute-Series-Scanner): studied for conventions; no Plex agent, Python scanner or copied project code is installed.
- [AniDB](https://anidb.net/) and [AniList](https://docs.anilist.co/): no new API integration or quota use.

Metadata describes a work, mappings identify an episode, and sources determine availability. A positive diagnostic never guarantees playback. OVA, associated movies and aliases continue to depend on existing identification; no arbitrary merging is added.

## Reproducible validation

Unit tests cover distinct coordinates, ranges, pairs, ambiguity, specials, disk cache and disabled behavior. The optional real XML audit runs with `REMIX_ANIME_XML_AUDIT=/path/anime-list-full.xml go test ./internal/animemap -run TestPSERealAnimeLists -v`. It examines One Piece, Naruto, Shippuden, Bleach, Dragon Ball, Pokémon, Conan, Attack on Titan and Monogatari. It checks dataset contents, not file playback or every remote catalogue's accuracy. Existing engine tests remain necessary for aliases, languages, priorities and quotas.

Actual interface: options and One Piece diagnostic in an isolated validation instance.

![Options](../assets/screenshots/anime-options.jpg)

![One Piece](../assets/screenshots/anime-mappings.jpg)
