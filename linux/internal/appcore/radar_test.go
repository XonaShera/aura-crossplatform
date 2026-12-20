package appcore

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func waitForRadar(t *testing.T, a *App, timeout time.Duration, done func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		snap := a.Snapshot()
		if done(snap) {
			return snap
		}
		if time.Now().After(deadline) {
			t.Fatalf("radar state did not settle: %#v", snap.Radar)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func newMockRadarBackends(t *testing.T, hasAlbum bool) (string, string) {
	t.Helper()
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/rest/getAlbumList2"):
			writeSubsonicOK(w, map[string]any{
				"albumList2": map[string]any{"album": []map[string]any{{
					"id": "al-old", "name": "Old Album", "artist": "Zaoui", "artistId": "ar1", "playCount": 5,
				}}},
			})
		case strings.HasSuffix(path, "/rest/getStarred2"):
			writeSubsonicOK(w, map[string]any{"starred2": map[string]any{}})
		case strings.HasSuffix(path, "/rest/getArtist"):
			albumList := []map[string]any{}
			if hasAlbum {
				albumList = append(albumList, map[string]any{
					"id": "al-roses", "name": "Roses - Single", "artist": "Zaoui", "artistId": "ar1",
				})
			}
			writeSubsonicOK(w, map[string]any{
				"artist": map[string]any{"id": "ar1", "name": "Zaoui", "album": albumList},
			})
		case strings.HasSuffix(path, "/rest/getAlbum"):
			songs := []map[string]any{}
			if r.URL.Query().Get("id") == "al-roses" {
				songs = append(songs, map[string]any{
					"id": "s-roses", "title": "Roses", "artist": "Zaoui", "artistId": "ar1",
					"album": "Roses - Single", "albumId": "al-roses", "created": "2026-09-21T10:00:00Z",
				})
			}
			writeSubsonicOK(w, map[string]any{
				"album": map[string]any{"id": "al-roses", "name": "Roses - Single", "artist": "Zaoui", "song": songs},
			})
		case strings.HasSuffix(path, "/rest/search3"):
			writeSubsonicOK(w, map[string]any{"searchResult3": map[string]any{}})
		default:
			writeSubsonicOK(w, map[string]any{})
		}
	}))
	t.Cleanup(sub.Close)

	deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search/artist":
			_, _ = w.Write([]byte(`{"data":[{"id":42,"name":"Zaoui","nb_fan":1000}]}`))
		case "/artist/42/albums":
			_, _ = w.Write([]byte(`{"data":[{"id":777,"title":"Roses","release_date":"2026-09-20","record_type":"single","cover_medium":"https://cdn.example/250x250-cover.jpg","link":"https://www.deezer.com/album/777"}]}`))
		case "/album/777/tracks":
			_, _ = w.Write([]byte(`{"data":[
				{"id":1,"title":"Roses","duration":180,"preview":"https://cdn.example/preview-1.mp3","track_position":1,"rank":100,"artist":{"name":"Zaoui"}},
				{"id":2,"title":"Petals","duration":170,"preview":"https://cdn.example/preview-2.mp3","track_position":2,"rank":90,"artist":{"name":"Zaoui"}}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(deezer.Close)
	return sub.URL, deezer.URL
}

func attachRadarBackends(a *App, subURL, deezerURL string, hasClient bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.now = func() time.Time {
		return time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	}
	a.server = subsonic.Server{ID: "srv-radar", URL: subURL, Username: "demo", Password: "secret"}
	a.connected = true
	if hasClient {
		a.client = subsonic.NewClient(a.server)
	} else {
		a.client = nil
	}
	httpClient := &http.Client{Timeout: 5 * time.Second}
	a.radarCatalog = &radarCatalogClient{
		baseURL:   deezerURL,
		http:      httpClient,
		spacing:   0,
		artistIDs: map[string]string{},
	}
}

func TestRadarRouteRefreshesAndMatchesLibrary(t *testing.T) {
	subURL, deezerURL := newMockRadarBackends(t, true)
	a := newTestApp(t)
	attachRadarBackends(a, subURL, deezerURL, true)

	a.SelectRoute("radar")
	snap := a.Snapshot()
	if snap.Route.Name != "radar" || snap.Route.Title != "Radar" {
		t.Fatalf("route = %#v", snap.Route)
	}
	snap = waitForRadar(t, a, 4*time.Second, func(s Snapshot) bool {
		return s.Radar.Loaded && !s.Radar.Loading
	})
	if snap.Radar.Error != "" {
		t.Fatalf("unexpected radar error: %q", snap.Radar.Error)
	}
	if len(snap.Radar.Releases) != 1 {
		t.Fatalf("releases = %#v, want one", snap.Radar.Releases)
	}
	release := snap.Radar.Releases[0]
	if release.ID != "777" || release.Title != "Roses" || release.Artist.ID != "ar1" ||
		release.Released != "2026-09-20" || release.Type != "single" ||
		release.Cover == "" || release.Link == "" {
		t.Fatalf("release = %#v", release)
	}
	held := snap.Radar.InLibrary[release.ID]
	if len(held) != 1 || held[0].ID != "s-roses" {
		t.Fatalf("in library = %#v", held)
	}
	if snap.Radar.Lacking[release.ID] != 1 {
		t.Fatalf("lacking = %d, want 1", snap.Radar.Lacking[release.ID])
	}
	tracks := snap.Radar.TrackLists[release.ID]
	if len(tracks) != 2 || tracks[0].Title != "Roses" || tracks[1].Preview == "" {
		t.Fatalf("cached tracks = %#v", tracks)
	}
	if len(snap.Radar.Unfollowed) != 0 {
		t.Fatalf("unfollowed = %#v", snap.Radar.Unfollowed)
	}

	a.UnfollowRadarArtist(release.Artist)
	snap = a.Snapshot()
	if len(snap.Radar.Releases) != 0 || len(snap.Radar.Unfollowed) != 1 || snap.Radar.Unfollowed[0].ID != "ar1" {
		t.Fatalf("unfollow state = releases:%d unfollowed:%#v", len(snap.Radar.Releases), snap.Radar.Unfollowed)
	}
	a.FollowRadarArtist(release.Artist)
	snap = a.Snapshot()
	if len(snap.Radar.Unfollowed) != 0 {
		t.Fatalf("follow did not clear unfollowed: %#v", snap.Radar.Unfollowed)
	}

	// Re-hide after a fresh refresh so the persisted hidden list is exercised too.
	a.RefreshRadar()
	snap = waitForRadar(t, a, 4*time.Second, func(s Snapshot) bool {
		return s.Radar.Loaded && !s.Radar.Loading && len(s.Radar.Releases) == 1
	})
	a.HideRadarRelease(snap.Radar.Releases[0].ID)
	snap = a.Snapshot()
	if len(snap.Radar.Releases) != 0 {
		t.Fatalf("hide did not remove release: %#v", snap.Radar.Releases)
	}
}

func TestRadarMissingReleaseLoadsTracksOnDemand(t *testing.T) {
	subURL, deezerURL := newMockRadarBackends(t, false)
	a := newTestApp(t)
	attachRadarBackends(a, subURL, deezerURL, true)

	a.SelectRoute("radar")
	snap := waitForRadar(t, a, 4*time.Second, func(s Snapshot) bool {
		return s.Radar.Loaded && !s.Radar.Loading
	})
	if len(snap.Radar.Releases) != 1 {
		t.Fatalf("releases = %#v, want one missing release", snap.Radar.Releases)
	}
	release := snap.Radar.Releases[0]
	if len(snap.Radar.InLibrary[release.ID]) != 0 {
		t.Fatalf("missing release should have no library songs: %#v", snap.Radar.InLibrary[release.ID])
	}
	if len(snap.Radar.TrackLists[release.ID]) != 0 {
		t.Fatalf("missing release tracks should not be fetched during match yet: %#v", snap.Radar.TrackLists[release.ID])
	}

	a.LoadRadarTracks(release.ID, false)
	snap = waitForRadar(t, a, 3*time.Second, func(s Snapshot) bool {
		return len(s.Radar.TrackLists[release.ID]) == 2 && !s.Radar.TrackLoading[release.ID]
	})
	if errText := snap.Radar.TrackErrors[release.ID]; errText != "" {
		t.Fatalf("track load error: %q", errText)
	}
	preview := RadarReleaseSongs(release, snap.Radar.TrackLists[release.ID], nil)
	if len(preview) != 2 || preview[0].ID != "deezer-1" || preview[0].PreviewURL != "https://cdn.example/preview-1.mp3" {
		t.Fatalf("preview songs = %#v", preview)
	}
}

func TestRadarDisabledAndUnavailableStates(t *testing.T) {
	a := newTestApp(t)
	a.SetRadarEnabled(false)
	a.SelectRoute("radar")
	snap := a.Snapshot()
	if snap.Route.Name != "radar" {
		t.Fatalf("route = %#v", snap.Route)
	}
	if snap.Radar.Loading || snap.Radar.Loaded || snap.Radar.Error != "" {
		t.Fatalf("disabled radar should not load: %#v", snap.Radar)
	}

	a.SetRadarEnabled(true)
	snap = a.Snapshot()
	if snap.Radar.Error != "not connected" || snap.Radar.Loading {
		t.Fatalf("no client radar state = %#v", snap.Radar)
	}

	a.mu.Lock()
	a.Cfg.Update(func(c *config.Config) { c.OfflineMode = true })
	a.mu.Unlock()
	a.RefreshRadar()
	snap = a.Snapshot()
	if snap.Radar.Error != "offline mode" || snap.Radar.Loading {
		t.Fatalf("offline radar state = %#v", snap.Radar)
	}
}

func TestRadarRefreshFailureKeepsStateUsable(t *testing.T) {
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/getAlbumList2"):
			writeSubsonicOK(w, map[string]any{
				"albumList2": map[string]any{"album": []map[string]any{{
					"id": "al", "name": "Album", "artist": "Zaoui", "artistId": "ar1", "playCount": 1,
				}}},
			})
		case strings.HasSuffix(r.URL.Path, "/rest/getStarred2"):
			writeSubsonicOK(w, map[string]any{"starred2": map[string]any{}})
		case strings.HasSuffix(r.URL.Path, "/rest/getArtist"):
			writeSubsonicOK(w, map[string]any{"artist": map[string]any{"id": "ar1", "name": "Zaoui", "album": []any{}}})
		default:
			writeSubsonicOK(w, map[string]any{})
		}
	}))
	defer sub.Close()
	deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer deezer.Close()

	a := newTestApp(t)
	attachRadarBackends(a, sub.URL, deezer.URL, true)
	a.SelectRoute("radar")
	snap := waitForRadar(t, a, 4*time.Second, func(s Snapshot) bool {
		return !s.Radar.Loading && s.Radar.Error != ""
	})
	if !strings.Contains(snap.Radar.Error, "Deezer") {
		t.Fatalf("error = %q, want Deezer failure", snap.Radar.Error)
	}
	if len(snap.Radar.Releases) != 0 {
		t.Fatalf("failed first load should not show releases: %#v", snap.Radar.Releases)
	}
}

func TestRadarQueueOrderAndPreviewTopTracks(t *testing.T) {
	old := RadarRelease{ID: "old", Title: "Old", Artist: subsonic.ArtistRef{ID: "a", Name: "A"}, Released: "2026-09-01", Type: "album"}
	selected := RadarRelease{ID: "sel", Title: "Sel", Artist: subsonic.ArtistRef{ID: "a", Name: "A"}, Released: "2026-09-10", Type: "album"}
	newer := RadarRelease{ID: "new", Title: "New", Artist: subsonic.ArtistRef{ID: "a", Name: "A"}, Released: "2026-09-20", Type: "album"}
	state := RadarState{Releases: []RadarRelease{newer, selected, old}}
	tracks := map[string]radarTrackCache{
		"new": {Tracks: []RadarTrack{{ID: 11, Title: "N1", Rank: 5, Preview: "https://cdn/n1.mp3"}}},
		"sel": {Tracks: []RadarTrack{
			{ID: 21, Title: "S1", Preview: "https://cdn/s1.mp3"},
			{ID: 22, Title: "S2", Preview: "https://cdn/s2.mp3"},
		}},
		"old": {Tracks: []RadarTrack{{ID: 31, Title: "O1", Rank: 1, Preview: "https://cdn/o1.mp3"}}},
	}
	queue, startID := radarQueueForRelease(state, tracks, "sel")
	want := []string{"deezer-11", "deezer-21", "deezer-22", "deezer-31"}
	if len(queue) != len(want) {
		t.Fatalf("queue = %#v, want %v", queue, want)
	}
	for i, id := range want {
		if queue[i].ID != id {
			t.Fatalf("queue = %#v, want %v", queue, want)
		}
	}
	if startID != "deezer-21" {
		t.Fatalf("startID = %q, want deezer-21", startID)
	}

	// A release with more than three previews contributes only its top three by rank.
	state2 := RadarState{Releases: []RadarRelease{old}}
	tracks2 := map[string]radarTrackCache{
		"old": {Tracks: []RadarTrack{
			{ID: 1, Title: "A", Rank: 1, Preview: "https://cdn/a.mp3"},
			{ID: 2, Title: "B", Rank: 4, Preview: "https://cdn/b.mp3"},
			{ID: 3, Title: "C", Rank: 3, Preview: "https://cdn/c.mp3"},
			{ID: 4, Title: "D", Rank: 2, Preview: "https://cdn/d.mp3"},
		}},
	}
	all := radarQueueAll(state2, tracks2)
	if len(all) != 3 || all[0].ID != "deezer-2" || all[1].ID != "deezer-3" || all[2].ID != "deezer-4" {
		t.Fatalf("all queue = %#v, want top three by rank", all)
	}
}

func TestCoverPathCachesRemoteURL(t *testing.T) {
	body := []byte("\x89PNG\r\n\x1a\nfake-cover")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Subsonic") != "" {
			t.Fatal("subsonic auth header leaked to cover host")
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	a := newTestApp(t)
	url := srv.URL + "/cover.jpg"
	if got := a.CoverPath(url, 100); got != "" {
		t.Fatalf("first CoverPath = %q, want pending", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if got := a.CoverPath(url, 100); got != "" {
			data, err := os.ReadFile(got)
			if err != nil {
				t.Fatalf("read cached cover: %v", err)
			}
			if string(data) != string(body) {
				t.Fatalf("cached cover bytes = %q", data)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("remote cover was not cached")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRadarPreviewSongStreamsFromPreviewURLWithoutServer(t *testing.T) {
	a := newTestApp(t)
	a.mu.Lock()
	rawURL, headers, err := a.songStreamLocked(subsonic.Song{
		ID: "deezer-1", Title: "Preview", PreviewURL: "https://cdn.example/preview.mp3",
	}, 0)
	a.mu.Unlock()
	if err != nil || rawURL != "https://cdn.example/preview.mp3" || len(headers) != 0 {
		t.Fatalf("preview stream = %q headers=%v err=%v", rawURL, headers, err)
	}
}
