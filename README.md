**🌐 Русский | [English version](readme_eng.md)**

<div align="center">

# ⚠️ ВАЖНО / DISCLAIMER

## Это НЕ официальный клиент Aura

**Этот репозиторий — неофициальная переписанная на Go + Gio версия музыкального клиента Aura для Linux и Windows.**

**Оригинальный Aura — нативный Apple/Swift-клиент для iOS и macOS. Официальный репозиторий: [github.com/adrbn/aura](https://github.com/adrbn/aura)**

**Проект не связан с автором официального Aura. Все права на оригинальное название, дизайн и идеи принадлежат их автору.**

</div>

---

# Aura Crossplatform

Кроссплатформенная версия музыкального клиента Aura для Navidrome/Subsonic на Go + Gio (Linux и Windows).

## Структура

- `linux/` — Go-модуль `github.com/noanGit/aura-crossplatform/linux`: исходники, ассеты, встроенные шрифты (Vavin Condensed + Source Han Sans JP для CJK/кандзи), иконки, `third_party/gioui` с локальным патчем для Windows.
- `win-x86/aura.exe` — готовая Windows x86 GUI-сборка (без cgo).
- `aura_done_list.md` — история переноса, список сделанного и известные ограничения.
- Подробности по архитектуре и функциям — в `linux/README.md`.

## Зависимости

### Общие (Go)

- **Go 1.27+** (в `go.mod` указан `go 1.27.5`), стандартная библиотека + модули из `go.mod`:
  - `gioui.org` — UI/рендер (в проекте используется локальная копия `linux/third_party/gioui` с патчем для Windows);
  - `github.com/godbus/dbus/v5` — MPRIS на Linux;
  - `github.com/hajimehoshi/go-mp3` — MP3-декодер для Windows-плеера;
  - `golang.org/x/sys` — Windows API (`winmm`, `user32`, локаль, MessageBox).
- Сеть до Navidrome/Subsonic (HTTP/HTTPS) и до `lrclib.net` для текстов песен.

### Linux

Сборка (нужны cgo и системные заголовки; GTK/libadwaita **не** нужны):

- компилятор C: `gcc`/`clang`, `pkg-config`;
- GStreamer 1.0: `gstreamer-1.0` (dev-пакет с `gst/gst.h`), плюс плагины `base`, `good`, `bad`, `ugly` (для MP3/AAC и сетевого потока; опционально `libav`);
- Gio:
  - X11: `libx11`, `libxkbcommon`, `libxkbcommon-x11`, `libx11-xcb`, `libxcursor`, `libxfixes`;
  - Wayland: `wayland-client`, `wayland-cursor`, `wayland-egl`;
  - EGL/GLES2/OpenGL: `egl`, `gles2`/`gl`, драйвер Mesa.

Пример установки для Debian/Ubuntu:

```sh
sudo apt install build-essential pkg-config libgstreamer1.0-dev \
  gstreamer1.0-plugins-base gstreamer1.0-plugins-good \
  gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly \
  libx11-dev libx11-xcb-dev libxkbcommon-dev libxkbcommon-x11-dev \
  libxcursor-dev libxfixes-dev libwayland-dev \
  libegl1-mesa-dev libgles2-mesa-dev
```

Для Arch Linux: `go base-devel pkgconf gstreamer gst-plugins-base gst-plugins-good gst-plugins-bad gst-plugins-ugly libx11 libxkbcommon libxkbcommon-x11 libxcb libxcursor libxfixes wayland mesa`.

Работа во время запуска:

- X11 или Wayland-композитор + работающий GPU/EGL (Mesa);
- PulseAudio/PipeWire/ALSA для звука (через GStreamer);
- D-Bus session bus — для MPRIS (если шины нет, приложение работает без MPRIS);
- шрифты и иконки встроены в бинарник, системный icon theme не требуется.

### Windows

Сборка:

- только **Go 1.27+**;
- **cgo не используется** (`CGO_ENABLED=0`), MinGW/GCC, GStreamer и внешние SDK не нужны;
- кросс-компиляция выполняется с Linux или из Windows:
  ```sh
  GOOS=windows GOARCH=386 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o aura.exe ./cmd/aura
  ```
- иконка и DPI-манифест уже встроены в `linux/cmd/aura/rsrc_windows_*.syso`.

Запуск:

- Windows 10/11 (x86-сборка запускается и на 32-битной, и на 64-битной Windows; amd64-сборка — только 64-битная);
- системные `d3d11.dll`/`dxgi.dll`/`winmm.dll` (входят в Windows) — аудио через `waveOut`, рендер через Direct3D 11;
- сетевой доступ к Subsonic/Navidrome; сервер транскодирует поток в MP3 (`format=mp3`), поэтому внешние кодеки не нужны;
- отдельных runtime-библиотек или установки не требуется — один `aura.exe`.

Опционально для релизов: `signtool`/сертификат Authenticode, только если exe подписывается.

## Сборка

```sh
cd linux
go test ./...
go vet ./...
go build -o bin/aura ./cmd/aura

# Статический single-file Linux-билд (launcher + встроенный runtime,
# без внешнего GStreamer; требует системный GPU/EGL и ALSA-сервер)
make static            # -> bin/aura (ELF statically linked)

# Windows (чистый Go, без cgo)
make windows-386       # -> ../win-x86/aura.exe
make windows-amd64     # -> ../win-x64/aura.exe
```

## Горячие клавиши

Адаптированные под Windows/Linux бинды официального Aura (`⌘` → `Ctrl`; в текстовых полях не перехватываются):

| Клавиши | Действие |
|---|---|
| `Space` | Play / Pause |
| `Ctrl+←` / `Ctrl+→` | Предыдущий / следующий трек |
| `Ctrl+↑` / `Ctrl+↓` | Громкость +10% / −10% |
| `Ctrl+Shift+S` | Shuffle |
| `Ctrl+R` | Repeat |
| `Ctrl+L` | Добавить/убрать из избранного |
| `Ctrl+Shift+L` | Показать/скрыть Now Playing (lyrics) |
| `Ctrl+Shift+A` / `Ctrl+Shift+R` | Перейти к альбому / артисту текущего трека |
| `Ctrl+F` | Фокус на поиск |
| `Ctrl+,` | Настройки |
| `Ctrl+1` / `2` / `3` | Размер обложек Small / Medium / Large |
| `Ctrl+B` | Показать/скрыть сайдбар |
| `Esc` | Закрыть оверлей/меню/поиск |

## Возможности

- Подключение к Navidrome/Subsonic, библиотека, поиск, плейлисты, избранное, очередь.
- Плеер: fade, crossfade, громкость, Now Playing с синхронизированными lyrics (LRCLIB).
- Discord Rich Presence (Linux и Windows): обложка, название, артист, альбом и прогресс трека в карточке «Listening»; отключается через `"discord_enabled": false`, ID приложения можно задать в `"discord_client_id"`.
- Made For You, Wrapped, Downloads/локальное воспроизведение, CRUD плейлистов.
- Полная панель настроек в стиле официального Aura и MPRIS на Linux.

Исходники оригинального Apple/Swift-клиента Aura не входят в этот репозиторий и используются только как эталон поведения.
