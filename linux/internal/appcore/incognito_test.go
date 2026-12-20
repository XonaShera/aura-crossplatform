package appcore

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func scrobbleTestServer(t *testing.T) (*httptest.Server, chan string) {
	t.Helper()
	submissions := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/rest/scrobble") {
			submissions <- r.URL.Query().Get("submission")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, submissions
}

func expectScrobble(t *testing.T, submissions chan string, want string) {
	t.Helper()
	select {
	case got := <-submissions:
		if got != want {
			t.Fatalf("scrobble submission = %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for scrobble submission=%q", want)
	}
}

func expectNoScrobble(t *testing.T, submissions chan string) {
	t.Helper()
	select {
	case got := <-submissions:
		t.Fatalf("unexpected scrobble submission=%q in Incognito Mode", got)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestIncognitoSkipsScrobbleAndNowPlaying(t *testing.T) {
	srv, submissions := scrobbleTestServer(t)
	a := newTestApp(t)
	client := subsonic.NewClient(subsonic.Server{URL: srv.URL, Username: "demo", Password: "secret"})
	a.SetDiscordEnabled(false)

	a.mu.Lock()
	a.client = client
	a.currentSong = &subsonic.Song{ID: "song1", Title: "Song", Duration: 100}
	a.trackLoaded = true
	a.isPlaying = true
	// Even if flags were not pre-suppressed, Incognito must block requests.
	a.scrobbleSubmitted = false
	a.nowPlayingSubmitted = false
	a.maybeScrobbleLocked(1000, 100000)
	a.maybeScrobbleLocked(60000, 100000)
	a.mu.Unlock()

	expectNoScrobble(t, submissions)

	// Keep the background tick from submitting the now-playing request while
	// we flip the mode; the next track is prepared explicitly below.
	a.mu.Lock()
	a.scrobbleSubmitted = true
	a.nowPlayingSubmitted = true
	a.mu.Unlock()

	// Leaving Incognito resumes normal scrobbling for the next track.
	a.SetDiscordEnabled(true)
	a.mu.Lock()
	a.resetTrackTrackingLocked()
	a.maybeScrobbleLocked(1000, 100000)
	a.mu.Unlock()
	expectScrobble(t, submissions, "false")

	a.mu.Lock()
	a.maybeScrobbleLocked(60000, 100000)
	a.mu.Unlock()
	expectScrobble(t, submissions, "true")
}

func TestIncognitoSuppressesCurrentTrackAcrossToggle(t *testing.T) {
	srv, submissions := scrobbleTestServer(t)
	a := newTestApp(t)
	client := subsonic.NewClient(subsonic.Server{URL: srv.URL, Username: "demo", Password: "secret"})

	a.mu.Lock()
	a.client = client
	a.currentSong = &subsonic.Song{ID: "song1", Title: "Song", Duration: 100}
	a.trackLoaded = true
	a.isPlaying = true
	a.scrobbleSubmitted = false
	a.nowPlayingSubmitted = false
	a.maybeScrobbleLocked(1000, 100000)
	a.mu.Unlock()
	expectScrobble(t, submissions, "false")

	// Turning Incognito on mid-track must prevent the listen scrobble.
	a.SetDiscordEnabled(false)
	a.mu.Lock()
	a.maybeScrobbleLocked(60000, 100000)
	a.mu.Unlock()
	expectNoScrobble(t, submissions)

	// Turning Incognito off mid-track must not scrobble the track that was
	// already playing while Incognito was on; only the next track resumes.
	a.SetDiscordEnabled(true)
	a.mu.Lock()
	a.maybeScrobbleLocked(70000, 100000)
	a.mu.Unlock()
	expectNoScrobble(t, submissions)

	a.mu.Lock()
	a.currentSong = &subsonic.Song{ID: "song2", Title: "Next", Duration: 100}
	a.trackLoaded = true
	a.isPlaying = true
	a.resetTrackTrackingLocked()
	a.maybeScrobbleLocked(1000, 100000)
	a.mu.Unlock()
	expectScrobble(t, submissions, "false")

	a.mu.Lock()
	a.maybeScrobbleLocked(60000, 100000)
	a.mu.Unlock()
	expectScrobble(t, submissions, "true")
}

func TestIncognitoSkipsLocalHistoryAndWrapped(t *testing.T) {
	a := newTestApp(t)
	a.SelectRoute("wrapped")
	a.SetDiscordEnabled(false)

	song := subsonic.Song{
		ID: "s1", Title: "Incognito Song", Artist: "Artist", Album: "Album",
		Genre: "Rock", Duration: 180,
	}
	a.mu.Lock()
	a.recordPlayLocked(song)
	a.mu.Unlock()

	time.Sleep(200 * time.Millisecond)
	if got := a.playHistory.Count(); got != 0 {
		t.Fatalf("Incognito play was added to local history: count=%d", got)
	}
	snap := a.Snapshot()
	if snap.Wrapped.Stats.TotalPlays != 0 {
		t.Fatalf("Incognito play changed Wrapped stats: %+v", snap.Wrapped.Stats)
	}
	if len(snap.Wrapped.Stats.TopSongs) != 0 {
		t.Fatalf("Incognito play appeared in Wrapped top songs: %+v", snap.Wrapped.Stats.TopSongs)
	}

	// Leaving Incognito Mode restores normal local history/Wrapped recording.
	a.SetDiscordEnabled(true)
	a.mu.Lock()
	a.recordPlayLocked(song)
	a.mu.Unlock()

	deadline := time.Now().Add(2 * time.Second)
	for {
		if a.playHistory.Count() == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("normal play was not recorded after leaving Incognito Mode")
		}
		time.Sleep(10 * time.Millisecond)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		snap = a.Snapshot()
		if snap.Wrapped.Stats.TotalPlays == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("normal play did not appear in Wrapped stats: %+v", snap.Wrapped.Stats)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
