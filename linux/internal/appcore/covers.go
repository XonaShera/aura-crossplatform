package appcore

import (
	"context"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func CoverFileName(coverID string, size int) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(coverID))
	return fmt.Sprintf("%x_%d.img", h.Sum32(), size)
}

// CoverPath returns the cached cover file path if it exists, otherwise
// schedules an asynchronous download and returns "".
func (a *App) CoverPath(coverID string, size int) string {
	if coverID == "" {
		return ""
	}
	a.mu.Lock()
	client := a.client
	paths := a.Paths
	path := filepath.Join(paths.CoverDir, CoverFileName(coverID, size))
	if a.coverInFlight == nil {
		a.coverInFlight = map[string]bool{}
	}
	a.mu.Unlock()

	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return path
	}
	if client == nil {
		return ""
	}
	key := fmt.Sprintf("%s|%d", coverID, size)
	a.mu.Lock()
	if a.coverInFlight[key] {
		a.mu.Unlock()
		return ""
	}
	a.coverInFlight[key] = true
	a.mu.Unlock()
	go a.fetchCover(client, coverID, size, path, key)
	return ""
}

func (a *App) fetchCover(client *subsonic.Client, coverID string, size int, path, key string) {
	defer func() {
		a.mu.Lock()
		delete(a.coverInFlight, key)
		a.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	coverURL, err := client.CoverArtURL(coverID, size)
	if err != nil {
		return
	}
	data, contentType, err := client.GetBytes(ctx, coverURL)
	if err != nil || len(data) == 0 || !strings.HasPrefix(contentType, "image/") {
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".cover-*")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return
	}
	if err := tmp.Close(); err != nil {
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		return
	}
}

// CoverPathForSong resolves a song's cover ID, falling back to album/track IDs.
func CoverIDForSong(song subsonic.Song) string {
	if song.CoverArt != "" {
		return song.CoverArt
	}
	if song.AlbumID != "" {
		return song.AlbumID
	}
	return song.ID
}

func CoverIDForAlbum(album subsonic.Album) string {
	if album.CoverArt != "" {
		return album.CoverArt
	}
	return album.ID
}
