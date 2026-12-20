package history

import (
	"sort"
	"strings"
	"time"
)

const (
	// PeriodMonth selects a single calendar month in the reference's location.
	PeriodMonth = "month"
	// PeriodYear selects a single calendar year in the reference's location.
	PeriodYear = "year"
	// DefaultTopLimit is the default size of each Top* list.
	DefaultTopLimit = 10
)

// TopSong is a ranked song in listening stats.
type TopSong struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	ArtistID string `json:"artist_id,omitempty"`
	CoverArt string `json:"cover_art,omitempty"`
	Plays    int    `json:"plays"`
	Seconds  int    `json:"seconds"`
}

// TopArtist is a ranked artist in listening stats.
type TopArtist struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	CoverArt string `json:"cover_art,omitempty"`
	Plays    int    `json:"plays"`
	Seconds  int    `json:"seconds"`
}

// TopAlbum is a ranked album in listening stats.
type TopAlbum struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	ArtistID string `json:"artist_id,omitempty"`
	CoverArt string `json:"cover_art,omitempty"`
	Plays    int    `json:"plays"`
	Seconds  int    `json:"seconds"`
}

// TopGenre is a ranked genre in listening stats.
type TopGenre struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Plays   int    `json:"plays"`
	Seconds int    `json:"seconds"`
}

// Stats is the aggregate listening report for a month or a year.
type Stats struct {
	Kind                 string      `json:"kind"`
	Year                 int         `json:"year"`
	Month                int         `json:"month,omitempty"`
	TotalPlays           int         `json:"total_plays"`
	TotalDurationSeconds int         `json:"total_duration_seconds"`
	TotalMinutes         int         `json:"total_minutes"`
	UniqueSongs          int         `json:"unique_songs"`
	UniqueArtists        int         `json:"unique_artists"`
	UniqueAlbums         int         `json:"unique_albums"`
	UniqueGenres         int         `json:"unique_genres"`
	TopSongs             []TopSong   `json:"top_songs"`
	TopArtists           []TopArtist `json:"top_artists"`
	TopAlbums            []TopAlbum  `json:"top_albums"`
	TopGenres            []TopGenre  `json:"top_genres"`
	FavoriteGenre        string      `json:"favorite_genre,omitempty"`
	FavoriteArtist       string      `json:"favorite_artist,omitempty"`
	Personality          string      `json:"personality,omitempty"`
}

// HasData reports whether any plays fell inside the period.
func (s Stats) HasData() bool { return s.TotalPlays > 0 }

type aggregate struct {
	id       string
	name     string
	artist   string
	artistID string
	coverArt string
	plays    int
	seconds  int
}

// recordSeconds returns the time this play contributed to listening stats.
// New records store the actually listened seconds; legacy records without
// PlayedSeconds keep using the full track Duration.
func recordSeconds(rec PlayRecord) int {
	if rec.PlayedSeconds > 0 {
		return rec.PlayedSeconds
	}
	if rec.Duration > 0 {
		return rec.Duration
	}
	return 0
}

func addAggregate(m map[string]*aggregate, key string, rec PlayRecord, id, name, artist, artistID string) {
	a := m[key]
	if a == nil {
		a = &aggregate{
			id:       id,
			name:     name,
			artist:   artist,
			artistID: artistID,
			coverArt: rec.CoverArt,
		}
		m[key] = a
	} else if a.coverArt == "" && rec.CoverArt != "" {
		a.coverArt = rec.CoverArt
	}
	a.plays++
	a.seconds += recordSeconds(rec)
}

// ComputeStats aggregates records for the month or year containing ref,
// using the calendar and time zone of ref (usually time.Local). Unknown kinds
// fall back to PeriodYear.
func ComputeStats(records []PlayRecord, kind string, ref time.Time) Stats {
	return ComputeStatsWithLimit(records, kind, ref, DefaultTopLimit)
}

// ComputeStatsWithLimit is ComputeStats with a custom maximum length for each
// Top* list. A non-positive limit uses DefaultTopLimit.
func ComputeStatsWithLimit(records []PlayRecord, kind string, ref time.Time, limit int) Stats {
	if limit <= 0 {
		limit = DefaultTopLimit
	}
	loc := ref.Location()
	if loc == nil {
		loc = time.Local
	}
	refLocal := ref.In(loc)
	year, month, _ := refLocal.Date()

	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != PeriodMonth {
		kind = PeriodYear
	}

	stats := Stats{
		Kind:        kind,
		Year:        year,
		TotalPlays:  0,
		TopSongs:    make([]TopSong, 0),
		TopArtists:  make([]TopArtist, 0),
		TopAlbums:   make([]TopAlbum, 0),
		TopGenres:   make([]TopGenre, 0),
		Personality: "The Explorer",
	}
	if kind == PeriodMonth {
		stats.Month = int(month)
	}

	songs := make(map[string]*aggregate)
	artists := make(map[string]*aggregate)
	albums := make(map[string]*aggregate)
	genres := make(map[string]*aggregate)

	for _, rec := range records {
		lt := rec.PlayedAt.In(loc)
		ry, rm, _ := lt.Date()
		if ry != year {
			continue
		}
		if kind == PeriodMonth && rm != month {
			continue
		}

		stats.TotalPlays++
		stats.TotalDurationSeconds += recordSeconds(rec)

		artistName := strings.TrimSpace(rec.Artist)
		if artistName == "" {
			artistName = UnknownArtist
		}

		// Songs (group by song id, falling back to title+artist).
		songKey := ""
		songID := strings.TrimSpace(rec.SongID)
		if songID != "" {
			songKey = "id:" + songID
		} else {
			songID = strings.TrimSpace(rec.Title) + "|" + artistName
			songKey = "name:" + songID
		}
		addAggregate(songs, songKey, rec, songID, strings.TrimSpace(rec.Title), artistName, strings.TrimSpace(rec.ArtistID))

		// Artists (group by artist id when available, else name).
		artistKey := "name:" + artistName
		artistID := strings.TrimSpace(rec.ArtistID)
		if artistID != "" {
			artistKey = "id:" + artistID
		} else {
			artistID = artistName
		}
		addAggregate(artists, artistKey, rec, artistID, artistName, "", "")

		// Albums (skip records without an album).
		albumName := strings.TrimSpace(rec.Album)
		if albumName != "" {
			albumKey := "name:" + albumName + "\x00" + artistName
			albumID := strings.TrimSpace(rec.AlbumID)
			if albumID != "" {
				albumKey = "id:" + albumID
			} else {
				albumID = albumName + "|" + artistName
			}
			addAggregate(albums, albumKey, rec, albumID, albumName, artistName, strings.TrimSpace(rec.ArtistID))
		}

		// Genres (case-insensitive grouping, display the first spelling).
		genreName := strings.TrimSpace(rec.Genre)
		if genreName != "" {
			genreKey := "name:" + strings.ToLower(genreName)
			addAggregate(genres, genreKey, rec, genreName, genreName, "", "")
		}
	}

	stats.TotalMinutes = stats.TotalDurationSeconds / 60
	stats.UniqueSongs = len(songs)
	stats.UniqueArtists = len(artists)
	stats.UniqueAlbums = len(albums)
	stats.UniqueGenres = len(genres)

	for _, a := range sortedAggregates(songs) {
		if len(stats.TopSongs) >= limit {
			break
		}
		stats.TopSongs = append(stats.TopSongs, TopSong{
			ID:       a.id,
			Name:     a.name,
			Artist:   a.artist,
			ArtistID: a.artistID,
			CoverArt: a.coverArt,
			Plays:    a.plays,
			Seconds:  a.seconds,
		})
	}
	for _, a := range sortedAggregates(artists) {
		if len(stats.TopArtists) >= limit {
			break
		}
		stats.TopArtists = append(stats.TopArtists, TopArtist{
			ID:       a.id,
			Name:     a.name,
			CoverArt: a.coverArt,
			Plays:    a.plays,
			Seconds:  a.seconds,
		})
	}
	for _, a := range sortedAggregates(albums) {
		if len(stats.TopAlbums) >= limit {
			break
		}
		stats.TopAlbums = append(stats.TopAlbums, TopAlbum{
			ID:       a.id,
			Name:     a.name,
			Artist:   a.artist,
			ArtistID: a.artistID,
			CoverArt: a.coverArt,
			Plays:    a.plays,
			Seconds:  a.seconds,
		})
	}
	for _, a := range sortedAggregates(genres) {
		if len(stats.TopGenres) >= limit {
			break
		}
		stats.TopGenres = append(stats.TopGenres, TopGenre{
			ID:      a.id,
			Name:    a.name,
			Plays:   a.plays,
			Seconds: a.seconds,
		})
	}

	if len(stats.TopGenres) > 0 {
		stats.FavoriteGenre = stats.TopGenres[0].Name
		stats.Personality = personalityForGenre(stats.FavoriteGenre)
	}
	if len(stats.TopArtists) > 0 {
		stats.FavoriteArtist = stats.TopArtists[0].Name
	}
	return stats
}

func sortedAggregates(m map[string]*aggregate) []*aggregate {
	out := make([]*aggregate, 0, len(m))
	for _, a := range m {
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.plays != b.plays {
			return a.plays > b.plays
		}
		if a.seconds != b.seconds {
			return a.seconds > b.seconds
		}
		an, bn := strings.ToLower(a.name), strings.ToLower(b.name)
		if an != bn {
			return an < bn
		}
		if a.artist != b.artist {
			return strings.ToLower(a.artist) < strings.ToLower(b.artist)
		}
		return a.id < b.id
	})
	return out
}

func personalityForGenre(genre string) string {
	if strings.TrimSpace(genre) == "" {
		return "The Explorer"
	}
	energy := genreEnergy(genre)
	switch {
	case energy < 0.3:
		return "The Calm Listener"
	case energy < 0.55:
		return "The Easy Rider"
	case energy < 0.75:
		return "The Groover"
	default:
		return "The Energizer"
	}
}

var genreEnergyTerms = []struct {
	term  string
	value float64
}{
	{"ambient", 0.15},
	{"classical", 0.18},
	{"piano", 0.2},
	{"acoustic", 0.22},
	{"folk", 0.25},
	{"ballad", 0.22},
	{"lo-fi", 0.24},
	{"lofi", 0.24},
	{"chill", 0.25},
	{"sleep", 0.15},
	{"meditation", 0.12},
	{"new age", 0.15},
	{"soundtrack", 0.3},
	{"jazz", 0.32},
	{"blues", 0.35},
	{"country", 0.32},
	{"soul", 0.38},
	{"r&b", 0.42},
	{"rnb", 0.42},
	{"indie", 0.48},
	{"pop", 0.52},
	{"rock", 0.65},
	{"funk", 0.68},
	{"disco", 0.72},
	{"hip-hop", 0.78},
	{"hip hop", 0.78},
	{"rap", 0.78},
	{"trap", 0.76},
	{"electronic", 0.8},
	{"electronica", 0.8},
	{"house", 0.85},
	{"techno", 0.88},
	{"trance", 0.85},
	{"edm", 0.9},
	{"dance", 0.85},
	{"metal", 0.92},
	{"punk", 0.9},
	{"hardcore", 0.95},
	{"dubstep", 0.88},
	{"drum and bass", 0.9},
	{"dnb", 0.9},
}

func genreEnergy(genre string) float64 {
	g := strings.ToLower(genre)
	sum := 0.0
	count := 0
	for _, t := range genreEnergyTerms {
		if strings.Contains(g, t.term) {
			sum += t.value
			count++
		}
	}
	if count == 0 {
		return 0.5
	}
	return sum / float64(count)
}
