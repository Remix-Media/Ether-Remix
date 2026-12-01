# Explore music

Open **Content → Music → Explore music** to browse the public Deezer catalogue independently of your listening history.

- **Genres and trending** lists chart albums for all styles or one genre.
- **New releases** uses the provider’s release selection. When Deezer returns no albums, the page explicitly falls back to searching new-release playlists; their authors determine their contents.
- **Countries** shows albums from the supported country charts (France, World, US, UK, Belgium, Canada, Germany, Spain, Italy, Brazil, Netherlands, Nigeria). This describes where music is popular, not where artists originate.
- **Search** finds albums, including by artist name.
- **Surprise me** picks another genre randomly, without using your tastes. It is not a uniform sample of all music.

Results load in pages of 24. **Load more** appears only when Deezer provides another page. Album duplicates are removed from the display. Browsing is bounded to 1,008 entries per selection; charts may end much earlier. This is not an exhaustive catalogue. Results are cached for ten minutes.

Select a cover to preview its tracks, choose a viewer and create a personal playlist. Refresh playlists in Feishin, Plex/Plexamp or Jellyfin to find it. New-release playlist previews and saves are limited to the first 100 entries, with truncation clearly indicated. Saved copies do not follow source updates. Existing imports and schedules remain under **Playlists and access**.

Only catalogue references are saved; no audio is downloaded. Playback uses your configured audio sources. An album’s presence does not guarantee playback availability.

## Artist playback in Feishin

Playing an artist fetches album tracks before replacing the queue. Subsonic now reuses the artist/album cache shared with Plex and Jellyfin and coalesces identical concurrent requests. Complete embedded Deezer album tracks avoid a second request.

Public Deezer API calls share a process-wide pace, including imports and the explorer. Quota errors trigger a one-minute cooldown and an explicit error instead of automatic repeated requests. Other applications sharing the same public IP can still consume the quota. Closing Feishin’s waiting notification cancels the client request; retry after the pause.
