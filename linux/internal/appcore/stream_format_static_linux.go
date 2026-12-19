//go:build linux && aura_static

package appcore

// The static Linux build uses the pure-Go MP3 decoder, so ask the server for
// an MP3 transcode instead of the native container.
func streamFormat() string { return "mp3" }
