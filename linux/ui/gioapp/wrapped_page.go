package gioapp

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/history"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
	"github.com/noanGit/aura-crossplatform/linux/ui/i18n"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
)

func wrappedMonthName(month int) string {
	names := []string{
		"", "January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
	}
	if month < 1 || month > 12 {
		return ""
	}
	return i18n.T(names[month])
}

func wrappedKindOf(w appcore.WrappedState) string {
	if w.Kind == "month" || (w.Kind == "" && w.Stats.Kind == "month") {
		return "month"
	}
	return "year"
}

func wrappedSubtitle(kind string) string {
	if kind == "month" {
		return i18n.T("Your listening month in review")
	}
	return i18n.T("Your listening year in review")
}

func wrappedPeriodLabel(w appcore.WrappedState) string {
	kind := wrappedKindOf(w)
	year := w.Year
	if year == 0 {
		year = w.Stats.Year
	}
	month := w.Month
	if month == 0 {
		month = w.Stats.Month
	}
	if kind == "month" {
		if mn := wrappedMonthName(month); mn != "" {
			return fmt.Sprintf("%s %d", mn, year)
		}
	}
	if year == 0 {
		return "—"
	}
	return strconv.Itoa(year)
}

func wrappedMinutes(stats history.Stats) int {
	minutes := stats.TotalMinutes
	if minutes <= 0 && stats.TotalDurationSeconds > 0 {
		minutes = stats.TotalDurationSeconds / 60
	}
	return minutes
}

func wrappedListeningTime(stats history.Stats) string {
	minutes := wrappedMinutes(stats)
	if minutes < 60 {
		return i18n.Tf("%d min", minutes)
	}
	h := minutes / 60
	m := minutes % 60
	if m == 0 {
		return i18n.Tf("%d h", h)
	}
	return i18n.Tf("%d h %d min", h, m)
}

func (u *UI) wrappedBody(snap appcore.Snapshot, th uiTheme) layout.Widget {
	w := snap.Wrapped
	kind := wrappedKindOf(w)
	stats := w.Stats
	children := []layout.Widget{
		u.pageHeader(i18n.T("Wrapped"), wrappedSubtitle(kind)),
		u.wrappedControlsWidget(snap, kind, th),
	}
	if !stats.HasData() {
		children = append(children, u.wrappedEmptyWidget(th))
		return u.vstack(16, children...)
	}
	children = append(children, u.wrappedHeroWidget(stats, th), u.wrappedStatsWidget(stats, th))
	keyPrefix := fmt.Sprintf("wrapped:%s:%d:%d", kind, w.Year, w.Month)
	if len(stats.TopSongs) > 0 {
		children = append(children,
			u.sectionTitle(i18n.T("Top songs")),
			u.wrappedTopSongsWidget(snap, keyPrefix, th),
		)
	}
	if len(stats.TopArtists) > 0 {
		children = append(children,
			u.sectionTitle(i18n.T("Top artists")),
			u.wrappedTopArtistsWidget(stats.TopArtists, keyPrefix, th),
		)
	}
	if len(stats.TopAlbums) > 0 {
		children = append(children,
			u.sectionTitle(i18n.T("Top albums")),
			u.wrappedTopAlbumsWidget(stats.TopAlbums, keyPrefix, th),
		)
	}
	if len(stats.TopGenres) > 0 {
		children = append(children,
			u.sectionTitle(i18n.T("Top genres")),
			u.wrappedTopGenresWidget(stats.TopGenres, keyPrefix, th),
		)
	}
	return u.vstack(16, children...)
}

func (u *UI) wrappedControlsWidget(snap appcore.Snapshot, kind string, th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		wide := W >= gtx.Dp(unit.Dp(680))
		H := gtx.Dp(unit.Dp(64))
		if !wide {
			H = gtx.Dp(unit.Dp(112))
		}
		glassPanel(gtx, image.Rect(0, 0, W, H), 16)
		pad := gtx.Dp(unit.Dp(16))
		btnH := gtx.Dp(unit.Dp(34))
		segGap := gtx.Dp(unit.Dp(4))
		yearW := gtx.Dp(unit.Dp(78))
		monthW := gtx.Dp(unit.Dp(86))
		navW := gtx.Dp(unit.Dp(32))
		curW := gtx.Dp(unit.Dp(124))
		if !wide {
			curW = gtx.Dp(unit.Dp(116))
		}
		prevSpec := buttonSpec{Icon: "chevron-left", IconSize: 15, W: navW, H: btnH, Flat: true}
		nextSpec := buttonSpec{Icon: "chevron-right", IconSize: 15, W: navW, H: btnH, Flat: true}
		drawNav := func(x, y int, key string, spec buttonSpec, fn func()) {
			withRect(gtx, image.Rect(x, y, x+navW, y+btnH), func(bg layout.Context) layout.Dimensions {
				u.button(bg, key, spec, th, fn)
				return layout.Dimensions{Size: image.Pt(navW, btnH)}
			})
		}
		drawSegments := func(y int) int {
			x := pad
			withRect(gtx, image.Rect(x, y, x+yearW, y+btnH), func(bg layout.Context) layout.Dimensions {
				u.button(bg, "wrapped:period:year", buttonSpec{Label: i18n.T("Year"), W: yearW, H: btnH, Accent: kind == "year", Flat: kind != "year", TextSize: 13}, th, func() {
					u.core.SetWrappedPeriod("year")
				})
				return layout.Dimensions{Size: image.Pt(yearW, btnH)}
			})
			x += yearW + segGap
			withRect(gtx, image.Rect(x, y, x+monthW, y+btnH), func(bg layout.Context) layout.Dimensions {
				u.button(bg, "wrapped:period:month", buttonSpec{Label: i18n.T("Month"), W: monthW, H: btnH, Accent: kind == "month", Flat: kind != "month", TextSize: 13}, th, func() {
					u.core.SetWrappedPeriod("month")
				})
				return layout.Dimensions{Size: image.Pt(monthW, btnH)}
			})
			return x + monthW
		}
		drawCurrent := func(x, y int) {
			label := i18n.T("This year")
			if kind == "month" {
				label = i18n.T("This month")
			}
			withRect(gtx, image.Rect(x, y, x+curW, y+btnH), func(bg layout.Context) layout.Dimensions {
				u.button(bg, "wrapped:current", buttonSpec{Label: label, W: curW, H: btnH, Flat: true, TextSize: 13}, th, func() {
					u.core.ResetWrappedPeriod()
				})
				return layout.Dimensions{Size: image.Pt(curW, btnH)}
			})
		}
		label := wrappedPeriodLabel(snap.Wrapped)
		drawLabel := func(x, y, w int) {
			if w < 20 {
				w = 20
			}
			u.drawTextRow(gtx, image.Rect(x, y, x+w, y+btnH), label, textOptions{size: 24, color: colText, heading: true, align: text.Middle})
		}
		if wide {
			y := (H - btnH) / 2
			segEnd := drawSegments(y)
			curX := W - pad - curW
			drawCurrent(curX, y)
			prevX := segEnd + gtx.Dp(unit.Dp(16))
			drawNav(prevX, y, "wrapped:prev", prevSpec, func() { u.core.ShiftWrappedPeriod(-1) })
			nextX := curX - gtx.Dp(unit.Dp(12)) - navW
			drawNav(nextX, y, "wrapped:next", nextSpec, func() { u.core.ShiftWrappedPeriod(1) })
			labelX := prevX + navW + gtx.Dp(unit.Dp(8))
			drawLabel(labelX, y, nextX-gtx.Dp(unit.Dp(8))-labelX)
		} else {
			y1 := gtx.Dp(unit.Dp(12))
			drawSegments(y1)
			drawCurrent(W-pad-curW, y1)
			y2 := gtx.Dp(unit.Dp(62))
			drawNav(pad, y2, "wrapped:prev", prevSpec, func() { u.core.ShiftWrappedPeriod(-1) })
			drawNav(W-pad-navW, y2, "wrapped:next", nextSpec, func() { u.core.ShiftWrappedPeriod(1) })
			labelX := pad + navW + gtx.Dp(unit.Dp(8))
			drawLabel(labelX, y2, W-pad-navW-gtx.Dp(unit.Dp(8))-labelX)
		}
		_ = snap
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) wrappedEmptyWidget(th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		H := gtx.Dp(unit.Dp(128))
		glassPanel(gtx, image.Rect(0, 0, W, H), 16)
		pad := gtx.Dp(unit.Dp(24))
		u.drawTextRect(gtx, image.Rect(pad, gtx.Dp(unit.Dp(28)), W-pad, gtx.Dp(unit.Dp(54))),
			i18n.T("No listening history for this period yet."), textOptions{size: 18, color: colText, bold: true, wrapWords: true})
		u.drawTextRect(gtx, image.Rect(pad, gtx.Dp(unit.Dp(62)), W-pad, H-gtx.Dp(unit.Dp(18))),
			i18n.T("Play some music and come back later."), textOptions{size: 14, color: colTextDim, wrapWords: true, maxLines: 2})
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) wrappedHeroWidget(stats history.Stats, th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		wide := W >= gtx.Dp(unit.Dp(680))
		H := gtx.Dp(unit.Dp(160))
		if !wide {
			H = gtx.Dp(unit.Dp(208))
		}
		glassPanel(gtx, image.Rect(0, 0, W, H), 16)
		pad := gtx.Dp(unit.Dp(24))
		u.drawTextRect(gtx, image.Rect(pad, gtx.Dp(unit.Dp(18)), W-pad, gtx.Dp(unit.Dp(34))),
			strings.ToUpper(i18n.T("Your listening personality")), textOptions{size: 11, color: colMuted, bold: true})
		personality := stats.Personality
		if strings.TrimSpace(personality) == "" {
			personality = "The Explorer"
		}
		pd := u.drawTextFlow(gtx, pad, gtx.Dp(unit.Dp(36)), W-2*pad, i18n.T(personality), textOptions{size: 44, color: colText, heading: true})
		y := gtx.Dp(unit.Dp(36)) + pd.Size.Y + gtx.Dp(unit.Dp(8))
		favGenre := stats.FavoriteGenre
		if strings.TrimSpace(favGenre) == "" {
			favGenre = "—"
		}
		favArtist := stats.FavoriteArtist
		if strings.TrimSpace(favArtist) == "" {
			favArtist = "—"
		}
		drawFav := func(x, yy, w int, label, value string) {
			if w < 40 {
				w = 40
			}
			u.drawTextRect(gtx, image.Rect(x, yy, x+w, yy+gtx.Dp(unit.Dp(16))),
				strings.ToUpper(label), textOptions{size: 10, color: colMuted, bold: true})
			u.drawTextRow(gtx, image.Rect(x, yy+gtx.Dp(unit.Dp(16)), x+w, yy+gtx.Dp(unit.Dp(42))),
				value, textOptions{size: 15, color: colText})
		}
		if wide {
			gap := gtx.Dp(unit.Dp(24))
			half := (W - 2*pad - gap) / 2
			drawFav(pad, y, half, i18n.T("Favorite genre"), favGenre)
			drawFav(pad+half+gap, y, half, i18n.T("Favorite artist"), favArtist)
		} else {
			drawFav(pad, y, W-2*pad, i18n.T("Favorite genre"), favGenre)
			y += gtx.Dp(unit.Dp(56))
			drawFav(pad, y, W-2*pad, i18n.T("Favorite artist"), favArtist)
		}
		_ = th
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) wrappedStatsWidget(stats history.Stats, th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		items := []struct {
			label string
			value string
		}{
			{i18n.T("Total plays"), fmt.Sprintf("%d", stats.TotalPlays)},
			{i18n.T("Listening time"), wrappedListeningTime(stats)},
			{i18n.T("Unique songs"), fmt.Sprintf("%d", stats.UniqueSongs)},
			{i18n.T("Unique artists"), fmt.Sprintf("%d", stats.UniqueArtists)},
			{i18n.T("Unique albums"), fmt.Sprintf("%d", stats.UniqueAlbums)},
			{i18n.T("Unique genres"), fmt.Sprintf("%d", stats.UniqueGenres)},
		}
		cols := 3
		if W < gtx.Dp(unit.Dp(620)) {
			cols = 2
		}
		gap := gtx.Dp(unit.Dp(12))
		tileW := (W - gap*(cols-1)) / cols
		if tileW < 1 {
			tileW = W
		}
		tileH := gtx.Dp(unit.Dp(86))
		rows := (len(items) + cols - 1) / cols
		for i, it := range items {
			x := (i % cols) * (tileW + gap)
			y := (i / cols) * (tileH + gap)
			withRect(gtx, image.Rect(x, y, x+tileW, y+tileH), func(tg layout.Context) layout.Dimensions {
				top := color.NRGBA{R: 0x22, G: 0x20, B: 0x29, A: 0xC8}
				bot := color.NRGBA{R: 0x15, G: 0x14, B: 0x1A, A: 0xD8}
				gradientRRect(tg, image.Rect(0, 0, tileW, tileH), tg.Dp(unit.Dp(14)), top, bot)
				strokeRRect(tg, image.Rect(0, 0, tileW-1, tileH-1), tg.Dp(unit.Dp(14)), 1, colGlassHi)
				strokeRRect(tg, image.Rect(0, 0, tileW-1, tileH-1), tg.Dp(unit.Dp(14)), 1, colGlassEdge)
				pad := tg.Dp(unit.Dp(16))
				u.drawTextRow(tg, image.Rect(pad, tg.Dp(unit.Dp(12)), tileW-pad, tg.Dp(unit.Dp(32))),
					it.label, textOptions{size: 12, color: colMuted})
				u.drawTextRow(tg, image.Rect(pad, tg.Dp(unit.Dp(32)), tileW-pad, tileH-tg.Dp(unit.Dp(10))),
					it.value, textOptions{size: 28, color: colText, heading: true})
				return layout.Dimensions{Size: image.Pt(tileW, tileH)}
			})
		}
		H := rows*tileH + maxInt(0, rows-1)*gap
		_ = th
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) wrappedTopSongsWidget(snap appcore.Snapshot, keyPrefix string, th uiTheme) layout.Widget {
	top := snap.Wrapped.Stats.TopSongs
	songs := make([]subsonic.Song, len(top))
	for i, ts := range top {
		var s subsonic.Song
		found := false
		if ts.ID != "" {
			for _, lib := range snap.LibrarySongs {
				if lib.ID == ts.ID {
					s = lib
					found = true
					break
				}
			}
		}
		if !found {
			s = subsonic.Song{
				ID:       ts.ID,
				Title:    ts.Name,
				Artist:   ts.Artist,
				ArtistID: ts.ArtistID,
				CoverArt: ts.CoverArt,
			}
		}
		songs[i] = s
	}
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		if len(top) == 0 {
			return layout.Dimensions{Size: image.Pt(W, 0)}
		}
		rowH := gtx.Dp(unit.Dp(46))
		pad := gtx.Dp(unit.Dp(6))
		H := pad*2 + len(top)*rowH
		glassPanel(gtx, image.Rect(0, 0, W, H), 14)
		innerW := W - 2*pad
		withRect(gtx, image.Rect(pad, pad, W-pad, H-pad), func(lg layout.Context) layout.Dimensions {
			for i, ts := range top {
				idx := i
				item := ts
				y := i * rowH
				withRect(lg, image.Rect(0, y, innerW, y+rowH), func(rg layout.Context) layout.Dimensions {
					_, c := u.clickable(rg, fmt.Sprintf("%s:song:%d:%s", keyPrefix, idx, item.ID), func(dg layout.Context) layout.Dimensions {
						rankW := gtxDp(dg, 40)
						timeW := gtxDp(dg, 56)
						playsW := gtxDp(dg, 88)
						right := innerW - gtxDp(dg, 12)
						timeX := right - timeW
						playsX := timeX - playsW
						contentX := rankW
						contentRight := playsX - gtxDp(dg, 8)
						if contentRight < contentX+gtxDp(dg, 60) {
							contentRight = contentX + gtxDp(dg, 60)
						}
						artistW := (contentRight - contentX) * 40 / 100
						titleRight := contentRight - artistW
						if titleRight < contentX+gtxDp(dg, 50) {
							titleRight = contentX + gtxDp(dg, 50)
						}
						artistX := titleRight + gtxDp(dg, 8)
						u.drawTextRow(dg, image.Rect(gtxDp(dg, 12), 0, rankW, rowH), fmt.Sprintf("%d", idx+1), textOptions{size: 12, color: colMuted})
						title := item.Name
						if title == "" {
							title = i18n.T("Unknown title")
						}
						u.drawTextRow(dg, image.Rect(contentX, 0, titleRight, rowH), title, textOptions{size: 14, color: colText})
						artist := item.Artist
						if artist == "" {
							artist = i18n.T("Unknown artist")
						}
						if artistX < contentRight-20 {
							u.drawTextRow(dg, image.Rect(artistX, 0, contentRight, rowH), artist, textOptions{size: 13, color: colTextDim})
						}
						u.drawTextRow(dg, image.Rect(playsX, 0, timeX-gtxDp(dg, 8), rowH), i18n.Tf("%d plays", item.Plays), textOptions{size: 12, color: colTextDim, align: text.End})
						u.drawTextRow(dg, image.Rect(timeX, 0, right, rowH), formatDuration(item.Seconds), textOptions{size: 12, color: colTextDim, align: text.End})
						if idx < len(top)-1 {
							fillRect(dg, image.Rect(8, rowH-1, innerW-8, rowH), whiteA(0x08))
						}
						return layout.Dimensions{Size: image.Pt(innerW, rowH)}
					}, func(dg layout.Context, sz image.Point, c *clickArea) {
						fillHoverRRect(dg, image.Rectangle{Max: sz}, 8, hoverA(0x0C), c.hoverT())
					})
					if c.clicked {
						u.core.PlayList(songs, idx, false)
					}
					return layout.Dimensions{Size: image.Pt(innerW, rowH)}
				})
			}
			return layout.Dimensions{Size: image.Pt(innerW, len(top)*rowH)}
		})
		_ = th
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) wrappedTopArtistsWidget(top []history.TopArtist, keyPrefix string, th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		if len(top) == 0 {
			return layout.Dimensions{Size: image.Pt(W, 0)}
		}
		rowH := gtx.Dp(unit.Dp(54))
		pad := gtx.Dp(unit.Dp(6))
		H := pad*2 + len(top)*rowH
		glassPanel(gtx, image.Rect(0, 0, W, H), 14)
		innerW := W - 2*pad
		withRect(gtx, image.Rect(pad, pad, W-pad, H-pad), func(lg layout.Context) layout.Dimensions {
			for i, ta := range top {
				idx := i
				item := ta
				y := i * rowH
				withRect(lg, image.Rect(0, y, innerW, y+rowH), func(rg layout.Context) layout.Dimensions {
					_, c := u.clickable(rg, fmt.Sprintf("%s:artist:%d:%s", keyPrefix, idx, item.ID), func(dg layout.Context) layout.Dimensions {
						rankW := gtxDp(dg, 40)
						coverSize := gtxDp(dg, 36)
						coverX := rankW
						coverY := (rowH - coverSize) / 2
						name := item.Name
						if name == "" {
							name = i18n.T("Unknown artist")
						}
						coverKey := item.ID
						if coverKey == "" {
							coverKey = name
						}
						coverID := item.CoverArt
						if coverID == "" {
							coverID = coverKey
						}
						withRect(dg, image.Rect(coverX, coverY, coverX+coverSize, coverY+coverSize), func(cg layout.Context) layout.Dimensions {
							u.drawCover(cg, name, coverKey, coverID, coverSize, coverSize/2)
							return layout.Dimensions{Size: image.Pt(coverSize, coverSize)}
						})
						timeW := gtxDp(dg, 56)
						playsW := gtxDp(dg, 88)
						right := innerW - gtxDp(dg, 12)
						timeX := right - timeW
						playsX := timeX - playsW
						nameX := coverX + coverSize + gtxDp(dg, 12)
						nameRight := playsX - gtxDp(dg, 8)
						if nameRight < nameX+30 {
							nameRight = nameX + 30
						}
						u.drawTextRow(dg, image.Rect(gtxDp(dg, 12), 0, rankW, rowH), fmt.Sprintf("%d", idx+1), textOptions{size: 12, color: colMuted})
						u.drawTextRow(dg, image.Rect(nameX, 0, nameRight, rowH), name, textOptions{size: 14, color: colText})
						u.drawTextRow(dg, image.Rect(playsX, 0, timeX-gtxDp(dg, 8), rowH), i18n.Tf("%d plays", item.Plays), textOptions{size: 12, color: colTextDim, align: text.End})
						u.drawTextRow(dg, image.Rect(timeX, 0, right, rowH), formatDuration(item.Seconds), textOptions{size: 12, color: colTextDim, align: text.End})
						if idx < len(top)-1 {
							fillRect(dg, image.Rect(8, rowH-1, innerW-8, rowH), whiteA(0x08))
						}
						return layout.Dimensions{Size: image.Pt(innerW, rowH)}
					}, func(dg layout.Context, sz image.Point, c *clickArea) {
						fillHoverRRect(dg, image.Rectangle{Max: sz}, 8, hoverA(0x0C), c.hoverT())
					})
					if c.clicked {
						u.core.OpenArtist(subsonic.Artist{ID: item.ID, Name: item.Name, CoverArt: item.CoverArt})
					}
					return layout.Dimensions{Size: image.Pt(innerW, rowH)}
				})
			}
			return layout.Dimensions{Size: image.Pt(innerW, len(top)*rowH)}
		})
		_ = th
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) wrappedTopAlbumsWidget(top []history.TopAlbum, keyPrefix string, th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		if len(top) == 0 {
			return layout.Dimensions{Size: image.Pt(W, 0)}
		}
		rowH := gtx.Dp(unit.Dp(56))
		pad := gtx.Dp(unit.Dp(6))
		H := pad*2 + len(top)*rowH
		glassPanel(gtx, image.Rect(0, 0, W, H), 14)
		innerW := W - 2*pad
		withRect(gtx, image.Rect(pad, pad, W-pad, H-pad), func(lg layout.Context) layout.Dimensions {
			for i, ta := range top {
				idx := i
				item := ta
				y := i * rowH
				withRect(lg, image.Rect(0, y, innerW, y+rowH), func(rg layout.Context) layout.Dimensions {
					_, c := u.clickable(rg, fmt.Sprintf("%s:album:%d:%s", keyPrefix, idx, item.ID), func(dg layout.Context) layout.Dimensions {
						rankW := gtxDp(dg, 40)
						coverSize := gtxDp(dg, 38)
						coverX := rankW
						coverY := (rowH - coverSize) / 2
						name := item.Name
						if name == "" {
							name = i18n.T("Unknown album")
						}
						artist := item.Artist
						if artist == "" {
							artist = i18n.T("Unknown artist")
						}
						coverKey := item.ID
						if coverKey == "" {
							coverKey = name
						}
						coverID := item.CoverArt
						if coverID == "" {
							coverID = coverKey
						}
						withRect(dg, image.Rect(coverX, coverY, coverX+coverSize, coverY+coverSize), func(cg layout.Context) layout.Dimensions {
							u.drawCover(cg, name, coverKey, coverID, coverSize, gtxDp(dg, 5))
							return layout.Dimensions{Size: image.Pt(coverSize, coverSize)}
						})
						timeW := gtxDp(dg, 56)
						playsW := gtxDp(dg, 88)
						right := innerW - gtxDp(dg, 12)
						timeX := right - timeW
						playsX := timeX - playsW
						textX := coverX + coverSize + gtxDp(dg, 12)
						textRight := playsX - gtxDp(dg, 8)
						if textRight < textX+30 {
							textRight = textX + 30
						}
						u.drawTextRow(dg, image.Rect(gtxDp(dg, 12), 0, rankW, rowH), fmt.Sprintf("%d", idx+1), textOptions{size: 12, color: colMuted})
						u.drawTextRow(dg, image.Rect(textX, rowH/2-gtxDp(dg, 22), textRight, rowH/2-gtxDp(dg, 1)), name, textOptions{size: 14, color: colText})
						u.drawTextRow(dg, image.Rect(textX, rowH/2+gtxDp(dg, 1), textRight, rowH/2+gtxDp(dg, 22)), artist, textOptions{size: 12, color: colTextDim})
						u.drawTextRow(dg, image.Rect(playsX, 0, timeX-gtxDp(dg, 8), rowH), i18n.Tf("%d plays", item.Plays), textOptions{size: 12, color: colTextDim, align: text.End})
						u.drawTextRow(dg, image.Rect(timeX, 0, right, rowH), formatDuration(item.Seconds), textOptions{size: 12, color: colTextDim, align: text.End})
						if idx < len(top)-1 {
							fillRect(dg, image.Rect(8, rowH-1, innerW-8, rowH), whiteA(0x08))
						}
						return layout.Dimensions{Size: image.Pt(innerW, rowH)}
					}, func(dg layout.Context, sz image.Point, c *clickArea) {
						fillHoverRRect(dg, image.Rectangle{Max: sz}, 8, hoverA(0x0C), c.hoverT())
					})
					if c.clicked {
						u.core.OpenAlbum(subsonic.Album{ID: item.ID, Name: item.Name, Artist: item.Artist, ArtistID: item.ArtistID, CoverArt: item.CoverArt})
					}
					return layout.Dimensions{Size: image.Pt(innerW, rowH)}
				})
			}
			return layout.Dimensions{Size: image.Pt(innerW, len(top)*rowH)}
		})
		_ = th
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) wrappedTopGenresWidget(top []history.TopGenre, keyPrefix string, th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		if len(top) == 0 {
			return layout.Dimensions{Size: image.Pt(W, 0)}
		}
		rowH := gtx.Dp(unit.Dp(42))
		pad := gtx.Dp(unit.Dp(6))
		H := pad*2 + len(top)*rowH
		glassPanel(gtx, image.Rect(0, 0, W, H), 14)
		innerW := W - 2*pad
		withRect(gtx, image.Rect(pad, pad, W-pad, H-pad), func(lg layout.Context) layout.Dimensions {
			for i, tg0 := range top {
				item := tg0
				y := i * rowH
				rankW := gtxDp(lg, 40)
				timeW := gtxDp(lg, 56)
				playsW := gtxDp(lg, 88)
				right := innerW - gtxDp(lg, 12)
				timeX := right - timeW
				playsX := timeX - playsW
				nameX := rankW
				nameRight := playsX - gtxDp(lg, 8)
				if nameRight < nameX+30 {
					nameRight = nameX + 30
				}
				u.drawTextRow(lg, image.Rect(gtxDp(lg, 12), y, rankW, y+rowH), fmt.Sprintf("%d", i+1), textOptions{size: 12, color: colMuted})
				name := item.Name
				if name == "" {
					name = i18n.T("Unknown genre")
				}
				u.drawTextRow(lg, image.Rect(nameX, y, nameRight, y+rowH), name, textOptions{size: 14, color: colText})
				u.drawTextRow(lg, image.Rect(playsX, y, timeX-gtxDp(lg, 8), y+rowH), i18n.Tf("%d plays", item.Plays), textOptions{size: 12, color: colTextDim, align: text.End})
				u.drawTextRow(lg, image.Rect(timeX, y, right, y+rowH), formatDuration(item.Seconds), textOptions{size: 12, color: colTextDim, align: text.End})
				if i < len(top)-1 {
					fillRect(lg, image.Rect(8, y+rowH-1, innerW-8, y+rowH), whiteA(0x08))
				}
			}
			return layout.Dimensions{Size: image.Pt(innerW, len(top)*rowH)}
		})
		_ = keyPrefix
		_ = th
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}
