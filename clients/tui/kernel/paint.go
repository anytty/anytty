package kernel

import "strings"

// Op is the kind of one ordered paint operation.
type Op uint8

const (
	// OpText paints the glyphs of Text at (X, Y); it only covers the cells the
	// text actually writes inside its Clip.
	OpText Op = iota
	// OpFill covers the whole Clip with Glyph (one cell wide) in Style.
	OpFill
)

// DefaultFillGlyph is the fill glyph used when a paint does not declare one
// (chrome.background, or chrome.fill without chrome.fill.glyph).
const DefaultFillGlyph = "\u00b7"

// Paint is one ordered drawing instruction in absolute cell coordinates. Clip
// is the only clipping authority: a paint can never cover a cell outside it,
// and the slice order of Frame.Paints is the z order (later paints draw on
// top). The kernel emits paints in solve order: a node's fill comes before its
// own text, and siblings follow declaration order.
type Paint struct {
	Clip  Rect
	Op    Op
	X, Y  int    // OpText origin (absolute cells)
	Text  string // OpText glyphs, already clipped to Clip.Width by the solver
	Glyph string // OpFill glyph, one cell wide (default "·")
	Style string
}

// fillGlyph returns the OpFill glyph for a paint.
func (p Paint) fillGlyph() string {
	if p.Glyph == "" {
		return DefaultFillGlyph
	}
	return p.Glyph
}

// deriveLayers splits an ordered paint stream into the legacy two layers:
// every OpFill becomes one row Line per Clip row, and every OpText becomes one
// Line. It is byte-for-byte what the pre-Paint kernel produced: fills were
// repeated glyph rows painted before all text. The derived order is stable, so
// the two layers are exactly the old Backgrounds and Lines for the same tree.
func deriveLayers(paints []Paint) (lines, backgrounds []Line) {
	lines = make([]Line, 0, len(paints))
	backgrounds = make([]Line, 0)
	for _, p := range paints {
		switch p.Op {
		case OpFill:
			text := strings.Repeat(p.fillGlyph(), p.Clip.Width)
			for y := p.Clip.Y; y < p.Clip.Y+p.Clip.Height; y++ {
				backgrounds = append(backgrounds, Line{X: p.Clip.X, Y: y, Text: text, Style: p.Style})
			}
		case OpText:
			lines = append(lines, Line{X: p.X, Y: p.Y, Text: p.Text, Style: p.Style})
		}
	}
	return lines, backgrounds
}

// fillGlyph resolves the chrome.fill.glyph property: "space" is a space,
// "dot"/unset is the default dot, and any other value is used verbatim when it
// occupies exactly one cell. A wider or zero-width value is truncated to one
// cell, falling back to the default dot when that yields nothing.
func chromeFillGlyph(value string) string {
	switch value {
	case "":
		return DefaultFillGlyph
	case "space":
		return " "
	case "dot":
		return DefaultFillGlyph
	}
	if DisplayWidth(value) != 1 {
		value = Truncate(value, 1)
		if value == "" {
			return DefaultFillGlyph
		}
	}
	return value
}
