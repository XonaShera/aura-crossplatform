package audio

import (
	"encoding/binary"
	"math"
	"sync/atomic"
)

const (
	equalizerBandCount = 5
	equalizerMinGainDB = -12.0
	equalizerMaxGainDB = 12.0
)

var equalizerBandFrequencies = [equalizerBandCount]float64{60, 230, 910, 3600, 14000}

type eqSettings struct {
	gains [equalizerBandCount]float64
	flat  bool
}

func clampEQGain(gain float64) float64 {
	if math.IsNaN(gain) || math.IsInf(gain, 0) {
		return 0
	}
	if gain < equalizerMinGainDB {
		return equalizerMinGainDB
	}
	if gain > equalizerMaxGainDB {
		return equalizerMaxGainDB
	}
	return gain
}

func normalizeEQGains(gains []float64) [equalizerBandCount]float64 {
	var out [equalizerBandCount]float64
	for i := 0; i < equalizerBandCount && i < len(gains); i++ {
		out[i] = clampEQGain(gains[i])
	}
	return out
}

func newEQSettings(gains []float64) *eqSettings {
	s := &eqSettings{gains: normalizeEQGains(gains)}
	s.flat = true
	for _, g := range s.gains {
		if g != 0 {
			s.flat = false
			break
		}
	}
	return s
}

// biquad implements one RBJ peaking EQ band with independent state per
// stereo channel (transposed direct form II).
type eqBiquad struct {
	b0, b1, b2 float64
	a1, a2     float64
	z1, z2     [2]float64
}

func (b *eqBiquad) reset() {
	b.z1 = [2]float64{}
	b.z2 = [2]float64{}
}

// setPeakingEQ computes the same peaking bell the original Aura equalizer
// uses (Q = 1.0).
func (b *eqBiquad) setPeakingEQ(freq, gain, q, sampleRate float64) {
	if gain == 0 || sampleRate <= 0 {
		b.b0, b.b1, b.b2, b.a1, b.a2 = 1, 0, 0, 0, 0
		return
	}
	a := math.Pow(10, gain/40)
	w0 := 2 * math.Pi * freq / sampleRate
	alpha := math.Sin(w0) / (2 * q)
	cosW0 := math.Cos(w0)
	a0 := 1 + alpha/a
	b.b0 = (1 + alpha*a) / a0
	b.b1 = (-2 * cosW0) / a0
	b.b2 = (1 - alpha*a) / a0
	b.a1 = (-2 * cosW0) / a0
	b.a2 = (1 - alpha/a) / a0
}

func (b *eqBiquad) process(ch int, x float64) float64 {
	y := b.b0*x + b.z1[ch]
	b.z1[ch] = b.b1*x - b.a1*y + b.z2[ch]
	b.z2[ch] = b.b2*x - b.a2*y
	return y
}

// pcmEqualizer filters 16-bit stereo PCM in-place. Coefficients rebuild when
// the player's atomic EQ settings change; filter memory is per session/player.
type pcmEqualizer struct {
	settings   *atomic.Pointer[eqSettings]
	current    *eqSettings
	sampleRate float64
	bands      [equalizerBandCount]eqBiquad
	bypass     bool
}

func newPCMEqualizer(sampleRate int, settings *atomic.Pointer[eqSettings]) *pcmEqualizer {
	return &pcmEqualizer{settings: settings, sampleRate: float64(sampleRate), bypass: true}
}

func (e *pcmEqualizer) configure(s *eqSettings) {
	wasFlat := e.current == nil || e.bypass
	e.current = s
	if s == nil || s.flat {
		e.bypass = true
		for i := range e.bands {
			e.bands[i].reset()
		}
		return
	}
	e.bypass = false
	sr := e.sampleRate
	if sr <= 0 {
		sr = 44100
	}
	for i, freq := range equalizerBandFrequencies {
		e.bands[i].setPeakingEQ(freq, s.gains[i], 1.0, sr)
	}
	if wasFlat {
		for i := range e.bands {
			e.bands[i].reset()
		}
	}
}

func clampPCMFloat(v float64) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(math.Round(v))
}

// process applies the five-band equalizer and output gain to stereo 16-bit
// little-endian PCM. When flat or unconfigured it falls back to the fast gain
// path.
func (e *pcmEqualizer) process(buf []byte, gain float64) {
	if e == nil {
		applyGain(buf, gain)
		return
	}
	var s *eqSettings
	if e.settings != nil {
		s = e.settings.Load()
	}
	if s != e.current {
		e.configure(s)
	}
	if e.bypass {
		applyGain(buf, gain)
		return
	}
	for i := 0; i+4 <= len(buf); i += 4 {
		left := float64(int16(binary.LittleEndian.Uint16(buf[i : i+2])))
		right := float64(int16(binary.LittleEndian.Uint16(buf[i+2 : i+4])))
		for b := range e.bands {
			left = e.bands[b].process(0, left)
			right = e.bands[b].process(1, right)
		}
		left *= gain
		right *= gain
		binary.LittleEndian.PutUint16(buf[i:i+2], uint16(clampPCMFloat(left)))
		binary.LittleEndian.PutUint16(buf[i+2:i+4], uint16(clampPCMFloat(right)))
	}
}
