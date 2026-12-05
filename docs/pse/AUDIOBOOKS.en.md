# Audiobooks

Install a catalogue plugin declaring the `audiobook` media class, such as [French Ether Books](https://github.com/Remix-Media/ether-plugin-books). Select French in its settings and sync. Catalogue entries and playable sources are separate: an entry does not guarantee availability.

The plugin library stays separate from movies and music. Enable Plex and/or Jellyfin/Emby in its presentation settings. Existing explicit opt-outs remain respected and must be changed manually.

Plex exposes books as albums and files as ordered tracks. A single-file book receives one playable track. Jellyfin retains the `audiobooks` collection and `AudioBook` book type; part presentation follows the plugin declaration.

Books and spoken tracks retain server-side resume support, subject to client progress reports. Embedded M4B chapters and application-specific features are not guaranteed. Automated tests cover library presentation, single-file tracks, multipart tracks and resume policy; actual client playback still requires verification after installation. No plugin is installed and no book downloaded automatically.

## Local folders

In Sources > Local files, add a container-mounted folder and select "Audiobooks". Use one subdirectory per book; audio files in that directory become its parts. Each file directly in the root becomes an individual book. M4B, MP3 and other scanner-supported audio formats are accepted. Disc/track tags set the order when available; otherwise filenames use natural ordering (2 before 10).

Remix creates a managed content library separate from music. It also appears in the plugin list; manage its contents through the local source. Titles use tags or filenames, without automatic Audible matching. Progress is per file and viewer. An M4B stays a single file; embedded chapters depend on the client and media probing.

Folder sharing is checked for visibility and every file open. Changed files require a rescan. Missing mounts retain catalogue entries; removing the source removes its catalogue, never the files on disk. Moving or renaming files changes their identity; tag-only changes preserve progress keys.
