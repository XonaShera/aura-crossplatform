package subsonic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestResponseCacheFreshAndStaleFallback(t *testing.T) {
	var mu sync.Mutex
	hits := 0
	rateLimited := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		limited := rateLimited
		mu.Unlock()
		if limited {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("too many requests"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[{"id":"a1","name":"First"}]}}}`))
	}))
	defer server.Close()

	client := NewClient(Server{URL: server.URL, Username: "demo", Password: "secret"})
	cacheDir := t.TempDir()
	client.SetCache(cacheDir, time.Hour)

	albums, err := client.GetAlbumList2(context.Background(), "newest", 10, 0, "")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if len(albums) != 1 || albums[0].Name != "First" {
		t.Fatalf("first albums = %+v", albums)
	}
	mu.Lock()
	firstHits := hits
	mu.Unlock()
	if firstHits != 1 {
		t.Fatalf("first hits = %d, want 1", firstHits)
	}

	albums, err = client.GetAlbumList2(context.Background(), "newest", 10, 0, "")
	if err != nil {
		t.Fatalf("cached call: %v", err)
	}
	if len(albums) != 1 || albums[0].Name != "First" {
		t.Fatalf("cached albums = %+v", albums)
	}
	mu.Lock()
	secondHits := hits
	mu.Unlock()
	if secondHits != 1 {
		t.Fatalf("fresh cache should not hit network, hits = %d", secondHits)
	}

	client.SetCache(cacheDir, time.Nanosecond)
	time.Sleep(5 * time.Millisecond)
	mu.Lock()
	rateLimited = true
	mu.Unlock()

	albums, err = client.GetAlbumList2(context.Background(), "newest", 10, 0, "")
	if err != nil {
		t.Fatalf("stale fallback failed: %v", err)
	}
	if len(albums) != 1 || albums[0].Name != "First" {
		t.Fatalf("stale albums = %+v", albums)
	}
	mu.Lock()
	staleHits := hits
	mu.Unlock()
	if staleHits != 2 {
		t.Fatalf("stale fallback hits = %d, want 2", staleHits)
	}
}

func TestCacheEntryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	client := NewClient(Server{URL: "https://example.test", Username: "demo"})
	client.SetCache(dir, time.Minute)
	path := client.cacheKeyPath("getPlaylists", nil)
	if path == "" {
		t.Fatal("empty cache path")
	}
	raw := json.RawMessage(`{"playlists":{"playlist":[{"id":"p1","name":"Mix"}]}}`)
	if err := writeDiskCache(path, diskCacheEntry{
		FetchedAt: time.Now(),
		Status:    "ok",
		Version:   "1.16.1",
		Response:  raw,
	}); err != nil {
		t.Fatal(err)
	}
	entry, ok := readDiskCache(path)
	if !ok {
		t.Fatal("cache entry not readable")
	}
	var wrapper struct {
		Playlists []Playlist `json:"playlist"`
	}
	info, err := entry.decode("playlists", &wrapper)
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != "ok" || len(wrapper.Playlists) != 1 || wrapper.Playlists[0].Name != "Mix" {
		t.Fatalf("decoded = %+v, %+v", info, wrapper)
	}
}
