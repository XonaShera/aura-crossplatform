package appcore

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"
	"github.com/noanGit/aura-crossplatform/linux/internal/playback"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestParseLRCLines(t *testing.T) {
	raw := "[ar:Artist]\n[00:12.50]Hello <b>world</b>\n[01:02.25][01:04.00]Chorus\n"
	lines := ParseLRCLines(raw)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %#v", len(lines), lines)
	}
	if math.Abs(lines[0].Time-12.5) > 0.001 || lines[0].Text != "Hello world" {
		t.Fatalf("unexpected first line: %#v", lines[0])
	}
	if math.Abs(lines[1].Time-62.25) > 0.001 || lines[1].Text != "Chorus" {
		t.Fatalf("unexpected second line: %#v", lines[1])
	}
	if math.Abs(lines[2].Time-64.0) > 0.001 || lines[2].Text != "Chorus" {
		t.Fatalf("unexpected third line: %#v", lines[2])
	}
}

func TestBuildLyricsDocument(t *testing.T) {
	timed := BuildLyricsDocument(LyricsCache{SyncedLyrics: "[00:01.00]One\n[00:02.00]Two"}, "T", "A")
	if !timed.Timed || len(timed.Lines) != 2 {
		t.Fatalf("expected timed doc, got %#v", timed)
	}
	plain := BuildLyricsDocument(LyricsCache{PlainLyrics: "Line one\n\nLine two"}, "T", "A")
	if plain.Timed || len(plain.Lines) != 3 {
		t.Fatalf("expected plain doc with blank separator, got %#v", plain)
	}
	inst := BuildLyricsDocument(LyricsCache{Instrumental: true}, "T", "A")
	if !inst.Instrumental || len(inst.Lines) != 1 || inst.Lines[0].Text != "Instrumental" {
		t.Fatalf("unexpected instrumental doc: %#v", inst)
	}
}

func TestAccentPair(t *testing.T) {
	left, right := AccentPair("#FF2E54")
	if math.Abs(left[0]-1) > 0.01 || math.Abs(left[1]-0.18) > 0.02 {
		t.Fatalf("unexpected accent: %#v", left)
	}
	lh, ls, lv := rgbToHSV(left[0], left[1], left[2])
	rh, rs, rv := rgbToHSV(right[0], right[1], right[2])
	if math.Abs(math.Mod(rh-lh+360, 360)-20) > 0.5 {
		t.Fatalf("expected hue+20, got left=%v right=%v", lh, rh)
	}
	if math.Abs(ls-rs) > 0.01 || math.Abs(lv-rv) > 0.01 {
		t.Fatalf("expected same saturation/value: %v/%v %v/%v", ls, rs, lv, rv)
	}
}

func TestSuggestionsScoringAndDedup(t *testing.T) {
	artists := []subsonic.Artist{{ID: "a1", Name: "Aurora"}}
	albums := []subsonic.Album{{ID: "al1", Name: "Aurora"}}
	songs := []subsonic.Song{
		{ID: "s1", Title: "Aurora Borealis"},
		{ID: "s2", Title: "Run Away"},
		{ID: "s3", Title: "The Aurora"},
	}
	got := BuildSuggestions("aur", artists, albums, songs, 5)
	if len(got) != 3 {
		t.Fatalf("expected deduplicated 3 suggestions, got %d: %#v", len(got), got)
	}
	if got[0].Text != "Aurora" {
		t.Fatalf("expected exact match first, got %#v", got[0])
	}
	if got[1].Text != "Aurora Borealis" {
		t.Fatalf("expected word-prefix before substring, got %#v", got)
	}
	if got[2].Text != "The Aurora" {
		t.Fatalf("expected substring last, got %#v", got)
	}
}

func newTestApp(t *testing.T) *App {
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
	a, err := New(paths)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(a.Close)
	return a
}

func TestHistoryRoutes(t *testing.T) {
	a := newTestApp(t)
	a.SelectRoute("albums")
	a.SelectRoute("artists")
	a.OpenSettings()
	snap := a.Snapshot()
	if snap.Route.Name != "settings" {
		t.Fatalf("expected settings route, got %#v", snap.Route)
	}
	if !snap.CanBack || snap.CanForward {
		t.Fatalf("unexpected history flags: back=%v forward=%v", snap.CanBack, snap.CanForward)
	}
	a.GoHistory(-1)
	if got := a.Snapshot().Route.Name; got != "artists" {
		t.Fatalf("expected artists after back, got %s", got)
	}
	a.GoHistory(-1)
	if got := a.Snapshot().Route.Name; got != "albums" {
		t.Fatalf("expected albums after second back, got %s", got)
	}
	a.GoHistory(1)
	if got := a.Snapshot().Route.Name; got != "artists" {
		t.Fatalf("expected artists after forward, got %s", got)
	}
}

func TestFavoritesOverrideAndStarredList(t *testing.T) {
	a := newTestApp(t)
	song := subsonic.Song{ID: "s1", Title: "Song", Artist: "Artist"}
	a.mu.Lock()
	a.libraryStarred = subsonic.Starred2{}
	a.setSongStarredLocked(song, true)
	a.mu.Unlock()
	snap := a.Snapshot()
	if !snap.FavOverrides["s1"] {
		t.Fatalf("expected favorite override true")
	}
	if len(snap.LibraryStarred.Songs) != 1 || snap.LibraryStarred.Songs[0].ID != "s1" {
		t.Fatalf("expected starred song added, got %#v", snap.LibraryStarred.Songs)
	}
	a.mu.Lock()
	a.setSongStarredLocked(song, false)
	a.mu.Unlock()
	snap = a.Snapshot()
	if snap.FavOverrides["s1"] {
		t.Fatalf("expected favorite override false")
	}
	if len(snap.LibraryStarred.Songs) != 0 {
		t.Fatalf("expected starred song removed, got %#v", snap.LibraryStarred.Songs)
	}
}

func TestCrossfadeCancelRestoresUserVolume(t *testing.T) {
	a := newTestApp(t)
	a.mu.Lock()
	a.userVolume = 0.8
	a.outputVolume = 0.2
	a.crossfadeActive = true
	a.cancelCrossfadeLocked()
	a.mu.Unlock()
	snap := a.Snapshot()
	if snap.CrossfadeActive {
		t.Fatalf("expected crossfade cancelled")
	}
	if math.Abs(snap.OutputVolume-0.8) > 0.001 {
		t.Fatalf("expected output volume restored to user volume, got %v", snap.OutputVolume)
	}
	if snap.Repeat != playback.RepeatOff {
		t.Fatalf("expected default repeat off, got %v", snap.Repeat)
	}
}

func TestConfigDefaultsOnNew(t *testing.T) {
	a := newTestApp(t)
	cfg := a.Snapshot().Cfg
	if cfg.FadeMS != 50 || cfg.Crossfade || cfg.CrossfadeSec != 3 || cfg.Repeat != "off" {
		t.Fatalf("unexpected defaults: %#v", cfg)
	}
	if !strings.EqualFold(cfg.Accent, "#FF2E54") {
		t.Fatalf("unexpected accent: %s", cfg.Accent)
	}
}
