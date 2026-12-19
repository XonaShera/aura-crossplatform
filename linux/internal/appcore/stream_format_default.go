//go:build !windows && (!linux || !aura_static)

package appcore

import (
	"github.com/noanGit/aura-crossplatform/linux/internal/config"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// streamFormatForSong selects the stream container requested from the server.
// Linux (GStreamer / static pure-Go) keeps the existing server defaults.
func streamFormatForSong(song subsonic.Song, cfg config.Config) string {
	return ""
}

// tryPlayerSeekFirst keeps Linux network seeking on the player/server fallback
// path it has always used.
func tryPlayerSeekFirst(song subsonic.Song, cfg config.Config) bool {
	return true
}
