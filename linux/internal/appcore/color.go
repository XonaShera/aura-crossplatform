package appcore

import "math"

func rgbToHSV(r, g, b float64) (float64, float64, float64) {
	maxV := math.Max(r, math.Max(g, b))
	minV := math.Min(r, math.Min(g, b))
	delta := maxV - minV
	v := maxV
	s := 0.0
	if maxV > 0 {
		s = delta / maxV
	}
	h := 0.0
	if delta > 0 {
		switch maxV {
		case r:
			h = 60 * math.Mod((g-b)/delta, 6)
		case g:
			h = 60 * ((b-r)/delta + 2)
		default:
			h = 60 * ((r-g)/delta + 4)
		}
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func hsvToRGB(h, s, v float64) (float64, float64, float64) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return r + m, g + m, b + m
}

// AccentPair returns the accent color and the same color with HSV hue+20.
func AccentPair(accent string) ([3]float64, [3]float64) {
	r, g, b := AccentRGB(accent)
	h, s, v := rgbToHSV(r, g, b)
	cr, cg, cb := hsvToRGB(h+20, s, v)
	return [3]float64{r, g, b}, [3]float64{cr, cg, cb}
}
