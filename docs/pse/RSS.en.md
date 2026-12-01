# RSS discovery catalogues

Open **RSS catalogues** and select **Create**. Each named catalogue combines multiple feeds and destinations. Defaults are hourly refresh, 100 posters and newest RSS publication first.

1. Choose any display name, such as “Latest releases”.
2. Enter complete feed URLs and optional labels. Site authentication parameters are preserved.
3. Choose Movies, TV Shows or both. Works are deduplicated across feeds.
4. Enable **Home**, **Movies — Recommendations** and/or **TV Shows — Recommendations**. Enter separate movie and TV library names to publish dedicated libraries. Both can use the same feeds, each showing only its own media type.
5. Set the poster limit and refresh frequency, then **Save**. Rows are offered at the top once; reorder or remove them in **Recommendations**. Refreshes preserve your placement.

The page scrolls independently of the console. **Test RSS feeds**, **Save** and **Close** remain accessible in the bottom action bar, even with multiple sources.

Before saving, choose **Test feed** below one URL or **Test RSS feeds** for every source. Each feed has its own result: access/format errors, the number of identified preview titles, title examples and warnings. Testing examines up to 20 releases per feed; an empty result does not mean the feed is unreachable. It creates no catalogue or library and downloads no media or NZB/torrent file. Saved URLs can be tested without entering them again. Editing the form clears outdated results.

Renaming keeps library IDs. Clearing a library name or disabling the catalogue hides its managed library; reactivation retains the ID. Deleting the catalogue hides its managed libraries and removes its managed rows without deleting media. Library visibility can also be administered in Libraries. Managed catalogues do not appear in client collection grids and do not require the collection editor. The RSS source remains available there for advanced use.

## Discovery and playback

RSS identifies works. Newznab/Torznab TMDB, IMDb and TVDB identifiers take priority; otherwise Remix tries the title and year parsed from the release name. Unmatched entries are reported and skipped. Movies without identifiers or a year are skipped to avoid uncertain matches. Complex anime numbering still follows the usual identity safeguards.

Playback searches your enabled Remix sources according to your settings. A Usenet feed does not require Usenet playback. Recognised NZB links, torrent files and magnets are additional candidates, checked for identity, episode, language and quality before reuse. Details-page links are not treated as NZB downloads. Season packs are checked again against the requested episode. Disabling or removing the source prevents reuse of its retained references.

An announcement does not guarantee a complete NZB, an available torrent or a debrid cache hit. Preview and refresh only fetch the RSS and metadata, never media, NZBs or torrents. Preview does not retain playback links.

## Formats, limits and privacy

- RSS 2.0, including Newznab and Torznab extensions. HTML pages, Atom feeds and JSON APIs are not supported by this feature.
- Up to 25 sources per collection; 100 releases per feed and refresh by default, 20 in previews. Membership reflects the current feed window, not unlimited history.
- Feed publication dates determine ordering, rather than movie release dates. Feed order is the fallback when dates are absent.
- A feed failure preserves the last complete successful catalogue. A valid empty feed can clear its selection.
- URLs are encrypted in the database and are not displayed in plain text after saving. Enter a replacement URL to change it. Requests follow Remix indexer egress rules.
- The collection and row use existing Remix mechanisms. Presentation and effective ordering depend on the Plex, Jellyfin, Emby or other app; clients do not all render custom rows identically.

## Compatible APIs

Open **Remix → RSS catalogues** or **Library → RSS catalogues**, in simple or expert mode. Both entries open the same catalogues.

A Newznab/Torznab API can serve as a feed: paste its complete search URL with its parameters and API key, provided it returns RSS 2.0 XML. No site-specific adapter is needed. JSON, HTML or an API error is not a compatible feed. Use **Test feed** before saving.

For a source that requires VPN routing, configure the Gluetun proxy under **System → General → How Ether reaches the internet** (`/ether/server`), enable **Send sources through a proxy** and select **Indexers and built-in sites** before testing or refreshing. The AllDebrid MediaFlow relay does not automatically cover RSS feeds.
