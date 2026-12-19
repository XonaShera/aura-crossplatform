package gioapp

import (
	"fmt"
	"image"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/ui/i18n"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
)

func pitchSemitoneLabel(semitones int) string {
	if semitones == 0 {
		return i18n.T("Pitch")
	}
	return fmt.Sprintf("%+d", semitones)
}

// drawTunerOverlay shows the turntable pitch control popover above the player
// bar: down / reset (or current value) / up, one semitone at a time.
func (u *UI) drawTunerOverlay(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	u.drawModalBackdrop(gtx, "tuner:backdrop", W, H, func() { u.tunerOpen = false })
	dp := func(v float32) int { return gtx.Dp(unit.Dp(v)) }
	pw := minInt(W-16, dp(300))
	if pw < dp(230) {
		pw = W - 16
	}
	ph := dp(164)
	if ph > H-16 {
		ph = H - 16
	}
	btn := u.tunerButtonRect
	x := btn.Min.X - pw + btn.Dx()
	y := btn.Min.Y - ph - dp(10)
	if y < 8 {
		y = btn.Max.Y + dp(10)
	}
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
	glassPanel(gtx, rect, dp(14))
	withRect(gtx, rect, func(g layout.Context) layout.Dimensions {
		padX := dp(16)
		u.drawTextRow(g, image.Rect(padX, dp(14), pw-padX, dp(36)), i18n.T("Tuner"),
			textOptions{size: 16, color: colText, bold: true})
		rangeLabel := fmt.Sprintf("−%d…+%d", appcore.MaxPitchSemitones, appcore.MaxPitchSemitones)
		u.drawTextRow(g, image.Rect(pw-padX-dp(80), dp(14), pw-padX, dp(36)), rangeLabel,
			textOptions{size: 11, color: colMuted, align: text.End})
		u.drawTextRect(g, image.Rect(padX, dp(40), pw-padX, dp(82)),
			i18n.T("Speed and pitch change together. Resets on the next track."),
			textOptions{size: 12, color: colTextDim, wrapWords: true, maxLines: 2})

		ctrlY := dp(96)
		ctrlH := dp(40)
		btnW := dp(46)
		gap := dp(8)
		valueW := pw - 2*padX - 2*btnW - 2*gap
		if valueW < dp(60) {
			valueW = dp(60)
		}
		pitch := snap.PitchSemitones
		hasSong := snap.CurrentSong != nil

		withRect(g, image.Rect(padX, ctrlY, padX+btnW, ctrlY+ctrlH), func(bg layout.Context) layout.Dimensions {
			u.button(bg, "tuner:down", buttonSpec{
				Label: "−", W: btnW, H: ctrlH, TextSize: 20,
				Disabled: !hasSong || pitch <= -appcore.MaxPitchSemitones,
			}, th, func() { u.core.StepPitch(-1) })
			return layout.Dimensions{Size: image.Pt(btnW, ctrlH)}
		})
		valueX := padX + btnW + gap
		withRect(g, image.Rect(valueX, ctrlY, valueX+valueW, ctrlY+ctrlH), func(bg layout.Context) layout.Dimensions {
			u.button(bg, "tuner:reset", buttonSpec{
				Label: pitchSemitoneLabel(pitch), W: valueW, H: ctrlH, TextSize: 16,
				Active: pitch != 0, Disabled: !hasSong,
			}, th, func() { u.core.ResetPitch() })
			return layout.Dimensions{Size: image.Pt(valueW, ctrlH)}
		})
		plusX := valueX + valueW + gap
		withRect(g, image.Rect(plusX, ctrlY, plusX+btnW, ctrlY+ctrlH), func(bg layout.Context) layout.Dimensions {
			u.button(bg, "tuner:up", buttonSpec{
				Label: "+", W: btnW, H: ctrlH, TextSize: 20,
				Disabled: !hasSong || pitch >= appcore.MaxPitchSemitones,
			}, th, func() { u.core.StepPitch(1) })
			return layout.Dimensions{Size: image.Pt(btnW, ctrlH)}
		})
		return layout.Dimensions{Size: image.Pt(pw, ph)}
	})
}
