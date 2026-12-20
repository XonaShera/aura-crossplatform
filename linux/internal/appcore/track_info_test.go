package appcore

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestGetTrackInfoFetchesSongDetails(t *testing.T) {
	var mu sync.Mutex
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/rest/getSong") {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		gotID = r.URL.Query().Get("id")
		mu.Unlock()
		writeSubsonicOK(w, map[string]any{
			"song": map[string]any{
				"id":          "s1",
				"title":       "Detailed Title",
				"album":       "Album",
				"albumId":     "al1",
				"artist":      "Artist",
				"artistId":    "ar1",
				"artists":     []map[string]any{{"id": "ar1", "name": "Artist"}, {"id": "ar2", "name": "Guest"}},
				"track":       7,
				"discNumber":  2,
				"year":        1999,
				"genre":       "Rock",
				"duration":    245,
				"bitRate":     320,
				"suffix":      "mp3",
				"contentType": "audio/mpeg",
				"size":        12345678,
				"path":        "/music/a.mp3",
				"playCount":   4,
				"userRating":  5,
			},
		})
	}))
	defer srv.Close()

	a := newTestApp(t)
	a.mu.Lock()
	a.client = subsonic.NewClient(subsonic.Server{URL: srv.URL, Username: "demo", Password: "secret"})
	a.mu.Unlock()

	local := subsonic.Song{ID: "s1", Title: "Local", Artist: "Old Artist", CoverArt: "cover-1"}
	a.GetTrackInfo(local)
	if snap := a.Snapshot(); snap.TrackInfo.SongID != "s1" {
		t.Fatalf("track info state not published immediately: %#v", snap.TrackInfo)
	}

	deadline := time.Now().Add(2 * time.Second)
	var snap Snapshot
	for {
		snap = a.Snapshot()
		if !snap.TrackInfo.Loading && snap.TrackInfo.Song.Title == "Detailed Title" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("track info did not load: %#v", snap.TrackInfo)
		}
		time.Sleep(10 * time.Millisecond)
	}
	got := snap.TrackInfo.Song
	if got.Album != "Album" || got.AlbumID != "al1" || got.ArtistID != "ar1" || len(got.Artists) != 2 {
		t.Fatalf("identity fields = %#v", got)
	}
	if got.Track != 7 || got.DiscNumber != 2 || got.Year != 1999 || got.Genre != "Rock" || got.Duration != 245 {
		t.Fatalf("track metadata = %#v", got)
	}
	if got.BitRate != 320 || got.Suffix != "mp3" || got.ContentType != "audio/mpeg" || got.Size != 12345678 || got.Path != "/music/a.mp3" {
		t.Fatalf("file metadata = %#v", got)
	}
	if got.PlayCount != 4 || got.UserRating != 5 {
		t.Fatalf("usage metadata = %#v", got)
	}
	if got.CoverArt != "cover-1" {
		t.Fatalf("merge lost local cover: %q", got.CoverArt)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotID != "s1" {
		t.Fatalf("getSong id = %q, want s1", gotID)
	}
}

func TestGetTrackInfoWithoutClientKeepsLocalSong(t *testing.T) {
	a := newTestApp(t)
	local := subsonic.Song{ID: "s2", Title: "Local Title", Artist: "Artist"}
	a.GetTrackInfo(local)
	snap := a.Snapshot()
	if snap.TrackInfo.SongID != "s2" || snap.TrackInfo.Song.Title != "Local Title" || snap.TrackInfo.Loading || snap.TrackInfo.Error != "" {
		t.Fatalf("offline track info = %#v", snap.TrackInfo)
	}
}

func TestMergeTrackInfoSongKeepsKnownFields(t *testing.T) {
	base := subsonic.Song{ID: "s1", Title: "Old", Album: "Album", Path: "/known/path", Size: 100, CoverArt: "cover"}
	merged := mergeTrackInfoSong(base, subsonic.Song{ID: "s1", Title: "New"})
	if merged.Title != "New" || merged.Album != "Album" || merged.Path != "/known/path" || merged.Size != 100 || merged.CoverArt != "cover" {
		t.Fatalf("merged song = %#v", merged)
	}
}
