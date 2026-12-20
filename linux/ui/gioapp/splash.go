package gioapp

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	appDisplayName = "Aura Crossplatform"
	brandMain      = "Aura"
	brandSub       = "Crossplatform"
)

type splashTiming struct {
	logoDelay time.Duration
	logoDur   time.Duration
	glowDelay time.Duration
	glowDur   time.Duration
	nameDelay time.Duration
	nameDur   time.Duration
	subDelay  time.Duration
	subDur    time.Duration
	minDur    time.Duration
	fadeDur   time.Duration
	reduced   bool
}

func splashTimingFor(motion string) splashTiming {
	if motionReduced(motion) {
		return splashTiming{
			logoDur:   180 * time.Millisecond,
			glowDur:   320 * time.Millisecond,
			nameDelay: 60 * time.Millisecond,
			nameDur:   220 * time.Millisecond,
			subDelay:  100 * time.Millisecond,
			subDur:    180 * time.Millisecond,
			minDur:    750 * time.Millisecond,
			fadeDur:   300 * time.Millisecond,
			reduced:   true,
		}
	}
	return splashTiming{
		logoDelay: 120 * time.Millisecond,
		logoDur:   620 * time.Millisecond,
		glowDelay: 220 * time.Millisecond,
		glowDur:   1100 * time.Millisecond,
		nameDelay: 600 * time.Millisecond,
		nameDur:   850 * time.Millisecond,
		subDelay:  800 * time.Millisecond,
		subDur:    700 * time.Millisecond,
		minDur:    2300 * time.Millisecond,
		fadeDur:   700 * time.Millisecond,
	}
}

type splashState struct {
	started bool
	start   time.Time
	done    bool

	fading    bool
	fadeStart time.Time
	fadeDur   time.Duration

	waitingForServer bool
	sawConnecting    bool

	blobs []paint.ImageOp

	grainInit  bool
	grainFrame int
	grainGlow  int
	grainW     int
	grainH     int
	grainOp    paint.ImageOp
}

func (u *UI) updateSplash(now time.Time, snap appcore.Snapshot) {
	s := &u.splash
	if now.IsZero() {
		now = time.Now()
	}
	if !s.started {
		s.started = true
		s.start = now
		if snap.Connecting {
			s.waitingForServer = true
			s.sawConnecting = true
		}
	}
	if s.done {
		return
	}
	if s.waitingForServer {
		if snap.Connecting {
			s.sawConnecting = true
		}
		switch {
		case snap.Connected:
			s.waitingForServer = false
		case s.sawConnecting && !snap.Connecting:
			s.waitingForServer = false
		case !s.sawConnecting && !snap.Connecting && now.Sub(s.start) > 1200*time.Millisecond:
			// AutoConnect may have completed (or never started) before the
			// first Connecting snapshot was observed.
			s.waitingForServer = false
		}
	}
	t := splashTimingFor(snap.Cfg.Motion)
	if !s.fading {
		if now.Sub(s.start) >= t.minDur && !s.waitingForServer && !snap.Connecting {
			s.fading = true
			s.fadeStart = now
			s.fadeDur = t.fadeDur
		}
		return
	}
	if s.fadeDur <= 0 {
		s.fadeDur = t.fadeDur
	}
	if now.Sub(s.fadeStart) >= s.fadeDur {
		s.done = true
	}
}

func (u *UI) splashOpaque() bool {
	s := &u.splash
	return s.started && !s.done && !s.fading
}

func (u *UI) splashOpacity(now time.Time) float32 {
	s := &u.splash
	if !s.started || s.done {
		return 0
	}
	if !s.fading {
		return 1
	}
	dur := s.fadeDur
	if dur <= 0 {
		dur = 700 * time.Millisecond
	}
	p := clamp01(float64(now.Sub(s.fadeStart)) / float64(dur))
	return float32(1 - smoothMotion01(p))
}

func splashProgress(elapsed, delay, dur time.Duration) float64 {
	if dur <= 0 {
		return 1
	}
	return clamp01(float64(elapsed-delay) / float64(dur))
}

func (s *splashState) ensureAssets() {
	if len(s.blobs) == 0 {
		s.blobs = []paint.ImageOp{
			makeSplashBlob(color.NRGBA{R: 0xFF, G: 0x57, B: 0x72, A: 0xFF}),
			makeSplashBlob(color.NRGBA{R: 0xFF, G: 0x3C, B: 0x61, A: 0xFF}),
			makeSplashBlob(color.NRGBA{R: 0xFF, G: 0x74, B: 0x87, A: 0xFF}),
			makeSplashBlob(color.NRGBA{R: 0xFF, G: 0xC4, B: 0xCF, A: 0xFF}),
		}
	}
}

func makeSplashBlob(c color.NRGBA) paint.ImageOp {
	const n = 128
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		dy := (float64(y)+0.5)/n*2 - 1
		for x := 0; x < n; x++ {
			dx := (float64(x)+0.5)/n*2 - 1
			d := math.Hypot(dx, dy)
			if d >= 1 {
				continue
			}
			f := 1 - d
			a := f * f * (3 - 2*f)
			img.SetNRGBA(x, y, color.NRGBA{R: c.R, G: c.G, B: c.B, A: uint8(clamp01(a) * 255)})
		}
	}
	op := paint.NewImageOp(img)
	op.Filter = paint.FilterLinear
	return op
}

type splashBlobBox struct {
	cx, cy  float32
	w, h    float32
	opacity float32
}

func splashBlobBoxes(w, h int, elapsed time.Duration, glowP float32) [4]splashBlobBox {
	seconds := elapsed.Seconds()
	scaleBase := float32(minInt(w, h))
	// Stretch the aurora horizontally on 16:9 and wider displays so it keeps
	// framing the logo instead of staying a narrow circle in the middle.
	aspect := float32(w) / float32(h)
	wide := clampF(1+(aspect-1)*0.65, 1, 2.8)
	breath := 0.62 + 0.38*glowP
	pulse := 1 + 0.04*glowP*float32(math.Sin(seconds*0.5))
	var b [4]splashBlobBox
	b[0] = splashBlobBox{
		cx:      float32(w)*0.42 + float32(math.Sin(seconds*0.4))*scaleBase*0.075,
		cy:      float32(h)*0.44 + float32(math.Cos(seconds*0.3))*scaleBase*0.06,
		w:       scaleBase * 1.12 * breath * pulse * wide,
		h:       scaleBase * 1.12 * breath * pulse,
		opacity: glowP * 0.20,
	}
	b[1] = splashBlobBox{
		cx:      float32(w)*0.58 + float32(math.Cos(seconds*0.35))*scaleBase*0.06,
		cy:      float32(h)*0.51 + float32(math.Sin(seconds*0.45))*scaleBase*0.07,
		w:       scaleBase * 0.97 * breath * pulse * wide,
		h:       scaleBase * 0.97 * breath * pulse,
		opacity: glowP * 0.16,
	}
	b[2] = splashBlobBox{
		cx:      float32(w)*0.50 + float32(math.Sin(seconds*0.5))*scaleBase*0.05,
		cy:      float32(h)*0.63 + float32(math.Cos(seconds*0.35))*scaleBase*0.05,
		w:       scaleBase * 0.92 * (0.66 + 0.34*glowP) * pulse * wide,
		h:       scaleBase * 0.92 * (0.66 + 0.34*glowP) * pulse,
		opacity: glowP * 0.12,
	}
	b[3] = splashBlobBox{
		cx:      float32(w)*0.52 + float32(math.Cos(seconds*0.6))*scaleBase*0.14,
		cy:      float32(h)*0.43 + float32(math.Sin(seconds*0.4))*scaleBase*0.12,
		w:       scaleBase * 0.76 * (0.55 + 0.45*glowP) * wide,
		h:       scaleBase * 0.76 * (0.55 + 0.45*glowP),
		opacity: glowP * 0.08,
	}
	return b
}

func splitMix64(state *uint64) uint64 {
	*state += 0x9e3779b97f4a7c15
	z := *state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// drawSplashGrain draws a very subtle animated film grain that is masked by
// the aurora glow itself. Pure black areas outside the gradient stay black.
func (u *UI) drawSplashGrain(gtx layout.Context, w, h int, elapsed time.Duration, tim splashTiming, glowP float32, boxes [4]splashBlobBox, alpha float32) {
	if w <= 0 || h <= 0 || alpha <= 0.001 {
		return
	}
	s := &u.splash
	frame := 0
	if !tim.reduced {
		frame = int(elapsed / (time.Second / 8))
	}
	maxDim := maxInt(w, h)
	nw := maxInt(1, 400*w/maxDim)
	nh := maxInt(1, 400*h/maxDim)
	glowBucket := int(glowP * 32)
	if !s.grainInit || s.grainFrame != frame || s.grainGlow != glowBucket || s.grainW != nw || s.grainH != nh {
		const strength = 0.09
		img := image.NewRGBA(image.Rect(0, 0, nw, nh))
		seed := uint64(0xA0FA2026C0FFEE11) ^ (uint64(frame+1) * 0x9E3779B97F4A7C15)
		sx := float32(w) / float32(nw)
		sy := float32(h) / float32(nh)
		for y := 0; y < nh; y++ {
			py := (float32(y) + 0.5) * sy
			row := img.Pix[y*img.Stride:]
			for x := 0; x < nw; x++ {
				px := (float32(x) + 0.5) * sx
				var mask float32
				for _, b := range boxes {
					if b.opacity <= 0.001 || b.w <= 0 || b.h <= 0 {
						continue
					}
					dx := (px - b.cx) / (b.w * 0.5)
					dy := (py - b.cy) / (b.h * 0.5)
					d2 := dx*dx + dy*dy
					if d2 >= 1 {
						continue
					}
					f := 1 - float32(math.Sqrt(float64(d2)))
					mask += f * f * (3 - 2*f) * b.opacity
				}
				if mask <= 0.001 {
					continue
				}
				v := splitMix64(&seed)
				n := float64((v>>40)&0xFFFF)/65535.0*2 - 1
				a := float64(mask) * strength * math.Abs(n)
				av := uint8(a*255 + 0.5)
				if av == 0 {
					continue
				}
				i := x * 4
				if n >= 0 {
					row[i], row[i+1], row[i+2], row[i+3] = av, av, av, av
				} else {
					row[i], row[i+1], row[i+2], row[i+3] = 0, 0, 0, av
				}
			}
		}
		s.grainOp = paint.NewImageOp(img)
		s.grainOp.Filter = paint.FilterLinear
		s.grainFrame = frame
		s.grainGlow = glowBucket
		s.grainW = nw
		s.grainH = nh
		s.grainInit = true
	}
	if s.grainOp.Size().X <= 0 || s.grainOp.Size().Y <= 0 {
		return
	}
	in := clampF(alpha, 0, 1)
	var stack paint.OpacityStack
	if in < 0.999 {
		stack = paint.PushOpacity(gtx.Ops, in)
	}
	tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(float32(w)/float32(nw), float32(h)/float32(nh)))).Push(gtx.Ops)
	s.grainOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	tr.Pop()
	if in < 0.999 {
		stack.Pop()
	}
}

func drawSplashImage(gtx layout.Context, imgOp paint.ImageOp, cx, cy, width, height, opacity float32) {
	if opacity <= 0.001 || width <= 0 || height <= 0 {
		return
	}
	sz := imgOp.Size()
	if sz.X <= 0 || sz.Y <= 0 {
		return
	}
	var stack paint.OpacityStack
	if opacity < 0.999 {
		stack = paint.PushOpacity(gtx.Ops, clampF(opacity, 0, 1))
	}
	off := op.Offset(image.Pt(int(cx-width/2), int(cy-height/2))).Push(gtx.Ops)
	tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(width/float32(sz.X), height/float32(sz.Y)))).Push(gtx.Ops)
	imgOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	tr.Pop()
	off.Pop()
	if opacity < 0.999 {
		stack.Pop()
	}
}

func drawSplashPlayMark(gtx layout.Context, cx, cy, height, scale float32, c color.NRGBA) {
	if height <= 0 || scale <= 0 || c.A == 0 {
		return
	}
	w := height * 0.86 * scale
	h := height * scale
	x0 := cx - w/2
	y0 := cy - h/2
	r := w * 0.17
	if r > h*0.22 {
		r = h * 0.22
	}
	a := f32.Pt(x0, y0)
	b := f32.Pt(x0+w, y0+h/2)
	cc := f32.Pt(x0, y0+h)
	lenAB := float32(math.Hypot(float64(w), float64(h/2)))
	ux, uy := w/lenAB, (h/2)/lenAB
	pAB := f32.Pt(x0+ux*r, y0+uy*r)
	pBA := f32.Pt(x0+w-ux*r, y0+h/2-uy*r)
	pBC := f32.Pt(x0+w-ux*r, y0+h/2+uy*r)
	pCB := f32.Pt(x0+ux*r, y0+h-uy*r)
	pCA := f32.Pt(x0, y0+h-r)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(x0, y0+r))
	p.QuadTo(a, pAB)
	p.LineTo(pBA)
	p.QuadTo(b, pBC)
	p.LineTo(pCB)
	p.QuadTo(cc, pCA)
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
}

// drawBrandWordmark draws the "Aura" wordmark with the smaller
// "Crossplatform" line underneath, returning its size and total height.
func (u *UI) drawBrandWordmark(gtx layout.Context, x, y int, primarySize, secondarySize unit.Sp, primaryColor, secondaryColor color.NRGBA) (image.Point, int) {
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	tr := op.Offset(image.Pt(x, y)).Push(g.Ops)
	d1 := u.drawText(g, brandMain, textOptions{size: primarySize, color: primaryColor, heading: true})
	subY := d1.Size.Y - int(float32(d1.Size.Y)*0.09)
	if subY < 0 {
		subY = 0
	}
	tr2 := op.Offset(image.Pt(0, subY)).Push(g.Ops)
	d2 := u.drawText(g, brandSub, textOptions{size: secondarySize, color: secondaryColor})
	tr2.Pop()
	tr.Pop()
	h := subY + d2.Size.Y
	return image.Pt(maxInt(d1.Size.X, d2.Size.X), h), h
}

func (u *UI) measureSplashText(gtx layout.Context, txt string, opt textOptions) image.Point {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	d := u.drawText(g, txt, opt)
	m.Stop()
	return d.Size
}

func (u *UI) drawSplashText(gtx layout.Context, txt string, x, y float32, opt textOptions, alpha float32) {
	if alpha <= 0.001 || txt == "" {
		return
	}
	tr := op.Offset(image.Pt(int(math.Round(float64(x))), int(math.Round(float64(y))))).Push(gtx.Ops)
	opt.color = fadeAlpha(opt.color, clampF(alpha, 0, 1))
	u.drawText(gtx, txt, opt)
	tr.Pop()
}

func (u *UI) drawSplashOverlay(gtx layout.Context, now time.Time, w, h int, snap appcore.Snapshot, overUI bool) {
	s := &u.splash
	if !s.started || s.done || w <= 0 || h <= 0 {
		return
	}
	alpha := u.splashOpacity(now)
	if alpha <= 0.001 {
		return
	}
	s.ensureAssets()
	bg := clampF(alpha, 0, 1)
	if overUI && bg > 254.0/255.0 {
		// An opaque full-screen fill emitted after UI layers triggers Gio's
		// clear optimization, which drops the UI ops but leaves its opacity
		// layers pointing past the end of the op list.
		bg = 254.0 / 255.0
	}
	paint.Fill(gtx.Ops, color.NRGBA{A: uint8(math.Round(float64(bg * 255)))})

	elapsed := now.Sub(s.start)
	if elapsed < 0 {
		elapsed = 0
	}
	tim := splashTimingFor(snap.Cfg.Motion)
	glowP := float32(smoothMotion01(splashProgress(elapsed, tim.glowDelay, tim.glowDur)))
	logoP := float32(easeOutCubic01(splashProgress(elapsed, tim.logoDelay, tim.logoDur)))
	logoAlpha := float32(smoothMotion01(clamp01(splashProgress(elapsed, tim.logoDelay, time.Duration(float64(tim.logoDur)*1.15)))))
	nameP := float32(splashProgress(elapsed, tim.nameDelay, tim.nameDur))
	subP := float32(splashProgress(elapsed, tim.subDelay, tim.subDur))
	shiftP := float32(easeOutCubic01(clamp01(splashProgress(elapsed, tim.nameDelay, tim.nameDur))))
	if tim.reduced {
		shiftP = 1
	}

	// Soft rose aurora behind the logo, with a faint film grain visible only
	// where the gradient glows; pure black outside it remains untouched.
	if glowP > 0.001 && len(s.blobs) >= 4 {
		boxes := splashBlobBoxes(w, h, elapsed, glowP)
		for i := range boxes {
			drawSplashImage(gtx, s.blobs[i], boxes[i].cx, boxes[i].cy, boxes[i].w, boxes[i].h, boxes[i].opacity*alpha)
		}
		u.drawSplashGrain(gtx, w, h, elapsed, tim, glowP, boxes, alpha)
	}

	// Wordmark: "Aura" with a smaller "Crossplatform" underneath. The name
	// slides out from behind the play logo, which drifts to its lockup position.
	minDim := float32(minInt(w, h))
	auraPx := clampF(minDim*0.115, 44, 96)
	subPx := clampF(auraPx*0.255, 12, 24)
	white := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	subWhite := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xE0}
	auraOpt := textOptions{size: unit.Sp(auraPx), color: white, heading: true}
	subOpt := textOptions{size: unit.Sp(subPx), color: subWhite}
	auraDims := u.measureSplashText(gtx, brandMain, auraOpt)
	subDims := u.measureSplashText(gtx, brandSub, subOpt)

	logoH := float32(auraDims.Y) * 0.72
	logoW := logoH * 0.86
	gap := logoH * 0.26
	textW := float32(maxInt(auraDims.X, subDims.X))
	totalW := logoW + gap + textW
	finalLogoX := float32(w)/2 - totalW/2
	finalTextX := finalLogoX + logoW + gap
	subOverlap := auraPx * 0.22
	blockH := float32(auraDims.Y) + float32(subDims.Y) - subOverlap
	centerY := float32(h) * 0.46
	auraY := centerY - blockH/2
	subY := auraY + float32(auraDims.Y) - subOverlap

	logoX := finalLogoX
	if !tim.reduced {
		centeredX := float32(w)/2 - logoW/2
		logoX = centeredX + (finalLogoX-centeredX)*shiftP
	}
	logoY := auraY + float32(auraDims.Y)/2 - logoH/2

	nameEase := float32(easeOutCubic01(float64(nameP)))
	if tim.reduced {
		nameEase = 1
	}
	auraX := finalTextX
	if !tim.reduced {
		auraX = finalTextX + (1-nameEase)*(-textW-logoW*0.45)
	}
	clipLeft := logoX + logoW*0.72
	if clipLeft < 0 {
		clipLeft = 0
	}
	nameAlpha := float32(smoothMotion01(clamp01(float64(nameP)*1.35))) * alpha
	if nameP > 0 && nameAlpha > 0.001 {
		area := clip.Rect(image.Rect(int(clipLeft), 0, w, h)).Push(gtx.Ops)
		u.drawSplashText(gtx, brandMain, auraX, auraY, auraOpt, nameAlpha)
		area.Pop()
	}
	subAlpha := float32(smoothMotion01(float64(subP))) * alpha
	if subP > 0 && subAlpha > 0.001 {
		subEase := float32(easeOutCubic01(float64(subP)))
		subX := finalTextX
		if !tim.reduced {
			subX = finalTextX + (1-subEase)*(-float32(subDims.X)-gap*1.5)
		}
		area := clip.Rect(image.Rect(int(clipLeft), 0, w, h)).Push(gtx.Ops)
		u.drawSplashText(gtx, brandSub, subX, subY, subOpt, subAlpha)
		area.Pop()
	}

	// The logo appears first and stays on top so the wordmark emerges from it.
	if logoAlpha > 0.001 {
		logoScale := 0.72 + 0.28*logoP
		if tim.reduced {
			logoScale = 1
		}
		drawSplashPlayMark(gtx, logoX+logoW/2, logoY+logoH/2, logoH, float32(logoScale), fadeAlpha(white, logoAlpha*alpha))
	}
}
