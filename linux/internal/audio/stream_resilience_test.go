//go:build (linux && aura_static) || windows

package audio

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func tuneStreamRetryForTest(t *testing.T) {
	t.Helper()
	oldWindow, oldMin, oldMax, oldIdle := streamReconnectWindow, streamRetryMin, streamRetryMax, streamReadIdleTimeout
	streamReconnectWindow = 3 * time.Second
	streamRetryMin = 10 * time.Millisecond
	streamRetryMax = 50 * time.Millisecond
	streamReadIdleTimeout = 500 * time.Millisecond
	t.Cleanup(func() {
		streamReconnectWindow, streamRetryMin, streamRetryMax, streamReadIdleTimeout = oldWindow, oldMin, oldMax, oldIdle
	})
}

func serveRange(w http.ResponseWriter, r *http.Request, payload []byte) {
	rng := r.Header.Get("Range")
	if !strings.HasPrefix(rng, "bytes=") {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
		return
	}
	start, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rng, "bytes="), "-"))
	if start < 0 || start >= len(payload) {
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	part := payload[start:]
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
	w.Header().Set("Content-Length", strconv.Itoa(len(part)))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(part)
}

func TestResilientStreamResumesAfterPrematureEOF(t *testing.T) {
	tuneStreamRetryForTest(t)
	payload := bytes.Repeat([]byte("0123456789abcdef"), 16*1024)
	var mu sync.Mutex
	var ranges []string
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		n := requests
		ranges = append(ranges, r.Header.Get("Range"))
		mu.Unlock()
		if n == 1 {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:len(payload)/3])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
			return
		}
		serveRange(w, r, payload)
	}))
	defer srv.Close()
	stream, total, err := newResilientHTTPStream(context.Background(), srv.URL, nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if total != -1 && total != int64(len(payload)) {
		t.Fatalf("total = %d, want %d", total, len(payload))
	}
	got, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("reassembled %d bytes, want %d", len(got), len(payload))
	}
	mu.Lock()
	defer mu.Unlock()
	if requests < 2 {
		t.Fatalf("expected reconnect, requests=%d", requests)
	}
	if len(ranges) < 2 || !strings.HasPrefix(ranges[1], "bytes=") {
		t.Fatalf("reconnect did not use Range: %v", ranges)
	}
}

func TestResilientStreamRecoversFromStall(t *testing.T) {
	tuneStreamRetryForTest(t)
	streamReadIdleTimeout = 120 * time.Millisecond
	payload := bytes.Repeat([]byte("abcdefgh12345678"), 8*1024)
	var mu sync.Mutex
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		n := requests
		mu.Unlock()
		if n == 1 {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:len(payload)/2])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			return
		}
		serveRange(w, r, payload)
	}))
	defer srv.Close()
	stream, _, err := newResilientHTTPStream(context.Background(), srv.URL, nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	done := make(chan struct{})
	var got []byte
	var readErr error
	go func() {
		got, readErr = io.ReadAll(stream)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stalled stream did not recover")
	}
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("reassembled %d bytes, want %d", len(got), len(payload))
	}
}

func TestResilientStreamSkipsPrefixWhenRangeIgnored(t *testing.T) {
	tuneStreamRetryForTest(t)
	payload := bytes.Repeat([]byte("z1234567"), 8*1024)
	var mu sync.Mutex
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		n := requests
		mu.Unlock()
		if n == 1 {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:len(payload)/2])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
			return
		}
		// Ignore Range on reconnect and serve the whole body from byte 0.
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	stream, _, err := newResilientHTTPStream(context.Background(), srv.URL, nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	got, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("reassembled %d bytes, want %d", len(got), len(payload))
	}
}

type gatedPCM struct {
	rate       int
	data       []byte
	mu         sync.Mutex
	pos        int
	blockAfter int
	release    chan struct{}
}

func (g *gatedPCM) SampleRate() int { return g.rate }

func (g *gatedPCM) Read(p []byte) (int, error) {
	g.mu.Lock()
	if g.pos >= g.blockAfter {
		g.mu.Unlock()
		<-g.release
		return 0, io.EOF
	}
	if g.pos >= len(g.data) {
		g.mu.Unlock()
		return 0, io.EOF
	}
	n := copy(p, g.data[g.pos:g.blockAfter])
	g.pos += n
	g.mu.Unlock()
	return n, nil
}

func TestPrefetchPCMContinuesWhileSourceBlocked(t *testing.T) {
	data := bytes.Repeat([]byte{1, 2, 3, 4}, 8*1024)
	src := &gatedPCM{rate: 44100, data: data, blockAfter: len(data), release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prefetch := newPrefetchPCMStream(ctx, src, 1)
	defer prefetch.Close()
	// Source delivers data then blocks forever waiting on release; the
	// prefetched bytes must still be readable without waiting for it.
	read := make(chan int, 1)
	buf := make([]byte, 4096)
	go func() {
		// Wait until the pump has read the initial chunk, then block further
		// source reads by not unlocking anything: gatedPCM blocks only after
		// blockAfter; use an endless blocker by setting blockAfter=len(data).
		n, err := prefetch.Read(buf)
		if err != nil && err != io.EOF {
			read <- -1
			return
		}
		read <- n
	}()
	select {
	case n := <-read:
		if n <= 0 {
			t.Fatalf("prefetch read returned %d", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("prefetch did not return buffered data while source was blocked")
	}
	close(src.release)
}
