package subsonic

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeSubsonicJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func TestMusicFolderIDsAddedToScopedEndpoints(t *testing.T) {
	type captured struct {
		path  string
		query url.Values
	}
	var mu sync.Mutex
	var calls []captured
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, captured{path: r.URL.Path, query: r.URL.Query()})
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/getAlbumList2"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[]}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getArtists"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artists":{"index":[]}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getArtist"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artist":{"id":"ar1","name":"Artist"}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getStarred2"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","starred2":{}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/search3"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getRandomSongs"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","randomSongs":{}}}`)
		default:
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
		}
	}))
	defer srv.Close()

	client := NewClient(Server{URL: srv.URL, Username: "demo", Password: "secret"})
	client.minInterval = 0
	ids := []int{4, 7}
	client.SetMusicFolders(ids)
	ids[0] = 99 // SetMusicFolders must copy the slice.

	ctx := context.Background()
	if _, err := client.GetAlbumList2(ctx, "newest", 1, 0, ""); err != nil {
		t.Fatalf("GetAlbumList2: %v", err)
	}
	if _, err := client.GetArtists(ctx, ""); err != nil {
		t.Fatalf("GetArtists: %v", err)
	}
	if _, err := client.GetArtist(ctx, "ar1"); err != nil {
		t.Fatalf("GetArtist: %v", err)
	}
	if _, err := client.GetStarred2(ctx); err != nil {
		t.Fatalf("GetStarred2: %v", err)
	}
	if _, err := client.Search3(ctx, "q", 1, 1, 1); err != nil {
		t.Fatalf("Search3: %v", err)
	}
	if _, err := client.GetRandomSongs(ctx, 1); err != nil {
		t.Fatalf("GetRandomSongs: %v", err)
	}

	wantPaths := []string{
		"/rest/getAlbumList2",
		"/rest/getArtists",
		"/rest/getArtist",
		"/rest/getStarred2",
		"/rest/search3",
		"/rest/getRandomSongs",
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != len(wantPaths) {
		t.Fatalf("calls = %d, want %d", len(calls), len(wantPaths))
	}
	for i, call := range calls {
		if !strings.HasSuffix(call.path, wantPaths[i]) {
			t.Fatalf("call %d path = %q, want suffix %q", i, call.path, wantPaths[i])
		}
		if got := call.query["musicFolderId"]; !reflect.DeepEqual(got, []string{"4", "7"}) {
			t.Fatalf("%s musicFolderId = %v, want [4 7]", call.path, got)
		}
	}
}

func TestMusicFolderIDsNotDuplicatedOrAddedGlobally(t *testing.T) {
	type captured struct {
		path  string
		query url.Values
	}
	var mu sync.Mutex
	var calls []captured
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, captured{path: r.URL.Path, query: r.URL.Query()})
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/getAlbumList2"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[]}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getArtists"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","artists":{"index":[]}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getPlaylists"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":{"playlist":[]}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getRandomSongs"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","randomSongs":{}}}`)
		default:
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
		}
	}))
	defer srv.Close()

	client := NewClient(Server{URL: srv.URL, Username: "demo", Password: "secret"})
	client.minInterval = 0
	client.SetMusicFolders([]int{1, 2})
	ctx := context.Background()

	if _, err := client.GetAlbumList2(ctx, "newest", 1, 0, "9"); err != nil {
		t.Fatalf("GetAlbumList2: %v", err)
	}
	if _, err := client.GetArtists(ctx, "3"); err != nil {
		t.Fatalf("GetArtists: %v", err)
	}
	if _, err := client.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if _, err := client.GetPlaylists(ctx); err != nil {
		t.Fatalf("GetPlaylists: %v", err)
	}
	client.SetMusicFolders(nil)
	if _, err := client.GetRandomSongs(ctx, 1); err != nil {
		t.Fatalf("GetRandomSongs: %v", err)
	}

	wantFolders := map[string][]string{
		"/rest/getAlbumList2":  {"9"},
		"/rest/getArtists":     {"3"},
		"/rest/Ping":           nil,
		"/rest/getPlaylists":   nil,
		"/rest/getRandomSongs": nil,
	}
	mu.Lock()
	defer mu.Unlock()
	for _, call := range calls {
		for suffix, want := range wantFolders {
			if !strings.HasSuffix(call.path, suffix) {
				continue
			}
			got := call.query["musicFolderId"]
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s musicFolderId = %v, want %v", call.path, got, want)
			}
		}
	}
}

func TestLibraryMetadataEndpoints(t *testing.T) {
	var paths []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/getGenres"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[{"value":"Rock","songCount":12,"albumCount":3}]}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getMusicFolders"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","musicFolders":{"musicFolder":[{"id":1,"name":"Music"}]}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/getScanStatus"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","scanStatus":{"scanning":true,"count":42}}}`)
		case strings.HasSuffix(r.URL.Path, "/rest/startScan"):
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","scanStatus":{"scanning":true,"count":5}}}`)
		default:
			writeSubsonicJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"unexpected endpoint"}}}`)
		}
	}))
	defer srv.Close()

	client := NewClient(Server{URL: srv.URL, Username: "demo", Password: "secret"})
	client.minInterval = 0
	ctx := context.Background()

	genres, err := client.GetGenres(ctx)
	if err != nil {
		t.Fatalf("GetGenres: %v", err)
	}
	if len(genres) != 1 || genres[0] != (GenreEntry{Value: "Rock", SongCount: 12, AlbumCount: 3}) {
		t.Fatalf("genres = %+v", genres)
	}

	folders, err := client.GetMusicFolders(ctx)
	if err != nil {
		t.Fatalf("GetMusicFolders: %v", err)
	}
	if len(folders) != 1 || folders[0] != (MusicFolder{ID: 1, Name: "Music"}) {
		t.Fatalf("folders = %+v", folders)
	}

	status, err := client.GetScanStatus(ctx)
	if err != nil {
		t.Fatalf("GetScanStatus: %v", err)
	}
	if status != (ScanStatus{Scanning: true, Count: 42}) {
		t.Fatalf("scan status = %+v", status)
	}

	started, err := client.StartScan(ctx, true)
	if err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	if started != (ScanStatus{Scanning: true, Count: 5}) {
		t.Fatalf("started scan status = %+v", started)
	}

	if !cacheableEndpoint("getGenres") {
		t.Fatal("getGenres should be cacheable")
	}

	mu.Lock()
	defer mu.Unlock()
	wantPaths := []string{"/rest/getGenres", "/rest/getMusicFolders", "/rest/getScanStatus", "/rest/startScan"}
	if len(paths) != len(wantPaths) {
		t.Fatalf("paths = %v", paths)
	}
	for i, want := range wantPaths {
		if !strings.HasSuffix(paths[i], want) {
			t.Fatalf("path %d = %q, want suffix %q", i, paths[i], want)
		}
	}
}

func TestSongReplayGainDecode(t *testing.T) {
	var song Song
	raw := `{"id":"s1","title":"Song","replayGain":{"trackGain":-5.25,"albumGain":-4.5}}`
	if err := json.Unmarshal([]byte(raw), &song); err != nil {
		t.Fatal(err)
	}
	if song.ReplayGain == nil || song.ReplayGain.TrackGain != -5.25 || song.ReplayGain.AlbumGain != -4.5 {
		t.Fatalf("replayGain = %+v", song.ReplayGain)
	}
}

func TestCachePruneRemovesOldestFiles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[]}}}`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	oldest := filepath.Join(dir, "oldest.json")
	older := filepath.Join(dir, "older.json")
	payload := bytes.Repeat([]byte("x"), 2000)
	if err := os.WriteFile(oldest, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(older, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldest, past, past); err != nil {
		t.Fatal(err)
	}
	past = time.Now().Add(-time.Hour)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatal(err)
	}

	client := NewClient(Server{URL: srv.URL, Username: "demo", Password: "secret"})
	client.minInterval = 0
	client.SetCache(dir, time.Hour)
	client.SetCacheMaxBytes(4000)

	if _, err := client.GetAlbumList2(context.Background(), "newest", 1, 0, ""); err != nil {
		t.Fatalf("GetAlbumList2: %v", err)
	}
	if _, err := os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("oldest cache file should be pruned, stat err = %v", err)
	}
	if _, err := os.Stat(older); err != nil {
		t.Fatalf("second-oldest cache file should remain: %v", err)
	}
}

func TestCachePruneKeepsFreshEntryAndLimitsSmallCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[]}}}`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	client := NewClient(Server{URL: srv.URL, Username: "demo", Password: "secret"})
	client.minInterval = 0
	client.SetCache(dir, time.Hour)
	client.SetCacheMaxBytes(1)

	ctx := context.Background()
	if _, err := client.GetAlbumList2(ctx, "newest", 1, 0, ""); err != nil {
		t.Fatalf("first GetAlbumList2: %v", err)
	}
	jsonFiles := func() []string {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, entry := range entries {
			if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
				out = append(out, entry.Name())
			}
		}
		return out
	}
	if files := jsonFiles(); len(files) != 1 {
		t.Fatalf("single fresh cache file should be kept, got %v", files)
	}
	if _, err := client.GetAlbumList2(ctx, "newest", 2, 0, ""); err != nil {
		t.Fatalf("second GetAlbumList2: %v", err)
	}
	if files := jsonFiles(); len(files) != 1 {
		t.Fatalf("tiny cache limit should leave only the fresh entry, got %v", files)
	}
}

func TestGetSongReturnsDetailedMetadata(t *testing.T) {
	var gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/rest/getSong") {
			http.NotFound(w, r)
			return
		}
		gotID = r.URL.Query().Get("id")
		writeSubsonicJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":{"id":"s1","title":"Song","album":"Album","artist":"Artist","track":3,"discNumber":2,"year":2001,"genre":"Rock","duration":200,"bitRate":320,"suffix":"mp3","contentType":"audio/mpeg","size":123456,"path":"/music/song.mp3","playCount":9,"userRating":4,"albumId":"al1","artistId":"ar1","coverArt":"cover","artists":[{"id":"ar1","name":"Artist"},{"id":"ar2","name":"Guest"}]}}}`)
	}))
	defer srv.Close()

	client := NewClient(Server{URL: srv.URL, Username: "demo", Password: "secret"})
	client.minInterval = 0
	song, err := client.GetSong(context.Background(), "s1")
	if err != nil {
		t.Fatalf("GetSong: %v", err)
	}
	if gotID != "s1" {
		t.Fatalf("getSong id = %q", gotID)
	}
	if song.Title != "Song" || song.Track != 3 || song.DiscNumber != 2 || song.Year != 2001 || song.Genre != "Rock" {
		t.Fatalf("song metadata = %+v", song)
	}
	if song.BitRate != 320 || song.Suffix != "mp3" || song.ContentType != "audio/mpeg" || song.Size != 123456 || song.Path != "/music/song.mp3" {
		t.Fatalf("song file metadata = %+v", song)
	}
	if song.PlayCount != 9 || song.UserRating != 4 || song.AlbumID != "al1" || song.ArtistID != "ar1" || song.CoverArt != "cover" || len(song.Artists) != 2 {
		t.Fatalf("song extra metadata = %+v", song)
	}
}
