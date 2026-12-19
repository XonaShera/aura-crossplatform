//go:build (linux && aura_static) || windows

package audio

import (
	"bufio"
	"errors"
	"io"

	"github.com/hajimehoshi/go-mp3"
	"github.com/mewkiz/flac/frame"
)

// pcmStream is a decoded PCM stream in 16-bit stereo little-endian frames.
type pcmStream interface {
	io.Reader
	SampleRate() int
}

// flacStreamInfo holds the parsed STREAMINFO metadata needed for normal
// playback and for fast frame-accurate HTTP Range seeking.
type flacStreamInfo struct {
	rate         int
	bps          int
	channels     int
	minBlockSize int
	maxBlockSize int
	totalSamples uint64
	dataStart    int64 // byte offset of the first audio frame
	fileSize     int64 // total stream/file size when known
}

// parseFLACMetadata reads the FLAC signature and metadata blocks, returning
// STREAMINFO and leaving the reader positioned at the first audio frame.
func parseFLACMetadata(r io.Reader) (*flacStreamInfo, error) {
	var sig [4]byte
	if _, err := io.ReadFull(r, sig[:]); err != nil {
		return nil, err
	}
	if string(sig[:]) != "fLaC" {
		return nil, errors.New("audio: invalid FLAC signature")
	}
	offset := int64(4)
	var info *flacStreamInfo
	for {
		var hdr [4]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return nil, err
		}
		last := hdr[0]&0x80 != 0
		typ := hdr[0] & 0x7F
		length := int64(hdr[1])<<16 | int64(hdr[2])<<8 | int64(hdr[3])
		offset += 4 + length
		if typ == 0 {
			if length != 34 {
				return nil, errors.New("audio: invalid FLAC STREAMINFO length")
			}
			var b [34]byte
			if _, err := io.ReadFull(r, b[:]); err != nil {
				return nil, err
			}
			info = &flacStreamInfo{
				minBlockSize: int(b[0])<<8 | int(b[1]),
				maxBlockSize: int(b[2])<<8 | int(b[3]),
				rate:         int(uint32(b[10])<<12 | uint32(b[11])<<4 | uint32(b[12])>>4),
				channels:     int((b[12]>>1)&0x07) + 1,
				bps:          int(((b[12]&0x01)<<4 | b[13]>>4)) + 1,
				totalSamples: uint64(b[13]&0x0F)<<32 |
					uint64(b[14])<<24 | uint64(b[15])<<16 | uint64(b[16])<<8 | uint64(b[17]),
			}
		} else {
			if _, err := io.CopyN(io.Discard, r, length); err != nil {
				return nil, err
			}
		}
		if last {
			break
		}
	}
	if info == nil {
		return nil, errors.New("audio: FLAC stream has no STREAMINFO block")
	}
	if info.rate == 0 || info.rate > 768000 {
		return nil, errors.New("audio: invalid FLAC sample rate")
	}
	if info.channels == 0 || info.channels > 8 {
		return nil, errors.New("audio: invalid FLAC channel count")
	}
	if info.bps == 0 || info.bps > 32 {
		return nil, errors.New("audio: invalid FLAC bits per sample")
	}
	info.dataStart = offset
	return info, nil
}

// flacStreamReader decodes mewkiz/flac frames into 16-bit stereo PCM. When
// targetSample is non-zero it drops frames/samples before that absolute sample
// (used after an HTTP Range seek starts on a frame just before the target).
type flacStreamReader struct {
	r            *bufio.Reader
	info         *flacStreamInfo
	buf          []byte
	targetSample uint64
}

func newFLACStreamReader(r io.Reader, info *flacStreamInfo, targetSample uint64) *flacStreamReader {
	return &flacStreamReader{
		r:            bufio.NewReaderSize(r, 64*1024),
		info:         info,
		targetSample: targetSample,
	}
}

func (r *flacStreamReader) SampleRate() int { return r.info.rate }

func (r *flacStreamReader) FLACInfo() *flacStreamInfo { return r.info }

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
		fr, err := frame.Parse(r.r)
		if err != nil {
			return 0, err
		}
		if len(fr.Subframes) == 0 || len(fr.Subframes[0].Samples) == 0 {
			continue
		}
		left := fr.Subframes[0].Samples
		var right []int32
		if len(fr.Subframes) > 1 {
			right = fr.Subframes[1].Samples
		}
		skip := 0
		if r.targetSample > 0 {
			frameStart := fr.SampleNumber()
			if frameStart < r.targetSample {
				delta := r.targetSample - frameStart
				if delta >= uint64(len(left)) {
					continue
				}
				skip = int(delta)
				left = left[skip:]
				if right != nil {
					if skip >= len(right) {
						right = nil
					} else {
						right = right[skip:]
					}
				}
			}
		}
		if len(left) == 0 {
			continue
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
			l16 := flacSampleTo16(l, r.info.bps)
			r16 := flacSampleTo16(rl, r.info.bps)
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
		info, err := parseFLACMetadata(reader)
		if err != nil {
			return nil, 0, err
		}
		info.fileSize = contentLength
		var dur int64
		if info.totalSamples > 0 {
			dur = int64(info.totalSamples) * 1000 / int64(info.rate)
		}
		return newFLACStreamReader(reader, info, 0), dur, nil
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
