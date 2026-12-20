//go:build (linux && aura_static) || windows

package audio

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/mewkiz/flac/frame"
)

const (
	flacRangeChunkBytes  = 128 * 1024
	flacRangeSafetyBytes = 64 * 1024
)

var errRangeUnsupported = errors.New("audio: HTTP Range not supported")

func (s *session) newRangeRequest(start, end int64) (*http.Request, error) {
	req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, s.uri, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("Accept-Encoding", "identity")
	return req, nil
}

func (s *session) httpRangeBytes(start, end int64) ([]byte, error) {
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	req, err := s.newRangeRequest(start, end)
	if err != nil {
		return nil, err
	}
	resp, err := streamHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return nil, errRangeUnsupported
	}
	limit := end - start + 1
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) == 0 {
		return nil, errors.New("audio: empty range response")
	}
	return data, nil
}

func (s *session) openRangeStream(start, end int64) (io.ReadCloser, error) {
	req, err := s.newRangeRequest(start, end)
	if err != nil {
		return nil, err
	}
	resp, err := streamHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, errRangeUnsupported
	}
	return resp.Body, nil
}

// scanFLACChunk looks for valid FLAC frame headers in a byte chunk. It returns
// the latest frame starting at or before target and the earliest frame after
// target, which lets the caller converge on the target frame in a couple of
// small Range requests instead of downloading and decoding the whole prefix.
func scanFLACChunk(data []byte, info *flacStreamInfo, target uint64) (beforePos int, beforeSample uint64, haveBefore bool, afterPos int, afterSample uint64, haveAfter bool) {
	for i := 0; i+4 <= len(data); i++ {
		if data[i] != 0xFF || data[i+1]&0xFC != 0xF8 {
			continue
		}
		fr, err := frame.New(bytes.NewReader(data[i:]))
		if err != nil {
			continue
		}
		if fr.BlockSize == 0 {
			continue
		}
		if info.maxBlockSize > 0 && int(fr.BlockSize) > info.maxBlockSize {
			continue
		}
		if fr.SampleRate != 0 && int(fr.SampleRate) != info.rate {
			continue
		}
		if fr.BitsPerSample != 0 && int(fr.BitsPerSample) != info.bps {
			continue
		}
		sample := fr.SampleNumber()
		if info.totalSamples != 0 && sample > info.totalSamples {
			continue
		}
		if sample <= target {
			if !haveBefore || sample > beforeSample {
				beforePos, beforeSample, haveBefore = i, sample, true
			}
		} else if !haveAfter || sample < afterSample {
			afterPos, afterSample, haveAfter = i, sample, true
		}
	}
	return
}

func clampInt64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// tryFastFLACSeek resolves a seek target to a FLAC frame offset using small
// HTTP Range probes and opens a ranged stream at that frame. It returns
// ok=false when the server/session does not support it, so the caller can fall
// back to the sequential decode-skip path.
func (s *session) tryFastFLACSeek(meta *flacStreamInfo) (io.ReadCloser, pcmStream, int64, bool, error) {
	if meta == nil || s.local || s.fake || s.startMS <= 0 || meta.rate <= 0 || meta.totalSamples == 0 || meta.fileSize <= meta.dataStart {
		return nil, nil, 0, false, nil
	}
	targetSamples := uint64((s.startMS*int64(meta.rate) + 500) / 1000)
	if targetSamples == 0 || targetSamples >= meta.totalSamples {
		return nil, nil, 0, false, nil
	}
	audioBytes := float64(meta.fileSize - meta.dataStart)
	avgBytesPerSample := audioBytes / float64(meta.totalSamples)
	if avgBytesPerSample <= 0 {
		return nil, nil, 0, false, nil
	}
	est := meta.dataStart + int64(float64(targetSamples)*avgBytesPerSample)
	maxOffset := meta.fileSize - 1
	chosenOffset := int64(-1)
	for iter := 0; iter < 7; iter++ {
		est = clampInt64(est, meta.dataStart, maxOffset)
		// Probe a window starting slightly before the estimate so the frame
		// containing the target is included even when the estimate lands just
		// inside the following frame.
		chunkStart := clampInt64(est-flacRangeSafetyBytes, meta.dataStart, maxOffset)
		chunkEnd := chunkStart + flacRangeChunkBytes - 1
		if chunkEnd > maxOffset {
			chunkEnd = maxOffset
		}
		data, err := s.httpRangeBytes(chunkStart, chunkEnd)
		if err != nil {
			return nil, nil, 0, false, nil
		}
		beforePos, beforeSample, haveBefore, afterPos, afterSample, haveAfter := scanFLACChunk(data, meta, targetSamples)
		if haveBefore {
			absBefore := chunkStart + int64(beforePos)
			gap := targetSamples - beforeSample
			// Even if the exact frame is slightly further back, decoding a
			// fraction of a second is practically instant; stop once close.
			if haveAfter || gap <= uint64(meta.rate) {
				chosenOffset = absBefore
				break
			}
			est = absBefore + int64(float64(int64(gap))*avgBytesPerSample)
			continue
		}
		if haveAfter {
			absAfter := chunkStart + int64(afterPos)
			diff := int64(targetSamples) - int64(afterSample) // negative
			est = absAfter + int64(float64(diff)*avgBytesPerSample)
			continue
		}
		// No frame header in this probe; bail out to the fallback path.
		break
	}
	if chosenOffset < 0 || chosenOffset < meta.dataStart || chosenOffset >= meta.fileSize {
		return nil, nil, 0, false, nil
	}
	body, _, err := newResilientHTTPStream(s.ctx, s.uri, s.headers, chosenOffset, meta.fileSize)
	if err != nil {
		return nil, nil, 0, false, nil
	}
	infoCopy := *meta
	reader := newFLACStreamReader(body, &infoCopy, targetSamples)
	dur := int64(infoCopy.totalSamples) * 1000 / int64(infoCopy.rate)
	return body, reader, dur, true, nil
}
