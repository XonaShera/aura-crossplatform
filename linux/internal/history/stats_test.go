package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func statRecord(id, title, artist, artistID, album, albumID, genre, cover string, duration int, playedAt time.Time) PlayRecord {
	return PlayRecord{
		SongID:   id,
		Title:    title,
		Artist:   artist,
		ArtistID: artistID,
		Album:    album,
		AlbumID:  albumID,
		Genre:    genre,
		CoverArt: cover,
		Duration: duration,
		PlayedAt: playedAt,
	}
}

func TestComputeStatsMonthAndYear(t *testing.T) {
	ref := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	records := []PlayRecord{
		statRecord("s1", "Sunrise", "Aurora", "ar1", "Dawn", "al1", "Ambient", "c1", 180,
			time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)),
		statRecord("s1", "Sunrise", "Aurora", "ar1", "Dawn", "al1", "Ambient", "c1", 180,
			time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC)),
		statRecord("s2", "Thunder", "Volt", "ar2", "Storm", "al2", "Electronic", "c2", 240,
			time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)),
		statRecord("s3", "Rain", "Aurora", "ar1", "Dawn", "al1", "Ambient", "c3", 120,
			time.Date(2026, 5, 31, 23, 59, 59, 0, time.UTC)),
		statRecord("s4", "Snow", "Frost", "", "Winter", "", "Classical", "", 60,
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
		statRecord("s5", "Old", "Past", "", "Old Album", "", "Rock", "", 300,
			time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC)),
	}

	month := ComputeStats(records, PeriodMonth, ref)
	if month.Kind != PeriodMonth || month.Year != 2026 || month.Month != 6 {
		t.Fatalf("unexpected period: %#v", month)
	}
	if month.TotalPlays != 3 || month.TotalDurationSeconds != 600 || month.TotalMinutes != 10 {
		t.Fatalf("unexpected totals: plays=%d sec=%d min=%d",
			month.TotalPlays, month.TotalDurationSeconds, month.TotalMinutes)
	}
	if month.UniqueSongs != 2 || month.UniqueArtists != 2 || month.UniqueAlbums != 2 || month.UniqueGenres != 2 {
		t.Fatalf("unexpected unique counts: songs=%d artists=%d albums=%d genres=%d",
			month.UniqueSongs, month.UniqueArtists, month.UniqueAlbums, month.UniqueGenres)
	}
	if len(month.TopSongs) != 2 || month.TopSongs[0].ID != "s1" ||
		month.TopSongs[0].Plays != 2 || month.TopSongs[0].Seconds != 360 ||
		month.TopSongs[0].CoverArt != "c1" || month.TopSongs[0].Artist != "Aurora" {
		t.Fatalf("unexpected top songs: %#v", month.TopSongs)
	}
	if month.TopSongs[1].ID != "s2" || month.TopSongs[1].Plays != 1 || month.TopSongs[1].Seconds != 240 {
		t.Fatalf("unexpected second song: %#v", month.TopSongs[1])
	}
	if month.TopArtists[0].Name != "Aurora" || month.TopArtists[0].ID != "ar1" ||
		month.TopArtists[0].Plays != 2 || month.TopArtists[0].Seconds != 360 {
		t.Fatalf("unexpected top artist: %#v", month.TopArtists[0])
	}
	if month.TopAlbums[0].Name != "Dawn" || month.TopAlbums[0].ID != "al1" ||
		month.TopAlbums[0].Plays != 2 || month.TopAlbums[0].Seconds != 360 ||
		month.TopAlbums[0].Artist != "Aurora" || month.TopAlbums[0].CoverArt != "c1" {
		t.Fatalf("unexpected top album: %#v", month.TopAlbums[0])
	}
	if month.TopGenres[0].Name != "Ambient" || month.TopGenres[0].Plays != 2 || month.TopGenres[0].Seconds != 360 {
		t.Fatalf("unexpected top genre: %#v", month.TopGenres[0])
	}
	if month.FavoriteGenre != "Ambient" || month.FavoriteArtist != "Aurora" ||
		month.Personality != "The Calm Listener" {
		t.Fatalf("unexpected highlights: genre=%q artist=%q personality=%q",
			month.FavoriteGenre, month.FavoriteArtist, month.Personality)
	}
	if !month.HasData() {
		t.Fatalf("expected HasData true")
	}

	year := ComputeStats(records, PeriodYear, ref)
	if year.Kind != PeriodYear || year.Year != 2026 || year.Month != 0 {
		t.Fatalf("unexpected year period: %#v", year)
	}
	if year.TotalPlays != 5 || year.TotalDurationSeconds != 780 || year.TotalMinutes != 13 {
		t.Fatalf("unexpected year totals: plays=%d sec=%d min=%d",
			year.TotalPlays, year.TotalDurationSeconds, year.TotalMinutes)
	}
	if year.UniqueSongs != 4 || year.UniqueArtists != 3 || year.UniqueAlbums != 3 || year.UniqueGenres != 3 {
		t.Fatalf("unexpected year uniques: songs=%d artists=%d albums=%d genres=%d",
			year.UniqueSongs, year.UniqueArtists, year.UniqueAlbums, year.UniqueGenres)
	}
	if len(year.TopSongs) != 4 || year.TopSongs[0].ID != "s1" || year.TopSongs[0].Plays != 2 {
		t.Fatalf("unexpected year top songs: %#v", year.TopSongs)
	}
	if len(year.TopArtists) != 3 || year.TopArtists[0].Name != "Aurora" ||
		year.TopArtists[0].Plays != 3 || year.TopArtists[0].Seconds != 480 {
		t.Fatalf("unexpected year top artists: %#v", year.TopArtists)
	}
	if year.TopArtists[1].Name != "Volt" || year.TopArtists[2].Name != "Frost" {
		t.Fatalf("expected seconds tie-break order Volt before Frost, got %#v", year.TopArtists)
	}
}

func TestComputeStatsLocalTimezoneBoundaries(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*3600)
	ref := time.Date(2026, 1, 10, 12, 0, 0, 0, loc)
	records := []PlayRecord{
		// 2026-01-01 01:00 in +03:00 -> January 2026.
		statRecord("jan", "Jan", "A", "", "", "", "Pop", "", 100,
			time.Date(2025, 12, 31, 22, 0, 0, 0, time.UTC)),
		// 2026-02-01 01:00 in +03:00 -> February 2026, not January.
		statRecord("feb", "Feb", "A", "", "", "", "Pop", "", 100,
			time.Date(2026, 1, 31, 22, 0, 0, 0, time.UTC)),
		// 2025-12-31 23:00 in +03:00 -> still 2025, outside both.
		statRecord("dec", "Dec", "A", "", "", "", "Pop", "", 100,
			time.Date(2025, 12, 31, 20, 0, 0, 0, time.UTC)),
		// 2027-01-01 01:00 in +03:00 -> 2027, outside 2026.
		statRecord("next", "Next", "A", "", "", "", "Pop", "", 100,
			time.Date(2026, 12, 31, 22, 0, 0, 0, time.UTC)),
	}

	jan := ComputeStats(records, PeriodMonth, ref)
	if jan.TotalPlays != 1 || jan.TopSongs[0].ID != "jan" {
		t.Fatalf("unexpected January stats: %#v", jan)
	}

	febRef := time.Date(2026, 2, 15, 12, 0, 0, 0, loc)
	feb := ComputeStats(records, PeriodMonth, febRef)
	if feb.TotalPlays != 1 || feb.Month != 2 || feb.TopSongs[0].ID != "feb" {
		t.Fatalf("unexpected February stats: %#v", feb)
	}

	year := ComputeStats(records, PeriodYear, ref)
	if year.TotalPlays != 2 {
		t.Fatalf("expected 2 plays in 2026, got %d: %#v", year.TotalPlays, year.TopSongs)
	}
	if len(year.TopSongs) != 2 {
		t.Fatalf("unexpected year top songs: %#v", year.TopSongs)
	}

	// A UTC reference interprets the same instants in UTC instead: only the
	// 2026-01-31T22:00Z play falls in UTC January.
	utcRef := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	utcJan := ComputeStats(records, PeriodMonth, utcRef)
	if utcJan.TotalPlays != 1 || utcJan.TopSongs[0].ID != "feb" {
		t.Fatalf("expected UTC January to contain only feb, got %#v", utcJan.TopSongs)
	}
}

func TestComputeStatsSortingLimitAndGrouping(t *testing.T) {
	ref := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	t0 := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	records := []PlayRecord{
		// Same plays (2) and same seconds (300): Alpha before Beta by name.
		statRecord("sB", "Beta", "Volt", "ar2", "Storm", "al2", "Rock", "", 150, t0),
		statRecord("sB", "Beta", "Volt", "ar2", "Storm", "al2", "Rock", "", 150, t0.Add(time.Minute)),
		statRecord("sC", "Alpha", "Aurora", "ar1", "Dawn", "al1", "rock", "", 150, t0.Add(2*time.Minute)),
		statRecord("sC", "Alpha", "Aurora", "ar1", "Dawn", "al1", "rock", "", 150, t0.Add(3*time.Minute)),
		// Same plays (2) but fewer seconds (200): after the 300s pair.
		statRecord("sA", "Gamma", "Frost", "ar3", "Winter", "al3", "Jazz", "", 100, t0.Add(4*time.Minute)),
		statRecord("sA", "Gamma", "Frost", "ar3", "Winter", "al3", "Jazz", "", 100, t0.Add(5*time.Minute)),
		// Same album name as Storm but different artist and no AlbumID: separate album.
		statRecord("sD", "Delta", "Other", "", "Storm", "", "Pop", "", 50, t0.Add(6*time.Minute)),
	}

	stats := ComputeStats(records, PeriodMonth, ref)
	if len(stats.TopSongs) != 4 {
		t.Fatalf("expected 4 songs, got %d", len(stats.TopSongs))
	}
	wantSongs := []string{"Alpha", "Beta", "Gamma", "Delta"}
	for i, want := range wantSongs {
		if stats.TopSongs[i].Name != want {
			t.Fatalf("song %d: want %q, got %q (%#v)", i, want, stats.TopSongs[i].Name, stats.TopSongs)
		}
	}
	if stats.TopSongs[0].Seconds != 300 || stats.TopSongs[1].Seconds != 300 || stats.TopSongs[2].Seconds != 200 {
		t.Fatalf("unexpected seconds ordering: %#v", stats.TopSongs)
	}

	// Artists: Aurora/Volt have 2 plays and 300s -> name tiebreak (Aurora first),
	// Frost has 2 plays/200s, Other 1 play.
	if stats.TopArtists[0].Name != "Aurora" || stats.TopArtists[1].Name != "Volt" ||
		stats.TopArtists[2].Name != "Frost" || stats.TopArtists[3].Name != "Other" {
		t.Fatalf("unexpected artist order: %#v", stats.TopArtists)
	}
	if stats.TopArtists[0].ID != "ar1" || stats.TopArtists[0].Plays != 2 || stats.TopArtists[0].Seconds != 300 {
		t.Fatalf("unexpected top artist: %#v", stats.TopArtists[0])
	}

	// Albums: Dawn/Storm(Volt al2) have 2 plays and 300s -> name tiebreak Dawn first.
	// Storm by Other is a distinct album.
	if stats.UniqueAlbums != 4 {
		t.Fatalf("expected 4 unique albums, got %d", stats.UniqueAlbums)
	}
	if stats.TopAlbums[0].Name != "Dawn" || stats.TopAlbums[1].Name != "Storm" ||
		stats.TopAlbums[1].Artist != "Volt" {
		t.Fatalf("unexpected album order: %#v", stats.TopAlbums)
	}
	if stats.TopAlbums[2].Name != "Winter" || stats.TopAlbums[3].Name != "Storm" ||
		stats.TopAlbums[3].Artist != "Other" {
		t.Fatalf("unexpected lower albums: %#v", stats.TopAlbums)
	}

	// Genres are grouped case-insensitively and keep the first spelling.
	if stats.UniqueGenres != 3 {
		t.Fatalf("expected 3 unique genres, got %d", stats.UniqueGenres)
	}
	if stats.TopGenres[0].Name != "Rock" || stats.TopGenres[0].Plays != 4 ||
		stats.TopGenres[0].Seconds != 600 {
		t.Fatalf("expected case-insensitive genre grouping, got %#v", stats.TopGenres)
	}
	if stats.TopGenres[1].Name != "Jazz" || stats.TopGenres[1].Plays != 2 ||
		stats.TopGenres[2].Name != "Pop" || stats.TopGenres[2].Plays != 1 {
		t.Fatalf("unexpected genre order: %#v", stats.TopGenres)
	}

	limited := ComputeStatsWithLimit(records, PeriodMonth, ref, 2)
	if len(limited.TopSongs) != 2 || len(limited.TopArtists) != 2 ||
		len(limited.TopAlbums) != 2 || len(limited.TopGenres) != 2 {
		t.Fatalf("expected all top lists limited to 2: songs=%d artists=%d albums=%d genres=%d",
			len(limited.TopSongs), len(limited.TopArtists), len(limited.TopAlbums), len(limited.TopGenres))
	}
	if limited.TopSongs[0].Name != "Alpha" || limited.TopSongs[1].Name != "Beta" {
		t.Fatalf("unexpected limited songs: %#v", limited.TopSongs)
	}
}

func TestComputeStatsDefaultLimit(t *testing.T) {
	ref := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	base := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	records := make([]PlayRecord, 0, 15)
	for i := 0; i < 15; i++ {
		records = append(records, statRecord(
			"song-"+string(rune('a'+i)),
			"Song "+string(rune('a'+i)),
			"Artist",
			"",
			"",
			"",
			"Pop",
			"",
			100+i,
			base.Add(time.Duration(i)*time.Minute),
		))
	}
	stats := ComputeStats(records, PeriodMonth, ref)
	if len(stats.TopSongs) != DefaultTopLimit {
		t.Fatalf("expected default limit %d, got %d", DefaultTopLimit, len(stats.TopSongs))
	}
	// All have 1 play; sorted by seconds descending.
	if stats.TopSongs[0].Seconds != 114 || stats.TopSongs[9].Seconds != 105 {
		t.Fatalf("unexpected limited top songs ordering: %#v", stats.TopSongs)
	}
}

func TestComputeStatsEmptyAndDefaults(t *testing.T) {
	ref := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	stats := ComputeStats(nil, PeriodMonth, ref)
	if stats.Kind != PeriodMonth || stats.Year != 2026 || stats.Month != 6 {
		t.Fatalf("unexpected period: %#v", stats)
	}
	if stats.TotalPlays != 0 || stats.TotalDurationSeconds != 0 || stats.TotalMinutes != 0 ||
		stats.UniqueSongs != 0 || stats.UniqueArtists != 0 || stats.UniqueAlbums != 0 ||
		stats.UniqueGenres != 0 {
		t.Fatalf("expected zero stats: %#v", stats)
	}
	if stats.TopSongs == nil || stats.TopArtists == nil || stats.TopAlbums == nil || stats.TopGenres == nil {
		t.Fatalf("top lists should be non-nil empty slices")
	}
	if len(stats.TopSongs)+len(stats.TopArtists)+len(stats.TopAlbums)+len(stats.TopGenres) != 0 {
		t.Fatalf("expected empty top lists")
	}
	if stats.FavoriteGenre != "" || stats.FavoriteArtist != "" || stats.Personality != "The Explorer" {
		t.Fatalf("unexpected empty highlights: %#v", stats)
	}
	if stats.HasData() {
		t.Fatalf("expected HasData false")
	}

	// Unknown kind falls back to year.
	unknown := ComputeStats(nil, "week", ref)
	if unknown.Kind != PeriodYear || unknown.Month != 0 {
		t.Fatalf("expected year fallback, got %#v", unknown)
	}
}

func TestComputeStatsMissingMetadataAndPersonality(t *testing.T) {
	ref := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	at := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)

	// Blank artist/album/genre are handled gracefully.
	rec := PlayRecord{SongID: "s1", Title: "Untitled", Duration: -10, PlayedAt: at}
	stats := ComputeStats([]PlayRecord{rec}, PeriodMonth, ref)
	if stats.TotalPlays != 1 || stats.TotalDurationSeconds != 0 || stats.TotalMinutes != 0 {
		t.Fatalf("unexpected totals with negative duration: %#v", stats)
	}
	if len(stats.TopSongs) != 1 || stats.TopSongs[0].Artist != UnknownArtist || stats.TopSongs[0].ID != "s1" {
		t.Fatalf("expected UnknownArtist fallback: %#v", stats.TopSongs)
	}
	if len(stats.TopArtists) != 1 || stats.TopArtists[0].Name != UnknownArtist {
		t.Fatalf("expected UnknownArtist artist row: %#v", stats.TopArtists)
	}
	if len(stats.TopAlbums) != 0 || len(stats.TopGenres) != 0 {
		t.Fatalf("expected no albums/genres for blank metadata")
	}
	if stats.UniqueSongs != 1 || stats.UniqueArtists != 1 || stats.UniqueAlbums != 0 || stats.UniqueGenres != 0 {
		t.Fatalf("unexpected uniques: %#v", stats)
	}
	if stats.Personality != "The Explorer" || stats.FavoriteGenre != "" {
		t.Fatalf("expected Explorer personality without genre")
	}

	cases := []struct {
		genre string
		want  string
	}{
		{"Ambient", "The Calm Listener"},
		{"Jazz", "The Easy Rider"},
		{"Rock", "The Groover"},
		{"Electronic", "The Energizer"},
	}
	for _, tc := range cases {
		r := statRecord("x", "X", "A", "", "", "", tc.genre, "", 60, at)
		got := ComputeStats([]PlayRecord{r}, PeriodMonth, ref)
		if got.Personality != tc.want || got.FavoriteGenre != tc.genre {
			t.Fatalf("genre %q: want personality %q, got %q (genre %q)",
				tc.genre, tc.want, got.Personality, got.FavoriteGenre)
		}
	}

	// Empty SongID falls back to title+artist as identity.
	noID := statRecord("", "No ID", "Someone", "", "", "", "", "", 30, at)
	noIDStats := ComputeStats([]PlayRecord{noID}, PeriodMonth, ref)
	if len(noIDStats.TopSongs) != 1 || noIDStats.TopSongs[0].ID != "No ID|Someone" {
		t.Fatalf("unexpected fallback song id: %#v", noIDStats.TopSongs)
	}
}

func TestStoreStatsConvenience(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	ref := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if err := s.Record(statRecord("s1", "One", "Aurora", "ar1", "Dawn", "al1", "Ambient", "c1", 180, ref)); err != nil {
		t.Fatal(err)
	}
	stats := s.Stats(PeriodMonth, ref)
	if stats.TotalPlays != 1 || stats.TopSongs[0].ID != "s1" {
		t.Fatalf("unexpected store stats: %#v", stats)
	}
	limited := s.StatsWithLimit(PeriodMonth, ref, 1)
	if len(limited.TopSongs) != 1 {
		t.Fatalf("unexpected limited store stats: %#v", limited)
	}
}

func TestComputeStatsUsesPlayedSecondsWithLegacyFallback(t *testing.T) {
	ref := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	at := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)
	newRec := statRecord("s1", "New", "Aurora", "ar1", "Dawn", "al1", "Rock", "", 300, at)
	newRec.PlayedSeconds = 70
	legacy := statRecord("s2", "Legacy", "Volt", "ar2", "Storm", "al2", "Pop", "", 180, at.Add(time.Minute))
	records := []PlayRecord{newRec, legacy}

	stats := ComputeStats(records, PeriodMonth, ref)
	if stats.TotalPlays != 2 || stats.TotalDurationSeconds != 250 || stats.TotalMinutes != 4 {
		t.Fatalf("unexpected totals: plays=%d sec=%d min=%d",
			stats.TotalPlays, stats.TotalDurationSeconds, stats.TotalMinutes)
	}
	if len(stats.TopSongs) != 2 {
		t.Fatalf("expected 2 top songs, got %#v", stats.TopSongs)
	}
	if stats.TopSongs[0].ID != "s2" || stats.TopSongs[0].Seconds != 180 {
		t.Fatalf("legacy record should keep using Duration: %#v", stats.TopSongs[0])
	}
	if stats.TopSongs[1].ID != "s1" || stats.TopSongs[1].Plays != 1 || stats.TopSongs[1].Seconds != 70 {
		t.Fatalf("new record should use PlayedSeconds: %#v", stats.TopSongs[1])
	}
	if stats.TopArtists[0].ID != "ar2" || stats.TopArtists[0].Seconds != 180 ||
		stats.TopArtists[1].ID != "ar1" || stats.TopArtists[1].Seconds != 70 {
		t.Fatalf("artist seconds should reflect listened time: %#v", stats.TopArtists)
	}
}

func TestLegacyHistoryJSONWithoutPlayedSecondsStillCountsDuration(t *testing.T) {
	dir := t.TempDir()
	playedAt := time.Date(2026, 6, 5, 0, 0, 0, 0, time.UTC)
	raw := []byte(`[{"song_id":"old","title":"Old","artist":"Artist","duration":240,"played_at":"2026-06-05T00:00:00Z"}]`)
	if err := os.WriteFile(filepath.Join(dir, FileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	recs := s.Records()
	if len(recs) != 1 || recs[0].PlayedSeconds != 0 || !recs[0].PlayedAt.Equal(playedAt) {
		t.Fatalf("unexpected legacy record: %#v", recs)
	}
	stats := s.Stats(PeriodYear, playedAt)
	if stats.TotalPlays != 1 || stats.TotalDurationSeconds != 240 || stats.TotalMinutes != 4 {
		t.Fatalf("legacy stats mismatch: %+v", stats)
	}
}
