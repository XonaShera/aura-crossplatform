**🌐 Русский | [English version](readme_eng.md)**

<div align="center">

# ⚠️ ВАЖНО / DISCLAIMER

## Это НЕ официальный клиент Aura

**Aura Crossplatform — неофициальная переписанная на Go + Gio версия музыкального клиента Aura для Linux и Windows.**

**Оригинальный Aura — нативный Apple/Swift-клиент для iOS и macOS. Официальный репозиторий: [github.com/adrbn/aura](https://github.com/adrbn/aura)**

**Проект не связан с автором официального Aura. Все права на оригинальное название, дизайн и идеи принадлежат их автору.**

</div>

---

# Aura Crossplatform

Неофициальный кроссплатформенный клиент для Navidrome/Subsonic на Go + Gio. Работает на Linux и Windows: подключение к вашему серверу, библиотека, поиск, плейлисты, избранное, воспроизведение, тексты песен и локальные загрузки.

## Windows: релизы и обновления

- Готовые сборки публикуются в разделе [Releases](https://github.com/noanGit/aura-crossplatform/releases). Обычно файл называется `aura-win-<версия>-x86.exe`.
- Это портативный `.exe`: установка и внешние runtime-библиотеки не нужны.
- При каждом запуске Windows-сборка проверяет последний опубликованный релиз на GitHub. Если версия новее, приложение предлагает скачать обновление, проверяет размер, SHA-256 (если он указан) и PE-заголовок, затем заменяет `aura.exe` и перезапускается.
- Если в релизе нет `.exe`-ассета, приложение предложит открыть страницу релиза.

## Конфиденциальность

У Aura Crossplatform нет телеметрии, рекламы и собственного сервера, собирающего данные пользователей. Настройки, пароли, кэш, загрузки и история хранятся локально. Сетевые запросы идут только к вашему Navidrome/Subsonic и сервисам, которые вы явно настроили.

Подробнее: [Политика конфиденциальности](PRIVACY.md) ([English](privacy_eng.md)).

## Структура

- `linux/` — Go-модуль `github.com/noanGit/aura-crossplatform/linux`: исходники, ассеты, встроенные шрифты (Vavin Condensed + Source Han Sans JP для CJK/кандзи), иконки, `third_party/gioui` с локальными патчами;
- `win-x86/aura.exe` — предыдущая Windows x86 GUI-сборка (0.11.0);
- `win-x64/aura.exe` — готовая Windows x64 GUI-сборка (рендеринг Vulkan);
- `PRIVACY.md` — политика конфиденциальности;
- `aura_done_list.md` — история переноса, список сделанного и известные ограничения;
- `linux/README.md` — подробности по архитектуре и функциям.

## Зависимости

### Общие (Go)

- **Go 1.27+** (`go 1.27.5` в `go.mod`), стандартная библиотека и модули из `go.mod`:
  - `gioui.org` — UI/рендеринг (используется локальная копия `linux/third_party/gioui` с патчами для Windows/Linux);
  - `github.com/godbus/dbus/v5` — MPRIS на Linux;
  - `github.com/hajimehoshi/go-mp3` — MP3-декодер для Windows-плеера;
  - `golang.org/x/sys` — Windows API (`winmm`, `user32`, локаль, MessageBox).
- Сеть до Navidrome/Subsonic (HTTP/HTTPS), `lrclib.net` для текстов песен и GitHub Releases для проверки обновлений Windows.

### Linux

Сборка (нужны cgo и системные заголовки; GTK/libadwaita **не** нужны):

- компилятор C: `gcc`/`clang`, `pkg-config`;
- GStreamer 1.0: `gstreamer-1.0` (dev-пакет с `gst/gst.h`), плагины `base`, `good`, `bad`, `ugly` (MP3/AAC и сетевой поток; опционально `libav`);
- Gio (рендеринг через Vulkan):
  - Vulkan: заголовки `vulkan-headers` (`libvulkan-dev`) для сборки и `libvulkan.so.1` + Vulkan-драйвер GPU;
  - X11: `libx11`, `libxkbcommon`, `libxkbcommon-x11`, `libx11-xcb`, `libxcursor`, `libxfixes`;
  - Wayland: `wayland-client`, `wayland-cursor`, `wayland-egl`;
  - EGL/GLES2/OpenGL: `egl`, `gles2`/`gl` (остаются в зависимостях fork Gio).

Пример установки для Debian/Ubuntu:

```sh
sudo apt install build-essential pkg-config libgstreamer1.0-dev \
  gstreamer1.0-plugins-base gstreamer1.0-plugins-good \
  gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly \
  libx11-dev libx11-xcb-dev libxkbcommon-dev libxkbcommon-x11-dev \
  libxcursor-dev libxfixes-dev libwayland-dev libvulkan-dev \
  libegl1-mesa-dev libgles2-mesa-dev
```

Для Arch Linux: `go base-devel pkgconf gstreamer gst-plugins-base gst-plugins-good gst-plugins-bad gst-plugins-ugly vulkan-headers libx11 libxkbcommon libxkbcommon-x11 libxcb libxcursor libxfixes wayland mesa`.

Требования во время работы:

- X11 или Wayland-композитор и работающий GPU с Vulkan-драйвером (Mesa/RADV, NVIDIA и т. п.);
- PulseAudio/PipeWire/ALSA для звука (через GStreamer);
- D-Bus session bus для MPRIS (без него приложение работает без MPRIS);
- шрифты и иконки встроены в бинарник, системная тема иконок не требуется.

### Windows

Сборка:

- **Go 1.27+** и **Zig** (`zig cc`) или MinGW-w64 GCC/G++ для cgo-сборки (Windows-заголовки Vulkan уже лежат в `linux/third_party/gioui/internal/vk/include`, Vulkan SDK не нужен);
- рендеринг идёт через Vulkan (`vulkan-1.dll`), поэтому cgo обязателен;
- кросс-компиляция из Linux (Makefile использует `zig cc`):
  ```sh
  CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" \
    go build -ldflags="-H=windowsgui -s -w -extldflags=-Wl,--subsystem,windows" -o aura.exe ./cmd/aura
  ```
- иконка и DPI-манифест встроены в `linux/cmd/aura/rsrc_windows_*.syso`.

Запуск:

- Windows 10/11 (x86-сборка запускается на 32-битной и 64-битной Windows; amd64-сборка — только 64-битная);
- Vulkan-совместимый GPU-драйвер (`vulkan-1.dll` устанавливается драйвером NVIDIA/AMD/Intel) — рендеринг через Vulkan;
- системный `winmm.dll` — звук через `waveOut`;
- сетевой доступ к Subsonic/Navidrome; сервер транскодирует поток в MP3 (`format=mp3`), внешние кодеки не нужны;
- отдельных runtime-библиотек и установки не требуется — достаточно одного `aura.exe`.

Опционально для релизов: `signtool`/сертификат Authenticode, если exe подписывается.

## Сборка

```sh
cd linux
go test ./...
go vet ./...
go build -o bin/aura ./cmd/aura

# Статический single-file Linux-билд (launcher + встроенный runtime,
# без внешнего GStreamer; нужен системный GPU/Vulkan-драйвер и ALSA-сервер)
make static            # -> bin/aura (статический ELF)

# Windows (Vulkan; cgo + Zig)
make windows-386       # -> ../win-x86/aura.exe
make windows-amd64     # -> ../win-x64/aura.exe
```

## Горячие клавиши

Бинды для Windows/Linux (адаптированные с `⌘` на `Ctrl`; в текстовых полях не перехватываются):

| Клавиши | Действие |
|---|---|
| `Space` | Play / Pause |
| `Ctrl+←` / `Ctrl+→` | Предыдущий / следующий трек |
| `Ctrl+↑` / `Ctrl+↓` | Громкость +10% / −10% |
| `Ctrl+Shift+S` | Shuffle |
| `Ctrl+R` | Repeat |
| `Ctrl+L` | Добавить/убрать из избранного |
| `Ctrl+Shift+L` | Показать/скрыть Now Playing (текст песни) |
| `Ctrl+Shift+A` / `Ctrl+Shift+R` | Перейти к альбому / артисту текущего трека |
| `Ctrl+F` | Фокус на поиск |
| `Ctrl+,` | Настройки |
| `Ctrl+1` / `2` / `3` | Размер обложек Small / Medium / Large |
| `Ctrl+B` | Показать/скрыть сайдбар |
| `Esc` | Закрыть оверлей/меню/поиск |

## Возможности

- Navidrome/Subsonic: подключение, библиотека, поиск, плейлисты, избранное, очередь и серверные операции.
- Плеер: fade, crossfade, громкость, 5-полосный эквалайзер, тюнер (pitch/скорость); lossless FLAC/MP3 и быстрый seek через HTTP Range на Windows и Linux static.
- Now Playing: обложка, синхронизированные тексты LRCLIB, необязательный перевод через Gemini.
- Discord Rich Presence (Linux/Windows) через локальный IPC; отключается в настройках или через `"discord_enabled": false`.
- Made For You, Wrapped, загрузки и офлайн-воспроизведение, CRUD плейлистов, WebP/GIF-обложки.
- Настройки, MPRIS на Linux, запоминание размера окна и состояния maximized/fullscreen.
- Windows-апдейтер, проверяющий релизы GitHub при каждом запуске.

## Атрибуция

Оригинальный Apple/Swift-клиент Aura © 2026 adrbn распространяется под лицензией GPL-3.0: [github.com/adrbn/aura](https://github.com/adrbn/aura). Исходники оригинального клиента не входят в этот репозиторий; Aura Crossplatform — неофициальная изменённая Go-версия и не связана с автором оригинального проекта.

Aura Crossplatform распространяется под лицензией **GNU General Public License v3.0 (GPL-3.0)**. Полный текст лицензии — в файле [LICENSE](LICENSE).
