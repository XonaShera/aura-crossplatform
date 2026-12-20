package gioapp

import (
	"image"
	"strings"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func radarTestReleaseFixture() appcore.RadarRelease {
	return appcore.RadarRelease{
		ID:       "777",
		Title:    "Roses",
		Artist:   subsonic.ArtistRef{ID: "ar1", Name: "Zaoui"},
		Released: "2026-09-20",
		Type:     "single",
		Cover:    "https://cdn.example/250x250-cover.jpg",
		Link:     "https://www.deezer.com/album/777",
	}
}

func radarTestTracks() []appcore.RadarTrack {
	return []appcore.RadarTrack{
		{ID: 1, Title: "Roses", Duration: 180, Preview: "https://cdn.example/preview-1.mp3", TrackPosition: 1, Artist: "Zaoui"},
		{ID: 2, Title: "Petals", Duration: 170, Preview: "https://cdn.example/preview-2.mp3", TrackPosition: 2, Artist: "Zaoui"},
	}
}

func renderRadarBody(t *testing.T, u *UI, snap appcore.Snapshot, w, h int) {
	t.Helper()
	u.frameID++
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)),
	}
	th := makeTheme(snap)
	body := u.radarBody(snap, th)
	body(gtx)
}

func TestRadarDisplayHelpers(t *testing.T) {
	release := radarTestReleaseFixture()
	release.Credits = []string{"Zaoui", "Loote"}
	if got := radarTypeLabel(release); got != "Single" {
		t.Fatalf("type label = %q, want Single", got)
	}
	if got := radarDateLabel(release.Released, true); got != "20 September 2026" {
		t.Fatalf("date label = %q", got)
	}
	if got := radarDateLabel(release.Released, false); got != "20 September" {
		t.Fatalf("short date label = %q", got)
	}
	if got := radarDateLabel("not-a-date", true); got != "not-a-date" {
		t.Fatalf("invalid date label = %q", got)
	}
	details := radarReleaseDetails(release, 2, true)
	for _, want := range []string{"Zaoui & Loote", "Single", "20 September", "2 to get"} {
		if !strings.Contains(details, want) {
			t.Fatalf("details = %q, missing %q", details, want)
		}
	}
	meta := radarReleaseMeta(release, 2, true, radarTestTracks())
	for _, want := range []string{"Single", "20 September 2026", "2 songs", "5 min", "2 to get"} {
		if !strings.Contains(meta, want) {
			t.Fatalf("meta = %q, missing %q", meta, want)
		}
	}
	if radarCoverID(release) != "https://cdn.example/1000x1000-cover.jpg" {
		t.Fatalf("cover id = %q", radarCoverID(release))
	}
	release.Cover = "https://cdn.example/images/cover//blank.jpg"
	if radarCoverID(release) != "" {
		t.Fatalf("blank cover should use placeholder, got %q", radarCoverID(release))
	}
}

func TestRadarBodyStatesRenderDarkLightAndNarrow(t *testing.T) {
	defer applyThemePalette(false)
	release := radarTestReleaseFixture()
	tracks := radarTestTracks()
	states := []struct {
		name       string
		appearance string
		w, h       int
		releaseID  string
		setup      func(*appcore.Snapshot)
		wantKeys   []string
	}{
		{
			name: "disabled", appearance: "dark", w: 900, h: 700,
			setup:    func(s *appcore.Snapshot) { s.Cfg.RadarEnabled = false },
			wantKeys: []string{"radar:open-settings"},
		},
		{
			name: "loading", appearance: "light", w: 900, h: 700,
			setup:    func(s *appcore.Snapshot) { s.Cfg.RadarEnabled = true; s.Radar.Loading = true },
			wantKeys: []string{"radar:refresh"},
		},
		{
			name: "error", appearance: "dark", w: 360, h: 640,
			setup: func(s *appcore.Snapshot) {
				s.Cfg.RadarEnabled = true
				s.Radar.Loaded = true
				s.Radar.Error = "Deezer couldn't be reached"
			},
			wantKeys: []string{"radar:refresh"},
		},
		{
			name: "empty", appearance: "light", w: 360, h: 640,
			setup: func(s *appcore.Snapshot) {
				s.Cfg.RadarEnabled = true
				s.Radar.Loaded = true
			},
			wantKeys: []string{"radar:refresh"},
		},
		{
			name: "list", appearance: "dark", w: 900, h: 700,
			setup: func(s *appcore.Snapshot) {
				s.Cfg.RadarEnabled = true
				s.Radar.Loaded = true
				s.Radar.Releases = []appcore.RadarRelease{release}
				s.Radar.InLibrary = map[string][]subsonic.Song{"777": {{ID: "s1", Title: "Roses"}}}
				s.Radar.Lacking = map[string]int{"777": 1}
			},
			wantKeys: []string{"radar:refresh", "radar:list-actions:0", "radar:list-actions:1", "radar:release:777"},
		},
		{
			name: "detail loading", appearance: "light", w: 360, h: 640, releaseID: "777",
			setup: func(s *appcore.Snapshot) {
				s.Cfg.RadarEnabled = true
				s.Radar.Loaded = true
				s.Radar.Releases = []appcore.RadarRelease{release}
				s.Radar.TrackLoading = map[string]bool{"777": true}
			},
			wantKeys: []string{"radar:detail:back", "radar:detail:artist", "radar:detail-actions:0"},
		},
		{
			name: "detail tracks", appearance: "dark", w: 900, h: 720, releaseID: "777",
			setup: func(s *appcore.Snapshot) {
				s.Cfg.RadarEnabled = true
				s.Radar.Loaded = true
				s.Radar.Releases = []appcore.RadarRelease{release}
				s.Radar.TrackLists = map[string][]appcore.RadarTrack{"777": tracks}
				s.Radar.InLibrary = map[string][]subsonic.Song{"777": {{ID: "s1", Title: "Roses", Artist: "Zaoui"}}}
				s.Radar.Lacking = map[string]int{"777": 1}
			},
			wantKeys: []string{"radar:detail:back", "radar:detail:artist", "radar:detail-actions:0", "radar:track:777:1", "radar:track:777:2"},
		},
	}
	for _, tc := range states {
		t.Run(tc.name, func(t *testing.T) {
			u, core := newTrackInfoTestUI(t)
			snap := core.Snapshot()
			snap.Route = appcore.RouteState{Name: "radar", Title: "Radar"}
			snap.Cfg.Appearance = tc.appearance
			snap.Accent = "#FF2E54"
			snap.AccentR, snap.AccentG, snap.AccentB = 1, 0.18, 0.33
			snap.Radar = appcore.RadarState{}
			if tc.setup != nil {
				tc.setup(&snap)
			}
			u.radarReleaseID = tc.releaseID
			renderRadarBody(t, u, snap, tc.w, tc.h)
			for _, key := range tc.wantKeys {
				if u.clicks[key] == nil {
					t.Fatalf("expected clickable key %q to be laid out; keys: %v", key, clickKeys(u))
				}
			}
		})
	}
}

func clickKeys(u *UI) []string {
	out := make([]string, 0, len(u.clicks))
	for key := range u.clicks {
		out = append(out, key)
	}
	return out
}

func TestSyncRadarSelectionClearsInvalidState(t *testing.T) {
	u, core := newTrackInfoTestUI(t)
	snap := core.Snapshot()
	snap.Cfg.RadarEnabled = true
	snap.Route = appcore.RouteState{Name: "radar"}
	snap.Radar = appcore.RadarState{
		Loaded:   true,
		Releases: []appcore.RadarRelease{radarTestReleaseFixture()},
	}
	u.radarReleaseID = "777"
	u.syncRadarSelection(snap)
	if u.radarReleaseID != "777" {
		t.Fatalf("valid selection was cleared: %q", u.radarReleaseID)
	}

	snap.Cfg.RadarEnabled = false
	u.syncRadarSelection(snap)
	if u.radarReleaseID != "" {
		t.Fatal("selection should clear when radar is disabled")
	}

	snap.Cfg.RadarEnabled = true
	snap.Route = appcore.RouteState{Name: "home"}
	u.radarReleaseID = "777"
	u.syncRadarSelection(snap)
	if u.radarReleaseID != "" {
		t.Fatal("selection should clear when leaving radar")
	}

	snap.Route = appcore.RouteState{Name: "radar"}
	snap.Radar.Releases = nil
	u.radarReleaseID = "missing"
	u.syncRadarSelection(snap)
	if u.radarReleaseID != "" {
		t.Fatal("selection should clear when release is gone")
	}
}

func TestSettingsRadarPaneShowsUnfollowedArtists(t *testing.T) {
	defer applyThemePalette(false)
	u, core := newTrackInfoTestUI(t)
	snap := core.Snapshot()
	snap.Cfg.RadarEnabled = true
	snap.Radar.Unfollowed = []subsonic.ArtistRef{{ID: "ar1", Name: "Zaoui"}}
	th := makeTheme(snap)
	u.frameID++
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(700, 600)),
	}
	pane := u.settingsRadarPane(snap, th)
	pane(gtx)
	for _, key := range []string{"settings:radar:on-home", "settings:radar:follow:0"} {
		if u.clicks[key] == nil {
			t.Fatalf("expected settings key %q; keys: %v", key, clickKeys(u))
		}
	}
}
