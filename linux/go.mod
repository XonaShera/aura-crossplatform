module github.com/noanGit/aura-crossplatform/linux

go 1.27.5

require (
	gioui.org v0.10.3
	github.com/godbus/dbus/v5 v5.2.4
	github.com/hajimehoshi/go-mp3 v0.3.4
	github.com/mewkiz/flac v1.0.14
	golang.org/x/image v0.26.0
	golang.org/x/sys v0.39.0
)

require (
	gioui.org/shader v1.0.9 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/icza/bitio v1.1.0 // indirect
	github.com/mewkiz/pkg v0.0.0-20250417130911-3f050ff8c56d // indirect
	github.com/mewpkg/term v0.0.0-20241026122259-37a80af23985 // indirect
	golang.org/x/exp/shiny v0.0.0-20250408133849-7e4ce0ab07d0 // indirect
	golang.org/x/net v0.48.0 // indirect
	golang.org/x/text v0.32.0 // indirect
)

// Local patch: tolerate GetPointerInfo failures (Wine/older pointer stacks).
replace gioui.org => ./third_party/gioui

// Vulkan shader bytecode must also be published on Windows.
replace gioui.org/shader => ./third_party/shader
