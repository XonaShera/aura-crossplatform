package config

import (
	"math"
	"strings"
)

const (
	EqualizerBandCount     = 5
	EqualizerMinGainDB     = -12.0
	EqualizerMaxGainDB     = 12.0
	EqualizerDefaultPreset = "Flat"
	EqualizerCustomPreset  = "Custom"
)

// Frequencies match the five peaking biquads in the official Aura equalizer.
var EqualizerBandFrequencies = [EqualizerBandCount]float64{60, 230, 910, 3600, 14000}
var EqualizerBandLabels = [EqualizerBandCount]string{"60 Hz", "230 Hz", "910 Hz", "3.6 kHz", "14 kHz"}

// EqualizerPresetNames is the complete preset list in the same order as the
// original app (Flat first, Custom last).
var EqualizerPresetNames = []string{
	"Flat",
	"Bass Boost",
	"Treble Boost",
	"Vocal",
	"Rock",
	"Pop",
	"Jazz",
	"Electronic",
	"Classical",
	"Hip-Hop",
	"R&B",
	"Acoustic",
	"Late Night",
	"Loudness",
	"Small Speakers",
	"Custom",
}

var equalizerPresetBands = map[string][EqualizerBandCount]float64{
	"Flat":           {0, 0, 0, 0, 0},
	"Bass Boost":     {10, 7, 0, -1, -2},
	"Treble Boost":   {-2, -1, 0, 7, 10},
	"Vocal":          {-4, 0, 8, 6, 2},
	"Rock":           {8, 4, -2, 6, 8},
	"Pop":            {-2, 4, 8, 4, -2},
	"Jazz":           {6, 2, -2, 2, 6},
	"Electronic":     {10, 6, 0, 4, 8},
	"Classical":      {6, 2, 0, 2, 6},
	"Hip-Hop":        {10, 8, 2, 0, 4},
	"R&B":            {6, 10, 4, -2, 2},
	"Acoustic":       {4, 2, 0, 4, 4},
	"Late Night":     {6, 4, 2, 0, -2},
	"Loudness":       {8, 4, -4, 4, 2},
	"Small Speakers": {10, 8, 4, 2, 4},
}

// NormalizeEQPreset returns the canonical preset name, or Flat when unknown.
func NormalizeEQPreset(name string) string {
	name = strings.TrimSpace(name)
	for _, candidate := range EqualizerPresetNames {
		if strings.EqualFold(candidate, name) {
			return candidate
		}
	}
	return EqualizerDefaultPreset
}

// NormalizeEQGain clamps a band gain to ±12 dB and snaps it to half-decibels,
// matching the drag resolution of the original equalizer curve.
func NormalizeEQGain(gain float64) float64 {
	if math.IsNaN(gain) || math.IsInf(gain, 0) {
		return 0
	}
	if gain < EqualizerMinGainDB {
		gain = EqualizerMinGainDB
	} else if gain > EqualizerMaxGainDB {
		gain = EqualizerMaxGainDB
	}
	return math.Round(gain*2) / 2
}

// NormalizeEQGains always returns five valid gains.
func NormalizeEQGains(gains []float64) []float64 {
	out := make([]float64, EqualizerBandCount)
	for i := 0; i < EqualizerBandCount && i < len(gains); i++ {
		out[i] = NormalizeEQGain(gains[i])
	}
	return out
}

// EQPresetBands resolves a preset (or stored custom bands) to five gains.
func EQPresetBands(preset string, custom []float64) [EqualizerBandCount]float64 {
	preset = NormalizeEQPreset(preset)
	if preset == EqualizerCustomPreset {
		normalized := NormalizeEQGains(custom)
		var out [EqualizerBandCount]float64
		copy(out[:], normalized)
		return out
	}
	bands, ok := equalizerPresetBands[preset]
	if !ok {
		return [EqualizerBandCount]float64{}
	}
	return bands
}

// EQPresetIsFlat reports whether the resolved settings are the zero-gain curve.
func EQPresetIsFlat(preset string, custom []float64) bool {
	bands := EQPresetBands(preset, custom)
	for _, gain := range bands {
		if gain != 0 {
			return false
		}
	}
	return true
}
