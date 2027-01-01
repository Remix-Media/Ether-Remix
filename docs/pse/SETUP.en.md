# Remix setup assistant

## Remix start page

Open **Remix → Start** at `/ether/remix/accueil`. This assistant is in **beta** in the regular image. [Share feedback on GitHub](https://github.com/Remix-Media/Ether-Remix/issues/new) with your goal, step, expected result and what you saw. Remove private addresses, credentials, keys and manifest links from text and screenshots.

1. **My content**. Select movies, shows, anime, music, audiobooks or live TV. Remix does not include media subscriptions.
2. **My habits**. Combine streaming, downloads and existing files separately for each medium. For example, stream films and keep albums on a NAS. "Help me decide" fills empty rows. Live TV has its own path.
3. **My access**. In guided mode, follow the advice for each goal. Choose which recognised connections to reuse. Detection covers a subset of enabled providers and settings. With TorBox alone, add a search source. For shared files, check the host path and Docker mount. Use "Manage requests" for [Seerr or SeerrNG](REQUESTS.en.md). Expert mode opens the full directory. Choices outside your goals are kept and excluded from the guided plan.
4. **Preferences**. Select players, check audio and subtitle languages separately and keep current libraries or review templates.
5. **Connections**. Read the guide and choose "Configure". Save each change in its separate editor tab. Return to the assistant and mark your checks manually. An enabled source may still fail during playback. Expert guidance and advanced options in editors opened from the assistant leave the main menu mode unchanged.
6. **First test**. Try playback on your device, revisit unresolved items and print the report if needed. The questionnaire grants no permissions and starts no transfers.

Answers and checks are saved in this browser by server name and administrator account. Keep the tab open if storage is unavailable. Checkmarks record past tests. Using "Configure" to reopen an editor resets the corresponding check. After a change elsewhere, revisit that item from "First test". "Start over" clears the local plan and leaves settings saved in other editors intact.

## Classic assistant

Use **Other options** for the classic assistant and its preview and confirmation of bulk changes. Existing `/ether/remix/assistant?step=…` links still work. The following sections describe that flow and its API.

Old Docker `beta` images remain snapshots. To keep updating a former BETA instance, switch to `ghcr.io/remix-media/ether-remix:latest` in Dockge-Enhanced, preserving volumes after a cold backup of `/config`. Never let two instances write to the same database.

## Journey

1. **Content**: movies, shows, anime and music guide suggestions. Deselecting content does not delete or hide existing libraries.
2. **Languages and availability**: distinguish the French catalogue, release tags, playback rules and subtitles. Original-audio sections and SubMaker link to their existing editors; they are not created automatically.
3. **Discovery**: catalogue, JukeBox, Stremio/Xperience catalogues, SeerrCatalog, StreamFusion Reborn, RSS Catalog and pre announcements; music also offers scheduled playlists, AudioMuse and Digarr. Discovering a title does not guarantee playback.
4. **Usage**: on-demand playback, downloads and existing files can coexist. Selecting an intent never enables download permissions.
5. **Connections**: relevant providers with requirements and limitations. Configuration and tests open in another tab. Secrets stay in existing editors; opening a link is not a successful connection test.
6. **Libraries and home**: Plex/Plexamp, Jellyfin/Infuse, Emby, Stremio, Nuvio, Subsonic and other app intentions, recommendations and latest-item exclusions, existing JukeBox and theme-library editors. Those editors save independently and immediately. Theme libraries remain shared across protocols; selecting a client does not create client-specific visibility.
7. **Posters**: existing providers, navigation cards and cache duration. Collection artwork remains a separate workstream; no new style is generated automatically.
8. **Review and apply**: compare global values, read warnings and confirm the batch. Connections, collections and changes already saved in other editors are outside this batch.

Non-sensitive intentions are stored in this browser. Unapplied global changes and the last batch’s undo data live only in the component session; reloading loses them. Undo prepares another preview that must be confirmed. Diagnostics and a real playback test remain necessary.

## Identified overlaps

| Options | Actual relationship |
|---|---|
| Languages and quality / Playback → Quality | Two entries to one editor, not separate settings. |
| French catalogue / availability | Cumulative filters. French theatrical release and French audio differ. |
| Profiles / simple criteria | Profiles replace simple criteria; minimum release counts remain. Player audio preferences still apply. |
| Global / type / library / collection rules | Different scopes; inspect replacement mode before treating local rules as global. |
| Original audio, subtitles and mandatory French audio | SubMaker cannot make an audio-rejected release eligible. Pending translations are not available yet. |
| PRE / playable catalogue | An announcement stays indexed. It cannot confirm cache or file availability. |
| Pre RSS / RSS Catalog addon | Release announcements versus discovery lists; not interchangeable. |
| SeerrCatalog / Seerr connection and sharing | Separate roles, not necessarily duplicates. |
| Quick order / advanced priorities | Quick order covers selected video sources, not every local or music playback path. |

## Shared API and delivered scope

Authenticated `GET /ether/api/pse/setup`, `POST /ether/api/pse/setup/preview` and `POST /ether/api/pse/setup/apply` read public state, preview and apply a validated batch. Clients send `revision`, `values`, then the preview’s `plan`. Stale revisions or different plans cause a conflict without writes. A `null` value restores environment inheritance; unrelated settings are preserved.

Only these settings are accepted: `PSE_FRENCH`, `PSE_FRENCH_RELEASES`, `PSE_PLAYABLE`, `PSE_PLAYABLE_MIN`, `PSE_PLAYABLE_SINGLE`, `PSE_PLAYABLE_PENDING`, `PSE_INDEXER`, `PSE_INDEXER_PASSIVE`, `PSE_PREDB`, `PSE_LIBRARY_SORT`, `PSE_POSTER_REFRESH_HOURS`. No secrets, manifests, networking, provider activation or download permissions.

This is groundwork for future MCP tools. No Claude, ChatGPT or Codex connector is shipped here. Dedicated permissions, secrets management, durable drafts, library planning and per-content/client rules remain to be designed. AI account and plan requirements must be checked during that integration.

## Recent integrations

Music discovery includes scheduled playlists, AudioMuse (an optional external service with analysed local tracks) and Digarr (an external service with a personal read-only token per viewer). None supplies audio merely by being selected. StreamFusion Reborn is read live through its torrents API; playback still needs configured sources.

The client step includes Plex/Plexamp, Jellyfin/Infuse, Emby, Stremio, Nuvio, Subsonic and other supported apps. Stremio uses a personal HTTPS link with catalogues or files only, display settings and version counts per quality. Existing installed links do not change automatically. Link Nuvio from the viewer profile under **Sign-in & devices → Access & devices → Connect apps → Nuvio**, then turn on “Playback”, “Catalogues” or both; resume and watch history sync separately from add-ons used as sources. Latest movie/show exclusions remain in their Jellyfin/Emby editor. Some advanced editors require **Expert** mode.

## Choosing how to index releases

Under **Remix → Start → Preferences**, this choice appears for online video and video downloads. Existing files, music and audiobooks have their own paths. The wizard keeps choices per use in your browser. Indexing settings apply to the entire server.

1. Choose **Count catalogue titles**. Remix reads the local browsable catalogue before library filters and the retained Alkodiques references. Each title counts once. Anime may also appear under movies or shows. A show with one referenced episode may be incomplete. Missing regular episodes count only where the local inventory is reliable. Unknown coverage is neither zero nor 100%.
2. When unsure, choose **Imports only**. Alkodiques imports references using the StreamFusion Reborn read key. Playing those links requires AllDebrid. PRE announcements identify releases without providing files. A debrid subscription alone still needs a compatible search source at playback.
3. Choose **Fill gaps** to check PRE and Alkodiques, saved RSS results and finally permitted Prowlarr indexers. Monitoring stops after two different names. A file request continues if it only has announcements. 4K requests require UHD results. Show indexing can start with the first episode.
4. Select **Open indexing settings**, then **Prepare settings** in the new tab. The passive proposal also turns off automatic title search. The staged proposal starts with an empty selection. Check each permitted indexer, content types, pace and exclusions before saving. Anime shares the movie and show categories. Library profiles and transfer permissions stay unchanged.
5. Return to the wizard to read the saved status. Review **Statistics → Searches** and counters before testing. Playback, explicit tests and third-party services can make their own calls. Configure playback priorities, fallbacks and download permissions separately.

## Prowlarr quotas

Under **Sources → Indexers**, sync Prowlarr again to import each indexer's declared limits. A test or a real search can consume quota. Sync reads the configuration.

- Searches and RSS polling share a rolling 1 h or 24 h window. Grabs retrieve the torrent or NZB and have a separate counter. Local Remix limits still apply per UTC day. Unlimited local settings cannot remove provider limits. Remix cannot see other apps' consumption.
- Background work gets at most 5% of the stricter limit, rounded down. With 200 queries per day this allows at most 10. With 10 per hour it allows none. Unknown search limits or windows block background work. The daily indexing cap still applies without multiplying hourly limits.
- In staged mode, an empty selection or `__none__` keeps local stages active without searching or polling Prowlarr. Reading retained RSS results is local. Polling configured feeds is separate. A collection feed pointing to the same Prowlarr indexer shares its quotas and cooldowns, including when retrieving an NZB. Classic search can use addons linked to your accounts.
- HTTP 429 triggers a pause. Music searches share the counters and use active Torznab sources only. A failure cannot launch a global Prowlarr search.

## Passive indexing

Enable "Passive indexing without debrid" in the wizard or under Indexing (`PSE_INDEXER_PASSIVE=on`, off by default). This pauses automatic per-title searches, availability probes and polling of regular indexers. Turning it off restores the previous preferences. Existing indexed data is preserved.

- Configured StreamFusion, Alkodiques and public or private PRE imports (RSS or API) continue. An announcement alone provides no playable link. The discovery RSS catalog remains separate.
- Under Sources > Indexers, choose "Add AIOSources". In Connections > Torznab on the instance, create access without debrid cache checks. Paste the key and full URL ending in `/public/torznab/api` or `/torznab/{id}/api` separately. Enable new release monitoring and include this connection. Passive polls read only the first page, so busy catalogs may miss releases. Existing generic Torznab connections stay excluded from passive polling.
- Remix can reuse its own cached results. It does not read the Prowlarr database directly. Prowlarr or Jackett searches can contact trackers even without keywords.
- The Stremio tab links to [StremioFR](https://stremiofr.me/) to help choose an instance. A Stremio manifest and a Torznab connection serve different purposes. Reserve addons using debrid credentials for playback.

Playback and explicit tests may make requests. External services control their own background activity. Check their settings and use trusted feeds only.

## Setting up sources

1. In Sources, add your connections: "Where to look" (Stremio, Alkodiques, StreamFusion Reborn, indexers) and "Who plays" (debrid, Usenet).
2. Choose imports and indexing mode in Indexing.
3. Choose a profile in Playback > Priorities, adjust the order and save.

"Alkodiques, Usenet, torrents, BitTorrent" tries Alkodiques, Usenet, torrents (StreamFusion Reborn and indexers, played by your debrid), the BitTorrent client and finally Seedstrem. "No debrid" keeps Usenet, the client and Seedstrem. "Alkodiques then torrents" uses Alkodiques, then torrents played by your debrid. "Stremio only" uses addons excluding the selected Seedstrem instance. Each addon controls its own requests.

Profiles require explicit permission to queue downloads on the BitTorrent client. An accepted queue request stops fallback. Existing quick setups keep their Stremio fallback until the selection changes. Turn off quick setup to return to advanced priorities.
