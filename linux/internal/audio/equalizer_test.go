package audio

import (
	"encoding/binary"
	"math"
	"sync/atomic"
	"testing"
)

func writeStereoSine(buf []byte, freq, sampleRate, amplitude float64) {
	frames := len(buf) / 4
	for i := 0; i < frames; i++ {
		v := int16(math.Round(amplitude * math.Sin(2*math.Pi*freq*float64(i)/sampleRate)))
		binary.LittleEndian.PutUint16(buf[i*4:i*4+2], uint16(v))
		binary.LittleEndian.PutUint16(buf[i*4+2:i*4+4], uint16(v))
	}
}

func pcmRMS(buf []byte) float64 {
	frames := len(buf) / 4
	if frames == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < frames; i++ {
		l := float64(int16(binary.LittleEndian.Uint16(buf[i*4 : i*4+2])))
		r := float64(int16(binary.LittleEndian.Uint16(buf[i*4+2 : i*4+4])))
		sum += l*l + r*r
	}
	return math.Sqrt(sum / float64(frames*2))
}

func TestPCMEqualizerFlatMatchesGain(t *testing.T) {
	var settings atomic.Pointer[eqSettings]
	settings.Store(newEQSettings([]float64{0, 0, 0, 0, 0}))
	eq := newPCMEqualizer(44100, &settings)
	buf := make([]byte, 4410*4)
	writeStereoSine(buf, 440, 44100, 8000)
	plain := append([]byte(nil), buf...)
	eq.process(buf, 0.5)
	applyGain(plain, 0.5)
	for i := range buf {
		if buf[i] != plain[i] {
			t.Fatalf("flat EQ changed sample at byte %d: %d != %d", i, buf[i], plain[i])
		}
	}
}

func TestPCMEqualizerNilSettingsPassesThrough(t *testing.T) {
	eq := newPCMEqualizer(44100, nil)
	buf := make([]byte, 400)
	writeStereoSine(buf, 440, 44100, 1000)
	plain := append([]byte(nil), buf...)
	eq.process(buf, 1)
	for i := range buf {
		if buf[i] != plain[i] {
			t.Fatalf("unconfigured EQ changed sample at %d", i)
		}
	}
}

func TestPCMEqualizerBoostIncreasesBand(t *testing.T) {
	var settings atomic.Pointer[eqSettings]
	settings.Store(newEQSettings([]float64{10, 0, 0, 0, 0}))
	eq := newPCMEqualizer(44100, &settings)
	buf := make([]byte, 4410*4)
	writeStereoSine(buf, 60, 44100, 3000)
	eq.process(buf, 1)
	// Ignore the filter's startup transient.
	boosted := pcmRMS(buf[1000*4:])

	flat := make([]byte, 4410*4)
	writeStereoSine(flat, 60, 44100, 3000)
	if got := pcmRMS(flat[1000*4:]); boosted <= got*1.5 {
		t.Fatalf("60 Hz +10 dB did not boost enough: boosted RMS %.1f, flat %.1f", boosted, got)
	}
}

func TestPCMEqualizerUpdateAndBypass(t *testing.T) {
	var settings atomic.Pointer[eqSettings]
	settings.Store(newEQSettings([]float64{12, 0, 0, 0, 0}))
	eq := newPCMEqualizer(48000, &settings)
	buf := make([]byte, 1024)
	writeStereoSine(buf, 100, 48000, 1000)
	eq.process(buf, 1)
	// Switching to flat resets and uses the identity path.
	settings.Store(newEQSettings([]float64{0, 0, 0, 0, 0}))
	flatBuf := make([]byte, 1024)
	writeStereoSine(flatBuf, 100, 48000, 1000)
	plain := append([]byte(nil), flatBuf...)
	eq.process(flatBuf, 1)
	for i := range flatBuf {
		if flatBuf[i] != plain[i] {
			t.Fatalf("bypass after update differs at %d", i)
		}
	}
	if got := normalizeEQGains([]float64{math.NaN(), 99, -99, 1.5, 3}); got != [5]float64{0, 12, -12, 1.5, 3} {
		t.Fatalf("normalizeEQGains = %v", got)
	}
}
