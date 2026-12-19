//go:build (linux && aura_static) || windows

package audio

import (
	"encoding/binary"
	"io"
	"math"
	"sync/atomic"
	"testing"
)

type slicePCMStream struct {
	samples []int16
	pos     int
}

func (s *slicePCMStream) SampleRate() int { return 44100 }

func (s *slicePCMStream) Read(p []byte) (int, error) {
	frames := len(p) / 4
	if frames <= 0 {
		return 0, nil
	}
	written := 0
	for written < frames && s.pos < len(s.samples) {
		v := uint16(s.samples[s.pos])
		out := p[written*4:]
		binary.LittleEndian.PutUint16(out[0:2], v)
		binary.LittleEndian.PutUint16(out[2:4], v)
		s.pos++
		written++
	}
	if written == 0 {
		return 0, io.EOF
	}
	return written * 4, nil
}

func makeRamp(n int) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(i * 50)
	}
	return out
}

func makePeriodicRamp(n, period int) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16((i % period) * 50)
	}
	return out
}

func readAllStereo(t *testing.T, r *pcmSpeedReader, framesPerRead int) []int16 {
	t.Helper()
	buf := make([]byte, framesPerRead*4)
	var left []int16
	for {
		n, err := r.Read(buf)
		for i := 0; i+4 <= n; i += 4 {
			left = append(left, int16(binary.LittleEndian.Uint16(buf[i:i+2])))
		}
		if err == io.EOF {
			return left
		}
		if err != nil {
			t.Fatalf("read: %v", err)
		}
	}
}

func storeRate(bits *atomic.Uint64, rate float64) {
	bits.Store(math.Float64bits(rate))
}

func TestPCMReaderIdentityAtNormalRate(t *testing.T) {
	src := &slicePCMStream{samples: makeRamp(500)}
	var bits atomic.Uint64
	upper := uint64(math.Float64bits(1))
	bits.Store(upper)
	r := newPCMSpeedReader(src, &bits)
	got := readAllStereo(t, r, 64)
	if len(got) != 500 {
		t.Fatalf("got %d frames, want 500", len(got))
	}
	for i, v := range got {
		if v != int16(i*50) {
			t.Fatalf("frame %d = %d, want %d", i, v, int16(i*50))
		}
	}
	if r.ContentFrames() != 500 {
		t.Fatalf("ContentFrames = %d, want 500", r.ContentFrames())
	}
}

func TestPCMReaderResamplesAtDoubleAndHalfRate(t *testing.T) {
	for _, tc := range []struct {
		rate       float64
		wantFrames int
		wantSecond int16
	}{
		{rate: 2, wantFrames: 250, wantSecond: 100},
		{rate: 0.5, wantFrames: 1000, wantSecond: 25},
	} {
		src := &slicePCMStream{samples: makeRamp(500)}
		var bits atomic.Uint64
		storeRate(&bits, tc.rate)
		r := newPCMSpeedReader(src, &bits)
		got := readAllStereo(t, r, 64)
		if len(got) != tc.wantFrames {
			t.Fatalf("rate %v: got %d frames, want %d", tc.rate, len(got), tc.wantFrames)
		}
		if got[0] != 0 || got[1] != tc.wantSecond {
			t.Fatalf("rate %v: first frames %d,%d, want 0,%d", tc.rate, got[0], got[1], tc.wantSecond)
		}
		if r.ContentFrames() != 500 {
			t.Fatalf("rate %v: ContentFrames = %d, want 500", tc.rate, r.ContentFrames())
		}
	}
}

func TestPCMReaderContentFramesSurviveCompaction(t *testing.T) {
	const total = 12000
	src := &slicePCMStream{samples: makePeriodicRamp(total, 600)}
	var bits atomic.Uint64
	storeRate(&bits, 1.5)
	r := newPCMSpeedReader(src, &bits)
	got := readAllStereo(t, r, 128)
	if len(got) < total*2/3-2 || len(got) > total*2/3+2 {
		t.Fatalf("unexpected output frame count %d for rate 1.5 over %d source frames", len(got), total)
	}
	if r.ContentFrames() != total {
		t.Fatalf("ContentFrames after compaction = %d, want %d", r.ContentFrames(), total)
	}
}

func TestPCMReaderRateChangesMidStream(t *testing.T) {
	const total = 4000
	src := &slicePCMStream{samples: makePeriodicRamp(total, 600)}
	var bits atomic.Uint64
	storeRate(&bits, 1)
	r := newPCMSpeedReader(src, &bits)
	buf := make([]byte, 101*4)
	n, err := r.Read(buf)
	if err != nil || n != len(buf) {
		t.Fatalf("first read: n=%d err=%v", n, err)
	}
	storeRate(&bits, 2)
	rest := readAllStereo(t, r, 64)
	totalOut := 101 + len(rest)
	if totalOut < 1900 || totalOut > 2100 {
		t.Fatalf("expected about 2000 output frames with rate change, got %d", totalOut)
	}
	if r.ContentFrames() != total {
		t.Fatalf("ContentFrames = %d, want %d", r.ContentFrames(), total)
	}
}

func TestClampPlaybackRate(t *testing.T) {
	if got := clampPlaybackRate(math.NaN()); got != 1 {
		t.Fatalf("NaN -> %v, want 1", got)
	}
	if got := clampPlaybackRate(0); got != 1 {
		t.Fatalf("0 -> %v, want 1", got)
	}
	if got := clampPlaybackRate(0.1); got != 0.25 {
		t.Fatalf("0.1 -> %v, want 0.25", got)
	}
	if got := clampPlaybackRate(9); got != 4 {
		t.Fatalf("9 -> %v, want 4", got)
	}
	if got := clampPlaybackRate(1.2); got != 1.2 {
		t.Fatalf("1.2 -> %v, want 1.2", got)
	}
}
