# Remix-Media et Docker

Existing installations may keep `ghcr.io/aerya/ether-remix:latest`. The [compatibility mirror](https://github.com/Aerya/remix-docker-mirror) copies releases from `ghcr.io/remix-media/ether-remix:latest` approximately every 30 minutes, subject to GitHub Actions scheduling. It also supports manual dispatch. Historical versions remain at their old address.

To switch voluntarily, change only the `image:` line in Dockge-Enhanced to `ghcr.io/remix-media/ether-remix:latest`, pull the image and recreate the container. Keep all volumes, environment variables, ports and paths unchanged; no reinstallation or data deletion is required.

GitHub redirects old repository URLs, but GHCR does not redirect images. The mirror copies amd64 and arm64 manifests without rebuilding. A mirror outage delays updates at the historical address without removing the existing image.

## Migrate from Ether

1. Back up Ether, stop its container, then copy the entire `/config` volume (database and configuration files).
2. In Dockge-Enhanced, replace the Ether image with `ghcr.io/remix-media/ether-remix:latest`, retaining volumes, variables, ports and paths.
3. Start Remix and let migrations finish. Existing configuration, including manually configured IPTV channels, is retained; a fresh installation is unnecessary.

Plugin migrations handle the different version numbers used by Ether and Remix: existing columns are preserved and Remix settings are added. This fixes `duplicate column name: failure_json` during startup or restoration of an Ether backup. Do not delete the database or manually edit `schema_migrations`.

A Remix-owned migration also checks `collections_members.origins_json`, even when Ether has already recorded the collection migration numbers. If missing, the column is added automatically and build hashes are invalidated to allow a normal rebuild. Members, ordering, access flags and collection settings are preserved. Already compatible collections are unchanged. Unknown local provenance remains protected until the rebuild.

Personalization build failures now identify the failing stage, elapsed time and timeout budget. A personalization timeout still requires separate diagnosis using these logs; the schema repair does not guarantee its resolution.

Pages imported from Ether 0.3.32 adapt `picked-by-ether` rows to Remix sources so Jukebox creation and page saves can proceed. Standard rows recover their source; manually added automatic slots use the personalized Top 10. Row IDs, visibility settings and viewer overrides are preserved. Reading a page does not rewrite its stored document.

Trend lists used by personalization respect the per-source timeout (10 seconds by default). A failed list is skipped until the next rebuild, even when several rows request different window sizes. Local candidates remain usable. The `personalize: catalogue list timed out` message identifies the affected list; other timeout causes still need diagnosis.

To return to Ether, stop Remix and restore the complete pre-migration copy before restoring the matching Ether image. Do not run Ether against the database already migrated by Remix.
