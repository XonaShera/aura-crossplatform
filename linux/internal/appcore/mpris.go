package appcore

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/desktop"
	"github.com/noanGit/aura-crossplatform/linux/internal/playback"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func (a *App) startMPRIS() {
	if a.mpris != nil {
		return
	}
	svc, err := desktop.Open(desktop.Controls{
		Play: func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.isPlaying {
				return
			}
			if a.currentSong == nil {
				if a.queue.Len() > 0 {
					if _, ok := a.queue.PlayAt(a.queue.Position()); ok {
						a.refreshQueueLocked()
						a.playCurrentLocked()
					}
				}
				return
			}
			if !a.trackLoaded {
				a.playCurrentLocked()
				return
			}
			a.resumeWithFadeLocked()
			a.syncMPRISLocked()
		},
		Pause: func() {
			a.mu.Lock()
			if a.isPlaying {
				a.pauseWithFadeLocked()
				a.syncMPRISLocked()
			}
			a.mu.Unlock()
		},
		PlayPause: func() {
			a.TogglePlay()
		},
		Next: func() {
			a.NextTrack()
		},
		Previous: func() {
			a.PrevTrack()
		},
		Stop: func() {
			a.mu.Lock()
			if a.isPlaying {
				a.pauseWithFadeLocked()
			}
			a.syncMPRISLocked()
			a.mu.Unlock()
		},
		Seek: func(offsetMS int64) {
			a.mu.Lock()
			if a.currentSong != nil {
				pos := a.currentPositionMSLocked()
				target := pos + offsetMS
				if target < 0 {
					target = 0
				}
				a.seekSecondsLocked(float64(target) / 1000)
			}
			a.mu.Unlock()
		},
		SetPosition: func(posMS int64) {
			a.mu.Lock()
			if a.currentSong != nil && posMS >= 0 {
				a.seekSecondsLocked(float64(posMS) / 1000)
			}
			a.mu.Unlock()
		},
		SetVolume: func(volume float64) {
			a.mu.Lock()
			// MPRIS carries a 0..1 percentage, not a linear gain. Route it
			// through the same perceptual curve as the in-app slider so low
			// percentages are actually quiet.
			a.setUserVolumeLocked(VolumeGainFromPercent(volume))
			a.persistVolumeLocked(a.userVolume)
			a.syncMPRISLocked()
			a.mu.Unlock()
		},
		SetShuffle: func(on bool) {
			a.mu.Lock()
			a.queue.SetShuffle(on)
			a.refreshQueueLocked()
			a.updatePlaybackOptionsLocked()
			a.mu.Unlock()
		},
		SetLoop: func(status string) {
			a.SetLoopStatus(status)
		},
	})
	if err != nil {
		return
	}
	a.mu.Lock()
	a.mpris = svc
	a.syncMPRISLocked()
	a.mu.Unlock()
}

func (a *App) syncMPRISLocked() {
	if a.mpris == nil {
		return
	}
	var song *subsonic.Song
	if a.currentSong != nil {
		copy := *a.currentSong
		song = &copy
	}
	duration := int64(0)
	if song != nil {
		duration = int64(song.Duration) * 1000
	}
	if duration <= 0 {
		duration = a.player.DurationMS()
	}
	position := a.currentPositionMSLocked()
	loop := "None"
	switch a.queue.Repeat() {
	case playback.RepeatOne:
		loop = "Track"
	case playback.RepeatAll:
		loop = "Playlist"
	}
	a.mpris.Update(desktop.State{
		Song:       song,
		Playing:    a.isPlaying,
		PositionMS: position,
		DurationMS: duration,
		Volume:     VolumePercentFromGain(a.userVolume),
		Shuffle:    a.queue.Shuffle(),
		LoopStatus: loop,
		ArtURL:     a.mprisArtURLLocked(),
	})
}

func (a *App) mprisArtURLLocked() string {
	if a.client == nil || a.currentSong == nil {
		return ""
	}
	coverID := a.currentSong.CoverArt
	if coverID == "" {
		return ""
	}
	for _, size := range []int{340, 320, 72} {
		path := filepath.Join(a.Paths.CoverDir, CoverFileName(coverID, size))
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			return (&url.URL{Scheme: "file", Path: path}).String()
		}
	}
	if a.mprisArtKey != coverID {
		a.mprisArtKey = coverID
		client := a.client
		go a.fetchMPRISCover(client, coverID)
	}
	return ""
}

func (a *App) fetchMPRISCover(client *subsonic.Client, coverID string) {
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	coverURL, err := client.CoverArtURL(coverID, 320)
	if err != nil {
		return
	}
	data, contentType, err := client.GetBytes(ctx, coverURL)
	if err != nil || len(data) == 0 || !strings.HasPrefix(contentType, "image/") {
		return
	}
	dir := a.Paths.CoverDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	path := filepath.Join(dir, CoverFileName(coverID, 320))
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
	a.mu.Lock()
	if a.currentSong != nil && a.currentSong.CoverArt == coverID {
		a.syncMPRISLocked()
	}
	a.mu.Unlock()
}
