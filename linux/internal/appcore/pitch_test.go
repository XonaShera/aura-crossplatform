package appcore

import (
	"math"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestPitchRate(t *testing.T) {
	if got := PitchRate(0); got != 1 {
		t.Fatalf("PitchRate(0) = %v, want 1", got)
	}
	if got := PitchRate(12); math.Abs(got-math.Sqrt2) > 1e-9 {
		t.Fatalf("PitchRate(12) = %v, want sqrt(2) after clamping to +6", got)
	}
	if got := PitchRate(-12); math.Abs(got-1/math.Sqrt2) > 1e-9 {
		t.Fatalf("PitchRate(-12) = %v, want 1/sqrt(2) after clamping to -6", got)
	}
}

func TestPitchClampAndStep(t *testing.T) {
	a := newTestApp(t)
	a.mu.Lock()
	a.currentSong = &subsonic.Song{ID: "s1", Title: "Song"}
	a.mu.Unlock()

	a.SetPitchSemitones(20)
	if got := a.Snapshot().PitchSemitones; got != MaxPitchSemitones {
		t.Fatalf("pitch after high clamp = %d, want %d", got, MaxPitchSemitones)
	}
	a.StepPitch(-2)
	if got := a.Snapshot().PitchSemitones; got != MaxPitchSemitones-2 {
		t.Fatalf("pitch after step = %d, want %d", got, MaxPitchSemitones-2)
	}
	a.SetPitchSemitones(-20)
	if got := a.Snapshot().PitchSemitones; got != -MaxPitchSemitones {
		t.Fatalf("pitch after low clamp = %d, want %d", got, -MaxPitchSemitones)
	}
	a.ResetPitch()
	if got := a.Snapshot().PitchSemitones; got != 0 {
		t.Fatalf("pitch after reset = %d, want 0", got)
	}

	// StepPitch is a no-op without a current track.
	a.mu.Lock()
	a.currentSong = nil
	a.mu.Unlock()
	a.StepPitch(3)
	if got := a.Snapshot().PitchSemitones; got != 0 {
		t.Fatalf("pitch stepped with no song = %d, want 0", got)
	}
}
