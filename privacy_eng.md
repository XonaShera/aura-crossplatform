**🌐 English | [Русская версия](PRIVACY.md)**

# Aura Crossplatform Privacy Policy

Aura Crossplatform is an unofficial Go client for Navidrome/Subsonic. The project has no advertising, analytics, telemetry, or developer-operated server that collects user data.

## Data stored locally

The application stores data only on your device:

- `config.json` — interface and playback settings, server addresses and names, usernames, queue, listening history, and integration settings;
- `secrets.json` — server passwords/API keys, Last.fm and Gemini API keys, File Browser (Navidrome) password, and custom server HTTP headers;
- cached covers and lyrics, downloaded tracks, local history, and logs.

On Linux these files live under `~/.config/aura`, `~/.local/share/aura`, and `~/.cache/aura`. On Windows they live under `%AppData%\aura` and `%LocalAppData%\aura` in your user profile. The application does not send the contents of these files to the developer.

## Network requests

Aura Crossplatform contacts only the services required for the features you choose to use:

- **Your Navidrome/Subsonic server.** The main traffic — connecting, library browsing, search, covers, streams, playlists, favorites, queue, scrobble requests, and downloads — goes directly to the server you configure. Your login, password, and headers are sent only to that server.
- **LRCLIB (`lrclib.net`).** When lyrics are requested, the track title, artist, album, and duration are sent.
- **Discord.** Rich Presence is sent locally over IPC to the running Discord client (a Unix socket on Linux or a named pipe on Windows). The application does not send data to Discord servers directly. Rich Presence can be disabled in the settings or with `"discord_enabled": false`.
- **Last.fm (`ws.audioscrobbler.com`).** If you connect a Last.fm account, the application requests profile information by username to display statistics. The Last.fm API key is stored locally.
- **Google Gemini.** If you save an API key and start translating song lyrics, the title, artist, and lyrics are sent to the Google Generative Language API. The key is stored locally; no requests are made to Google unless you translate lyrics.
- **File Browser / Navidrome.** If saving lyrics to the server is enabled, synchronized lyrics and sign-in details are sent to the File Browser address you configure.
- **GitHub Releases API.** On every Windows launch, the app requests the public release API of `github.com/noanGit/aura-crossplatform` to check for a newer version. The request contains no personal data beyond standard network information (IP address and a User-Agent containing the app version).
- **Demo server.** `demo.navidrome.org` is used only if you explicitly press the demo server button.

Third-party services (Navidrome, LRCLIB, Discord, Last.fm, Google, GitHub, File Browser) process requests under their own privacy policies. Aura Crossplatform does not control those policies.

## Sharing with third parties

The developer does not sell, share, or publish your data. The application includes no advertising SDKs, trackers, or analytics libraries. Data leaves your device only through the requests listed above.

## Deleting data

- Log out in the settings to remove the stored server data used by the application.
- To remove all local data, delete `~/.config/aura`, `~/.local/share/aura`, and `~/.cache/aura` on Linux, or `%AppData%\aura` and `%LocalAppData%\aura` on Windows.
- Settings and keys removed in the application are no longer used; copies in your system backups depend on your backup configuration.

## Changes

This policy may be updated alongside the application; the current version always lives in this file in the repository. Questions can be asked via [Issues](https://github.com/noanGit/aura-crossplatform/issues).
