# RSS discovery catalogues

In **Collections**, **RSS feeds** starts a mixed collection, sorted by source order (latest RSS publication dates first), refreshed hourly and limited to 100 posters. You can also add an **RSS feeds** source to an existing collection.

1. Choose any display name, such as “New on my sites”.
2. Enter the complete feed URL, including authentication parameters supplied by the site. An optional feed name identifies the source in the console.
3. Add more RSS sources to combine sites. Each film or series appears once, with multiple releases or episodes associated with it.
4. Select movies, shows or mixed content, the poster limit and refresh schedule. RSS refreshes run in the background, no more frequently than hourly.
5. Under **Used on**, enable **Show this RSS collection on Home**, then publish. Its row is offered at the top once. Move or remove it in **Recommendations**; later refreshes respect your choices.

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
