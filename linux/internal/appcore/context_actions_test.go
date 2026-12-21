package appcore

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/songlink"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestAlbumAndArtistFavoritesUpdateState(t *testing.T) {
	a := newTestApp(t)
	album := subsonic.Album{ID: "al1", Name: "Album"}
	artist := subsonic.Artist{ID: "ar1", Name: "Artist"}
	a.mu.Lock()
	a.libraryAlbums = []subsonic.Album{album}
	a.libraryArtists = []subsonic.Artist{artist}
	a.setAlbumStarredLocked(album, true)
	a.setArtistStarredLocked(artist, true)
	a.mu.Unlock()

	snap := a.Snapshot()
	if !snap.AlbumFavOverrides["al1"] || !snap.ArtistFavOverrides["ar1"] {
		t.Fatalf("overrides = %#v / %#v", snap.AlbumFavOverrides, snap.ArtistFavOverrides)
	}
	if len(snap.LibraryStarred.Albums) != 1 || snap.LibraryStarred.Albums[0].ID != "al1" {
		t.Fatalf("starred albums = %#v", snap.LibraryStarred.Albums)
	}
	if len(snap.LibraryStarred.Artists) != 1 || snap.LibraryStarred.Artists[0].ID != "ar1" {
		t.Fatalf("starred artists = %#v", snap.LibraryStarred.Artists)
	}
	if snap.LibraryAlbums[0].Starred == "" || snap.LibraryArtists[0].Starred == "" {
		t.Fatalf("library starred marks not updated: %#v %#v", snap.LibraryAlbums[0], snap.LibraryArtists[0])
	}

	a.mu.Lock()
	a.setAlbumStarredLocked(album, false)
	a.setArtistStarredLocked(artist, false)
	a.mu.Unlock()
	snap = a.Snapshot()
	if snap.AlbumFavOverrides["al1"] || snap.ArtistFavOverrides["ar1"] {
		t.Fatalf("overrides after unstar = %#v / %#v", snap.AlbumFavOverrides, snap.ArtistFavOverrides)
	}
	if len(snap.LibraryStarred.Albums) != 0 || len(snap.LibraryStarred.Artists) != 0 {
		t.Fatalf("starred lists after unstar = %#v / %#v", snap.LibraryStarred.Albums, snap.LibraryStarred.Artists)
	}
}

func TestQueueSongsPreservesOrderForPlayNextAndAppend(t *testing.T) {
	a := newTestApp(t)
	cur := subsonic.Song{ID: "cur", Title: "Current"}
	a.queue.Append(cur)
	a.currentSong = &cur
	songs := []subsonic.Song{{ID: "s1", Title: "One"}, {ID: "s2", Title: "Two"}}

	a.queueSongs(songs, true)
	got := a.Snapshot().Queue
	if len(got) != 3 || got[0].ID != "cur" || got[1].ID != "s1" || got[2].ID != "s2" {
		t.Fatalf("play next queue = %#v", got)
	}

	a.queueSongs([]subsonic.Song{{ID: "s3", Title: "Three"}}, false)
	got = a.Snapshot().Queue
	if len(got) != 4 || got[3].ID != "s3" {
		t.Fatalf("appended queue = %#v", got)
	}
}

type shareTestTransport struct {
	mu       sync.Mutex
	itunes   *url.URL
	deezer   *url.URL
	requests map[string]int
}

func (t *shareTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	if t.requests == nil {
		t.requests = map[string]int{}
	}
	t.requests[req.URL.Host]++
	t.mu.Unlock()
	target := t.itunes
	if req.URL.Host == "api.deezer.com" {
		target = t.deezer
	}
	next := req.Clone(req.Context())
	next.URL.Scheme = target.Scheme
	next.URL.Host = target.Host
	next.Host = target.Host
	return http.DefaultTransport.RoundTrip(next)
}

func newShareTestApp(t *testing.T) (*App, *shareTestTransport) {
	t.Helper()
	itunes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resultCount": 1,
			"results": []map[string]any{{
				"trackId":      99,
				"trackName":    "Cool Song",
				"artistName":   "Alesso",
				"trackViewUrl": "https://music.apple.com/us/album/x/99?i=99&uo=4",
			}},
		})
	}))
	t.Cleanup(itunes.Close)
	deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{
				"id":     7,
				"title":  "Cool Song",
				"link":   "https://www.deezer.com/track/7",
				"artist": map[string]any{"name": "Alesso"},
			}},
		})
	}))
	t.Cleanup(deezer.Close)
	itURL, _ := url.Parse(itunes.URL)
	dzURL, _ := url.Parse(deezer.URL)
	tr := &shareTestTransport{itunes: itURL, deezer: dzURL}
	a := newTestApp(t)
	a.songLinks = songlink.NewServiceWithHTTPClient(&http.Client{Transport: tr, Timeout: 5 * time.Second})
	return a, tr
}

func waitSnapshot(t *testing.T, a *App, ok func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap := a.Snapshot()
		if ok(snap) {
			return snap
		}
		time.Sleep(10 * time.Millisecond)
	}
	snap := a.Snapshot()
	t.Fatalf("condition not reached; snapshot share=%#v clipboard=%q note=%q", snap.Share, snap.ClipboardText, snap.Note)
	return snap
}

func TestShareSongResolvesLinks(t *testing.T) {
	a, _ := newShareTestApp(t)
	song := subsonic.Song{ID: "s1", Title: "Cool Song", Artist: "Alesso"}
	a.ShareSong(song)
	snap := waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Share.SongID == "s1" && !s.Share.Loading
	})
	if snap.Share.Links.PageURL != "https://song.link/i/99" {
		t.Fatalf("page URL = %q", snap.Share.Links.PageURL)
	}
	if snap.Share.Links.AppleMusic == nil || snap.Share.Links.Deezer == nil {
		t.Fatalf("links = %#v", snap.Share.Links)
	}
}

func TestCopySongLinkUsesUniversalLink(t *testing.T) {
	a, tr := newShareTestApp(t)
	song := subsonic.Song{ID: "s1", Title: "Cool Song", Artist: "Alesso"}
	a.CopySongLink(song)
	snap := waitSnapshot(t, a, func(s Snapshot) bool { return s.ClipboardSeq > 0 })
	if snap.ClipboardText != "https://song.link/i/99" {
		t.Fatalf("clipboard = %q", snap.ClipboardText)
	}
	if snap.Note != "Link copied" {
		t.Fatalf("note = %q", snap.Note)
	}
	tr.mu.Lock()
	itunesHits := tr.requests["itunes.apple.com"]
	tr.mu.Unlock()
	if itunesHits == 0 {
		t.Fatal("expected the iTunes catalogue to be queried")
	}
}

func TestCombineFavoriteSongsDeduplicates(t *testing.T) {
	fav := []subsonic.Song{
		{ID: "s1", Title: "One"},
		{ID: "s2", Title: "Two"},
	}
	albumSongs := [][]subsonic.Song{
		{
			{ID: "s2", Title: "Two"},
			{ID: "s3", Title: "Three"},
		},
		{
			{ID: "s3", Title: "Three"},
			{ID: "s4", Title: "Four"},
		},
	}
	got := combineFavoriteSongs(fav, albumSongs)
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4: %#v", len(got), got)
	}
	want := []string{"s1", "s2", "s3", "s4"}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("got[%d].ID = %q, want %q", i, got[i].ID, id)
		}
	}
}

func TestPlayFavoritesIncludesAlbumsFallbackAndOverrides(t *testing.T) {
	a, _ := newShareTestApp(t)
	a.mu.Lock()
	a.client = nil // force fallback to cached librarySongs
	a.libraryStarred = subsonic.Starred2{
		Songs: []subsonic.Song{
			{ID: "s1", Title: "Fav Song"},
			{ID: "s2", Title: "Unstarred Song"},
		},
		Albums: []subsonic.Album{
			{ID: "al1", Name: "Fav Album"},
			{ID: "al2", Name: "Unstarred Album"},
		},
	}
	a.librarySongs = []subsonic.Song{
		{ID: "s1", AlbumID: "al1", Title: "Fav Song"},
		{ID: "s3", AlbumID: "al1", Title: "Album Track"},
		{ID: "s4", AlbumID: "al2", Title: "Skip Track"},
	}
	a.favOverrides = map[string]bool{"s2": false}
	a.albumFavOverrides = map[string]bool{"al2": false}
	a.mu.Unlock()

	a.PlayFavorites(false)
	snap := a.Snapshot()
	if len(snap.Queue) != 2 {
		t.Fatalf("queue len = %d, want 2: %#v", len(snap.Queue), snap.Queue)
	}
	if snap.Queue[0].ID != "s1" || snap.Queue[1].ID != "s3" {
		t.Fatalf("queue = [%s, %s], want [s1, s3]", snap.Queue[0].ID, snap.Queue[1].ID)
	}

	a.PlayFavorites(true)
	snap = a.Snapshot()
	if !snap.Shuffle {
		t.Fatal("expected shuffle to be enabled")
	}
	if len(snap.Queue) != 2 {
		t.Fatalf("shuffled queue len = %d, want 2", len(snap.Queue))
	}
}

func TestPlayFavoritesShuffleStartsRandomly(t *testing.T) {
	a, _ := newShareTestApp(t)
	songs := make([]subsonic.Song, 20)
	for i := range songs {
		songs[i] = subsonic.Song{ID: string(rune('a' + i)), Title: "Song"}
	}
	a.mu.Lock()
	a.client = nil
	a.libraryStarred = subsonic.Starred2{Songs: songs}
	a.mu.Unlock()

	firstIDs := map[string]bool{}
	for range 20 {
		a.PlayFavorites(true)
		snap := a.Snapshot()
		if len(snap.Queue) != len(songs) {
			t.Fatalf("queue len = %d, want %d", len(snap.Queue), len(songs))
		}
		firstIDs[snap.Queue[0].ID] = true
	}
	if len(firstIDs) < 2 {
		t.Fatalf("expected random starting tracks across shuffles, got only %v", firstIDs)
	}
}
