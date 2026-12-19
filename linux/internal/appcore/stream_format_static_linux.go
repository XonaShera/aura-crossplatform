//go:build linux && aura_static

package appcore

import (
	"github.com/adrbn/aura/linux/internal/config"
	"github.com/adrbn/aura/linux/internal/subsonic"
)

// The static Linux build uses the pure-Go MP3 decoder, so ask the server for
// an MP3 transcode instead of the native container.
func streamFormatForSong(song subsonic.Song, cfg config.Config) string {
	return "mp3"
}

func tryPlayerSeekFirst(song subsonic.Song, cfg config.Config) bool {
	return true
}
