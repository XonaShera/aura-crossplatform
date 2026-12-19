package appcore

import "math"

// MaxPitchSemitones matches the official Aura turntable range (-6..+6).
const MaxPitchSemitones = 6

func clampPitchSemitones(semitones int) int {
	if semitones < -MaxPitchSemitones {
		return -MaxPitchSemitones
	}
	if semitones > MaxPitchSemitones {
		return MaxPitchSemitones
	}
	return semitones
}

// PitchRate converts a semitone offset into the varispeed playback rate:
// +12 semitones is twice as fast (and an octave higher), -12 half as fast.
func PitchRate(semitones int) float64 {
	return math.Pow(2, float64(clampPitchSemitones(semitones))/12)
}

func (a *App) setPitchSemitonesLocked(semitones int) {
	a.pitchSemitones = clampPitchSemitones(semitones)
	if a.player != nil {
		a.player.SetRate(PitchRate(a.pitchSemitones))
	}
}

// resetPitchLocked returns the current song to normal speed/pitch. Pitch is
// per-track, just like the original app: the next song starts back at 0.
func (a *App) resetPitchLocked() {
	a.pitchSemitones = 0
	if a.player != nil {
		a.player.SetRate(1)
	}
	if a.crossPlayer != nil {
		a.crossPlayer.SetRate(1)
	}
}

// SetPitchSemitones sets the current track's varispeed offset in semitones.
func (a *App) SetPitchSemitones(semitones int) {
	a.mu.Lock()
	a.setPitchSemitonesLocked(semitones)
	a.mu.Unlock()
}

// StepPitch nudges the current track's pitch up or down by one semitone.
func (a *App) StepPitch(delta int) {
	a.mu.Lock()
	if a.currentSong != nil {
		a.setPitchSemitonesLocked(a.pitchSemitones + delta)
	}
	a.mu.Unlock()
}

// ResetPitch returns the current track to normal speed/pitch.
func (a *App) ResetPitch() {
	a.mu.Lock()
	if a.currentSong != nil {
		a.setPitchSemitonesLocked(0)
	}
	a.mu.Unlock()
}
