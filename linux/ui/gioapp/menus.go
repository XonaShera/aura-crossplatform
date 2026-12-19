package gioapp

import (
	"fmt"
	"image"
	"strings"

	"github.com/adrbn/aura/linux/internal/appcore"
	"github.com/adrbn/aura/linux/internal/subsonic"
	"github.com/adrbn/aura/linux/ui/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

func (u *UI) drawSidebarSearch(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	u.focusWrap(gtx, "search", func(g layout.Context) layout.Dimensions {
		u.drawSidebarSearchContent(g, snap, th, W, H)
		return layout.Dimensions{Size: image.Pt(W, H)}
	}, func() {
		u.editorState("search").focusRequest = true
	})
}

func (u *UI) drawSidebarSearchContent(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	st := u.editorState("search")
	if !st.initialized {
		st.initialized = true
		st.ed.SingleLine = true
		st.ed.Submit = true
		st.ed.WrapPolicy = text.WrapWords
	}
	if st.focusRequest {
		gtx.Execute(key.FocusCmd{Tag: &st.ed})
		st.focusRequest = false
	}
	for {
		ev, ok := st.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			u.searchQuery = st.ed.Text()
			u.suggestHidden = false
			u.suggestions = nil
		case widget.SubmitEvent:
			text := st.ed.Text()
			u.searchQuery = text
			u.suggestHidden = true
			u.suggestions = nil
			u.core.StartSearch(text)
			st.focusRequest = true
		}
	}
	if st.focusRequest {
		gtx.Execute(key.FocusCmd{Tag: &st.ed})
		st.focusRequest = false
	}
	focused := gtx.Focused(&st.ed)
	r := image.Rect(0, 0, W, H)
	radius := H / 2
	bgAlpha := uint8(0x14)
	if focused {
		bgAlpha = 0x24
	}
	fillRRect(gtx, r, radius, surfaceA(bgAlpha))
	if focused {
		strokeRRect(gtx, image.Rect(0, 0, W-1, H-1), radius, float32(maxInt(1, gtx.Dp(unit.Dp(1.5)))), withAlpha(th.accent, 0xD8))
	} else {
		strokeRRect(gtx, image.Rect(0, 0, W-1, H-1), radius, 1, surfaceA(0x12))
	}
	iconSize := 15
	iconTint := colTextDim
	if focused {
		iconTint = th.accent
	}
	u.drawIconTintAt(gtx, gtx.Dp(unit.Dp(13)), (H-iconSize)/2, "search", iconSize, iconTint)
	textX := gtx.Dp(unit.Dp(36))
	textW := W - textX - gtx.Dp(unit.Dp(42))
	fontSize := unit.Sp(15)
	lineH := gtx.Sp(fontSize) + gtx.Dp(unit.Dp(6))
	if lineH > H-6 {
		lineH = H - 6
	}
	textY := (H - lineH) / 2
	if st.ed.Len() == 0 {
		u.drawTextRow(gtx, image.Rect(textX, 0, W-42, H), i18n.T("Search"), textOptions{size: fontSize, color: colTextDim})
		u.drawTextRow(gtx, image.Rect(W-58, 0, W-12, H), "Ctrl F", textOptions{size: 11, color: colMuted, align: text.End})
	}
	tm := op.Record(gtx.Ops)
	paint.ColorOp{Color: colText}.Add(gtx.Ops)
	textMat := tm.Stop()
	sm := op.Record(gtx.Ops)
	paint.ColorOp{Color: withAlpha(th.accent, 0x66)}.Add(gtx.Ops)
	selMat := sm.Stop()
	innerClip := clip.Rect(image.Rect(textX, 0, W-8, H)).Push(gtx.Ops)
	tr := op.Offset(image.Pt(textX, textY)).Push(gtx.Ops)
	eg := gtx
	eg.Constraints = layout.Constraints{Min: image.Pt(maxInt(10, textW), lineH), Max: image.Pt(maxInt(10, textW), lineH)}
	st.ed.Layout(eg, u.shaper, textFont(false), fontSize, textMat, selMat)
	tr.Pop()
	innerClip.Pop()

	// recompute suggestions when query or library changed
	if !u.suggestHidden {
		q := strings.TrimSpace(st.ed.Text())
		libSig := fmt.Sprintf("%d/%d/%d", len(snap.LibraryArtists), len(snap.LibraryAlbums), len(snap.LibrarySongs))
		if q == "" {
			u.suggestions = nil
			u.lastSuggestQuery = ""
			u.lastSuggestLib = libSig
		} else if q != u.lastSuggestQuery || libSig != u.lastSuggestLib {
			u.suggestions = u.core.Suggestions(q)
			u.lastSuggestQuery = q
			u.lastSuggestLib = libSig
		}
	} else {
		u.suggestions = nil
	}
}

func (u *UI) drawSuggestionsOverlay(gtx layout.Context, snap appcore.Snapshot, W, H int) {
	if len(u.suggestions) == 0 {
		return
	}
	x := u.searchRect.Min.X
	y := u.searchRect.Max.Y + 4
	sw := u.searchRect.Dx()
	rowH := 34
	ph := len(u.suggestions)*rowH + 10
	rect := image.Rect(x, y, x+sw, y+ph)
	u.suggestionsRect = rect
	glassPanel(gtx, rect, 12)
	withRect(gtx, rect, func(g layout.Context) layout.Dimensions {
		curW, curH := rect.Dx(), rect.Dy()
		for i, s := range u.suggestions {
			idx := i
			sg := s
			ry := 5 + i*rowH
			withRect(g, image.Rect(5, ry, curW-5, ry+rowH), func(rg layout.Context) layout.Dimensions {
				_, c := u.clickable(rg, fmt.Sprintf("suggest:%d", idx), func(dg layout.Context) layout.Dimensions {
					kindW := gtxDp(dg, 52)
					u.drawTextRow(dg, image.Rect(8, 0, curW-14-kindW, rowH), sg.Text, textOptions{size: 13, color: colText})
					u.drawTextRow(dg, image.Rect(curW-14-kindW, 0, curW-14, rowH), i18n.T(sg.Kind), textOptions{size: 11, color: colMuted, align: text.End})
					return layout.Dimensions{Size: image.Pt(curW-10, rowH)}
				}, func(dg layout.Context, sz image.Point, c *clickArea) {
					if c.hovered {
						fillRRect(dg, image.Rectangle{Max: sz}, 7, whiteA(0x0C))
					}
				})
				if c.clicked {
					u.core.OpenSuggestion(sg)
					u.suggestHidden = true
					u.suggestions = nil
				}
				return layout.Dimensions{Size: image.Pt(curW-10, rowH)}
			})
		}
		return layout.Dimensions{Size: image.Pt(curW, curH)}
	})
}

func (u *UI) drawModalBackdrop(gtx layout.Context, key string, W, H int, onDismiss func()) {
	withRect(gtx, image.Rect(0, 0, W, H), func(g layout.Context) layout.Dimensions {
		_, c := u.clickable(g, key, func(dg layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(W, H)}
		}, nil)
		if c.clicked && onDismiss != nil {
			onDismiss()
		}
		return layout.Dimensions{Size: image.Pt(W, H)}
	})
}

func (u *UI) drawServerMenuOverlay(gtx layout.Context, snap appcore.Snapshot, W, H int) {
	u.drawModalBackdrop(gtx, "servermenu:backdrop", W, H, func() { u.serverMenuOpen = false })
	th := makeTheme(snap)
	servers := snap.Cfg.Servers
	rowH := 40
	sep := 9
	ph := 12 + len(servers)*rowH + 80 + sep + 40
	if len(servers) > 0 {
		ph += sep
	}
	pw := 264
	x := u.serverPillRect.Min.X
	if x+pw > W-8 {
		x = W - pw - 8
	}
	if x < 8 {
		x = 8
	}
	y := u.serverPillRect.Min.Y - ph - 8
	if y < 8 {
		y = u.serverPillRect.Max.Y + 8
	}
	if y+ph > H-8 {
		y = H - ph - 8
	}
	rect := image.Rect(x, y, x+pw, y+ph)
	glassPanel(gtx, rect, 14)
	withRect(gtx, rect, func(g layout.Context) layout.Dimensions {
		px, py := 6, 6
		for i, srv := range servers {
			server := srv
			idx := i
			ry := py + i*rowH
			withRect(g, image.Rect(px, ry, pw-px, ry+rowH), func(rg layout.Context) layout.Dimensions {
				_, c := u.clickable(rg, fmt.Sprintf("servermenu:item:%d:%s", idx, server.ID), func(dg layout.Context) layout.Dimensions {
					u.drawTextRow(dg, image.Rect(10, 0, pw-110, rowH), appcore.ServerDisplayName(server), textOptions{size: 13, color: colText})
					if server.ID == snap.Cfg.CurrentServer {
						u.drawTextRow(dg, image.Rect(pw-104, 0, pw-20, rowH), i18n.T("Active"), textOptions{size: 11, color: th.accent, bold: true, align: text.End})
					} else {
						u.drawTextRow(dg, image.Rect(pw-150, 0, pw-16, rowH), server.URL, textOptions{size: 11, color: colMuted, align: text.End})
					}
					return layout.Dimensions{Size: image.Pt(pw-2*px, rowH)}
				}, func(dg layout.Context, sz image.Point, c *clickArea) {
					if c.hovered {
						fillRRect(dg, image.Rectangle{Max: sz}, 8, whiteA(0x0C))
					}
				})
				if c.clicked {
					u.serverMenuOpen = false
					u.core.UseServer(server.ID)
				}
				return layout.Dimensions{Size: image.Pt(pw-2*px, rowH)}
			})
		}
		manageY := py + len(servers)*rowH
		if len(servers) > 0 {
			fillRect(g, image.Rect(px+8, manageY+sep/2-1, pw-px-8, manageY+sep/2+1), whiteA(0x18))
			manageY += sep
		}
		withRect(g, image.Rect(px, manageY, pw-px, manageY+40), func(rg layout.Context) layout.Dimensions {
			_, c := u.clickable(rg, "servermenu:refresh", func(dg layout.Context) layout.Dimensions {
				u.drawIconTintAt(dg, 10, (40-15)/2, "repeat", 15, colTextDim)
				u.drawTextRow(dg, image.Rect(34, 0, pw-2*px-16, 40), i18n.T("Refresh Server"), textOptions{size: 13, color: colText})
				return layout.Dimensions{Size: image.Pt(pw-2*px, 40)}
			}, func(dg layout.Context, sz image.Point, c *clickArea) {
				if c.hovered {
					fillRRect(dg, image.Rectangle{Max: sz}, 8, whiteA(0x0C))
				}
			})
			if c.clicked {
				u.serverMenuOpen = false
				u.core.RefreshServer()
			}
			return layout.Dimensions{Size: image.Pt(pw-2*px, 40)}
		})
		manageY += 40
		withRect(g, image.Rect(px, manageY, pw-px, manageY+40), func(rg layout.Context) layout.Dimensions {
			_, c := u.clickable(rg, "servermenu:manage", func(dg layout.Context) layout.Dimensions {
				u.drawTextRow(dg, image.Rect(10, 0, pw-2*px-16, 40), i18n.T("Manage servers..."), textOptions{size: 13, color: colText})
				return layout.Dimensions{Size: image.Pt(pw-2*px, 40)}
			}, func(dg layout.Context, sz image.Point, c *clickArea) {
				if c.hovered {
					fillRRect(dg, image.Rectangle{Max: sz}, 8, whiteA(0x0C))
				}
			})
			if c.clicked {
				u.serverMenuOpen = false
				u.settingsSwitchPane("servers")
				u.core.OpenSettings()
			}
			return layout.Dimensions{Size: image.Pt(pw-2*px, 40)}
		})
		manageY += 40
		fillRect(g, image.Rect(px+8, manageY+sep/2-1, pw-px-8, manageY+sep/2+1), whiteA(0x18))
		manageY += sep
		withRect(g, image.Rect(px, manageY, pw-px, manageY+40), func(rg layout.Context) layout.Dimensions {
			rowW := pw - 2*px
			incognito := !snap.Cfg.DiscordEnabled
			_, c := u.clickable(rg, "servermenu:incognito", func(dg layout.Context) layout.Dimensions {
				labelColor := colText
				if incognito {
					labelColor = th.accent
				}
				u.drawTextRow(dg, image.Rect(10, 0, rowW-62, 40), i18n.T("Incognito Mode"), textOptions{size: 13, color: labelColor})
				withRect(dg, image.Rect(rowW-54, 8, rowW-12, 32), func(sg layout.Context) layout.Dimensions {
					drawSwitchView(sg, 42, 24, incognito, th)
					return layout.Dimensions{Size: image.Pt(42, 24)}
				})
				return layout.Dimensions{Size: image.Pt(rowW, 40)}
			}, func(dg layout.Context, sz image.Point, c *clickArea) {
				if c.hovered {
					fillRRect(dg, image.Rectangle{Max: sz}, 8, whiteA(0x0C))
				}
			})
			if c.clicked {
				u.core.SetDiscordEnabled(!snap.Cfg.DiscordEnabled)
			}
			return layout.Dimensions{Size: image.Pt(rowW, 40)}
		})
		return layout.Dimensions{Size: rect.Size()}
	})
}

type menuItem struct {
	label  string
	action func()
	header bool
	rating bool
}

func (u *UI) drawTrackMenuOverlay(gtx layout.Context, snap appcore.Snapshot, W, H int) {
	u.drawModalBackdrop(gtx, "trackmenu:backdrop", W, H, func() { u.trackMenuOpen = false })
	song := u.trackMenuSong
	th := makeTheme(snap)
	starred := false
	if v, ok := snap.FavOverrides[song.ID]; ok {
		starred = v
	} else {
		starred = song.Starred != ""
	}
	var items []menuItem
	closeAnd := func(fn func()) func() {
		return func() {
			u.trackMenuOpen = false
			if fn != nil {
				fn()
			}
		}
	}
	items = append(items,
		menuItem{label: i18n.T("Play"), header: true},
		menuItem{label: i18n.T("Play now"), action: closeAnd(func() { u.core.PlayNow(song) })},
		menuItem{label: i18n.T("Play next"), action: closeAnd(func() { u.core.QueueNext(song) })},
		menuItem{label: i18n.T("Add to queue"), action: closeAnd(func() { u.core.QueueAdd(song) })},
		menuItem{label: i18n.T("Start track radio"), action: closeAnd(func() { u.core.StartTrackRadio(song) })},
		menuItem{label: i18n.T("Library"), header: true},
		menuItem{label: i18n.T("Add to Playlist..."), action: closeAnd(func() { u.openAddToPlaylistModal(song, snap) })},
		menuItem{label: i18n.T("Open Playlists"), action: closeAnd(func() { u.core.SelectRoute("playlists") })},
		menuItem{label: favoriteLabel(starred), action: closeAnd(func() { u.core.ToggleFavorite(song) })},
		menuItem{label: i18n.T("Set rating"), header: true},
		menuItem{rating: true},
		menuItem{label: i18n.T("Actions"), header: true},
	)
	if job, ok := downloadJobForSong(snap, song.ID); ok {
		items = append(items,
			menuItem{label: i18n.T("Remove Download"), action: closeAnd(func() { u.core.DownloadRemove(job.ID, false) })},
			menuItem{label: i18n.T("Delete file"), action: closeAnd(func() { u.core.DownloadRemove(job.ID, true) })},
		)
	} else {
		items = append(items, menuItem{label: i18n.T("Download"), action: closeAnd(func() { u.core.DownloadSong(song) })})
	}
	items = append(items,
		menuItem{label: i18n.T("Share item"), action: closeAnd(func() { u.core.SetNote("Sharing is not available yet.") })},
		menuItem{label: i18n.T("Go to"), header: true},
		menuItem{label: i18n.T("Go to Album"), action: closeAnd(func() { u.core.GoToAlbum(song) })},
		menuItem{label: i18n.T("Go to Artist"), action: closeAnd(func() { u.core.GoToArtist(song) })},
		menuItem{label: i18n.T("Show track in file manager"), action: closeAnd(func() { u.core.ShowTrackPath(song) })},
		menuItem{label: i18n.T("Info"), header: true},
		menuItem{label: i18n.T("Edit Metadata"), action: closeAnd(func() { u.core.SetNote("Metadata editing is not available yet.") })},
		menuItem{label: i18n.T("Get info"), action: closeAnd(func() { u.core.GetTrackInfo(song) })},
	)
	pw := 264
	rowH := 30
	headerH := 22
	ratingH := 36
	contentH := 10
	for _, it := range items {
		switch {
		case it.header:
			contentH += headerH
		case it.rating:
			contentH += ratingH
		default:
			contentH += rowH
		}
	}
	maxH := H - 24
	if maxH > 620 {
		maxH = 620
	}
	ph := contentH
	if ph > maxH {
		ph = maxH
	}
	x := u.trackMenuPos.X
	y := u.trackMenuPos.Y
	if x+pw > W-8 {
		x = W - pw - 8
	}
	if x < 8 {
		x = 8
	}
	if y+ph > H-8 {
		y = H - ph - 8
	}
	if y < 8 {
		y = 8
	}
	rect := image.Rect(x, y, x+pw, y+ph)
	glassPanel(gtx, rect, 14)
	withRect(gtx, rect, func(g layout.Context) layout.Dimensions {
		u.scrollArea(g, "trackmenu:scroll", func(g layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(6), Left: unit.Dp(6), Right: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(g, func(g layout.Context) layout.Dimensions {
				return u.fullWidth(g, func(g layout.Context) layout.Dimensions {
					innerW := g.Constraints.Max.X
					y := 0
					for i, it := range items {
						idx := i
						item := it
						if item.header {
							u.drawTextRect(g, image.Rect(8, y+4, innerW-8, y+headerH), strings.ToUpper(item.label), textOptions{size: 10, color: colFaint, bold: true})
							y += headerH
							continue
						}
						if item.rating {
							rx := 4
							withRect(g, image.Rect(0, y, innerW, y+ratingH), func(rg layout.Context) layout.Dimensions {
								for rating := 1; rating <= 5; rating++ {
									rv := rating
									bw := gtxDp(rg, 32)
									withRect(rg, image.Rect(rx, 2, rx+bw, ratingH-2), func(bg layout.Context) layout.Dimensions {
										u.button(bg, fmt.Sprintf("trackmenu:rate:%d", rv), buttonSpec{Label: fmt.Sprintf("%d", rv), W: bw, H: ratingH - 4, Flat: true, TextSize: 11}, th, func() {
											u.trackMenuOpen = false
											u.core.SetSongRating(song, rv)
										})
										return layout.Dimensions{Size: image.Pt(bw, ratingH-4)}
									})
									rx += bw + gtxDp(rg, 4)
								}
								cw := gtxDp(rg, 62)
								withRect(rg, image.Rect(rx, 2, rx+cw, ratingH-2), func(bg layout.Context) layout.Dimensions {
									u.button(bg, "trackmenu:rate:0", buttonSpec{Label: i18n.T("Clear rating"), W: cw, H: ratingH - 4, Flat: true, TextSize: 11}, th, func() {
										u.trackMenuOpen = false
										u.core.SetSongRating(song, 0)
									})
									return layout.Dimensions{Size: image.Pt(cw, ratingH-4)}
								})
								return layout.Dimensions{Size: image.Pt(innerW, ratingH)}
							})
							y += ratingH
							continue
						}
						withRect(g, image.Rect(0, y, innerW, y+rowH), func(rg layout.Context) layout.Dimensions {
							_, c := u.clickable(rg, fmt.Sprintf("trackmenu:item:%d", idx), func(dg layout.Context) layout.Dimensions {
								u.drawTextRow(dg, image.Rect(10, 0, innerW-10, rowH), item.label, textOptions{size: 13, color: colText})
								return layout.Dimensions{Size: image.Pt(innerW, rowH)}
							}, func(dg layout.Context, sz image.Point, c *clickArea) {
								if c.hovered {
									fillRRect(dg, image.Rectangle{Max: sz}, 7, whiteA(0x0C))
								}
							})
							if c.clicked && item.action != nil {
								item.action()
							}
							return layout.Dimensions{Size: image.Pt(innerW, rowH)}
						})
						y += rowH
					}
					return layout.Dimensions{Size: image.Pt(innerW, y)}
				})
			})
		})
		return layout.Dimensions{Size: rect.Size()}
	})
}

func favoriteLabel(starred bool) string {
	if starred {
		return i18n.T("Remove from favorites")
	}
	return i18n.T("Add to favorites")
}

var _ = subsonic.Song{}
