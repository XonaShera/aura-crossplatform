package gioapp

import (
	"image"
	"image/color"
	"strings"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/songlink"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
	"github.com/noanGit/aura-crossplatform/linux/ui/i18n"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
)

type sharePlatformRowSpec struct {
	platform  string
	name      string
	icon      string
	iconColor color.NRGBA
	link      *songlink.PlatformLink
}

func sharePlatformRows(links songlink.SongLinks) []sharePlatformRowSpec {
	var universal *songlink.PlatformLink
	if strings.TrimSpace(links.PageURL) != "" {
		universal = &songlink.PlatformLink{URL: links.PageURL}
	}
	return []sharePlatformRowSpec{
		{platform: "spotify", name: "Spotify", icon: "spotify", iconColor: color.NRGBA{R: 0x1D, G: 0xB9, B: 0x54, A: 0xFF}, link: links.Spotify},
		{platform: "appleMusic", name: "Apple Music", icon: "apple", iconColor: color.NRGBA{R: 0xFA, G: 0x2D, B: 0x55, A: 0xFF}, link: links.AppleMusic},
		{platform: "youtubeMusic", name: "YouTube Music", icon: "youtube", iconColor: color.NRGBA{R: 0xFF, G: 0x00, B: 0x00, A: 0xFF}, link: links.YouTubeMusic},
		{platform: "deezer", name: "Deezer", icon: "deezer", iconColor: color.NRGBA{R: 0xA2, G: 0x38, B: 0xFF, A: 0xFF}, link: links.Deezer},
		{platform: "yandex", name: "Yandex Music", icon: "yandex", iconColor: color.NRGBA{R: 0xFF, G: 0x3B, B: 0x30, A: 0xFF}, link: links.Yandex},
		{platform: "universal", name: "Universal Link", icon: "universal", iconColor: color.NRGBA{R: 0x0A, G: 0x84, B: 0xFF, A: 0xFF}, link: universal},
	}
}

func (u *UI) openShareModal(song subsonic.Song) {
	if song.ID == "" && strings.TrimSpace(song.Title) == "" {
		return
	}
	u.trackMenuOpen = false
	u.albumMenuOpen = false
	u.artistMenuOpen = false
	u.serverMenuOpen = false
	u.tunerOpen = false
	u.closePlaylistModals()
	u.shareOpen = true
	u.shareKey = song.ID
	u.shareSong = song
	u.shareCopiedPlatform = ""
	if u.scrolls != nil {
		if st := u.scrolls["sharemodal:scroll"]; st != nil {
			st.offset = 0
			st.target = 0
		}
	}
	if u.core != nil {
		u.core.ShareSong(song)
	}
}

func (u *UI) openAlbumShareModal(album subsonic.Album) {
	if album.ID == "" && strings.TrimSpace(album.Name) == "" {
		return
	}
	u.trackMenuOpen = false
	u.albumMenuOpen = false
	u.artistMenuOpen = false
	u.serverMenuOpen = false
	u.tunerOpen = false
	u.closePlaylistModals()
	u.shareOpen = true
	u.shareKey = "album:" + album.ID
	u.shareSong = subsonic.Song{}
	u.shareCopiedPlatform = ""
	if u.scrolls != nil {
		if st := u.scrolls["sharemodal:scroll"]; st != nil {
			st.offset = 0
			st.target = 0
		}
	}
	if u.core != nil {
		u.core.ShareAlbum(album)
	}
}

func (u *UI) closeShareModal() {
	u.shareOpen = false
	u.shareKey = ""
	u.shareSong = subsonic.Song{}
	u.shareCopiedPlatform = ""
}

func drawSharePlayTriangle(g layout.Context, r image.Rectangle, c color.NRGBA) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	var p clip.Path
	p.Begin(g.Ops)
	p.MoveTo(f32.Pt(float32(r.Min.X), float32(r.Min.Y)))
	p.LineTo(f32.Pt(float32(r.Max.X), float32(r.Min.Y+r.Dy()/2)))
	p.LineTo(f32.Pt(float32(r.Min.X), float32(r.Max.Y)))
	p.Close()
	paint.FillShape(g.Ops, c, clip.Outline{Path: p.End()}.Op())
}

func (u *UI) drawSharePlatformIcon(g layout.Context, r image.Rectangle, icon string, c color.NRGBA) {
	white := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	switch icon {
	case "spotify":
		fillMenuEllipse(g, r, c)
		tri := image.Rect(r.Min.X+r.Dx()*34/100, r.Min.Y+r.Dy()*27/100, r.Min.X+r.Dx()*77/100, r.Min.Y+r.Dy()*73/100)
		drawSharePlayTriangle(g, tri, white)
	case "apple":
		u.drawIconTintCentered(g, r, "note", 18, c)
	case "youtube":
		fillRRect(g, r, g.Dp(unit.Dp(6)), c)
		tri := image.Rect(r.Min.X+r.Dx()*35/100, r.Min.Y+r.Dy()*27/100, r.Min.X+r.Dx()*77/100, r.Min.Y+r.Dy()*73/100)
		drawSharePlayTriangle(g, tri, white)
	case "deezer":
		// A small waveform: five bars of different heights.
		heights := []float64{0.38, 0.78, 1.0, 0.62, 0.46}
		bw := float64(r.Dx()) * 0.14
		gap := float64(r.Dx()) * 0.075
		total := bw*float64(len(heights)) + gap*float64(len(heights)-1)
		x0 := float64(r.Min.X) + (float64(r.Dx())-total)/2
		cy := float64(r.Min.Y) + float64(r.Dy())/2
		for i, h := range heights {
			bh := float64(r.Dy()) * h
			x := x0 + float64(i)*(bw+gap)
			rr := image.Rect(int(x), int(cy-bh/2), int(x+bw+0.5), int(cy+bh/2+0.5))
			fillRRect(g, rr, maxInt(1, int(bw/2)), c)
		}
	case "yandex":
		fillMenuEllipse(g, r, c)
		u.drawTextRow(g, r, "Y", textOptions{size: 16, color: white, bold: true, align: text.Middle})
	case "universal":
		fillMenuEllipse(g, r, c)
		inner := image.Rect(r.Min.X+r.Dx()*22/100, r.Min.Y+r.Dy()*22/100, r.Min.X+r.Dx()*78/100, r.Min.Y+r.Dy()*78/100)
		drawTrackMenuVectorIcon(g, inner, "link", white, uiTheme{})
	}
}

func drawShareCopyIcon(g layout.Context, r image.Rectangle, copied bool, tint color.NRGBA) {
	if copied {
		fillMenuEllipse(g, r, color.NRGBA{R: 0x2F, G: 0xC8, B: 0x5B, A: 0xFF})
		check := image.Rect(r.Min.X+r.Dx()*22/100, r.Min.Y+r.Dy()*22/100, r.Min.X+r.Dx()*78/100, r.Min.Y+r.Dy()*78/100)
		drawSettingsCheck(g, check, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
		return
	}
	w := float32(maxInt(1, g.Dp(unit.Dp(1.4))))
	bx, by := float32(r.Min.X), float32(r.Min.Y)
	bw, bh := float32(r.Dx()), float32(r.Dy())
	strokeRRect(g, image.Rect(int(bx+bw*0.12), int(by+bh*0.12), int(bx+bw*0.68), int(by+bh*0.68)), maxInt(2, g.Dp(unit.Dp(3))), w, tint)
	strokeRRect(g, image.Rect(int(bx+bw*0.32), int(by+bh*0.32), int(bx+bw*0.88), int(by+bh*0.88)), maxInt(2, g.Dp(unit.Dp(3))), w, tint)
}

func (u *UI) drawShareLinkRow(g layout.Context, rowX, rowW, rowY, rowH int, spec sharePlatformRowSpec, th uiTheme) {
	disabled := spec.link == nil
	rowRect := image.Rect(rowX, rowY, rowX+rowW, rowY+rowH)
	keyOpen := "share:open:" + spec.platform
	keyCopy := "share:copy:" + spec.platform
	nestedCopy := false
	drawContent := func(dg layout.Context) layout.Dimensions {
		hover := float32(0)
		if !disabled {
			hover = u.clickState(keyOpen).hoverT()
		}
		fillRRect(dg, image.Rect(0, 0, rowW, rowH), dg.Dp(unit.Dp(12)), surfaceA(0x0E))
		if hover > 0.001 {
			fillHoverRRect(dg, image.Rect(0, 0, rowW, rowH), dg.Dp(unit.Dp(12)), hoverA(0x0C), hover)
		}
		iconCol := spec.iconColor
		nameCol := colText
		subCol := colMuted
		if disabled {
			iconCol = withAlpha(iconCol, 0x66)
			nameCol = withAlpha(nameCol, 0x66)
			subCol = withAlpha(subCol, 0x88)
		}
		iconSize := dg.Dp(unit.Dp(28))
		iconX := dg.Dp(unit.Dp(16))
		iconY := (rowH - iconSize) / 2
		u.drawSharePlatformIcon(dg, image.Rect(iconX, iconY, iconX+iconSize, iconY+iconSize), spec.icon, iconCol)
		textLeft := iconX + iconSize + dg.Dp(unit.Dp(14))
		copySize := dg.Dp(unit.Dp(32))
		rightReserve := dg.Dp(unit.Dp(48))
		if disabled {
			rightReserve = dg.Dp(unit.Dp(112))
		}
		textRight := rowW - dg.Dp(unit.Dp(12)) - rightReserve
		if textRight < textLeft+24 {
			textRight = textLeft + 24
		}
		hasSubtitle := spec.link != nil && spec.link.IsSearch
		if hasSubtitle {
			u.drawTextRow(dg, image.Rect(textLeft, dg.Dp(unit.Dp(8)), textRight, dg.Dp(unit.Dp(31))), i18n.T(spec.name), textOptions{size: 14, color: nameCol})
			u.drawTextRow(dg, image.Rect(textLeft, dg.Dp(unit.Dp(29)), textRight, dg.Dp(unit.Dp(49))), i18n.T("Opens a search"), textOptions{size: 11, color: subCol})
		} else {
			u.drawTextRow(dg, image.Rect(textLeft, 0, textRight, rowH), i18n.T(spec.name), textOptions{size: 14, color: nameCol})
		}
		if disabled {
			u.drawTextRow(dg, image.Rect(rowW-dg.Dp(unit.Dp(108)), 0, rowW-dg.Dp(unit.Dp(16)), rowH), i18n.T("Not available"), textOptions{size: 12, color: subCol, align: text.End})
			return layout.Dimensions{Size: image.Pt(rowW, rowH)}
		}
		copyX := rowW - dg.Dp(unit.Dp(12)) - copySize
		copyY := (rowH - copySize) / 2
		withRect(dg, image.Rect(copyX, copyY, copyX+copySize, copyY+copySize), func(cg layout.Context) layout.Dimensions {
			copied := u.shareCopiedPlatform == spec.platform
			_, c := u.clickable(cg, keyCopy, func(bg layout.Context) layout.Dimensions {
				iconSize := bg.Dp(unit.Dp(19))
				iconRect := image.Rect((copySize-iconSize)/2, (copySize-iconSize)/2, (copySize+iconSize)/2, (copySize+iconSize)/2)
				tint := th.accent
				if copied {
					drawShareCopyIcon(bg, iconRect, true, tint)
				} else {
					drawShareCopyIcon(bg, iconRect, false, tint)
				}
				return layout.Dimensions{Size: image.Pt(copySize, copySize)}
			}, func(bg layout.Context, sz image.Point, c *clickArea) {
				fillHoverRRect(bg, image.Rectangle{Max: sz}, sz.Y/2, hoverA(0x14), c.hoverT())
			})
			if c.clicked {
				nestedCopy = true
				if u.core != nil {
					u.core.SetClipboard(spec.link.URL)
					u.core.SetNote("Link copied")
				}
				u.shareCopiedPlatform = spec.platform
			}
			return layout.Dimensions{Size: image.Pt(copySize, copySize)}
		})
		return layout.Dimensions{Size: image.Pt(rowW, rowH)}
	}
	if disabled {
		withRect(g, rowRect, func(rg layout.Context) layout.Dimensions {
			drawContent(rg)
			return layout.Dimensions{Size: image.Pt(rowW, rowH)}
		})
		return
	}
	withRect(g, rowRect, func(rg layout.Context) layout.Dimensions {
		_, c := u.clickable(rg, keyOpen, drawContent, nil)
		if c.clicked && !nestedCopy && spec.link != nil && u.core != nil {
			_ = u.core.OpenURL(spec.link.URL)
		}
		return layout.Dimensions{Size: image.Pt(rowW, rowH)}
	})
}

func (u *UI) drawShareLinks(cg layout.Context, links songlink.SongLinks, th uiTheme) layout.Dimensions {
	cw := cg.Constraints.Max.X
	if cw <= 0 {
		cw = cg.Constraints.Min.X
	}
	if cw <= 0 {
		cw = 400
	}
	padX := cg.Dp(unit.Dp(16))
	rowW := cw - 2*padX
	if rowW < 120 {
		rowW = cw
		padX = 0
	}
	rowH := cg.Dp(unit.Dp(56))
	gap := cg.Dp(unit.Dp(8))
	dividerH := cg.Dp(unit.Dp(17))
	rows := sharePlatformRows(links)
	y := cg.Dp(unit.Dp(4))
	for i := 0; i < 5 && i < len(rows); i++ {
		u.drawShareLinkRow(cg, padX, rowW, y, rowH, rows[i], th)
		y += rowH + gap
	}
	// Divider before the Universal Link row.
	divY := y - gap + dividerH/2
	fillRect(cg, image.Rect(padX+cg.Dp(unit.Dp(4)), divY, cw-padX-cg.Dp(unit.Dp(4)), divY+1), surfaceA(0x18))
	y += dividerH
	if len(rows) > 5 {
		u.drawShareLinkRow(cg, padX, rowW, y, rowH, rows[5], th)
		y += rowH
	}
	return layout.Dimensions{Size: image.Pt(cw, y+cg.Dp(unit.Dp(6)))}
}

func (u *UI) drawShareModal(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	if !u.shareOpen {
		return
	}
	song := u.shareSong
	u.drawScrim(gtx, W, H, 0.55)
	u.drawModalBackdrop(gtx, "sharemodal:backdrop", W, H, func() { u.closeShareModal() })

	pw := gtx.Dp(unit.Dp(460))
	ph := gtx.Dp(unit.Dp(540))
	rect := modalRect(W, H, pw, ph)
	u.modalPanel(gtx, "sharemodal:panel", rect, func(pg layout.Context) {
		pw, ph := rect.Dx(), rect.Dy()
		pad := pg.Dp(unit.Dp(18))
		titleH := pg.Dp(unit.Dp(40))
		u.drawTextRow(pg, image.Rect(pad, 0, pw-pad, titleH), i18n.T("Share"), textOptions{size: 18, color: colText, bold: true, align: text.Middle})
		btnH := pg.Dp(unit.Dp(36))
		footerY := ph - pad - btnH
		bodyTop := titleH
		bodyBottom := footerY - pg.Dp(unit.Dp(8))
		expected := u.shareKey
		if expected == "" {
			expected = song.ID
		}
		loading := snap.Share.SongID != expected || snap.Share.Loading
		if loading {
			u.drawTextRow(pg, image.Rect(pad, bodyTop, pw-pad, bodyBottom), i18n.T("Finding links..."), textOptions{size: 14, color: colTextDim, align: text.Middle})
		} else if bodyBottom > bodyTop {
			bodyRect := image.Rect(0, bodyTop, pw, bodyBottom)
			withRect(pg, bodyRect, func(bg layout.Context) layout.Dimensions {
				u.scrollArea(bg, "sharemodal:scroll", func(cg layout.Context) layout.Dimensions {
					return u.drawShareLinks(cg, snap.Share.Links, th)
				})
				return layout.Dimensions{Size: bodyRect.Size()}
			})
		}
		doneW := pg.Dp(unit.Dp(88))
		if maxW := pw - 2*pad; doneW > maxW {
			doneW = maxW
		}
		if doneW > 0 {
			doneX := pw - pad - doneW
			withRect(pg, image.Rect(doneX, footerY, doneX+doneW, footerY+btnH), func(b layout.Context) layout.Dimensions {
				u.button(b, "sharemodal:done", buttonSpec{Label: i18n.T("Done"), W: doneW, H: btnH, Accent: true}, th, func() {
					u.closeShareModal()
				})
				return layout.Dimensions{Size: image.Pt(doneW, btnH)}
			})
		}
	})
}
