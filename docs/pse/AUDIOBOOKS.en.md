# Audiobooks

Install a catalogue plugin declaring the `audiobook` media class, such as [French Ether Books](https://github.com/Remix-Media/ether-plugin-books). Select French in its settings and sync. Catalogue entries and playable sources are separate: an entry does not guarantee availability.

The plugin library stays separate from movies and music. Enable Plex and/or Jellyfin/Emby in its presentation settings. Existing explicit opt-outs remain respected and must be changed manually.

Plex exposes books as albums and files as ordered tracks. A single-file book receives one playable track. Jellyfin retains the `audiobooks` collection and `AudioBook` book type; part presentation follows the plugin declaration.

Books and spoken tracks retain server-side resume support, subject to client progress reports. Embedded M4B chapters and application-specific features are not guaranteed. Automated tests cover library presentation, single-file tracks, multipart tracks and resume policy; actual client playback still requires verification after installation. No plugin is installed and no book downloaded automatically.
