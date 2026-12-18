package appcore

import "math"

// The UI slider and MPRIS Volume both work in percent (0..1). They map to the
// player's linear gain with a cubic perceptual curve, like desktop mixers:
// 50% is -18 dB, 10% is -60 dB and 1% is -120 dB. That gives a much wider
// dynamic range than a linear or -40 dB-floor mapping so quiet settings really
// are quiet on both Linux and Windows.
func VolumeGainFromPercent(percent float64) float64 {
	if math.IsNaN(percent) || percent <= 0 {
		return 0
	}
	if percent >= 1 {
		return 1
	}
	return percent * percent * percent
}

// VolumePercentFromGain is the inverse of VolumeGainFromPercent.
func VolumePercentFromGain(gain float64) float64 {
	if math.IsNaN(gain) || gain <= 0 {
		return 0
	}
	if gain >= 1 {
		return 1
	}
	return math.Cbrt(gain)
}
