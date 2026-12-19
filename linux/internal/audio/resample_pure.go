//go:build (linux && aura_static) || windows

package audio

import (
	"encoding/binary"
	"io"
	"math"
	"sync/atomic"
)

// Player rate control shared by the pure-Go Linux and Windows backends.
func (p *Player) SetRate(rate float64) {
	rate = clampPlaybackRate(rate)
	old := math.Float64frombits(p.rateBits.Load())
	if old == rate {
		return
	}
	p.mu.Lock()
	s := p.sess
	p.mu.Unlock()
	if s != nil {
		s.reanchorRate(old)
	}
	p.rateBits.Store(math.Float64bits(rate))
}

func (p *Player) rate() float64 {
	return clampPlaybackRate(math.Float64frombits(p.rateBits.Load()))
}

func (s *session) setRateAnchor(contentFrames, outputFrames int64) {
	s.rateMu.Lock()
	s.rateBaseContent = contentFrames
	s.rateBaseOut = outputFrames
	s.rateMu.Unlock()
}

func (s *session) reanchorRate(oldRate float64) {
	playedBytes, ok := s.devicePositionBytes()
	if !ok {
		return
	}
	playedOut := playedBytes / 4
	s.rateMu.Lock()
	content := s.rateBaseContent + int64(math.Round(float64(playedOut-s.rateBaseOut)*oldRate))
	if content < 0 {
		content = 0
	}
	s.rateBaseContent = content
	s.rateBaseOut = playedOut
	s.rateMu.Unlock()
}

func (s *session) contentFramesPlayed() (int64, bool) {
	playedBytes, ok := s.devicePositionBytes()
	if !ok {
		return 0, false
	}
	playedOut := playedBytes / 4
	rate := s.player.rate()
	s.rateMu.Lock()
	baseContent, baseOut := s.rateBaseContent, s.rateBaseOut
	s.rateMu.Unlock()
	content := baseContent + int64(math.Round(float64(playedOut-baseOut)*rate))
	if content < 0 {
		content = 0
	}
	return content, true
}

// pcmSpeedReader resamples 16-bit stereo PCM by a dynamic varispeed rate:
// raising the rate plays faster and raises the pitch, lowering it slows down
// and deepens the pitch (linear interpolation, same model as AVPlayer
// varispeed used by the original app).
type pcmSpeedReader struct {
	src          pcmStream
	rate         *atomic.Uint64
	buf          []byte
	tmp          []byte
	pos          float64 // source frame position relative to buf[0]
	consumed     int64   // source frames dropped from the front of buf
	sourceFrames int64   // total source frames read from the decoder
	sourceDone   bool
	sourceErr    error
}

func newPCMSpeedReader(src pcmStream, rateBits *atomic.Uint64) *pcmSpeedReader {
	return &pcmSpeedReader{src: src, rate: rateBits, tmp: make([]byte, 4096)}
}

func (r *pcmSpeedReader) SampleRate() int { return r.src.SampleRate() }

// ContentFrames returns the number of source frames consumed so far.
func (r *pcmSpeedReader) ContentFrames() int64 {
	n := r.consumed + int64(math.Floor(r.pos))
	if n < 0 {
		return 0
	}
	if r.sourceFrames > 0 && n > r.sourceFrames {
		n = r.sourceFrames
	}
	return n
}

func (r *pcmSpeedReader) currentRate() float64 {
	return clampPlaybackRate(math.Float64frombits(r.rate.Load()))
}

func (r *pcmSpeedReader) fill() {
	for {
		n, err := r.src.Read(r.tmp)
		if n > 0 {
			n -= n % 4
			r.buf = append(r.buf, r.tmp[:n]...)
			r.sourceFrames += int64(n / 4)
		}
		if err != nil {
			r.sourceDone = true
			r.sourceErr = err
			return
		}
		if n == 0 {
			r.sourceDone = true
			r.sourceErr = io.EOF
			return
		}
		return
	}
}

func interpolateSample(a, b int16, frac float64) int16 {
	v := float64(a) + (float64(b)-float64(a))*frac
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(math.Round(v))
}

func (r *pcmSpeedReader) Read(p []byte) (int, error) {
	framesOut := len(p) / 4
	if framesOut <= 0 {
		return 0, nil
	}
	written := 0
	for written < framesOut {
		need := int(math.Floor(r.pos))
		for len(r.buf)/4 <= need+1 && !r.sourceDone {
			r.fill()
		}
		frames := len(r.buf) / 4
		if need >= frames {
			if written > 0 {
				break
			}
			if r.sourceErr != nil && r.sourceErr != io.EOF {
				return 0, r.sourceErr
			}
			return 0, io.EOF
		}
		next := need + 1
		if next >= frames {
			next = need
		}
		frac := r.pos - float64(need)
		b0 := r.buf[need*4:]
		b1 := r.buf[next*4:]
		l0 := int16(binary.LittleEndian.Uint16(b0[0:2]))
		r0 := int16(binary.LittleEndian.Uint16(b0[2:4]))
		l1 := int16(binary.LittleEndian.Uint16(b1[0:2]))
		r1 := int16(binary.LittleEndian.Uint16(b1[2:4]))
		out := p[written*4:]
		binary.LittleEndian.PutUint16(out[0:2], uint16(interpolateSample(l0, l1, frac)))
		binary.LittleEndian.PutUint16(out[2:4], uint16(interpolateSample(r0, r1, frac)))
		written++
		r.pos += r.currentRate()
		if r.pos < 0 {
			r.pos = 0
		}
		// Periodically discard consumed frames to keep the buffer bounded.
		if drop := int(math.Floor(r.pos)); drop > 2048 && drop <= len(r.buf)/4 {
			copy(r.buf, r.buf[drop*4:])
			r.buf = r.buf[:len(r.buf)-drop*4]
			r.pos -= float64(drop)
			r.consumed += int64(drop)
		}
	}
	if written == 0 {
		if r.sourceErr != nil && r.sourceErr != io.EOF {
			return 0, r.sourceErr
		}
		return 0, io.EOF
	}
	return written * 4, nil
}

// contentSamplesFor returns the source-content frame count for a decoder
// stream, accounting for speed resampling when present.
func contentSamplesFor(dec pcmStream, baseSamples int64) int64 {
	if c, ok := dec.(interface{ ContentFrames() int64 }); ok {
		v := baseSamples + c.ContentFrames()
		if v < baseSamples {
			v = baseSamples
		}
		return v
	}
	return baseSamples
}
