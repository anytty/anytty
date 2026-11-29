package kernel

import "strings"

// renderOwn appends the box paint instructions and its cursor to the frame.
// The content area is the full box rect: the kernel draws no chrome and
// applies no inset (chrome belongs to the content or the host component).
//
// Every node emits at most one OpFill (declared by chrome.fill or the legacy
// chrome.background) and then one OpText per content line, so a node's own
// fill is always below its own text and both are below every later sibling.
// Paints carry the opaque node style and never contain ANSI escape bytes.
func renderOwn(b *frameBuilder, n *Node, rect Rect) {
	if rect.Width > 0 && n.Content != nil {
		// chrome.fill is the explicit fill declaration; chrome.background is
		// the legacy alias. When both are present chrome.fill wins, so the
		// rectangle is never filled twice. The value "default" declares a fill
		// in the terminal default background (an empty style), which still
		// occupies the rect: it hides whatever is drawn below without painting
		// a coloured surface.
		fill, hasFill := n.Content.Props["chrome.fill"]
		fillDefault := hasFill && fill == "default"
		style := fill
		glyph := DefaultFillGlyph
		if fillDefault {
			style = ""
		}
		if !hasFill {
			style = n.Content.Props["chrome.background"]
		} else {
			glyph = chromeFillGlyph(n.Content.Props["chrome.fill.glyph"])
		}
		if (hasFill || style != "") && rect.Height > 0 {
			paint := Paint{Clip: rect, Op: OpFill, Glyph: glyph, Style: style}
			b.paints = append(b.paints, paint)
			// Legacy mirror of the derived layer (see frameBuilder.paints).
			text := strings.Repeat(paint.fillGlyph(), rect.Width)
			for y := rect.Y; y < rect.Y+rect.Height; y++ {
				b.backgrounds = append(b.backgrounds, Line{X: rect.X, Y: y, Text: text, Style: style})
			}
		}
	}
	if rect.Width > 0 {
		forEachContentLine(n, func(i int, line string) bool {
			if i >= rect.Height {
				return false
			}
			text := Truncate(line, rect.Width)
			if text == "" {
				return true
			}
			b.paints = append(b.paints, Paint{
				Clip: rect,
				Op:   OpText,
				X:    rect.X,
				Y:    rect.Y + i,
				Text: text,
				// A fill already carries the node's chrome style; text keeps
				// the node's own style, exactly as the line layer did.
				Style: n.Style,
			})
			b.lines = append(b.lines, Line{X: rect.X, Y: rect.Y + i, Text: text, Style: n.Style})
			return true
		})
	}
	if n.CursorVisible() && !rect.Empty() {
		row := n.Cursor.Row
		if row < 0 {
			row = 0
		} else if row >= rect.Height {
			row = rect.Height - 1
		}
		col := n.Cursor.Col
		if col < 0 {
			col = 0
		} else if col >= rect.Width {
			col = rect.Width - 1
		}
		b.hasCursor = true
		b.cursorRect = Rect{
			X:      rect.X + col,
			Y:      rect.Y + row,
			Width:  1,
			Height: 1,
		}
		b.cursorShape = n.Cursor.Shape
	}
}
