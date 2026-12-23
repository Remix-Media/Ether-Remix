# Connect Seerr or SeerrNG to Remix

[Français](REQUESTS.fr.md) · [Existing SeerrCatalog integration](SEERRCATALOG.en.md)

Remix checks the index for approved requests and searches its providers for missing items. Typing in Seerr's TMDB search box does not submit a request. The connector is optional and disabled by default.

## Setup

1. Configure Remix sources and verify they respond. In Sources > Request management, enter the Seerr or SeerrNG base URL without /api/v1 and the server API key. Use a reachable service name or HTTPS. Redirects and loopback addresses are rejected.
2. Save and select Test. The key must allow reading users and requests. Enable Import requests, select Sync and refresh the monitor. Requests submitted in Seerr require no account mapping.
3. Request an indexed movie and a missing title. After approval, check the index label for the first and the search count for the second. The first available result creates a shared mixed library named "Demandes". Plex clients show separate movie and TV sections. Review library access, which defaults to all users.
4. To let Remix update global statuses, stop other writers, disable SeerrCatalog import and enable Report availability to Seerr or SeerrNG. Allow French subtitles separately if appropriate. Remix reads the request before and after each write. It never automatically downgrades a remote status.

## Search badges before a request

This option is for Seerr and SeerrNG instances using Plex. The scanner reads a technical view of the Remix index. Available movies and series can then show badges in search. Missing titles remain requestable. Typing in search never calls Remix indexers.

1. Verify that the scanner owner has a valid Plex token. Calculate the digest of the exact token sent by this instance locally. This Bash example hides input and keeps the value out of the command.

```bash
read -rs -p "Scanner Plex token " plex_token
printf '\n'
printf '%s' "$plex_token" | sha256sum
unset plex_token
```

2. Under Sources > Request management, enable import and enter the 64 hexadecimal characters without the trailing dash in "Remix index for Seerr and SeerrNG". Save and refresh until the monitor shows "Ready for Plex scan". It shows title and section counts. Clear the field to disable the view. Update the digest after token rotation.
3. In the Seerr media server settings, use the main Remix Plex host and port without an extra path. Use HTTPS on a trusted network because the scanner sends its Plex token in a header. Sync libraries, enable the "Index Remix" sections and run a full scan. Keep recently added scans enabled. Verify one known and one missing title in search. Separate 4K detection also depends on Seerr's 4K configuration.
4. If Seerr already uses Jellyfin, Emby or another Plex server, test separately before switching. The view provides neither playback nor Plex authentication. The connector does not switch your media server.

This option operates independently of PUBLISH. A library scan can change global availability even during SeerrCatalog import. Enable only if the entire index may be disclosed to that server. One digest is supported. Only Seerr and SeerrNG presenting the paired token see these sections. Scanning does not add titles to "Demandes". The equivalent variable is PSE_REQUESTS_PLEX_SHA256.

Remix initially processes up to 80 keys per batch, then follows the last observation index using a persistent cursor. Batches are separated by 500 ms, with a 15-second idle wait. Unchanged availability and metadata keep their original timestamp. Deferred checks revisit removals and expiry in batches of 20 starting after 24 hours. Recent scans do not clear stale remote badges. Review server reconciliation settings before cleanup.

Sections hold at most 50,000 titles. Sync libraries and enable new sections when the count increases. Both tested clients request at most 500 recent additions per section. Run a full catch-up scan if the monitor reports overflow. To roll back, disable the sections in Seerr, restore the previous server settings and clear the digest in Remix. Existing badges remain under Seerr's control.

## Modes and evidence

| Mode | Behavior |
| --- | --- |
| Remix alone or with SeerrCatalog | Leave the connector off. Existing collections remain independent. |
| Connector alone | Read requests, verify availability, populate the library and optionally publish. |
| Both | Merge by media type and TMDB ID in "Demandes". Existing collections remain accessible. SeerrCatalog import blocks native status writes. |

One recent positive record from an active source in pse_releases is enough. An empty scan, metadata or an imported status cannot confirm availability. UHD requires 4K evidence. Remix checks aired episodes of requested seasons separately. Ongoing or incomplete shows may stay partial. Unknown or future air dates cannot confirm an episode.

Outside the index, Remix checks cached references and uses its existing indexers. Defaults require two distinct releases of known quality with French audio or subtitles. One result triggers checks on days 1 and 3, then daily if still unique. French subtitles found by search keep audio checks active. Subtitle-only titles also appear in VOSTFR. An unknown indexed language does not count as French audio. Viewer playback policies still apply.

## Seerr and SeerrNG settings

Polling is sufficient. For faster updates, send POST /api/integrations/seerr/v1/events with Authorization: Bearer followed by the secret. Use polling if custom authorization is unavailable. The body is ignored and triggers are limited to one every 30 seconds.

SeerrNG can mark requests failed if dispatch has no receiver. Optionally set a dedicated DISPATCH key and configure the Remix host in Radarr and Sonarr settings with base paths /api/integrations/seerr/dispatch/radarr and /api/integrations/seerr/dispatch/sonarr respectively. Use the dedicated key, Remix profile and virtual root /requests. The client adds /api/v3. Test in isolation before changing any existing setup. The limited receiver records standard monitoring and seasons. It provides no files or Jellyfin scans. Sonarr needs a TVDB mapping. Review past failures before enabling ADOPT.

## Optional portal

Map each Remix ID to a unique remote ID using JSON such as {"7":{"Remote":12}} for Seerr. For SeerrNG, enable NG and use {"7":{"Remote":12,"Key":"sngc_EXAMPLE"}} with a private personal key scoped for request and discover. Enable CREATE for submissions from /ether/me. Check permissions, quotas and 4K rights on the remote server. Personal tracking is owner-filtered. Restricted profiles cannot access this workflow.

## Docker Compose

Merge into the existing service. Console overrides take precedence. Keep secrets outside version control.

```yaml
environment:
  PSE_REQUESTS_ON: "on"
  PSE_REQUESTS_URL: "http://seerr:5055"
  PSE_REQUESTS_KEY: "${SEERR_API_KEY}"
  PSE_REQUESTS_PUBLISH: "off"
```

Prefix all names with PSE_REQUESTS_. Toggles default to off.

| Suffixes | Effect |
| --- | --- |
| ON, URL, KEY | Import, base address and server key |
| MINUTES, BATCH | Poll every 5 minutes, up to 5 searches per cycle |
| MIN, PROVIDERS, HOURS | Outside the index, 2 releases, 1 provider and a 24-hour retry interval |
| APPROVED, ADOPT, KEEP | Active only, include failed, keep missing requests |
| PUBLISH, VOST, NOTIFY | Write statuses, accept French subtitles, notify through title.available |
| NG, LINKS, CREATE | Require personal key, map accounts, allow submissions |
| HOOK, DISPATCH | Separate secrets of at least 32 characters, distinct from the server key |

## Migration and rollback

Back up settings and use a SQLite-aware backup tool. Leave publishing off, enable both imports and compare results. Run Preview migration, review exceptions and select Import compatible confirmations. Only unambiguous standard movies without native confirmation qualify. Review series and 4K separately. Streams are not transferred. Verify playback independently of imported sources before switching.

To roll back, turn off publishing and select Undo migration before changing keys or thresholds. Disable the connector, remove optional dispatch settings and re-enable historical import. Existing data remains. Managed collections are disabled and the library may remain empty. Review already published statuses in Seerr.

## FAQ

- Empty list? Check connectivity, permissions, approval and last sync. Inconsistent pagination stops a sync. HTTP 429 delays the next attempt.
- Waiting for a search? Budgets, active playback and release dates can defer it. Manual retries still consult the index.
- Does availability guarantee playback? No. Check source, language, playback client and rights. A standalone NZB is not a video stream.
- Why did my list change after key rotation? URL, key and confidence settings scope the history. Resync the requests. Each collection holds up to 5,000 titles.
