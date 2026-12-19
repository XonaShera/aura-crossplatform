package discover

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func testNow(hour int) time.Time {
	return time.Date(2026, 12, 18, hour, 0, 0, 0, time.UTC)
}

func song(id, title, artist, genre string, plays int) subsonic.Song {
	artistID := "artist-" + strings.ToLower(strings.ReplaceAll(artist, " ", "-"))
	return subsonic.Song{
		ID:         id,
		Title:      title,
		Artist:     artist,
		ArtistID:   artistID,
		Album:      "Album " + id,
		AlbumID:    "album-" + id,
		Genre:      genre,
		Year:       2020,
		Duration:   180,
		CoverArt:   "cover-" + id,
		PlayCount:  plays,
		UserRating: 0,
	}
}

// variedLibrary returns 120 songs across 12 artists, low/mid/high energy
// genres and varied play counts.
func variedLibrary() []subsonic.Song {
	genres := []string{
		"Ambient", "Classical", "Lo-Fi", "Jazz", "Folk", "Metal",
		"Pop", "Rock", "Dance", "Hip-Hop", "House", "Soul",
	}
	songs := make([]subsonic.Song, 0, 120)
	for i := 0; i < 120; i++ {
		genre := genres[i%len(genres)]
		artist := fmt.Sprintf("Artist %02d", i%12)
		s := song(fmt.Sprintf("s%03d", i), fmt.Sprintf("Song %03d", i), artist, genre, i%7)
		if i%11 == 0 {
			s.Starred = "2026-01-01T00:00:00Z"
			s.UserRating = 1 + i%5
		}
		s.Duration = 150 + i%60
		songs = append(songs, s)
	}
	return songs
}

func ids(songs []subsonic.Song) []string {
	out := make([]string, len(songs))
	for i, s := range songs {
		out[i] = s.ID
	}
	return out
}

func mixByKind(t *testing.T, mixes []Mix, kind MixKind) []Mix {
	t.Helper()
	return FilterByKind(mixes, kind)
}

func TestGenerateDeterministic(t *testing.T) {
	input := Input{
		Songs:       variedLibrary(),
		Preferences: DefaultPreferences(),
		Now:         testNow(9),
		Seed:        "server-a",
	}
	first := Generate(input)
	second := Generate(input)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same input produced different output")
	}
	snapA := GenerateSnapshot(Input{Songs: variedLibrary(), Preferences: DefaultPreferences(), Now: testNow(9), Seed: "server-a"})
	snapB := GenerateSnapshot(Input{Songs: variedLibrary(), Preferences: DefaultPreferences(), Now: testNow(9), Seed: "server-a"})
	if !reflect.DeepEqual(snapA, snapB) {
		t.Fatalf("same input produced different snapshot")
	}
	if !reflect.DeepEqual(first, snapA.Mixes) {
		t.Fatalf("GenerateSnapshot mixes differ from Generate")
	}
}

func TestGenerateOrderKindsAndMoodCount(t *testing.T) {
	mixes := Generate(Input{
		Songs:       variedLibrary(),
		Preferences: DefaultPreferences(),
		Now:         testNow(14),
		Seed:        "server-a",
	})
	if len(mixes) == 0 {
		t.Fatal("expected mixes")
	}
	firstIndex := map[MixKind]int{}
	lastIndex := map[MixKind]int{}
	seenIDs := map[string]bool{}
	for i, mix := range mixes {
		if seenIDs[mix.ID] {
			t.Fatalf("duplicate mix ID %q", mix.ID)
		}
		seenIDs[mix.ID] = true
		if _, ok := firstIndex[mix.Kind]; !ok {
			firstIndex[mix.Kind] = i
		}
		lastIndex[mix.Kind] = i
		if mix.Title == "" || mix.Subtitle == "" || mix.Category == "" {
			t.Fatalf("mix %q missing display text", mix.ID)
		}
		found, ok := MixByID(mixes, mix.ID)
		if !ok || !reflect.DeepEqual(found, mix) {
			t.Fatalf("MixByID failed for %q", mix.ID)
		}
	}
	order := []MixKind{KindTime, KindMood, KindGenre, KindDiscovery, KindRetrospective}
	for i := 1; i < len(order); i++ {
		prev, cur := order[i-1], order[i]
		if _, ok := firstIndex[cur]; !ok {
			t.Fatalf("missing kind %q", cur)
		}
		if lastIndex[prev] >= firstIndex[cur] {
			t.Fatalf("kind %q should come before %q", prev, cur)
		}
	}
	if got := len(mixByKind(t, mixes, KindTime)); got != 1 {
		t.Fatalf("time mixes = %d, want 1", got)
	}
	if got := len(mixByKind(t, mixes, KindMood)); got != 4 {
		t.Fatalf("mood mixes = %d, want 4", got)
	}
	if got := len(mixByKind(t, mixes, KindDiscovery)); got != 1 {
		t.Fatalf("discovery mixes = %d, want 1", got)
	}
	if got := len(mixByKind(t, mixes, KindRetrospective)); got != 1 {
		t.Fatalf("retrospective mixes = %d, want 1", got)
	}
}

func TestSeedChangesOrderSelection(t *testing.T) {
	songs := variedLibrary()
	prefs := DefaultPreferences()
	prefs.Size = 25
	a := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "seed-a"})
	b := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "seed-b"})
	timeA := mixByKind(t, a, KindTime)[0]
	timeB := mixByKind(t, b, KindTime)[0]
	if reflect.DeepEqual(ids(timeA.Songs), ids(timeB.Songs)) {
		t.Fatalf("different seeds produced the same time mix songs")
	}
	// Mix IDs stay stable across seeds.
	idsA := make([]string, len(a))
	idsB := make([]string, len(b))
	for i := range a {
		idsA[i] = a[i].ID
		idsB[i] = b[i].ID
	}
	if !reflect.DeepEqual(idsA, idsB) {
		t.Fatalf("mix IDs changed with seed: %v vs %v", idsA, idsB)
	}
}

func TestTimeOfDayChangesMix(t *testing.T) {
	songs := variedLibrary()
	prefs := DefaultPreferences()
	prefs.Size = 25
	morning := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "server"})
	evening := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(19), Seed: "server"})
	night := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(23), Seed: "server"})

	mMix := mixByKind(t, morning, KindTime)[0]
	eMix := mixByKind(t, evening, KindTime)[0]
	nMix := mixByKind(t, night, KindTime)[0]
	if mMix.ID != "time_morning" || eMix.ID != "time_evening" || nMix.ID != "time_night" {
		t.Fatalf("unexpected time IDs: %q %q %q", mMix.ID, eMix.ID, nMix.ID)
	}
	if mMix.Title == nMix.Title {
		t.Fatalf("morning and night share title %q", mMix.Title)
	}
	if reflect.DeepEqual(ids(mMix.Songs), ids(nMix.Songs)) {
		t.Fatalf("morning and night mixes have identical songs")
	}
	// Morning should skew more energetic than late night.
	avg := func(songs []subsonic.Song) float64 {
		total := 0.0
		for _, s := range songs {
			total += EnergyScore(s)
		}
		return total / float64(len(songs))
	}
	if avg(mMix.Songs) <= avg(nMix.Songs) {
		t.Fatalf("expected morning avg energy %.3f > night %.3f", avg(mMix.Songs), avg(nMix.Songs))
	}
}

func TestExcludedAndManualGenres(t *testing.T) {
	songs := append(variedLibrary(),
		song("polka-1", "Polka One", "Polka Band", "Polka", 0),
		song("polka-2", "Polka Two", "Polka Band", "Polka", 2),
		song("xmas-1", "Xmas One", "Holiday Crew", "Pop; Christmas", 0),
		song("xmas-2", "Xmas Two", "Holiday Crew", "Christmas", 0),
	)
	prefs := DefaultPreferences()
	prefs.Size = 25
	prefs.ManualGenres = []string{"Polka"}
	prefs.ExcludedGenres = []string{"metal", "ChRiStMaS"}
	mixes := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "server"})

	for _, mix := range mixes {
		for _, s := range mix.Songs {
			if s.ID == "xmas-1" || s.ID == "xmas-2" {
				t.Fatalf("mix %q contains excluded Christmas song %q", mix.ID, s.ID)
			}
			if strings.Contains(strings.ToLower(s.Genre), "metal") {
				t.Fatalf("mix %q contains excluded metal song %q", mix.ID, s.ID)
			}
		}
	}
	if _, ok := MixByID(mixes, "genre_metal"); ok {
		t.Fatalf("excluded genre mix should not exist")
	}
	polka, ok := MixByID(mixes, "genre_polka")
	if !ok {
		t.Fatalf("manual genre mix genre_polka missing; got %v", mixIDs(mixes))
	}
	if polka.Kind != KindGenre || len(polka.Songs) != 2 {
		t.Fatalf("polka mix = kind %q, %d songs; want genre, 2", polka.Kind, len(polka.Songs))
	}
	// Manual genre listed in ExcludedGenres must not produce a mix.
	prefs2 := DefaultPreferences()
	prefs2.ManualGenres = []string{"Polka"}
	prefs2.ExcludedGenres = []string{"polka"}
	mixes2 := Generate(Input{Songs: songs, Preferences: prefs2, Now: testNow(9), Seed: "server"})
	if _, ok := MixByID(mixes2, "genre_polka"); ok {
		t.Fatalf("excluded manual genre produced a mix")
	}
	for _, mix := range mixes2 {
		for _, s := range mix.Songs {
			if strings.EqualFold(s.Genre, "Polka") {
				t.Fatalf("mix %q contains excluded polka song %q", mix.ID, s.ID)
			}
		}
	}
}

func mixIDs(mixes []Mix) []string {
	out := make([]string, len(mixes))
	for i, m := range mixes {
		out[i] = m.ID
	}
	return out
}

func TestSizeClamp(t *testing.T) {
	songs := make([]subsonic.Song, 0, 150)
	for i := 0; i < 150; i++ {
		songs = append(songs, song(fmt.Sprintf("sz%03d", i), fmt.Sprintf("Song %03d", i),
			fmt.Sprintf("Artist %02d", i%15), []string{"Rock", "Jazz", "Dance"}[i%3], i%4))
	}
	cases := []struct {
		size int
		want int
	}{
		{25, 25}, {50, 50}, {100, 100},
		{1, 25}, {24, 25}, {101, 100}, {999, 100}, {0, 50},
	}
	for _, tc := range cases {
		prefs := DefaultPreferences()
		prefs.Size = tc.size
		mixes := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "s"})
		timeMix := mixByKind(t, mixes, KindTime)[0]
		if len(timeMix.Songs) != tc.want {
			t.Errorf("Size=%d: time mix has %d songs, want %d", tc.size, len(timeMix.Songs), tc.want)
		}
		retro := mixByKind(t, mixes, KindRetrospective)[0]
		if len(retro.Songs) != tc.want {
			t.Errorf("Size=%d: retrospective has %d songs, want %d", tc.size, len(retro.Songs), tc.want)
		}
	}
	// Zero-value Preferences uses defaults (Size 50).
	mixes := Generate(Input{Songs: songs, Now: testNow(9)})
	if len(mixes) == 0 {
		t.Fatal("zero Preferences should use defaults")
	}
	if got := len(mixByKind(t, mixes, KindTime)[0].Songs); got != 50 {
		t.Fatalf("zero Preferences time mix has %d songs, want 50", got)
	}
}

func TestNoDuplicateSongsWithinMix(t *testing.T) {
	songs := variedLibrary()
	dupe := songs[0]
	songs = append(songs, dupe, dupe)
	prefs := DefaultPreferences()
	prefs.Size = 50
	mixes := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "server"})
	for _, mix := range mixes {
		seen := map[string]bool{}
		for _, s := range mix.Songs {
			if seen[s.ID] {
				t.Fatalf("mix %q contains duplicate song %q", mix.ID, s.ID)
			}
			seen[s.ID] = true
		}
	}
	// Also ensure a library with duplicate empty IDs doesn't duplicate songs.
	unnamed := []subsonic.Song{
		{Title: "A", Artist: "X", Genre: "Rock", Duration: 10},
		{Title: "A", Artist: "X", Genre: "Rock", Duration: 10},
	}
	mixes2 := Generate(Input{Songs: unnamed, Preferences: DefaultPreferences(), Now: testNow(9)})
	for _, mix := range mixes2 {
		if len(mix.Songs) > 1 {
			t.Fatalf("mix %q duplicated empty-ID song: %d songs", mix.ID, len(mix.Songs))
		}
	}
}

func TestDiscoveryPrefersUnheardAndLimitsArtists(t *testing.T) {
	var songs []subsonic.Song
	// A prolific artist with many unheard tracks.
	for i := 0; i < 15; i++ {
		songs = append(songs, song(fmt.Sprintf("heavy-%02d", i), fmt.Sprintf("Heavy %d", i), "Heavy Artist", "Rock", 0))
	}
	// Plenty of unheard songs across distinct artists.
	for a := 0; a < 15; a++ {
		artist := fmt.Sprintf("Fresh Artist %02d", a)
		for j := 0; j < 2; j++ {
			id := fmt.Sprintf("fresh-%02d-%d", a, j)
			songs = append(songs, song(id, "Fresh "+id, artist, "Pop", 0))
		}
	}
	// Heavily played songs that should not crowd out unheard ones.
	for a := 0; a < 10; a++ {
		artist := fmt.Sprintf("Played Artist %02d", a)
		for j := 0; j < 2; j++ {
			id := fmt.Sprintf("played-%02d-%d", a, j)
			songs = append(songs, song(id, "Played "+id, artist, "Rock", 100))
		}
	}
	prefs := DefaultPreferences()
	prefs.Size = 25
	mixes := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "discover-seed"})
	discovery := mixByKind(t, mixes, KindDiscovery)[0]
	if len(discovery.Songs) != 25 {
		t.Fatalf("discovery has %d songs, want 25", len(discovery.Songs))
	}
	perArtist := map[string]int{}
	for _, s := range discovery.Songs {
		if s.PlayCount != 0 {
			t.Fatalf("discovery picked played song %q (plays=%d) while unheard songs remain", s.ID, s.PlayCount)
		}
		perArtist[s.Artist]++
	}
	for artist, count := range perArtist {
		if count > DiscoveryMaxPerArtist {
			t.Fatalf("artist %q appears %d times in discovery, max %d", artist, count, DiscoveryMaxPerArtist)
		}
	}
}

func TestDiscoveryFallsBackToLessPlayed(t *testing.T) {
	var songs []subsonic.Song
	for i := 1; i <= 40; i++ {
		artist := fmt.Sprintf("Artist %02d", i)
		songs = append(songs, song(fmt.Sprintf("p%02d", i), fmt.Sprintf("Track %d", i), artist, "Rock", i))
	}
	prefs := DefaultPreferences()
	prefs.Size = 25
	mixes := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "s"})
	discovery := mixByKind(t, mixes, KindDiscovery)[0]
	if len(discovery.Songs) != 25 {
		t.Fatalf("discovery has %d songs, want 25", len(discovery.Songs))
	}
	maxPlay := 0
	for _, s := range discovery.Songs {
		if s.PlayCount > maxPlay {
			maxPlay = s.PlayCount
		}
	}
	if maxPlay > 25 {
		t.Fatalf("discovery fallback included too-played songs, max play count = %d", maxPlay)
	}
}

func TestRetrospectiveFavorites(t *testing.T) {
	var songs []subsonic.Song
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("r%02d", i)
		songs = append(songs, song(id, "Track "+id, fmt.Sprintf("Artist %02d", i), "Pop", 0))
	}
	songs[0].Starred = "2026-01-01T00:00:00Z" // favourite star, never played
	songs[1].Starred = "2026-01-01T00:00:00Z"
	songs[1].PlayCount = 50
	songs[1].UserRating = 5
	songs[2].PlayCount = 100 // frequent, not starred
	songs[2].UserRating = 4
	songs[3].Starred = "2026-01-01T00:00:00Z"
	songs[3].PlayCount = 2

	prefs := DefaultPreferences()
	prefs.Size = 25
	mixes := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "s"})
	retro := mixByKind(t, mixes, KindRetrospective)[0]
	if len(retro.Songs) != 25 {
		t.Fatalf("retrospective has %d songs, want 25", len(retro.Songs))
	}
	for _, id := range []string{"r00", "r01", "r02", "r03"} {
		if !retro.ContainsSong(id) {
			t.Fatalf("retrospective missing favorite %q", id)
		}
	}
}

func TestSmallAndEmptyLibrary(t *testing.T) {
	if mixes := Generate(Input{}); len(mixes) != 0 {
		t.Fatalf("empty input generated %d mixes", len(mixes))
	}
	if mixes := Generate(Input{Songs: []subsonic.Song{}, Preferences: DefaultPreferences(), Now: testNow(9)}); len(mixes) != 0 {
		t.Fatalf("empty library generated %d mixes", len(mixes))
	}

	one := subsonic.Song{ID: "only", Title: "Only Song", Artist: "Solo", Genre: "Pop", Duration: 123, CoverArt: "cover-only"}
	mixes := Generate(Input{Songs: []subsonic.Song{one}, Preferences: DefaultPreferences(), Now: testNow(9), Seed: "s"})
	if len(mixes) == 0 {
		t.Fatal("one-song library should still produce mixes")
	}
	kinds := map[MixKind]bool{}
	for _, mix := range mixes {
		kinds[mix.Kind] = true
		if len(mix.Songs) != 1 || mix.Songs[0].ID != "only" {
			t.Fatalf("mix %q has %d songs, want the single library song", mix.ID, len(mix.Songs))
		}
		if mix.DurationSeconds != 123 {
			t.Fatalf("mix %q duration = %d, want 123", mix.ID, mix.DurationSeconds)
		}
		if mix.CoverSongID != "only" || mix.CoverArt != "cover-only" {
			t.Fatalf("mix %q cover = %q/%q", mix.ID, mix.CoverSongID, mix.CoverArt)
		}
	}
	for _, kind := range []MixKind{KindTime, KindMood, KindGenre, KindDiscovery, KindRetrospective} {
		if !kinds[kind] {
			t.Fatalf("one-song library missing %q mix", kind)
		}
	}

	// Song with no ID, genre, artist or cover: still no panic, cover ID empty.
	anonymous := []subsonic.Song{{Title: "Untitled", Duration: 30}}
	mixes = Generate(Input{Songs: anonymous, Preferences: DefaultPreferences(), Now: testNow(9)})
	if len(mixes) == 0 {
		t.Fatal("anonymous song should still produce mixes")
	}
	for _, mix := range mixes {
		if len(mix.Songs) != 1 {
			t.Fatalf("mix %q has %d anonymous songs", mix.ID, len(mix.Songs))
		}
		if mix.CoverSongID != "" {
			t.Fatalf("mix %q cover song ID = %q, want empty", mix.ID, mix.CoverSongID)
		}
	}
}

func TestPaletteIDsAndCountsStable(t *testing.T) {
	input := Input{Songs: variedLibrary(), Preferences: DefaultPreferences(), Now: testNow(9), Seed: "srv"}
	mixes := Generate(input)
	for _, mix := range mixes {
		if mix.Kind == "" || mix.ID == "" {
			t.Fatalf("mix missing kind/id: %+v", mix)
		}
		if mix.Palette != PaletteFor(mix.ID) {
			t.Fatalf("mix %q palette not derived from ID", mix.ID)
		}
		if mix.Palette != PaletteFor(mix.ID) || PaletteFor("stable-key") != PaletteFor("stable-key") {
			t.Fatalf("palette is not stable")
		}
		if mix.Accent != mix.Palette[0] {
			t.Fatalf("mix %q accent %q != palette[0] %q", mix.ID, mix.Accent, mix.Palette[0])
		}
		for _, color := range mix.Palette {
			if !hexColor.MatchString(color) {
				t.Fatalf("mix %q has invalid palette color %q", mix.ID, color)
			}
		}
		if mix.SongCount != len(mix.Songs) {
			t.Fatalf("mix %q song count %d != %d", mix.ID, mix.SongCount, len(mix.Songs))
		}
		total := 0
		seenCovers := map[string]bool{}
		for _, s := range mix.Songs {
			total += s.Duration
			if s.CoverArt != "" {
				seenCovers[s.CoverArt] = true
			}
		}
		if mix.DurationSeconds != total {
			t.Fatalf("mix %q duration %d != %d", mix.ID, mix.DurationSeconds, total)
		}
		if len(mix.CollageCoverArts) > 4 {
			t.Fatalf("mix %q collage has %d covers", mix.ID, len(mix.CollageCoverArts))
		}
		if len(seenCovers) > 0 && mix.CollageCoverArts[0] != mix.Songs[0].CoverArt {
			t.Fatalf("mix %q collage should start with first song cover", mix.ID)
		}
		if len(mix.Songs) > 0 {
			if mix.CoverSongID != mix.Songs[0].ID {
				t.Fatalf("mix %q cover song ID %q != first song %q", mix.ID, mix.CoverSongID, mix.Songs[0].ID)
			}
		}
	}
	again := Generate(input)
	for i := range mixes {
		if mixes[i].ID != again[i].ID || mixes[i].Palette != again[i].Palette {
			t.Fatalf("mix identity changed between generations")
		}
	}
}

func TestGenreTopAndManualPriority(t *testing.T) {
	var songs []subsonic.Song
	add := func(prefix, genre string, count, plays int) {
		for i := 0; i < count; i++ {
			id := fmt.Sprintf("%s-%02d", prefix, i)
			songs = append(songs, song(id, "T "+id, "Artist "+id, genre, plays))
		}
	}
	add("rock", "Rock", 30, 0)
	add("jazz", "Jazz", 20, 5) // plays push it to the top
	add("pop", "Pop", 10, 0)
	add("folk", "Folk", 5, 0)
	add("polka", "Polka", 2, 0)
	prefs := DefaultPreferences()
	prefs.Size = 25
	prefs.ManualGenres = []string{"Polka", "Rock"} // Rock duplicate must not duplicate mix
	mixes := Generate(Input{Songs: songs, Preferences: prefs, Now: testNow(9), Seed: "s"})
	counts := map[string]int{}
	for _, mix := range mixByKind(t, mixes, KindGenre) {
		counts[mix.ID]++
	}
	for _, id := range []string{"genre_jazz", "genre_rock", "genre_pop", "genre_folk", "genre_polka"} {
		if counts[id] != 1 {
			t.Fatalf("genre mix %q count = %d, want 1 (mixes: %v)", id, counts[id], mixIDs(mixes))
		}
	}
	polka, _ := MixByID(mixes, "genre_polka")
	if len(polka.Songs) != 2 {
		t.Fatalf("polka mix has %d songs, want 2", len(polka.Songs))
	}
	rock, _ := MixByID(mixes, "genre_rock")
	if len(rock.Songs) != 25 {
		t.Fatalf("rock mix has %d songs, want 25", len(rock.Songs))
	}
}

func TestGenreHelpers(t *testing.T) {
	got := NormalizeGenres(" Pop; Christmas, Rock /Pop | Indie ")
	want := []string{"Pop", "Christmas", "Rock", "Indie"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizeGenres = %v, want %v", got, want)
	}
	if NormalizeGenres("  ;; , ") != nil {
		t.Fatal("empty genre should normalize to nil")
	}
	if !IsExcludedGenre("Pop; Christmas", []string{"christmas"}) {
		t.Fatal("multi-genre tag should match excluded token")
	}
	if !IsExcludedGenre("Hip-Hop; Rap", []string{"hip-hop"}) {
		t.Fatal("excluded genre matching should be case-insensitive")
	}
	if IsExcludedGenre("Pop", []string{"rock"}) {
		t.Fatal("unrelated genre should not be excluded")
	}
	if IsExcludedGenre("", []string{"rock"}) {
		t.Fatal("empty genre should not be excluded")
	}
	if IsExcludedGenre("Pop", nil) {
		t.Fatal("nil excluded should exclude nothing")
	}
}

func TestAlbumsAreOptionalEnrichment(t *testing.T) {
	songs := variedLibrary()
	base := Generate(Input{Songs: songs, Preferences: DefaultPreferences(), Now: testNow(9), Seed: "s"})
	withAlbums := Generate(Input{
		Songs:          songs,
		Preferences:    DefaultPreferences(),
		Now:            testNow(9),
		Seed:           "s",
		NewestAlbums:   []subsonic.Album{{ID: "album-s001"}, {ID: "album-s002"}},
		RecentAlbums:   []subsonic.Album{{ID: "album-s003"}},
		FrequentAlbums: []subsonic.Album{{ID: "album-s004"}},
	})
	if len(base) != len(withAlbums) {
		t.Fatalf("album lists changed mix count: %d vs %d", len(base), len(withAlbums))
	}
	if base[0].ID != withAlbums[0].ID || base[0].Title != withAlbums[0].Title {
		t.Fatalf("album lists should not change mix identity")
	}
}

func TestPreferencesNormalizeDoesNotMutateInput(t *testing.T) {
	manual := []string{" Rock ", "rock", "", "Jazz"}
	excluded := []string{"Metal", "metal"}
	p := Preferences{EnabledTime: true, ManualGenres: manual, ExcludedGenres: excluded, Size: 500}
	n := p.Normalize()
	if n.Size != 100 {
		t.Fatalf("normalized size = %d, want 100", n.Size)
	}
	if !reflect.DeepEqual(n.ManualGenres, []string{"Rock", "Jazz"}) {
		t.Fatalf("normalized manual genres = %v", n.ManualGenres)
	}
	if !reflect.DeepEqual(n.ExcludedGenres, []string{"Metal"}) {
		t.Fatalf("normalized excluded genres = %v", n.ExcludedGenres)
	}
	if len(manual) != 4 || manual[0] != " Rock " || len(excluded) != 2 {
		t.Fatalf("Normalize mutated caller slices: %v / %v", manual, excluded)
	}
	d := DefaultPreferences()
	if !d.EnabledTime || !d.EnabledMood || !d.EnabledGenre || !d.EnabledDiscovery || d.Size != 50 {
		t.Fatalf("unexpected defaults: %+v", d)
	}
}

func TestDisabledMoods(t *testing.T) {
	prefs := DefaultPreferences()
	prefs.Size = 25
	prefs.DisabledMoods = []string{" chill ", "CHILL", "Energy", ""}
	mixes := Generate(Input{Songs: variedLibrary(), Preferences: prefs, Now: testNow(9), Seed: "server"})
	var moodIDs []string
	for _, mix := range mixByKind(t, mixes, KindMood) {
		moodIDs = append(moodIDs, mix.ID)
	}
	wantIDs := []string{"mood_focus", "mood_feel_good"}
	if !reflect.DeepEqual(moodIDs, wantIDs) {
		t.Fatalf("mood mixes = %v, want %v", moodIDs, wantIDs)
	}
	if len(mixByKind(t, mixes, KindTime)) != 1 {
		t.Fatal("disabling moods should not remove the time mix")
	}

	prefsAll := DefaultPreferences()
	prefsAll.Size = 25
	prefsAll.DisabledMoods = []string{"chill", "focus", "feel_good", "energy"}
	mixesAll := Generate(Input{Songs: variedLibrary(), Preferences: prefsAll, Now: testNow(9), Seed: "server"})
	if got := mixByKind(t, mixesAll, KindMood); len(got) != 0 {
		t.Fatalf("all moods disabled but got %v", mixIDs(got))
	}

	rawDisabled := []string{" Chill ", "chill", "FEEL_GOOD", ""}
	p := Preferences{EnabledTime: true, DisabledMoods: rawDisabled}
	n := p.Normalize()
	if !reflect.DeepEqual(n.DisabledMoods, []string{"chill", "feel_good"}) {
		t.Fatalf("normalized DisabledMoods = %v", n.DisabledMoods)
	}
	if len(rawDisabled) != 4 || rawDisabled[0] != " Chill " || rawDisabled[2] != "FEEL_GOOD" {
		t.Fatalf("Normalize mutated caller DisabledMoods: %v", rawDisabled)
	}

	zero := Preferences{}.Normalize()
	if !zero.EnabledMood || len(zero.DisabledMoods) != 0 {
		t.Fatalf("zero Preferences should keep all moods enabled: %+v", zero)
	}
}
