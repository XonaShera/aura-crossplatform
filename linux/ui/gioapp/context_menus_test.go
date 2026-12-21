package gioapp

import (
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/downloads"
	"github.com/noanGit/aura-crossplatform/linux/internal/songlink"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestAlbumAndArtistStarredHelpersUseOverridesAndLists(t *testing.T) {
	album := subsonic.Album{ID: "al1"}
	artist := subsonic.Artist{ID: "ar1"}
	snap := appcore.Snapshot{
		AlbumFavOverrides:  map[string]bool{"al1": true},
		ArtistFavOverrides: map[string]bool{"ar1": true},
	}
	if !albumStarred(album, snap) {
		t.Fatal("album override true should win")
	}
	if !artistStarred(artist, snap) {
		t.Fatal("artist override true should win")
	}
	snap.AlbumFavOverrides["al1"] = false
	snap.ArtistFavOverrides["ar1"] = false
	if albumStarred(album, snap) || artistStarred(artist, snap) {
		t.Fatal("override false should hide stale starred values")
	}
	snap = appcore.Snapshot{
		LibraryStarred: subsonic.Starred2{
			Albums:  []subsonic.Album{{ID: "al2"}},
			Artists: []subsonic.Artist{{ID: "ar2"}},
		},
	}
	if !albumStarred(subsonic.Album{ID: "al2"}, snap) || !artistStarred(subsonic.Artist{ID: "ar2"}, snap) {
		t.Fatal("starred lists should mark items")
	}
}

func TestAlbumDownloadsCompleteRequiresEverySong(t *testing.T) {
	album := subsonic.Album{ID: "al1", SongCount: 2}
	snap := appcore.Snapshot{
		Downloads: []downloads.Job{{
			ID: "s1", SongID: "s1", Group: "album:al1", Status: downloads.StatusCompleted,
		}},
		LibrarySongs:      []subsonic.Song{{ID: "s2", AlbumID: "al1"}},
		DownloadedSongIDs: map[string]bool{"s2": true},
	}
	if !albumDownloadsComplete(album, snap) {
		t.Fatal("album with every song downloaded should be complete")
	}
	snap.DownloadedSongIDs = map[string]bool{}
	if albumDownloadsComplete(album, snap) {
		t.Fatal("missing one song should not count as complete")
	}
	if albumDownloadsComplete(subsonic.Album{ID: "al1"}, snap) {
		t.Fatal("unknown song count should not count as complete")
	}
}

func TestSharePlatformRowsOrderAndStates(t *testing.T) {
	links := songlink.SongLinks{
		PageURL:    "https://song.link/i/1",
		Spotify:    &songlink.PlatformLink{URL: "https://open.spotify.com/search/x", IsSearch: true},
		AppleMusic: &songlink.PlatformLink{URL: "https://music.apple.com/x"},
	}
	rows := sharePlatformRows(links)
	if len(rows) != 6 {
		t.Fatalf("rows = %#v", rows)
	}
	wantNames := []string{"Spotify", "Apple Music", "YouTube Music", "Deezer", "Yandex Music", "Universal Link"}
	for i, want := range wantNames {
		if rows[i].name != want {
			t.Fatalf("row %d name = %q, want %q", i, rows[i].name, want)
		}
	}
	if rows[0].link == nil || !rows[0].link.IsSearch {
		t.Fatalf("spotify row = %#v", rows[0].link)
	}
	if rows[1].link == nil || rows[1].link.IsSearch {
		t.Fatalf("apple row = %#v", rows[1].link)
	}
	if rows[3].link != nil {
		t.Fatalf("deezer should be unavailable: %#v", rows[3].link)
	}
	if rows[5].link == nil || rows[5].link.URL != "https://song.link/i/1" {
		t.Fatalf("universal row = %#v", rows[5].link)
	}
}
