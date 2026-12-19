//go:build linux && aura_static

package appcore

import (
	"strings"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func linuxStaticLosslessQuality(cfg config.Config) bool {
	return cfg.MaxBitRate == 0 || strings.EqualFold(strings.TrimSpace(cfg.StreamQuality), "lossless")
}

// streamFormatForSong selects the Linux static stream format. The pure-Go
// player decodes MP3 and FLAC natively: at Lossless quality, original FLAC and
// MP3 streams are requested as raw files; everything else is transcoded to MP3
// by the server at the configured bitrate.
func streamFormatForSong(song subsonic.Song, cfg config.Config) string {
	if linuxStaticLosslessQuality(cfg) && (isFLACSong(song) || isMP3Song(song)) {
		return "raw"
	}
	return "mp3"
}

// tryPlayerSeekFirst decides whether to seek inside the player instead of
// asking the server for a timeOffset stream. Direct raw streams (MP3, and
// lossless FLAC) ignore timeOffset on Navidrome, so the pure-Go player has to
// reopen and decode/discard to the target. Transcodes honor timeOffset.
func tryPlayerSeekFirst(song subsonic.Song, cfg config.Config) bool {
	if isMP3Song(song) {
		return true
	}
	return isFLACSong(song) && linuxStaticLosslessQuality(cfg)
}
