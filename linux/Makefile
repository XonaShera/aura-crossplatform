.PHONY: build static test vet fmt run install desktop-install windows windows-386 windows-amd64

build:
	go build -o bin/aura ./cmd/aura

static:
	./scripts/build-static.sh bin/aura

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w internal ui cmd

run: build
	./bin/aura

PREFIX ?= $(HOME)/.local

install: build
	install -Dm755 bin/aura "$(DESTDIR)$(PREFIX)/bin/aura"
	install -Dm644 packaging/dev.noan.Aura.Crossplatform.desktop \
		"$(DESTDIR)$(PREFIX)/share/applications/dev.noan.Aura.Crossplatform.desktop"
	for s in 16 32 48 64 128 256 512 1024; do \
		install -Dm644 "packaging/icons/aura_$$s.png" \
			"$(DESTDIR)$(PREFIX)/share/icons/hicolor/$${s}x$${s}/apps/aura.png"; \
	done

# Install a user-level .desktop entry pointing at this checkout's bin/aura.
desktop-install:
	mkdir -p "$(HOME)/.local/share/applications"
	# Drop the legacy pre-rebrand launcher so Wayland shells match the app ID.
	rm -f "$(HOME)/.local/share/applications/dev.adrbn.Aura.Linux.desktop"
	sed 's|^Exec=.*|Exec=$(CURDIR)/bin/aura %u|' packaging/dev.noan.Aura.Crossplatform.desktop \
		> "$(HOME)/.local/share/applications/dev.noan.Aura.Crossplatform.desktop"
	chmod 644 "$(HOME)/.local/share/applications/dev.noan.Aura.Crossplatform.desktop"
	for s in 16 32 48 64 128 256 512 1024; do \
		install -Dm644 "packaging/icons/aura_$$s.png" \
			"$(HOME)/.local/share/icons/hicolor/$${s}x$${s}/apps/aura.png"; \
	done
	-command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$(HOME)/.local/share/applications" >/dev/null
	-command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "$(HOME)/.local/share/icons/hicolor" >/dev/null 2>&1
	-command -v kbuildsycoca6 >/dev/null 2>&1 && kbuildsycoca6 >/dev/null 2>&1

# Cross-compile the Windows build with Vulkan through Zig's C toolchain.
# Resource files in cmd/aura/rsrc_windows_*.syso embed the icon and DPI-aware
# manifest.
windows: windows-386

windows-386:
	CGO_ENABLED=1 GOOS=windows GOARCH=386 CC="zig cc -target x86-windows-gnu" go build -ldflags="-H=windowsgui -s -w -extldflags=-Wl,--subsystem,windows" -o ../win-x86/aura.exe ./cmd/aura

windows-amd64:
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" go build -ldflags="-H=windowsgui -s -w -extldflags=-Wl,--subsystem,windows" -o ../win-x64/aura.exe ./cmd/aura
