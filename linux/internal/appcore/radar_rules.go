package appcore

import (
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// RadarRelease is a new release found in Deezer's public catalogue for an
// artist in the library.
type RadarRelease struct {
	ID       string             `json:"id"`
	Title    string             `json:"title"`
	Artist   subsonic.ArtistRef `json:"artist"`
	Released string             `json:"released"` // yyyy-MM-dd
	Type     string             `json:"type"`     // album, ep, single or compile
	Cover    string             `json:"cover,omitempty"`
	Link     string             `json:"link,omitempty"`
	Credits  []string           `json:"credits,omitempty"`
}

// Byline returns the release's credited artists: "John Summit, The Chainsmokers & Ilsey".
func (r RadarRelease) Byline() string {
	if len(r.Credits) == 0 {
		return r.Artist.Name
	}
	if len(r.Credits) == 1 {
		return r.Credits[0]
	}
	return strings.Join(r.Credits[:len(r.Credits)-1], ", ") + " & " + r.Credits[len(r.Credits)-1]
}

// IsBy reports whether name is one of the release's credited artists.
func (r RadarRelease) IsBy(name string) bool {
	key := radarNameKey(name)
	if key == "" {
		return false
	}
	if len(r.Credits) > 0 {
		for _, credit := range r.Credits {
			if radarNameKey(credit) == key {
				return true
			}
		}
		return false
	}
	return radarNameKey(r.Artist.Name) == key
}

// TypeKey returns the localisable label key for the release type.
func (r RadarRelease) TypeKey() string {
	switch strings.ToLower(strings.TrimSpace(r.Type)) {
	case "single":
		return "Single"
	case "ep":
		return "EP"
	case "compile":
		return "Compilation"
	default:
		return "Album"
	}
}

// HasCover reports whether the release has a usable cover URL. Deezer lists a
// release out today before a picture exists, with an empty or "/cover//" URL.
func (r RadarRelease) HasCover() bool {
	if strings.TrimSpace(r.Cover) == "" {
		return false
	}
	return !strings.Contains(r.Cover, "/cover//")
}

// LargeCover asks Deezer for the larger version of a medium cover.
func (r RadarRelease) LargeCover() string {
	if !r.HasCover() {
		return ""
	}
	return strings.ReplaceAll(r.Cover, "/250x250-", "/1000x1000-")
}

// RadarTrack is one track of a Deezer release, including its short preview.
type RadarTrack struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	Duration      int    `json:"duration,omitempty"`
	Preview       string `json:"preview,omitempty"`
	TrackPosition int    `json:"track_position,omitempty"`
	Rank          int    `json:"rank,omitempty"`
	Artist        string `json:"-"`
}

// UnmarshalJSON reads Deezer's nested track artist object.
func (t *RadarTrack) UnmarshalJSON(data []byte) error {
	type wireTrack struct {
		ID            int    `json:"id"`
		Title         string `json:"title"`
		Duration      int    `json:"duration"`
		Preview       string `json:"preview"`
		TrackPosition int    `json:"track_position"`
		Rank          int    `json:"rank"`
		Artist        *struct {
			Name string `json:"name"`
		} `json:"artist"`
	}
	var wire wireTrack
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*t = RadarTrack{
		ID:            wire.ID,
		Title:         wire.Title,
		Duration:      wire.Duration,
		Preview:       wire.Preview,
		TrackPosition: wire.TrackPosition,
		Rank:          wire.Rank,
	}
	if wire.Artist != nil {
		t.Artist = wire.Artist.Name
	}
	return nil
}

// radarWindowDays is how far back the radar looks for new releases.
const radarWindowDays = 30

// radarArtistLimit, radarPlayedFloor and radarPerArtist mirror the original
// app's rules: follow at most 80 artists, at least 60 from plays, and keep the
// newest 3 releases per artist.
const (
	radarArtistLimit = 80
	radarPlayedFloor = 60
	radarPerArtist   = 3
	radarEarlyDays   = 14
)

func radarWindowRange(now time.Time, days int) (string, string) {
	if days <= 0 {
		days = radarWindowDays
	}
	start := now.AddDate(0, 0, -days)
	return start.Format("2006-01-02"), now.Format("2006-01-02")
}

func radarIsSingleArtist(name string) bool {
	folded := strings.TrimSpace(radarFold(name))
	if folded == "" || strings.Contains(name, "•") || strings.Contains(name, ", ") {
		return false
	}
	switch folded {
	case "various artists", "[unknown artist]", "unknown artist":
		return false
	}
	return true
}

func radarUnfollowedSets(unfollowed []subsonic.ArtistRef) (map[string]bool, map[string]bool) {
	ids := make(map[string]bool, len(unfollowed))
	names := make(map[string]bool, len(unfollowed))
	for _, artist := range unfollowed {
		if id := strings.TrimSpace(artist.ID); id != "" {
			ids[id] = true
		}
		if key := radarNameKey(artist.Name); key != "" {
			names[key] = true
		}
	}
	return ids, names
}

// radarSelectArtists picks the artists to follow: the most-played album artists,
// then favourites, then more of the most-played. Combined credits and "Various
// Artists" are left out because every real artist has a row of their own.
func radarSelectArtists(frequent []subsonic.Album, starred []subsonic.Artist, unfollowed []subsonic.ArtistRef, limit, playedFloor int) []subsonic.ArtistRef {
	if limit <= 0 {
		limit = radarArtistLimit
	}
	if playedFloor <= 0 || playedFloor > limit {
		playedFloor = radarPlayedFloor
		if playedFloor > limit {
			playedFloor = limit
		}
	}
	skipIDs, skipNames := radarUnfollowedSets(unfollowed)
	skipped := func(id, name string) bool {
		if skipIDs[strings.TrimSpace(id)] {
			return true
		}
		key := radarNameKey(name)
		return key != "" && skipNames[key]
	}

	plays := make(map[string]int)
	names := make(map[string]string)
	var order []string
	for _, album := range frequent {
		id := strings.TrimSpace(album.ArtistID)
		name := strings.TrimSpace(album.Artist)
		if id == "" || !radarIsSingleArtist(name) || skipped(id, name) {
			continue
		}
		if _, ok := plays[id]; !ok {
			order = append(order, id)
		}
		plays[id] += album.PlayCount
		names[id] = name
	}
	type orderedArtist struct {
		id    string
		index int
	}
	playedOrder := make([]orderedArtist, len(order))
	for i, id := range order {
		playedOrder[i] = orderedArtist{id: id, index: i}
	}
	sort.SliceStable(playedOrder, func(i, j int) bool {
		a, b := playedOrder[i], playedOrder[j]
		if plays[a.id] != plays[b.id] {
			return plays[a.id] > plays[b.id]
		}
		return a.index < b.index
	})
	played := make([]subsonic.ArtistRef, 0, len(playedOrder))
	for _, item := range playedOrder {
		played = append(played, subsonic.ArtistRef{ID: item.id, Name: names[item.id]})
	}

	take := playedFloor
	if take > len(played) {
		take = len(played)
	}
	picked := append([]subsonic.ArtistRef(nil), played[:take]...)
	seen := make(map[string]bool, len(picked))
	for _, artist := range picked {
		seen[artist.ID] = true
	}
	for _, artist := range starred {
		if len(picked) >= limit {
			break
		}
		id := strings.TrimSpace(artist.ID)
		name := strings.TrimSpace(artist.Name)
		if id == "" || seen[id] || !radarIsSingleArtist(name) || skipped(id, name) {
			continue
		}
		seen[id] = true
		picked = append(picked, subsonic.ArtistRef{ID: id, Name: name})
	}
	if len(played) > take {
		for _, artist := range played[take:] {
			if len(picked) >= limit {
				break
			}
			if seen[artist.ID] {
				continue
			}
			seen[artist.ID] = true
			picked = append(picked, artist)
		}
	}
	if len(picked) > limit {
		picked = picked[:limit]
	}
	return picked
}

// radarIsReissue reports whether the discography has this title out before — or
// the same day, listed first, as with an explicit and a clean copy. A single out
// ahead of the album named after it announces the album; it doesn't make it old.
func radarIsReissue(album radarAlbum, discography []radarAlbum) bool {
	if album.ReleaseDate == "" {
		return false
	}
	for _, other := range discography {
		if other.ID == album.ID || other.ReleaseDate == "" {
			continue
		}
		if !radarSameTitle(other.Title, album.Title) {
			continue
		}
		if other.RecordType != "single" || album.RecordType == "single" {
			if other.ReleaseDate < album.ReleaseDate ||
				(other.ReleaseDate == album.ReleaseDate && other.ID < album.ID) {
				return true
			}
		}
	}
	return false
}

// radarFresh keeps an artist's releases inside the window, newest first, at most
// perArtist, less the re-issues Deezer dates as new.
func radarFresh(albums []radarAlbum, start, end string, perArtist int) []radarAlbum {
	if perArtist <= 0 {
		perArtist = radarPerArtist
	}
	filtered := make([]radarAlbum, 0, len(albums))
	for _, album := range albums {
		if album.ReleaseDate == "" || album.ReleaseDate < start || album.ReleaseDate > end {
			continue
		}
		if radarIsReissue(album, albums) {
			continue
		}
		filtered = append(filtered, album)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].ReleaseDate > filtered[j].ReleaseDate
	})
	if len(filtered) > perArtist {
		filtered = filtered[:perArtist]
	}
	return filtered
}

// radarNewSongs keeps the songs of a release that came to the server with it. A
// song added long before is from an older release of the same name or an earlier
// single — already heard.
func radarNewSongs(songs []subsonic.Song, release RadarRelease, earlyDays int) []subsonic.Song {
	if earlyDays <= 0 {
		earlyDays = radarEarlyDays
	}
	date, err := time.Parse("2006-01-02", strings.TrimSpace(release.Released))
	if err != nil {
		return songs
	}
	cutoff := date.AddDate(0, 0, -earlyDays).Format("2006-01-02")
	out := make([]subsonic.Song, 0, len(songs))
	for _, song := range songs {
		created := strings.TrimSpace(song.Created)
		if created == "" {
			out = append(out, song)
			continue
		}
		if len(created) > 10 {
			created = created[:10]
		}
		if created >= cutoff {
			out = append(out, song)
		}
	}
	return out
}

// radarTrackUnheld returns the release tracks no server song is titled after.
func radarTrackUnheld(tracks []RadarTrack, songs []subsonic.Song) []RadarTrack {
	out := make([]RadarTrack, 0, len(tracks))
	for _, track := range tracks {
		held := false
		for _, song := range songs {
			if radarSameTitle(song.Title, track.Title) {
				held = true
				break
			}
		}
		if !held {
			out = append(out, track)
		}
	}
	return out
}

// radarMatchingSongs finds the artist's song for each title among search hits.
func radarMatchingSongs(titles []string, songs []subsonic.Song, artist string) []subsonic.Song {
	theirs := make([]subsonic.Song, 0, len(songs))
	for _, song := range songs {
		if radarCredits(song.Artist, artist) {
			theirs = append(theirs, song)
		}
	}
	out := make([]subsonic.Song, 0, len(titles))
	for _, title := range titles {
		for _, song := range theirs {
			if radarSameTitle(song.Title, title) {
				out = append(out, song)
				break
			}
		}
	}
	return out
}

func radarFold(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if repl, ok := radarFoldMap[r]; ok {
			b.WriteString(repl)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var radarFoldMap = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'ç': "c", 'ć': "c", 'č': "c",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ě': "e", 'ę': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i", 'ı': "i",
	'ł': "l",
	'ñ': "n", 'ń': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o", 'ő': "o",
	'œ': "oe", 'æ': "ae", 'ß': "ss",
	'ř': "r",
	'ś': "s", 'š': "s", 'ş': "s",
	'ť': "t",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ū': "u", 'ů': "u", 'ű': "u",
	'ý': "y", 'ÿ': "y",
	'ź': "z", 'ż': "z", 'ž': "z",
	'þ': "th", 'ð': "d",
}

// radarPlainWords drops case, accents, punctuation and ligatures, keeping words.
func radarPlainWords(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		} else {
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

var radarFeatMarkers = []string{" feat. ", " feat ", " ft. ", " ft ", " featuring "}

func radarFindFeat(s string) (index, length int) {
	index = -1
	for _, marker := range radarFeatMarkers {
		if i := strings.Index(s, marker); i >= 0 && (index < 0 || i < index) {
			index = i
			length = len(marker)
		}
	}
	return index, length
}

func radarEarliestFeat(s string) int {
	i, _ := radarFindFeat(s)
	return i
}

// radarNormalizedTitle reduces a title to its words: case, accents, ligatures,
// punctuation, featured artists and store " - Single" / " - EP" suffixes don't
// stop a release matching the album on the server.
func radarNormalizedTitle(title string) string {
	s := radarFold(title)
	if i := radarEarliestFeat(s); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	for _, suffix := range []string{" - single", " - ep"} {
		if strings.HasSuffix(s, suffix) {
			s = strings.TrimSpace(strings.TrimSuffix(s, suffix))
		}
	}
	return radarPlainWords(s)
}

func radarNameKey(name string) string {
	return radarPlainWords(radarFold(name))
}

// RadarSameTitle reports whether two release/song titles name the same work
// across case, accents, punctuation and store suffixes.
func RadarSameTitle(a, b string) bool {
	na, nb := radarNormalizedTitle(a), radarNormalizedTitle(b)
	return na != "" && na == nb
}

func radarSameTitle(a, b string) bool { return RadarSameTitle(a, b) }

// radarCreditedNames splits a combined credit into its individual names.
func radarCreditedNames(credit string) []string {
	folded := radarFold(credit)
	// Split featured artists into the main artist and each guest.
	var expanded []string
	rest := folded
	for {
		i, n := radarFindFeat(rest)
		if i < 0 {
			if strings.TrimSpace(rest) != "" {
				expanded = append(expanded, rest)
			}
			break
		}
		if main := strings.TrimSpace(rest[:i]); main != "" {
			expanded = append(expanded, main)
		}
		rest = strings.TrimSpace(rest[i+n:])
	}
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		key := radarNameKey(s)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, s)
	}
	for _, chunk := range expanded {
		add(chunk)
		parts := []string{chunk}
		for _, sep := range []string{",", "•", ";", "/", "&", " + ", " and "} {
			next := make([]string, 0, len(parts)*2)
			for _, part := range parts {
				for _, piece := range strings.Split(part, sep) {
					next = append(next, piece)
				}
			}
			parts = next
		}
		for _, part := range parts {
			add(part)
		}
	}
	return out
}

// radarCredits reports whether a credit names artist — the whole credit or one
// of the artists it runs together. Names are compared whole: "Air" is not in
// "Sinclair" nor in "Air Supply".
func radarCredits(credit, artist string) bool {
	key := radarNameKey(artist)
	if strings.TrimSpace(credit) == "" || key == "" {
		return false
	}
	for _, name := range radarCreditedNames(credit) {
		if radarNameKey(name) == key {
			return true
		}
	}
	return false
}

// RadarPreviewURLValid reports whether raw is a usable HTTP(S) preview address.
func RadarPreviewURLValid(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http"
}

// RadarTrackSong returns the playable song for a release track: the server's
// copy when present, otherwise a thirty-second preview. The second result says
// whether the song is in the library; ok is false when the track cannot play.
func RadarTrackSong(release RadarRelease, track RadarTrack, onServer []subsonic.Song) (song subsonic.Song, inLibrary bool, ok bool) {
	for _, held := range onServer {
		if radarSameTitle(held.Title, track.Title) {
			return held, true, true
		}
	}
	if !RadarPreviewURLValid(track.Preview) {
		return subsonic.Song{}, false, false
	}
	credit := release.Byline()
	if name := strings.TrimSpace(track.Artist); name != "" && !release.IsBy(name) {
		credit = name
	}
	year := 0
	if len(release.Released) >= 4 {
		if t, err := time.Parse("2006", release.Released[:4]); err == nil {
			year = t.Year()
		}
	}
	title := strings.TrimSpace(track.Title)
	if title == "" {
		title = "Track"
	}
	song = subsonic.Song{
		ID:          "deezer-" + strconv.Itoa(track.ID),
		Title:       title,
		Album:       release.Title,
		Artist:      credit,
		ArtistID:    release.Artist.ID,
		Track:       track.TrackPosition,
		Year:        year,
		CoverArt:    release.LargeCover(),
		Duration:    30,
		Suffix:      "mp3",
		ContentType: "audio/mpeg",
		PreviewURL:  strings.TrimSpace(track.Preview),
	}
	return song, false, true
}

// RadarReleaseSongs returns the release's playable songs in track order: the
// server's copies where it has them, previews for the rest.
func RadarReleaseSongs(release RadarRelease, tracks []RadarTrack, onServer []subsonic.Song) []subsonic.Song {
	out := make([]subsonic.Song, 0, len(tracks))
	for _, track := range tracks {
		if song, _, ok := RadarTrackSong(release, track, onServer); ok {
			out = append(out, song)
		}
	}
	if len(out) == 0 && len(tracks) == 0 && len(onServer) > 0 {
		return append([]subsonic.Song(nil), onServer...)
	}
	return out
}

// radarPlaylist orders songs by release date, newest release first, without
// repeating a song.
func radarPlaylist(entries []radarPlaylistEntry, perRelease int) []subsonic.Song {
	ordered := append([]radarPlaylistEntry(nil), entries...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Release.Released > ordered[j].Release.Released
	})
	seen := map[string]bool{}
	var out []subsonic.Song
	for _, entry := range ordered {
		songs := entry.Songs
		if len(songs) == 0 && len(entry.Tracks) > 0 {
			ranked := append([]RadarTrack(nil), entry.Tracks...)
			sort.SliceStable(ranked, func(i, j int) bool {
				return ranked[i].Rank > ranked[j].Rank
			})
			limit := perRelease
			if limit <= 0 {
				limit = 3
			}
			songs = make([]subsonic.Song, 0, limit)
			for _, track := range ranked {
				song, _, ok := RadarTrackSong(entry.Release, track, nil)
				if !ok {
					continue
				}
				songs = append(songs, song)
				if len(songs) >= limit {
					break
				}
			}
		}
		for _, song := range songs {
			if song.ID == "" || seen[song.ID] {
				continue
			}
			seen[song.ID] = true
			out = append(out, song)
		}
	}
	return out
}

// radarPlaylistEntry is one release's contribution to a radar queue.
type radarPlaylistEntry struct {
	Release RadarRelease
	Songs   []subsonic.Song
	Tracks  []RadarTrack
}
