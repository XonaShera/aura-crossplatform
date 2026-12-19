//go:build (linux && aura_static) || windows

package audio

import (
	"errors"
	"io"

	"github.com/hajimehoshi/go-mp3"
	"github.com/mewkiz/flac"
)

// pcmStream is a decoded PCM stream in 16-bit stereo little-endian frames.
type pcmStream interface {
	io.Reader
	SampleRate() int
}

// flacStreamReader adapts mewkiz/flac frames into 16-bit stereo PCM suitable
// for the pure-Go playback loop.
type flacStreamReader struct {
	stream   *flac.Stream
	rate     int
	bps      int
	channels int
	buf      []byte
}

func newFLACStreamReader(stream *flac.Stream) *flacStreamReader {
	info := stream.Info
	return &flacStreamReader{
		stream:   stream,
		rate:     int(info.SampleRate),
		bps:      int(info.BitsPerSample),
		channels: int(info.NChannels),
	}
}

func (r *flacStreamReader) SampleRate() int { return r.rate }

func flacSampleTo16(v int32, bps int) int16 {
	switch {
	case bps == 16:
		return int16(v)
	case bps > 16:
		return int16(v >> uint(bps-16))
	case bps < 16:
		return int16(v << uint(16-bps))
	default:
		return int16(v)
	}
}

func (r *flacStreamReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		frame, err := r.stream.ParseNext()
		if err != nil {
			return 0, err
		}
		if len(frame.Subframes) == 0 || len(frame.Subframes[0].Samples) == 0 {
			continue
		}
		left := frame.Subframes[0].Samples
		var right []int32
		if len(frame.Subframes) > 1 {
			right = frame.Subframes[1].Samples
		}
		if cap(r.buf) < len(left)*4 {
			r.buf = make([]byte, 0, len(left)*4)
		} else {
			r.buf = r.buf[:0]
		}
		for i, l := range left {
			rl := l
			if right != nil && i < len(right) {
				rl = right[i]
			}
			l16 := flacSampleTo16(l, r.bps)
			r16 := flacSampleTo16(rl, r.bps)
			r.buf = append(r.buf,
				byte(l16), byte(uint16(l16)>>8),
				byte(r16), byte(uint16(r16)>>8),
			)
		}
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

// openPCMStream detects FLAC or MP3 in the (already sniffed) stream and returns
// a 16-bit stereo PCM reader plus an optional duration estimate in ms.
func openPCMStream(reader io.Reader, sn *sniffReader, contentLength int64, head []byte) (pcmStream, int64, error) {
	if len(head) >= 4 && string(head[:4]) == "fLaC" {
		stream, err := flac.New(reader)
		if err != nil {
			return nil, 0, err
		}
		info := stream.Info
		if info.SampleRate == 0 || info.SampleRate > 768000 {
			return nil, 0, errors.New("audio: invalid FLAC sample rate")
		}
		if info.NChannels == 0 || info.NChannels > 8 {
			return nil, 0, errors.New("audio: invalid FLAC channel count")
		}
		var dur int64
		if info.NSamples > 0 {
			dur = int64(info.NSamples) * 1000 / int64(info.SampleRate)
		}
		return newFLACStreamReader(stream), dur, nil
	}
	dec, err := mp3.NewDecoder(reader)
	if err != nil {
		return nil, 0, err
	}
	if dec.SampleRate() <= 0 {
		return nil, 0, errors.New("audio: invalid MP3 sample rate")
	}
	var dur int64
	if d := estimateMP3DurationMS(sn.Bytes(), contentLength); d > 0 {
		dur = d
	}
	return dec, dur, nil
}
