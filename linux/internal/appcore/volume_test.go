package appcore

import (
	"math"
	"testing"
)

func TestVolumeCurveDynamicRange(t *testing.T) {
	cases := []struct {
		percent float64
		gain    float64
	}{
		{0, 0},
		{0.01, 1e-6},
		{0.1, 1e-3},
		{0.5, 0.125},
		{1, 1},
	}
	for _, c := range cases {
		got := VolumeGainFromPercent(c.percent)
		if math.Abs(got-c.gain) > 1e-12 {
			t.Fatalf("VolumeGainFromPercent(%v) = %v, want %v", c.percent, got, c.gain)
		}
		back := VolumePercentFromGain(got)
		if math.Abs(back-c.percent) > 1e-9 {
			t.Fatalf("VolumePercentFromGain(%v) = %v, want %v", got, back, c.percent)
		}
	}
	if VolumeGainFromPercent(2) != 1 || VolumeGainFromPercent(-1) != 0 || VolumeGainFromPercent(math.NaN()) != 0 {
		t.Fatalf("expected clamping for out-of-range percentages")
	}
	if VolumePercentFromGain(2) != 1 || VolumePercentFromGain(-1) != 0 || VolumePercentFromGain(math.NaN()) != 0 {
		t.Fatalf("expected clamping for out-of-range gains")
	}
}
