// Package history stores a local, append-only play log and computes listening
// statistics (for Wrapped-style retrospectives) from it.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// FileName is the log file stored inside the data directory.
	FileName = "play-history.json"
	// RetentionDays is how long plays are kept (a little over a year so a full
	// year Wrapped is always available).
	RetentionDays = 400
	// MaxRecords is the hard cap on the number of stored plays.
	MaxRecords = 8000
	// DedupWindow suppresses consecutive duplicate plays of the same song
	// within this window (restarts, repeat-one glitches).
	DedupWindow = 30 * time.Second
	// UnknownArtist is used when a record has no artist.
	UnknownArtist = "Unknown Artist"
)

// PlayRecord is one listening event. PlayedAt is serialized as RFC 3339.
type PlayRecord struct {
	SongID   string `json:"song_id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	ArtistID string `json:"artist_id,omitempty"`
	Album    string `json:"album,omitempty"`
	AlbumID  string `json:"album_id,omitempty"`
	Genre    string `json:"genre,omitempty"`
	CoverArt string `json:"cover_art,omitempty"`
	Duration int    `json:"duration"` // track length in seconds
	// PlayedSeconds is the time actually listened during this session. Older
	// records omit it; their stats fall back to Duration.
	PlayedSeconds int       `json:"played_seconds,omitempty"`
	PlayedAt      time.Time `json:"played_at"`
}

// Store is a thread-safe, file-backed play history. The file is rewritten
// atomically on every mutation; opening a store never creates files.
type Store struct {
	path string

	mu      sync.Mutex
	records []PlayRecord

	now           func() time.Time
	retentionDays int
	maxRecords    int
	dedupWindow   time.Duration
}

// OpenStore loads the history from dir/play-history.json. A missing directory
// or file yields an empty store; malformed JSON also yields an empty store
// rather than an error. No files or directories are created until Record or
// Clear is called.
func OpenStore(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("history: empty data directory")
	}
	s := &Store{
		path:          filepath.Join(dir, FileName),
		records:       make([]PlayRecord, 0),
		now:           time.Now,
		retentionDays: RetentionDays,
		maxRecords:    MaxRecords,
		dedupWindow:   DedupWindow,
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("history: read %s: %w", s.path, err)
	}
	var loaded []PlayRecord
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &loaded); err != nil {
			// Corrupt log: recover with an empty history.
			return s, nil
		}
	}
	s.records = pruneRecords(loaded, s.now(), s.retentionDays, s.maxRecords)
	return s, nil
}

// Path returns the backing file path.
func (s *Store) Path() string { return s.path }

// Record appends one play. Zero PlayedAt defaults to the current time, empty
// artist becomes UnknownArtist, negative durations are clamped to zero.
// Consecutive plays of the same song within DedupWindow are ignored. Records
// older than RetentionDays and beyond MaxRecords are pruned.
func (s *Store) Record(rec PlayRecord) error {
	return s.record(rec, true)
}

// RecordSession appends one already-qualified listening session. Unlike
// Record it does not apply the consecutive-play dedup window, so intentional
// repeat-one sessions and short tracks still count as distinct plays.
func (s *Store) RecordSession(rec PlayRecord) error {
	return s.record(rec, false)
}

func (s *Store) record(rec PlayRecord, dedup bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	rec = normalizeRecord(rec, now)

	if dedup && s.isDuplicateLocked(rec) {
		return nil
	}

	updated := make([]PlayRecord, 0, len(s.records)+1)
	updated = append(updated, s.records...)
	updated = append(updated, rec)
	updated = pruneRecords(updated, now, s.retentionDays, s.maxRecords)

	if err := writeAtomic(s.path, updated); err != nil {
		return err
	}
	s.records = updated
	return nil
}

// Add is an alias for Record.
func (s *Store) Add(rec PlayRecord) error { return s.Record(rec) }

// UpdateLast replaces the most recent record when it still identifies the
// same play (same song and PlayedAt). It is used to finalize the listened
// time of a session after the play was first qualified.
func (s *Store) UpdateLast(rec PlayRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	rec = normalizeRecord(rec, now)
	idx := len(s.records) - 1
	if idx < 0 || !sameSong(s.records[idx], rec) || !s.records[idx].PlayedAt.Equal(rec.PlayedAt) {
		return nil
	}
	updated := make([]PlayRecord, len(s.records))
	copy(updated, s.records)
	updated[idx] = rec
	updated = pruneRecords(updated, now, s.retentionDays, s.maxRecords)
	if err := writeAtomic(s.path, updated); err != nil {
		return err
	}
	s.records = updated
	return nil
}

// RemoveLast removes the most recent record when it matches song and
// PlayedAt. It lets a session that started before Incognito Mode was enabled
// be discarded without disturbing earlier history.
func (s *Store) RemoveLast(rec PlayRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec = normalizeRecord(rec, s.now())
	idx := len(s.records) - 1
	if idx < 0 || !sameSong(s.records[idx], rec) || !s.records[idx].PlayedAt.Equal(rec.PlayedAt) {
		return nil
	}
	updated := make([]PlayRecord, 0, len(s.records)-1)
	updated = append(updated, s.records[:idx]...)
	if err := writeAtomic(s.path, updated); err != nil {
		return err
	}
	s.records = updated
	return nil
}

// Records returns a copy of the stored plays, oldest first.
func (s *Store) Records() []PlayRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]PlayRecord, len(s.records))
	copy(out, s.records)
	return out
}

// Count returns the number of stored plays.
func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

// Clear removes all plays and writes an empty log.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	empty := make([]PlayRecord, 0)
	if err := writeAtomic(s.path, empty); err != nil {
		return err
	}
	s.records = empty
	return nil
}

// Stats is a convenience wrapper around ComputeStats over the stored plays.
func (s *Store) Stats(kind string, ref time.Time) Stats {
	return ComputeStats(s.Records(), kind, ref)
}

// StatsWithLimit is like Stats but overrides the top-list limit.
func (s *Store) StatsWithLimit(kind string, ref time.Time, limit int) Stats {
	return ComputeStatsWithLimit(s.Records(), kind, ref, limit)
}

func (s *Store) isDuplicateLocked(rec PlayRecord) bool {
	if len(s.records) == 0 {
		return false
	}
	last := s.records[len(s.records)-1]
	if !sameSong(last, rec) {
		return false
	}
	diff := rec.PlayedAt.Sub(last.PlayedAt)
	if diff < 0 {
		diff = -diff
	}
	return diff <= s.dedupWindow
}

func sameSong(a, b PlayRecord) bool {
	if a.SongID != "" && b.SongID != "" {
		return a.SongID == b.SongID
	}
	return a.Title == b.Title && a.Artist == b.Artist && a.Album == b.Album
}

func normalizeRecord(rec PlayRecord, now time.Time) PlayRecord {
	rec.SongID = strings.TrimSpace(rec.SongID)
	rec.Title = strings.TrimSpace(rec.Title)
	rec.Artist = strings.TrimSpace(rec.Artist)
	if rec.Artist == "" {
		rec.Artist = UnknownArtist
	}
	rec.ArtistID = strings.TrimSpace(rec.ArtistID)
	rec.Album = strings.TrimSpace(rec.Album)
	rec.AlbumID = strings.TrimSpace(rec.AlbumID)
	rec.Genre = strings.TrimSpace(rec.Genre)
	if rec.Duration < 0 {
		rec.Duration = 0
	}
	if rec.PlayedSeconds < 0 {
		rec.PlayedSeconds = 0
	}
	if rec.Duration > 0 && rec.PlayedSeconds > rec.Duration {
		rec.PlayedSeconds = rec.Duration
	}
	if rec.PlayedAt.IsZero() {
		rec.PlayedAt = now
	}
	return rec
}

func pruneRecords(records []PlayRecord, now time.Time, retentionDays, maxRecords int) []PlayRecord {
	out := make([]PlayRecord, 0, len(records))
	if len(records) == 0 {
		return out
	}
	cutoff := now.AddDate(0, 0, -retentionDays)
	for _, rec := range records {
		if rec.PlayedAt.Before(cutoff) {
			continue
		}
		out = append(out, rec)
	}
	if maxRecords > 0 && len(out) > maxRecords {
		trimmed := make([]PlayRecord, maxRecords)
		copy(trimmed, out[len(out)-maxRecords:])
		out = trimmed
	}
	return out
}

func writeAtomic(path string, records []PlayRecord) error {
	if records == nil {
		records = make([]PlayRecord, 0)
	}
	data, err := json.Marshal(records)
	if err != nil {
		return fmt.Errorf("history: encode: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("history: mkdir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".play-history-*")
	if err != nil {
		return fmt.Errorf("history: create temp: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("history: chmod: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("history: write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("history: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("history: close: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("history: rename: %w", err)
	}
	return nil
}
