<div align="center">

**🌐 English | [Русская версия](README.md)**

# ⚠️ IMPORTANT / DISCLAIMER

## This is NOT the official Aura client

**Aura Crossplatform is an unofficial Go + Gio rewrite of the Aura music client for Linux and Windows.**

**The original Aura is a native Apple/Swift client for iOS and macOS. Official repository: [github.com/adrbn/aura](https://github.com/adrbn/aura)**

**This project is not affiliated with the author of the official Aura. All rights to the original name, design, and ideas belong to their author.**

</div>

---

# Aura Crossplatform

An unofficial cross-platform client for Navidrome/Subsonic built with Go + Gio. It runs on Linux and Windows and covers connecting to your server, library browsing, search, playlists, favorites, playback, lyrics, and local downloads.

## Windows: releases and updates

- Ready-to-run builds are published on the [Releases](https://github.com/noanGit/aura-crossplatform/releases) page. The file is usually named `aura-win-<version>-x86.exe`.
- It is a portable `.exe`: no installation or external runtime libraries are required.
- On every launch, the Windows build checks the latest published GitHub release. If a newer version exists, the app offers to download it, verifies its size, SHA-256 digest (when provided), and PE header, then replaces `aura.exe` and restarts.
- If the release has no `.exe` asset, the app offers to open the release page.

## Privacy

Aura Crossplatform has no telemetry, advertising, or developer-operated server collecting user data. Settings, passwords, cache, downloads, and history are stored locally. Network requests go only to your Navidrome/Subsonic server and the services you explicitly configure.

More details: [Privacy Policy](privacy_eng.md) ([Русский](PRIVACY.md)).

## Structure

- `linux/` — Go module `github.com/noanGit/aura-crossplatform/linux`: source code, assets, embedded fonts (Vavin Condensed + Source Han Sans JP for CJK/kanji), icons, and `third_party/gioui` with local patches;
- `win-x86/aura.exe` — previous Windows x86 GUI build (0.11.0);
- `win-x64/aura.exe` — ready-to-run Windows x64 GUI build (Vulkan renderer);
- `PRIVACY.md` — privacy policy;
- `aura_done_list.md` — porting history, completed work, and known limitations;
- `linux/README.md` — architecture and feature details.

## Dependencies

### Common (Go)

- **Go 1.27+** (`go 1.27.5` in `go.mod`), the standard library, and the modules listed in `go.mod`:
  - `gioui.org` — UI/rendering (the project uses a local copy of `linux/third_party/gioui` with Windows/Linux patches);
  - `github.com/godbus/dbus/v5` — MPRIS on Linux;
  - `github.com/hajimehoshi/go-mp3` — MP3 decoder for the Windows player;
  - `golang.org/x/sys` — Windows API (`winmm`, `user32`, locale, MessageBox).
- Network access to Navidrome/Subsonic (HTTP/HTTPS), `lrclib.net` for lyrics, and GitHub Releases for Windows update checks.

### Linux

Build requirements (requires cgo and system headers; GTK/libadwaita are **not** needed):

- C compiler: `gcc`/`clang`, `pkg-config`;
- GStreamer 1.0: `gstreamer-1.0` (dev package with `gst/gst.h`) and the `base`, `good`, `bad`, `ugly` plugins (MP3/AAC and network streams; `libav` optional);
- Gio (Vulkan renderer):
  - Vulkan: `vulkan-headers` (`libvulkan-dev`) for building, plus `libvulkan.so.1` and a GPU Vulkan driver at runtime;
  - X11: `libx11`, `libxkbcommon`, `libxkbcommon-x11`, `libx11-xcb`, `libxcursor`, `libxfixes`;
  - Wayland: `wayland-client`, `wayland-cursor`, `wayland-egl`;
  - EGL/GLES2/OpenGL: `egl`, `gles2`/`gl`, Mesa drivers (still dependencies of the Gio fork).

Example installation for Debian/Ubuntu:

```sh
sudo apt install build-essential pkg-config libgstreamer1.0-dev \
  gstreamer1.0-plugins-base gstreamer1.0-plugins-good \
  gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly \
  libx11-dev libx11-xcb-dev libxkbcommon-dev libxkbcommon-x11-dev \
  libxcursor-dev libxfixes-dev libwayland-dev libvulkan-dev \
  libegl1-mesa-dev libgles2-mesa-dev
```

For Arch Linux: `go base-devel pkgconf gstreamer gst-plugins-base gst-plugins-good gst-plugins-bad gst-plugins-ugly vulkan-headers libx11 libxkbcommon libxkbcommon-x11 libxcb libxcursor libxfixes wayland mesa`.

Runtime requirements:

- An X11 or Wayland compositor and a working GPU with a Vulkan driver (Mesa/RADV, NVIDIA, etc.);
- PulseAudio/PipeWire/ALSA for audio (via GStreamer);
- A D-Bus session bus for MPRIS (the app works without MPRIS if unavailable);
- Fonts and icons are embedded in the binary, so no system icon theme is required.

### Windows

Build requirements:

- **Go 1.27+** and **Zig** (`zig cc`) or MinGW-w64 GCC/G++ for cgo builds (Windows Vulkan headers are vendored in `linux/third_party/gioui/internal/vk/include`; no Vulkan SDK is needed);
- Rendering uses Vulkan (`vulkan-1.dll`), so cgo is required;
- Cross-compilation from Linux (the Makefile uses `zig cc`):
  ```sh
  CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" \
    go build -ldflags="-H=windowsgui -s -w -extldflags=-Wl,--subsystem,windows" -o aura.exe ./cmd/aura
  ```
- The icon and DPI manifest are embedded in `linux/cmd/aura/rsrc_windows_*.syso`.

Runtime requirements:

- Windows 10/11 (the x86 build runs on 32-bit and 64-bit Windows; the amd64 build is 64-bit only);
- A Vulkan-capable GPU driver (`vulkan-1.dll` is installed by NVIDIA/AMD/Intel drivers) — rendering via Vulkan;
- System `winmm.dll` — audio via `waveOut`;
- Network access to Subsonic/Navidrome; the server transcodes streams to MP3 (`format=mp3`), so no external codecs are needed;
- No separate runtime libraries or installation are required — a single `aura.exe` is enough.

Optional for releases: `signtool`/an Authenticode certificate, if the exe is signed.

## Building

```sh
cd linux
go test ./...
go vet ./...
go build -o bin/aura ./cmd/aura

# Static single-file Linux build (launcher + embedded runtime,
# no external GStreamer; needs a GPU/Vulkan driver and an ALSA server)
make static            # -> bin/aura (statically linked ELF)

# Windows (Vulkan; cgo + Zig)
make windows-386       # -> ../win-x86/aura.exe
make windows-amd64     # -> ../win-x64/aura.exe
```

## Keyboard Shortcuts

Windows/Linux shortcuts (adapted from `⌘` to `Ctrl`; not intercepted while typing in text fields):

| Keys | Action |
|---|---|
| `Space` | Play / Pause |
| `Ctrl+←` / `Ctrl+→` | Previous / next track |
| `Ctrl+↑` / `Ctrl+↓` | Volume +10% / −10% |
| `Ctrl+Shift+S` | Shuffle |
| `Ctrl+R` | Repeat |
| `Ctrl+L` | Add to / remove from favorites |
| `Ctrl+Shift+L` | Show/hide Now Playing (lyrics) |
| `Ctrl+Shift+A` / `Ctrl+Shift+R` | Go to the current track's album / artist |
| `Ctrl+F` | Focus search |
| `Ctrl+,` | Settings |
| `Ctrl+1` / `2` / `3` | Cover size Small / Medium / Large |
| `Ctrl+B` | Show/hide sidebar |
| `Esc` | Close overlay/menu/search |

## Features

- Navidrome/Subsonic: connection, library, search, playlists, favorites, queue, and server operations.
- Player: fade, crossfade, volume, 5-band equalizer, tuner (pitch/speed); lossless FLAC/MP3 and fast HTTP Range seeking on Windows and Linux static.
- Now Playing: cover art, synchronized LRCLIB lyrics, optional translation via Gemini.
- Discord Rich Presence (Linux/Windows) over local IPC; can be disabled in settings or with `"discord_enabled": false`.
- Made For You, Wrapped, downloads and offline playback, playlist CRUD, WebP/GIF covers.
- Settings, MPRIS on Linux, remembered window size and maximized/fullscreen state.
- Windows updater that checks GitHub Releases on every launch.

## Attribution

The original Apple/Swift Aura client © 2026 adrbn is distributed under GPL-3.0: [github.com/adrbn/aura](https://github.com/adrbn/aura). The original client's sources are not part of this repository; Aura Crossplatform is an unofficial modified Go version and is not affiliated with the original project's author.

Aura Crossplatform is distributed under the **GNU General Public License v3.0 (GPL-3.0)**. The full license text is in [LICENSE](LICENSE).
