.PHONY: build test vet fmt run windows windows-386 windows-amd64

build:
	go build -o bin/aura ./cmd/aura

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w internal ui cmd

run: build
	./bin/aura

# Cross-compile the pure-Go Windows build (no cgo). Resource files in
# cmd/aura/rsrc_windows_*.syso embed the icon and DPI-aware manifest.
windows: windows-386

windows-386:
	GOOS=windows GOARCH=386 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o ../win-x86/aura.exe ./cmd/aura

windows-amd64:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o ../win-x64/aura.exe ./cmd/aura
