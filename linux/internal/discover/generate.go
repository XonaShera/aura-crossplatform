package discover

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"
	"strings"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// Generator is a stateless mix generator. It exists for callers that prefer a
// struct/DI style; Generate does the same thing as a package function.
type Generator struct{}

// NewGenerator returns a ready-to-use Generator.
func NewGenerator() *Generator { return &Generator{} }

// Generate builds the mixes for input according to input.Preferences.
func (g *Generator) Generate(input Input) []Mix { return Generate(input) }

// Snapshot builds mixes and wraps them with generation metadata for UI state.
func (g *Generator) Snapshot(input Input) Snapshot { return GenerateSnapshot(input) }

// GenerateSnapshot returns input.Now/Seed together with Generate(input).
func GenerateSnapshot(input Input) Snapshot {
	return Snapshot{
		GeneratedAt: input.Now,
		Seed:        input.Seed,
		Mixes:       Generate(input),
	}
}

// MixByID finds a mix by its stable ID, for UI selection after Snapshot.Mixes.
func MixByID(mixes []Mix, id string) (Mix, bool) {
	for _, mix := range mixes {
		if mix.ID == id {
			return mix, true
		}
	}
	return Mix{}, false
}

// FilterByKind returns all mixes of the requested kind in their original order.
func FilterByKind(mixes []Mix, kind MixKind) []Mix {
	var out []Mix
	for _, mix := range mixes {
		if mix.Kind == kind {
			out = append(out, mix)
		}
	}
	return out
}

type songEntry struct {
	song subsonic.Song
	key  string
}

type albumSets struct {
	newest   map[string]struct{}
	recent   map[string]struct{}
	frequent map[string]struct{}
}

func (a albumSets) has(set map[string]struct{}, albumID string) bool {
	if albumID == "" || len(set) == 0 {
		return false
	}
	_, ok := set[albumID]
	return ok
}

func albumIDSet(albums []subsonic.Album) map[string]struct{} {
	if len(albums) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(albums))
	for _, album := range albums {
		if id := strings.TrimSpace(album.ID); id != "" {
			set[id] = struct{}{}
		}
	}
	return set
}

func songKey(song subsonic.Song) string {
	if id := strings.TrimSpace(song.ID); id != "" {
		return "id:" + id
	}
	return "meta:" + strings.ToLower(strings.TrimSpace(song.Artist)) + "\x00" +
		strings.ToLower(strings.TrimSpace(song.Album)) + "\x00" +
		strings.ToLower(strings.TrimSpace(song.Title)) + "\x00" +
		strings.TrimSpace(song.Path)
}

// hashUnit returns a deterministic float in [0, 1) from the supplied parts.
// SHA-256 keeps it independent of process/global random state and stable across
// Go versions and platforms.
func hashUnit(parts ...string) float64 {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte(part))
	}
	sum := h.Sum(nil)
	value := binary.BigEndian.Uint64(sum[:8]) >> 11
	return float64(value) / float64(uint64(1)<<53)
}

func normalizedSeed(seed string) string {
	if trimmed := strings.TrimSpace(seed); trimmed != "" {
		return trimmed
	}
	return "aura"
}

// Generate builds the personal mixes deterministically from input. Output
// order is stable: time, mood, genre, discovery, retrospective. Mixtures with no
// eligible songs are omitted; an empty library yields no mixes, never a panic.
func Generate(input Input) []Mix {
	prefs := input.Preferences.Normalize()
	seed := normalizedSeed(input.Seed)
	albums := albumSets{
		newest:   albumIDSet(input.NewestAlbums),
		recent:   albumIDSet(input.RecentAlbums),
		frequent: albumIDSet(input.FrequentAlbums),
	}

	// Dedupe input songs by ID (or metadata fallback) and drop excluded genres
	// up front so no mix can ever play a song from an excluded genre.
	seen := make(map[string]struct{}, len(input.Songs))
	entries := make([]songEntry, 0, len(input.Songs))
	for _, song := range input.Songs {
		key := songKey(song)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if IsExcludedGenre(song.Genre, prefs.ExcludedGenres) {
			continue
		}
		entries = append(entries, songEntry{song: song, key: key})
	}
	if len(entries) == 0 {
		return nil
	}

	var mixes []Mix

	if prefs.EnabledTime {
		bucket := timeBucketFor(input.Now.Hour())
		if mix, ok := buildTimeMix(bucket, entries, seed, prefs.Size); ok {
			mixes = append(mixes, mix)
		}
	}

	if prefs.EnabledMood {
		disabledMoods := make(map[string]struct{}, len(prefs.DisabledMoods))
		for _, raw := range prefs.DisabledMoods {
			disabledMoods[strings.ToLower(strings.TrimSpace(raw))] = struct{}{}
		}
		for _, mood := range moods {
			if _, disabled := disabledMoods[mood.raw]; disabled {
				continue
			}
			if mix, ok := buildMoodMix(mood, entries, seed, prefs.Size); ok {
				mixes = append(mixes, mix)
			}
		}
	}

	if prefs.EnabledGenre {
		mixes = append(mixes, buildGenreMixes(entries, prefs, seed)...)
	}

	if prefs.EnabledDiscovery {
		if mix, ok := buildDiscoveryMix(entries, seed, prefs.Size, albums); ok {
			mixes = append(mixes, mix)
		}
	}

	if mix, ok := buildRetrospectiveMix(entries, seed, prefs.Size, albums); ok {
		mixes = append(mixes, mix)
	}

	if len(mixes) == 0 {
		return nil
	}
	return mixes
}

// --- Time of day ---

type timeBucketSpec struct {
	key      string
	title    string
	subtitle string
	band     [2]float64
}

func timeBucketFor(hour int) timeBucketSpec {
	switch {
	case hour >= 5 && hour < 12:
		return timeBucketSpec{
			key: "morning", title: "Morning Mix",
			subtitle: "An easy start to your day", band: [2]float64{0.30, 0.70},
		}
	case hour >= 12 && hour < 17:
		return timeBucketSpec{
			key: "afternoon", title: "Afternoon Mix",
			subtitle: "Keep the momentum going", band: [2]float64{0.55, 1.0},
		}
	case hour >= 17 && hour < 22:
		return timeBucketSpec{
			key: "evening", title: "Evening Mix",
			subtitle: "Wind down your evening", band: [2]float64{0.20, 0.60},
		}
	default:
		return timeBucketSpec{
			key: "night", title: "Late Night Mix",
			subtitle: "Mellow songs for late hours", band: [2]float64{0.0, 0.40},
		}
	}
}

// CurrentTimeBucket returns the daypart key ("morning", "afternoon", "evening",
// "night") for a time, exposed for UI grouping/tests.
func CurrentTimeBucket(now time.Time) string {
	return timeBucketFor(now.Hour()).key
}

func buildTimeMix(bucket timeBucketSpec, entries []songEntry, seed string, limit int) (Mix, bool) {
	mixID := "time_" + bucket.key
	scored := make([]rankedEntry, 0, len(entries))
	for _, entry := range entries {
		energy := EnergyScore(entry.song)
		score := energyFit(bucket.band, energy) + affinityBonus(entry.song) +
			hashUnit(seed, mixID, "pick", entry.key)*0.35
		scored = append(scored, rankedEntry{
			entry: entry,
			score: score,
			hash:  hashUnit(seed, mixID, "tie", entry.key),
		})
	}
	songs := pickRanked(scored, limit, true)
	if len(songs) == 0 {
		return Mix{}, false
	}
	return newMix(mixID, KindTime, bucket.title, bucket.subtitle, "Time of Day", bucket.key, songs), true
}

func energyFit(band [2]float64, energy float64) float64 {
	if energy >= band[0] && energy <= band[1] {
		return 2.0
	}
	var distance float64
	if energy < band[0] {
		distance = band[0] - energy
	} else {
		distance = energy - band[1]
	}
	if distance > 1 {
		distance = 1
	}
	return 1.5 * (1 - distance)
}

// affinityBonus is a small nudge toward songs the listener already likes,
// without overriding the energy/genre fit or the seeded ordering.
func affinityBonus(song subsonic.Song) float64 {
	bonus := 0.0
	if strings.TrimSpace(song.Starred) != "" {
		bonus += 0.05
	}
	if song.UserRating > 0 {
		rating := song.UserRating
		if rating > 5 {
			rating = 5
		}
		bonus += float64(rating) * 0.006
	}
	plays := song.PlayCount
	if plays > 10 {
		plays = 10
	}
	if plays > 0 {
		bonus += float64(plays) * 0.002
	}
	return bonus
}

// --- Moods ---

type moodSpec struct {
	raw      string
	title    string
	subtitle string
	band     [2]float64
	genres   []string
}

var moods = []moodSpec{
	{
		raw: "chill", title: "Chill Mix", subtitle: "Calm, laid-back songs",
		band:   [2]float64{0.0, 0.35},
		genres: []string{"Acoustic", "Chill", "Ambient", "Jazz", "Lo-Fi", "Soul", "Folk"},
	},
	{
		raw: "focus", title: "Focus Mix", subtitle: "Steady songs to concentrate",
		band:   [2]float64{0.15, 0.45},
		genres: []string{"Classical", "Ambient", "Piano", "Lo-Fi", "Electronic", "Instrumental"},
	},
	{
		raw: "feel_good", title: "Feel Good Mix", subtitle: "Upbeat songs to lift your mood",
		band:   [2]float64{0.45, 0.72},
		genres: []string{"Pop", "Indie", "Funk", "Disco", "Soul", "Reggae"},
	},
	{
		raw: "energy", title: "Energy Mix", subtitle: "High-energy songs to get moving",
		band:   [2]float64{0.70, 1.0},
		genres: []string{"Dance", "House", "Hip-Hop", "Electro", "Rock", "Techno"},
	},
}

func moodGenreMatch(songGenre string, genreKeywords []string) bool {
	if strings.TrimSpace(songGenre) == "" {
		return false
	}
	for _, keyword := range genreKeywords {
		if containsPhrase(songGenre, keyword) {
			return true
		}
	}
	return false
}

func buildMoodMix(mood moodSpec, entries []songEntry, seed string, limit int) (Mix, bool) {
	mixID := "mood_" + mood.raw
	scored := make([]rankedEntry, 0, len(entries))
	for _, entry := range entries {
		score := energyFit(mood.band, EnergyScore(entry.song)) + affinityBonus(entry.song)
		if moodGenreMatch(entry.song.Genre, mood.genres) {
			score += 0.45
		}
		score += hashUnit(seed, mixID, "pick", entry.key) * 0.35
		scored = append(scored, rankedEntry{
			entry: entry,
			score: score,
			hash:  hashUnit(seed, mixID, "tie", entry.key),
		})
	}
	songs := pickRanked(scored, limit, true)
	if len(songs) == 0 {
		return Mix{}, false
	}
	return newMix(mixID, KindMood, mood.title, mood.subtitle, "Mood", mood.raw, songs), true
}

// --- Genres ---

type genreStat struct {
	display   string
	spellings map[string]int
	count     int
	plays     int
}

type genreTarget struct {
	key     string
	display string
}

func canonicalGenreDisplay(stat *genreStat) string {
	best := ""
	bestCount := -1
	for spelling, count := range stat.spellings {
		lower := strings.ToLower(spelling)
		if count > bestCount || (count == bestCount && lower < strings.ToLower(best)) {
			best = spelling
			bestCount = count
		}
	}
	return best
}

func buildGenreMixes(entries []songEntry, prefs Preferences, seed string) []Mix {
	stats := make(map[string]*genreStat)
	for _, entry := range entries {
		for _, token := range NormalizeGenres(entry.song.Genre) {
			key := strings.ToLower(token)
			stat := stats[key]
			if stat == nil {
				stat = &genreStat{spellings: make(map[string]int)}
				stats[key] = stat
			}
			stat.spellings[token]++
			stat.count++
			stat.plays += entry.song.PlayCount
		}
	}
	for _, stat := range stats {
		stat.display = canonicalGenreDisplay(stat)
	}

	// Top genres by song count and plays, then honour manual picks even if
	// they are not among the top or have only a handful of songs.
	type autoGenre struct {
		key   string
		stat  *genreStat
		score int
	}
	auto := make([]autoGenre, 0, len(stats))
	for key, stat := range stats {
		auto = append(auto, autoGenre{key: key, stat: stat, score: stat.count + stat.plays})
	}
	sort.Slice(auto, func(i, j int) bool {
		if auto[i].score != auto[j].score {
			return auto[i].score > auto[j].score
		}
		if auto[i].stat.count != auto[j].stat.count {
			return auto[i].stat.count > auto[j].stat.count
		}
		if auto[i].stat.plays != auto[j].stat.plays {
			return auto[i].stat.plays > auto[j].stat.plays
		}
		return auto[i].key < auto[j].key
	})

	const autoGenreLimit = 4
	targets := make([]genreTarget, 0, autoGenreLimit+len(prefs.ManualGenres))
	seenTargets := make(map[string]struct{})
	for i := 0; i < len(auto) && i < autoGenreLimit; i++ {
		key := auto[i].key
		if IsExcludedGenre(key, prefs.ExcludedGenres) {
			continue
		}
		seenTargets[key] = struct{}{}
		targets = append(targets, genreTarget{key: key, display: auto[i].stat.display})
	}
	for _, raw := range prefs.ManualGenres {
		display := strings.TrimSpace(raw)
		if display == "" || IsExcludedGenre(display, prefs.ExcludedGenres) {
			continue
		}
		key := strings.ToLower(display)
		if _, dup := seenTargets[key]; dup {
			continue
		}
		seenTargets[key] = struct{}{}
		if stat := stats[key]; stat != nil {
			display = stat.display
		}
		targets = append(targets, genreTarget{key: key, display: display})
	}

	mixes := make([]Mix, 0, len(targets))
	for _, target := range targets {
		mixID := "genre_" + genreSlug(target.display)
		scored := make([]rankedEntry, 0, len(entries))
		for _, entry := range entries {
			if !songMatchesGenre(entry.song.Genre, target.display) {
				continue
			}
			scored = append(scored, rankedEntry{
				entry: entry,
				score: hashUnit(seed, mixID, "pick", entry.key),
				hash:  hashUnit(seed, mixID, "tie", entry.key),
			})
		}
		songs := pickRanked(scored, prefs.Size, true)
		if len(songs) == 0 {
			continue
		}
		mixes = append(mixes,
			newMix(mixID, KindGenre, target.display+" Mix",
				"Your "+strings.ToLower(target.display)+" favorites",
				"Genre", target.display, songs))
	}
	return mixes
}

// --- Discovery ---

func artistKey(entry songEntry) string {
	song := entry.song
	if id := strings.ToLower(strings.TrimSpace(song.ArtistID)); id != "" {
		return "id:" + id
	}
	if name := strings.ToLower(strings.TrimSpace(song.Artist)); name != "" {
		return "name:" + name
	}
	return "song:" + entry.key
}

func buildDiscoveryMix(entries []songEntry, seed string, limit int, albums albumSets) (Mix, bool) {
	const mixID = "discovery"
	scored := make([]rankedEntry, 0, len(entries))
	unheard := 0
	for _, entry := range entries {
		song := entry.song
		if song.PlayCount == 0 {
			unheard++
		}
		base := float64(song.PlayCount) * 30
		if strings.TrimSpace(song.Starred) != "" {
			base += 40
		}
		if song.UserRating > 0 {
			base += float64(song.UserRating) * 3
		}
		if albums.has(albums.newest, song.AlbumID) || albums.has(albums.recent, song.AlbumID) {
			base -= 8
		}
		// Ascending: least-played, least-starred songs come first.
		score := base + hashUnit(seed, mixID, "pick", entry.key)*8
		scored = append(scored, rankedEntry{
			entry: entry,
			score: score,
			hash:  hashUnit(seed, mixID, "tie", entry.key),
		})
	}
	ranked := sortRanked(scored, false)

	selected := make([]subsonic.Song, 0, limit)
	artistCounts := make(map[string]int)
	for _, item := range ranked {
		if len(selected) >= limit {
			break
		}
		artist := artistKey(item.entry)
		if artistCounts[artist] >= DiscoveryMaxPerArtist {
			continue
		}
		artistCounts[artist]++
		selected = append(selected, item.entry.song)
	}
	if len(selected) == 0 {
		return Mix{}, false
	}
	subtitle := "Fresh songs you haven't played yet"
	if unheard == 0 {
		subtitle = "Songs you know less well"
	}
	return newMix(mixID, KindDiscovery, "New Discoveries", subtitle, "Discovery", "discovery", selected), true
}

// --- Retrospective ---

func buildRetrospectiveMix(entries []songEntry, seed string, limit int, albums albumSets) (Mix, bool) {
	const mixID = "retrospective"
	scored := make([]rankedEntry, 0, len(entries))
	for _, entry := range entries {
		song := entry.song
		base := float64(song.PlayCount) * 12
		if strings.TrimSpace(song.Starred) != "" {
			base += 35
		}
		if song.UserRating > 0 {
			base += float64(song.UserRating) * 5
		}
		if albums.has(albums.frequent, song.AlbumID) {
			base += 6
		}
		// Descending, with just enough seeded jitter to vary ties/ordering
		// without pushing favourites out.
		score := base + hashUnit(seed, mixID, "pick", entry.key)*3
		scored = append(scored, rankedEntry{
			entry: entry,
			score: score,
			hash:  hashUnit(seed, mixID, "tie", entry.key),
		})
	}
	songs := pickRanked(scored, limit, true)
	if len(songs) == 0 {
		return Mix{}, false
	}
	return newMix(mixID, KindRetrospective, "Retrospective Mix",
		"Your most played and favorite songs", "Retrospective", "retrospective", songs), true
}

// --- Shared selection/mix construction ---

type rankedEntry struct {
	entry songEntry
	score float64
	hash  float64
}

func sortRanked(items []rankedEntry, descending bool) []rankedEntry {
	sorted := make([]rankedEntry, len(items))
	copy(sorted, items)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].score != sorted[j].score {
			if descending {
				return sorted[i].score > sorted[j].score
			}
			return sorted[i].score < sorted[j].score
		}
		if sorted[i].hash != sorted[j].hash {
			return sorted[i].hash < sorted[j].hash
		}
		return sorted[i].entry.key < sorted[j].entry.key
	})
	return sorted
}

func pickRanked(scored []rankedEntry, limit int, descending bool) []subsonic.Song {
	if limit <= 0 {
		limit = 50
	}
	sorted := sortRanked(scored, descending)
	if len(sorted) > limit {
		sorted = sorted[:limit]
	}
	songs := make([]subsonic.Song, 0, len(sorted))
	seen := make(map[string]struct{}, len(sorted))
	for _, item := range sorted {
		key := item.entry.key
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		songs = append(songs, item.entry.song)
	}
	return songs
}

func newMix(id string, kind MixKind, title, subtitle, category, templateSeed string, songs []subsonic.Song) Mix {
	mix := Mix{
		ID:           id,
		Kind:         kind,
		Title:        title,
		Subtitle:     subtitle,
		Category:     category,
		TemplateSeed: templateSeed,
		Songs:        songs,
		SongCount:    len(songs),
	}
	seenCovers := make(map[string]struct{}, 4)
	for _, song := range songs {
		mix.DurationSeconds += song.Duration
		if mix.CoverArt == "" && song.CoverArt != "" {
			mix.CoverArt = song.CoverArt
		}
		if song.CoverArt != "" && len(mix.CollageCoverArts) < 4 {
			if _, ok := seenCovers[song.CoverArt]; !ok {
				seenCovers[song.CoverArt] = struct{}{}
				mix.CollageCoverArts = append(mix.CollageCoverArts, song.CoverArt)
			}
		}
	}
	if len(songs) > 0 {
		mix.CoverSongID = songs[0].ID
	}
	mix.Palette = PaletteFor(id)
	mix.Accent = mix.Palette[0]
	return mix
}
