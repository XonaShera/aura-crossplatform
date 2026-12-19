package gioapp

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"
	"github.com/noanGit/aura-crossplatform/linux/ui/i18n"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
)

type eqFaderState struct {
	hovered  bool
	hoverAmt float32
	dragging bool
	pid      pointer.ID
}

func formatEQGainText(gain float64) string {
	if gain == 0 {
		return "0 dB"
	}
	sign := "+"
	abs := gain
	if abs < 0 {
		sign = "−"
		abs = -abs
	}
	whole := int(math.Floor(abs))
	frac := int(math.Round((abs - float64(whole)) * 10))
	if frac == 0 {
		return fmt.Sprintf("%s%d dB", sign, whole)
	}
	return fmt.Sprintf("%s%d.%d dB", sign, whole, frac)
}

func eqFaderY(gain float64, height, pad int) int {
	if height <= pad*2 {
		return height / 2
	}
	frac := (gain - config.EqualizerMinGainDB) / (config.EqualizerMaxGainDB - config.EqualizerMinGainDB)
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	return pad + int(math.Round((1-frac)*float64(height-2*pad)))
}

func eqGainForY(y float32, height, pad int) float64 {
	if height <= pad*2 {
		return 0
	}
	frac := 1 - (float64(y)-float64(pad))/float64(height-2*pad)
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	raw := config.EqualizerMinGainDB + frac*(config.EqualizerMaxGainDB-config.EqualizerMinGainDB)
	return math.Round(raw*2) / 2
}

func (u *UI) eqPresetGrid(selected string, th uiTheme, onSelect func(string)) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		if W <= 0 {
			W = gtx.Dp(unit.Dp(400))
		}
		gtx.Constraints.Min.X = W
		cols := 4
		if W < gtx.Dp(unit.Dp(620)) {
			cols = 3
		}
		if W < gtx.Dp(unit.Dp(420)) {
			cols = 2
		}
		gap := gtx.Dp(unit.Dp(8))
		colW := (W - gap*(cols-1)) / cols
		rowH := gtx.Dp(unit.Dp(34))
		names := config.EqualizerPresetNames
		rows := (len(names) + cols - 1) / cols
		for i, name := range names {
			preset := name
			col := i % cols
			row := i / cols
			x := col * (colW + gap)
			y := row * (rowH + gap)
			isSelected := strings.EqualFold(preset, selected)
			withRect(gtx, image.Rect(x, y, x+colW, y+rowH), func(rg layout.Context) layout.Dimensions {
				u.button(rg, "settings:playback:eq:preset:"+preset, buttonSpec{
					Label:    i18n.T(preset),
					W:        colW,
					H:        rowH,
					Active:   isSelected,
					TextSize: 12,
				}, th, func() {
					if onSelect != nil {
						onSelect(preset)
					}
				})
				return layout.Dimensions{Size: image.Pt(colW, rowH)}
			})
		}
		totalH := rows*rowH + maxInt(0, rows-1)*gap
		return layout.Dimensions{Size: image.Pt(W, totalH)}
	}
}

func (u *UI) eqFaders(gains [config.EqualizerBandCount]float64, th uiTheme, onChange func(int, float64), onRelease func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		W := gtx.Constraints.Max.X
		if W <= 0 {
			W = gtx.Constraints.Min.X
		}
		if W <= 0 {
			W = gtx.Dp(unit.Dp(400))
		}
		gtx.Constraints.Min.X = W
		valueH := gtx.Dp(unit.Dp(18))
		gap := gtx.Dp(unit.Dp(6))
		faderH := gtx.Dp(unit.Dp(150))
		labelGap := gtx.Dp(unit.Dp(4))
		labelH := gtx.Dp(unit.Dp(16))
		totalH := valueH + gap + faderH + labelGap + labelH
		pad := gtx.Dp(unit.Dp(8))
		colW := W / config.EqualizerBandCount
		if colW < 1 {
			colW = 1
		}
		faderTop := valueH + gap
		fillRect(gtx, image.Rect(0, faderTop+faderH/2, W, faderTop+faderH/2+1), whiteA(0x18))
		for i := 0; i < config.EqualizerBandCount; i++ {
			idx := i
			value := gains[idx]
			colRect := image.Rect(idx*colW, 0, (idx+1)*colW, totalH)
			withRect(gtx, colRect, func(cg layout.Context) layout.Dimensions {
				valueColor := colMuted
				if value != 0 {
					valueColor = colText
				}
				u.drawTextRow(cg, image.Rect(0, 0, colW, valueH), formatEQGainText(value),
					textOptions{size: 11, color: valueColor, align: text.Middle})
				u.drawTextRow(cg, image.Rect(0, totalH-labelH, colW, totalH), config.EqualizerBandLabels[idx],
					textOptions{size: 11, color: colMuted, align: text.Middle})
				withRect(cg, image.Rect(0, faderTop, colW, faderTop+faderH), func(fg layout.Context) layout.Dimensions {
					st := &u.eqFaderStates[idx]
					for {
						ev, ok := fg.Event(pointer.Filter{
							Target: st,
							Kinds:  pointer.Enter | pointer.Leave | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
						})
						if !ok {
							break
						}
						pe, ok := ev.(pointer.Event)
						if !ok {
							continue
						}
						switch pe.Kind {
						case pointer.Enter:
							st.hovered = true
						case pointer.Leave:
							st.hovered = false
						case pointer.Cancel:
							if st.dragging {
								st.dragging = false
								st.pid = 0
								if onRelease != nil {
									onRelease()
								}
							}
						case pointer.Press:
							if pe.Buttons == pointer.ButtonPrimary || pe.Source == pointer.Touch {
								st.dragging = true
								st.pid = pe.PointerID
								value = eqGainForY(pe.Position.Y, faderH, pad)
								if onChange != nil {
									onChange(idx, value)
								}
							}
						case pointer.Drag:
							if st.dragging && pe.PointerID == st.pid {
								value = eqGainForY(pe.Position.Y, faderH, pad)
								if onChange != nil {
									onChange(idx, value)
								}
							}
						case pointer.Release:
							if st.dragging && pe.PointerID == st.pid {
								st.dragging = false
								st.pid = 0
								value = eqGainForY(pe.Position.Y, faderH, pad)
								if onChange != nil {
									onChange(idx, value)
								}
								if onRelease != nil {
									onRelease()
								}
							}
						}
					}

					cx := colW / 2
					trackW := gtx.Dp(unit.Dp(4))
					if trackW < 2 {
						trackW = 2
					}
					trackRect := image.Rect(cx-trackW/2, pad, cx+(trackW+1)/2, faderH-pad)
					fillRRect(fg, trackRect, trackW/2, colTrackBg)
					zeroY := faderH / 2
					knobY := eqFaderY(value, faderH, pad)
					if value != 0 {
						top, bottom := zeroY, knobY
						if top > bottom {
							top, bottom = bottom, top
						}
						fillRRect(fg, image.Rect(cx-trackW/2, top, cx+(trackW+1)/2, bottom), trackW/2, th.accent)
					}
					hover := u.stepHover(&st.hoverAmt, st.hovered || st.dragging)
					knobR := gtx.Dp(unit.Dp(7 + hover))
					if knobR < 4 {
						knobR = 4
					}
					fillRRect(fg, image.Rect(cx-knobR-1, knobY-knobR+1, cx+knobR+1, knobY+knobR+3), knobR+2, color.NRGBA{R: 0, G: 0, B: 0, A: 0x40})
					fillRRect(fg, image.Rect(cx-knobR, knobY-knobR, cx+knobR, knobY+knobR), knobR, color.NRGBA{R: 0xF7, G: 0xF7, B: 0xFA, A: 0xFF})
					strokeRRect(fg, image.Rect(cx-knobR, knobY-knobR, cx+knobR-1, knobY+knobR-1), knobR, float32(maxInt(1, gtx.Dp(unit.Dp(1.5)))), th.accent)
					area := clip.Rect(image.Rect(0, 0, colW, faderH)).Push(fg.Ops)
					event.Op(fg.Ops, st)
					pointer.CursorPointer.Add(fg.Ops)
					area.Pop()
					return layout.Dimensions{Size: image.Pt(colW, faderH)}
				})
				return layout.Dimensions{Size: image.Pt(colW, totalH)}
			})
		}
		return layout.Dimensions{Size: image.Pt(W, totalH)}
	}
}
