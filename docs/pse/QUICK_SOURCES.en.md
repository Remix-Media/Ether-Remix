# Limit debrid usage, or even prefer BitTorrent/Usenet download & streaming

[Remix guide](GUIDE.en.md) · [Français](QUICK_SOURCES.fr.md)

Under **Remix → Playback → Priorities**, enable **Quick setup**, which is off by default. Select one or more sources, then order them freely with **↑ / ↓** or drag and drop: every source can be moved, checked or not, and a checked source keeps the position it is in. Checked sources are tried from top to bottom. Click **Save**. The selection, full order and Seedstrem instance survive restarts. Turning quick setup off restores advanced behavior without deleting its settings.

| Source | Existing configuration |
| --- | --- |
| StreamFusion Reborn — Alkodiques only | The Alkodiques (StreamFusion API) source or, failing that, PostgreSQL under Sources → StreamFusion Reborn, and an enabled AllDebrid account. Only verified `sfr-alko:` files: no ordinary torrents, magnets or cache discovery. |
| Usenet | Enabled NNTP providers and Usenet indexers. |
| BitTorrent — Ether-Remix remote client | Native torrent client and BitTorrent indexers. Shared directories, path mappings, quotas and download limits still apply. |
| Torrents via debrid | Enabled debrid provider and BitTorrent indexers; the StreamFusion Reborn API search is queried here too (never through the native BitTorrent client: its magnets carry no tracker). |
| Stremio addons | Enabled addons except the reserved Seedstrem instance. |
| BitTorrent — Seedstrem | Explicitly select the installed instance from the Stremio addons. Playback links remain HTTP and use Seedstrem’s remote client. |

Unconfigured sources display a link to their settings. “Configured” describes saved settings, not a network check or an availability guarantee. No account, indexer or PostgreSQL permission is created automatically. For Usenet, also configure indexers under Sources → Indexers.

## Ordering and fallback

Movies, show episodes and anime follow the same order. Remix searches the first source, applies language, quality, identity and compatibility filters, then tries its usable releases. Quality fallbacks below profile requirements do not replace a matching release from the next source. Empty results, rejected candidates, unavailable clients and playback failures allow the next source to run.

New profiles query Stremio addons only when that step is selected. Legacy quick setups keep automatic addon fallback until you change the selection. This step excludes the instance reserved for Seedstrem.

Both torrent steps share one search. A debrid failure still allows the BitTorrent client to play the same release. Indexed references, version choices and pins cannot override the selected order. Advanced priorities remain saved.

New profiles require explicit permission to queue a torrent during playback. Client permissions still apply. An accepted queue request stops fallback. Seedstrem keeps its own rules. Browsing and indexing never start Seedstrem downloads.

Local media and music retain their usual paths. XDCC, FTP and IPTV are not additional quick-setup stages. Turn quick setup off for these sources and advanced preferences.

In History, quick-setup background searches are identified as warm-ups, with the viewer, device and request quality limits. History uses the same bounded persistence queue as advanced mode, including when the request is cancelled.

## Rolling back

Back up the data directory with the server stopped before upgrading. To roll back to a version without profiles, restore its compatible backup before restarting. Older versions ignore passive mode, explicit steps and queue consent. Review download permissions and automatic searches before reopening access.
