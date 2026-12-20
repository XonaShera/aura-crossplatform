package appcore

import (
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

const listenLongTrackThreshold = 60 * time.Second

// listenSession tracks the time actually played during one continuous run of
// a track. It deliberately accumulates playback time rather than using the
// player position, so seeking forward cannot qualify a play and pausing does
// not add time.
type listenSession struct {
	song            subsonic.Song
	duration        time.Duration
	threshold       time.Duration
	listened        time.Duration
	lastTick        time.Time
	qualified       bool
	recorded        bool
	recordedAt      time.Time
	recordedSeconds int
	suppressed      bool
}

func (a *App) nowTime() time.Time {
	if a != nil && a.now != nil {
		return a.now()
	}
	return time.Now()
}

// listenThreshold returns 60s for tracks longer than a minute, otherwise half
// the track's duration. Unknown durations fall back to the 60s threshold.
func listenThreshold(duration time.Duration) time.Duration {
	if duration <= 0 {
		return listenLongTrackThreshold
	}
	if duration > time.Minute {
		return listenLongTrackThreshold
	}
	return duration / 2
}

func (a *App) listenDurationLocked(song subsonic.Song) time.Duration {
	if song.Duration > 0 {
		return time.Duration(song.Duration) * time.Second
	}
	if a.durationMS > 0 {
		return time.Duration(a.durationMS) * time.Millisecond
	}
	if a.player != nil {
		if ms := a.player.DurationMS(); ms > 0 {
			return time.Duration(ms) * time.Millisecond
		}
	}
	return 0
}

func (a *App) beginListenSessionLocked(song subsonic.Song, now time.Time) {
	if a.listen != nil {
		a.finalizeListenSessionLocked(false, now)
	}
	duration := a.listenDurationLocked(song)
	a.listen = &listenSession{
		song:       song,
		duration:   duration,
		threshold:  listenThreshold(duration),
		lastTick:   now,
		suppressed: a.incognitoEnabled(),
	}
}

func (a *App) syncListenSessionLocked(now time.Time) {
	s := a.listen
	if s == nil {
		return
	}
	if s.suppressed {
		s.lastTick = now
		return
	}
	if a.incognitoEnabled() {
		a.suppressListenSessionLocked(s)
		return
	}
	if s.duration <= 0 {
		if d := a.listenDurationLocked(s.song); d > 0 {
			s.duration = d
			s.threshold = listenThreshold(d)
		}
	}
	if a.isPlaying && a.trackLoaded && !s.lastTick.IsZero() {
		if delta := now.Sub(s.lastTick); delta > 0 {
			s.listened += delta
			if s.duration > 0 && s.listened > s.duration {
				s.listened = s.duration
			}
		}
	}
	s.lastTick = now
	if !s.qualified && s.listened >= s.threshold {
		s.qualified = true
		a.commitListenSessionLocked(s, now)
	}
}

func listenSessionPlayedSeconds(s *listenSession, completed bool) int {
	if s == nil {
		return 0
	}
	d := s.listened
	if completed && s.duration > 0 {
		d = s.duration
	}
	if s.duration > 0 && d > s.duration {
		d = s.duration
	}
	if d < 0 {
		d = 0
	}
	sec := int(d / time.Second)
	if sec <= 0 && d > 0 {
		sec = 1
	}
	return sec
}

func (a *App) commitListenSessionLocked(s *listenSession, now time.Time) {
	if s == nil || s.recorded {
		return
	}
	played := listenSessionPlayedSeconds(s, false)
	if s.suppressed || a.incognitoEnabled() {
		a.suppressListenSessionLocked(s)
		return
	}
	store := a.playHistory
	if store == nil || s.song.ID == "" {
		s.recorded = true
		s.recordedAt = now
		s.recordedSeconds = played
		return
	}
	rec := playRecordFromSong(s.song, now)
	rec.PlayedSeconds = played
	if err := store.RecordSession(rec); err != nil {
		return
	}
	s.recorded = true
	s.recordedAt = now
	s.recordedSeconds = played
	a.historyDirty.Store(true)
}

func (a *App) updateListenRecordLocked(s *listenSession, playedSeconds int) {
	if s == nil || !s.recorded || s.suppressed || a.incognitoEnabled() {
		return
	}
	if playedSeconds <= s.recordedSeconds {
		return
	}
	store := a.playHistory
	if store == nil || s.song.ID == "" {
		s.recordedSeconds = playedSeconds
		return
	}
	rec := playRecordFromSong(s.song, s.recordedAt)
	rec.PlayedSeconds = playedSeconds
	if err := store.UpdateLast(rec); err != nil {
		return
	}
	s.recordedSeconds = playedSeconds
	a.historyDirty.Store(true)
}

func (a *App) removeListenRecordLocked(s *listenSession) {
	if s == nil || !s.recorded {
		return
	}
	store := a.playHistory
	if store != nil && s.song.ID != "" {
		rec := playRecordFromSong(s.song, s.recordedAt)
		if err := store.RemoveLast(rec); err == nil {
			a.historyDirty.Store(true)
		}
	}
	s.recorded = false
	s.recordedSeconds = 0
	s.qualified = false
}

// suppressListenSessionLocked discards the current session's listen data while
// keeping the (suppressed) session in place so leaving Incognito Mode mid-track
// cannot resurrect the already-running track.
func (a *App) suppressListenSessionLocked(s *listenSession) {
	if s == nil {
		return
	}
	if s.recorded {
		a.removeListenRecordLocked(s)
	}
	s.suppressed = true
	s.qualified = false
	s.listened = 0
	s.lastTick = a.nowTime()
}

// flushListenProgressLocked captures progress at pause/seek boundaries without
// ending the session.
func (a *App) flushListenProgressLocked(now time.Time) {
	a.syncListenSessionLocked(now)
	s := a.listen
	if s == nil || !s.qualified || !s.recorded || s.suppressed || a.incognitoEnabled() {
		return
	}
	played := listenSessionPlayedSeconds(s, false)
	if played > s.recordedSeconds {
		a.updateListenRecordLocked(s, played)
	}
}

func (a *App) finalizeListenSessionLocked(completed bool, now time.Time) {
	s := a.listen
	if s == nil {
		return
	}
	a.syncListenSessionLocked(now)
	if s.suppressed || a.incognitoEnabled() {
		a.suppressListenSessionLocked(s)
		a.listen = nil
		return
	}
	if !s.qualified {
		a.listen = nil
		return
	}
	if !s.recorded {
		a.commitListenSessionLocked(s, now)
	}
	played := listenSessionPlayedSeconds(s, completed)
	if s.recorded && played > s.recordedSeconds {
		a.updateListenRecordLocked(s, played)
	}
	a.listen = nil
}

func (a *App) resumeListenSessionLocked(now time.Time) {
	if a.listen == nil {
		if a.currentSong != nil {
			a.beginListenSessionLocked(*a.currentSong, now)
			if a.listen != nil {
				a.listen.lastTick = now
			}
		}
		return
	}
	a.listen.lastTick = now
}
