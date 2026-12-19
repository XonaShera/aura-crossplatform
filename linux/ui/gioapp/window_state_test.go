package gioapp

import (
	"image"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"

	"gioui.org/app"
	"gioui.org/unit"
)

func TestRestoredWindowState(t *testing.T) {
	state, mode := restoredWindowState(config.Config{})
	if state.width != 1440 || state.height != 900 || state.mode != config.WindowModeWindowed || mode != app.Windowed {
		t.Fatalf("empty config restored to %+v mode=%v", state, mode)
	}
	cfg := config.Default()
	cfg.WindowWidth = 1200
	cfg.WindowHeight = 760
	cfg.WindowMode = "maximized"
	state, mode = restoredWindowState(cfg)
	if state.width != 1200 || state.height != 760 || state.mode != config.WindowModeMaximized || mode != app.Maximized {
		t.Fatalf("saved config restored to %+v mode=%v", state, mode)
	}
	if got := windowModeName(app.Fullscreen); got != config.WindowModeFullscreen {
		t.Fatalf("fullscreen mode name = %q", got)
	}
	if got := windowModeName(app.Minimized); got != "" {
		t.Fatalf("minimized should not be persisted, got %q", got)
	}
}

func TestWindowSizeDP(t *testing.T) {
	w, h, ok := windowSizeDP(image.Pt(1800, 1200), unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5})
	if !ok || w != 1200 || h != 800 {
		t.Fatalf("scaled window size = %dx%d ok=%v, want 1200x800", w, h, ok)
	}
	if _, _, ok := windowSizeDP(image.Point{}, unit.Metric{}); ok {
		t.Fatal("zero window size should be rejected")
	}
}
