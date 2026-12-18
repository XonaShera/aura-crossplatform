package subsonic

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newPlaylistTestClient(serverURL string) *Client {
	client := NewClient(Server{URL: serverURL, Username: "demo", Password: "secret"})
	client.minInterval = 0
	return client
}

func TestCreatePlaylistParametersResponseAndCacheInvalidation(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/rest/createPlaylist") {
			t.Errorf("path = %q", r.URL.Path)
		}
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","playlist":{"id":"p1","name":"Road trip","songCount":2,"public":true}}}`))
	}))
	defer srv.Close()

	client := newPlaylistTestClient(srv.URL)
	cacheDir := t.TempDir()
	client.SetCache(cacheDir, time.Hour)
	marker := filepath.Join(cacheDir, "stale.json")
	if err := os.WriteFile(marker, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	playlist, err := client.CreatePlaylist(context.Background(), "Road trip", []string{"s1", "s2"}, "")
	if err != nil {
		t.Fatalf("CreatePlaylist: %v", err)
	}
	if playlist == nil || playlist.ID != "p1" || playlist.Name != "Road trip" || playlist.SongCount != 2 || !playlist.Public {
		t.Fatalf("playlist = %+v", playlist)
	}
	if got.Get("name") != "Road trip" || got.Get("playlistId") != "" {
		t.Fatalf("query = %v", got)
	}
	if ids := got["songId"]; !reflect.DeepEqual(ids, []string{"s1", "s2"}) {
		t.Fatalf("songId = %v", ids)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("expected cache invalidated, stat err = %v", err)
	}
}

func TestCreatePlaylistOverwriteAndPlaylistsResponseShape(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","playlists":{"playlist":[{"id":"p9","name":"Existing","songCount":3}]}}}`))
	}))
	defer srv.Close()

	client := newPlaylistTestClient(srv.URL)
	playlist, err := client.CreatePlaylist(context.Background(), "Ignored", []string{"s1"}, "p9")
	if err != nil {
		t.Fatalf("CreatePlaylist overwrite: %v", err)
	}
	if got.Get("playlistId") != "p9" || got.Get("name") != "" {
		t.Fatalf("query = %v", got)
	}
	if ids := got["songId"]; !reflect.DeepEqual(ids, []string{"s1"}) {
		t.Fatalf("songId = %v", ids)
	}
	if playlist == nil || playlist.ID != "p9" || playlist.Name != "Existing" || playlist.SongCount != 3 {
		t.Fatalf("playlist = %+v", playlist)
	}
}

func TestUpdatePlaylistParametersAndCacheInvalidation(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/rest/updatePlaylist") {
			t.Errorf("path = %q", r.URL.Path)
		}
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1"}}`))
	}))
	defer srv.Close()

	client := newPlaylistTestClient(srv.URL)
	cacheDir := t.TempDir()
	client.SetCache(cacheDir, time.Hour)
	marker := filepath.Join(cacheDir, "stale.json")
	if err := os.WriteFile(marker, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	name := "Renamed"
	comment := "Updated note"
	public := true
	err := client.UpdatePlaylist(
		context.Background(),
		"p1",
		&name,
		&comment,
		&public,
		[]string{"s3", "s4"},
		[]int{0, 2},
	)
	if err != nil {
		t.Fatalf("UpdatePlaylist: %v", err)
	}
	if got.Get("playlistId") != "p1" || got.Get("name") != "Renamed" ||
		got.Get("comment") != "Updated note" || got.Get("public") != "true" {
		t.Fatalf("query = %v", got)
	}
	if ids := got["songIdToAdd"]; !reflect.DeepEqual(ids, []string{"s3", "s4"}) {
		t.Fatalf("songIdToAdd = %v", ids)
	}
	if indexes := got["songIndexToRemove"]; !reflect.DeepEqual(indexes, []string{"0", "2"}) {
		t.Fatalf("songIndexToRemove = %v", indexes)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("expected cache invalidated, stat err = %v", err)
	}
}

func TestUpdatePlaylistOmitsNilOptionalParams(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
	}))
	defer srv.Close()

	client := newPlaylistTestClient(srv.URL)
	if err := client.UpdatePlaylist(context.Background(), "p1", nil, nil, nil, nil, []int{1}); err != nil {
		t.Fatalf("UpdatePlaylist: %v", err)
	}
	if got.Has("name") || got.Has("comment") || got.Has("public") || got.Has("songIdToAdd") {
		t.Fatalf("unexpected optional params in %v", got)
	}
	if got.Get("playlistId") != "p1" {
		t.Fatalf("playlistId = %q", got.Get("playlistId"))
	}
	if indexes := got["songIndexToRemove"]; !reflect.DeepEqual(indexes, []string{"1"}) {
		t.Fatalf("songIndexToRemove = %v", indexes)
	}
}

func TestDeletePlaylistParametersAndCacheInvalidation(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/rest/deletePlaylist") {
			t.Errorf("path = %q", r.URL.Path)
		}
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1"}}`))
	}))
	defer srv.Close()

	client := newPlaylistTestClient(srv.URL)
	cacheDir := t.TempDir()
	client.SetCache(cacheDir, time.Hour)
	marker := filepath.Join(cacheDir, "stale.json")
	if err := os.WriteFile(marker, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := client.DeletePlaylist(context.Background(), "p7"); err != nil {
		t.Fatalf("DeletePlaylist: %v", err)
	}
	if got.Get("id") != "p7" {
		t.Fatalf("query = %v", got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("expected cache invalidated, stat err = %v", err)
	}
}

func TestPlaylistMutationErrorsDoNotInvalidateCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"playlist not found"}}}`))
	}))
	defer srv.Close()

	client := newPlaylistTestClient(srv.URL)
	cacheDir := t.TempDir()
	client.SetCache(cacheDir, time.Hour)
	marker := filepath.Join(cacheDir, "still.json")
	if err := os.WriteFile(marker, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := client.CreatePlaylist(context.Background(), "Bad", nil, ""); err == nil || !strings.Contains(err.Error(), "playlist not found") {
		t.Fatalf("CreatePlaylist err = %v", err)
	}
	if err := client.UpdatePlaylist(context.Background(), "p1", nil, nil, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "playlist not found") {
		t.Fatalf("UpdatePlaylist err = %v", err)
	}
	if err := client.DeletePlaylist(context.Background(), "p1"); err == nil || !strings.Contains(err.Error(), "playlist not found") {
		t.Fatalf("DeletePlaylist err = %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("cache should not be invalidated on failed mutation: %v", err)
	}
}
