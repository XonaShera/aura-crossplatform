package appcore

import (
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/history"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// WrappedState is the listening report currently shown on the Wrapped page.
type WrappedState struct {
	Kind  string
	Year  int
	Month int
	Stats history.Stats
}

func normalizeWrappedKind(kind string) string {
	if kind == history.PeriodMonth {
		return history.PeriodMonth
	}
	return history.PeriodYear
}

func (a *App) wrappedPeriodKeyLocked() string {
	ref := a.wrappedRef
	if ref.IsZero() {
		ref = time.Now()
	}
	kind := normalizeWrappedKind(a.wrappedKind)
	if kind == history.PeriodMonth {
		return "month:" + ref.Format("2006-01")
	}
	return "year:" + ref.Format("2006")
}

func (a *App) refreshWrappedLocked(force bool) {
	if a.wrappedRef.IsZero() {
		a.wrappedRef = time.Now()
	}
	a.wrappedKind = normalizeWrappedKind(a.wrappedKind)
	key := a.wrappedPeriodKeyLocked()
	if !force && !a.historyDirty && a.wrappedCacheKey == key && a.wrapped.Stats.Kind != "" {
		return
	}
	var stats history.Stats
	if a.playHistory != nil {
		stats = a.playHistory.Stats(a.wrappedKind, a.wrappedRef)
	} else {
		stats = history.ComputeStats(nil, a.wrappedKind, a.wrappedRef)
	}
	a.wrapped = WrappedState{
		Kind:  a.wrappedKind,
		Year:  stats.Year,
		Month: stats.Month,
		Stats: stats,
	}
	a.wrappedCacheKey = key
	a.historyDirty = false
}

func (a *App) wrappedSnapshotLocked() WrappedState {
	if a.route.Name == "wrapped" || (a.route.Name == "home" && a.Cfg.Snapshot().WrappedShowOnHome) {
		a.refreshWrappedLocked(false)
	}
	return a.wrapped
}

// SetWrappedPeriod switches between the yearly and monthly listening report.
func (a *App) SetWrappedPeriod(kind string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wrappedKind = normalizeWrappedKind(kind)
	a.wrappedRef = time.Now()
	a.refreshWrappedLocked(true)
}

// ShiftWrappedPeriod moves the visible report one period back (delta < 0) or
// forward (delta > 0). Future periods are allowed but simply show no data.
func (a *App) ShiftWrappedPeriod(delta int) {
	if delta == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	ref := a.wrappedRef
	if ref.IsZero() {
		ref = time.Now()
	}
	if normalizeWrappedKind(a.wrappedKind) == history.PeriodMonth {
		a.wrappedRef = ref.AddDate(0, delta, 0)
	} else {
		a.wrappedRef = ref.AddDate(delta, 0, 0)
	}
	a.refreshWrappedLocked(true)
}

// ResetWrappedPeriod jumps back to the current period.
func (a *App) ResetWrappedPeriod() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wrappedRef = time.Now()
	a.refreshWrappedLocked(true)
}

func playRecordFromSong(song subsonic.Song, now time.Time) history.PlayRecord {
	return history.PlayRecord{
		SongID:   song.ID,
		Title:    song.Title,
		Artist:   song.Artist,
		ArtistID: song.ArtistID,
		Album:    song.Album,
		AlbumID:  song.AlbumID,
		Genre:    song.Genre,
		CoverArt: song.CoverArt,
		Duration: song.Duration,
		PlayedAt: now,
	}
}

// recordPlayLocked appends a play to the local listening history without
// blocking the caller on disk I/O.
func (a *App) recordPlayLocked(song subsonic.Song) {
	store := a.playHistory
	if store == nil || song.ID == "" {
		return
	}
	rec := playRecordFromSong(song, time.Now())
	go func() {
		if err := store.Record(rec); err != nil {
			return
		}
		a.mu.Lock()
		a.historyDirty = true
		if a.route.Name == "wrapped" || (a.route.Name == "home" && a.Cfg.Snapshot().WrappedShowOnHome) {
			a.refreshWrappedLocked(false)
		}
		a.mu.Unlock()
	}()
}
