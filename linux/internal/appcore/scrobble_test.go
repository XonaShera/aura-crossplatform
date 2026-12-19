package appcore

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestScrobbleSendsNowPlayingBeforeListen(t *testing.T) {
	submissions := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/rest/scrobble") {
			submissions <- r.URL.Query().Get("submission")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1"}}`))
	}))
	defer srv.Close()

	a := newTestApp(t)
	client := subsonic.NewClient(subsonic.Server{URL: srv.URL, Username: "demo", Password: "secret"})
	a.mu.Lock()
	a.client = client
	a.currentSong = &subsonic.Song{ID: "song1", Title: "Song", Duration: 100}
	a.trackLoaded = true
	a.isPlaying = true
	a.maybeScrobbleLocked(1000, 100000)
	a.mu.Unlock()

	select {
	case got := <-submissions:
		if got != "false" {
			t.Fatalf("first scrobble submission = %q, want false (now playing)", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for now-playing scrobble")
	}

	select {
	case got := <-submissions:
		t.Fatalf("unexpected early scrobble before threshold: submission=%q", got)
	case <-time.After(150 * time.Millisecond):
	}

	a.mu.Lock()
	a.maybeScrobbleLocked(60000, 100000)
	a.mu.Unlock()

	select {
	case got := <-submissions:
		if got != "true" {
			t.Fatalf("second scrobble submission = %q, want true", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for listen scrobble")
	}

	// No duplicate now-playing or listen scrobble for the same track.
	a.mu.Lock()
	a.maybeScrobbleLocked(70000, 100000)
	a.mu.Unlock()
	select {
	case got := <-submissions:
		t.Fatalf("unexpected duplicate scrobble submission=%q", got)
	case <-time.After(150 * time.Millisecond):
	}
}
