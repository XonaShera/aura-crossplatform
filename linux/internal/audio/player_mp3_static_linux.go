//go:build linux && aura_static

package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// EventType mirrors the Linux player API.
type EventType int

const (
	EventNone EventType = iota
	EventEOS
	EventError
	EventBuffering
)

type Event struct {
	Type      EventType
	Message   string
	Buffering int
}

const (
	realBufferCount = 8
	realBufferSize  = 4096 // bytes = 1024 frames (~23 ms at 44.1 kHz)
	pollInterval    = 5 * time.Millisecond
)

// pcmDevice is the platform audio sink used by the pure-Go MP3 player.
var errDeviceClosed = errors.New("audio: device is closed")

type pcmDevice interface {
	buffer(i int) []byte
	prepareWrite(i, n int) error
	isDone(i int) bool
	finish()
	positionBytes() (int64, error)
	pause()
	restart()
	shutdown()
}

// Player streams HTTP audio, decodes MP3 with go-mp3 and plays 16-bit stereo
// PCM through the platform sink (waveOut on Windows, ALSA on Linux). It is
// pure Go on both platforms apart from the small ALSA C shim on Linux.
type Player struct {
	mu    sync.Mutex
	seq   uint64
	sess  *session
	state int
	fake  bool

	event    Event
	hasEvent bool

	gainBits atomic.Uint64
	rateBits atomic.Uint64
	eq       atomic.Pointer[eqSettings]
}

func New() *Player {
	p := &Player{state: 1}
	p.gainBits.Store(math.Float64bits(1))
	p.rateBits.Store(math.Float64bits(1))
	return p
}

func clampGain(volume float64) float64 {
	if math.IsNaN(volume) || volume <= 0 {
		return 0
	}
	if volume >= 1 {
		return 1
	}
	return volume
}

func (p *Player) SetFakeAudio(fake bool) {
	p.mu.Lock()
	p.fake = fake
	p.mu.Unlock()
}

// SetVolume updates the software PCM gain without taking the player mutex, so
// it is safe to call from high-frequency fade/crossfade loops.
func (p *Player) SetVolume(volume float64) {
	p.gainBits.Store(math.Float64bits(clampGain(volume)))
}

func (p *Player) gain() float64 {
	return math.Float64frombits(p.gainBits.Load())
}

// SetEqualizer updates the five-band equalizer gains (dB, -12..12). Safe to
// call from any goroutine while playback is running.
func (p *Player) SetEqualizer(gains []float64) {
	p.eq.Store(newEQSettings(gains))
}

func isFileURI(uri string) bool {
	u, err := url.Parse(uri)
	return err == nil && strings.EqualFold(u.Scheme, "file")
}

func (p *Player) Play(uri string, headers map[string]string) error {
	return p.start(uri, headers, 0, false, nil)
}

func (p *Player) start(uri string, headers map[string]string, startMS int64, paused bool, seekMeta *flacStreamInfo) error {
	hdr := sanitizeHeaders(headers)
	if startMS < 0 {
		startMS = 0
	}

	p.mu.Lock()
	old := p.sess
	p.sess = nil
	if old != nil {
		old.cancel()
	}
	p.seq++
	id := p.seq
	p.state = 1
	p.hasEvent = false
	p.event = Event{}
	fake := p.fake
	p.mu.Unlock()

	if old != nil {
		<-old.done
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &session{
		id:       id,
		uri:      uri,
		headers:  hdr,
		fake:     fake,
		player:   p,
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
		wake:     make(chan struct{}),
		startMS:  startMS,
		seekMeta: seekMeta,
		local:    isFileURI(uri),
		paused:   paused,
	}

	p.mu.Lock()
	if p.seq != id {
		p.mu.Unlock()
		cancel()
		return nil
	}
	p.sess = s
	if paused {
		p.state = 3
	} else {
		p.state = 4
	}
	p.mu.Unlock()
	go s.run()
	return nil
}

func (p *Player) Pause() {
	var s *session
	p.mu.Lock()
	if p.sess != nil && p.state == 4 {
		p.state = 3
		s = p.sess
	}
	p.mu.Unlock()
	if s != nil {
		s.setPaused(true)
	}
}

func (p *Player) Resume() {
	var s *session
	p.mu.Lock()
	if p.sess != nil && p.state == 3 {
		p.state = 4
		s = p.sess
	}
	p.mu.Unlock()
	if s != nil {
		s.setPaused(false)
	}
}

func (p *Player) stopAndWait() {
	p.mu.Lock()
	s := p.sess
	p.sess = nil
	p.state = 1
	p.seq++
	p.hasEvent = false
	p.event = Event{}
	if s != nil {
		s.cancel()
	}
	p.mu.Unlock()
	if s != nil {
		<-s.done
	}
}

func (p *Player) Stop() {
	p.stopAndWait()
}

func (p *Player) Close() {
	p.stopAndWait()
}

// Seek restarts the current stream from the target position. Local files
// reopen at the target frame; network streams reopen and decode/discard PCM up
// to the target, since direct raw streams (notably MP3 and lossless FLAC)
// ignore the Subsonic timeOffset parameter.
func (p *Player) Seek(seconds float64) bool {
	if seconds < 0 {
		seconds = 0
	}
	p.mu.Lock()
	s := p.sess
	if s == nil {
		p.mu.Unlock()
		return false
	}
	paused := p.state == 3
	uri, headers := s.uri, s.headers
	seekMeta := s.flacMeta.Load()
	p.mu.Unlock()
	return p.start(uri, headers, int64(math.Round(seconds*1000)), paused, seekMeta) == nil
}

func (p *Player) PositionMS() int64 {
	p.mu.Lock()
	s := p.sess
	p.mu.Unlock()
	if s == nil {
		return -1
	}
	return s.positionMS()
}

func (p *Player) DurationMS() int64 {
	p.mu.Lock()
	s := p.sess
	p.mu.Unlock()
	if s == nil {
		return -1
	}
	d := s.durationMS.Load()
	if d > 0 {
		return d
	}
	return -1
}

func (p *Player) State() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

func (p *Player) Poll() Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sess == nil || !p.hasEvent {
		return Event{Type: EventNone, Buffering: -1}
	}
	ev := p.event
	p.hasEvent = false
	p.event = Event{}
	if ev.Buffering == 0 {
		ev.Buffering = -1
	}
	return ev
}

func (p *Player) emit(id uint64, ev Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sess == nil || p.sess.id != id {
		return
	}
	if ev.Type != EventError && ev.Type != EventEOS {
		ev.Buffering = -1
	}
	p.event = ev
	p.hasEvent = true
	if ev.Type == EventError {
		p.state = 1
	}
}

type session struct {
	id      uint64
	uri     string
	headers map[string]string
	fake    bool
	local   bool
	player  *Player
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}

	startMS     int64
	baseSamples int64
	seekMeta    *flacStreamInfo

	sampleRate          atomic.Int64
	durationMS          atomic.Int64
	decodedSamples      atomic.Int64
	fakePositionSamples atomic.Int64
	finalSamples        atomic.Int64
	flacMeta            atomic.Pointer[flacStreamInfo]

	devMu sync.Mutex
	dev   pcmDevice

	rateMu          sync.Mutex
	rateBaseContent int64
	rateBaseOut     int64

	pauseMu sync.Mutex
	paused  bool
	wake    chan struct{}
}

func (s *session) setDevice(d pcmDevice) {
	s.devMu.Lock()
	s.dev = d
	s.devMu.Unlock()
}

func (s *session) device() pcmDevice {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	return s.dev
}

func (s *session) devicePositionBytes() (int64, bool) {
	dev := s.device()
	if dev == nil {
		return 0, false
	}
	b, err := dev.positionBytes()
	if err != nil {
		return 0, false
	}
	return b, true
}

func (s *session) positionMS() int64 {
	rate := s.sampleRate.Load()
	if rate <= 0 {
		return 0
	}
	base := s.baseSamples * 1000 / rate
	if s.fake {
		return base + s.fakePositionSamples.Load()*1000/rate
	}
	if content, ok := s.contentFramesPlayed(); ok {
		if content < 0 {
			content = 0
		}
		return content * 1000 / rate
	}
	if final := s.finalSamples.Load(); final > 0 {
		return final * 1000 / rate
	}
	return base
}

func (s *session) isPaused() bool {
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	return s.paused
}

func (s *session) setPaused(paused bool) {
	s.pauseMu.Lock()
	if s.paused != paused {
		s.paused = paused
		if s.wake != nil {
			close(s.wake)
		}
		s.wake = make(chan struct{})
	}
	s.pauseMu.Unlock()

	if dev := s.device(); dev != nil {
		if paused {
			dev.pause()
		} else {
			dev.restart()
		}
	}
}

func (s *session) waitResume(ctx context.Context) bool {
	for {
		s.pauseMu.Lock()
		if !s.paused {
			s.pauseMu.Unlock()
			return true
		}
		ch := s.wake
		s.pauseMu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-ch:
		}
	}
}

func (s *session) reportError(err error) {
	if err == nil || s.ctx.Err() != nil {
		return
	}
	s.player.emit(s.id, Event{Type: EventError, Message: err.Error(), Buffering: -1})
}

func (s *session) reportEOS() {
	if s.ctx.Err() != nil {
		return
	}
	s.player.emit(s.id, Event{Type: EventEOS, Buffering: -1})
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (s *session) openStream() (io.ReadCloser, int64, error) {
	if s.local {
		u, err := url.Parse(s.uri)
		if err != nil {
			return nil, 0, fmt.Errorf("audio: invalid file URL: %w", err)
		}
		path := u.Path
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			path = "//" + u.Host + path
		}
		// file:///C:/path -> C:/path on Windows.
		if len(path) >= 3 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		f, err := os.Open(filepath.FromSlash(path))
		if err != nil {
			return nil, 0, fmt.Errorf("audio: open file: %w", err)
		}
		var size int64 = -1
		if st, err := f.Stat(); err == nil {
			size = st.Size()
		}
		return f, size, nil
	}

	req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, s.uri, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("audio: invalid URL: %w", err)
	}
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}
	// http.DefaultClient has no overall request timeout; cancellation comes from
	// the request context when Stop/Close/Play replaces this session.
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("audio: request failed: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, 0, fmt.Errorf("audio: HTTP %s", resp.Status)
	}
	return resp.Body, resp.ContentLength, nil
}

func (s *session) run() {
	defer close(s.done)
	defer s.cancel()

	var body io.ReadCloser
	var dec pcmStream
	var dur int64
	var contentLength int64
	alreadyAtTarget := false

	if s.seekMeta != nil {
		if b, d, ms, ok, _ := s.tryFastFLACSeek(s.seekMeta); ok {
			body, dec, dur, alreadyAtTarget = b, d, ms, true
		}
	}
	if !alreadyAtTarget {
		b, cl, err := s.openStream()
		if err != nil {
			s.reportError(err)
			return
		}
		body = b
		contentLength = cl
		sn := newSniffReader(body, 64*1024)
		var head [4]byte
		nh, headErr := io.ReadFull(sn, head[:])
		if headErr != nil && headErr != io.EOF && headErr != io.ErrUnexpectedEOF {
			body.Close()
			s.reportError(fmt.Errorf("audio: read stream: %w", headErr))
			return
		}
		reader := io.MultiReader(bytes.NewReader(head[:nh]), sn)
		dec, dur, err = openPCMStream(reader, sn, contentLength, head[:nh])
		if err != nil {
			body.Close()
			s.reportError(fmt.Errorf("audio: decode failed: %w", err))
			return
		}
		sn.Release()
	}
	defer body.Close()
	if fi, ok := dec.(interface{ FLACInfo() *flacStreamInfo }); ok {
		if info := fi.FLACInfo(); info != nil {
			if info.fileSize <= 0 && contentLength > 0 {
				info.fileSize = contentLength
			}
			if info.fileSize > 0 {
				s.flacMeta.Store(info)
			}
		}
	}
	rate := dec.SampleRate()
	if rate <= 0 {
		s.reportError(errors.New("audio: invalid sample rate"))
		return
	}
	s.sampleRate.Store(int64(rate))
	if dur > 0 {
		s.durationMS.Store(dur)
	}

	if s.startMS > 0 {
		targetSamples := (s.startMS*int64(rate) + 500) / 1000
		// Report the target position while decoding/discarding the stream, so
		// the UI stays on the seeked time even if the skip takes a moment.
		s.baseSamples = targetSamples
		if !alreadyAtTarget {
			skipBytes := targetSamples * 4 // 16-bit stereo PCM: 4 bytes per frame
			skipped, skipErr := io.CopyN(io.Discard, dec, skipBytes)
			s.baseSamples = skipped / 4
			if skipErr != nil {
				if skipErr == io.EOF || skipErr == io.ErrUnexpectedEOF {
					if s.durationMS.Load() <= 0 {
						s.durationMS.Store(s.baseSamples * 1000 / int64(rate))
					}
					s.finalSamples.Store(s.baseSamples)
					s.reportEOS()
					return
				}
				if s.ctx.Err() != nil {
					return
				}
				s.reportError(fmt.Errorf("audio: seek failed: %w", skipErr))
				return
			}
		}
	}

	if s.fake {
		s.runFake(dec, rate)
		return
	}
	s.runReal(newPCMSpeedReader(dec, &s.player.rateBits), rate)
}

// runFake decodes the whole stream without opening an audio device, mirroring
// GStreamer's fakesink behaviour for tests.
func (s *session) runFake(dec pcmStream, rate int) {
	buf := make([]byte, 16*1024)
	samples := s.baseSamples
	for {
		if s.ctx.Err() != nil {
			return
		}
		if !s.waitResume(s.ctx) {
			return
		}
		n, err := io.ReadFull(dec, buf)
		if s.ctx.Err() != nil {
			return
		}
		if n > 0 {
			n -= n % 4
			if n > 0 {
				samples += int64(n / 4)
				s.decodedSamples.Store(samples)
				s.fakePositionSamples.Store(samples - s.baseSamples)
			}
		}
		if err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				if s.durationMS.Load() <= 0 && rate > 0 {
					s.durationMS.Store(samples * 1000 / int64(rate))
				}
				s.finalSamples.Store(samples)
				s.reportEOS()
				return
			}
			if s.ctx.Err() != nil {
				return
			}
			s.reportError(fmt.Errorf("audio: decode failed: %w", err))
			return
		}
	}
}

func (s *session) runReal(dec pcmStream, rate int) {
	dev, err := newPCMDevice(rate, realBufferCount, realBufferSize)
	if err != nil {
		s.reportError(err)
		return
	}
	s.setDevice(dev)
	s.setRateAnchor(s.baseSamples, 0)
	eq := newPCMEqualizer(rate, &s.player.eq)
	defer func() {
		s.setDevice(nil)
		dev.shutdown()
		runtime.KeepAlive(dev)
	}()

	if s.isPaused() {
		dev.pause()
	}

	var busy [realBufferCount]bool
	samples := s.baseSamples
	eof := false

	for {
		if s.ctx.Err() != nil {
			return
		}
		if !s.waitResume(s.ctx) {
			return
		}

		anyBusy := false
		for i := 0; i < realBufferCount; i++ {
			if busy[i] && dev.isDone(i) {
				busy[i] = false
			}
			if busy[i] {
				anyBusy = true
			}
		}

		if eof {
			if !anyBusy {
				dev.finish()
				if s.finalSamples.Load() <= s.baseSamples {
					s.finalSamples.Store(contentSamplesFor(dec, s.baseSamples))
				}
				s.reportEOS()
				return
			}
			if !sleepCtx(s.ctx, pollInterval) {
				return
			}
			continue
		}

		slot := -1
		for i := 0; i < realBufferCount; i++ {
			if !busy[i] {
				slot = i
				break
			}
		}
		if slot < 0 {
			if !sleepCtx(s.ctx, pollInterval) {
				return
			}
			continue
		}

		buf := dev.buffer(slot)
		n, err := io.ReadFull(dec, buf)
		if s.ctx.Err() != nil {
			return
		}
		if n > 0 {
			n -= n % 4
			if n > 0 {
				if !s.waitResume(s.ctx) {
					return
				}
				if s.ctx.Err() != nil {
					return
				}
				samples += int64(n / 4)
				s.decodedSamples.Store(samples)
				eq.process(buf[:n], s.player.gain())
				if werr := dev.prepareWrite(slot, n); werr != nil {
					if s.ctx.Err() != nil {
						return
					}
					s.reportError(werr)
					return
				}
				busy[slot] = true
			}
		}
		if err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				eof = true
				finalSamples := contentSamplesFor(dec, s.baseSamples)
				s.decodedSamples.Store(finalSamples)
				s.finalSamples.Store(finalSamples)
				if s.durationMS.Load() <= 0 && rate > 0 {
					s.durationMS.Store(finalSamples * 1000 / int64(rate))
				}
			} else if s.ctx.Err() != nil {
				return
			} else {
				s.reportError(fmt.Errorf("audio: decode failed: %w", err))
				return
			}
		}
	}
}
