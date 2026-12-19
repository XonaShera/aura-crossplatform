package gioapp

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/discover"
	"github.com/noanGit/aura-crossplatform/linux/ui/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
)

// --- Made For You state helpers ---

func (u *UI) syncMadeSelection(snap appcore.Snapshot) {
	if snap.Route.Name != "made" {
		u.selectedMixID = ""
		return
	}
	if u.selectedMixID == "" {
		return
	}
	if !snap.MixesReady || len(snap.Mixes) == 0 {
		u.selectedMixID = ""
		return
	}
	if _, ok := discover.MixByID(snap.Mixes, u.selectedMixID); !ok {
		u.selectedMixID = ""
	}
}

func (u *UI) selectedMix(snap appcore.Snapshot) (discover.Mix, bool) {
	if u.selectedMixID == "" || !snap.MixesReady {
		return discover.Mix{}, false
	}
	return discover.MixByID(snap.Mixes, u.selectedMixID)
}

func (u *UI) madeDetailVisible(snap appcore.Snapshot) bool {
	_, ok := u.selectedMix(snap)
	return ok && u.selectedMixID != ""
}

func mixSongCount(mix discover.Mix) int {
	if n := len(mix.Songs); n > 0 {
		return n
	}
	return mix.SongCount
}

func mixDurationSeconds(mix discover.Mix) int {
	if mix.DurationSeconds > 0 {
		return mix.DurationSeconds
	}
	total := 0
	for _, song := range mix.Songs {
		total += song.Duration
	}
	return total
}

func mixDisplayTitle(mix discover.Mix) string {
	title := strings.TrimSpace(i18n.T(mix.Title))
	if title == "" {
		title = i18n.T("Mix")
	}
	return title
}

func mixDisplaySubtitle(mix discover.Mix) string {
	return strings.TrimSpace(i18n.T(mix.Subtitle))
}

func mixKindLabel(kind discover.MixKind) string {
	switch kind {
	case discover.KindTime:
		return i18n.T("For right now")
	case discover.KindMood:
		return i18n.T("Moods")
	case discover.KindGenre:
		return i18n.T("Genres")
	case discover.KindDiscovery:
		return i18n.T("Discover")
	case discover.KindRetrospective:
		return i18n.T("Retrospective")
	default:
		return i18n.T("Mixes")
	}
}

func mixCategoryLabel(mix discover.Mix) string {
	cat := strings.TrimSpace(i18n.T(mix.Category))
	if cat == "" {
		cat = mixKindLabel(mix.Kind)
	}
	return cat
}

func mixMetaLine(mix discover.Mix) string {
	parts := []string{i18n.NSongs(mixSongCount(mix))}
	if seconds := mixDurationSeconds(mix); seconds > 0 {
		parts = append(parts, formatDuration(seconds))
	}
	return strings.Join(parts, " · ")
}

// mixPalette returns the three palette colours for a mix, falling back to the
// deterministic cover palette if a palette entry is missing or malformed.
func mixPalette(mix discover.Mix) (color.NRGBA, color.NRGBA, color.NRGBA) {
	defTop, defBot := coverColors(mix.ID)
	defMid := lerpN(defTop, defBot, 0.5)
	pick := func(hex string, fallback color.NRGBA) color.NRGBA {
		raw := strings.TrimSpace(hex)
		if len(strings.TrimPrefix(raw, "#")) != 6 {
			return fallback
		}
		return parseHexColor(raw)
	}
	p0 := mix.Palette[0]
	if strings.TrimSpace(p0) == "" {
		p0 = mix.Accent
	}
	c0 := pick(p0, defTop)
	c1 := pick(mix.Palette[1], defMid)
	c2 := pick(mix.Palette[2], defBot)
	return c0, c1, c2
}

func mixCardBackground(gtx layout.Context, size image.Point, mix discover.Mix, radius int, hover float32) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	c0, c1, c2 := mixPalette(mix)
	top := lerpN(c0, c1, 0.18)
	top = lerpN(top, colBase, 0.46)
	bot := lerpN(c2, colBase, 0.78)
	top = hoverMix(top, colText, 0.09*hover)
	bot = hoverMix(bot, colText, 0.05*hover)
	r := image.Rectangle{Max: size}
	shadowRRect(gtx, r, radius, gtx.Dp(unit.Dp(5)), 80)
	gradientRRect(gtx, r, radius, top, bot)
	strokeRRect(gtx, image.Rect(0, 0, size.X-1, size.Y-1), radius, 1, colGlassHi)
	strokeRRect(gtx, image.Rect(1, 1, size.X-2, size.Y-2), radius, 1, colGlassEdge)
}

func mixHeroBackground(gtx layout.Context, r image.Rectangle, radius int, mix discover.Mix) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	c0, c1, c2 := mixPalette(mix)
	top := lerpN(c0, c1, 0.18)
	top = lerpN(top, colBase, 0.44)
	bot := lerpN(c2, colBase, 0.78)
	shadowRRect(gtx, r, radius, gtx.Dp(unit.Dp(8)), 110)
	gradientRRect(gtx, r, radius, top, bot)
	strokeRRect(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X-1, r.Max.Y-1), radius, 1, colGlassHi)
	strokeRRect(gtx, image.Rect(r.Min.X+1, r.Min.Y+1, r.Max.X-1, r.Max.Y-1), radius, 1, colGlassEdge)
}

// drawMixArt paints a rounded collage tile for a mix using its palette and up
// to four cover arts. Without cover art it falls back to a large category glyph.
func (u *UI) drawMixArt(gtx layout.Context, mix discover.Mix, size, radius int) {
	if size <= 0 {
		return
	}
	c0, c1, c2 := mixPalette(mix)
	r := image.Rect(0, 0, size, size)
	gradientRRect(gtx, r, radius, lerpN(c0, colBase, 0.28), lerpN(c2, colBase, 0.56))

	arts := mix.CollageCoverArts
	if len(arts) == 0 && strings.TrimSpace(mix.CoverArt) != "" {
		arts = []string{mix.CoverArt}
	}
	// Drop empty entries so the collage stays dense.
	clean := make([]string, 0, len(arts))
	for _, art := range arts {
		if strings.TrimSpace(art) != "" {
			clean = append(clean, art)
		}
	}
	arts = clean

	if len(arts) >= 2 {
		clipArea := clip.UniformRRect(r, radius).Push(gtx.Ops)
		gap := maxInt(1, gtx.Dp(unit.Dp(2)))
		cell := (size - gap) / 2
		if cell > 0 {
			palette := [3]color.NRGBA{c0, c1, c2}
			for i := 0; i < 4; i++ {
				x := (i % 2) * (cell + gap)
				y := (i / 2) * (cell + gap)
				rr := image.Rect(x, y, x+cell, y+cell)
				if i < len(arts) {
					art := arts[i]
					idx := i
					withRect(gtx, rr, func(gg layout.Context) layout.Dimensions {
						u.drawCover(gg, mix.Title, fmt.Sprintf("%s:art:%d", mix.ID, idx), art, cell, 0)
						return layout.Dimensions{Size: image.Pt(cell, cell)}
					})
				} else {
					fillRect(gtx, rr, lerpN(palette[i%len(palette)], colBase, 0.42))
				}
			}
		}
		clipArea.Pop()
	} else if len(arts) == 1 {
		clipArea := clip.UniformRRect(r, radius).Push(gtx.Ops)
		withRect(gtx, r, func(gg layout.Context) layout.Dimensions {
			u.drawCover(gg, mix.Title, mix.ID+":art", arts[0], size, 0)
			return layout.Dimensions{Size: image.Pt(size, size)}
		})
		clipArea.Pop()
	} else {
		label := mixCategoryLabel(mix)
		if strings.TrimSpace(label) == "" {
			label = mix.Title
		}
		fontSize := unit.Sp(float64(size) * 0.34)
		gtx2 := gtx
		gtx2.Constraints = layout.Exact(image.Pt(size, size))
		layout.Center.Layout(gtx2, func(g layout.Context) layout.Dimensions {
			return u.drawText(g, initials(label), textOptions{size: fontSize, color: whiteA(0xD8), heading: true, bold: true})
		})
	}
	strokeRRect(gtx, image.Rect(0, 0, size-1, size-1), radius, 1, whiteA(0x22))
}

// --- Mix list ---

type mixGroup struct {
	kind  discover.MixKind
	label string
	mixes []discover.Mix
}

func groupedMixes(mixes []discover.Mix) []mixGroup {
	order := []discover.MixKind{
		discover.KindTime,
		discover.KindMood,
		discover.KindGenre,
		discover.KindDiscovery,
		discover.KindRetrospective,
	}
	seen := map[discover.MixKind]bool{}
	for _, kind := range order {
		seen[kind] = true
	}
	groups := make([]mixGroup, 0, len(order)+1)
	for _, kind := range order {
		matches := discover.FilterByKind(mixes, kind)
		if len(matches) == 0 {
			continue
		}
		groups = append(groups, mixGroup{kind: kind, label: mixKindLabel(kind), mixes: matches})
	}
	// Preserve any future/unknown kinds instead of dropping them.
	var extras []discover.Mix
	for _, mix := range mixes {
		if !seen[mix.Kind] {
			extras = append(extras, mix)
		}
	}
	if len(extras) > 0 {
		groups = append(groups, mixGroup{kind: "", label: i18n.T("Mixes"), mixes: extras})
	}
	return groups
}

func (u *UI) mixCard(gtx layout.Context, keyPrefix string, mix discover.Mix, idx int, th uiTheme, snap appcore.Snapshot) layout.Dimensions {
	W := gtx.Constraints.Max.X
	H := gtx.Constraints.Max.Y
	if W <= 0 || H <= 0 {
		return layout.Dimensions{}
	}
	_ = th
	_ = snap
	key := fmt.Sprintf("%s:mix:%d:%s", keyPrefix, idx, mix.ID)
	_, c := u.clickable(gtx, key, func(g layout.Context) layout.Dimensions {
		pad := g.Dp(unit.Dp(14))
		artSize := g.Dp(unit.Dp(48))
		withRect(g, image.Rect(pad, pad, pad+artSize, pad+artSize), func(ag layout.Context) layout.Dimensions {
			u.drawMixArt(ag, mix, artSize, ag.Dp(unit.Dp(11)))
			return layout.Dimensions{Size: image.Pt(artSize, artSize)}
		})
		catRect := image.Rect(pad+artSize+10, pad, W-pad, pad+g.Dp(unit.Dp(16)))
		if catRect.Dx() > 12 {
			u.drawTextRow(g, catRect, strings.ToUpper(mixCategoryLabel(mix)), textOptions{size: 10, color: colTextDim, bold: true, align: text.End})
		}
		ty := pad + artSize + g.Dp(unit.Dp(10))
		u.drawTextRow(g, image.Rect(pad, ty, W-pad, ty+g.Dp(unit.Dp(24))), mixDisplayTitle(mix), textOptions{size: 18, color: colText, bold: true})
		sy := ty + g.Dp(unit.Dp(24))
		if sub := mixDisplaySubtitle(mix); sub != "" {
			u.drawTextRow(g, image.Rect(pad, sy, W-pad, sy+g.Dp(unit.Dp(18))), sub, textOptions{size: 12, color: colTextDim})
		}
		fy := H - pad - g.Dp(unit.Dp(18))
		if fy < sy+g.Dp(unit.Dp(18)) {
			fy = sy + g.Dp(unit.Dp(18))
		}
		u.drawTextRow(g, image.Rect(pad, fy, W-pad, fy+g.Dp(unit.Dp(18))), mixMetaLine(mix), textOptions{size: 12, color: colMuted})
		return layout.Dimensions{Size: image.Pt(W, H)}
	}, func(g layout.Context, sz image.Point, c *clickArea) {
		mixCardBackground(g, sz, mix, g.Dp(unit.Dp(15)), c.hoverT())
	})
	if c.clicked {
		u.selectedMixID = mix.ID
	}
	return layout.Dimensions{Size: image.Pt(W, H)}
}

func (u *UI) mixGrid(gtx layout.Context, keyPrefix string, mixes []discover.Mix, th uiTheme, snap appcore.Snapshot) layout.Dimensions {
	W := gtx.Constraints.Max.X
	if W <= 0 {
		W = 600
	}
	gap := gtx.Dp(unit.Dp(18))
	minW := gtx.Dp(unit.Dp(210))
	if minW > W {
		minW = maxInt(gtx.Dp(unit.Dp(140)), W)
	}
	cols := (W + gap) / (minW + gap)
	if cols < 1 {
		cols = 1
	}
	if cols > 4 {
		cols = 4
	}
	cardW := (W - gap*(cols-1)) / cols
	if cardW < 1 {
		cardW = W
	}
	cardH := gtx.Dp(unit.Dp(178))
	rows := (len(mixes) + cols - 1) / cols
	totalH := rows*cardH + maxInt(0, rows-1)*gap
	for i, mix := range mixes {
		mx := mix
		idx := i
		x := (i % cols) * (cardW + gap)
		y := (i / cols) * (cardH + gap)
		withRect(gtx, image.Rect(x, y, x+cardW, y+cardH), func(cg layout.Context) layout.Dimensions {
			u.mixCard(cg, keyPrefix, mx, idx, th, snap)
			return layout.Dimensions{Size: image.Pt(cardW, cardH)}
		})
	}
	return layout.Dimensions{Size: image.Pt(W, totalH)}
}

func (u *UI) madeNoticeCard(title, body, actionLabel, actionKey string, th uiTheme, onAction func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		H := gtx.Dp(unit.Dp(128))
		if actionLabel != "" && onAction != nil {
			H = gtx.Dp(unit.Dp(178))
		}
		glassPanel(gtx, image.Rect(0, 0, W, H), 16)
		pad := gtx.Dp(unit.Dp(24))
		u.drawTextRect(gtx, image.Rect(pad, pad, W-pad, pad+gtx.Dp(unit.Dp(30))),
			title, textOptions{size: 20, color: colText, bold: true})
		bodyTop := pad + gtx.Dp(unit.Dp(36))
		u.drawTextRect(gtx, image.Rect(pad, bodyTop, W-pad, bodyTop+gtx.Dp(unit.Dp(42))),
			body, textOptions{size: 14, color: colTextDim, wrapWords: true, maxLines: 2})
		if actionLabel != "" && onAction != nil {
			bw := gtx.Dp(unit.Dp(184))
			if bw > W-2*pad {
				bw = W - 2*pad
			}
			bh := gtx.Dp(unit.Dp(38))
			by := H - pad - bh
			withRect(gtx, image.Rect(pad, by, pad+bw, by+bh), func(bg layout.Context) layout.Dimensions {
				u.button(bg, actionKey, buttonSpec{Label: actionLabel, Icon: "repeat", IconSize: 14, W: bw, H: bh, TextSize: 14}, th, onAction)
				return layout.Dimensions{Size: image.Pt(bw, bh)}
			})
		}
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) madeListBody(snap appcore.Snapshot, th uiTheme) layout.Widget {
	header := u.pageHeaderWithActions(
		i18n.T("Made For You"),
		i18n.T("Built from what you've been listening to"),
		200, 38,
		func(gtx layout.Context) layout.Dimensions {
			W := gtx.Constraints.Max.X
			H := gtx.Constraints.Max.Y
			if W <= 0 {
				W = gtx.Dp(unit.Dp(200))
			}
			if H <= 0 {
				H = gtx.Dp(unit.Dp(38))
			}
			u.button(gtx, "made:regenerate", buttonSpec{
				Label:    i18n.T("Regenerate"),
				Icon:     "repeat",
				IconSize: 14,
				W:        W,
				H:        H,
				TextSize: 14,
			}, th, func() {
				u.core.RegenerateMixes()
			})
			return layout.Dimensions{Size: image.Pt(W, H)}
		},
	)
	if !snap.SongsLoaded {
		return u.vstack(18,
			header,
			u.madeNoticeCard(
				i18n.T("Loading your library..."),
				i18n.T("Building your mixes..."),
				"", "", th, nil,
			),
		)
	}
	if !snap.MixesReady || len(snap.Mixes) == 0 {
		return u.vstack(18,
			header,
			u.madeNoticeCard(
				i18n.T("No mixes yet"),
				i18n.T("Your library is empty. Add some music to your server to get personal mixes."),
				i18n.T("Regenerate"),
				"made:empty:regenerate",
				th,
				func() { u.core.RegenerateMixes() },
			),
		)
	}
	groups := groupedMixes(snap.Mixes)
	children := make([]layout.Widget, 0, len(groups)+1)
	children = append(children, header)
	for _, group := range groups {
		grp := group
		keyPrefix := fmt.Sprintf("made:list:%s", grp.kind)
		heading := u.textWidget(grp.label, textOptions{size: 30, color: colText, heading: true})
		grid := func(gtx layout.Context) layout.Dimensions {
			return u.mixGrid(gtx, keyPrefix, grp.mixes, th, snap)
		}
		children = append(children, u.vstack(10, heading, grid))
	}
	return u.vstack(22, children...)
}

// --- Mix detail ---

func (u *UI) mixDetailHeaderWidget(mix discover.Mix, th uiTheme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		gtx.Constraints.Min.X = W
		wide := W >= gtx.Dp(unit.Dp(600))
		title := mixDisplayTitle(mix)
		subtitle := mixDisplaySubtitle(mix)
		category := strings.ToUpper(mixCategoryLabel(mix))
		count := mixSongCount(mix)

		info := func(g layout.Context) layout.Dimensions {
			titleSize := unit.Sp(50)
			if !wide {
				titleSize = unit.Sp(38)
			}
			children := []layout.Widget{
				u.textWidget(category, textOptions{size: 11, color: colTextDim, bold: true}),
				u.wrappedTextWidget(title, textOptions{size: titleSize, color: colText, heading: true, wrapWords: true}, 0),
			}
			if subtitle != "" {
				children = append(children, u.wrappedTextWidget(subtitle, textOptions{size: 15, color: colTextDim, wrapWords: true}, 0))
			}
			children = append(children, u.textWidget(mixMetaLine(mix), textOptions{size: 14, color: colTextDim}))
			children = append(children, func(g layout.Context) layout.Dimensions {
				H := g.Dp(unit.Dp(38))
				specs := []buttonSpec{
					{Label: i18n.T("Play"), Icon: "play", IconSize: 15, H: H, W: g.Dp(unit.Dp(108)), Accent: true, Disabled: count == 0},
					{Label: i18n.T("Shuffle"), Icon: "shuffle", IconSize: 15, H: H, W: g.Dp(unit.Dp(144)), Disabled: count == 0},
					{Label: i18n.T("Regenerate"), Icon: "repeat", IconSize: 15, H: H, W: g.Dp(unit.Dp(168)), Flat: true},
				}
				d := u.drawActionButtonsFlow(g, "made:detail:actions:"+mix.ID, specs, th, []func(){
					func() { u.core.PlayList(mix.Songs, 0, false) },
					func() { u.core.PlayList(mix.Songs, 0, true) },
					func() { u.core.RegenerateMixes() },
				})
				return layout.Dimensions{Size: image.Pt(g.Constraints.Max.X, d.Size.Y)}
			})
			return u.vstack(8, children...)(g)
		}

		art := func(g layout.Context) layout.Dimensions {
			artSize := g.Dp(unit.Dp(172))
			if !wide {
				artSize = g.Dp(unit.Dp(128))
			}
			if g.Constraints.Max.X > 0 && artSize > g.Constraints.Max.X {
				artSize = g.Constraints.Max.X
			}
			withRect(g, image.Rect(0, 0, artSize, artSize), func(ag layout.Context) layout.Dimensions {
				u.drawMixArt(ag, mix, artSize, ag.Dp(unit.Dp(16)))
				return layout.Dimensions{Size: image.Pt(artSize, artSize)}
			})
			return layout.Dimensions{Size: image.Pt(artSize, artSize)}
		}

		inner := func(g layout.Context) layout.Dimensions {
			if g.Constraints.Max.X > 0 {
				g.Constraints.Min.X = g.Constraints.Max.X
			}
			if wide {
				return layout.Flex{Axis: layout.Horizontal, Gap: g.Dp(unit.Dp(24))}.Layout(g,
					layout.Rigid(art),
					layout.Flexed(1, info),
				)
			}
			infoFull := func(gg layout.Context) layout.Dimensions {
				if gg.Constraints.Max.X > 0 {
					gg.Constraints.Min.X = gg.Constraints.Max.X
				}
				return info(gg)
			}
			return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(unit.Dp(16))}.Layout(g,
				layout.Rigid(art),
				layout.Rigid(infoFull),
			)
		}

		macro := op.Record(gtx.Ops)
		d := u.fullWidth(gtx, func(g layout.Context) layout.Dimensions {
			return layout.Inset{
				Top:    unit.Dp(24),
				Bottom: unit.Dp(24),
				Left:   unit.Dp(24),
				Right:  unit.Dp(24),
			}.Layout(g, inner)
		})
		call := macro.Stop()
		H := d.Size.Y
		if H < gtx.Dp(unit.Dp(80)) {
			H = gtx.Dp(unit.Dp(80))
		}
		mixHeroBackground(gtx, image.Rect(0, 0, W, H), gtx.Dp(unit.Dp(18)), mix)
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(W, H)}
	}
}

func (u *UI) mixDetailBody(snap appcore.Snapshot, mix discover.Mix, th uiTheme) layout.Widget {
	back := func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		bw := gtx.Dp(unit.Dp(196))
		if bw > W {
			bw = W
		}
		bh := gtx.Dp(unit.Dp(34))
		withRect(gtx, image.Rect(0, 0, bw, bh), func(bg layout.Context) layout.Dimensions {
			u.button(bg, "made:back", buttonSpec{
				Label:    i18n.T("Back to mixes"),
				Icon:     "chevron-left",
				IconSize: 14,
				W:        bw,
				H:        bh,
				Flat:     true,
				TextSize: 14,
			}, th, func() {
				u.selectedMixID = ""
			})
			return layout.Dimensions{Size: image.Pt(bw, bh)}
		})
		return layout.Dimensions{Size: image.Pt(W, bh)}
	}

	children := []layout.Widget{
		back,
		u.vspace(14),
		u.mixDetailHeaderWidget(mix, th),
		u.vspace(20),
	}
	if len(mix.Songs) == 0 {
		children = append(children, u.emptyMsg(i18n.T("This mix has no songs.")))
	} else {
		songs := mix.Songs
		children = append(children, u.songTableWidget("made:tracks:"+mix.ID, songs, true, th, snap, func(i int) {
			u.core.PlayList(songs, i, false)
		}))
	}
	return u.vstack(0, children...)
}

func (u *UI) madeBody(snap appcore.Snapshot, th uiTheme) layout.Widget {
	if mix, ok := u.selectedMix(snap); ok {
		return u.mixDetailBody(snap, mix, th)
	}
	return u.madeListBody(snap, th)
}
