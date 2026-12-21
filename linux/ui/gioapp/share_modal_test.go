package gioapp

import (
	"image"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/songlink"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestDrawShareModalLayoutsRowsAndCloses(t *testing.T) {
	defer applyThemePalette(false)
	song := subsonic.Song{ID: "s1", Title: "Cool Song", Artist: "Alesso"}
	links := songlink.SongLinks{
		PageURL:    "https://song.link/i/99",
		Spotify:    &songlink.PlatformLink{URL: "https://open.spotify.com/search/Cool", IsSearch: true},
		AppleMusic: &songlink.PlatformLink{URL: "https://music.apple.com/x"},
	}
	for _, tc := range []struct {
		name       string
		appearance string
		w, h       int
		loading    bool
	}{
		{name: "loading", appearance: "dark", w: 900, h: 700, loading: true},
		{name: "loaded", appearance: "dark", w: 900, h: 700},
		{name: "light", appearance: "light", w: 900, h: 700},
		{name: "narrow", appearance: "dark", w: 360, h: 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, core := newTrackInfoTestUI(t)
			u.shareOpen = true
			u.shareSong = song
			snap := core.Snapshot()
			snap.Cfg.Appearance = tc.appearance
			snap.Share = appcore.ShareState{SongID: song.ID, Loading: tc.loading, Links: links}
			th := makeTheme(snap)
			u.frameID++
			var ops op.Ops
			gtx := layout.Context{
				Ops:         &ops,
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(image.Pt(tc.w, tc.h)),
			}
			u.drawShareModal(gtx, snap, th, tc.w, tc.h)
			if u.clicks["sharemodal:done"] == nil {
				t.Fatal("Done button was not laid out")
			}
			if u.clicks["sharemodal:backdrop"] == nil {
				t.Fatal("backdrop was not laid out")
			}
			if !tc.loading && u.clicks["share:copy:spotify"] == nil {
				t.Fatal("copy button was not laid out")
			}
			rect := modalRect(tc.w, tc.h, 460, 540)
			if rect.Min.X < 0 || rect.Min.Y < 0 || rect.Max.X > tc.w || rect.Max.Y > tc.h {
				t.Fatalf("modal rect %v does not fit in %dx%d", rect, tc.w, tc.h)
			}
		})
	}
}

func TestShareModalCopyButtonCopiesWithoutOpeningRow(t *testing.T) {
	defer applyThemePalette(false)
	song := subsonic.Song{ID: "s1", Title: "Cool Song", Artist: "Alesso"}
	u, core := newTrackInfoTestUI(t)
	u.shareOpen = true
	u.shareSong = song
	snap := core.Snapshot()
	snap.Share = appcore.ShareState{
		SongID: song.ID,
		Links: songlink.SongLinks{
			Spotify: &songlink.PlatformLink{URL: "https://open.spotify.com/search/Cool", IsSearch: true},
		},
	}
	th := makeTheme(snap)
	const W, H = 900, 700
	rect := modalRect(W, H, 460, 540)
	// First row copy button: panel pad 16 + row copy right inset 12 + 32/2.
	copyAt := f32.Pt(float32(rect.Min.X+460-16-12-16), float32(rect.Min.Y+40+4+28))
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
		u.drawShareModal(gtx, snap, th, W, H)
		router.Frame(&ops)
	}
	render()
	router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: copyAt})
	render()
	router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: copyAt})
	render()
	got := core.Snapshot()
	if got.ClipboardText != "https://open.spotify.com/search/Cool" {
		t.Fatalf("clipboard = %q", got.ClipboardText)
	}
	if u.shareCopiedPlatform != "spotify" {
		t.Fatalf("copied platform = %q", u.shareCopiedPlatform)
	}
}

func TestOpenAlbumShareModalUsesAlbumNamespace(t *testing.T) {
	defer applyThemePalette(false)
	album := subsonic.Album{ID: "al1", Name: "Discovery", Artist: "Daft Punk"}
	u, core := newTrackInfoTestUI(t)
	u.openAlbumShareModal(album)
	if !u.shareOpen {
		t.Fatal("share modal should be open")
	}
	if u.shareKey != "album:al1" {
		t.Fatalf("shareKey = %q, want %q", u.shareKey, "album:al1")
	}
	snap := core.Snapshot()
	snap.Share = appcore.ShareState{
		SongID:  "album:al1",
		Loading: false,
		Links: songlink.SongLinks{
			PageURL: "https://album.link/i/1440818015",
		},
	}
	th := makeTheme(snap)
	u.frameID++
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(900, 700)),
	}
	u.drawShareModal(gtx, snap, th, 900, 700)
	if u.clicks["share:copy:universal"] == nil {
		t.Fatal("universal album link copy button was not laid out")
	}
	u.closeShareModal()
	if u.shareOpen || u.shareKey != "" {
		t.Fatalf("closeShareModal did not reset state: open=%v key=%q", u.shareOpen, u.shareKey)
	}
}
