package gioapp

import (
	"image"
	"math"
	"sync"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/config"

	"gioui.org/app"
	"gioui.org/unit"
)

const windowStateSaveDelay = 450 * time.Millisecond

type windowState struct {
	width  int // logical dp
	height int // logical dp
	mode   string
}

func restoredWindowState(cfg config.Config) (windowState, app.WindowMode) {
	w, h := cfg.WindowWidth, cfg.WindowHeight
	if w <= 0 {
		w = 1440
	}
	if h <= 0 {
		h = 900
	}
	if w < 800 {
		w = 800
	}
	if h < 600 {
		h = 600
	}
	modeName := config.NormalizeWindowMode(cfg.WindowMode)
	return windowState{width: w, height: h, mode: modeName}, windowModeFromName(modeName)
}

func windowModeFromName(name string) app.WindowMode {
	switch config.NormalizeWindowMode(name) {
	case config.WindowModeMaximized:
		return app.Maximized
	case config.WindowModeFullscreen:
		return app.Fullscreen
	default:
		return app.Windowed
	}
}

// windowModeName returns the persisted name for user-visible window modes.
// Minimized is transient and returns "" so the previous mode is preserved.
func windowModeName(mode app.WindowMode) string {
	switch mode {
	case app.Windowed:
		return config.WindowModeWindowed
	case app.Maximized:
		return config.WindowModeMaximized
	case app.Fullscreen:
		return config.WindowModeFullscreen
	default:
		return ""
	}
}

// windowSizeDP converts a platform pixel size to logical window dimensions.
func windowSizeDP(size image.Point, metric unit.Metric) (int, int, bool) {
	scale := float64(metric.PxPerDp)
	if scale <= 0 {
		scale = 1
	}
	w := int(math.Round(float64(size.X) / scale))
	h := int(math.Round(float64(size.Y) / scale))
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

type windowStateSaver struct {
	core *appcore.App

	mu         sync.Mutex
	saved      windowState
	pending    windowState
	hasPending bool
	timer      *time.Timer
}

func newWindowStateSaver(core *appcore.App, initial windowState) *windowStateSaver {
	return &windowStateSaver{core: core, saved: initial, pending: initial}
}

// observe records a window configuration change. Resize events are debounced
// so dragging the window edge does not rewrite config.json on every frame.
func (s *windowStateSaver) observe(size image.Point, metric unit.Metric, mode app.WindowMode) {
	modeName := windowModeName(mode)
	if modeName == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.saved
	if s.hasPending {
		state = s.pending
	}
	if mode == app.Windowed {
		w, h, ok := windowSizeDP(size, metric)
		if !ok {
			return
		}
		state.width, state.height = w, h
	} else if state.width <= 0 || state.height <= 0 {
		def := config.Default()
		state.width, state.height = def.WindowWidth, def.WindowHeight
	}
	state.mode = modeName
	if s.hasPending && s.pending == state {
		return
	}
	if state == s.saved {
		if s.hasPending {
			s.hasPending = false
			if s.timer != nil {
				s.timer.Stop()
				s.timer = nil
			}
		}
		return
	}
	s.pending = state
	s.hasPending = true
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(windowStateSaveDelay, s.flush)
}

func (s *windowStateSaver) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timer = nil
	if !s.hasPending {
		return
	}
	state := s.pending
	s.hasPending = false
	if state == s.saved || s.core == nil {
		return
	}
	if err := s.core.SaveWindowState(state.width, state.height, state.mode); err == nil {
		s.saved = state
	}
}

func (s *windowStateSaver) flushNow() {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.mu.Unlock()
	s.flush()
}

func (u *UI) observeWindowConfig(cfg app.Config, saver *windowStateSaver) {
	if saver == nil || !u.haveWindowMetric {
		return
	}
	saver.observe(cfg.Size, u.windowMetric, cfg.Mode)
}
