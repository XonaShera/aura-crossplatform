package history

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func testRecord(id, title string, playedAt time.Time) PlayRecord {
	return PlayRecord{
		SongID:   id,
		Title:    title,
		Artist:   "Artist",
		Album:    "Album",
		Genre:    "Rock",
		CoverArt: "cover-" + id,
		Duration: 180,
		PlayedAt: playedAt,
	}
}

func TestStoreSaveLoadAndPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open should not create data directory, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open should not create history file, stat err=%v", err)
	}
	if s.Count() != 0 || len(s.Records()) != 0 {
		t.Fatalf("expected empty store, got %d", s.Count())
	}

	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	rec1 := PlayRecord{
		SongID:   "s1",
		Title:    "First",
		Artist:   "Aurora",
		ArtistID: "ar1",
		Album:    "Dawn",
		AlbumID:  "al1",
		Genre:    "Ambient",
		CoverArt: "c1",
		Duration: 200,
		PlayedAt: base,
	}
	rec2 := PlayRecord{
		SongID:   "s2",
		Title:    "Second",
		Artist:   "Volt",
		Album:    "Storm",
		Genre:    "Electronic",
		CoverArt: "c2",
		Duration: 240,
		PlayedAt: base.Add(40 * time.Second),
	}
	if err := s.Record(rec1); err != nil {
		t.Fatalf("record 1: %v", err)
	}
	if err := s.Add(rec2); err != nil {
		t.Fatalf("add 2: %v", err)
	}
	if s.Count() != 2 {
		t.Fatalf("expected count 2, got %d", s.Count())
	}

	path := filepath.Join(dir, FileName)
	if s.Path() != path {
		t.Fatalf("unexpected path: %q != %q", s.Path(), path)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat history: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("expected file mode 0600, got %o", info.Mode().Perm())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("stored file is not valid JSON: %v", err)
	}
	if len(decoded) != 2 {
		t.Fatalf("expected 2 stored entries, got %d", len(decoded))
	}
	playedAt, ok := decoded[0]["played_at"].(string)
	if !ok {
		t.Fatalf("missing played_at string: %#v", decoded[0])
	}
	if _, err := time.Parse(time.RFC3339, playedAt); err != nil {
		t.Fatalf("played_at is not RFC3339: %q (%v)", playedAt, err)
	}
	if playedAt != "2026-06-15T12:00:00Z" {
		t.Fatalf("unexpected played_at serialization: %q", playedAt)
	}

	// Records returns a defensive copy.
	got := s.Records()
	if len(got) != 2 || got[0].SongID != "s1" || got[1].SongID != "s2" {
		t.Fatalf("unexpected records: %#v", got)
	}
	got[0].Title = "Mutated"
	if s.Records()[0].Title != "First" {
		t.Fatalf("Records should return a copy")
	}

	reloaded, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Count() != 2 {
		t.Fatalf("expected 2 after reload, got %d", reloaded.Count())
	}
	rr := reloaded.Records()
	if rr[0].SongID != "s1" || rr[0].ArtistID != "ar1" || rr[0].AlbumID != "al1" ||
		rr[0].Duration != 200 || !rr[0].PlayedAt.Equal(base) {
		t.Fatalf("record 1 mismatch after reload: %#v", rr[0])
	}
	if rr[1].SongID != "s2" || rr[1].Title != "Second" || rr[1].Duration != 240 {
		t.Fatalf("record 2 mismatch after reload: %#v", rr[1])
	}
}

func TestStoreNormalizesRecord(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	s.now = func() time.Time { return now }

	if err := s.Record(PlayRecord{SongID: " s1 ", Title: " Title ", Duration: -5}); err != nil {
		t.Fatalf("record: %v", err)
	}
	got := s.Records()
	if len(got) != 1 {
		t.Fatalf("expected 1 record, got %d", len(got))
	}
	r := got[0]
	if r.SongID != "s1" || r.Title != "Title" {
		t.Fatalf("expected trimmed strings, got %#v", r)
	}
	if r.Artist != UnknownArtist {
		t.Fatalf("expected default artist, got %q", r.Artist)
	}
	if r.Duration != 0 {
		t.Fatalf("expected clamped duration, got %d", r.Duration)
	}
	if !r.PlayedAt.Equal(now) {
		t.Fatalf("expected zero PlayedAt to become now, got %v", r.PlayedAt)
	}
}

func TestStoreCorruptAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open corrupt file should not fail: %v", err)
	}
	if s.Count() != 0 || len(s.Records()) != 0 {
		t.Fatalf("expected empty store from corrupt file, got %d", s.Count())
	}

	if err := s.Record(testRecord("s1", "One", time.Now())); err != nil {
		t.Fatalf("record after corrupt load: %v", err)
	}
	if s.Count() != 1 {
		t.Fatalf("expected 1 record, got %d", s.Count())
	}
	reloaded, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Count() != 1 || reloaded.Records()[0].SongID != "s1" {
		t.Fatalf("expected recovered log with one record, got %#v", reloaded.Records())
	}

	emptyDir := filepath.Join(t.TempDir(), "does-not-exist")
	missing, err := OpenStore(emptyDir)
	if err != nil {
		t.Fatalf("open missing directory: %v", err)
	}
	if missing.Count() != 0 {
		t.Fatalf("expected empty store for missing file")
	}
	if _, err := OpenStore("   "); err == nil {
		t.Fatalf("expected error for empty dir")
	}
}

func TestStoreDedupWindow(t *testing.T) {
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	s.now = func() time.Time { return base }

	first := base.Add(-10 * time.Minute)
	if err := s.Record(testRecord("s1", "One", first)); err != nil {
		t.Fatal(err)
	}
	// Same song 10s later: deduplicated.
	if err := s.Record(testRecord("s1", "One", first.Add(10*time.Second))); err != nil {
		t.Fatal(err)
	}
	// Exactly at the window edge: deduplicated.
	if err := s.Record(testRecord("s1", "One", first.Add(DedupWindow))); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 1 {
		t.Fatalf("expected 1 after dedup, got %d", s.Count())
	}

	// Just outside the window: accepted.
	if err := s.Record(testRecord("s1", "One", first.Add(DedupWindow+time.Second))); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 2 {
		t.Fatalf("expected 2 after window passed, got %d", s.Count())
	}

	// Different song shortly after: accepted.
	last := first.Add(DedupWindow + time.Second)
	if err := s.Record(testRecord("s2", "Two", last.Add(5*time.Second))); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 3 {
		t.Fatalf("expected 3, got %d", s.Count())
	}

	// Same song as the earlier one, but not consecutive: accepted.
	if err := s.Record(testRecord("s1", "One", last.Add(10*time.Second))); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 4 {
		t.Fatalf("expected 4, got %d", s.Count())
	}

	// Duplicate from a restarted process (same timestamp) is ignored.
	if err := s.Record(testRecord("s1", "One", last.Add(10*time.Second))); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 4 {
		t.Fatalf("expected 4 after restart duplicate, got %d", s.Count())
	}
}

func TestStoreRetentionByAge(t *testing.T) {
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	s.now = func() time.Time { return base }

	// 401 days old: pruned immediately.
	if err := s.Record(testRecord("old", "Old", base.AddDate(0, 0, -401))); err != nil {
		t.Fatal(err)
	}
	// Exactly 400 days old: kept (only strictly older records are dropped).
	if err := s.Record(testRecord("edge", "Edge", base.AddDate(0, 0, -RetentionDays))); err != nil {
		t.Fatal(err)
	}
	// 399 days old: kept.
	if err := s.Record(testRecord("keep", "Keep", base.AddDate(0, 0, -399))); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 2 {
		t.Fatalf("expected 2 retained records, got %d: %#v", s.Count(), s.Records())
	}

	// Time moves on: edge and keep are now older than 400 days and pruned on
	// the next write.
	later := base.AddDate(0, 0, 2)
	s.now = func() time.Time { return later }
	if err := s.Record(testRecord("new", "New", later)); err != nil {
		t.Fatal(err)
	}
	got := s.Records()
	if len(got) != 1 || got[0].SongID != "new" {
		t.Fatalf("expected only new record after aging, got %#v", got)
	}
}

func TestStoreRetentionOnLoad(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	records := []PlayRecord{
		testRecord("old", "Old", now.AddDate(0, 0, -401)),
		testRecord("fresh", "Fresh", now.AddDate(0, 0, -1)),
	}
	raw, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	got := s.Records()
	if len(got) != 1 || got[0].SongID != "fresh" {
		t.Fatalf("expected stale record pruned on load, got %#v", got)
	}
}

func TestStoreMaxRecords(t *testing.T) {
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	s.now = func() time.Time { return base.Add(time.Hour) }
	s.maxRecords = 5

	for i := 0; i < 8; i++ {
		rec := testRecord(
			"s"+string(rune('0'+i)),
			"Song",
			base.Add(time.Duration(i)*time.Minute),
		)
		if err := s.Record(rec); err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
		if s.Count() > 5 {
			t.Fatalf("count exceeded cap: %d", s.Count())
		}
	}
	got := s.Records()
	if len(got) != 5 {
		t.Fatalf("expected 5 records, got %d", len(got))
	}
	for i, want := range []string{"s3", "s4", "s5", "s6", "s7"} {
		if got[i].SongID != want {
			t.Fatalf("slot %d: want %q, got %q", i, want, got[i].SongID)
		}
	}

	reloaded, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Count() != 5 || reloaded.Records()[0].SongID != "s3" {
		t.Fatalf("reload mismatch: %#v", reloaded.Records())
	}
}

func TestStoreClear(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	base := time.Now()
	if err := s.Record(testRecord("s1", "One", base)); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(testRecord("s2", "Two", base.Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if s.Count() != 0 || len(s.Records()) != 0 {
		t.Fatalf("expected empty store after clear")
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatalf("read after clear: %v", err)
	}
	if string(raw) != "[]" {
		t.Fatalf("expected empty JSON array, got %q", string(raw))
	}
	reloaded, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Count() != 0 {
		t.Fatalf("expected empty after reload, got %d", reloaded.Count())
	}
}

func TestStoreConcurrentRecords(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return base.Add(2 * time.Hour) }

	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := "song-" + string(rune('a'+i))
			rec := testRecord(id, "Song "+id, base.Add(time.Duration(i)*time.Minute))
			if err := s.Record(rec); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent record: %v", err)
	}
	if s.Count() != n {
		t.Fatalf("expected %d records, got %d", n, s.Count())
	}
	reloaded, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Count() != n {
		t.Fatalf("expected %d records after reload, got %d", n, reloaded.Count())
	}
}

func TestPlayRecordJSONRoundTrip(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*3600)
	playedAt := time.Date(2026, 6, 15, 12, 34, 56, 0, loc)
	rec := PlayRecord{
		SongID:   "s1",
		Title:    "Title",
		Artist:   "Artist",
		ArtistID: "ar1",
		Album:    "Album",
		AlbumID:  "al1",
		Genre:    "Jazz",
		CoverArt: "c1",
		Duration: 123,
		PlayedAt: playedAt,
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal fields: %v", err)
	}
	parsed, err := time.Parse(time.RFC3339, fields["played_at"].(string))
	if err != nil {
		t.Fatalf("played_at not RFC3339: %v", err)
	}
	if !parsed.Equal(playedAt) {
		t.Fatalf("played_at changed: %v != %v", parsed, playedAt)
	}
	var back PlayRecord
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("roundtrip: %v", err)
	}
	if !back.PlayedAt.Equal(playedAt) || back.SongID != rec.SongID ||
		back.ArtistID != rec.ArtistID || back.Duration != rec.Duration {
		t.Fatalf("roundtrip mismatch: %#v", back)
	}
	// Null or non-array JSON is treated as an empty history.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open object JSON: %v", err)
	}
	if s.Count() != 0 {
		t.Fatalf("expected empty history for non-array JSON")
	}
}

func TestStoreSessionUpdateAndRemove(t *testing.T) {
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	s.now = func() time.Time { return base }

	first := PlayRecord{
		SongID:        "s1",
		Title:         "Short",
		Artist:        "Artist",
		Duration:      40,
		PlayedSeconds: 20,
		PlayedAt:      base,
	}
	second := first
	second.PlayedSeconds = 30
	second.PlayedAt = base.Add(10 * time.Second)
	// RecordSession bypasses the consecutive-play dedup window so intentional
	// repeat-one sessions still count.
	if err := s.RecordSession(first); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordSession(second); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 2 {
		t.Fatalf("expected 2 session records, got %d", s.Count())
	}

	updated := second
	updated.PlayedSeconds = 40
	if err := s.UpdateLast(updated); err != nil {
		t.Fatal(err)
	}
	recs := s.Records()
	if len(recs) != 2 || recs[1].PlayedSeconds != 40 {
		t.Fatalf("expected last record updated to 40s, got %#v", recs)
	}
	if recs[0].PlayedSeconds != 20 {
		t.Fatalf("earlier record changed: %#v", recs[0])
	}

	if err := s.RemoveLast(updated); err != nil {
		t.Fatal(err)
	}
	recs = s.Records()
	if len(recs) != 1 || recs[0].SongID != "s1" || recs[0].PlayedSeconds != 20 {
		t.Fatalf("expected only first session left, got %#v", recs)
	}
	reloaded, err := OpenStore(s.path[:len(s.path)-len(FileName)])
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Count() != 1 || reloaded.Records()[0].PlayedSeconds != 20 {
		t.Fatalf("reload mismatch: %#v", reloaded.Records())
	}
}

func TestStoreNormalizesPlayedSeconds(t *testing.T) {
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return base }
	if err := s.Record(PlayRecord{SongID: "s1", Duration: 100, PlayedSeconds: -5, PlayedAt: base}); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(PlayRecord{SongID: "s2", Duration: 100, PlayedSeconds: 500, PlayedAt: base.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	recs := s.Records()
	if len(recs) != 2 || recs[0].PlayedSeconds != 0 || recs[1].PlayedSeconds != 100 {
		t.Fatalf("unexpected normalized played seconds: %#v", recs)
	}
}
