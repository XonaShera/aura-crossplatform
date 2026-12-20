package appcore

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/history"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

type testClock struct {
	ns atomic.Int64
}

func newTestClock(t time.Time) *testClock {
	c := &testClock{}
	c.ns.Store(t.UnixNano())
	return c
}

func (c *testClock) Now() time.Time { return time.Unix(0, c.ns.Load()).UTC() }

func (c *testClock) Advance(d time.Duration) {
	c.ns.Add(int64(d))
}

func attachTestClock(a *App, c *testClock) {
	a.mu.Lock()
	a.now = c.Now
	a.mu.Unlock()
}

func startTestTrackLocked(a *App, song subsonic.Song) {
	current := song
	a.currentSong = &current
	a.trackLoaded = true
	a.isPlaying = true
	a.durationMS = int64(song.Duration) * 1000
	a.resetTrackTrackingLocked()
}

func tickTestClock(a *App, c *testClock, d time.Duration) {
	a.mu.Lock()
	c.Advance(d)
	a.tickLocked()
	a.mu.Unlock()
}

func historyRecords(a *App) []history.PlayRecord {
	if a.playHistory == nil {
		return nil
	}
	return a.playHistory.Records()
}

func TestListenThresholdLongAndShortTracks(t *testing.T) {
	cases := []struct {
		name      string
		duration  int
		threshold time.Duration
	}{
		{name: "short", duration: 40, threshold: 20 * time.Second},
		{name: "exact minute", duration: 60, threshold: 30 * time.Second},
		{name: "long just over minute", duration: 61, threshold: 60 * time.Second},
		{name: "long", duration: 180, threshold: 60 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
			attachTestClock(a, clock)
			song := subsonic.Song{ID: "s-" + tc.name, Title: "Song", Artist: "Artist", Duration: tc.duration}
			a.mu.Lock()
			startTestTrackLocked(a, song)
			a.mu.Unlock()

			tickTestClock(a, clock, tc.threshold-time.Second)
			if got := len(historyRecords(a)); got != 0 {
				t.Fatalf("play recorded before threshold: count=%d", got)
			}

			tickTestClock(a, clock, time.Second)
			recs := historyRecords(a)
			if len(recs) != 1 {
				t.Fatalf("play not recorded at threshold: count=%d", len(recs))
			}
			if recs[0].Duration != tc.duration || recs[0].PlayedSeconds != int(tc.threshold/time.Second) {
				t.Fatalf("unexpected record: %+v", recs[0])
			}
		})
	}
}

func TestListenPauseDoesNotAccumulateTime(t *testing.T) {
	a := newTestApp(t)
	a.SetFadeMS(0)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)

	song := subsonic.Song{ID: "s1", Title: "Long", Artist: "Artist", Duration: 300}
	a.mu.Lock()
	startTestTrackLocked(a, song)
	a.mu.Unlock()

	tickTestClock(a, clock, 10*time.Second)

	a.mu.Lock()
	a.pauseWithFadeLocked()
	a.mu.Unlock()
	tickTestClock(a, clock, 2*time.Minute)
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("paused time qualified a play: count=%d", got)
	}

	a.mu.Lock()
	a.resumeWithFadeLocked()
	a.mu.Unlock()
	tickTestClock(a, clock, 49*time.Second)
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("play qualified before 60s listened: count=%d", got)
	}
	tickTestClock(a, clock, time.Second)
	recs := historyRecords(a)
	if len(recs) != 1 || recs[0].PlayedSeconds != 60 {
		t.Fatalf("expected qualified 60s play, got %+v", recs)
	}
}

func TestListenSeekDoesNotQualifyOrInflatePlaytime(t *testing.T) {
	a := newTestApp(t)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)
	song := subsonic.Song{ID: "s1", Title: "Long", Artist: "Artist", Duration: 300}
	a.mu.Lock()
	startTestTrackLocked(a, song)
	a.mu.Unlock()

	tickTestClock(a, clock, 10*time.Second)
	a.mu.Lock()
	a.seekSecondsLocked(295) // seek near the end; must not count as listening
	a.mu.Unlock()
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("seek qualified a play immediately: count=%d", got)
	}

	tickTestClock(a, clock, 49*time.Second)
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("play qualified before actual 60s: count=%d", got)
	}
	tickTestClock(a, clock, time.Second)
	recs := historyRecords(a)
	if len(recs) != 1 || recs[0].PlayedSeconds != 60 {
		t.Fatalf("expected 60s of real listening, got %+v", recs)
	}
}

func TestListenFullTrackUpdatesPlaytimeToDuration(t *testing.T) {
	a := newTestApp(t)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)
	song := subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist", Duration: 180}
	a.mu.Lock()
	startTestTrackLocked(a, song)
	a.mu.Unlock()

	tickTestClock(a, clock, 60*time.Second)
	tickTestClock(a, clock, 120*time.Second)
	a.mu.Lock()
	a.handleEOSLocked(clock.Now())
	a.mu.Unlock()

	recs := historyRecords(a)
	if len(recs) != 1 {
		t.Fatalf("expected one play, got %d", len(recs))
	}
	if recs[0].Duration != 180 || recs[0].PlayedSeconds != 180 {
		t.Fatalf("expected full 180s playtime, got %+v", recs[0])
	}
}

func TestNextTrackFinalizesOnlyQualifiedSessionsWithActualPlaytime(t *testing.T) {
	a := newTestApp(t)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)
	s1 := subsonic.Song{ID: "s1", Title: "First", Artist: "Artist", Duration: 300}
	s2 := subsonic.Song{ID: "s2", Title: "Second", Artist: "Artist", Duration: 180}
	a.mu.Lock()
	a.queue.SetQueue([]subsonic.Song{s1, s2}, 0, false)
	a.refreshQueueLocked()
	startTestTrackLocked(a, s1)
	a.mu.Unlock()

	tickTestClock(a, clock, 70*time.Second)
	a.NextTrack()

	recs := historyRecords(a)
	if len(recs) != 1 {
		t.Fatalf("expected only the qualified first track recorded, got %d: %+v", len(recs), recs)
	}
	if recs[0].SongID != "s1" || recs[0].Duration != 300 || recs[0].PlayedSeconds != 70 {
		t.Fatalf("expected 70s played of 300s track, got %+v", recs[0])
	}
	stats := history.ComputeStats(recs, history.PeriodYear, clock.Now())
	if stats.TotalPlays != 1 || stats.TotalDurationSeconds != 70 || stats.TopSongs[0].Seconds != 70 {
		t.Fatalf("stats should use listened time, got %+v", stats)
	}
}

func TestNextTrackBeforeThresholdDoesNotRecord(t *testing.T) {
	a := newTestApp(t)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)
	s1 := subsonic.Song{ID: "s1", Title: "First", Artist: "Artist", Duration: 300}
	s2 := subsonic.Song{ID: "s2", Title: "Second", Artist: "Artist", Duration: 180}
	a.mu.Lock()
	a.queue.SetQueue([]subsonic.Song{s1, s2}, 0, false)
	a.refreshQueueLocked()
	startTestTrackLocked(a, s1)
	a.mu.Unlock()

	tickTestClock(a, clock, 59*time.Second)
	a.NextTrack()
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("skipped track before threshold was recorded: count=%d", got)
	}
}

func TestEOSRecordsOnlyQualifiedAndSupportsRepeatSessions(t *testing.T) {
	t.Run("unqualified EOS is skipped", func(t *testing.T) {
		a := newTestApp(t)
		clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
		attachTestClock(a, clock)
		song := subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist", Duration: 180}
		a.mu.Lock()
		startTestTrackLocked(a, song)
		a.mu.Unlock()
		tickTestClock(a, clock, 30*time.Second)
		a.mu.Lock()
		a.handleEOSLocked(clock.Now())
		a.mu.Unlock()
		if got := len(historyRecords(a)); got != 0 {
			t.Fatalf("unqualified EOS recorded play: count=%d", got)
		}
	})

	t.Run("qualified short track EOS records full duration", func(t *testing.T) {
		a := newTestApp(t)
		clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
		attachTestClock(a, clock)
		song := subsonic.Song{ID: "s1", Title: "Short", Artist: "Artist", Duration: 40}
		a.mu.Lock()
		startTestTrackLocked(a, song)
		a.mu.Unlock()
		tickTestClock(a, clock, 20*time.Second)
		tickTestClock(a, clock, 20*time.Second)
		a.mu.Lock()
		a.handleEOSLocked(clock.Now())
		a.mu.Unlock()
		recs := historyRecords(a)
		if len(recs) != 1 || recs[0].PlayedSeconds != 40 {
			t.Fatalf("expected one full 40s play, got %+v", recs)
		}
	})

	t.Run("repeat one counts each new qualified session", func(t *testing.T) {
		a := newTestApp(t)
		clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
		attachTestClock(a, clock)
		song := subsonic.Song{ID: "s1", Title: "Short", Artist: "Artist", Duration: 40}
		a.mu.Lock()
		startTestTrackLocked(a, song)
		a.mu.Unlock()
		tickTestClock(a, clock, 20*time.Second)
		tickTestClock(a, clock, 20*time.Second)
		a.mu.Lock()
		a.handleEOSLocked(clock.Now()) // finalize the completed session
		// Auto-next/repeat-one restarts playback in a new session.
		a.isPlaying = true
		a.trackLoaded = true
		a.resetTrackTrackingLocked()
		a.mu.Unlock()
		if got := len(historyRecords(a)); got != 1 {
			t.Fatalf("expected first repeat session recorded, got %d", got)
		}
		tickTestClock(a, clock, 20*time.Second)
		recs := historyRecords(a)
		if len(recs) != 2 {
			t.Fatalf("expected second repeat-one session recorded, got %d: %+v", len(recs), recs)
		}
	})
}

func TestTrackSwitchFinalizesOnceWithoutDoubleCounting(t *testing.T) {
	a := newTestApp(t)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)
	s1 := subsonic.Song{ID: "s1", Title: "First", Artist: "Artist", Duration: 300}
	s2 := subsonic.Song{ID: "s2", Title: "Second", Artist: "Artist", Duration: 180}
	a.mu.Lock()
	startTestTrackLocked(a, s1)
	a.mu.Unlock()
	tickTestClock(a, clock, 60*time.Second)
	tickTestClock(a, clock, 10*time.Second)

	// Starting the next track (crossfade/auto-next/playlist path) finalizes the
	// previous session and starts a new one.
	a.mu.Lock()
	startTestTrackLocked(a, s2)
	a.mu.Unlock()
	recs := historyRecords(a)
	if len(recs) != 1 || recs[0].SongID != "s1" || recs[0].PlayedSeconds != 70 {
		t.Fatalf("unexpected history after switch: %+v", recs)
	}

	tickTestClock(a, clock, 60*time.Second)
	recs = historyRecords(a)
	if len(recs) != 2 || recs[1].SongID != "s2" {
		t.Fatalf("expected second track play, got %+v", recs)
	}
	if recs[0].SongID != "s1" || recs[0].PlayedSeconds != 70 {
		t.Fatalf("first track was mutated or double-counted: %+v", recs[0])
	}
}

func TestIncognitoDiscardsCurrentSessionAndDoesNotAccumulate(t *testing.T) {
	a := newTestApp(t)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)
	a.SetDiscordEnabled(true)
	s1 := subsonic.Song{ID: "s1", Title: "First", Artist: "Artist", Duration: 180}
	s2 := subsonic.Song{ID: "s2", Title: "Second", Artist: "Artist", Duration: 180}
	a.mu.Lock()
	startTestTrackLocked(a, s1)
	a.mu.Unlock()

	tickTestClock(a, clock, 30*time.Second)
	a.SetDiscordEnabled(false) // enable Incognito mid-track
	tickTestClock(a, clock, 2*time.Minute)
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("Incognito accumulated a play: count=%d", got)
	}

	// Leaving Incognito mid-track still must not count the running session.
	a.SetDiscordEnabled(true)
	tickTestClock(a, clock, 2*time.Minute)
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("leaving Incognito mid-track counted the old session: count=%d", got)
	}

	a.mu.Lock()
	startTestTrackLocked(a, s2)
	a.mu.Unlock()
	tickTestClock(a, clock, 60*time.Second)
	recs := historyRecords(a)
	if len(recs) != 1 || recs[0].SongID != "s2" {
		t.Fatalf("expected next track after Incognito to record normally, got %+v", recs)
	}
}

func TestIncognitoRemovesSessionRecordedBeforeToggle(t *testing.T) {
	a := newTestApp(t)
	clock := newTestClock(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	attachTestClock(a, clock)
	a.SetDiscordEnabled(true)
	song := subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist", Duration: 180}
	a.mu.Lock()
	startTestTrackLocked(a, song)
	a.mu.Unlock()

	tickTestClock(a, clock, 61*time.Second)
	if got := len(historyRecords(a)); got != 1 {
		t.Fatalf("expected play before Incognito toggle, got %d", got)
	}
	a.SetDiscordEnabled(false)
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("current session survived Incognito toggle: count=%d", got)
	}
	// While Incognito stays on, no new playtime is accumulated or written.
	tickTestClock(a, clock, 5*time.Minute)
	if got := len(historyRecords(a)); got != 0 {
		t.Fatalf("Incognito accumulated playtime: count=%d", got)
	}
}
