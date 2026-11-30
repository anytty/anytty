package main

// ---------------------------------------------------------------- geometry

// rect is one solved rectangle in viewport cells.
type rect struct {
	x, y, w, h int
}

// ----------------------------------------------------------------- helpers

func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// expandClip grows r by n cells on every side and clips the result to clip.
// It is used for the opaque panel gutter around floating windows and overlays.
func expandClip(r rect, n int, clip rect) rect {
	x0 := maxInt(r.x-n, clip.x)
	y0 := maxInt(r.y-n, clip.y)
	x1 := minInt(r.x+r.w+n, clip.x+clip.w)
	y1 := minInt(r.y+r.h+n, clip.y+clip.h)
	if x1 <= x0 || y1 <= y0 {
		return rect{}
	}
	return rect{x: x0, y: y0, w: x1 - x0, h: y1 - y0}
}
