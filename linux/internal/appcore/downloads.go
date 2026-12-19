package appcore

import (
	"errors"

	"github.com/noanGit/aura-crossplatform/linux/internal/downloads"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

var (
	errNotConnected         = errors.New("not connected to a server")
	errDownloadsUnavailable = errors.New("downloads are unavailable")
	errNoDownloadableSongs  = errors.New("no downloadable songs")
	errOfflineNotDownloaded = errors.New("offline mode: song is not downloaded")
	errOfflineDownloads     = errors.New("offline mode: downloads are unavailable")
)

func downloadJobForSong(song subsonic.Song, group, source string) downloads.Job {
	title := song.Title
	if title == "" {
		title = "Untitled"
	}
	id := song.ID
	if id == "" {
		id = title
	}
	return downloads.Job{
		ID:       id,
		SongID:   song.ID,
		Title:    title,
		Artist:   song.Artist,
		Album:    song.Album,
		CoverArt: song.CoverArt,
		Duration: song.Duration,
		Suffix:   song.Suffix,
		Group:    group,
		Source:   source,
	}
}

func (a *App) downloadManager() *downloads.Manager {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.downloads
}

func (a *App) DownloadPause(id string) {
	dm := a.downloadManager()
	if dm == nil {
		return
	}
	if err := dm.Pause(id); err != nil {
		a.SetNote("Download error: " + err.Error())
	}
}

func (a *App) DownloadResume(id string) {
	dm := a.downloadManager()
	if dm == nil {
		return
	}
	if err := dm.Resume(id); err != nil {
		a.SetNote("Download error: " + err.Error())
	}
}

func (a *App) DownloadCancel(id string) {
	dm := a.downloadManager()
	if dm == nil {
		return
	}
	if err := dm.Cancel(id); err != nil {
		a.SetNote("Download error: " + err.Error())
	}
}

func (a *App) DownloadRetry(id string) {
	dm := a.downloadManager()
	if dm == nil {
		return
	}
	if err := dm.Retry(id); err != nil {
		a.SetNote("Download error: " + err.Error())
	}
}

func (a *App) DownloadRemove(id string, deleteFile bool) {
	dm := a.downloadManager()
	if dm == nil {
		return
	}
	if err := dm.Remove(id, deleteFile); err != nil {
		a.SetNote("Download error: " + err.Error())
		return
	}
	if deleteFile {
		a.SetNote("Download removed.")
	} else {
		a.SetNote("Removed from downloads.")
	}
}

func (a *App) DownloadClearCompleted() {
	dm := a.downloadManager()
	if dm == nil {
		return
	}
	if err := dm.ClearCompleted(); err != nil {
		a.SetNote("Download error: " + err.Error())
		return
	}
	a.SetNote("Cleared completed downloads.")
}

func (a *App) DownloadDeleteAll() {
	dm := a.downloadManager()
	if dm == nil {
		return
	}
	if err := dm.DeleteAll(); err != nil {
		a.SetNote("Download error: " + err.Error())
		return
	}
	a.SetNote("Deleted all downloads.")
}

// DownloadedPath returns the local path for a completed download, if any.
func (a *App) DownloadedPath(songID string) (string, bool) {
	dm := a.downloadManager()
	if dm == nil || songID == "" {
		return "", false
	}
	return dm.LocalPath(songID)
}
