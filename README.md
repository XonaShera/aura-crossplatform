# Aura Crossplatform

Кроссплатформенная версия музыкального клиента Aura для Navidrome/Subsonic на Go + Gio (Linux и Windows).

## Структура

- `linux/` — Go-модуль `github.com/adrbn/aura/linux`: исходники, ассеты, шрифты, иконки, `third_party/gioui` с локальным патчем для Windows.
- `win-x86/aura.exe` — готовая Windows x86 GUI-сборка (без cgo).
- `aura_done_list.md` — история переноса, список сделанного и известные ограничения.
- Подробности по архитектуре и функциям — в `linux/README.md`.

## Сборка

```sh
cd linux
go test ./...
go vet ./...
go build -o bin/aura ./cmd/aura

# Windows (чистый Go, без cgo)
make windows-386       # -> ../win-x86/aura.exe
make windows-amd64     # -> ../win-x64/aura.exe
```

## Возможности

- Подключение к Navidrome/Subsonic, библиотека, поиск, плейлисты, избранное, очередь.
- Плеер: fade, crossfade, громкость, Now Playing с синхронизированными lyrics (LRCLIB).
- Made For You, Wrapped, Downloads/локальное воспроизведение, CRUD плейлистов.
- Полная панель настроек в стиле официального Aura и MPRIS на Linux.

Исходники оригинального Apple/Swift-клиента Aura не входят в этот репозиторий и используются только как эталон поведения.
