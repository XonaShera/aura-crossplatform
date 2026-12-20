# Aura для Linux на Go + Gio

Отдельный Linux-клиент Aura для Navidrome/Subsonic (OpenSubsonic). Исходники
Apple-версии остаются в `../Aura` как эталон поведения и не изменяются.

## Сборка и запуск

Нужны Go 1.27+, `gcc`, `pkg-config`, GStreamer 1.x с плагинами
`base`, `good`, `bad`, `ugly`, Vulkan-заголовки (`vulkan-headers` /
`libvulkan-dev`) и системные библиотеки для Gio:
X11 (`libX11`, `libxkbcommon`) и/или Wayland (`libwayland-client`), а также
EGL/GLES2/OpenGL (остаются в зависимостях форка Gio). Рендеринг идёт через
Vulkan, поэтому во время работы нужны `libvulkan.so.1` и Vulkan-драйвер GPU.
GTK/libadwaita не требуются.

```sh
cd linux
go build -o bin/aura ./cmd/aura
./bin/aura

# single-file self-contained (statically linked launcher + bundled runtime)
make static
./bin/aura
```

`make static` собирает внутренний бинарник с pure-Go MP3/FLAC-бэкендом и ALSA,
упаковывает его вместе с нужными shared-библиотеками и glibc-загрузчиком в
статический Go-launcher (CGO_ENABLED=0). При первом запуске runtime
распаковывается в `~/.cache/aura-static/`, системными остаются только
GPU/Vulkan-драйвер и звуковой сервер (PipeWire/PulseAudio/ALSA).

Проверки:

```sh
go test ./...
go vet ./...
```

### Windows (кросс-сборка cgo + Zig, Vulkan)

```sh
cd linux
make windows-386       # -> ../win-x86/aura.exe (или make windows-amd64)
```

Windows-сборка использует cgo и `zig cc` (Vulkan-заголовки уже лежат в
`third_party/gioui/internal/vk/include`, Vulkan SDK не требуется); рендеринг
идёт через Vulkan (`vulkan-1.dll` из драйвера GPU). Аудиовыход остаётся на
чистом Go (HTTP + декодеры `go-mp3` и `mewkiz/flac` + `winmm.dll` waveOut),
иконка и DPI-манифест встроены в `.syso`-ресурсы `cmd/aura/rsrc_windows_*.syso`.
В качестве Lossless Windows запрашивает оригинальные FLAC/MP3 (`format=raw`),
в остальных качествах сервер транскодирует поток в MP3; локально скачанные
MP3/FLAC тоже воспроизводятся.

## Что работает

- Подключение к Navidrome/Subsonic: адрес, пользователь, пароль, сохранение
  серверов, переключение и Ping; пароль хранится отдельно от конфига (`0600`).
- Gio-интерфейс в стилистике оригинального Aura: тёмный canvas #121212,
  анимированное time-of-day glow-поле и затухающая сетка 16dp, тонировка страниц
  цветом обложки, размытая обложка в Now Playing, liquid-glass панели и меню,
  крупная типографика Vavin Condensed, встроенные PNG-иконки без зависимости от
  системной icon theme.
- Sidebar с историей назад/вперёд, поиском с inline-подсказками (трек, альбом,
  артист), навигацией и пилюлей сервера; адаптив от 1440×900 до 800×600.
- Home (приветствие, недавние, Recently added с обновлением, Frequently
  played), Songs, Albums, Artists, Favorites, Playlists, Search, детальные
  страницы альбома/артиста/плейлиста, клиентская пагинация из памяти.
- Плейлисты: создание, переименование, смена метаданных, удаление, добавление
  треков (в том числе из контекстного меню трека и через «New Playlist…»),
  удаление треков, скачивание плейлиста, обновление списка/открытой страницы.
- Made For You: детерминированные персональные миксы (время суток, настроения,
  жанры, discovery, ретроспектива) из локальной библиотеки, палитры и коллажи
  обложек, detail микса с Play/Shuffle и кнопкой Regenerate.
- Wrapped: локальная история прослушиваний (`play-history.json`, 400 дней,
  до 8000 записей, дедупликация), статистика за месяц/год — любимый жанр и
  артист, personality, top songs/artists/albums/genres, переходы к альбомам и
  артистам, запуск треков.
- Downloads: настоящий менеджер загрузок (`internal/downloads`) с очередью,
  возобновлением через HTTP Range, паузой/отменой/повтором, прогрессом,
  атомарной записью в `DownloadsDir`, персистентным состоянием и страницей
  Downloads; завершённые треки играют из локального файла без сети.
- Префетч библиотеки в память: `getStarred2`, `getArtists`, `getPlaylists`,
  альбомы и треки страницами по 500; кэш API 20 минут, singleflight,
  троттлинг и cooldown на 429 без изменений в `internal/subsonic`.
- Плеер GStreamer `playbin3`: play/pause, очередь, shuffle/repeat, перемотка,
  прогресс, громкость (логарифмическая −40..0 дБ), fade in/out (50 мс по
  умолчанию), crossfade 1..5 с, восстановление очереди и последнего трека.
- Тюнер (varispeed): питч ±6 полутонов ускорением/замедлением трека, кнопка
  рядом с текстами песни, сброс на следующем треке, `Ctrl+Alt+↑/↓/0`.
- 5-полосный эквалайзер (60/230/910/3.6k/14k Гц, ±12 дБ): 16 пресетов как в
  оригинале, Custom и плавные вертикальные фейдеры в настройках Playback;
  обработка в реальном времени на Linux и Windows.
- Lossless-стриминг на Linux static и Windows: при качестве Lossless
  оригинальные FLAC/MP3 запрашиваются через `format=raw`, остальные качества
  идут через MP3-транскод с выбранным битрейтом.
- Discord Rich Presence («Listening to Aura») через локальный IPC Discord
  (Unix-сокет / Windows named pipe).
- Now Playing: полноэкранный overlay с аврора-фоном, обложкой, контролами и
  синхронизированными текстами LRCLIB (LRC-парсер, кэш JSON, активная строка,
  автоскролл, клик по строке = seek).
- Правая панель Queue / Lyrics (взаимоисключающие вкладки), контекстное меню
  трека (Play now/next/queue, radio, Add to Playlist/New Playlist…, избранное,
  рейтинг, реальный Download в очередь загрузок, go to album/artist, info),
  heart-кнопки избранного.
- Панель Settings в стиле официального Aura (боковая навигация + контент):
  Servers, Playback (качество потока, ReplayGain, кроссфейд Off/3/6/9/12 с,
  scrobble и порог 50/75/90%), Lyrics (word-by-word, сдвиг ±2 с, запись на
  File Browser), Library (music folders, Wrapped на Home, Quick/Full Scan),
  Home (заголовок Server/Home/Custom/None, статистика, порядок секций),
  Downloads (качество загрузок, Offline Mode, статистика/удаление, кэш и лимит),
  Made For You (тумблеры миксов, выбор/исключение жанров, длина 25/50/100),
  Last.fm, Release Radar, Appearance (9 акцентов, тема System/Light/Dark,
  размер обложек Small/Medium/Large), Lyrics Translation (ключ Gemini и
  проверка), Developer (beta-опции, slskd, просмотр/копирование/очистка логов),
  About (версия, статистика сервера, ссылки, логаут).
- Подсказки поиска и результаты песен открывают страницу объекта (альбом или
  артист), а не запускают трек мгновенно; кнопки истории назад/вперёд всегда
  видны на фиксированных местах и лишь приглушаются, когда недоступны.
- Фон Now Playing использует обложку 640px и повыше разрешение размытия (96×96),
  чтобы спокойные/монотонные обложки не распадались на крупные пятна.
- MPRIS (`org.mpris.MediaPlayer2.aura`): метаданные, статус, play/pause,
  next/prev, seek, position, громкость, shuffle/loop и `mpris:artUrl` с
  кэшированной обложкой.
- Windows-сборка: `%AppData%`/`%LocalAppData%`-пути, чисто-Go аудиоплеер
  (MP3 + потоковый/локальный FLAC + waveOut, громкость/fade/crossfade,
  локальные файлы и seek), иконка и DPI-манифест в PE-ресурсах, лог ошибок в
  `%LocalAppData%\aura\aura.log`, определение русской локали Windows.
- Русский и английский интерфейс с автоопределением по locale или полем
  `language` в `config.json` (`en`/`ru`).

## Текущие ограничения

- Radar пока остаётся заглушкой; интеграции Deezer/slskd, Last.fm/ListenBrainz,
  MusicBrainz, переводы lyrics и внешние share-ссылки не реализованы.
- CRUD плейлистов базовый: нет папок/pinned/сортировки/перестановки/Undo,
  офлайн-очереди правок и обложек Navidrome.
- Настройки сохраняют и применяют почти все параметры официального клиента,
  но часть внешних функций реализована как настройки/проверка подключения без
  полной интеграции: Last.fm не подменяет локальный Wrapped, переводы lyrics
  через Gemini не отрисовываются (только ключ/проверка), запись lyrics на
  сервер/File Browser проверяет вход, но не загружает файлы, slskd/Get It и
  Radar пока не подключены. Word-by-word highlight хранится как настройка, но
  в текущем lyrics-рендере нет по-словной тайминговой подсветки.
- Нет локального SQLite/FTS-индекса и офлайн-библиотеки (поиск идёт через
  `search3`, но скачанные треки уже играют локально), gapless и менеджера
  загрузок всей библиотеки/очередей групп.
- Windows-сборка декодирует MP3 и FLAC (lossless-форматы кроме FLAC, например
  ALAC/WAV, идут через MP3-транскод), пока не имеет системной медиаинтеграции
  (SMTC) и полноценного installer'а.
- Платформенные интеграции Apple (CarPlay, Apple Watch, Siri, SharePlay,
  MultipeerConnectivity) не переносятся.
