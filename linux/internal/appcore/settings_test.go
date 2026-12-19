package appcore

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"
	"github.com/noanGit/aura-crossplatform/linux/internal/discover"
	"github.com/noanGit/aura-crossplatform/linux/internal/secrets"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestSettingsPersistAndNormalize(t *testing.T) {
	a := newTestApp(t)

	a.SetAppearance(" Light ")
	if got := a.Snapshot().Cfg.Appearance; got != "light" {
		t.Fatalf("appearance = %q, want light", got)
	}
	a.SetAppearance("neon")
	if got := a.Snapshot().Cfg.Appearance; got != "dark" {
		t.Fatalf("invalid appearance = %q, want dark", got)
	}

	a.SetStreamQuality("low")
	cfg := a.Snapshot().Cfg
	if cfg.StreamQuality != "low" || cfg.MaxBitRate != 128 {
		t.Fatalf("low stream quality = %q/%d", cfg.StreamQuality, cfg.MaxBitRate)
	}
	a.SetStreamQuality("medium")
	cfg = a.Snapshot().Cfg
	if cfg.StreamQuality != "medium" || cfg.MaxBitRate != 192 {
		t.Fatalf("medium stream quality = %q/%d", cfg.StreamQuality, cfg.MaxBitRate)
	}
	a.SetStreamQuality("lossless")
	cfg = a.Snapshot().Cfg
	if cfg.StreamQuality != "lossless" || cfg.MaxBitRate != 0 {
		t.Fatalf("lossless stream quality = %q/%d", cfg.StreamQuality, cfg.MaxBitRate)
	}
	a.SetStreamQuality("bogus")
	cfg = a.Snapshot().Cfg
	if cfg.StreamQuality != "high" || cfg.MaxBitRate != 320 {
		t.Fatalf("fallback stream quality = %q/%d", cfg.StreamQuality, cfg.MaxBitRate)
	}

	a.SetScrobbleEnabled(false)
	a.SetScrobbleThreshold(1.5)
	cfg = a.Snapshot().Cfg
	if cfg.ScrobbleEnabled || cfg.ScrobbleThreshold != 1 {
		t.Fatalf("scrobble settings = %v/%v", cfg.ScrobbleEnabled, cfg.ScrobbleThreshold)
	}
	a.SetScrobbleThreshold(0.75)
	a.SetBetaKaraokeLyrics(false)
	a.SetBetaFeaturesEnabled(true)
	a.SetDownloadQuality(" Lossless ")
	a.SetHomeTitleStyle("custom")
	a.SetHomeCustomTitle("  My Home  ")
	a.SetShowStatsOnHome(false)
	a.SetCoverSize("small")
	a.SetWrappedShowOnHome(true)
	a.SetRadarEnabled(false)
	a.SetListenBrainzUsername("  listener  ")

	a.SetLyricsOffset(5)
	cfg = a.Snapshot().Cfg
	if cfg.ScrobbleThreshold != 0.75 || cfg.BetaKaraokeLyrics || !cfg.BetaFeaturesEnabled ||
		cfg.DownloadQuality != "lossless" || cfg.HomeTitleStyle != "custom" ||
		cfg.HomeCustomTitle != "My Home" || cfg.ShowStatsOnHome || cfg.CoverSize != "small" ||
		!cfg.WrappedShowOnHome || cfg.RadarEnabled || cfg.ListenBrainzUsername != "listener" {
		t.Fatalf("unexpected persisted settings: %#v", cfg)
	}
	if math.Abs(cfg.LyricsOffset-2) > 0.001 {
		t.Fatalf("lyrics offset clamp = %v", cfg.LyricsOffset)
	}
	a.SetLyricsOffset(0.24)
	if got := a.Snapshot().Cfg.LyricsOffset; math.Abs(got-0.2) > 0.001 {
		t.Fatalf("lyrics offset rounding = %v", got)
	}
	a.StepLyricsOffset(0.3)
	if got := a.Snapshot().Cfg.LyricsOffset; math.Abs(got-0.5) > 0.001 {
		t.Fatalf("step lyrics offset = %v", got)
	}

	a.SetSlskdSettings("", 0, "", "secret-pass")
	cfg = a.Snapshot().Cfg
	if cfg.ExternalServiceURL != "127.0.0.1" || cfg.ExternalServicePort != 5030 || cfg.SlskdUsername != "slskd" {
		t.Fatalf("slskd defaults = %#v", cfg)
	}
	if got := a.Secrets.Get(secrets.GlobalKey).SlskdPassword; got != "secret-pass" {
		t.Fatalf("slskd password = %q", got)
	}
	a.SetSlskdSettings("host", 99999, "user", "")
	cfg = a.Snapshot().Cfg
	if cfg.ExternalServiceURL != "host" || cfg.ExternalServicePort != 65535 || cfg.SlskdUsername != "user" {
		t.Fatalf("slskd clamped settings = %#v", cfg)
	}
	if got := a.Secrets.Get(secrets.GlobalKey).SlskdPassword; got != "secret-pass" {
		t.Fatalf("empty password should keep existing secret, got %q", got)
	}

	reopened, err := config.Open(a.Paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot(); got.Appearance != "dark" || got.DownloadQuality != "lossless" || got.CoverSize != "small" {
		t.Fatalf("settings were not persisted: %#v", got)
	}
}

func TestCrossfadeOptionAndLegacySetters(t *testing.T) {
	a := newTestApp(t)
	a.SetCrossfadeOption(9)
	cfg := a.Snapshot().Cfg
	if !cfg.Crossfade || cfg.CrossfadeSec != 9 {
		t.Fatalf("crossfade option 9 = %v/%d", cfg.Crossfade, cfg.CrossfadeSec)
	}
	a.mu.Lock()
	if got := a.crossfadeDurationLocked(); got != 9*time.Second {
		a.mu.Unlock()
		t.Fatalf("crossfade duration = %v", got)
	}
	a.mu.Unlock()

	a.SetCrossfadeOption(0)
	cfg = a.Snapshot().Cfg
	if cfg.Crossfade || cfg.CrossfadeSec != 0 {
		t.Fatalf("crossfade option 0 = %v/%d", cfg.Crossfade, cfg.CrossfadeSec)
	}
	a.mu.Lock()
	if got := a.crossfadeDurationLocked(); got != 0 {
		a.mu.Unlock()
		t.Fatalf("crossfade duration after 0 = %v", got)
	}
	a.mu.Unlock()

	a.SetCrossfade(true)
	cfg = a.Snapshot().Cfg
	if !cfg.Crossfade || cfg.CrossfadeSec != 3 {
		t.Fatalf("legacy SetCrossfade(true) = %v/%d", cfg.Crossfade, cfg.CrossfadeSec)
	}
	a.SetCrossfadeSec(100)
	cfg = a.Snapshot().Cfg
	if !cfg.Crossfade || cfg.CrossfadeSec != 12 {
		t.Fatalf("SetCrossfadeSec clamp = %v/%d", cfg.Crossfade, cfg.CrossfadeSec)
	}
	a.SetCrossfadeSec(0)
	cfg = a.Snapshot().Cfg
	if cfg.Crossfade || cfg.CrossfadeSec != 0 {
		t.Fatalf("SetCrossfadeSec(0) = %v/%d", cfg.Crossfade, cfg.CrossfadeSec)
	}
}

func TestLyricsOffsetAppliedToTimedLyrics(t *testing.T) {
	a := newTestApp(t)
	a.mu.Lock()
	a.lyricsDoc = LyricsDocument{
		Timed: true,
		Lines: []LyricLine{{Time: 1, Text: "one"}, {Time: 2, Text: "two"}},
	}
	a.Cfg.Update(func(c *config.Config) { c.LyricsOffset = 0 })
	a.updateLyricsTimeLocked(1500)
	if a.lyricsActiveIdx != 0 {
		a.mu.Unlock()
		t.Fatalf("offset 0 active = %d, want 0", a.lyricsActiveIdx)
	}
	a.Cfg.Update(func(c *config.Config) { c.LyricsOffset = 0.6 })
	a.updateLyricsTimeLocked(1500)
	if a.lyricsActiveIdx != 1 {
		a.mu.Unlock()
		t.Fatalf("offset +0.6 active = %d, want 1", a.lyricsActiveIdx)
	}
	a.Cfg.Update(func(c *config.Config) { c.LyricsOffset = -5 })
	a.updateLyricsTimeLocked(1500)
	if a.lyricsActiveIdx != 0 {
		a.mu.Unlock()
		t.Fatalf("clamped offset active = %d, want 0", a.lyricsActiveIdx)
	}
	a.mu.Unlock()
}

func TestMixPreferencesNormalizationAndMixes(t *testing.T) {
	a := newTestApp(t)
	a.SetMixPreferences(config.MixPreferences{
		TimeOfDay:      false,
		MoodChill:      false,
		MoodFocus:      true,
		MoodFeelGood:   false,
		MoodEnergy:     true,
		GenreMixes:     true,
		Discover:       false,
		Genres:         []string{" Rock ", "rock", "Jazz"},
		ExcludedGenres: []string{"Metal", " metal ", ""},
		Length:         30,
	})
	cfg := a.Snapshot().Cfg.MixPreferences
	if cfg.Length != 50 {
		t.Fatalf("length 30 -> %d, want 50", cfg.Length)
	}
	if !reflect.DeepEqual(cfg.Genres, []string{"Rock", "Jazz"}) {
		t.Fatalf("genres = %v", cfg.Genres)
	}
	if !reflect.DeepEqual(cfg.ExcludedGenres, []string{"Metal"}) {
		t.Fatalf("excluded genres = %v", cfg.ExcludedGenres)
	}
	a.SetMixPreferences(config.MixPreferences{Length: 0})
	if got := a.Snapshot().Cfg.MixPreferences.Length; got != 50 {
		t.Fatalf("length 0 -> %d, want 50", got)
	}
	a.SetMixPreferences(config.MixPreferences{Length: 51})
	if got := a.Snapshot().Cfg.MixPreferences.Length; got != 100 {
		t.Fatalf("length 51 -> %d, want 100", got)
	}
	a.SetMixPreferences(config.MixPreferences{Length: 10})
	if got := a.Snapshot().Cfg.MixPreferences.Length; got != 25 {
		t.Fatalf("length 10 -> %d, want 25", got)
	}

	a.mu.Lock()
	a.librarySongs = []subsonic.Song{
		{ID: "s1", Title: "One", Artist: "A", Genre: "Rock", Duration: 180},
		{ID: "s2", Title: "Two", Artist: "B", Genre: "Jazz", Duration: 180},
		{ID: "s3", Title: "Three", Artist: "C", Genre: "Electronic", Duration: 180},
		{ID: "s4", Title: "Four", Artist: "D", Genre: "Metal", Duration: 180},
		{ID: "s5", Title: "Five", Artist: "E", Genre: "Rock", Duration: 180},
	}
	a.songsLoaded = true
	a.mu.Unlock()
	a.SelectRoute("made")
	if !a.Snapshot().MixesReady {
		t.Fatal("expected mixes generated")
	}
	a.SetMixPreferences(config.MixPreferences{
		TimeOfDay:    false,
		MoodChill:    false,
		MoodFocus:    true,
		MoodFeelGood: false,
		MoodEnergy:   true,
		GenreMixes:   true,
		Discover:     false,
		Genres:       []string{"Rock", "Jazz"},
		Length:       25,
	})
	snap := a.Snapshot()
	if !snap.MixesReady {
		t.Fatal("expected mixes regenerated after preference change")
	}
	if len(discover.FilterByKind(snap.Mixes, discover.KindTime)) != 0 {
		t.Fatalf("time mix generated while disabled: %#v", snap.Mixes)
	}
	if len(discover.FilterByKind(snap.Mixes, discover.KindDiscovery)) != 0 {
		t.Fatalf("discovery mix generated while disabled: %#v", snap.Mixes)
	}
}

func TestHomeSectionOrderMoveAndReset(t *testing.T) {
	a := newTestApp(t)
	a.SetHomeSectionOrder([]string{"recentlyAdded", "bogus", "recentlyAdded", "favoriteSongs"})
	order := a.Snapshot().Cfg.HomeSectionOrder
	if len(order) != len(config.DefaultHomeSectionOrder) || order[0] != "recentlyAdded" || order[1] != "favoriteSongs" {
		t.Fatalf("normalized order = %v", order)
	}
	seen := map[string]bool{}
	for _, id := range order {
		if seen[id] {
			t.Fatalf("duplicate section %q in %v", id, order)
		}
		seen[id] = true
	}
	a.MoveHomeSection("recentlyAdded", 12)
	order = a.Snapshot().Cfg.HomeSectionOrder
	if order[len(order)-1] != "recentlyAdded" {
		t.Fatalf("move to end failed: %v", order)
	}
	a.MoveHomeSection("recentlyAdded", -100)
	order = a.Snapshot().Cfg.HomeSectionOrder
	if order[0] != "recentlyAdded" {
		t.Fatalf("move to start failed: %v", order)
	}
	a.ResetHomeSectionOrder()
	if got := a.Snapshot().Cfg.HomeSectionOrder; !reflect.DeepEqual(got, config.DefaultHomeSectionOrder) {
		t.Fatalf("reset order = %v", got)
	}
	a.SetHomeSectionOrder(nil)
	if got := a.Snapshot().Cfg.HomeSectionOrder; !reflect.DeepEqual(got, config.DefaultHomeSectionOrder) {
		t.Fatalf("empty order = %v", got)
	}
}

func TestFallbackGenresSortAndSplit(t *testing.T) {
	entries := fallbackGenres([]subsonic.Song{
		{ID: "1", Genre: "Rock; Pop"},
		{ID: "2", Genre: "Rock, Jazz"},
		{ID: "3", Genre: "rock / Pop"},
	})
	if len(entries) != 3 {
		t.Fatalf("entries = %#v", entries)
	}
	if entries[0].Value != "Rock" || entries[0].SongCount != 3 {
		t.Fatalf("top genre = %#v", entries[0])
	}
	if entries[1].Value != "Pop" || entries[1].SongCount != 2 || entries[2].Value != "Jazz" || entries[2].SongCount != 1 {
		t.Fatalf("sorted genres = %#v", entries)
	}
}

func TestOfflineModeBlocksNetworkAndPlaybackStream(t *testing.T) {
	a := newTestApp(t)
	a.SetOfflineMode(true)
	if !a.Snapshot().Cfg.OfflineMode {
		t.Fatal("offline mode was not persisted")
	}
	a.mu.Lock()
	_, _, err := a.songStreamLocked(subsonic.Song{ID: "s1"}, 0)
	a.mu.Unlock()
	if err == nil || err.Error() != "offline mode: song is not downloaded" {
		t.Fatalf("offline stream error = %v", err)
	}

	a.mu.Lock()
	a.client = subsonic.NewClient(subsonic.Server{ID: "srv", URL: "http://127.0.0.1:1", Username: "u", Password: "p"})
	a.connected = true
	a.mu.Unlock()

	a.LoadHome()
	home := a.Snapshot().Home
	if home.Loading {
		t.Fatal("home should not load while offline")
	}
	a.LoadPlaylists()
	snap := a.Snapshot()
	if snap.PlaylistsLoading || snap.PlaylistsError != "offline mode" {
		t.Fatalf("offline playlists state: loading=%v error=%q", snap.PlaylistsLoading, snap.PlaylistsError)
	}
	a.StartSearch("query")
	if got := a.Snapshot().Search; got.Loading || got.Error != "offline mode" {
		t.Fatalf("offline search state: %#v", got)
	}
	a.mu.Lock()
	a.startPrefetchLocked()
	if a.prefetchStarted {
		a.mu.Unlock()
		t.Fatal("prefetch should not start while offline")
	}
	if _, err := a.enqueueDownloadsLocked([]subsonic.Song{{ID: "s1"}}, "group", "source"); err == nil || !strings.Contains(err.Error(), "offline") {
		a.mu.Unlock()
		t.Fatalf("offline download error = %v", err)
	}
	a.mu.Unlock()

	a.SetOfflineMode(false)
	if a.Snapshot().Cfg.OfflineMode {
		t.Fatal("offline mode was not disabled")
	}
}

func TestLastfmValidationConfiguredAndDisconnect(t *testing.T) {
	a := newTestApp(t)
	a.ConnectLastfm("   ", "")
	if snap := a.Snapshot(); snap.LastfmConnecting || snap.LastfmError == "" || snap.LastfmConfigured {
		t.Fatalf("empty username snapshot: connecting=%v error=%q", snap.LastfmConnecting, snap.LastfmError)
	}
	a.ConnectLastfm("listener", "")
	snap := a.Snapshot()
	if snap.LastfmError != "API key is required" || snap.LastfmConnecting {
		t.Fatalf("missing API key snapshot: connecting=%v error=%q", snap.LastfmConnecting, snap.LastfmError)
	}
	if err := a.Cfg.Update(func(c *config.Config) { c.LastfmUsername = "listener" }); err != nil {
		t.Fatal(err)
	}
	if err := a.Secrets.Set(secrets.GlobalKey, secrets.Secret{LastfmAPIKey: "key"}); err != nil {
		t.Fatal(err)
	}
	if !a.Snapshot().LastfmConfigured {
		t.Fatal("expected Last.fm configured")
	}
	a.mu.Lock()
	a.lastfmScrobbles = 42
	a.mu.Unlock()
	a.DisconnectLastfm()
	snap = a.Snapshot()
	if snap.LastfmConfigured || snap.LastfmScrobbles != 0 || snap.LastfmError != "" {
		t.Fatalf("disconnect state: %#v", snap)
	}
	if a.Snapshot().Cfg.LastfmUsername != "" || a.Secrets.Get(secrets.GlobalKey).LastfmAPIKey != "" {
		t.Fatal("disconnect did not clear credentials")
	}
}

func TestGeminiKeyLifecycle(t *testing.T) {
	a := newTestApp(t)
	a.SetGeminiKey("  test-key  ")
	snap := a.Snapshot()
	if !snap.GeminiConfigured || a.Secrets.Get(secrets.GlobalKey).GeminiAPIKey != "test-key" {
		t.Fatalf("gemini key not stored: %#v", snap)
	}
	a.RemoveGeminiKey()
	if a.Snapshot().GeminiConfigured {
		t.Fatal("gemini key still configured after removal")
	}
	a.CheckGeminiKey()
	snap = a.Snapshot()
	if snap.GeminiChecking || snap.GeminiCheckOK || snap.GeminiCheckError != "API key is required" {
		t.Fatalf("empty gemini check: %#v", snap)
	}
}

func TestLyricsServerSignIn(t *testing.T) {
	var gotUser, gotPassword, gotRecaptcha string
	var status = http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/login" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Username  string `json:"username"`
			Password  string `json:"password"`
			Recaptcha string `json:"recaptcha"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		gotUser, gotPassword, gotRecaptcha = body.Username, body.Password, body.Recaptcha
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer server.Close()

	a := newTestApp(t)
	a.SetLyricsServerSettings(true, server.URL, "lyrics-user", "lyrics-pass")
	a.TestLyricsServerSignIn()
	waitLyricsDone := time.Now().Add(2 * time.Second)
	var snap Snapshot
	for {
		snap = a.Snapshot()
		if !snap.LyricsServerTesting {
			break
		}
		if time.Now().After(waitLyricsDone) {
			t.Fatal("lyrics sign-in did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !snap.LyricsServerCheckOK || snap.LyricsServerCheckError != "" {
		t.Fatalf("lyrics sign-in state: %#v", snap)
	}
	if gotUser != "lyrics-user" || gotPassword != "lyrics-pass" || gotRecaptcha != "" {
		t.Fatalf("login payload = %q/%q/%q", gotUser, gotPassword, gotRecaptcha)
	}

	status = http.StatusUnauthorized
	a.TestLyricsServerSignIn()
	waitLyricsDone = time.Now().Add(2 * time.Second)
	for {
		snap = a.Snapshot()
		if !snap.LyricsServerTesting {
			break
		}
		if time.Now().After(waitLyricsDone) {
			t.Fatal("lyrics sign-in did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if snap.LyricsServerCheckOK || !strings.Contains(snap.LyricsServerCheckError, "401") {
		t.Fatalf("lyrics failure state: %#v", snap)
	}

	b := newTestApp(t)
	b.SetLyricsServerSettings(true, server.URL, "", "")
	b.TestLyricsServerSignIn()
	snap = b.Snapshot()
	if snap.LyricsServerTesting || snap.LyricsServerCheckOK || snap.LyricsServerCheckError != "not signed in" {
		t.Fatalf("missing lyrics credentials state: %#v", snap)
	}
}

func TestCacheSettingsClearAndBytes(t *testing.T) {
	a := newTestApp(t)
	a.SetCacheSettings(true, 10)
	cfg := a.Snapshot().Cfg
	if !cfg.CacheEnabled || cfg.CacheMaxSizeMB != 512 {
		t.Fatalf("cache settings clamp low = %#v", cfg)
	}
	a.SetCacheSettings(false, 99999)
	cfg = a.Snapshot().Cfg
	if cfg.CacheEnabled || cfg.CacheMaxSizeMB != 8192 {
		t.Fatalf("cache settings clamp high = %#v", cfg)
	}
	a.SetCacheSettings(true, 1024)

	apiDir := filepath.Join(a.Paths.CacheDir, "api")
	if err := os.MkdirAll(apiDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apiDir, "a.json"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.Paths.CacheDir, "cover.bin"), []byte("1234567"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(a.Paths.DownloadsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	downloadFile := filepath.Join(a.Paths.DownloadsDir, "song.mp3")
	if err := os.WriteFile(downloadFile, []byte("download"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := a.CacheSizeBytes(); got != 12 {
		t.Fatalf("cache size = %d, want 12", got)
	}
	if got := a.Snapshot().CacheBytes; got != 12 {
		t.Fatalf("snapshot cache bytes = %d, want 12", got)
	}
	freed := a.ClearCache()
	if freed != 12 {
		t.Fatalf("freed = %d, want 12", freed)
	}
	if got := a.Snapshot(); got.CacheBytes != 0 || got.Note != "Cache cleared." {
		t.Fatalf("post-clear state: bytes=%d note=%q", got.CacheBytes, got.Note)
	}
	if _, err := os.Stat(a.Paths.CacheDir); err != nil {
		t.Fatalf("cache dir should remain: %v", err)
	}
	if _, err := os.Stat(downloadFile); err != nil {
		t.Fatalf("downloads must not be touched: %v", err)
	}
}

func TestLogsAndClear(t *testing.T) {
	a := newTestApp(t)
	a.SetNote("first")
	a.SetNote("first")
	a.SetNote("second")
	snap := a.Snapshot()
	if len(snap.Logs) != 2 || snap.Logs[0].Message != "first" || snap.Logs[1].Message != "second" {
		t.Fatalf("logs = %#v", snap.Logs)
	}
	a.SetNote("")
	if got := len(a.Snapshot().Logs); got != 2 {
		t.Fatalf("empty note should not be logged, logs=%d", got)
	}
	for i := 0; i < 205; i++ {
		a.SetNote("message " + itoa(i))
	}
	logs := a.Snapshot().Logs
	if len(logs) != 200 {
		t.Fatalf("log cap = %d, want 200", len(logs))
	}
	a.ClearLogs()
	snap = a.Snapshot()
	if len(snap.Logs) != 0 || snap.Note != "Logs cleared." {
		t.Fatalf("clear logs state: len=%d note=%q", len(snap.Logs), snap.Note)
	}
	if err := a.OpenURL("file:///etc/passwd"); err == nil {
		t.Fatal("non-http URL should be rejected")
	}
}

func TestReplayGainFactor(t *testing.T) {
	song := &subsonic.Song{ReplayGain: &subsonic.ReplayGainInfo{TrackGain: -6}}
	if got := replayGainFactor(song, false); got != 1 {
		t.Fatalf("disabled factor = %v", got)
	}
	if got := replayGainFactor(song, true); math.Abs(got-0.501187) > 0.001 {
		t.Fatalf("track gain factor = %v", got)
	}
	album := &subsonic.Song{ReplayGain: &subsonic.ReplayGainInfo{AlbumGain: -12}}
	if got := replayGainFactor(album, true); math.Abs(got-0.251188) > 0.001 {
		t.Fatalf("album gain factor = %v", got)
	}
	boost := &subsonic.Song{ReplayGain: &subsonic.ReplayGainInfo{TrackGain: 6}}
	if got := replayGainFactor(boost, true); got != 1 {
		t.Fatalf("boost should be clamped to 1, got %v", got)
	}
	quiet := &subsonic.Song{ReplayGain: &subsonic.ReplayGainInfo{TrackGain: -100}}
	if got := replayGainFactor(quiet, true); got != 0.05 {
		t.Fatalf("negative clamp = %v", got)
	}
	if got := replayGainFactor(&subsonic.Song{}, true); got != 1 {
		t.Fatalf("missing replaygain = %v", got)
	}
}

func TestLogoutClearsStateAndServerSecrets(t *testing.T) {
	a := newTestApp(t)
	if err := a.Cfg.Update(func(c *config.Config) {
		c.Servers = []subsonic.Server{{ID: "s1", URL: "http://example", Username: "u"}}
		c.CurrentServer = "s1"
		c.LastQueue = []subsonic.Song{{ID: "song1"}}
		c.LastTrack = 1
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.Secrets.Set("s1", secrets.Secret{Password: "pw"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Secrets.Set(secrets.GlobalKey, secrets.Secret{GeminiAPIKey: "keep"}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.connected = true
	a.server = subsonic.Server{ID: "s1", URL: "http://example", Username: "u"}
	a.client = subsonic.NewClient(a.server)
	a.librarySongs = []subsonic.Song{{ID: "song1"}}
	a.songsLoaded = true
	a.mu.Unlock()

	a.Logout()
	snap := a.Snapshot()
	if snap.Connected || snap.Route.Name != "home" || snap.Note != "Logged out." {
		t.Fatalf("logout snapshot: connected=%v route=%q note=%q", snap.Connected, snap.Route.Name, snap.Note)
	}
	if len(snap.Cfg.Servers) != 0 || snap.Cfg.CurrentServer != "" || len(snap.Cfg.LastQueue) != 0 || snap.Cfg.LastTrack != 0 {
		t.Fatalf("logout config: %#v", snap.Cfg)
	}
	if len(snap.LibrarySongs) != 0 || snap.SongsLoaded || snap.CurrentSong != nil {
		t.Fatalf("logout did not clear runtime state")
	}
	if a.ClientForUI() != nil {
		t.Fatal("client should be nil after logout")
	}
	if got := a.Secrets.Get("s1"); got.Password != "" {
		t.Fatalf("server secret was not deleted: %#v", got)
	}
	if got := a.Secrets.Get(secrets.GlobalKey).GeminiAPIKey; got != "keep" {
		t.Fatalf("global secret was touched: %q", got)
	}
}
