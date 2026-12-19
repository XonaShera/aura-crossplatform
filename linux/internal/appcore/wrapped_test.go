package appcore

import (
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/history"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestWrappedRouteAndHistoryRecording(t *testing.T) {
	a := newTestApp(t)
	a.SelectRoute("wrapped")
	snap := a.Snapshot()
	if snap.Route.Name != "wrapped" {
		t.Fatalf("expected wrapped route, got %q", snap.Route.Name)
	}
	if snap.Wrapped.Kind != history.PeriodYear {
		t.Fatalf("expected default year period, got %q", snap.Wrapped.Kind)
	}

	song := subsonic.Song{
		ID: "s1", Title: "Song", Artist: "Artist", Album: "Album",
		Genre: "Rock", Duration: 180,
	}
	a.recordPlayLocked(song)

	deadline := time.Now().Add(2 * time.Second)
	for {
		snap = a.Snapshot()
		if snap.Wrapped.Stats.TotalPlays == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("play was not recorded in wrapped stats: %+v", snap.Wrapped.Stats)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if snap.Wrapped.Stats.TotalMinutes != 3 {
		t.Fatalf("expected 3 total minutes, got %d", snap.Wrapped.Stats.TotalMinutes)
	}
	if len(snap.Wrapped.Stats.TopSongs) != 1 || snap.Wrapped.Stats.TopSongs[0].Name != "Song" {
		t.Fatalf("unexpected top songs: %+v", snap.Wrapped.Stats.TopSongs)
	}
}

func TestWrappedPeriodSwitching(t *testing.T) {
	a := newTestApp(t)
	a.SelectRoute("wrapped")

	a.SetWrappedPeriod(history.PeriodMonth)
	snap := a.Snapshot()
	if snap.Wrapped.Kind != history.PeriodMonth || snap.Wrapped.Month == 0 {
		t.Fatalf("expected month period, got %+v", snap.Wrapped)
	}
	month := snap.Wrapped.Month
	a.ShiftWrappedPeriod(-1)
	prev := a.Snapshot()
	if prev.Wrapped.Kind != history.PeriodMonth {
		t.Fatalf("expected month period after shift, got %+v", prev.Wrapped)
	}
	if prev.Wrapped.Month == month {
		t.Fatalf("expected month to change after shift")
	}

	a.SetWrappedPeriod(history.PeriodYear)
	year := a.Snapshot().Wrapped.Year
	a.ShiftWrappedPeriod(1)
	if got := a.Snapshot().Wrapped.Year; got != year+1 {
		t.Fatalf("expected year %d after shift, got %d", year+1, got)
	}
}

func TestDownloadsRouteAndLocalFileURL(t *testing.T) {
	a := newTestApp(t)
	a.SelectRoute("downloads")
	if got := a.Snapshot().Route.Name; got != "downloads" {
		t.Fatalf("expected downloads route, got %q", got)
	}
	u := localFileURL("/tmp/My Song.mp3")
	if u != "file:///tmp/My%20Song.mp3" {
		t.Fatalf("unexpected local file URL: %q", u)
	}
}
