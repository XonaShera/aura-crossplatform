package downloads

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitFor(t *testing.T, timeout time.Duration, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func waitIdle(t *testing.T, m *Manager) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.WaitIdle(ctx); err != nil {
		t.Fatalf("WaitIdle: %v", err)
	}
}

func TestDownloadSuccessHeadersAndLocalPath(t *testing.T) {
	payload := []byte("hello audio payload")
	var gotMethod, gotHeader, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotHeader = r.Header.Get("X-Test")
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	m, err := NewManager(dir, Options{HTTPClient: srv.Client(), UserAgent: "TestAgent/1.0"})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	id, err := m.Enqueue(Job{
		ID: "s1", SongID: "s1", Title: "Song One", Artist: "Artist",
		Album: "Album", CoverArt: "c1", Duration: 123, Suffix: "mp3", Group: "album1",
	}, srv.URL+"/download?id=s1", map[string]string{"X-Test": "value"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "s1" {
		t.Fatalf("id = %q", id)
	}
	waitIdle(t, m)

	job, ok := m.Get(id)
	if !ok {
		t.Fatal("job missing")
	}
	if job.Status != StatusCompleted || job.Progress != 1 || job.Error != "" {
		t.Fatalf("job = %+v", job)
	}
	if job.DoneBytes != int64(len(payload)) || job.TotalBytes != int64(len(payload)) {
		t.Fatalf("bytes = %d/%d", job.DoneBytes, job.TotalBytes)
	}
	if gotMethod != http.MethodGet || gotHeader != "value" || gotUA != "TestAgent/1.0" {
		t.Fatalf("request method=%q header=%q ua=%q", gotMethod, gotHeader, gotUA)
	}
	wantPath := filepath.Join(dir, "Artist - Song One.mp3")
	if job.FilePath != wantPath {
		t.Fatalf("FilePath = %q, want %q", job.FilePath, wantPath)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(payload) {
		t.Fatalf("content = %q", data)
	}
	if _, err := os.Stat(wantPath + ".part"); !os.IsNotExist(err) {
		t.Fatalf("part file still exists: %v", err)
	}
	path, ok := m.LocalPath("s1")
	if !ok || path != wantPath {
		t.Fatalf("LocalPath = %q, %v", path, ok)
	}
	if _, ok := m.LocalPath("missing"); ok {
		t.Fatal("LocalPath found missing song")
	}
	st := m.Stats()
	if st.Total != 1 || st.Completed != 1 || st.Active != 0 {
		t.Fatalf("stats = %+v", st)
	}
	if c, total := m.GroupProgress("album1"); c != 1 || total != 1 {
		t.Fatalf("group progress = %d/%d", c, total)
	}
	info, err := os.Stat(filepath.Join(dir, stateFileName))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("state perm = %o", perm)
	}
}

func TestEnqueueDedupAndBatch(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Length", "4")
		w.Write([]byte("data"))
	}))
	defer srv.Close()
	m, err := NewManager(t.TempDir(), Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	job := Job{ID: "dup", Title: "Dup", Suffix: "mp3"}
	id1, err := m.Enqueue(job, srv.URL+"/a", nil)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := m.Enqueue(job, srv.URL+"/a", nil)
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 || id1 != "dup" {
		t.Fatalf("ids = %q, %q", id1, id2)
	}
	waitIdle(t, m)
	if got := hits.Load(); got != 1 {
		t.Fatalf("hits = %d", got)
	}
	id3, err := m.Enqueue(job, srv.URL+"/a", nil)
	if err != nil {
		t.Fatal(err)
	}
	if id3 != id1 {
		t.Fatalf("completed re-enqueue id = %q", id3)
	}
	if len(m.Jobs()) != 1 {
		t.Fatalf("jobs = %+v", m.Jobs())
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("completed song redownloaded, hits = %d", got)
	}

	// Batch: duplicate row inside the batch must not create a second job.
	ids := m.EnqueueBatch([]EnqueueRequest{
		{Job: Job{ID: "a", Title: "A", Suffix: "mp3"}, URL: srv.URL + "/a"},
		{Job: Job{ID: "b", Title: "B", Suffix: "mp3"}, URL: srv.URL + "/b"},
		{Job: Job{ID: "a", Title: "A", Suffix: "mp3"}, URL: srv.URL + "/a"},
		{Job: Job{ID: "bad", Title: "Bad"}, URL: ""},
	})
	if len(ids) != 3 {
		t.Fatalf("batch ids = %v", ids)
	}
	if ids[0] != "a" || ids[1] != "b" || ids[2] != "a" {
		t.Fatalf("batch ids = %v", ids)
	}
	waitIdle(t, m)
	st := m.Stats()
	if st.Total != 3 || st.Completed != 3 {
		t.Fatalf("stats = %+v", st)
	}
}

func TestParallelMaxConcurrent(t *testing.T) {
	var current, maxSeen atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := current.Add(1)
		for {
			old := maxSeen.Load()
			if n <= old || maxSeen.CompareAndSwap(old, n) {
				break
			}
		}
		defer current.Add(-1)
		time.Sleep(60 * time.Millisecond)
		w.Header().Set("Content-Length", "2")
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	m, err := NewManager(t.TempDir(), Options{HTTPClient: srv.Client(), MaxConcurrent: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	var reqs []EnqueueRequest
	for i := 0; i < 6; i++ {
		id := fmt.Sprintf("p%d", i)
		reqs = append(reqs, EnqueueRequest{
			Job: Job{ID: id, Title: "Track " + id, Suffix: "mp3"},
			URL: srv.URL + "/" + id,
		})
	}
	ids := m.EnqueueBatch(reqs)
	if len(ids) != 6 {
		t.Fatalf("ids = %v", ids)
	}
	waitIdle(t, m)
	if got := maxSeen.Load(); got != 2 {
		t.Fatalf("max concurrency = %d, want 2", got)
	}
	if st := m.Stats(); st.Completed != 6 {
		t.Fatalf("stats = %+v", st)
	}
}

func parseRangeStart(h string) int64 {
	if !strings.HasPrefix(h, "bytes=") {
		return -1
	}
	rest := strings.TrimPrefix(h, "bytes=")
	rest = strings.TrimSuffix(rest, "-")
	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return -1
	}
	return n
}

func TestPauseResumeWithRange(t *testing.T) {
	content := make([]byte, 0, 1600)
	for i := 0; i < 100; i++ {
		content = append(content, []byte("0123456789abcdef")...)
	}
	var mu sync.Mutex
	var ranges []string
	firstStarted := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		mu.Unlock()
		start := int64(0)
		if rng := r.Header.Get("Range"); rng != "" {
			start = parseRangeStart(rng)
			if start < 0 || start >= int64(len(content)) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(content)-1, len(content)))
			w.Header().Set("Content-Length", strconv.Itoa(len(content)-int(start)))
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.Header().Set("Content-Length", strconv.Itoa(len(content)))
			w.WriteHeader(http.StatusOK)
			select {
			case firstStarted <- struct{}{}:
			default:
			}
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		rest := content[start:]
		chunk := 64
		for len(rest) > 0 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(12 * time.Millisecond):
			}
			n := chunk
			if n > len(rest) {
				n = len(rest)
			}
			if _, err := w.Write(rest[:n]); err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			rest = rest[n:]
		}
	}))
	defer srv.Close()

	m, err := NewManager(t.TempDir(), Options{HTTPClient: srv.Client(), MaxConcurrent: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	if _, err := m.Enqueue(Job{ID: "pr", Title: "Pause Track", Suffix: "mp3"}, srv.URL+"/pr", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not start")
	}
	waitFor(t, 3*time.Second, "some progress", func() bool {
		j, ok := m.Get("pr")
		return ok && j.Status == StatusDownloading && j.DoneBytes > 0
	})
	if err := m.Pause("pr"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "paused", func() bool {
		j, ok := m.Get("pr")
		return ok && j.Status == StatusPaused && m.ActiveCount() == 0
	})
	paused, _ := m.Get("pr")
	if paused.DoneBytes == 0 || paused.DoneBytes >= int64(len(content)) {
		t.Fatalf("paused done bytes = %d", paused.DoneBytes)
	}
	if err := m.Resume("pr"); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)

	job, _ := m.Get("pr")
	if job.Status != StatusCompleted || job.Progress != 1 {
		t.Fatalf("job after resume = %+v", job)
	}
	data, err := os.ReadFile(job.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Fatalf("content length = %d, want %d", len(data), len(content))
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ranges) < 2 {
		t.Fatalf("expected resume request, ranges = %v", ranges)
	}
	if ranges[0] != "" {
		t.Fatalf("first range = %q", ranges[0])
	}
	if parseRangeStart(ranges[1]) <= 0 {
		t.Fatalf("resume range = %q", ranges[1])
	}
}

func TestResumeFromExistingPart206(t *testing.T) {
	content := []byte(strings.Repeat("ABCDEFGH", 64)) // 512 bytes
	var rangeSeen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeSeen = r.Header.Get("Range")
		start := parseRangeStart(rangeSeen)
		if start < 0 || start >= int64(len(content)) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(content)-1, len(content)))
		w.Header().Set("Content-Length", strconv.Itoa(len(content)-int(start)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(content[start:])
	}))
	defer srv.Close()

	dir := t.TempDir()
	part := filepath.Join(dir, "Track.mp3.part")
	if err := os.WriteFile(part, content[:200], 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "r206", Title: "Track", Suffix: "mp3"}, srv.URL+"/track", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	if rangeSeen != "bytes=200-" {
		t.Fatalf("range = %q", rangeSeen)
	}
	job, _ := m.Get("r206")
	if job.Status != StatusCompleted {
		t.Fatalf("job = %+v", job)
	}
	got, err := os.ReadFile(filepath.Join(dir, "Track.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("content = %q", got)
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatalf("part still exists: %v", err)
	}
}

func TestResumeServerReturns200StartsOver(t *testing.T) {
	content := []byte(strings.Repeat("xyz", 100))
	var rangeSeen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeSeen = r.Header.Get("Range")
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		w.WriteHeader(http.StatusOK)
		w.Write(content)
	}))
	defer srv.Close()

	dir := t.TempDir()
	part := filepath.Join(dir, "Track.mp3.part")
	if err := os.WriteFile(part, []byte("stale partial data"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "r200", Title: "Track", Suffix: "mp3"}, srv.URL+"/track", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	if rangeSeen != "bytes=18-" {
		t.Fatalf("range = %q", rangeSeen)
	}
	job, _ := m.Get("r200")
	if job.Status != StatusCompleted {
		t.Fatalf("job = %+v", job)
	}
	got, err := os.ReadFile(filepath.Join(dir, "Track.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("content len = %d, want %d", len(got), len(content))
	}
	if job.DoneBytes != int64(len(content)) || job.TotalBytes != int64(len(content)) {
		t.Fatalf("bytes = %d/%d", job.DoneBytes, job.TotalBytes)
	}
}

func TestHTTP500AndRetry(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Length", "2")
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	m, err := NewManager(t.TempDir(), Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "f", SongID: "f", Title: "Failure", Suffix: "mp3"}, srv.URL+"/f", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	job, _ := m.Get("f")
	if job.Status != StatusFailed || !strings.Contains(job.Error, "500") {
		t.Fatalf("job = %+v", job)
	}
	if _, ok := m.LocalPath("f"); ok {
		t.Fatal("failed job has LocalPath")
	}
	fail.Store(false)
	if err := m.Retry("f"); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	job, _ = m.Get("f")
	if job.Status != StatusCompleted || job.Error != "" {
		t.Fatalf("retried job = %+v", job)
	}
	if requests.Load() != 2 {
		t.Fatalf("requests = %d", requests.Load())
	}
	if err := m.Retry("f"); err != ErrInvalidState {
		t.Fatalf("retry completed err = %v", err)
	}
}

func TestRange416Fails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes */10")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer srv.Close()
	dir := t.TempDir()
	part := filepath.Join(dir, "Track.mp3.part")
	if err := os.WriteFile(part, make([]byte, 50), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "r416", Title: "Track", Suffix: "mp3"}, srv.URL+"/track", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	job, _ := m.Get("r416")
	if job.Status != StatusFailed || !strings.Contains(job.Error, "416") {
		t.Fatalf("job = %+v", job)
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatalf("part should be removed after 416: %v", err)
	}
}

func TestRange416CompletePartFinalizes(t *testing.T) {
	content := []byte("0123456789")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes */10")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer srv.Close()
	dir := t.TempDir()
	part := filepath.Join(dir, "Track.mp3.part")
	if err := os.WriteFile(part, content, 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "done416", Title: "Track", Suffix: "mp3"}, srv.URL+"/track", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	job, _ := m.Get("done416")
	if job.Status != StatusCompleted {
		t.Fatalf("job = %+v", job)
	}
	got, err := os.ReadFile(filepath.Join(dir, "Track.mp3"))
	if err != nil || string(got) != string(content) {
		t.Fatalf("got = %q err=%v", got, err)
	}
}

func TestCancelRemovesPartial(t *testing.T) {
	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100000")
		w.WriteHeader(http.StatusOK)
		select {
		case started <- struct{}{}:
		default:
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		chunk := make([]byte, 1024)
		for {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	m, err := NewManager(dir, Options{HTTPClient: srv.Client(), MaxConcurrent: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "c", Title: "Cancel Track", Suffix: "mp3"}, srv.URL+"/c", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not start")
	}
	waitFor(t, 3*time.Second, "progress", func() bool {
		j, _ := m.Get("c")
		return j.DoneBytes > 0
	})
	if err := m.Cancel("c"); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	job, _ := m.Get("c")
	if job.Status != StatusCancelled || job.FilePath != "" || job.DoneBytes != 0 {
		t.Fatalf("job = %+v", job)
	}
	if _, err := os.Stat(filepath.Join(dir, "Cancel Track.mp3.part")); !os.IsNotExist(err) {
		t.Fatalf("part still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Cancel Track.mp3")); !os.IsNotExist(err) {
		t.Fatalf("final file exists: %v", err)
	}
}

func TestCloseCancelsAndRestartResumes(t *testing.T) {
	content := make([]byte, 0, 2048)
	for i := 0; i < 64; i++ {
		content = append(content, []byte("abcdefghijklmnopqrstuvwxyz012345")...)
	}
	var rangeSeen atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := int64(0)
		if rng := r.Header.Get("Range"); rng != "" {
			rangeSeen.Store(rng)
			start = parseRangeStart(rng)
			if start < 0 || start >= int64(len(content)) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(content)-1, len(content)))
			w.Header().Set("Content-Length", strconv.Itoa(len(content)-int(start)))
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.Header().Set("Content-Length", strconv.Itoa(len(content)))
			w.WriteHeader(http.StatusOK)
		}
		rest := content[start:]
		for len(rest) > 0 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(15 * time.Millisecond):
			}
			n := 128
			if n > len(rest) {
				n = len(rest)
			}
			if _, err := w.Write(rest[:n]); err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			rest = rest[n:]
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	m1, err := NewManager(dir, Options{HTTPClient: srv.Client(), MaxConcurrent: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m1.Enqueue(Job{ID: "close", SongID: "close", Title: "Close Track", Suffix: "mp3"}, srv.URL+"/close", nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "progress before close", func() bool {
		j, _ := m1.Get("close")
		return j.DoneBytes > 0
	})
	if err := m1.Close(); err != nil {
		t.Fatal(err)
	}
	job, _ := m1.Get("close")
	if job.Status != StatusWaiting && job.Status != StatusDownloading {
		// Close rewrites downloading -> waiting before saving.
		t.Fatalf("after close status = %s", job.Status)
	}
	// State on disk must not contain an in-flight transfer.
	var st persistedState
	data, err := os.ReadFile(filepath.Join(dir, stateFileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Jobs) != 1 || st.Jobs[0].Status != StatusWaiting {
		t.Fatalf("persisted jobs = %+v", st.Jobs)
	}
	if _, err := os.Stat(filepath.Join(dir, "Close Track.mp3")); !os.IsNotExist(err) {
		t.Fatalf("file completed despite close: %v", err)
	}

	m2, err := NewManager(dir, Options{HTTPClient: srv.Client(), MaxConcurrent: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	waitIdle(t, m2)
	job, _ = m2.Get("close")
	if job.Status != StatusCompleted {
		t.Fatalf("job after restart = %+v", job)
	}
	got, err := os.ReadFile(job.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("content len = %d want %d", len(got), len(content))
	}
	v, _ := rangeSeen.Load().(string)
	if parseRangeStart(v) <= 0 {
		t.Fatalf("resume range = %q", v)
	}
}

func TestPersistenceAndDownloadingConversion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "3")
		w.Write([]byte("abc"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	m1, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m1.Enqueue(Job{ID: "persist", SongID: "persist", Title: "Persist", Artist: "A", Suffix: "mp3"}, srv.URL+"/p", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m1)
	pathBefore, ok := m1.LocalPath("persist")
	if !ok {
		t.Fatal("no local path before close")
	}
	if err := m1.Close(); err != nil {
		t.Fatal(err)
	}

	m2, err := NewManager(dir, Options{HTTPClient: srv.Client(), DisableAutoStart: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	job, ok := m2.Get("persist")
	if !ok || job.Status != StatusCompleted || job.DoneBytes != 3 {
		t.Fatalf("restored job = %+v, %v", job, ok)
	}
	pathAfter, ok := m2.LocalPath("persist")
	if !ok || pathAfter != pathBefore {
		t.Fatalf("LocalPath after restore = %q, %v", pathAfter, ok)
	}

	// Simulate a crash leaving "downloading" in the state file.
	dir2 := t.TempDir()
	raw := persistedState{Version: stateVersion, Jobs: []*entry{{
		Job: Job{
			ID: "crash", SongID: "crash", Title: "Crash", Status: StatusDownloading,
			DoneBytes: 10, TotalBytes: 100, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		},
		URL: srv.URL + "/crash",
	}}}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, stateFileName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	m3, err := NewManager(dir2, Options{HTTPClient: srv.Client(), DisableAutoStart: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m3.Close()
	job, ok = m3.Get("crash")
	if !ok || job.Status != StatusWaiting {
		t.Fatalf("crash-restored job = %+v, %v", job, ok)
	}
	m3.Start()
	waitIdle(t, m3)
	job, _ = m3.Get("crash")
	if job.Status != StatusCompleted {
		t.Fatalf("job after start = %+v", job)
	}
}

func TestSanitizeNamesAndPathTraversal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "2")
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	m, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	cases := []Job{
		{ID: "evil", SongID: "evil", Title: "../../etc/passwd\x01", Artist: `Bad/Name:<>?"*|\`, Suffix: "mp3"},
		{ID: "FallbackID", Title: "", Artist: "", Suffix: "mp3"},
		{ID: "long", Title: strings.Repeat("Very Long Title ", 40), Artist: "Artist", Suffix: "mp3"},
	}
	for i, job := range cases {
		if _, err := m.Enqueue(job, fmt.Sprintf("%s/%d", srv.URL, i), nil); err != nil {
			t.Fatal(err)
		}
	}
	waitIdle(t, m)

	for _, job := range cases {
		got, ok := m.Get(job.ID)
		if !ok || got.Status != StatusCompleted {
			t.Fatalf("job %s = %+v", job.ID, got)
		}
		if filepath.Dir(got.FilePath) != dir {
			t.Fatalf("%s escaped dir: %q", job.ID, got.FilePath)
		}
		rel, err := filepath.Rel(dir, got.FilePath)
		if err != nil || strings.Contains(rel, "..") || strings.ContainsAny(rel, `/\`) {
			t.Fatalf("%s unsafe rel path %q err=%v", job.ID, rel, err)
		}
		if strings.Contains(rel, "..") {
			t.Fatalf("%s contains traversal: %q", job.ID, rel)
		}
		if len(filepath.Base(got.FilePath)) > 255 {
			t.Fatalf("%s filename too long: %d", job.ID, len(filepath.Base(got.FilePath)))
		}
		if _, err := os.Stat(got.FilePath); err != nil {
			t.Fatalf("%s missing file: %v", job.ID, err)
		}
	}
	evil, _ := m.Get("evil")
	base := filepath.Base(evil.FilePath)
	if strings.ContainsAny(base, `:*?"<>|`) || strings.Contains(base, "..") || strings.ContainsRune(base, '\x01') {
		t.Fatalf("unsanitized base name = %q", base)
	}
	fallback, _ := m.Get("FallbackID")
	if filepath.Base(fallback.FilePath) != "FallbackID.mp3" {
		t.Fatalf("fallback name = %q", filepath.Base(fallback.FilePath))
	}
}

func TestNameCollisionAndExistingFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := []byte(r.URL.Query().Get("body"))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
	}))
	defer srv.Close()
	dir := t.TempDir()
	m, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	if _, err := m.Enqueue(Job{ID: "one", Title: "Same", Artist: "Artist", Suffix: "mp3"}, srv.URL+"/?body=one", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Enqueue(Job{ID: "two", Title: "Same", Artist: "Artist", Suffix: "mp3"}, srv.URL+"/?body=two", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	j1, _ := m.Get("one")
	j2, _ := m.Get("two")
	if j1.FilePath == j2.FilePath {
		t.Fatalf("paths collided: %q", j1.FilePath)
	}
	b1, b2 := filepath.Base(j1.FilePath), filepath.Base(j2.FilePath)
	if b1 != "Artist - Same.mp3" || b2 != "Artist - Same (2).mp3" {
		t.Fatalf("names = %q, %q", b1, b2)
	}
	d1, _ := os.ReadFile(j1.FilePath)
	d2, _ := os.ReadFile(j2.FilePath)
	if string(d1) != "one" || string(d2) != "two" {
		t.Fatalf("contents = %q, %q", d1, d2)
	}

	// An unrelated file already on disk must not be overwritten.
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir2, "Artist - Same.mp3"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	m2, err := NewManager(dir2, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if _, err := m2.Enqueue(Job{ID: "three", Title: "Same", Artist: "Artist", Suffix: "mp3"}, srv.URL+"/?body=three", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m2)
	j3, _ := m2.Get("three")
	if filepath.Base(j3.FilePath) != "Artist - Same (2).mp3" {
		t.Fatalf("existing collision name = %q", filepath.Base(j3.FilePath))
	}
	keep, _ := os.ReadFile(filepath.Join(dir2, "Artist - Same.mp3"))
	if string(keep) != "keep" {
		t.Fatalf("existing file overwritten: %q", keep)
	}
}

func TestExtensionDetection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ct":
			w.Header().Set("Content-Type", "audio/flac")
		case "/ct-param":
			w.Header().Set("Content-Type", "audio/mp4; codecs=mp4a.40.2")
		case "/url.ogg":
			w.Header().Set("Content-Type", "application/octet-stream")
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		w.Header().Set("Content-Length", "2")
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	m, err := NewManager(t.TempDir(), Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	reqs := []EnqueueRequest{
		{Job: Job{ID: "ct", Title: "CT"}, URL: srv.URL + "/ct"},
		{Job: Job{ID: "ct2", Title: "CT2"}, URL: srv.URL + "/ct-param"},
		{Job: Job{ID: "url", Title: "URL"}, URL: srv.URL + "/url.ogg"},
		{Job: Job{ID: "def", Title: "Default"}, URL: srv.URL + "/plain"},
		{Job: Job{ID: "suffix", Title: "Suffix", Suffix: "FLAC"}, URL: srv.URL + "/plain"},
	}
	ids := m.EnqueueBatch(reqs)
	if len(ids) != len(reqs) {
		t.Fatalf("ids = %v", ids)
	}
	waitIdle(t, m)
	wantExt := map[string]string{
		"ct": ".flac", "ct2": ".m4a", "url": ".ogg", "def": ".mp3", "suffix": ".flac",
	}
	for id, ext := range wantExt {
		job, _ := m.Get(id)
		if job.Status != StatusCompleted {
			t.Fatalf("%s status = %s", id, job.Status)
		}
		if got := filepath.Ext(job.FilePath); got != ext {
			t.Fatalf("%s ext = %q, want %q (path %q)", id, got, ext, job.FilePath)
		}
	}
}

func TestSpaceCheckerFailure(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte("data"))
	}))
	defer srv.Close()
	m, err := NewManager(t.TempDir(), Options{
		HTTPClient:   srv.Client(),
		SpaceChecker: func(dir string) (int64, error) { return 10, nil },
		MinFreeBytes: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "space", Title: "Space", Suffix: "mp3"}, srv.URL+"/s", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	job, _ := m.Get("space")
	if job.Status != StatusFailed || !strings.Contains(job.Error, "space") {
		t.Fatalf("job = %+v", job)
	}
	if hits.Load() != 0 {
		t.Fatalf("server hit despite space failure")
	}
}

func TestWaitIdleContextAndControlErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "2")
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	m, err := NewManager(t.TempDir(), Options{HTTPClient: srv.Client(), DisableAutoStart: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Enqueue(Job{ID: "w", Title: "Wait", Suffix: "mp3"}, srv.URL+"/w", nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := m.WaitIdle(ctx); err == nil {
		t.Fatal("WaitIdle returned nil with pending job")
	}
	if _, ok := m.Get("nope"); ok {
		t.Fatal("Get found missing job")
	}
	if err := m.Pause("nope"); err != ErrNotFound {
		t.Fatalf("pause missing = %v", err)
	}
	if err := m.Resume("nope"); err != ErrNotFound {
		t.Fatalf("resume missing = %v", err)
	}
	if err := m.Cancel("nope"); err != ErrNotFound {
		t.Fatalf("cancel missing = %v", err)
	}
	if err := m.Retry("nope"); err != ErrNotFound {
		t.Fatalf("retry missing = %v", err)
	}
	if err := m.Remove("nope", false); err != ErrNotFound {
		t.Fatalf("remove missing = %v", err)
	}
	if err := m.Pause("w"); err != nil {
		t.Fatal(err)
	}
	if err := m.Resume("w"); err != nil {
		t.Fatal(err)
	}
	m.Start()
	waitIdle(t, m)
	if _, err := m.Enqueue(Job{}, srv.URL, nil); err == nil {
		t.Fatal("expected missing id error")
	}
	if _, err := m.Enqueue(Job{ID: "x"}, "", nil); err == nil {
		t.Fatal("expected empty url error")
	}
}

func TestRemoveClearCompletedAndDeleteAll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "3")
		w.Write([]byte("abc"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	m, err := NewManager(dir, Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for _, id := range []string{"a", "b", "c"} {
		if _, err := m.Enqueue(Job{ID: id, Title: "Track " + id, Suffix: "mp3"}, srv.URL+"/"+id, nil); err != nil {
			t.Fatal(err)
		}
	}
	waitIdle(t, m)
	pa, _ := m.LocalPath("a")
	pb, _ := m.LocalPath("b")
	pc, _ := m.LocalPath("c")

	if err := m.Remove("a", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pa); err != nil {
		t.Fatalf("file removed despite deleteFile=false: %v", err)
	}
	if err := m.ClearCompleted(); err != nil {
		t.Fatal(err)
	}
	if len(m.Jobs()) != 2 {
		t.Fatalf("completed downloads must survive clear = %+v", m.Jobs())
	}
	if _, err := os.Stat(pb); err != nil {
		t.Fatalf("completed file was removed by ClearCompleted: %v", err)
	}
	if _, err := os.Stat(pc); err != nil {
		t.Fatalf("completed file was removed by ClearCompleted: %v", err)
	}
	if _, ok := m.LocalPath("b"); !ok {
		t.Fatal("completed download b is no longer tracked")
	}

	if _, err := m.Enqueue(Job{ID: "d", Title: "Track d", Suffix: "mp3"}, srv.URL+"/d", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	pd, _ := m.LocalPath("d")
	if err := m.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	if len(m.Jobs()) != 0 {
		t.Fatalf("jobs after delete all = %+v", m.Jobs())
	}
	if _, err := os.Stat(pd); !os.IsNotExist(err) {
		t.Fatalf("deleted file still exists: %v", err)
	}
}

func TestRemoveDownloadDeletesFileAndKeepsStateOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "3")
		_, _ = w.Write([]byte("abc"))
	}))
	defer srv.Close()
	m, err := NewManager(t.TempDir(), Options{HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	if _, err := m.Enqueue(Job{ID: "del", SongID: "del", Title: "Delete Me", Suffix: "mp3"}, srv.URL+"/del", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Enqueue(Job{ID: "locked", SongID: "locked", Title: "Locked File", Suffix: "mp3"}, srv.URL+"/locked", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m)
	delPath, ok := m.LocalPath("del")
	if !ok {
		t.Fatal("missing downloaded path")
	}
	if err := m.Remove("del", true); err != nil {
		t.Fatalf("Remove(deleteFile=true): %v", err)
	}
	if _, err := os.Stat(delPath); !os.IsNotExist(err) {
		t.Fatalf("deleted download still on disk: %v", err)
	}
	if _, ok := m.Get("del"); ok {
		t.Fatal("deleted download still in queue")
	}
	if _, ok := m.LocalPath("del"); ok {
		t.Fatal("deleted download still reported as local")
	}

	// Simulate a file that cannot be deleted: replace it with a non-empty
	// directory. The job must remain tracked so the UI does not pretend the
	// file is gone.
	lockedPath, ok := m.LocalPath("locked")
	if !ok {
		t.Fatal("missing locked path")
	}
	if err := os.Remove(lockedPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lockedPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockedPath, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(lockedPath)
	if err := m.Remove("locked", true); err == nil {
		t.Fatal("expected file deletion error")
	}
	if _, ok := m.Get("locked"); !ok {
		t.Fatal("job was removed even though its file could not be deleted")
	}
}
