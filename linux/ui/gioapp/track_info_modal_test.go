package gioapp

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/config"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func trackInfoGroupMap(t *testing.T, groups []trackInfoGroup) map[string]map[string]trackInfoRow {
	t.Helper()
	out := make(map[string]map[string]trackInfoRow, len(groups))
	for _, group := range groups {
		rows := make(map[string]trackInfoRow, len(group.Rows))
		for _, row := range group.Rows {
			rows[row.Label] = row
		}
		out[group.Title] = rows
	}
	return out
}

func TestTrackInfoGroupsIncludeDetailedMetadata(t *testing.T) {
	snap := appcore.Snapshot{Ratings: map[string]int{"s1": 4}}
	snap.Cfg.MaxBitRate = 320
	snap.Cfg.StreamQuality = "high"
	song := subsonic.Song{
		ID:          "s1",
		Title:       "Song",
		Album:       "Album",
		AlbumID:     "al1",
		Artist:      "Legacy Artist",
		ArtistID:    "ar1",
		Artists:     []subsonic.ArtistRef{{ID: "ar1", Name: "Artist One"}, {ID: "ar2", Name: "Guest"}},
		Track:       3,
		DiscNumber:  2,
		Year:        2001,
		Genre:       "Electronic",
		Duration:    245,
		BitRate:     320,
		Suffix:      "flac",
		ContentType: "audio/flac",
		Size:        12_345_678,
		Path:        "/music/Artist/Album/03.flac",
		PlayCount:   17,
		UserRating:  2,
		CoverArt:    "cover",
	}
	groups := buildTrackInfoGroups(song, snap)
	all := trackInfoGroupMap(t, groups)

	track := all["Track Info"]
	if len(track) != 9 {
		t.Fatalf("track info rows = %#v", track)
	}
	wants := map[string]string{
		"Title":      "Song",
		"Artist":     "Artist One; Guest",
		"Album":      "Album",
		"Track #":    "3",
		"Disc #":     "2",
		"Year":       "2001",
		"Genre":      "Electronic",
		"Duration":   "4:05",
		"Play Count": "17",
	}
	for label, want := range wants {
		if got := track[label].Value; got != want {
			t.Fatalf("Track Info %s = %q, want %q", label, got, want)
		}
	}

	foundRating := false
	for _, group := range groups {
		if group.Rating {
			foundRating = true
			if group.Title != "Rating" || group.RatingValue != 4 {
				t.Fatalf("rating group = %#v", group)
			}
		}
	}
	if !foundRating {
		t.Fatal("rating group missing")
	}

	if got := all["Currently Playing As"]["Format"].Value; got != "MP3 320 kbps (Transcoded from FLAC)" {
		t.Fatalf("currently playing format = %q", got)
	}
	file := all["Original File"]
	fileWants := map[string]string{
		"Bitrate":      "320 kbps",
		"Format":       "FLAC",
		"Content Type": "audio/flac",
		"File Size":    formatBytes(song.Size),
		"Path":         "/music/Artist/Album/03.flac",
	}
	for label, want := range fileWants {
		if got := file[label].Value; got != want {
			t.Fatalf("Original File %s = %q, want %q", label, got, want)
		}
	}
	if !file["Path"].Wrap {
		t.Fatal("path row should wrap")
	}
	ids := all["IDs"]
	for label, want := range map[string]string{"Song ID": "s1", "Album ID": "al1", "Artist ID": "ar1"} {
		if got := ids[label].Value; got != want {
			t.Fatalf("IDs %s = %q, want %q", label, got, want)
		}
	}
}

func TestTrackInfoGroupsSkipUnavailableOptionalFields(t *testing.T) {
	snap := appcore.Snapshot{}
	groups := buildTrackInfoGroups(subsonic.Song{ID: "s2"}, snap)
	all := trackInfoGroupMap(t, groups)
	track := all["Track Info"]
	if len(track) != 4 {
		t.Fatalf("minimal track info rows = %#v", track)
	}
	if track["Title"].Value != "Unknown title" || track["Artist"].Value != "Unknown artist" || track["Album"].Value != "Unknown album" || track["Duration"].Value != "—" {
		t.Fatalf("minimal fallbacks = %#v", track)
	}
	if _, ok := all["Currently Playing As"]; ok {
		t.Fatal("empty suffix should not show playback format")
	}
	if _, ok := all["Original File"]; ok {
		t.Fatal("missing file fields should not show Original File group")
	}
	if got := all["IDs"]["Song ID"].Value; got != "s2" {
		t.Fatalf("song id = %q", got)
	}
	if _, ok := all["IDs"]["Album ID"]; ok {
		t.Fatal("missing album id should be omitted")
	}
}

func TestTrackInfoPlaybackFormatRespectsQuality(t *testing.T) {
	snap := appcore.Snapshot{}
	snap.Cfg.MaxBitRate = 0
	snap.Cfg.StreamQuality = "lossless"
	song := subsonic.Song{Suffix: "flac"}
	if got := trackInfoPlaybackFormat(song, snap); got != "FLAC (Original)" {
		t.Fatalf("lossless flac format = %q", got)
	}
	song.Suffix = "ogg"
	if got := trackInfoPlaybackFormat(song, snap); got != "MP3 (Auto-transcoded from OGG)" {
		t.Fatalf("ogg format = %q", got)
	}
	song.Suffix = "mp3"
	if got := trackInfoPlaybackFormat(song, snap); got != "MP3 (Original)" {
		t.Fatalf("mp3 format = %q", got)
	}
}

func TestTrackInfoActionOpensModalAndClosesMenu(t *testing.T) {
	u := &UI{trackMenuOpen: true}
	song := subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist"}
	u.trackMenuSong = song
	u.openTrackInfoModal(song)
	if !u.trackInfoOpen {
		t.Fatal("track info modal did not open")
	}
	if u.trackMenuOpen {
		t.Fatal("track menu stayed open")
	}
	if u.trackInfoSong.ID != "s1" || u.trackInfoSong.Title != "Song" {
		t.Fatalf("track info song = %#v", u.trackInfoSong)
	}
}

func TestTrackInfoCloseTopModal(t *testing.T) {
	u := &UI{trackInfoOpen: true, trackInfoSong: subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist"}}
	if !u.closeTopModal() {
		t.Fatal("closeTopModal did not report closing track info")
	}
	if u.trackInfoOpen || u.trackInfoSong.ID != "" || u.trackInfoSong.Title != "" {
		t.Fatalf("track info state after close = open:%v song:%#v", u.trackInfoOpen, u.trackInfoSong)
	}
	if u.closeTopModal() {
		t.Fatal("closeTopModal reported closing with no modal open")
	}
}

func newTrackInfoTestUI(t *testing.T) (*UI, *appcore.App) {
	t.Helper()
	dir := t.TempDir()
	paths := config.Paths{
		ConfigDir:    filepath.Join(dir, "config"),
		DataDir:      filepath.Join(dir, "data"),
		CacheDir:     filepath.Join(dir, "cache"),
		DownloadsDir: filepath.Join(dir, "downloads"),
		LyricsDir:    filepath.Join(dir, "lyrics"),
		CoverDir:     filepath.Join(dir, "covers"),
		ConfigFile:   filepath.Join(dir, "config", "config.json"),
		SecretsFile:  filepath.Join(dir, "config", "secrets.json"),
	}
	core, err := appcore.New(paths)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(core.Close)
	return newUI(core), core
}

func TestDrawTrackInfoModalThemesAndNarrowWindow(t *testing.T) {
	defer applyThemePalette(false)
	song := subsonic.Song{
		ID: "s1", Title: "Song", Album: "Album", AlbumID: "al1", Artist: "Artist", ArtistID: "ar1",
		Track: 3, DiscNumber: 2, Year: 2001, Genre: "Rock", Duration: 245,
		BitRate: 320, Suffix: "mp3", ContentType: "audio/mpeg", Size: 123456, Path: "/music/song.mp3",
		PlayCount: 9, CoverArt: "cover",
	}
	for _, tc := range []struct {
		name       string
		appearance string
		w, h       int
	}{
		{name: "dark", appearance: "dark", w: 900, h: 700},
		{name: "light", appearance: "light", w: 900, h: 700},
		{name: "narrow", appearance: "dark", w: 360, h: 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, core := newTrackInfoTestUI(t)
			u.trackInfoOpen = true
			u.trackInfoSong = song
			snap := core.Snapshot()
			snap.Cfg.Appearance = tc.appearance
			snap.TrackInfo = appcore.TrackInfoState{SongID: song.ID, Song: song, Loading: true}
			th := makeTheme(snap)
			u.frameID++
			var ops op.Ops
			gtx := layout.Context{
				Ops:         &ops,
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(image.Pt(tc.w, tc.h)),
			}
			u.drawTrackInfoModal(gtx, snap, th, tc.w, tc.h)
			if u.clicks["trackinfo:close"] == nil {
				t.Fatal("close button was not laid out")
			}
			if u.clicks["trackinfo:backdrop"] == nil {
				t.Fatal("backdrop was not laid out")
			}
			rect := modalRect(tc.w, tc.h, 500, 620)
			if rect.Min.X < 0 || rect.Min.Y < 0 || rect.Max.X > tc.w || rect.Max.Y > tc.h {
				t.Fatalf("modal rect %v does not fit in %dx%d", rect, tc.w, tc.h)
			}
		})
	}
}

func TestTrackInfoModalBackdropClickCloses(t *testing.T) {
	u, core := newTrackInfoTestUI(t)
	song := subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist"}
	u.trackInfoOpen = true
	u.trackInfoSong = song
	snap := core.Snapshot()
	th := makeTheme(snap)
	const W, H = 900, 700
	var router input.Router
	render := func() {
		u.frameID++
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Source:      router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(W, H)),
		}
		u.drawTrackInfoModal(gtx, snap, th, W, H)
		router.Frame(&ops)
	}
	render()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(4, 4)})
	render()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(4, 4)})
	render()
	if u.trackInfoOpen || u.trackInfoSong.ID != "" {
		t.Fatalf("backdrop click did not close modal: open=%v song=%#v", u.trackInfoOpen, u.trackInfoSong)
	}
}

func TestTrackInfoModalCloseButtonCloses(t *testing.T) {
	u, core := newTrackInfoTestUI(t)
	song := subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist"}
	u.trackInfoOpen = true
	u.trackInfoSong = song
	snap := core.Snapshot()
	th := makeTheme(snap)
	const W, H = 900, 700
	rect := modalRect(W, H, 500, 620)
	closeAt := f32.Pt(
		float32(rect.Min.X+rect.Dx()-22-96/2),
		float32(rect.Min.Y+rect.Dy()-16-36+18),
	)
	var router input.Router
	render := func() {
		u.frameID++
		var ops op.Ops
		gtx := layout.Context{
			Ops:         &ops,
			Source:      router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(W, H)),
		}
		u.drawTrackInfoModal(gtx, snap, th, W, H)
		router.Frame(&ops)
	}
	render()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: closeAt})
	render()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: closeAt})
	render()
	if u.trackInfoOpen || u.trackInfoSong.ID != "" {
		t.Fatalf("close button did not close modal: open=%v song=%#v", u.trackInfoOpen, u.trackInfoSong)
	}
}
