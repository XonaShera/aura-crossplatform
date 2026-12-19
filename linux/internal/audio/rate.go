package audio

import "math"

// clampPlaybackRate keeps varispeed pitch/speed ratios inside a sane range.
func clampPlaybackRate(rate float64) float64 {
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
		return 1
	}
	if rate < 0.25 {
		return 0.25
	}
	if rate > 4 {
		return 4
	}
	return rate
}
