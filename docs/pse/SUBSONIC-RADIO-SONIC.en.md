# Internet radio and Sonic similarity in Subsonic clients

Connect Naviamp or another compatible client to Remix's HTTPS address with a viewer's music credentials from **Apps** or **Content > Music**. Select the generic **Subsonic/OpenSubsonic** connection, without Navidrome native authentication. Keep the client's TLS verification enabled.

## Radio stations

Clients can list, create, update and delete their stations through `getInternetRadioStations`, `createInternetRadioStation`, `updateInternetRadioStation` and `deleteInternetRadioStation` under `/rest/`, with or without `.view`. Existing XML/JSON responses and music authentication remain supported.

Stations have a name (up to 120 characters), an HTTP(S) stream URL and an optional HTTP(S) homepage. Embedded URL credentials and fragments are rejected. Stations persist across restarts, are limited to 200 per viewer and are isolated between viewers. Credentials for the same viewer share the same stations. Viewer deletion and merging follow the normal data lifecycle.

Remix stores URLs without fetching or proxying them. The client must reach the station and support its audio format. Internet stations are separate from generated similar-track radio.

## Optional AudioMuse and Sonic

Reuse the [AudioMuse configuration](MUSIC-FLOWS.en.md): `PSE_AUDIOMUSE_URL`, optional `PSE_AUDIOMUSE_TOKEN` and required `PSE_AUDIOMUSE_SERVER`. AudioMuse must have analysed local tracks from this Remix instance using their OpenSubsonic `tr-…` IDs. Remix does not trigger analysis, install a service or automatically download remote catalogue tracks.

The adapter provides:

- `getSonicSimilarTracks`: required `id`, `count` from 0 to 100 (default 10; higher values capped). Results are sorted by descending similarity, excluding the seed and duplicates. AudioMuse distances are normalized using its maximum distance from the seed: `1 - distance / max_distance`, in [0,1].
- `findSonicPath`: required `startSongId` and `endSongId`, `count` from 2 to 50 (default 25; 1 allowed when both endpoints are identical). The AudioMuse path retains its ordering and both endpoints. The first score is 1; subsequent scores are angular similarities to the previous track, computed from actual audio vectors. Incomplete paths, inaccessible tracks, duplicates and unusable vectors cause an error.

Responses contain a top-level Subsonic `sonicMatch` array with `entry` and `similarity`. Remote catalogue and iBroadcast tracks remain outside the current AudioMuse scope. IDs, artists and titles must match accessible local tracks. Permissions are checked again after remote requests.

The server advertises `sonicSimilarity` version 1 only after successful similarity **and** path probes for accessible local tracks. Discovery tries at most three seeds within a total three-second deadline; partially analysed libraries may therefore remain undetected. A failure leaves the extension absent without disabling normal browsing, lyrics or playback. Refresh capabilities or reconnect the client after fixing configuration or analysis.

Only AudioMuse read APIs `/api/similar_tracks`, `/api/max_distance` and `/api/find_path` are called. Business requests have a ten-second total deadline and a 4 MiB response limit; redirects are refused. Tokens, private URLs, internal errors and vectors are never returned to clients. Scores are not fabricated from genres or result rankings.

JSON/XML contracts, limits, rejection paths and viewer isolation are tested against a simulated AudioMuse service. Recommendation quality depends on actual AudioMuse analysis and library coverage. Native Navidrome smart playlist editing is separate and is not added by these endpoints.

References: [Sonic extension](https://opensubsonic.github.io/docs/extensions/sonicsimilarity/), [AudioMuse similarity](https://github.com/NeptuneHub/AudioMuse-AI/blob/main/app_ivf.py), [AudioMuse paths](https://github.com/NeptuneHub/AudioMuse-AI/blob/main/app_path.py).

## Portraits in Subsonic clients

Remix preserves artist `id`, `coverArt` and `artistImageUrl` fields. `getCoverArt` accepts both the portrait ID (`p-...`) and the artist ID (`ar-...`), used by clients including Naviamp. Both forms return the same portrait at the requested size. Missing, inaccessible or portraitless artists return HTTP 404; access is checked on every artist-ID lookup. No special client setting is required.
