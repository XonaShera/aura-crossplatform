//go:build (linux && aura_static) || windows

package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const streamPrefetchSeconds = 15

var (
	streamReconnectWindow = 2 * time.Minute
	streamRetryMin        = 250 * time.Millisecond
	streamRetryMax        = 2 * time.Second
	streamReadIdleTimeout = 8 * time.Second
)

var streamHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   6 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		ExpectContinueTimeout: time.Second,
	},
}

var (
	errStreamClosed   = errors.New("audio: stream closed")
	errStreamComplete = errors.New("audio: stream complete")
)

func parseContentRange(v string) (start, total int64, ok bool) {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(strings.ToLower(v), "bytes ") {
		return 0, 0, false
	}
	rest := strings.TrimSpace(v[len("bytes "):])
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return 0, 0, false
	}
	rng := strings.TrimSpace(rest[:slash])
	totalStr := strings.TrimSpace(rest[slash+1:])
	dash := strings.IndexByte(rng, '-')
	if dash <= 0 {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(rng[:dash]), 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false
	}
	if totalStr != "*" {
		total, err = strconv.ParseInt(totalStr, 10, 64)
		if err != nil || total < 0 {
			return 0, 0, false
		}
	} else {
		total = -1
	}
	return start, total, true
}

// resilientHTTPStream wraps a byte stream and transparently reconnects after
// network errors or stalls. Reconnects resume at the exact byte offset using
// HTTP Range; if the server ignores Range, the prefix is skipped instead so
// the decoder keeps receiving the same byte stream without restarting the
// track.
type resilientHTTPStream struct {
	ctx     context.Context
	uri     string
	headers map[string]string

	mu     sync.Mutex
	body   io.ReadCloser
	cancel context.CancelFunc
	closed bool
	eof    bool

	offset            int64
	total             int64
	retryDelay        time.Duration
	reconnectDeadline time.Time
}

func newResilientHTTPStream(ctx context.Context, uri string, headers map[string]string, startOffset, knownTotal int64) (*resilientHTTPStream, int64, error) {
	if startOffset < 0 {
		startOffset = 0
	}
	total := knownTotal
	if total <= 0 {
		total = -1
	}
	r := &resilientHTTPStream{
		ctx:     ctx,
		uri:     uri,
		headers: headers,
		offset:  startOffset,
		total:   total,
	}
	deadline := time.Now().Add(streamReconnectWindow)
	if err := r.ensureBody(deadline); err != nil {
		_ = r.Close()
		return nil, 0, err
	}
	return r, r.currentTotal(), nil
}

func (r *resilientHTTPStream) currentTotal() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.total
}

func (r *resilientHTTPStream) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	body := r.body
	cancel := r.cancel
	r.body = nil
	r.cancel = nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if body != nil {
		return body.Close()
	}
	return nil
}

func (r *resilientHTTPStream) nextDelay() time.Duration {
	d := r.retryDelay
	if d <= 0 {
		d = streamRetryMin
	}
	next := d * 2
	if next > streamRetryMax {
		next = streamRetryMax
	}
	r.retryDelay = next
	return d
}

func (r *resilientHTTPStream) resetRetry() {
	r.retryDelay = 0
	r.reconnectDeadline = time.Time{}
}

func (r *resilientHTTPStream) ensureBody(deadline time.Time) error {
	for {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		r.mu.Lock()
		closed := r.closed
		offset := r.offset
		r.mu.Unlock()
		if closed {
			return errStreamClosed
		}
		body, cancel, total, err := r.openAttempt(offset)
		if err == nil {
			r.mu.Lock()
			if r.closed {
				r.mu.Unlock()
				cancel()
				_ = body.Close()
				return errStreamClosed
			}
			r.body = body
			r.cancel = cancel
			r.eof = false
			if total > 0 {
				r.total = total
			}
			r.mu.Unlock()
			return nil
		}
		if errors.Is(err, errStreamComplete) {
			r.mu.Lock()
			r.eof = true
			r.mu.Unlock()
			return errStreamComplete
		}
		if r.ctx.Err() != nil {
			return r.ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("audio: stream reconnect failed: %w", err)
		}
		if !sleepCtx(r.ctx, r.nextDelay()) {
			if ctxErr := r.ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return errStreamClosed
		}
	}
}

func (r *resilientHTTPStream) openAttempt(offset int64) (io.ReadCloser, context.CancelFunc, int64, error) {
	attemptCtx, cancel := context.WithCancel(r.ctx)
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, r.uri, nil)
	if err != nil {
		cancel()
		return nil, nil, 0, err
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := streamHTTPClient.Do(req)
	if err != nil {
		cancel()
		return nil, nil, 0, err
	}
	closeResp := func() {
		_ = resp.Body.Close()
		cancel()
	}
	total := int64(-1)
	switch resp.StatusCode {
	case http.StatusPartialContent:
		start, rangeTotal, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok {
			closeResp()
			return nil, nil, 0, errors.New("audio: invalid Content-Range")
		}
		if rangeTotal > 0 {
			total = rangeTotal
		}
		if start > offset {
			closeResp()
			return nil, nil, 0, fmt.Errorf("audio: range starts at %d, want %d", start, offset)
		}
		if start < offset {
			if _, err := io.CopyN(io.Discard, resp.Body, offset-start); err != nil {
				closeResp()
				return nil, nil, 0, err
			}
		}
	case http.StatusOK:
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		}
		if offset > 0 {
			if _, err := io.CopyN(io.Discard, resp.Body, offset); err != nil {
				closeResp()
				return nil, nil, 0, err
			}
		}
	case http.StatusRequestedRangeNotSatisfiable:
		_, rangeTotal, _ := parseContentRange(resp.Header.Get("Content-Range"))
		closeResp()
		r.mu.Lock()
		knownTotal := r.total
		r.mu.Unlock()
		if rangeTotal > 0 {
			knownTotal = rangeTotal
		}
		if knownTotal > 0 && offset >= knownTotal {
			return nil, nil, knownTotal, errStreamComplete
		}
		return nil, nil, 0, fmt.Errorf("audio: HTTP %s", resp.Status)
	default:
		closeResp()
		return nil, nil, 0, fmt.Errorf("audio: HTTP %s", resp.Status)
	}
	return resp.Body, cancel, total, nil
}

func (r *resilientHTTPStream) currentBody() (io.ReadCloser, context.CancelFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.body, r.cancel
}

func (r *resilientHTTPStream) finishAttempt(err error) {
	r.mu.Lock()
	body := r.body
	cancel := r.cancel
	r.body = nil
	r.cancel = nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if body != nil {
		_ = body.Close()
	}
	offset := r.offset
	total := r.total
	complete := false
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		if total > 0 {
			complete = offset >= total
		} else if err == io.EOF {
			complete = true
		}
	}
	if complete {
		r.mu.Lock()
		r.eof = true
		r.mu.Unlock()
		return
	}
	if r.reconnectDeadline.IsZero() {
		r.reconnectDeadline = time.Now().Add(streamReconnectWindow)
	}
}

func (r *resilientHTTPStream) readAttempt(p []byte) (int, error) {
	body, cancel := r.currentBody()
	if body == nil {
		return 0, errors.New("audio: no active response body")
	}
	var timer *time.Timer
	if streamReadIdleTimeout > 0 && cancel != nil {
		timer = time.AfterFunc(streamReadIdleTimeout, cancel)
	}
	n, err := body.Read(p)
	if timer != nil && timer.Stop() {
		// canceled timer; nothing to do
	}
	return n, err
}

func (r *resilientHTTPStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		r.mu.Lock()
		closed := r.closed
		eof := r.eof
		body := r.body
		r.mu.Unlock()
		if closed {
			return 0, errStreamClosed
		}
		if eof {
			return 0, io.EOF
		}
		if body == nil {
			if r.reconnectDeadline.IsZero() {
				r.reconnectDeadline = time.Now().Add(streamReconnectWindow)
			}
			if err := r.ensureBody(r.reconnectDeadline); err != nil {
				if errors.Is(err, errStreamComplete) {
					return 0, io.EOF
				}
				return 0, err
			}
		}
		n, err := r.readAttempt(p)
		if n > 0 {
			r.offset += int64(n)
			r.resetRetry()
			if err != nil {
				r.finishAttempt(err)
			}
			return n, nil
		}
		if err == nil {
			continue
		}
		if r.ctx.Err() != nil {
			return 0, r.ctx.Err()
		}
		r.finishAttempt(err)
	}
}

// prefetchPCMStream decodes ahead into a bounded PCM buffer so brief server
// outages do not interrupt audio output. The decoder/network pump can block on
// a reconnect while the audio thread keeps consuming buffered samples.
type prefetchPCMStream struct {
	src  pcmStream
	rate int
	ctx  context.Context

	mu     sync.Mutex
	cond   *sync.Cond
	ring   []byte
	head   int
	size   int
	cap    int
	eof    bool
	err    error
	closed bool
}

func newPrefetchPCMStream(ctx context.Context, src pcmStream, seconds int) *prefetchPCMStream {
	rate := src.SampleRate()
	if rate <= 0 {
		rate = 44100
	}
	if seconds <= 0 {
		seconds = streamPrefetchSeconds
	}
	capBytes := rate * 4 * seconds
	if capBytes < 64*1024 {
		capBytes = 64 * 1024
	}
	// Keep capacity aligned to 16-bit stereo frames.
	capBytes -= capBytes % 4
	p := &prefetchPCMStream{
		src:  src,
		rate: rate,
		ctx:  ctx,
		ring: make([]byte, capBytes),
		cap:  capBytes,
	}
	p.cond = sync.NewCond(&p.mu)
	go p.pump()
	return p
}

func (p *prefetchPCMStream) SampleRate() int { return p.rate }

func (p *prefetchPCMStream) Close() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		p.cond.Broadcast()
	}
	p.mu.Unlock()
}

func (p *prefetchPCMStream) pump() {
	tmp := make([]byte, 64*1024)
	for {
		p.mu.Lock()
		for p.size >= p.cap && !p.closed {
			p.cond.Wait()
		}
		if p.closed || p.ctx.Err() != nil {
			p.mu.Unlock()
			return
		}
		space := p.cap - p.size
		// A contiguous chunk is bounded by the ring tail; waiting for space
		// avoids overwriting data still being consumed.
		tail := (p.head + p.size) % p.cap
		if tail < p.head {
			if rem := p.head - tail; rem < space {
				space = rem
			}
		} else if p.cap-tail < space {
			space = p.cap - tail
		}
		if space > len(tmp) {
			space = len(tmp)
		}
		space -= space % 4
		if space <= 0 {
			p.cond.Wait()
			p.mu.Unlock()
			continue
		}
		p.mu.Unlock()

		n, err := p.src.Read(tmp[:space])
		if n > 0 {
			n -= n % 4
		}
		p.mu.Lock()
		if n > 0 {
			tail := (p.head + p.size) % p.cap
			first := p.cap - tail
			if first > n {
				first = n
			}
			copy(p.ring[tail:], tmp[:first])
			if first < n {
				copy(p.ring, tmp[first:n])
			}
			p.size += n
			p.cond.Broadcast()
		}
		if err != nil {
			p.err = err
			p.eof = true
			p.cond.Broadcast()
			p.mu.Unlock()
			return
		}
		if n == 0 {
			p.err = io.EOF
			p.eof = true
			p.cond.Broadcast()
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()
	}
}

func (p *prefetchPCMStream) Read(out []byte) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}
	if len(out) > 4 {
		out = out[:len(out)-len(out)%4]
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.size == 0 && !p.eof && !p.closed && p.ctx.Err() == nil {
		p.cond.Wait()
	}
	if p.closed {
		return 0, io.EOF
	}
	if p.size > 0 {
		n := len(out)
		if n > p.size {
			n = p.size
		}
		first := p.cap - p.head
		if first > n {
			first = n
		}
		copy(out[:first], p.ring[p.head:p.head+first])
		if first < n {
			copy(out[first:n], p.ring[:n-first])
		}
		p.head = (p.head + n) % p.cap
		p.size -= n
		p.cond.Broadcast()
		return n, nil
	}
	if p.err != nil {
		if p.err == io.EOF {
			return 0, io.EOF
		}
		return 0, p.err
	}
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	if p.eof {
		return 0, io.EOF
	}
	return 0, nil
}
