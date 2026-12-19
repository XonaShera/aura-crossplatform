//go:build !windows

package desktop

import (
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestPlaybackStatus(t *testing.T) {
	if got := playbackStatus(State{}); got != "Stopped" {
		t.Fatalf("empty status = %q", got)
	}
	song := &subsonic.Song{ID: "x"}
	if got := playbackStatus(State{Song: song, Playing: true}); got != "Playing" {
		t.Fatalf("playing status = %q", got)
	}
	if got := playbackStatus(State{Song: song}); got != "Paused" {
		t.Fatalf("paused status = %q", got)
	}
}

func TestMetadataAndTrackPath(t *testing.T) {
	song := &subsonic.Song{ID: "a/b-c", Title: "Song", Artist: "Artist", Album: "Album"}
	meta := metadataFor(State{Song: song, DurationMS: 5000, ArtURL: "file:///tmp/art.png"})
	if meta["xesam:title"].Value() != "Song" {
		t.Fatalf("title = %v", meta["xesam:title"].Value())
	}
	if meta["mpris:artUrl"].Value() != "file:///tmp/art.png" {
		t.Fatalf("artUrl = %v", meta["mpris:artUrl"].Value())
	}
	if meta["mpris:length"].Value() != int64(5000000) {
		t.Fatalf("length = %v", meta["mpris:length"].Value())
	}
	path := trackPath(song)
	if !path.IsValid() {
		t.Fatalf("invalid object path: %q", path)
	}
	if string(path) != "/dev/adrbn/aura/track/a_b_c" {
		t.Fatalf("path = %q", path)
	}
}
