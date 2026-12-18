# Aura Linux / Windows — список выполненного

Документ для передачи контекста в другой чат/другой кодинг-агент.
Рабочий репозиторий: `/home/noan/Documents/aura-src`.
Основной Go-проект: `/home/noan/Documents/aura-src/linux`.
Ветка Git: `gio-migration` (изменения не закоммичены и не запушены).

---

## 1. Исходная задача и ход диалога

1. **Миграция с GTK4/gotk4 на Go + Gio** по плану
   `/home/noan/.commandcode/plans/aura-linux-gio-migration.md`.
   Нужно было заменить только UI-слой, сохранив логику и функции:
   Subsonic-клиент, кэш, префетч, очередь, GStreamer-плеер, MPRIS,
   избранное, настройки, lyrics, контекстные меню, очередь, Now Playing,
   серверы, адаптив.
2. **Приведение интерфейса к виду оригинального Aura (macOS-версии)** по двум
   референсам и исходникам Swift-проекта `/home/noan/Documents/aura-src/Aura`.
3. **Починка lyrics и Now Playing**:
   - лист lyrics должен сам скроллиться к активной строке;
   - кнопка выхода из фуллскрина/Now Playing должна работать;
   - убрать вертикальный слайдер/скроллбар lyrics в фуллскрине.
4. **Починка мерцания верхнего градиента.**
5. **Починка текстовой вёрстки**:
   - буква `g` в заголовке `Songs` обрезалась и наезжала на `50 songs`;
   - кривое расположение значений параметров в Settings (спиннеры);
   - в маленьком окне крупные заголовки наезжали друг на друга.
6. **Синхронизированные lyrics при ручной прокрутке**: если пользователь сам
   скроллит лист, должны показываться все строки, а не только активная и соседняя.
7. **Маленькое окно в фуллскрине**: контролы накладывались на текст lyrics.
8. **Странная сетка на фоне**: мелкие линии обрывались, потом оставались только
   крупные.
9. **Странные отступы между кнопками в сайдбаре** при изменении высоты окна.
10. **Попытка сборки под Windows в отдельную директорию `win-x86`.**

---

## 2. Архитектура после миграции на Gio

### `internal/appcore`
Новый framework-neutral слой состояния/команд, без импортов GTK/Gio:

- `controller.go` — конфиг, секреты, активный `subsonic.Client`, сервера
  (`Restore`, `SaveServer`, `ActivateServer`, `Connect`).
- `app.go` — `App`, `New`, `Snapshot`, состояние маршрутов, история,
  настройки, серверы, повтор/шафл, сохранение playback-состояния.
- `library.go` — префетч библиотеки (`GetStarred2`, `GetArtists`,
  `GetPlaylists`, альбомы страницами по 500, треки `search3` страницами по 500),
  Home, плейлисты, поиск, детальные страницы, подсказки поиска,
  `BuildSuggestions`, `SuggestionScore`.
- `actions.go` — воспроизведение, очередь, fade in/out, crossfade,
  избранное, рейтинги, track radio, download, queue actions, переходы к
  альбому/артисту, информация о треке.
- `lyrics.go` — LRCLIB (`api/get`, `api/search`), парсинг LRC, plain lyrics,
  instrumental, JSON-кэш `~/.cache/aura/lyrics`, состояние активной строки.
- `mpris.go` — синхронизация MPRIS-состояния, art URL, фоновая загрузка
  обложки 320px.
- `covers.go` — `CoverFileName`, асинхронное скачивание и кэширование обложек
  в `~/.cache/aura/covers`, in-flight защита от дублей.
- `color.go` — HSV-преобразования, `AccentPair` (accent + HSV hue+20).
- `appcore_test.go` — unit-тесты: LRC/lyricsDocument, `AccentPair`,
  подсказки/дедупликация, история, favorites override, отмена crossfade,
  дефолты конфига.

### `ui/gioapp`
Новый UI на `gioui.org v0.10.3`:

- `app.go` — точка входа `Run`, `app.Window` (1440×900, min 800×600),
  главный event loop, `UI` state, shell, sidebar, welcome, topbar,
  глобальные клавиши (`Ctrl+F` — фокус поиска, `Escape` — закрыть
  Now Playing/меню/подсказки), адаптив, роутинг отрисовки.
- `theme.go` — цвета, шрифты (Vavin Condensed + Go), встроенные PNG-иконки,
  тонирование иконок, кэш изображений/обложек/размытых обложек,
  линейно-световая компенсация прозрачности (`whiteA`, `accentOpacity`),
  time-of-day glow-поле, тонировка страниц по обложке, blur-фон Now Playing,
  сетка, drawing primitives, `drawTextFlow`, `drawStar`, chevron-хелперы,
  кнопки/слоты и т.п.
- `widgets.go` — кастомные Gio-виджеты:
  - `clickArea` (hover/pressed/click/right click/clickPos);
  - `clickable` с фоновым painter;
  - кнопки (`buttonSpec`, accent/flat/active/disabled/neutral, tinted icons);
  - редакторы (`drawEditor`, `focusWrap`, скрытие пароля, события Change/Submit);
  - слайдеры (accent fill, белый thumb, drag);
  - switch;
  - scroll area с wheel/touch/инерцией, drag scrollbar, `scrollRequests`
    (программный автоскролл), скрытием скроллбара для lyrics;
  - pager;
  - текстовые хелперы;
  - вспомогательные flow/layout функции.
- `pages.go` — все страницы и компоненты:
  - Home (приветствие по времени, сервер, quick-picks 3×N, горизонтальные
    полки Recently added / Frequently played, refresh);
  - Songs/Albums/Artists/Favorites (пагинация, таблицы, сетки);
  - Playlists (сетка карточек);
  - Search (секции Artists/Albums/Songs);
  - Album/Artist/Playlist detail;
  - Settings (серверы, Add/Edit форма, Ping через save, Use/Active; Playback:
    fade ms, crossfade switch, crossfade duration; палитра accent из 8 цветов);
  - placeholder-страницы (Made For You / Radar / Wrapped / Downloads);
  - таблица треков `songTableWidget`/`trackRowEx` (колонки
    `# / Title / Artist / Rating / Time`, список/обложка в leading-колонке,
    heart избранного, спикер у текущего трека, звёзды рейтинга, ПКМ-меню);
  - карточки альбомов/артистов/плейлистов, обложки, заголовки, pager.
- `menus.go` — sidebar search (capsule, inline-подсказки, `Ctrl F`),
  suggestions overlay, серверное меню, контекстное меню трека (секции:
  Play now/next/queue, radio, Open Playlists, favorite, rating 1..5/Clear,
  Download, Share, Go to Album/Artist, file manager path, Edit Metadata,
  Get info), модальные backdrop’и.
- `player.go` — нижняя player bar, Queue/Lyrics right pane, Now Playing
  overlay (горизонтальный и вертикальный), lyrics view (автоскролл, ручной
  browsing-режим, клик по строке = seek), blur-фон обложки, прогресс/громкость,
  управление очередью.

### `ui/assets`
- `ui/assets/assets.go` — `go:embed` для `icons/*.png` и `fonts/*.ttf`.
- `ui/assets/icons/` — 420 PNG-иконок (перенесены из старого GTK-слоя).
- `ui/assets/fonts/` — `VavinCondensed-Regular-Latin.ttf`,
  `VavinCondensed-Bold-Latin.ttf`.

### `ui/i18n`
- Оставлен без GTK-зависимостей, добавлены новые строки для welcome-экрана
  (`Your library. Your server.`, `Nothing in between.`, `Connect your server`,
  описание Aura и т.д.), русский/английский.

### Удалено
- Удалены старые каталоги `linux/ui/gtkapp` и `linux/ui/theme`.
- Из `go.mod`/`go.sum` убраны gotk4/gdk/glib/adw зависимости; остались
  `gioui.org`, `godbus/dbus`, транзитивные зависимости Gio.
- Добавлен `linux/docs/gio-shader-notes.md` с описанием spike по шейдерам
  и выбранного варианта рендера.

---

## 3. Что сохранено/перенесено из старой версии

- `internal/subsonic` — клиент, модели, кэш API 20 минут, stale-cache,
  singleflight, троттлинг 120 ms, cooldown на 429/5xx, retry, `ClearCache`,
  `Star`/`Unstar`, `SetRating`, `GetSimilarSongs2`, `SavePlayQueue` и т.д.
  Не переписывался по сути.
- `internal/audio` — Linux GStreamer `playbin3` (cgo) без изменений;
  добавлен только `//go:build !windows`.
- `internal/desktop` — MPRIS на `godbus` без изменений; добавлен тег
  `//go:build !windows` и Windows-заглушка.
- `internal/config` — формат `config.json`, XDG-пути; на Windows добавлены
  `%AppData%`/`%LocalAppData%` дефолты (XDG env остаются override).
- `internal/secrets` — `secrets.json` 0600.
- `internal/playback` — очередь, shuffle, repeat Off/All/One.
- `ui/i18n` — EN/RU.
- Форматы `config.json`, `secrets.json`, кэшей обложек/lyrics/api сохранены
  для совместимости с Linux-версией.

---

## 4. Визуальная миграция под оригинал Aura

Ориентировались на скриншоты оригинала и Swift-исходники
`/home/noan/Documents/aura-src/Aura` (`MacRootView`, `MacSidebar`,
`MacBackground`, `MacPlayerBar`, `MacHomeView`, `MacShelf`, `MacAlbumsView`,
`MacSongTable`, `MacQueueView`, `MacNowPlayingView`, `MacSettingsView`,
`MacServerSetupView`, `Components/DayGlow.swift`,
`Components/WorkshopGrid.swift`, `Components/Covers/PageTint.swift` и др.).

Сделано:

- **Фон**
  - canvas `#121212`;
  - time-of-day `GlowField` (HSV hue по локальному времени, saturation 0.6,
    brightness ~0.42, 3×3 mesh, 48 кадров за 18 s) только в верхних 420 dp;
  - сетка 16 dp: тонкие линии alpha 1, каждая 5-я — alpha 2, равномерная
    по всему фону (без ступенчатого обрыва);
  - фон Now Playing — размытая (downsample 14×14 + линейный filter) обложка
    с тёмным градиентом;
  - фон Album/Playlist/Artist detail — тонировка доминирующим цветом обложки
    (640 dp градиент) + сетка;
  - компенсация линейного блендинга Gio (`whiteA`, `accentOpacity`), чтобы
    полупрозрачные поверхности выглядели как тёмные macOS-материалы, а не
    серые/пересвеченные.

- **Типографика**
  - Vavin Condensed Regular для display-заголовков (wordmark, greeting,
    страницы, detail, очередь, Now Playing);
  - Go font для body/UI;
  - крупные размеры, адаптивное уменьшение detail-заголовков в узких колонках,
    корректный line-height/wrap без обрезания descender’ов.

- **Sidebar**
  - полупрозрачный фон-«вуаль» без отдельной панели;
  - wordmark `aura`, history back/forward (появляются при наличии истории),
    collapse, search-capsule с `Ctrl F` и inline-подсказками;
  - nav-иконки в accent-цвете, активный раздел — сплошная accent-пилюля с
    контрастным текстом/иконкой; при открытом detail/search/settings
    выбранный раздел показывается неактивной серой пилюлей;
  - секция `Library` обычным текстом;
  - футер: зелёная точка статуса, имя сервера (или ошибка/статус),
    chevrons, шестерёнка;
  - фиксированные высоты строк/паддинги/зазоры в dp (не масштабируются
    от высоты окна).

- **Player bar**
  - высота 108 dp (при маленькой высоте окна — 94 dp), почти чёрный фон
    `#111` с hairline;
  - слева обложка 72 dp со скруглением и тенью, title/artist, heart;
  - центр: shuffle / prev / белая круглая play-pause с тёмной иконкой /
    next / repeat; прогресс с `0:00` слева и `-3:00` справа, белый thumb,
    accent-заполнение;
  - справа: Lyrics, Queue, Fullscreen, volume (accent-трек, белый thumb,
    логарифмическая шкала −40..0 дБ); активные toggles — accent-иконка.

- **Queue / Lyrics pane**
  - ширина 388 dp, тёмная полупрозрачная панель, hairline слева;
  - `Up Next` крупным display-шрифтом, круглая close-кнопка, компактные
    shuffle/repeat;
  - очередь: обложки 46 dp, title/artist/duration, текущий трек выделен
    accent-цветом, hover, ПКМ-меню;
  - lyrics: крупный жирный текст слева, активная строка full-size, соседняя
    уменьшена/приглушена, остальные скрыты; автоскролл; клик = seek.

- **Now Playing** (fullscreen overlay)
  - размытая обложка на фоне, тёмный градиент;
  - круглая chevron-down кнопка Close справа сверху, рисуется последней и
    кликабельна поверх lyrics/scroll-area;
  - горизонтальная раскладка: левая колонка с обложкой, title/artist/album,
    контролами, прогрессом, временем, volume; правая — lyrics;
  - вертикальная раскладка для узких окон: блок обложки/контролов сверху,
    lyrics ниже; высота левого блока рассчитывается по фактической высоте
    title + контролов, обложка при необходимости уменьшается — без наложений;
  - lyrics: крупный display-текст, активная строка, автоскролл, seek по клику,
    без видимого скроллбара;
  - при ручном скролле синхронизированных lyrics (`delta != 0`, drag,
    fling) включается browsing-режим: показываются **все** строки
    (opacity ~0.8, активная full-size, остальные scale 0.66); авто-скролл
    не мешает ~2 секунды после последней ручной прокрутки, затем лист плавно
    возвращается к активной строке.

- **Welcome / Server setup**
  - split-экран как в оригинале: слева бренд-панель с accent-градиентом,
    крупным `aura`, подзаголовком и footer-текстом; справа форма
    `Connect your server` (URL, Username/Password в одну строку, Connect,
    Use demo server), обработка ошибок/статуса, prefill сохранённого сервера,
    авто-подключение.

- **Settings**
  - карточки Servers / Playback / Accent color;
  - серверы: список, Active / Use / Edit, форма Add/Edit, Save/Cancel,
    заметка статуса;
  - Playback: fade ms (0..1000, шаг 10), Crossfade switch, Crossfade duration
    (1..5, корректное disabled-состояние без оверлея);
  - спиннеры `− [значение] +` отцентрированы вертикально и выровнены по
    правому краю вместе со switch;
  - accent-палитра из 8 цветов с мгновенным применением (тема, фон, иконки,
    favorite-кнопки).

---

## 5. Исправленные баги после первой версии Gio-UI

- **Мерцание верхнего градиента**: причина — кроссфейд двух полупрозрачных
  кадров с разной суммарной альфой на границах кадров. Теперь glow-кадры
  запекаются непрозрачными поверх `#121212` (в линейном свете), кроссфейд
  идёт как честная линейная интерполяция, без пульсаций альфы.
- **Обрезание/наложение букв в заголовках**: `Songs` и подзаголовок `50 songs`
  теперь рисуются потоком (`drawTextFlow`) по измеренной высоте шрифта;
  фиксированный clip-прямоугольник убран; у detail-заголовков убран
  `lineScale: 1.0`, добавлено адаптивное уменьшение размера в узкой колонке.
- **Кривые значения параметров в Settings**: спиннеры переделаны на
  фиксированную ширину с равными кнопками по краям и центрированным полем
  значения; кнопка `+` выровнена по правому краю, как switch; disabled-стиль
  без тёмного прямоугольного оверлея.
- **Наложение контролов на lyrics в маленьком Now Playing**: высота левой
  части теперь считается через `nowPlayingExtrasHeight` по реальной высоте
  заголовка, обложка сжимается при нехватке места, lyrics начинается строго
  ниже блока контролов.
- **Странная сетка (мелкие линии обрывались, оставались крупные)**: убран
  по-полосный fade и квантование `whiteA` малых alpha; сетка теперь
  равномерная: тонкие линии alpha 1, крупные alpha 2.
- **Съезжающие отступы кнопок сайдбара**: убрано масштабирование высоты строк,
  зазоров, секций и футера коэффициентом от высоты окна; все размеры
  фиксированы в dp. То же исправлено для правой панели Queue/Lyrics.
- **Поломка легенды/наложения в узком окне**: detail-заголовки уменьшаются,
  а не ломаются на гигантские перекрывающиеся строки.

---

## 6. Windows-сборка (`win-x86`)

Сделана попытка/успешная кросс-сборка:

- Директория: `/home/noan/Documents/aura-src/win-x86`
- Файл: `/home/noan/Documents/aura-src/win-x86/aura.exe`
- Формат: `PE32 executable for MS Windows 10.00 (GUI), Intel i386`
  (32-bit x86), размер ~20 MB.
- Команда сборки:
  ```sh
  cd /home/noan/Documents/aura-src/linux
  GOOS=windows GOARCH=386 CGO_ENABLED=0 \
    go build -ldflags="-H=windowsgui" -o ../win-x86/aura.exe ./cmd/aura
  ```

Что добавлено для Windows:

- `internal/audio/player_windows.go` — заглушка с тем же API, что и Linux
  GStreamer-плеер. Сейчас `Play` возвращает ошибку
  `audio playback is not implemented in this Windows build yet`;
  реального аудиовыхода в Windows-билде нет.
- `internal/desktop/mpris_windows.go` — MPRIS-заглушка (`Open` возвращает
  ошибку «not supported on Windows»), `Service`/`State`/`Controls` совместимы
  по типам.
- Linux-файлы `internal/audio/player.go`, `internal/desktop/mpris*.go`
  помечены `//go:build !windows`.
- `internal/config/config.go` — на Windows дефолтные пути конфига/данных/кэша
  берутся из `%AppData%`/`%LocalAppData%` (`os.UserConfigDir` /
  `os.UserCacheDir`), при этом `XDG_*` переменные остаются override.
- Linux-сборка после этих изменений не сломана: `go test ./...`,
  `go vet ./...`, `go build -o bin/aura ./cmd/aura` проходят.

Ограничения Windows-билда:

- нет реального воспроизведения звука (нужен backend: WASAPI/Media Foundation
  или интеграция GStreamer под Windows);
- нет MPRIS/интеграции с системным медиаплеером Windows;
- `DownloadSong`/`DownloadAlbum` по-прежнему вызывают `xdg-open`, на Windows
  это не сработает без платформенной замены на `rundll32`/`cmd start`;
- десктопная иконка/манифест Windows не добавлялись (обычный `go build`);
- нет проверки запуска под реальной Windows/Wine (сборка проверена кросс-
  компиляцией).

---

## 7. Проверки и тесты

Выполнялись после основных этапов:

```sh
cd /home/noan/Documents/aura-src/linux
go test ./...
go vet ./...
go build -o bin/aura ./cmd/aura
```

Все проходят.

Unit-тесты `internal/appcore`:

- `TestParseLRCLines`
- `TestBuildLyricsDocument`
- `TestAccentPair`
- `TestSuggestionsScoringAndDedup`
- `TestHistoryRoutes`
- `TestFavoritesOverrideAndStarredList`
- `TestCrossfadeCancelRestoresUserVolume`
- `TestConfigDefaultsOnNew`

Плюс сохраняются существующие тесты `internal/config`, `internal/desktop`,
`internal/playback`, `internal/secrets`, `internal/subsonic`.

Ручной smoke-тест UI выполнялся под Xvfb + локальный mock Subsonic-сервер
(`/tmp/mock_navidrome.py`, вне репозитория):
проверялись Welcome/Connect, Home, Songs, Albums, Artists, Favorites,
Playlists, Search + подсказки, Album/Artist/Playlist detail, Settings,
изменение accent, серверное меню, контекстное меню, Queue, Lyrics,
синхронизированные lyrics (seek, автоскролл, ручной browsing), Now Playing
горизонтальный и вертикальный, адаптив 820×700 и 800×600.

---

## 8. Что осталось / возможные следующие шаги

- Windows:
  - реализовать аудиовыход (WASAPI / Media Foundation / GStreamer);
  - заменить `xdg-open` на Windows-аналог для Download;
  - добавить Windows-иконку/манифест (`.syso`) и, при необходимости, installer;
  - проверить запуск на реальной Windows (и при желании под Wine);
- Linux/UI:
  - проверить реальное воспроизведение/перемотку/crossfade/MPRIS на
    реальном сервере и реальном GPU/аудиоустройстве (в Xvfb/llvmpipe
    проверялась только UI-логика и mock API);
  - при желании довести Settings до модальной панели как в оригинальном
    macOS-клиенте;
  - при желании добавить недостающие экраны/функции из плана: Made For You,
    Radar, Wrapped, Downloads (сейчас placeholder-страницы), CRUD плейлистов,
    локальный индекс, офлайн и т.д.
- Git: изменения лежат в ветке `gio-migration`, не закоммичены; в корне
  репозитория `linux/` изначально был неотслеживаемым (проверять
  `git status` перед коммитом).

---

## 9. Продолжение работы (следующий этап)

### Новые backend-пакеты

- **`internal/history`** — локальная история прослушиваний и статистика
  Wrapped: `PlayRecord`, `Store` (`play-history.json`, atomic write `0600`,
  retention 400 дней, максимум 8000 записей, дедупликация подряд идущих
  песен в окне 30 с), `ComputeStats`/`Stats` за месяц/год (total plays,
  минуты, уникальные песни/артисты/альбомы/жанры, top-списки с сортировкой,
  FavoriteGenre/FavoriteArtist, Personality). Тесты + `-race`.
- **`internal/downloads`** — менеджер реальных загрузок без внешних
  зависимостей: `Manager`, `Job`, `Enqueue`/`EnqueueBatch`, очередь с
  `MaxConcurrent` (по умолчанию 2), дедупликация, персистентность
  `downloads.json` (atomic write, восстановление `downloading -> waiting`),
  HTTP Range/206/200/416, `.part` + атомарное переименование, прогресс,
  pause/resume/cancel/retry/remove/clear/delete-all, `LocalPath`,
  безопасные имена файлов, проверка свободного места. Тесты + `-race`.
- **`internal/discover`** — генератор Made For You: `Mix`, `Preferences`,
  `Input`, `Generate`/`GenerateSnapshot`, `MixByID`, `PaletteFor`,
  `EnergyScore`; детерминированные миксы `time` (утро/день/вечер/ночь),
  `mood` (Chill/Focus/Feel Good/Energy), `genre` (топ-жанры, excluded/manual),
  `discovery` (мало прослушанные, не starred, не более 2 треков на артиста),
  `retrospective` (starred/часто играемые/высокий рейтинг). Без глобального
  `math/rand`, порядок стабилен. Тесты + `-race`.
- **`internal/subsonic`** — добавлены `CreatePlaylist`, `UpdatePlaylist`,
  `DeletePlaylist` (повторяющиеся `songId`/`songIdToAdd`/`songIndexToRemove`,
  разбор `playlist`/`playlists`-ответа, инвалидация кэша только при успехе),
  тесты на параметры/ошибки/инвалидацию.
- **`internal/appcore`** — новые файлы `downloads.go`, `playlists.go`,
  `wrapped.go`, `made.go` и правки `app.go`/`actions.go`/`library.go`:
  - `Snapshot` теперь содержит `Downloads []downloads.Job`,
    `DownloadStats`, `Wrapped WrappedState`, `Mixes []discover.Mix`,
    `MixesReady`;
  - реальные `DownloadSong`/`DownloadAlbum`/`DownloadPlaylist` (вместо
    `xdg-open`), команды `DownloadPause/Resume/Cancel/Retry/Remove/
    ClearCompleted/DeleteAll`, `DownloadedPath`;
  - воспроизведение локального файла (`file://` URI) для completed-загрузок в
    `playCurrentLocked`/`crossfadeToNextLocked`, seek по локальному файлу;
    на Windows поток запрашивается с `format=mp3`;
  - CRUD-методы плейлистов: `CreatePlaylist`, `RenamePlaylist`,
    `UpdatePlaylist`, `DeletePlaylist`, `AddSongsToPlaylist`,
    `RemovePlaylistIndexes`, `AddSongToPlaylist` с обновлением списка,
    открытого detail и истории;
  - запись каждого старта трека в историю, `WrappedState`, `SetWrappedPeriod`,
    `ShiftWrappedPeriod`, `ResetWrappedPeriod`;
  - генерация миксов при открытии `made`, `RegenerateMixes`, сброс при
    перезагрузке библиотеки/смене сервера;
  - маршруты `made`, `wrapped`, `downloads` больше не placeholder (кроме
    `radar`).
  - Тесты: `wrapped_test.go`, `made_test.go`, `playlists_test.go`.
- **`internal/audio` (Windows)** — реальный аудиовыход:
  - `player_windows.go`, `winmm_windows.go`, `mp3_helpers.go` — HTTP-стрим с
    заголовками/отменой, `go-mp3`, `winmm.dll` `waveOut*` через
    `golang.org/x/sys/windows`, 8 буферов WAVEHDR, программное усиление PCM
    через atomic (для fade/crossfade), два независимых экземпляра,
    `PositionMS` через `waveOutGetPosition(TIME_BYTES)` + оценка `DurationMS`
    по Xing/Info/CBR, `EventEOS`/`EventError` через `Poll`, `SetFakeAudio`;
  - поддержка локальных `file://` файлов и нативный seek перезапуском
    декодера с нужной позиции; сетевой seek по-прежнему через серверный
    `timeOffset`;
  - layout-тесты структур WinMM и тесты helper-функций.
- **`go.mod`** — добавлен `github.com/hajimehoshi/go-mp3 v0.3.4`,
  `golang.org/x/sys` стал прямой зависимостью.

### UI (`ui/gioapp`)

- **Downloads** (`downloads_page.go`): сводка completed/total/active/failed и
  байты, список задач с обложками, прогресс-барами, статусами и действиями
  Pause/Cancel/Resume/Retry/Remove/Delete file (с подтверждением), Play для
  completed (локальное воспроизведение), Clear completed, Delete all (два
  клика), empty state.
- **Wrapped** (`wrapped_page.go`): переключатель Year/Month, prev/next и
  Reset, подпись периода (месяцы на EN/RU), hero с Personality и любимыми
  жанром/артистом, плитки статистики, top songs (клик = play), top artists
  (клик = OpenArtist), top albums (клик = OpenAlbum), top genres, empty state.
- **Made For You** (`made_page.go`): группы For right now / Moods / Genres /
  Discover / Retrospective, карточки с палитрой и коллажем, кнопка Regenerate,
  detail микса с Back, Play/Shuffle, трек-таблицей (heart/рейтинг/ПКМ-меню),
  loading/empty состояния; выбор микса сбрасывается при уходе с маршрута/Esc.
- **Playlists CRUD** (`playlist_modals.go` + `pages.go`/`menus.go`):
  New Playlist, Rename, Delete (с подтверждением), Download, удаление трека
  крестиком в detail, пункт контекстного меню **Add to Playlist…** с
  прокручиваемым списком плейлистов и **New Playlist…**; модалки с backdrop,
  фокусом, Enter/Cancel, закрытием по Esc/клику вне панели; `Frame` рисует
  модалки поверх остальных оверлеев.
- i18n: переводы всех новых строк (загрузки, Wrapped, Made For You, CRUD
  плейлистов, кнопки подтверждений, месяцы, статусы). Исправлена/дополнена
  локализация; добавлены `locale_windows.go` (определение ru-локали через
  `GetUserDefaultLocaleName`) и `locale_other.go`.

### Windows-сборка и платформа

- `packaging/windows/aura.ico`, `packaging/windows/aura.manifest`; сгенерированы
  `cmd/aura/rsrc_windows_386.syso` и `rsrc_windows_amd64.syso` (иконка 6
  размеров + DPI-awareness PerMonitorV2 + common controls v6 + longPathAware).
- `Makefile`: цели `windows` (386 по умолчанию), `windows-386`, `windows-amd64`.
- `ui/gioapp/app.go`: `app.ID` — `dev.adrbn.Aura.Windows` на Windows,
  `dev.adrbn.Aura.Linux` на Linux; ошибки пишутся в
  `%LocalAppData%\aura\aura.log` (плюс stderr) через `log_windows.go`.
- `internal/subsonic/client.go`: имя клиента `Aura for Windows` на Windows.
- `internal/secrets/store_test.go`: проверка POSIX-прав пропускается на Windows.
- Пересобран `win-x86/aura.exe` (15 МБ, PE32 i386, GUI, с `.rsrc`-ресурсами,
  `-s -w`). Дополнительно проверена кросс-сборка `windows/amd64`.

### Проверки

- `go test ./...` — OK; `go test -race ./internal/...` — OK; `go vet ./...` — OK.
- `go build -o bin/aura ./cmd/aura` — OK.
- `GOOS=windows GOARCH=386 CGO_ENABLED=0 go build ./...` и `GOARCH=amd64` —
  OK; `make windows-386` — OK.
- Headless smoke под Xvfb + `/tmp/mock_navidrome.py` (изолированные
  `XDG_*`): проверены Home, Made For You (миксы и detail), Wrapped (пустое
  состояние и статистика после прослушивания), Downloads (реальная загрузка
  8 треков плейлиста в `DownloadsDir`, completed-статусы и Play), Playlists
  (New Playlist модалка, detail с Play/Shuffle/Download/Rename/Delete и
  удалением треков), контекстные меню/переходы.
- Запуск Windows-exe под Wine в headless Xvfb упёрся в падение Gio
  (`GetPointerInfo failed` в Wine) до отрисовки окна — это ограничение
  Wine/Xvfb, не проверка реального Windows; на реальной Windows/Wine с
  рабочим указателем запуск не проверялся.

### Что осталось

- Radar и внешние сервисы (Deezer, Last.fm/ListenBrainz, MusicBrainz,
  slskd/Soulseek, Gemini-переводы, share-ссылки).
- Settings: пока только Servers/Playback/Accent; нет языка в UI, выбора
  качества потока, удаления серверов, API key/headers, scrobble, EQ/ReplayGain.
- Плейлисты: папки/pinned/сортировка/reorder/Undo, полный менеджер загрузок
  библиотеки, офлайн-библиотека и локальный SQLite/FTS-индекс.
- Windows: реальный запуск/звук на физической Windows, SMTC/медиа-клавиши,
  lossless-декодеры (сейчас MP3-транскод), installer.
- Linux: проверка реального звука/MPRIS на физическом аудиоустройстве;
  добавить UI для настроек и Radar.

---

## 10. Настройки официального Aura + UI-правки

- **Config/Secrets/Subsonic/Discover**: добавлены поля официальных настроек
  (качество потока/загрузок, ReplayGain, scrobble+порог, crossfade 3/6/9/12,
  lyrics offset/karaoke, offline mode, cache enabled/max size, beta features,
  slskd, Last.fm, ListenBrainz, Wrapped on Home, Radar, Home title/stats/section
  order, music folders, cover size, MixPreferences, lyrics server), глобальные
  секреты (`secrets.GlobalKey`: Last.fm/Gemini/slskd/File Browser), API
  `GetGenres`, `GetMusicFolders`, `GetScanStatus`, `StartScan`, musicFolderId в
  запросах, лимит/прунинг disk-кэша, ReplayGain в Song, `DisabledMoods` в
  discover.
- **appcore**: все сеттеры настроек; реальные эффекты — ReplayGain factor,
  scrobble по порогу, offline-блокировка сети, кэш/скан/жанры/папки, Last.fm
  user.getinfo, Gemini key check, File Browser login test, slskd, логи (кольцо
  200), home section order/random albums/Wrapped on Home, выбор качества
  загрузок (stream mp3 для сжатых, download для lossless), Logout, OpenURL.
- **Settings UI** (`ui/gioapp/settings_page.go`): панель из 13 разделов
  (Servers, Playback, Lyrics, Library, Home, Downloads, Made For You, Last.fm,
  Release Radar, Appearance, Lyrics Translation, Developer, About) с левым
  сайдбаром, скроллом контента, адаптивом, модалками/оверлеями, Copy/Clear
  логов, Confirm-действиями, 182 новыми RU-переводами.
- **Тема/интерфейс**: палитра System/Light/Dark с переключением
  `applyThemePalette` (плеер/Now Playing/правая панель остаются тёмными),
  Cover Size Small/Medium/Large для сеток и полок, Home-заголовок/статистика/
  Wrapped-карточка/полный порядок секций (Up Next, Recently Played, Recently
  Added, Frequently Played, Random Albums, Favorite Songs, Favorite Artists).
- **Поиск и история**: подсказки поиска и строки песен в результатах открывают
  страницу объекта (`OpenSuggestion`/`OpenSong` — альбом/артист) без
  автовоспроизведения; кнопки назад/вперёд всегда видны на фиксированных
  местах `< > [collapse]` и приглушаются при недоступности.
- **Фон Now Playing**: обложка запрашивается в 640px, размытие повышено с
  14×14 до 96×96 — монотонные обложки выглядят плавнее.
- Проверки: `go test ./...`, `go test -race ./internal/...`, `go vet ./...`,
  linux/windows 386+amd64 сборки, Xvfb smoke (Home, Settings все разделы,
  Light-тема, поиск → альбом, история); пересобран `win-x86/aura.exe` 16 МБ.
