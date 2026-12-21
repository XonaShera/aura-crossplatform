package appcore

import (
	"context"
	"strings"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/songlink"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// ShareSong opens the async link resolution for the Share sheet. The result
// lands in Snapshot.Share, tagged with the song id so a late reply for a
// previously opened song cannot replace the current sheet's links.
func (a *App) ShareSong(song subsonic.Song) {
	title := strings.TrimSpace(song.Title)
	if title == "" {
		return
	}
	a.mu.Lock()
	seq := a.shareSeq + 1
	a.shareSeq = seq
	a.share = ShareState{SongID: song.ID, Loading: true}
	svc := a.songLinks
	a.mu.Unlock()
	if svc == nil {
		svc = songlink.NewService()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		links := svc.FetchLinks(ctx, title, song.Artist)
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.shareSeq != seq {
			return
		}
		a.share = ShareState{SongID: song.ID, Loading: false, Links: links}
	}()
}

// CopySongLink resolves the song's song.link universal URL and places it on
// the clipboard through Snapshot.ClipboardText. When no catalogue match is
// found it reports the same message as the official app.
func (a *App) CopySongLink(song subsonic.Song) {
	title := strings.TrimSpace(song.Title)
	if title == "" {
		a.SetNote("No link found for this song")
		return
	}
	a.mu.Lock()
	svc := a.songLinks
	a.mu.Unlock()
	if svc == nil {
		svc = songlink.NewService()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		links := svc.FetchLinks(ctx, title, song.Artist)
		a.mu.Lock()
		defer a.mu.Unlock()
		if strings.TrimSpace(links.PageURL) == "" {
			a.setNoteLocked("No link found for this song")
			return
		}
		a.clipboardText = links.PageURL
		a.clipboardSeq++
		a.setNoteLocked("Link copied")
	}()
}

// ShareAlbum opens the async link resolution for an album in the Share sheet.
// It namespaces the key with "album:" inside ShareState.SongID so late replies
// from a previously opened song or album cannot overwrite the active sheet.
func (a *App) ShareAlbum(album subsonic.Album) {
	title := strings.TrimSpace(album.Name)
	if title == "" {
		return
	}
	key := "album:" + album.ID
	artist := albumShareArtist(album)
	a.mu.Lock()
	seq := a.shareSeq + 1
	a.shareSeq = seq
	a.share = ShareState{SongID: key, Loading: true}
	svc := a.songLinks
	a.mu.Unlock()
	if svc == nil {
		svc = songlink.NewService()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		links := svc.FetchAlbumLinks(ctx, title, artist)
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.shareSeq != seq {
			return
		}
		a.share = ShareState{SongID: key, Loading: false, Links: links}
	}()
}

// CopyAlbumLink resolves the album's album.link universal URL and places it on
// the clipboard through Snapshot.ClipboardText.
func (a *App) CopyAlbumLink(album subsonic.Album) {
	title := strings.TrimSpace(album.Name)
	if title == "" {
		a.SetNote("No link found for this album")
		return
	}
	artist := albumShareArtist(album)
	a.mu.Lock()
	svc := a.songLinks
	a.mu.Unlock()
	if svc == nil {
		svc = songlink.NewService()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		links := svc.FetchAlbumLinks(ctx, title, artist)
		a.mu.Lock()
		defer a.mu.Unlock()
		if strings.TrimSpace(links.PageURL) == "" {
			a.setNoteLocked("No link found for this album")
			return
		}
		a.clipboardText = links.PageURL
		a.clipboardSeq++
		a.setNoteLocked("Link copied")
	}()
}

func albumShareArtist(album subsonic.Album) string {
	if strings.TrimSpace(album.Artist) != "" {
		return album.Artist
	}
	if len(album.Artists) > 0 {
		return album.Artists[0].Name
	}
	return ""
}

// SetClipboard publishes text for the UI layer to place on the system
// clipboard on its next frame.
func (a *App) SetClipboard(text string) {
	if text == "" {
		return
	}
	a.mu.Lock()
	a.clipboardText = text
	a.clipboardSeq++
	a.mu.Unlock()
}
