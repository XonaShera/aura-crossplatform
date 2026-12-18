package gioapp

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/adrbn/aura/linux/internal/appcore"
	"github.com/adrbn/aura/linux/internal/playback"
	"github.com/adrbn/aura/linux/internal/subsonic"
	"github.com/adrbn/aura/linux/ui/i18n"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
)

func volumeFromSlider(pos float64) float64 {
	if pos <= 0 {
		return 0
	}
	if pos > 100 {
		pos = 100
	}
	db := -40 * (1 - pos/100)
	return math.Pow(10, db/20)
}

func sliderFromVolume(gain float64) float64 {
	if gain <= 0 {
		return 0
	}
	if gain > 1 {
		gain = 1
	}
	db := 20 * math.Log10(gain)
	x := (db + 40) / 40
	if x < 0 {
		x = 0
	}
	if x > 1 {
		x = 1
	}
	return x * 100
}

func (u *UI) placedButton(gtx layout.Context, key string, r image.Rectangle, spec buttonSpec, th uiTheme, fn func()) {
	withRect(gtx, r, func(g layout.Context) layout.Dimensions {
		u.button(g, key, spec, th, fn)
		return layout.Dimensions{Size: r.Size()}
	})
}

func (u *UI) toggleQueue() {
	u.queueOpen = !u.queueOpen
	if u.queueOpen {
		u.lyricsOpen = false
	}
	u.serverMenuOpen = false
	u.trackMenuOpen = false
}

func (u *UI) toggleLyrics() {
	u.lyricsOpen = !u.lyricsOpen
	if u.lyricsOpen {
		u.queueOpen = false
		u.core.EnsureLyrics()
	}
	u.serverMenuOpen = false
	u.trackMenuOpen = false
}

func (u *UI) drawPlayerBar(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	prevLight := lightThemeActive
	applyThemePalette(false)
	defer applyThemePalette(prevLight)
	// The floor of the window: a near-opaque black wash with a hairline top edge.
	fillRect(gtx, image.Rect(0, 0, W, H), color.NRGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xFA})
	fillRect(gtx, image.Rect(0, 0, W, 1), whiteA(0x18))

	pad := gtx.Dp(unit.Dp(22))
	showText := W >= gtx.Dp(unit.Dp(900))
	showVolume := W >= gtx.Dp(unit.Dp(1080))
	flank := gtx.Dp(unit.Dp(336))
	if W < gtx.Dp(unit.Dp(1180)) {
		flank = gtx.Dp(unit.Dp(220))
	}
	if W < gtx.Dp(unit.Dp(940)) {
		flank = gtx.Dp(unit.Dp(104))
		showText = false
	}
	if W < gtx.Dp(unit.Dp(800)) {
		flank = gtx.Dp(unit.Dp(84))
	}
	if 2*flank+2*pad+gtx.Dp(unit.Dp(320)) > W {
		flank = maxInt(gtx.Dp(unit.Dp(84)), (W-gtx.Dp(unit.Dp(360)))/2)
	}

	// --- Left: artwork, title/artist, favourite ---
	coverSize := gtx.Dp(unit.Dp(72))
	if coverSize > H-gtx.Dp(unit.Dp(16)) {
		coverSize = maxInt(gtx.Dp(unit.Dp(44)), H-gtx.Dp(unit.Dp(16)))
	}
	infoW := flank
	if !showText {
		infoW = minInt(flank, coverSize+8)
	}
	withRect(gtx, image.Rect(pad, 0, pad+infoW, H), func(g layout.Context) layout.Dimensions {
		_, c := u.clickable(g, "bar:info", func(ig layout.Context) layout.Dimensions {
			song := snap.CurrentSong
			title := i18n.T("Nothing playing")
			artist := i18n.T("Pick a track to start listening")
			coverTitle, coverKey, coverID := "Aura", "Aura", ""
			if song != nil {
				title = song.Title
				if title == "" {
					title = i18n.T("Unknown title")
				}
				artist = song.Artist
				if artist == "" {
					artist = i18n.T("Unknown artist")
				}
				coverTitle = song.Album
				if coverTitle == "" {
					coverTitle = title
				}
				coverKey = song.AlbumID
				if coverKey == "" {
					coverKey = song.ID
				}
				coverID = appcore.CoverIDForSong(*song)
			}
			cy := (H - coverSize) / 2
			fillRRect(ig, image.Rect(2, cy+3, coverSize+2, cy+coverSize+3), gtx.Dp(unit.Dp(10)), color.NRGBA{R: 0, G: 0, B: 0, A: 0x50})
			withRect(ig, image.Rect(0, cy, coverSize, cy+coverSize), func(cg layout.Context) layout.Dimensions {
				u.drawCover(cg, coverTitle, coverKey, coverID, coverSize, gtx.Dp(unit.Dp(9)))
				return layout.Dimensions{Size: image.Pt(coverSize, coverSize)}
			})
			if showText {
				tx := coverSize + gtx.Dp(unit.Dp(14))
				textW := gtx.Dp(unit.Dp(200))
				u.drawTextRow(ig, image.Rect(tx, H/2-gtx.Sp(15), tx+textW, H/2+gtx.Sp(2)), title, textOptions{size: 15, color: colText, bold: true})
				u.drawTextRow(ig, image.Rect(tx, H/2+gtx.Sp(3), tx+textW, H/2+gtx.Sp(21)), artist, textOptions{size: 13, color: colTextDim})
				heartSize := 26
				hx := tx + textW + gtx.Dp(unit.Dp(4))
				if hx+heartSize <= infoW {
					withRect(ig, image.Rect(hx, (H-heartSize)/2, hx+heartSize, (H+heartSize)/2), func(hg layout.Context) layout.Dimensions {
						starred := false
						if song != nil {
							if v, ok := snap.FavOverrides[song.ID]; ok {
								starred = v
							} else {
								starred = song.Starred != ""
							}
						}
						tint := colTextDim
						if starred {
							tint = th.accent
						}
						_, hc := u.clickable(hg, "bar:fav", func(fg layout.Context) layout.Dimensions {
							u.drawIconTintCentered(fg, image.Rect(0, 0, heartSize, heartSize), "heart", 16, tint)
							return layout.Dimensions{Size: image.Pt(heartSize, heartSize)}
						}, func(fg layout.Context, sz image.Point, c *clickArea) {
							if c.hovered {
								fillRRect(fg, image.Rectangle{Max: sz}, heartSize/2, whiteA(0x14))
							}
						})
						if hc.clicked && song != nil && song.ID != "" {
							u.core.ToggleFavorite(*song)
						}
						return layout.Dimensions{Size: image.Pt(heartSize, heartSize)}
					})
				}
			}
			return layout.Dimensions{Size: image.Pt(infoW, H)}
		}, nil)
		if c.rightClicked && snap.CurrentSong != nil {
			u.openTrackMenu(*snap.CurrentSong)
		}
		if c.clicked {
			u.nowPlayingOpen = true
			u.core.EnsureLyrics()
		}
		return layout.Dimensions{Size: image.Pt(infoW, H)}
	})

	// --- Centre: transport + scrubber ---
	centerX := pad + flank + gtx.Dp(unit.Dp(16))
	centerW := W - 2*(pad+flank+gtx.Dp(unit.Dp(16)))
	if centerW < gtx.Dp(unit.Dp(260)) {
		centerW = gtx.Dp(unit.Dp(260))
		centerX = (W - centerW) / 2
	}
	if centerW > gtx.Dp(unit.Dp(760)) {
		centerW = gtx.Dp(unit.Dp(760))
		centerX = (W - centerW) / 2
	}
	btnSize := gtx.Dp(unit.Dp(30))
	playSize := gtx.Dp(unit.Dp(36))
	gap := gtx.Dp(unit.Dp(20))
	totalBtns := btnSize*4 + playSize + gap*4
	bx := centerX + (centerW-totalBtns)/2
	totalH := playSize + gtx.Dp(unit.Dp(8)) + gtx.Dp(unit.Dp(22))
	startY := (H - totalH) / 2
	by := startY + (playSize-btnSize)/2

	iconBtn := func(key, icon string, active bool, tintActive color.NRGBA, fn func()) {
		tint := colTextDim
		if active {
			tint = tintActive
		}
		spec := buttonSpec{Icon: icon, IconSize: 18, W: btnSize, H: btnSize, Flat: true, HasIconTint: true, IconTint: tint}
		u.placedButton(gtx, key, image.Rect(bx, by, bx+btnSize, by+btnSize), spec, th, fn)
		bx += btnSize + gap
	}
	iconBtn("player:shuffle", "shuffle", snap.Shuffle, th.accent, func() { u.core.ToggleShuffle() })
	iconBtn("player:prev", "prev", false, th.accent, func() { u.core.PrevTrack() })

	playIcon := "play"
	if snap.Playing {
		playIcon = "pause"
	}
	playDisabled := snap.CurrentSong == nil && len(snap.Queue) == 0
	playBg := colText
	playFg := colBase
	if playDisabled {
		playBg.A = 0x66
		playFg.A = 0x80
	}
	playSpec := buttonSpec{Icon: playIcon, IconSize: 18, W: playSize, H: playSize, Round: true, HasBgColor: true, BgColor: playBg, HasIconTint: true, IconTint: playFg}
	u.placedButton(gtx, "player:play", image.Rect(bx, startY, bx+playSize, startY+playSize), playSpec, th, func() { u.core.TogglePlay() })
	bx += playSize + gap

	iconBtn("player:next", "next", false, th.accent, func() { u.core.NextTrack() })
	repeatIcon := "repeat"
	if snap.Repeat == playback.RepeatOne {
		repeatIcon = "repeat-one"
	}
	iconBtn("player:repeat", repeatIcon, snap.Repeat != playback.RepeatOff, th.accent, func() { u.core.CycleRepeat() })

	// Scrubber: elapsed left, time remaining right.
	scrubY := startY + playSize + gtx.Dp(unit.Dp(8))
	scrubH := gtx.Dp(unit.Dp(22))
	timeW := gtx.Dp(unit.Dp(44))
	posMS := snap.PositionMS
	durMS := snap.DurationMS
	if durMS <= 0 && snap.CurrentSong != nil {
		durMS = int64(snap.CurrentSong.Duration) * 1000
	}
	remaining := durMS - posMS
	if remaining < 0 {
		remaining = 0
	}
	withRect(gtx, image.Rect(centerX, scrubY, centerX+timeW, scrubY+scrubH), func(g layout.Context) layout.Dimensions {
		u.drawTextRow(g, image.Rect(0, 0, timeW, scrubH), formatMillis(posMS), textOptions{size: 12, color: colTextDim, align: text.End})
		return layout.Dimensions{Size: image.Pt(timeW, scrubH)}
	})
	sliderX := centerX + timeW + gtx.Dp(unit.Dp(10))
	sliderW := centerW - 2*timeW - gtx.Dp(unit.Dp(20))
	if sliderW > 10 {
		withRect(gtx, image.Rect(sliderX, scrubY, sliderX+sliderW, scrubY+scrubH), func(g layout.Context) layout.Dimensions {
			u.drawSlider(g, "player:progress", sliderW, scrubH, float32(snap.Fraction), th, snap.CurrentSong != nil, nil, func(f float32) {
				u.core.SeekFraction(float64(f))
			})
			return layout.Dimensions{Size: image.Pt(sliderW, scrubH)}
		})
	}
	withRect(gtx, image.Rect(centerX+centerW-timeW, scrubY, centerX+centerW, scrubY+scrubH), func(g layout.Context) layout.Dimensions {
		u.drawTextRow(g, image.Rect(0, 0, timeW, scrubH), "-"+formatMillis(remaining), textOptions{size: 12, color: colTextDim})
		return layout.Dimensions{Size: image.Pt(timeW, scrubH)}
	})

	// --- Right: lyrics, queue, fullscreen, volume ---
	rightX := W - pad - flank
	volumeW := gtx.Dp(unit.Dp(122))
	volumeShown := showVolume && flank > volumeW+gtx.Dp(unit.Dp(130))
	rightBtn := gtx.Dp(unit.Dp(34))
	rightGap := gtx.Dp(unit.Dp(8))
	icons := []struct {
		key    string
		icon   string
		active bool
		fn     func()
	}{
		{"player:lyrics", "lyrics", u.lyricsOpen || u.nowPlayingOpen, func() { u.toggleLyrics() }},
		{"player:queue", "queue", u.queueOpen, func() { u.toggleQueue() }},
		{"player:fullscreen", "fullscreen", u.nowPlayingOpen, func() {
			u.nowPlayingOpen = true
			u.core.EnsureLyrics()
		}},
	}
	groupW := len(icons)*rightBtn + (len(icons)-1)*rightGap
	if volumeShown {
		groupW += volumeW + gtx.Dp(unit.Dp(12))
	}
	gx := rightX + flank - groupW
	gy := (H - rightBtn) / 2
	for i, it := range icons {
		tint := colTextDim
		if it.active {
			tint = th.accent
		}
		u.placedButton(gtx, it.key, image.Rect(gx, gy, gx+rightBtn, gy+rightBtn), buttonSpec{Icon: it.icon, IconSize: 19, W: rightBtn, H: rightBtn, Flat: true, HasIconTint: true, IconTint: tint}, th, it.fn)
		gx += rightBtn
		if i != len(icons)-1 {
			gx += rightGap
		}
	}
	if volumeShown {
		gx += gtx.Dp(unit.Dp(12))
		withRect(gtx, image.Rect(gx, 0, gx+volumeW, H), func(g layout.Context) layout.Dimensions {
			u.drawVolumeControl(g, "player:volume", snap, th, volumeW, H)
			return layout.Dimensions{Size: image.Pt(volumeW, H)}
		})
	}
}

func (u *UI) drawVolumeControl(gtx layout.Context, key string, snap appcore.Snapshot, th uiTheme, W, H int) {
	iconSize := 15
	sliderH := gtx.Dp(unit.Dp(26))
	iconY := (H - iconSize) / 2
	u.drawIconTintAt(gtx, 0, iconY, "volume", iconSize, colTextDim)
	sx := iconSize + gtx.Dp(unit.Dp(7))
	sw := W - sx
	if sw < 20 {
		sw = 20
	}
	withRect(gtx, image.Rect(sx, (H-sliderH)/2, sx+sw, (H+sliderH)/2), func(g layout.Context) layout.Dimensions {
		val := float32(sliderFromVolume(snap.UserVolume) / 100)
		u.drawSlider(g, key, sw, sliderH, val, th, true, func(f float32) {
			u.core.SetUserVolume(volumeFromSlider(float64(f) * 100))
		}, func(f float32) {
			u.core.SetUserVolume(volumeFromSlider(float64(f) * 100))
		})
		return layout.Dimensions{Size: image.Pt(sw, sliderH)}
	})
}

// --- Right pane: Queue / Lyrics ---

func (u *UI) drawRightPane(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	prevLight := lightThemeActive
	applyThemePalette(false)
	defer applyThemePalette(prevLight)
	// A pane of the window, like the sidebar: translucent black over the same background.
	fillRect(gtx, image.Rect(0, 0, W, H), color.NRGBA{R: 0, G: 0, B: 0, A: 0x38})
	fillRect(gtx, image.Rect(0, 0, 1, H), whiteA(0x12))

	dp := func(v float32) int { return gtx.Dp(unit.Dp(v)) }
	topPad := dp(58)
	title := i18n.T("Up Next")
	if u.lyricsOpen {
		title = i18n.T("Lyrics")
	}
	u.drawTextAt(gtx, dp(20), topPad-dp(4), title, textOptions{size: 46, color: colText, heading: true})

	// Circular close button, top-right.
	closeSize := dp(30)
	closeX := W - dp(18) - closeSize
	closeY := topPad + dp(4)
	withRect(gtx, image.Rect(closeX, closeY, closeX+closeSize, closeY+closeSize), func(g layout.Context) layout.Dimensions {
		_, c := u.clickable(g, "pane:close", func(ig layout.Context) layout.Dimensions {
			u.drawIconTintCentered(ig, image.Rect(0, 0, closeSize, closeSize), "close", 13, colTextDim)
			return layout.Dimensions{Size: image.Pt(closeSize, closeSize)}
		}, func(ig layout.Context, size image.Point, c *clickArea) {
			alpha := uint8(0x14)
			if c.hovered {
				alpha = 0x24
			}
			fillRRect(ig, image.Rectangle{Max: size}, closeSize/2, whiteA(alpha))
		})
		if c.clicked {
			if u.lyricsOpen {
				u.lyricsOpen = false
			} else {
				u.queueOpen = false
			}
		}
		return layout.Dimensions{Size: image.Pt(closeSize, closeSize)}
	})

	headerH := topPad + dp(56)
	if u.queueOpen {
		// Quiet section controls: shuffle and repeat, right aligned under the title.
		ctrlSize := dp(26)
		cx := W - dp(16) - ctrlSize
		cy := topPad + dp(44)
		repeatIcon := "repeat"
		if snap.Repeat == playback.RepeatOne {
			repeatIcon = "repeat-one"
		}
		repTint := colTextDim
		if snap.Repeat != playback.RepeatOff {
			repTint = th.accent
		}
		u.placedButton(gtx, "pane:repeat", image.Rect(cx, cy, cx+ctrlSize, cy+ctrlSize), buttonSpec{Icon: repeatIcon, IconSize: 15, W: ctrlSize, H: ctrlSize, Flat: true, HasIconTint: true, IconTint: repTint}, th, func() { u.core.CycleRepeat() })
		cx -= ctrlSize + dp(2)
		shufTint := colTextDim
		if snap.Shuffle {
			shufTint = th.accent
		}
		u.placedButton(gtx, "pane:shuffle", image.Rect(cx, cy, cx+ctrlSize, cy+ctrlSize), buttonSpec{Icon: "shuffle", IconSize: 15, W: ctrlSize, H: ctrlSize, Flat: true, HasIconTint: true, IconTint: shufTint}, th, func() { u.core.ToggleShuffle() })
		headerH = cy + ctrlSize + dp(8)
	} else {
		headerH = topPad + dp(54)
	}
	contentRect := image.Rect(0, headerH, W, H)
	if contentRect.Dy() <= 0 {
		return
	}
	withRect(gtx, contentRect, func(g layout.Context) layout.Dimensions {
		ch := contentRect.Dy()
		if u.lyricsOpen {
			u.lyricsView(g, snap, th, "pane:lyrics", W, ch, true)
		} else {
			u.queuePaneContent(g, snap, th, W, ch)
		}
		return layout.Dimensions{Size: image.Pt(W, ch)}
	})
}

func (u *UI) queuePaneContent(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	u.scrollArea(gtx, "pane:queue", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(2), Left: unit.Dp(10), Right: unit.Dp(10), Bottom: unit.Dp(14)}.Layout(gtx, func(g layout.Context) layout.Dimensions {
			return u.fullWidth(g, func(g layout.Context) layout.Dimensions {
				songs := snap.Queue
				if len(songs) == 0 {
					inner := g
					inner.Constraints = layout.Constraints{Min: image.Pt(g.Constraints.Max.X, H), Max: image.Pt(g.Constraints.Max.X, H)}
					u.drawText(inner, i18n.T("The queue is empty. Play an album or a song to fill it."), textOptions{size: 15, color: colTextDim, align: text.Middle, wrapWords: true})
					return layout.Dimensions{Size: image.Pt(g.Constraints.Max.X, H)}
				}
				W2 := g.Constraints.Max.X
				rowH := gtxDp(g, 64)
				for i, song := range songs {
					songsIdx := i
					sg := song
					y := i * rowH
					withRect(g, image.Rect(0, y, W2, y+rowH), func(rg layout.Context) layout.Dimensions {
						u.queueRow(rg, fmt.Sprintf("queue:row:%d", songsIdx), sg, songsIdx == snap.QueuePos, th, snap)
						return layout.Dimensions{Size: image.Pt(W2, rowH)}
					})
				}
				return layout.Dimensions{Size: image.Pt(W2, len(songs)*rowH)}
			})
		})
	})
}

func (u *UI) queueRow(rg layout.Context, key string, song subsonic.Song, current bool, th uiTheme, snap appcore.Snapshot) {
	W := rg.Constraints.Max.X
	H := rg.Constraints.Max.Y
	_, c := u.clickable(rg, key, func(g layout.Context) layout.Dimensions {
		thumb := gtxDp(g, 46)
		withRect(g, image.Rect(4, (H-thumb)/2, 4+thumb, (H+thumb)/2), func(gg layout.Context) layout.Dimensions {
			title := song.Title
			if title == "" {
				title = i18n.T("Unknown title")
			}
			u.drawCover(gg, title, song.ID, appcore.CoverIDForSong(song), thumb, gtxDp(g, 6))
			return layout.Dimensions{Size: image.Pt(thumb, thumb)}
		})
		title := song.Title
		if title == "" {
			title = i18n.T("Unknown title")
		}
		artist := song.Artist
		if artist == "" {
			artist = i18n.T("Unknown artist")
		}
		tx := 4 + thumb + gtxDp(g, 11)
		durW := gtxDp(g, 44)
		titleColor := colText
		if current {
			titleColor = th.accent
		}
		u.drawTextRow(g, image.Rect(tx, H/2-19, W-durW-6, H/2-1), title, textOptions{size: 15, color: titleColor})
		u.drawTextRow(g, image.Rect(tx, H/2+1, W-durW-6, H/2+19), artist, textOptions{size: 13, color: colTextDim})
		u.drawTextRow(g, image.Rect(W-durW, 0, W-4, H), formatDuration(song.Duration), textOptions{size: 13, color: colTextDim, align: text.End})
		return layout.Dimensions{Size: image.Pt(W, H)}
	}, func(g layout.Context, sz image.Point, c *clickArea) {
		if c.hovered {
			fillRRect(g, image.Rectangle{Max: sz}, 8, whiteA(0x12))
		}
	})
	if c.rightClicked {
		u.openTrackMenu(song)
	}
	if c.clicked {
		u.core.QueuePlayAt(queueIndexByKey(key))
	}
}

func queueIndexByKey(key string) int {
	var idx int
	_, _ = fmt.Sscanf(key, "queue:row:%d", &idx)
	return idx
}

// --- Lyrics view ---

func (u *UI) lyricDisplayText(doc appcore.LyricsDocument, line appcore.LyricLine) string {
	if doc.Instrumental && line.Text == "Instrumental" {
		return i18n.T("Instrumental")
	}
	return line.Text
}

func (u *UI) measureTextHeight(gtx layout.Context, txt string, size int, width int, bold bool) int {
	if strings.TrimSpace(txt) == "" {
		return gtx.Sp(unit.Sp(size))
	}
	tmp := &op.Ops{}
	cg := gtx
	cg.Ops = tmp
	if width < 20 {
		width = 20
	}
	cg.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, 1<<20)}
	d := u.drawText(cg, txt, textOptions{size: unit.Sp(size), color: colText, bold: bold, wrapWords: true})
	if d.Size.Y < gtx.Sp(unit.Sp(size)) {
		return gtx.Sp(unit.Sp(size))
	}
	return d.Size.Y
}

func (u *UI) measureLyricHeights(gtx layout.Context, doc appcore.LyricsDocument, innerW, activeSize int, metricsKey string) []int {
	if cached, ok := u.lyricMetrics[metricsKey]; ok && len(cached) == len(doc.Lines) {
		return cached
	}
	heights := make([]int, len(doc.Lines))
	for i, line := range doc.Lines {
		txt := u.lyricDisplayText(doc, line)
		heights[i] = u.measureTextHeight(gtx, txt, activeSize, innerW, true)
	}
	u.lyricMetrics[metricsKey] = heights
	return heights
}

func lyricOpacityAt(target, idx int) float32 {
	d := target - idx
	if d < 0 {
		d = -d
	}
	switch d {
	case 0:
		return 1
	case 1:
		return 0.28
	default:
		return 0
	}
}

func lyricScaleAt(target, idx int) float32 {
	if target == idx {
		return 1
	}
	return 0.66
}

func (u *UI) lyricsView(gtx layout.Context, snap appcore.Snapshot, th uiTheme, key string, W, H int, compact bool) layout.Dimensions {
	doc := snap.Lyrics.Doc
	msg := snap.Lyrics.Message
	if len(doc.Lines) == 0 {
		if msg == "" {
			msg = "Play a track to load lyrics."
		}
		inner := gtx
		msgH := gtx.Sp(15) * 4
		if msgH > H-8 {
			msgH = maxInt(20, H-8)
		}
		inner.Constraints = layout.Constraints{Min: image.Pt(W, msgH), Max: image.Pt(W, msgH)}
		y := (H - msgH) / 2
		if y < 0 {
			y = 0
		}
		tr := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		u.drawText(inner, i18n.T(msg), textOptions{size: 15, color: whiteA(0x8C), align: text.Middle, wrapWords: true})
		tr.Pop()
		return layout.Dimensions{Size: image.Pt(W, H)}
	}

	padX := 24
	activeSize := 26
	spacingDP := float32(18)
	if !compact {
		padX = 60
		activeSize = int(float64(H) * 0.085)
		if activeSize < 46 {
			activeSize = 46
		}
		if activeSize > 86 {
			activeSize = 86
		}
		spacingDP = 30
	} else if H < 420 {
		activeSize = 22
		spacingDP = 14
	}
	innerW := W - padX*2
	if innerW < 60 {
		innerW = 60
	}
	spacing := gtx.Dp(unit.Dp(spacingDP))
	topSpacer := int(float64(H) * 0.38)
	if compact {
		topSpacer = int(float64(H) * 0.30)
	}
	bottomSpacer := int(float64(H) * 0.55)
	if compact {
		bottomSpacer = int(float64(H) * 0.35)
	}
	sig := fmt.Sprintf("%s|%s|%d|%s", doc.Title, doc.Artist, len(doc.Lines), snap.Lyrics.TrackKey)
	metricsKey := fmt.Sprintf("%s|%d|%d|%s", key, innerW, activeSize, sig)
	heights := u.measureLyricHeights(gtx, doc, innerW, activeSize, metricsKey)

	active := snap.LyricsActiveIndex
	if active < 0 {
		active = 0
	}
	if active >= len(doc.Lines) {
		active = len(doc.Lines) - 1
	}
	timed := doc.Timed
	if !timed {
		active = -1
	}
	browsing := false
	if timed {
		if ts, ok := u.lyricManual[key]; ok {
			if gtx.Now.Sub(ts) < 2*time.Second {
				browsing = true
			} else {
				delete(u.lyricManual, key)
			}
		}
	}
	syncState := u.lyricSync[key]
	prevBrowsing := syncState.browsing
	changed := syncState.sig != sig || syncState.width != innerW || syncState.active != active
	if changed {
		if syncState.sig != sig || syncState.width != innerW {
			u.lyricPrevActive = active
			if u.lyricPrevActive < 0 {
				u.lyricPrevActive = 0
			}
			u.lyricAnimStart = gtx.Now
		} else {
			prev := syncState.active
			if prev < 0 {
				prev = 0
			}
			u.lyricPrevActive = prev
			u.lyricAnimStart = gtx.Now
		}
		syncState.active = active
		syncState.sig = sig
		syncState.width = innerW
	}
	if syncState.browsing != browsing {
		syncState.browsing = browsing
	}
	u.lyricSync[key] = syncState
	// Re-centre on the sung line when the view changes or manual browsing ends,
	// but never fight the user while they are scrolling the sheet by hand.
	if timed && active >= 0 && (!browsing && (changed || prevBrowsing)) {
		center := topSpacer
		for i := 0; i < active && i < len(heights); i++ {
			center += heights[i] + spacing
		}
		if active < len(heights) {
			center += heights[active] / 2
		}
		u.scrollRequests[key] = float32(center - H/2)
	}
	animT := clampF(float32(gtx.Now.Sub(u.lyricAnimStart).Seconds()/0.42), 0, 1)
	animT = animT * animT * (3 - 2*animT)
	prevActive := u.lyricPrevActive
	if prevActive < 0 || prevActive >= len(doc.Lines) {
		prevActive = maxInt(0, active)
	}

	return u.scrollArea(gtx, key, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(float32(padX)), Right: unit.Dp(float32(padX))}.Layout(gtx, func(g layout.Context) layout.Dimensions {
			return u.fullWidth(g, func(g layout.Context) layout.Dimensions {
				innerW := g.Constraints.Max.X
				y := topSpacer
				for i, line := range doc.Lines {
					li := i
					ln := line
					lh := heights[i]
					lineText := u.lyricDisplayText(doc, ln)
					if timed {
						targetOp := lyricOpacityAt(active, li)
						prevOp := lyricOpacityAt(prevActive, li)
						op := prevOp + (targetOp-prevOp)*animT
						targetScale := lyricScaleAt(active, li)
						prevScale := lyricScaleAt(prevActive, li)
						scale := prevScale + (targetScale-prevScale)*animT
						if browsing {
							// While the reader scrolls a synced sheet by hand, show every
							// line plainly instead of hiding distant ones.
							op = 0.80
							if li == active {
								scale = 1
							} else {
								scale = 0.66
							}
						}
						if op > 0.01 && strings.TrimSpace(lineText) != "" {
							fontSize := float32(activeSize) * scale
							alpha := uint8(clamp01(float64(op)) * 255)
							textColor := whiteA(alpha)
							offsetY := int(float32(lh) * (1 - scale) / 2)
							r := image.Rect(0, y+offsetY, innerW, y+offsetY+lh)
							withRect(g, r, func(lg layout.Context) layout.Dimensions {
								lw, lhh := innerW, lh
								drawLine := func(dg layout.Context) layout.Dimensions {
									u.drawTextRect(dg, image.Rect(0, 0, lw, lhh), lineText, textOptions{
										size: unit.Sp(fontSize), color: textColor, bold: true, wrapWords: true,
									})
									return layout.Dimensions{Size: image.Pt(lw, lhh)}
								}
								_, lc := u.clickable(lg, fmt.Sprintf("lyric:%s:%d", key, li), drawLine, nil)
								if lc.clicked {
									u.core.SeekSeconds(ln.Time + 0.01)
								}
								return layout.Dimensions{Size: image.Pt(lw, lhh)}
							})
						}
					} else {
						if strings.TrimSpace(lineText) != "" {
							r := image.Rect(0, y, innerW, y+lh)
							withRect(g, r, func(lg layout.Context) layout.Dimensions {
								lw, lhh := innerW, lh
								u.drawTextRect(lg, image.Rect(0, 0, lw, lhh), lineText, textOptions{
									size: unit.Sp(activeSize), color: whiteA(0xCC), bold: true, wrapWords: true,
								})
								return layout.Dimensions{Size: image.Pt(lw, lhh)}
							})
						}
					}
					y += lh + spacing
				}
				y += bottomSpacer
				return layout.Dimensions{Size: image.Pt(innerW, y)}
			})
		})
	})
}

// --- Now Playing overlay ---

func (u *UI) drawNowPlayingBackdrop(gtx layout.Context, snap appcore.Snapshot, W, H int) {
	paint.Fill(gtx.Ops, color.NRGBA{R: 0, G: 0, B: 0, A: 0xff})
	if snap.CurrentSong != nil {
		coverID := appcore.CoverIDForSong(*snap.CurrentSong)
		// A larger source cover makes the blurred Now Playing backdrop hold up on
		// large displays and on clean, gradient-heavy artwork.
		path := u.coverPathCached(coverID, 640)
		if path == "" {
			path = u.coverPathCached(coverID, 340)
		}
		if path == "" {
			path = u.core.CoverPath(coverID, 72)
		}
		if path != "" {
			if e := u.images.blurred(path); e != nil {
				stack := paint.PushOpacity(gtx.Ops, 0.55)
				func() {
					defer clip.Rect(image.Rect(0, 0, W, H)).Push(gtx.Ops).Pop()
					srcW := float32(maxInt(1, e.size.X))
					srcH := float32(maxInt(1, e.size.Y))
					scale := float32(W) / srcW
					if s := float32(H) / srcH; s > scale {
						scale = s
					}
					drawW := srcW * scale
					drawH := srcH * scale
					offX := int((float32(W) - drawW) / 2)
					offY := int((float32(H) - drawH) / 2)
					off := op.Offset(image.Pt(offX, offY)).Push(gtx.Ops)
					tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale))).Push(gtx.Ops)
					e.op.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					tr.Pop()
					off.Pop()
				}()
				stack.Pop()
			}
		}
	}
	g := paint.LinearGradientOp{
		Stop1:  f32.Pt(0, 0),
		Color1: color.NRGBA{R: 0, G: 0, B: 0, A: 0x59},
		Stop2:  f32.Pt(0, float32(H)),
		Color2: color.NRGBA{R: 0, G: 0, B: 0, A: 0xBF},
	}
	g.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func nowPlayingTitleText(snap appcore.Snapshot) string {
	if snap.CurrentSong == nil {
		return i18n.T("Nothing playing")
	}
	title := snap.CurrentSong.Title
	if title == "" {
		title = i18n.T("Unknown title")
	}
	return title
}

func (u *UI) nowPlayingExtrasHeight(gtx layout.Context, title string, W, titleSize int) int {
	wrappedW := W - gtx.Dp(unit.Dp(40))
	if wrappedW < 120 {
		wrappedW = 120
	}
	titleH := u.measureTextHeight(gtx, title, titleSize, wrappedW, false)
	line15 := gtx.Sp(17) + gtx.Dp(unit.Dp(4))
	line13 := gtx.Sp(14) + gtx.Dp(unit.Dp(4))
	return gtx.Dp(unit.Dp(16)) + titleH + gtx.Dp(unit.Dp(2)) + line15 + gtx.Dp(unit.Dp(2)) + line13 +
		gtx.Dp(unit.Dp(12)) + gtx.Dp(unit.Dp(44)) + gtx.Dp(unit.Dp(10)) + gtx.Dp(unit.Dp(26)) +
		gtx.Dp(unit.Dp(4)) + gtx.Dp(unit.Dp(18)) + gtx.Dp(unit.Dp(10)) + gtx.Dp(unit.Dp(26))
}

func (u *UI) drawNowPlaying(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	prevLight := lightThemeActive
	applyThemePalette(false)
	defer applyThemePalette(prevLight)
	withRect(gtx, image.Rect(0, 0, W, H), func(g layout.Context) layout.Dimensions {
		u.clickable(g, "np:blocker", func(g layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(W, H)}
		}, nil)
		return layout.Dimensions{Size: image.Pt(W, H)}
	})
	var stack paint.OpacityStack
	if u.npAlpha < 0.995 {
		stack = paint.PushOpacity(gtx.Ops, u.npAlpha)
	}
	defer func() {
		if u.npAlpha < 0.995 {
			stack.Pop()
		}
	}()
	u.drawNowPlayingBackdrop(gtx, snap, W, H)

	horizontal := W >= gtx.Dp(unit.Dp(1100))
	margin := gtx.Dp(unit.Dp(34))
	if horizontal {
		cover := int(math.Min(float64(W)*0.32, float64(H)*0.47))
		minCover := gtx.Dp(unit.Dp(220))
		if cover < minCover {
			cover = minCover
		}
		leftW := cover + gtx.Dp(unit.Dp(140))
		if leftW > W*50/100 {
			leftW = W * 50 / 100
		}
		leftRect := image.Rect(margin, 0, margin+leftW, H)
		rightRect := image.Rect(margin+leftW+gtx.Dp(unit.Dp(22)), 0, W-margin, H)
		withRect(gtx, leftRect, func(g layout.Context) layout.Dimensions {
			u.nowPlayingLeft(g, snap, th, leftRect.Dx(), H, true, cover)
			return layout.Dimensions{Size: leftRect.Size()}
		})
		withRect(gtx, rightRect, func(g layout.Context) layout.Dimensions {
			u.lyricsView(g, snap, th, "np:lyrics", rightRect.Dx(), H, false)
			return layout.Dimensions{Size: rightRect.Size()}
		})
	} else {
		topPad := gtx.Dp(unit.Dp(16))
		leftW := W - gtx.Dp(48)
		title := nowPlayingTitleText(snap)
		extras := u.nowPlayingExtrasHeight(gtx, title, leftW, 46)
		cover := int(math.Min(float64(W)*0.26, float64(H)*0.27))
		minCover := gtx.Dp(unit.Dp(88))
		if cover < minCover {
			cover = minCover
		}
		if cover > gtx.Dp(unit.Dp(230)) {
			cover = gtx.Dp(unit.Dp(230))
		}
		// Keep enough room below for at least a couple of lyric lines; shrink the
		// artwork (not the controls) when the window is short.
		maxLeft := H - topPad - gtx.Dp(unit.Dp(130))
		if cover+extras > maxLeft {
			cover = maxLeft - extras
			if cover < minCover {
				cover = minCover
			}
		}
		leftH := cover + extras
		if leftH > H-topPad {
			leftH = H - topPad
		}
		leftRect := image.Rect(gtx.Dp(24), topPad, W-gtx.Dp(24), topPad+leftH)
		withRect(gtx, leftRect, func(g layout.Context) layout.Dimensions {
			u.nowPlayingLeft(g, snap, th, leftRect.Dx(), leftH, false, cover)
			return layout.Dimensions{Size: leftRect.Size()}
		})
		lyricsTop := topPad + leftH + gtx.Dp(8)
		if lyricsTop < H-gtx.Dp(40) {
			lyricsRect := image.Rect(0, lyricsTop, W, H)
			withRect(gtx, lyricsRect, func(g layout.Context) layout.Dimensions {
				u.lyricsView(g, snap, th, "np:lyrics", W, lyricsRect.Dy(), false)
				return layout.Dimensions{Size: lyricsRect.Size()}
			})
		}
	}
	// Circular close button, top-right (drawn last so it stays clickable
	// above the lyrics sheet and its scroll area).
	closeSize := gtx.Dp(unit.Dp(34))
	cbx := W - gtx.Dp(unit.Dp(28)) - closeSize
	cby := gtx.Dp(unit.Dp(42))
	withRect(gtx, image.Rect(cbx, cby, cbx+closeSize, cby+closeSize), func(g layout.Context) layout.Dimensions {
		_, c := u.clickable(g, "np:close", func(ig layout.Context) layout.Dimensions {
			drawCloseX(ig, image.Rect(0, 0, closeSize, closeSize), whiteA(0xE6))
			return layout.Dimensions{Size: image.Pt(closeSize, closeSize)}
		}, func(ig layout.Context, sz image.Point, c *clickArea) {
			alpha := uint8(0x1A)
			if c.hovered {
				alpha = 0x2E
			}
			fillRRect(ig, image.Rectangle{Max: sz}, closeSize/2, whiteA(alpha))
		})
		if c.clicked {
			u.nowPlayingOpen = false
		}
		return layout.Dimensions{Size: image.Pt(closeSize, closeSize)}
	})

}

func (u *UI) nowPlayingLeft(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int, horizontal bool, coverSize int) {
	song := snap.CurrentSong
	title := i18n.T("Nothing playing")
	artist := ""
	album := ""
	coverTitle, coverKey, coverID := "Aura", "Aura", ""
	if song != nil {
		title = song.Title
		if title == "" {
			title = i18n.T("Unknown title")
		}
		artist = song.Artist
		if artist == "" {
			artist = i18n.T("Unknown artist")
		}
		album = song.Album
		if album == "" {
			album = i18n.T("Unknown album")
		}
		coverTitle = song.Album
		if coverTitle == "" {
			coverTitle = title
		}
		coverKey = song.AlbumID
		if coverKey == "" {
			coverKey = song.ID
		}
		coverID = appcore.CoverIDForSong(*song)
	}
	wrappedW := W - gtx.Dp(unit.Dp(40))
	if wrappedW < 120 {
		wrappedW = 120
	}
	titleSize := 46
	if coverSize > gtx.Dp(unit.Dp(460)) {
		titleSize = 58
	}
	titleH := u.measureTextHeight(gtx, title, titleSize, wrappedW, false)
	line15 := gtx.Sp(17) + gtx.Dp(unit.Dp(4))
	line13 := gtx.Sp(14) + gtx.Dp(unit.Dp(4))
	ctrlH := gtx.Dp(unit.Dp(44))
	progH := gtx.Dp(unit.Dp(26))
	timeH := gtx.Dp(unit.Dp(18))
	volH := gtx.Dp(unit.Dp(26))
	_ = line15
	_ = line13
	_ = ctrlH
	_ = progH
	_ = timeH
	_ = volH
	_ = titleH
	totalH := coverSize + u.nowPlayingExtrasHeight(gtx, title, W, titleSize)
	startY := (H - totalH) / 2
	if startY < 0 {
		startY = 0
	}
	cx := (W - coverSize) / 2
	withRect(gtx, image.Rect(cx, startY, cx+coverSize, startY+coverSize), func(cg layout.Context) layout.Dimensions {
		shadowRRect(cg, image.Rect(0, 0, coverSize, coverSize), gtx.Dp(unit.Dp(16)), gtx.Dp(unit.Dp(14)), 130)
		u.drawCover(cg, coverTitle, coverKey, coverID, coverSize, gtx.Dp(unit.Dp(16)))
		return layout.Dimensions{Size: image.Pt(coverSize, coverSize)}
	})
	y := startY + coverSize + gtx.Dp(unit.Dp(16))
	// Title (can wrap to two lines), artist, album — all centred under the cover.
	func() {
		tg := gtx
		tg.Constraints = layout.Constraints{Min: image.Pt(W, 0), Max: image.Pt(W, 1<<20)}
		tr := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		inner := tg
		inner.Constraints.Min.X = W
		inner.Constraints.Max.X = W
		u.drawText(inner, title, textOptions{size: unit.Sp(titleSize), color: colText, heading: true, align: text.Middle, wrapWords: true})
		tr.Pop()
	}()
	y += titleH + gtx.Dp(unit.Dp(2))
	withRect(gtx, image.Rect(0, y, W, y+line15), func(g layout.Context) layout.Dimensions {
		u.drawText(g, artist, textOptions{size: 17, color: whiteA(0xB8), align: text.Middle})
		return layout.Dimensions{Size: image.Pt(W, line15)}
	})
	y += line15 + gtx.Dp(unit.Dp(2))
	withRect(gtx, image.Rect(0, y, W, y+line13), func(g layout.Context) layout.Dimensions {
		u.drawText(g, album, textOptions{size: 14, color: whiteA(0x80), align: text.Middle})
		return layout.Dimensions{Size: image.Pt(W, line13)}
	})
	y += line13 + gtx.Dp(unit.Dp(12))

	// Transport controls, same language as the player bar.
	small := gtx.Dp(unit.Dp(32))
	playSize := gtx.Dp(unit.Dp(44))
	gap := gtx.Dp(unit.Dp(18))
	total := small*4 + playSize + gap*4
	bx := (W - total) / 2
	by := y + (ctrlH-small)/2
	npIcon := func(key, icon string, active bool, fn func()) {
		tint := whiteA(0xB0)
		if active {
			tint = th.accent
		}
		u.placedButton(gtx, key, image.Rect(bx, by, bx+small, by+small), buttonSpec{Icon: icon, IconSize: 18, W: small, H: small, Flat: true, HasIconTint: true, IconTint: tint}, th, fn)
		bx += small + gap
	}
	npIcon("np:shuffle", "shuffle", snap.Shuffle, func() { u.core.ToggleShuffle() })
	npIcon("np:prev", "prev", false, func() { u.core.PrevTrack() })
	playIcon := "play"
	if snap.Playing {
		playIcon = "pause"
	}
	u.placedButton(gtx, "np:play", image.Rect(bx, y+(ctrlH-playSize)/2, bx+playSize, y+(ctrlH-playSize)/2+playSize), buttonSpec{Icon: playIcon, IconSize: 20, W: playSize, H: playSize, Round: true, HasBgColor: true, BgColor: colText, HasIconTint: true, IconTint: colBase}, th, func() { u.core.TogglePlay() })
	bx += playSize + gap
	npIcon("np:next", "next", false, func() { u.core.NextTrack() })
	repeatIcon := "repeat"
	if snap.Repeat == playback.RepeatOne {
		repeatIcon = "repeat-one"
	}
	npIcon("np:repeat", repeatIcon, snap.Repeat != playback.RepeatOff, func() { u.core.CycleRepeat() })
	y += ctrlH + gtx.Dp(unit.Dp(10))

	// Progress: elapsed left, time remaining right.
	progW := W - gtx.Dp(unit.Dp(64))
	if progW < 100 {
		progW = maxInt(60, W-gtx.Dp(16))
	}
	progX := (W - progW) / 2
	withRect(gtx, image.Rect(progX, y, progX+progW, y+progH), func(g layout.Context) layout.Dimensions {
		u.drawSlider(g, "np:progress", progW, progH, float32(snap.Fraction), th, snap.CurrentSong != nil, nil, func(f float32) {
			u.core.SeekFraction(float64(f))
		})
		return layout.Dimensions{Size: image.Pt(progW, progH)}
	})
	y += progH + gtx.Dp(unit.Dp(4))
	posMS := snap.PositionMS
	durMS := snap.DurationMS
	if durMS <= 0 && song != nil {
		durMS = int64(song.Duration) * 1000
	}
	remaining := durMS - posMS
	if remaining < 0 {
		remaining = 0
	}
	timeW := progW / 2
	u.drawTextRow(gtx, image.Rect(progX, y, progX+timeW, y+timeH), formatMillis(posMS), textOptions{size: 12, color: whiteA(0x99), align: text.End})
	u.drawTextRow(gtx, image.Rect(progX+timeW, y, progX+progW, y+timeH), "-"+formatMillis(remaining), textOptions{size: 12, color: whiteA(0x99)})
	y += timeH + gtx.Dp(unit.Dp(10))

	withRect(gtx, image.Rect(progX, y, progX+progW, y+volH), func(g layout.Context) layout.Dimensions {
		u.drawVolumeControl(g, "np:volume", snap, th, progW, volH)
		return layout.Dimensions{Size: image.Pt(progW, volH)}
	})
}
