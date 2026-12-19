//go:build !linux || !aura_static

package appcore

import "runtime"

// streamFormat selects the stream container requested from the server. The
// Windows backend decodes MP3 via a pure-Go decoder, so ask the server to
// transcode to MP3 there. Linux keeps the server default (handled by
// GStreamer).
func streamFormat() string {
	if runtime.GOOS == "windows" {
		return "mp3"
	}
	return ""
}
