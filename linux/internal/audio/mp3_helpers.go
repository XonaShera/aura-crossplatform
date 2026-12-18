package audio

import (
	"encoding/binary"
	"io"
	"strings"
)

// sniffReader records the first limit bytes read through it without delaying or
// altering the stream. It is used to inspect the first MP3 frame for duration
// information while the rest of the response is still streaming.
type sniffReader struct {
	r        io.Reader
	buf      []byte
	limit    int
	disabled bool
}

func newSniffReader(r io.Reader, limit int) *sniffReader {
	if limit < 0 {
		limit = 0
	}
	return &sniffReader{r: r, limit: limit}
}

func (s *sniffReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 && !s.disabled && len(s.buf) < s.limit {
		room := s.limit - len(s.buf)
		if n < room {
			room = n
		}
		s.buf = append(s.buf, p[:room]...)
	}
	return n, err
}

func (s *sniffReader) Bytes() []byte { return s.buf }

// Release drops the captured prefix once it has been inspected. The reader
// continues to pass through the underlying stream.
func (s *sniffReader) Release() {
	s.disabled = true
	s.buf = nil
}

// estimateMP3DurationMS estimates the duration of an MP3 stream from the first
// bytes of the stream and its total Content-Length. A Xing/Info header (if
// present in the sniffed prefix) yields an accurate duration for VBR files;
// otherwise a CBR estimate based on the first frame's bitrate is returned.
// It returns -1 when no reasonable estimate is possible.
func estimateMP3DurationMS(head []byte, contentLength int64) int64 {
	if len(head) < 4 {
		return -1
	}

	offset := 0
	if len(head) >= 10 && string(head[:3]) == "ID3" {
		size := int64(head[6]&0x7f)<<21 |
			int64(head[7]&0x7f)<<14 |
			int64(head[8]&0x7f)<<7 |
			int64(head[9]&0x7f)
		offset = int(10 + size)
		if head[5]&0x10 != 0 { // footer present
			offset += 10
		}
		if offset < 0 || offset > len(head) {
			return -1
		}
	}

	// MPEG audio frame sync, MPEG1/2/2.5 Layer III.
	for i := offset; i+4 <= len(head); i++ {
		if head[i] != 0xFF || head[i+1]&0xE0 != 0xE0 {
			continue
		}
		verID := (head[i+1] >> 3) & 0x03
		layer := (head[i+1] >> 1) & 0x03
		if verID == 1 || layer != 1 { // reserved version, or not Layer III
			continue
		}
		brIdx := (head[i+2] >> 4) & 0x0F
		srIdx := (head[i+2] >> 2) & 0x03
		if brIdx == 0 || brIdx == 15 || srIdx == 3 {
			continue
		}

		var bitrateKbps, sampleRate, samplesPerFrame int64
		switch verID {
		case 3: // MPEG1
			rates := [...]int64{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
			bitrateKbps = rates[brIdx]
			sampleRates := [...]int64{44100, 48000, 32000}
			sampleRate = sampleRates[srIdx]
			samplesPerFrame = 1152
		case 2, 0: // MPEG2 / MPEG2.5
			rates := [...]int64{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
			bitrateKbps = rates[brIdx]
			sampleRates := [...]int64{22050, 24000, 16000}
			if verID == 0 {
				sampleRates = [...]int64{11025, 12000, 8000}
			}
			sampleRate = sampleRates[srIdx]
			samplesPerFrame = 576
		}
		if bitrateKbps <= 0 || sampleRate <= 0 {
			continue
		}

		// Xing/Info header is located right after the side information.
		channelMode := (head[i+3] >> 6) & 0x03
		mono := channelMode == 3
		sideInfo := 32
		if verID == 3 {
			if mono {
				sideInfo = 17
			}
		} else if mono {
			sideInfo = 9
		} else {
			sideInfo = 17
		}
		xing := i + 4 + sideInfo
		if xing >= 0 && xing+12 <= len(head) {
			tag := string(head[xing : xing+4])
			if tag == "Xing" || tag == "Info" {
				flags := binary.BigEndian.Uint32(head[xing+4 : xing+8])
				if flags&0x01 != 0 {
					frames := int64(binary.BigEndian.Uint32(head[xing+8 : xing+12]))
					if frames > 0 {
						return frames * samplesPerFrame * 1000 / sampleRate
					}
				}
			}
		}

		if contentLength <= 0 {
			return -1
		}
		audioBytes := contentLength - int64(i)
		if audioBytes <= 0 {
			return -1
		}
		// bitrateKbps is in 1000 bit/s, so ms = bytes*8/bitrateKbps.
		return audioBytes * 8 / bitrateKbps
	}
	return -1
}

// applyGain multiplies little-endian signed 16-bit PCM samples by gain in place.
func applyGain(buf []byte, gain float64) {
	if !(gain > 0) { // also catches NaN
		for i := range buf {
			buf[i] = 0
		}
		return
	}
	if gain >= 1 {
		return
	}
	for i := 0; i+1 < len(buf); i += 2 {
		s := int16(uint16(buf[i]) | uint16(buf[i+1])<<8)
		v := int32(float64(s) * gain)
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		buf[i] = byte(v)
		buf[i+1] = byte(uint16(v) >> 8)
	}
}

// sanitizeHeaders copies HTTP headers while dropping entries that could inject
// extra headers or that net/http would reject.
func sanitizeHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	out := make(map[string]string, len(headers))
	for k, v := range headers {
		if k == "" || v == "" {
			continue
		}
		if strings.ContainsAny(k, "\r\n: \t") || strings.ContainsAny(v, "\r\n\x00") {
			continue
		}
		out[k] = v
	}
	return out
}
