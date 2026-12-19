<div align="center">

**🌐 English | [Русская версия](README.md)**

# ⚠️ IMPORTANT / DISCLAIMER

## This is NOT the official Aura client

**This repository is an unofficial, Go + Gio rewrite of the Aura music client for Linux and Windows.**

**The original Aura is a native Apple/Swift client for iOS and macOS. Official repository: [github.com/adrbn/aura](https://github.com/adrbn/aura)**

**This project is not affiliated with the author of the official Aura. All rights to the original name, design, and ideas belong to their author.**

</div>

---

# Aura Crossplatform

A cross-platform version of the Aura music client for Navidrome/Subsonic built with Go + Gio (Linux and Windows).

## Structure

- `linux/` — Go module `github.com/noanGit/aura-crossplatform/linux`: source code, assets, embedded fonts (Vavin Condensed + Source Han Sans JP for CJK/kanji), icons, and `third_party/gioui` with a local patch for Windows.
- `win-x86/aura.exe` — ready-to-run Windows x86 GUI build (no cgo).
- `aura_done_list.md` — porting history, completed work, and known limitations.
- Architecture and feature details are in `linux/README.md`.

## Dependencies

### Common (Go)

- **Go 1.27+** (`go 1.27.5` in `go.mod`), the standard library, and the modules listed in `go.mod`:
  - `gioui.org` — UI/rendering (the project uses a local copy of `linux/third_party/gioui` with a Windows patch);
  - `github.com/godbus/dbus/v5` — MPRIS on Linux;
  - `github.com/hajimehoshi/go-mp3` — MP3 decoder for the Windows player;
  - `golang.org/x/sys` — Windows API (`winmm`, `user32`, locale, MessageBox).
- Network access to Navidrome/Subsonic (HTTP/HTTPS) and `lrclib.net` for lyrics.

### Linux

Build requirements (requires cgo and system headers; GTK/libadwaita are **not** needed):

- C compiler: `gcc`/`clang`, `pkg-config`;
- GStreamer 1.0: `gstreamer-1.0` (dev package with `gst/gst.h`), plus the `base`, `good`, `bad`, and `ugly` plugins (for MP3/AAC and network streams; `libav` optional);
- Gio:
  - X11: `libx11`, `libxkbcommon`, `libxkbcommon-x11`, `libx11-xcb`, `libxcursor`, `libxfixes`;
  - Wayland: `wayland-client`, `wayland-cursor`, `wayland-egl`;
  - EGL/GLES2/OpenGL: `egl`, `gles2`/`gl`, Mesa drivers.

Example installation for Debian/Ubuntu:

```sh
sudo apt install build-essential pkg-config libgstreamer1.0-dev \
  gstreamer1.0-plugins-base gstreamer1.0-plugins-good \
  gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly \
  libx11-dev libx11-xcb-dev libxkbcommon-dev libxkbcommon-x11-dev \
  libxcursor-dev libxfixes-dev libwayland-dev \
  libegl1-mesa-dev libgles2-mesa-dev
```

For Arch Linux: `go base-devel pkgconf gstreamer gst-plugins-base gst-plugins-good gst-plugins-bad gst-plugins-ugly libx11 libxkbcommon libxkbcommon-x11 libxcb libxcursor libxfixes wayland mesa`.

Runtime requirements:

- An X11 or Wayland compositor plus working GPU/EGL (Mesa);
- PulseAudio/PipeWire/ALSA for audio (via GStreamer);
- A D-Bus session bus for MPRIS (without it, the app runs without MPRIS);
- Fonts and icons are embedded in the binary, so no system icon theme is required.

### Windows

Build requirements:

- **Go 1.27+** only;
- **No cgo** (`CGO_ENABLED=0`), no MinGW/GCC, GStreamer, or external SDKs needed;
- Cross-compilation can be done from Linux or Windows:
  ```sh
  GOOS=windows GOARCH=386 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o aura.exe ./cmd/aura
  ```
- The icon and DPI manifest are already embedded in `linux/cmd/aura/rsrc_windows_*.syso`.

Runtime requirements:

- Windows 10/11 (the x86 build runs on both 32-bit and 64-bit Windows; the amd64 build is 64-bit only);
- System `d3d11.dll`/`dxgi.dll`/`winmm.dll` (included with Windows) — audio via `waveOut`, rendering via Direct3D 11;
- Network access to Subsonic/Navidrome; the server transcodes streams to MP3 (`format=mp3`), so no external codecs are needed;
- No separate runtime libraries or installation are required — just a single `aura.exe`.

Optional for releases: `signtool`/an Authenticode certificate, only if the exe is signed.

## Building

```sh
cd linux
go test ./...
go vet ./...
go build -o bin/aura ./cmd/aura

# Static single-file Linux build (launcher + embedded runtime,
# no external GStreamer; requires a GPU/EGL driver and an ALSA server)
make static            # -> bin/aura (statically linked ELF)

# Windows (pure Go, no cgo)
make windows-386       # -> ../win-x86/aura.exe
make windows-amd64     # -> ../win-x64/aura.exe
```

## Keyboard Shortcuts

Windows/Linux adaptations of the official Aura shortcuts (`⌘` → `Ctrl`; not intercepted while typing in text fields):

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

- Connecting to Navidrome/Subsonic, library browsing, search, playlists, favorites, and queue.
- Player: fade, crossfade, volume, Now Playing with synchronized lyrics (LRCLIB).
- Discord Rich Presence (Linux and Windows): cover, title, artist, album, and track progress in the "Listening" card; can be disabled with `"discord_enabled": false`, and the application ID can be set with `"discord_client_id"`.
- Made For You, Wrapped, Downloads/local playback, playlist CRUD.
- Full settings panel styled after the official Aura and MPRIS on Linux.

The original Apple/Swift Aura client sources are not part of this repository and are used only as a behavior reference.
