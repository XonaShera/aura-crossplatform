package appcore

import (
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func radarTestAlbum(id, artist, artistID string, plays int) subsonic.Album {
	return subsonic.Album{ID: id, Name: id, Artist: artist, ArtistID: artistID, PlayCount: plays}
}

func radarTestStarred(id, name string) subsonic.Artist {
	return subsonic.Artist{ID: id, Name: name, Starred: "2026-01-01"}
}

func radarTestDeezer(id int, date, title, recordType string) radarAlbum {
	if title == "" {
		title = "R" + itoa(id)
	}
	if recordType == "" {
		recordType = "single"
	}
	return radarAlbum{ID: id, Title: title, ReleaseDate: date, RecordType: recordType}
}

func radarTestRelease(id, date string) RadarRelease {
	return RadarRelease{
		ID:       id,
		Title:    id,
		Artist:   subsonic.ArtistRef{ID: "a", Name: "A"},
		Released: date,
		Type:     "album",
	}
}

func TestRadarArtistsRankByTotalPlays(t *testing.T) {
	frequent := []subsonic.Album{
		radarTestAlbum("x1", "X", "x", 5),
		radarTestAlbum("y1", "Y", "y", 8),
		radarTestAlbum("x2", "X", "x", 6),
	}
	picked := radarSelectArtists(frequent, nil, nil, radarArtistLimit, radarPlayedFloor)
	if len(picked) != 2 || picked[0].ID != "x" || picked[1].ID != "y" {
		t.Fatalf("picked = %#v, want [x y]", picked)
	}
}

func TestRadarArtistsSkipCombinedCredits(t *testing.T) {
	frequent := []subsonic.Album{
		radarTestAlbum("a", "Kygo • Ava Max", "k", 9),
		radarTestAlbum("b", "Various Artists", "v", 9),
		radarTestAlbum("c", "Dua Lipa, Elton John", "d", 9),
		radarTestAlbum("d", "M83", "m", 1),
	}
	picked := radarSelectArtists(frequent, nil, nil, radarArtistLimit, radarPlayedFloor)
	if len(picked) != 1 || picked[0].ID != "m" {
		t.Fatalf("picked = %#v, want only m", picked)
	}
}

func TestRadarArtistsMixInFavouritesAndSkipUnfollowed(t *testing.T) {
	frequent := make([]subsonic.Album, 0, 5)
	for i := 0; i < 5; i++ {
		frequent = append(frequent, radarTestAlbum("al", "P"+itoa(i), "p"+itoa(i), 10-i))
	}
	unfollowed := []subsonic.ArtistRef{{ID: "p3", Name: "P3"}}
	picked := radarSelectArtists(frequent, []subsonic.Artist{
		radarTestStarred("p0", "P0"),
		radarTestStarred("s", "S"),
	}, unfollowed, 4, 2)
	want := []string{"p0", "p1", "s", "p2"}
	if len(picked) != len(want) {
		t.Fatalf("picked = %#v, want %v", picked, want)
	}
	for i, id := range want {
		if picked[i].ID != id {
			t.Fatalf("picked = %#v, want %v", picked, want)
		}
	}
}

func TestRadarWindowSpansThirtyDays(t *testing.T) {
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	start, end := radarWindowRange(now, radarWindowDays)
	if start != "2026-08-26" || end != "2026-09-25" {
		t.Fatalf("window = %s...%s", start, end)
	}
}

func TestRadarFreshKeepsNewestInWindow(t *testing.T) {
	windowStart, windowEnd := "2026-08-26", "2026-09-25"
	albums := []radarAlbum{
		radarTestDeezer(1, "2026-09-01", "", ""),
		radarTestDeezer(2, "2026-10-21", "", ""),
		radarTestDeezer(3, "2026-09-20", "", ""),
		radarTestDeezer(4, "2025-01-01", "", ""),
		radarTestDeezer(5, "", "", ""),
		radarTestDeezer(6, "2026-09-10", "", ""),
		radarTestDeezer(7, "2026-08-30", "", ""),
	}
	fresh := radarFresh(albums, windowStart, windowEnd, 3)
	want := []int{3, 6, 1}
	if len(fresh) != len(want) {
		t.Fatalf("fresh = %#v, want %v", fresh, want)
	}
	for i, id := range want {
		if fresh[i].ID != id {
			t.Fatalf("fresh = %#v, want %v", fresh, want)
		}
	}
}

func TestRadarFreshSkipsReissues(t *testing.T) {
	windowStart, windowEnd := "2026-08-26", "2026-09-25"
	albums := []radarAlbum{
		radarTestDeezer(1, "2026-09-03", "PER SOLDI E PER AMORE", "album"),
		radarTestDeezer(2, "2026-05-11", "PER SOLDI E PER AMORE", "album"),
		radarTestDeezer(3, "2026-09-03", "DEDICA", "album"),
	}
	fresh := radarFresh(albums, windowStart, windowEnd, 3)
	if len(fresh) != 1 || fresh[0].ID != 3 {
		t.Fatalf("fresh = %#v, want DEDICA only", fresh)
	}
}

func TestRadarFreshKeepsAlbumAfterItsSingle(t *testing.T) {
	windowStart, windowEnd := "2026-08-26", "2026-09-25"
	albums := []radarAlbum{
		radarTestDeezer(1, "2026-09-10", "Roses", "album"),
		radarTestDeezer(2, "2026-08-01", "Roses", "single"),
	}
	fresh := radarFresh(albums, windowStart, windowEnd, 3)
	if len(fresh) != 1 || fresh[0].ID != 1 {
		t.Fatalf("fresh = %#v, want album 1", fresh)
	}
	late := []radarAlbum{
		radarTestDeezer(3, "2026-09-12", "Roses", "single"),
		radarTestDeezer(4, "2026-06-01", "Roses", "album"),
	}
	if got := radarFresh(late, windowStart, windowEnd, 3); len(got) != 0 {
		t.Fatalf("late single fresh = %#v, want empty", got)
	}
}

func TestRadarFreshKeepsOneCopyPerDay(t *testing.T) {
	windowStart, windowEnd := "2026-08-26", "2026-09-25"
	albums := []radarAlbum{
		radarTestDeezer(9, "2026-09-05", "Karaté Cœur", "album"),
		radarTestDeezer(8, "2026-09-05", "Karaté Cœur", "album"),
	}
	fresh := radarFresh(albums, windowStart, windowEnd, 3)
	if len(fresh) != 1 || fresh[0].ID != 8 {
		t.Fatalf("fresh = %#v, want lower id 8", fresh)
	}
}

func TestRadarTitlesMatch(t *testing.T) {
	pairs := [][2]string{
		{"Karaté Cœur", "karate coeur"},
		{"Roses - Single", "Roses"},
		{"DNA (Reimagined) - EP", "DNA [Reimagined]"},
		{"Don’t Feel Right", "Don't Feel Right"},
	}
	for _, pair := range pairs {
		if !radarSameTitle(pair[0], pair[1]) {
			t.Fatalf("expected match: %q vs %q", pair[0], pair[1])
		}
	}
}

func TestRadarTitlesDiffer(t *testing.T) {
	if radarSameTitle("Roses", "Roses (Remix)") {
		t.Fatal("Remix must not match the original title")
	}
	if radarSameTitle("", "") {
		t.Fatal("empty titles must not match")
	}
	if radarSameTitle("!!!", "???") {
		t.Fatal("punctuation-only titles must not match")
	}
}

func TestRadarCreditsName(t *testing.T) {
	pairs := [][2]string{
		{"Kygo • Ava Max", "Ava Max"},
		{"M83 feat. Susanne Sundfør", "M83"},
		{"Tyler, The Creator feat. Kali Uchis", "Tyler, The Creator"},
		{"Dua Lipa, Elton John & PNAU", "Elton John"},
		{"Simon & Garfunkel", "Simon & Garfunkel"},
		{"AC/DC", "AC/DC"},
		{"Beyoncé", "Beyonce"},
	}
	for _, pair := range pairs {
		if !radarCredits(pair[0], pair[1]) {
			t.Fatalf("expected %q to credit %q", pair[0], pair[1])
		}
	}
}

func TestRadarCreditsRejectPartialNames(t *testing.T) {
	pairs := [][2]string{
		{"Sinclair", "Air"},
		{"Air Supply", "Air"},
		{"Alesso", "Ale"},
		{"Paul Simon", "Simon & Garfunkel"},
	}
	for _, pair := range pairs {
		if radarCredits(pair[0], pair[1]) {
			t.Fatalf("expected %q not to credit %q", pair[0], pair[1])
		}
	}
}

func TestRadarCreditsNeedBothSides(t *testing.T) {
	if radarCredits("", "Air") {
		t.Fatal("empty credit must not match")
	}
	if radarCredits("Air", "") {
		t.Fatal("empty artist must not match")
	}
}

func TestRadarNewSongsDropWhatWasAlreadyThere(t *testing.T) {
	release := radarTestRelease("per-soldi", "2026-09-03")
	songs := []subsonic.Song{
		{ID: "old", Title: "Track old", Created: "2026-03-01T10:12:00.000Z"},
		{ID: "leak", Title: "Track leak", Created: "2026-08-25T21:00:00Z"},
		{ID: "new", Title: "Track new", Created: "2026-09-04T08:00:00Z"},
		{ID: "undated", Title: "Track undated"},
	}
	got := radarNewSongs(songs, release, radarEarlyDays)
	want := []string{"leak", "new", "undated"}
	if len(got) != len(want) {
		t.Fatalf("new songs = %#v, want %v", got, want)
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("new songs = %#v, want %v", got, want)
		}
	}
}

func TestRadarUnheldTracks(t *testing.T) {
	tracks := []RadarTrack{
		{ID: 1, Title: "Roses"},
		{ID: 2, Title: "Roses (Remix)"},
		{ID: 3, Title: "Petals"},
	}
	held := []subsonic.Song{
		{ID: "1", Title: "roses"},
		{ID: "2", Title: "Pétals"},
	}
	unheld := radarTrackUnheld(tracks, held)
	if len(unheld) != 1 || unheld[0].Title != "Roses (Remix)" {
		t.Fatalf("unheld = %#v, want Roses (Remix)", unheld)
	}
	if got := radarTrackUnheld(tracks, nil); len(got) != 3 {
		t.Fatalf("unheld with no songs = %d, want 3", len(got))
	}
	if got := radarTrackUnheld(nil, held); len(got) != 0 {
		t.Fatalf("no tracks should yield none, got %d", len(got))
	}
}

func TestRadarMatchingSongs(t *testing.T) {
	songs := []subsonic.Song{
		{ID: "1", Title: "Roses", Artist: "Other"},
		{ID: "2", Title: "roses", Artist: "Zaoui • Loote"},
		{ID: "3", Title: "Roses", Artist: "Zaoui"},
		{ID: "4", Title: "Pétals", Artist: "Zaoui"},
	}
	got := radarMatchingSongs([]string{"Roses", "Petals", "Thorns"}, songs, "Zaoui")
	if len(got) != 2 || got[0].ID != "2" || got[1].ID != "4" {
		t.Fatalf("matching = %#v, want [2 4]", got)
	}
	if got := radarMatchingSongs([]string{"Roses"}, songs, "Nobody"); len(got) != 0 {
		t.Fatalf("matching for unknown artist = %#v, want empty", got)
	}
}

func TestRadarPlaylistOrdersNewestReleaseFirstWithoutDuplicates(t *testing.T) {
	old := radarTestRelease("old", "2026-09-01")
	newer := radarTestRelease("new", "2026-09-20")
	entries := []radarPlaylistEntry{
		{Release: old, Songs: []subsonic.Song{{ID: "3"}, {ID: "2"}}},
		{Release: newer, Songs: []subsonic.Song{{ID: "3"}, {ID: "4"}, {ID: "5"}, {ID: "1"}}},
	}
	got := radarPlaylist(entries, 3)
	want := []string{"3", "4", "5", "1", "2"}
	if len(got) != len(want) {
		t.Fatalf("playlist = %#v, want %v", got, want)
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("playlist = %#v, want %v", got, want)
		}
	}
}

func TestRadarReleaseHelpersAndPreviewSongs(t *testing.T) {
	release := RadarRelease{
		ID:       "77",
		Title:    "Roses",
		Artist:   subsonic.ArtistRef{ID: "ar1", Name: "Zaoui"},
		Released: "2026-09-20",
		Type:     "single",
		Cover:    "https://cdn.deezer.com/images/cover/250x250-abc.jpg",
		Credits:  []string{"Zaoui", "Loote", "Guest"},
	}
	if got := release.Byline(); got != "Zaoui, Loote & Guest" {
		t.Fatalf("byline = %q", got)
	}
	if !release.IsBy("Loote") || release.IsBy("Other") {
		t.Fatal("IsBy mismatch")
	}
	if release.TypeKey() != "Single" {
		t.Fatalf("type key = %q", release.TypeKey())
	}
	if !release.HasCover() || release.LargeCover() != "https://cdn.deezer.com/images/cover/1000x1000-abc.jpg" {
		t.Fatalf("cover = %q large = %q", release.Cover, release.LargeCover())
	}
	bare := RadarRelease{Cover: "https://cdn.deezer.com/images/cover//x.jpg"}
	if bare.HasCover() {
		t.Fatal("blank Deezer cover path should not count as a cover")
	}

	track := RadarTrack{ID: 9, Title: "Roses", Duration: 180, Preview: "https://cdnt-preview.dzcdn.net/preview.mp3", TrackPosition: 1}
	held := []subsonic.Song{{ID: "s1", Title: "roses", Artist: "Zaoui"}}
	song, inLibrary, ok := RadarTrackSong(release, track, held)
	if !ok || !inLibrary || song.ID != "s1" {
		t.Fatalf("library track song = %#v inLibrary=%v ok=%v", song, inLibrary, ok)
	}
	preview, inLibrary, ok := RadarTrackSong(release, track, nil)
	if !ok || inLibrary || preview.ID != "deezer-9" || preview.PreviewURL != track.Preview ||
		preview.Duration != 30 || preview.Album != "Roses" || preview.Artist != release.Byline() ||
		preview.CoverArt != release.LargeCover() {
		t.Fatalf("preview song = %#v inLibrary=%v ok=%v", preview, inLibrary, ok)
	}
	track.Preview = "not a url"
	if _, _, ok := RadarTrackSong(release, track, nil); ok {
		t.Fatal("invalid preview URL should not produce a playable song")
	}
}
