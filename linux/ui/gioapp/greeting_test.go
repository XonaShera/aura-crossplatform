package gioapp

import (
	"math"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
)

func TestGreetingHourBoundaries(t *testing.T) {
	cases := []struct {
		hour int
		want string
	}{
		{0, "Good night"},
		{4, "Good night"},
		{5, "Good morning"},
		{11, "Good morning"},
		{12, "Good afternoon"},
		{16, "Good afternoon"},
		{17, "Good evening"},
		{21, "Good evening"},
		{22, "Good night"},
		{23, "Good night"},
		{24, "Good night"},
		{-1, "Good night"},
	}
	for _, tc := range cases {
		if got := greetingHourKey(tc.hour); got != tc.want {
			t.Errorf("greetingHourKey(%d) = %q, want %q", tc.hour, got, tc.want)
		}
	}
}

func TestResolveGreetingTitle(t *testing.T) {
	if got := resolveGreetingTitle("", "", "Good morning"); got != "Good morning" {
		t.Fatalf("default style = %q", got)
	}
	if got := resolveGreetingTitle("server", "Custom", "Good morning"); got != "Good morning" {
		t.Fatalf("server style = %q", got)
	}
	if got := resolveGreetingTitle("home", "Custom", "Good morning"); got != "Good morning" {
		t.Fatalf("home style = %q", got)
	}
	if got := resolveGreetingTitle("custom", "  My Aura  ", "Good morning"); got != "My Aura" {
		t.Fatalf("custom style = %q", got)
	}
	if got := resolveGreetingTitle("custom", "   ", "Good morning"); got != "Good morning" {
		t.Fatalf("empty custom fallback = %q", got)
	}
	if got := resolveGreetingTitle("none", "My Aura", "Good morning"); got != "" {
		t.Fatalf("none style = %q", got)
	}
}

func TestMotionReduced(t *testing.T) {
	for _, value := range []string{"standard", "", "system", "full"} {
		if motionReduced(value) {
			t.Errorf("motionReduced(%q) = true, want false", value)
		}
	}
	for _, value := range []string{"reduced", " Reduced ", "off", "none", "minimal", "low", "calm"} {
		if !motionReduced(value) {
			t.Errorf("motionReduced(%q) = false, want true", value)
		}
	}
}

func TestGreetingEasingHelpers(t *testing.T) {
	if smoothMotion01(-1) != 0 || smoothMotion01(2) != 1 {
		t.Fatal("smoothMotion01 should clamp")
	}
	if smoothMotion01(0.5) != 0.5 {
		t.Fatalf("smoothMotion01(0.5) = %v", smoothMotion01(0.5))
	}
	if easeOutCubic01(0) != 0 || easeOutCubic01(1) != 1 {
		t.Fatal("easeOutCubic01 endpoints")
	}
	if easeOutCubic01(0.5) <= 0.5 {
		t.Fatalf("easeOutCubic01(0.5) = %v, want > 0.5", easeOutCubic01(0.5))
	}
	if got := lerpInt(10, 20, 0.5); got != 15 {
		t.Fatalf("lerpInt = %d, want 15", got)
	}
	if got := lerpInt(10, 20, 2); got != 20 {
		t.Fatalf("lerpInt clamp = %d, want 20", got)
	}
}

func TestGreetingEntranceSample(t *testing.T) {
	ta, tr, sa, sr := greetingEntranceSample(0, false)
	if ta != 0 || tr != 1 || sa != 0 || sr != 1 {
		t.Fatalf("entrance at 0 = %v %v %v %v", ta, tr, sa, sr)
	}
	// The stats line trails the title on the way in.
	ta, _, sa, _ = greetingEntranceSample(120*time.Millisecond, false)
	if !(ta > sa) {
		t.Fatalf("stats should trail title: title=%v stats=%v", ta, sa)
	}
	ta, tr, sa, sr = greetingEntranceSample(2*time.Second, false)
	if ta != 1 || tr != 0 || sa != 1 || sr != 0 {
		t.Fatalf("entrance settled = %v %v %v %v", ta, tr, sa, sr)
	}
	// Reduced motion fades in quickly and never slides.
	ta, tr, sa, sr = greetingEntranceSample(80*time.Millisecond, true)
	if ta <= 0 || ta >= 1 || sa != ta || tr != 0 || sr != 0 {
		t.Fatalf("reduced entrance = %v %v %v %v", ta, tr, sa, sr)
	}
	ta, _, _, _ = greetingEntranceSample(greetingEnterReducedDur, true)
	if ta != 1 {
		t.Fatalf("reduced entrance should finish quickly, got %v", ta)
	}
}

func TestGreetingTransitionSample(t *testing.T) {
	out, in, outRise, inRise := greetingTransitionSample(0, false)
	if out != 1 || in != 0 || outRise != 0 || inRise != 1 {
		t.Fatalf("transition at 0 = %v %v %v %v", out, in, outRise, inRise)
	}
	out, in, outRise, inRise = greetingTransitionSample(1, false)
	if out != 0 || in != 1 || outRise != 1 || inRise != 0 {
		t.Fatalf("transition at 1 = %v %v %v %v", out, in, outRise, inRise)
	}
	for _, p := range []float64{0.1, 0.35, 0.5, 0.8} {
		out, in, outRise, inRise = greetingTransitionSample(p, false)
		if out < 0 || out > 1 || in < 0 || in > 1 {
			t.Fatalf("alpha out of range at %v: %v %v", p, out, in)
		}
		if math.Abs((out+in)-1) > 1e-9 {
			t.Fatalf("opacities should complement at %v: %v %v", p, out, in)
		}
		if outRise < 0 || outRise > 1 || inRise < 0 || inRise > 1 {
			t.Fatalf("rise out of range at %v: %v %v", p, outRise, inRise)
		}
	}
	out, in, outRise, inRise = greetingTransitionSample(0.4, true)
	if outRise != 0 || inRise != 0 || out+in != 1 {
		t.Fatalf("reduced transition = %v %v %v %v", out, in, outRise, inRise)
	}
}

func TestGreetingClipRectAllowsGlyphOverhang(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	r := greetingClipRect(gtx, 320, 40, 110)
	if r.Min.X >= 0 || r.Min.Y >= 40 {
		t.Fatalf("clip rect should extend above and left for glyph overhang: %v", r)
	}
	if r.Max.X <= 320 || r.Max.Y <= 150 {
		t.Fatalf("clip rect should extend below and right for glyph overhang: %v", r)
	}
}
