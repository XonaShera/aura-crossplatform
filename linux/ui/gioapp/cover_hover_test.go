package gioapp

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestCoverPlayButtonGeometry(t *testing.T) {
	for _, cover := range []int{70, 140, 300} {
		size := coverPlayButtonSize(cover)
		if size < 28 || size > 46 {
			t.Fatalf("cover %d: button size %d out of range", cover, size)
		}
		coverRect := image.Rect(10, 20, 10+cover, 20+cover)
		btn := coverPlayButtonRect(coverRect, cover)
		if btn.Dx() != btn.Dy() || btn.Dx() != size {
			t.Fatalf("cover %d: button rect %v not square size %d", cover, btn, size)
		}
		if !btn.In(coverRect) {
			t.Fatalf("cover %d: button rect %v outside cover %v", cover, btn, coverRect)
		}
		if absInt((btn.Min.X+btn.Max.X)/2-(coverRect.Min.X+coverRect.Max.X)/2) > 1 ||
			absInt((btn.Min.Y+btn.Max.Y)/2-(coverRect.Min.Y+coverRect.Max.Y)/2) > 1 {
			t.Fatalf("cover %d: button rect %v not centered in %v", cover, btn, coverRect)
		}
	}

	// Tiny covers clamp the button to the cover instead of overflowing it.
	small := image.Rect(0, 0, 20, 20)
	if btn := coverPlayButtonRect(small, 20); !btn.In(small) || btn.Dx() != 20 {
		t.Fatalf("small cover button rect = %v", btn)
	}
}

func TestClearStaleClickStates(t *testing.T) {
	ui := &UI{
		clicks:  map[string]*clickArea{},
		frameID: 7,
	}
	active := &clickArea{hovered: true, pressed: true, pid: 1, clicked: true, frame: 7}
	stale := &clickArea{hovered: true, pressed: true, pid: 2, clicked: true, rightClicked: true, frame: 6}
	ui.clicks["active"] = active
	ui.clicks["stale"] = stale

	ui.clearStaleClickStates()

	if !active.hovered || !active.pressed || !active.clicked {
		t.Fatalf("active click state was cleared: %+v", active)
	}
	if stale.hovered || stale.pressed || stale.pid != 0 || stale.clicked || stale.rightClicked {
		t.Fatalf("stale click state survived: %+v", stale)
	}
}

func TestCoverHoverPlayButtonClicks(t *testing.T) {
	run := func(t *testing.T, clickAt f32.Point, wantCard, wantPlay int) {
		t.Helper()
		th := uiTheme{
			accent:   color.NRGBA{R: 0x88, G: 0x55, B: 0xEE, A: 0xFF},
			accentFg: color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		}
		u := &UI{clicks: map[string]*clickArea{}, images: newImageStore()}
		var router input.Router
		cardClicks, playClicks := 0, 0
		render := func(dt time.Duration) {
			u.frameID++
			u.frameDT = dt
			u.advanceHover()
			defer u.clearStaleClickStates()
			var ops op.Ops
			gtx := layout.Context{
				Ops:         &ops,
				Source:      router.Source(),
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(image.Pt(200, 200)),
			}
			nestedPlay := false
			_, c := u.clickable(gtx, "card", func(g layout.Context) layout.Dimensions {
				hover := u.clickState("card").hoverT()
				if u.coverPlayOverlay(g, "card:play", image.Rect(0, 0, 200, 200), 200, th, false, hover, func() {
					playClicks++
				}) {
					nestedPlay = true
				}
				return layout.Dimensions{Size: image.Pt(200, 200)}
			}, nil)
			if c.clicked && !nestedPlay {
				cardClicks++
			}
			router.Frame(&ops)
		}

		render(0) // register the card hit area
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(100, 100)})
		render(0) // consume hover
		if !u.clickState("card").hovered {
			t.Fatal("card did not become hovered")
		}
		render(200 * time.Millisecond) // finish hover-in, layouts the nested play button
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: clickAt})
		render(0)
		router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: clickAt})
		render(0)

		if cardClicks != wantCard || playClicks != wantPlay {
			t.Fatalf("click at %v: card=%d play=%d, want card=%d play=%d", clickAt, cardClicks, playClicks, wantCard, wantPlay)
		}
	}

	t.Run("play button", func(t *testing.T) {
		run(t, f32.Pt(100, 100), 0, 1)
	})
	t.Run("cover outside button", func(t *testing.T) {
		run(t, f32.Pt(15, 100), 1, 0)
	})
}

func TestHoverAnimationEasesInAndOut(t *testing.T) {
	u := &UI{clicks: map[string]*clickArea{}}
	c := u.clickState("hover")
	if c.hoverT() != 0 {
		t.Fatal("fresh hover state should be fully faded out")
	}
	// Hover in progresses smoothly instead of snapping to full strength.
	c.hovered = true
	u.frameDT = 40 * time.Millisecond
	first := u.stepHover(&c.hoverAmt, c.hovered)
	if first <= 0 || first >= 1 {
		t.Fatalf("first hover step = %v, want eased value strictly between 0 and 1", first)
	}
	mid := u.stepHover(&c.hoverAmt, c.hovered)
	if mid <= first || mid >= 1 {
		t.Fatalf("second hover step = %v, want larger value still below 1", mid)
	}
	u.frameDT = 200 * time.Millisecond
	if full := u.stepHover(&c.hoverAmt, c.hovered); full != 1 {
		t.Fatalf("hover after long step = %v, want 1", full)
	}
	// Hover out animates the same way back to 0.
	c.hovered = false
	u.frameDT = 40 * time.Millisecond
	out := u.stepHover(&c.hoverAmt, c.hovered)
	if out <= 0 || out >= 1 {
		t.Fatalf("first hover-out step = %v, want value strictly between 0 and 1", out)
	}
	u.frameDT = 200 * time.Millisecond
	if gone := u.stepHover(&c.hoverAmt, c.hovered); gone != 0 {
		t.Fatalf("hover-out after long step = %v, want 0", gone)
	}
}

func TestHoverBlurIsCached(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cover.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			c := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			if (x/6+y/6)%2 == 0 {
				c = color.NRGBA{G: 200, B: 255, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	store := newImageStore()
	if base := store.cover(path); base == nil {
		t.Fatal("base cover did not decode")
	}
	first := store.hoverBlurred(path)
	if first == nil {
		t.Fatal("hover blur was not created")
	}
	if first.size != image.Pt(hoverBlurSize, hoverBlurSize) {
		t.Fatalf("hover blur size = %v, want %d", first.size, hoverBlurSize)
	}
	second := store.hoverBlurred(path)
	if first != second {
		t.Fatal("hover blur was not served from cache")
	}
	if store.hoverBlurred(filepath.Join(dir, "missing.png")) != nil {
		t.Fatal("missing cover should not produce a hover blur")
	}
}
