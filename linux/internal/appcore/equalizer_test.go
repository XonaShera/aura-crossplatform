package appcore

import (
	"reflect"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"
)

func TestEqualizerPresetsAndCustomBands(t *testing.T) {
	a := newTestApp(t)
	cfg := a.Snapshot().Cfg
	if cfg.EQPreset != "Flat" {
		t.Fatalf("default preset = %q, want Flat", cfg.EQPreset)
	}
	if gains := config.EQPresetBands(cfg.EQPreset, cfg.EQCustomBands); gains != [5]float64{} {
		t.Fatalf("default gains = %v, want flat", gains)
	}

	a.SetEQPreset("Bass Boost")
	cfg = a.Snapshot().Cfg
	if cfg.EQPreset != "Bass Boost" {
		t.Fatalf("preset = %q", cfg.EQPreset)
	}
	wantBass := [5]float64{10, 7, 0, -1, -2}
	if gains := config.EQPresetBands(cfg.EQPreset, cfg.EQCustomBands); gains != wantBass {
		t.Fatalf("Bass Boost gains = %v, want %v", gains, wantBass)
	}

	// Editing a preset starts Custom from the preset's current curve.
	a.PreviewEQBand(0, 5.26)
	cfg = a.Snapshot().Cfg
	if cfg.EQPreset != "Custom" {
		t.Fatalf("editing band should switch to Custom, got %q", cfg.EQPreset)
	}
	wantCustom := []float64{5.5, 7, 0, -1, -2}
	if !reflect.DeepEqual(cfg.EQCustomBands, wantCustom) {
		t.Fatalf("custom bands = %v, want %v", cfg.EQCustomBands, wantCustom)
	}
	a.CommitEQ()

	// Invalid persisted values normalize to Flat / clamped five bands.
	a.Cfg.UpdateMemory(func(c *config.Config) {
		c.EQPreset = "nonsense"
		c.EQCustomBands = []float64{99, -99}
	})
	cfg = a.Snapshot().Cfg
	if cfg.EQPreset != "Flat" {
		t.Fatalf("invalid preset = %q, want Flat", cfg.EQPreset)
	}
	if !reflect.DeepEqual(cfg.EQCustomBands, []float64{12, -12, 0, 0, 0}) {
		t.Fatalf("normalized custom bands = %v", cfg.EQCustomBands)
	}
}
