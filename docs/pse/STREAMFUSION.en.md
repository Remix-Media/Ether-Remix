# Self-hosted StreamFusion Reborn

## Connecting the torrent API

1. In StreamFusion Reborn 1.15.6 or later, enable torrent reading under API keys, choose the languages to share and copy the dedicated read key. Enable private or unknown sources only if needed.
2. In Remix, open **Sources → StreamFusion Reborn**. Enable the source, enter the complete API base URL, such as `http://stream-fusion:8080/api/torrents/v1` on a shared private Docker network, and paste the read key. Use HTTPS for remote access.
3. Keep the optional private and unknown categories disabled unless you have enabled the corresponding permissions in StreamFusion.

Remix keeps one summary per title and retrieves release candidates directly at playback. Your providers still check the selected file. The default sync interval is three hours, with a minimum of 30 minutes.

## Catalogue filters

Remix checks for `filtres_titres: true` in `GET /etat` at sync time. A compatible API returns the number of distinct releases satisfying all active playback criteria, alongside the original totals. The language counts used for other lists remain unchanged.

For example, with `lang=fr,multi;min=1080;cached=1` and a threshold of two, both releases must be French or MULTi, at least 1080p and cached. The same release reported by two indexers counts once. The API also supports a maximum height and the H.264, HEVC and AV1 codecs. An unknown value cannot satisfy the corresponding filter.

With `lang=fr,multi` alone, one FR release and one distinct MULTi release meet a threshold of two. One release tagged with both languages counts once. With an older API, Remix uses the larger of the two language counts to avoid counting the same release twice. A title with one FR release and one separate MULTi release can therefore disappear after migration.

Filtered counts apply to simple mode. When you switch to quality profiles, Remix stops requesting and using simple filter counts. Language totals alone cannot verify profile rules. In simple mode, if you allow titles below the threshold, a single qualifying release triggers the same playback warning as other sources.

After changing a filter, allow one sync cycle for the new counts. With `cached=1`, Remix refreshes the counts at each cycle, even when the catalogue revision has not changed. Once a count expires, Remix stops using it until it is refreshed. Titles without another qualifying source may temporarily disappear.

**Before switching from PostgreSQL**, check that the API advertises filtered counts if you combine multiple languages or use resolution, codec or cache filters. Earlier APIs still support language counts and live searches. With stricter filters, a StreamFusion-only title can disappear from the playable catalogue after migration. Remix removes legacy `sfr-db` entries in batches after a successful sync.

See the [French guide](STREAMFUSION.fr.md) for the legacy PostgreSQL configuration and the separate Alkodiques source.
