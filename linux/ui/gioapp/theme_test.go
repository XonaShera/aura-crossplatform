package gioapp

import (
	"image"
	"image/color"
	"testing"
)

func TestAuroraFramePhaseNegativeElapsed(t *testing.T) {
	i0, i1, frac := auroraFramePhase(-0.5, 18, 48)
	if i0 != 0 || i1 != 1 || frac != 0 {
		t.Fatalf("negative elapsed: got %d,%d,%v", i0, i1, frac)
	}
	i0, i1, _ = auroraFramePhase(18*1000+0.3, 18, 48)
	if i0 < 0 || i0 >= 48 || i1 < 0 || i1 >= 48 {
		t.Fatalf("large elapsed: got %d,%d", i0, i1)
	}
}

func TestBoxBlurNRGBASmoothsCheckerboard(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			v := uint8(0)
			if (x/8+y/8)%2 == 0 {
				v = 255
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	boxBlurNRGBA(img, 12, 3)
	// After blurring a high-contrast checkerboard, every pixel should be near
	// mid-grey and opaque instead of alternating 0/255 blocks.
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := img.NRGBAAt(x, y)
			if c.A != 255 {
				t.Fatalf("pixel %d,%d alpha=%d", x, y, c.A)
			}
			if c.R < 100 || c.R > 155 || c.G < 100 || c.G > 155 || c.B < 100 || c.B > 155 {
				t.Fatalf("pixel %d,%d not smoothed: %+v", x, y, c)
			}
		}
	}
}
