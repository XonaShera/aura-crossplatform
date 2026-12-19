package gioapp

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestDecodeGIFCover(t *testing.T) {
	pal := color.Palette{color.NRGBA{R: 0, G: 0, B: 0, A: 0}, color.NRGBA{R: 255, G: 40, B: 80, A: 255}}
	img := image.NewPaletted(image.Rect(0, 0, 4, 3), pal)
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			img.SetColorIndex(x, y, 1)
		}
	}
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	decoded, pt, err := decodeImage(buf.Bytes())
	if err != nil {
		t.Fatalf("decode GIF cover: %v", err)
	}
	if pt != image.Pt(4, 3) {
		t.Fatalf("size = %v, want (4,3)", pt)
	}
	c := decoded.RGBAAt(1, 1)
	if c.R != 255 || c.G != 40 || c.B != 80 || c.A != 255 {
		t.Fatalf("pixel = %+v", c)
	}
}

func TestDecodeAnimatedWebPFirstFrame(t *testing.T) {
	// Two-frame 2x2 animated WebP; the first frame is solid red.
	raw, err := base64.StdEncoding.DecodeString("UklGRsoAAABXRUJQVlA4WAoAAAACAAAAAQAAAQAAQU5JTQYAAAAAAAAAAABBTk1GSgAAAAAAAAAAAAEAAAEAAGQAAAJWUDggMgAAADABAJ0BKgIAAgABQCYloAADcAD+8ut///mwP/bz/wR6Af//0uD//pcH//S4P/SkAAAAQU5NRkwAAAAAAAAAAAABAAABAABkAAAAVlA4IDQAAAA0AQCdASoCAAIAAAAmJaAAA3AA/ukiH//3nz//ufP/+58/6M///yn7//I4//8jj/5QIAAA")
	if err != nil {
		t.Fatal(err)
	}
	decoded, pt, err := decodeImage(raw)
	if err != nil {
		t.Fatalf("decode animated WebP cover: %v", err)
	}
	if pt != image.Pt(2, 2) {
		t.Fatalf("size = %v, want (2,2)", pt)
	}
	c := decoded.RGBAAt(0, 0)
	if c.R < 200 || c.G > 50 || c.B > 50 || c.A != 255 {
		t.Fatalf("pixel = %+v", c)
	}
}
