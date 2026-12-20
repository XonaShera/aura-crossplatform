package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func testPaths(dir string) Paths {
	return Paths{
		ConfigDir:    filepath.Join(dir, "config"),
		DataDir:      filepath.Join(dir, "data"),
		CacheDir:     filepath.Join(dir, "cache"),
		DownloadsDir: filepath.Join(dir, "data", "downloads"),
		LyricsDir:    filepath.Join(dir, "data", "lyrics"),
		CoverDir:     filepath.Join(dir, "cache", "covers"),
		ConfigFile:   filepath.Join(dir, "config", "config.json"),
		SecretsFile:  filepath.Join(dir, "config", "secrets.json"),
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	paths := testPaths(dir)
	store, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Accent; got != "#FF2E54" {
		t.Fatalf("default accent = %q", got)
	}
	srv := subsonic.Server{ID: "abc", URL: "https://example.test", Username: "demo", FriendlyName: "Demo"}
	if err := store.Update(func(cfg *Config) {
		cfg.Servers = []subsonic.Server{srv}
		cfg.CurrentServer = srv.ID
		cfg.Volume = 0.5
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Snapshot()
	if len(got.Servers) != 1 || got.Servers[0].URL != srv.URL || got.Volume != 0.5 {
		t.Fatalf("snapshot = %+v", got)
	}
	current, ok := reopened.CurrentServer()
	if !ok || current.ID != "abc" {
		t.Fatalf("current = %+v, %v", current, ok)
	}
}

func TestDefaultsForNewFields(t *testing.T) {
	cfg := Default()
	if !cfg.ScrobbleEnabled || cfg.ScrobbleThreshold != 0.5 || !cfg.BetaKaraokeLyrics {
		t.Fatalf("scrobble/lyrics defaults = %+v", cfg)
	}
	if cfg.DownloadQuality != "high" || !cfg.CacheEnabled || cfg.CacheMaxSizeMB != 2048 {
		t.Fatalf("download/cache defaults = %+v", cfg)
	}
	if cfg.ExternalServiceURL != "127.0.0.1" || cfg.ExternalServicePort != 5030 || cfg.SlskdUsername != "slskd" {
		t.Fatalf("external service defaults = %+v", cfg)
	}
	if !cfg.RadarEnabled || cfg.HomeTitleStyle != "server" || !cfg.ShowStatsOnHome {
		t.Fatalf("home/radar defaults = %+v", cfg)
	}
	if cfg.CoverSize != "large" || cfg.CrossfadeSec != 3 || cfg.Crossfade {
		t.Fatalf("display/crossfade defaults = %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.HomeSectionOrder, DefaultHomeSectionOrder) {
		t.Fatalf("HomeSectionOrder = %v, want %v", cfg.HomeSectionOrder, DefaultHomeSectionOrder)
	}
	wantMix := DefaultMixPreferences()
	if !reflect.DeepEqual(cfg.MixPreferences, wantMix) {
		t.Fatalf("MixPreferences = %+v, want %+v", cfg.MixPreferences, wantMix)
	}
	if !wantMix.TimeOfDay || !wantMix.MoodChill || !wantMix.MoodFocus || !wantMix.MoodFeelGood ||
		!wantMix.MoodEnergy || !wantMix.GenreMixes || !wantMix.Discover || wantMix.Length != 50 {
		t.Fatalf("DefaultMixPreferences = %+v", wantMix)
	}
	if cfg.ReplayGain || cfg.OfflineMode || cfg.BetaFeaturesEnabled || cfg.LyricsOffset != 0 ||
		cfg.LyricsServerEnabled || cfg.WrappedShowOnHome {
		t.Fatalf("unexpected non-zero optional defaults: %+v", cfg)
	}
}

func TestIncognitoCompatibilityWithLegacyDiscordFlag(t *testing.T) {
	cfg := Default()
	if cfg.IncognitoEnabled() {
		t.Fatal("Incognito Mode should be off by default")
	}
	cfg.DiscordEnabled = false
	if !cfg.IncognitoEnabled() {
		t.Fatal("legacy discord_enabled=false should enable Incognito Mode")
	}

	dir := t.TempDir()
	paths := testPaths(dir)
	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile, []byte(`{"discord_enabled":false,"servers":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !store.Snapshot().IncognitoEnabled() {
		t.Fatal("old config with discord_enabled=false must keep Incognito Mode on")
	}
}

func TestOldJSONWithoutNewFieldsKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	paths := testPaths(dir)
	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	oldJSON := `{"volume":0.4,"accent":"#112233","max_bitrate":192,"crossfade":true,"servers":[]}`
	if err := os.WriteFile(paths.ConfigFile, []byte(oldJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Snapshot()
	if cfg.Volume != 0.4 || cfg.Accent != "#112233" || cfg.MaxBitRate != 192 || !cfg.Crossfade {
		t.Fatalf("old fields not preserved: %+v", cfg)
	}
	if !cfg.ScrobbleEnabled || cfg.ScrobbleThreshold != 0.5 || !cfg.BetaKaraokeLyrics {
		t.Fatalf("scrobble/lyrics defaults lost: %+v", cfg)
	}
	if cfg.DownloadQuality != "high" || !cfg.CacheEnabled || cfg.CacheMaxSizeMB != 2048 {
		t.Fatalf("download/cache defaults lost: %+v", cfg)
	}
	if cfg.ExternalServiceURL != "127.0.0.1" || cfg.ExternalServicePort != 5030 || cfg.SlskdUsername != "slskd" {
		t.Fatalf("external service defaults lost: %+v", cfg)
	}
	if !cfg.RadarEnabled || cfg.HomeTitleStyle != "server" || !cfg.ShowStatsOnHome ||
		cfg.CoverSize != "large" || cfg.CrossfadeSec != 3 {
		t.Fatalf("home/display defaults lost: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.HomeSectionOrder, DefaultHomeSectionOrder) {
		t.Fatalf("HomeSectionOrder = %v, want %v", cfg.HomeSectionOrder, DefaultHomeSectionOrder)
	}
	if !reflect.DeepEqual(cfg.MixPreferences, DefaultMixPreferences()) {
		t.Fatalf("MixPreferences = %+v, want %+v", cfg.MixPreferences, DefaultMixPreferences())
	}
}

func TestNewFieldsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	paths := testPaths(dir)
	store, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(cfg *Config) {
		cfg.ReplayGain = true
		cfg.ScrobbleEnabled = false
		cfg.ScrobbleThreshold = 0.75
		cfg.BetaKaraokeLyrics = false
		cfg.LyricsOffset = 1.25
		cfg.DownloadQuality = "lossless"
		cfg.OfflineMode = true
		cfg.CacheEnabled = false
		cfg.CacheMaxSizeMB = 512
		cfg.BetaFeaturesEnabled = true
		cfg.ExternalServiceURL = "192.168.1.10"
		cfg.ExternalServicePort = 6030
		cfg.SlskdUsername = "custom-slskd"
		cfg.LastfmUsername = "lastfm-user"
		cfg.ListenBrainzUsername = "lb-user"
		cfg.WrappedShowOnHome = true
		cfg.RadarEnabled = false
		cfg.HomeTitleStyle = "custom"
		cfg.HomeCustomTitle = "My Aura"
		cfg.ShowStatsOnHome = false
		cfg.HomeSectionOrder = []string{"recentlyAdded", "favoriteSongs"}
		cfg.SelectedMusicFolderIDs = []int{1, 4, 9}
		cfg.CoverSize = "medium"
		cfg.MixPreferences = MixPreferences{
			TimeOfDay:      true,
			MoodChill:      false,
			MoodFocus:      true,
			MoodFeelGood:   false,
			MoodEnergy:     true,
			GenreMixes:     false,
			Discover:       true,
			Genres:         []string{"Rock", "Jazz"},
			ExcludedGenres: []string{"Metal"},
			Length:         35,
		}
		cfg.LyricsServerEnabled = true
		cfg.LyricsServerAddress = "10.0.0.2:8080"
		cfg.LyricsServerUser = "lyrics-user"
	}); err != nil {
		t.Fatal(err)
	}
	want := store.Snapshot()
	reopened, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip mismatch:\n got = %+v\nwant = %+v", got, want)
	}
	if got.DownloadQuality != "lossless" || got.CacheMaxSizeMB != 512 ||
		got.HomeSectionOrder[0] != "recentlyAdded" || got.SelectedMusicFolderIDs[2] != 9 ||
		got.MixPreferences.Length != 35 || got.MixPreferences.MoodChill ||
		got.MixPreferences.Genres[1] != "Jazz" || got.LyricsServerAddress != "10.0.0.2:8080" {
		t.Fatalf("specific round-trip values wrong: %+v", got)
	}
}

func TestSnapshotDeepCopiesSlicesAndNormalizes(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(testPaths(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(cfg *Config) {
		cfg.Servers = []subsonic.Server{{ID: "s1"}, {ID: "s2"}}
		cfg.HomeSectionOrder = []string{"recentlyAdded", "favoriteSongs"}
		cfg.SelectedMusicFolderIDs = []int{1, 2}
		cfg.MixPreferences.Genres = []string{"Rock"}
		cfg.MixPreferences.ExcludedGenres = []string{"Metal"}
		cfg.MixPreferences.Length = 30
	}); err != nil {
		t.Fatal(err)
	}

	snap := store.Snapshot()
	snap.Servers[0].ID = "changed"
	snap.HomeSectionOrder[0] = "changed"
	snap.SelectedMusicFolderIDs[0] = 99
	snap.MixPreferences.Genres[0] = "changed"
	snap.MixPreferences.ExcludedGenres[0] = "changed"

	again := store.Snapshot()
	if again.Servers[0].ID != "s1" || again.HomeSectionOrder[0] != "recentlyAdded" ||
		again.SelectedMusicFolderIDs[0] != 1 || again.MixPreferences.Genres[0] != "Rock" ||
		again.MixPreferences.ExcludedGenres[0] != "Metal" {
		t.Fatalf("snapshot slices shared backing arrays: %+v", again)
	}
	if again.MixPreferences.Length != 30 {
		t.Fatalf("valid mix length changed: %d", again.MixPreferences.Length)
	}

	if err := store.Update(func(cfg *Config) {
		cfg.HomeSectionOrder = nil
		cfg.MixPreferences.Length = 0
		cfg.MixPreferences.MoodChill = false
	}); err != nil {
		t.Fatal(err)
	}
	normalized := store.Snapshot()
	if !reflect.DeepEqual(normalized.HomeSectionOrder, DefaultHomeSectionOrder) {
		t.Fatalf("empty HomeSectionOrder = %v, want defaults", normalized.HomeSectionOrder)
	}
	if normalized.MixPreferences.Length != 50 {
		t.Fatalf("zero mix length = %d, want 50", normalized.MixPreferences.Length)
	}
	if normalized.MixPreferences.MoodChill {
		t.Fatal("explicitly disabled mood replaced by defaults")
	}
}

func TestWindowStateDefaultsNormalizeAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	paths := testPaths(dir)
	store, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	def := store.Snapshot()
	if def.WindowWidth != 1440 || def.WindowHeight != 900 || def.WindowMode != WindowModeWindowed {
		t.Fatalf("window defaults = %dx%d %q", def.WindowWidth, def.WindowHeight, def.WindowMode)
	}
	if err := store.Update(func(cfg *Config) {
		cfg.WindowWidth = 1234
		cfg.WindowHeight = 777
		cfg.WindowMode = "MAXIMIZED"
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Snapshot()
	if got.WindowWidth != 1234 || got.WindowHeight != 777 || got.WindowMode != WindowModeMaximized {
		t.Fatalf("window state round-trip = %dx%d %q", got.WindowWidth, got.WindowHeight, got.WindowMode)
	}
	if err := reopened.Update(func(cfg *Config) {
		cfg.WindowWidth = 0
		cfg.WindowHeight = -10
		cfg.WindowMode = "bogus"
	}); err != nil {
		t.Fatal(err)
	}
	normalized := reopened.Snapshot()
	if normalized.WindowWidth != 1440 || normalized.WindowHeight != 900 || normalized.WindowMode != WindowModeWindowed {
		t.Fatalf("normalized window state = %dx%d %q", normalized.WindowWidth, normalized.WindowHeight, normalized.WindowMode)
	}
}
