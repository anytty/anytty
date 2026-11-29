package kernel

import "github.com/rivo/uniseg"

// Width measurement is shared with the renderer: both packages measure the
// same grapheme clusters with github.com/rivo/uniseg (see render/width.go).
// A hand-written east-asian table drifted from the renderer (⚡, ZWJ emoji and
// flags disagreed) and made kernel intrinsic sizes too wide for the cell grid,
// so any non-ASCII text is delegated to uniseg instead.
//
// The kernel cannot import render (render is a sibling layer, not a
// dependency), but both call the same uniseg functions, which keeps their
// results identical.

// RuneWidth returns the display width of r: 0 for controls, combining marks
// and zero-width runes, 2 for wide (CJK/emoji) runes, 1 otherwise.
func RuneWidth(r rune) int {
	// Fast path: printable ASCII is always one cell.
	if r >= 0x20 && r < 0x7F {
		return 1
	}
	return uniseg.StringWidth(string(r))
}

// DisplayWidth returns the display width of s in terminal cells. Width is
// measured per grapheme cluster, exactly like render.DisplayWidth, so
// "👨‍👩‍👧‍👦" is 2 and "🇨🇳" is 2 rather than the sum of their runes'
// widths.
func DisplayWidth(s string) int {
	// Fast path: a run of printable ASCII cells needs no cluster analysis.
	ascii := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c >= 0x7F {
			ascii = false
			break
		}
	}
	if ascii {
		return len(s)
	}
	return uniseg.StringWidth(s)
}

// Truncate clips s to at most maxWidth display cells without splitting a
// grapheme cluster in half. A zero or negative maxWidth yields "". The
// returned string shares s's storage (it is a prefix), so no copy is made.
func Truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	width := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		from, _ := g.Positions()
		rw := uniseg.StringWidth(g.Str())
		if width+rw > maxWidth && rw > 0 {
			return s[:from]
		}
		width += rw
	}
	return s
}
