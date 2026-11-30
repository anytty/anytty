package render

import (
	"strings"
	"testing"
)

// TestScrimRectBlendsColorsAndKeepsGlyphs pins the dim layer used around
// floats/pickers: the app's black code-block background is blended toward the
// panel base, the glyphs stay in place, and the foreground is dimmed too.
func TestScrimRectBlendsColorsAndKeepsGlyphs(t *testing.T) {
	f := NewFrame(4, 1)
	f.BlitLine(Line{X: 0, Y: 0, Text: "abc", Style: "fg:#ffffff;bg:#000000"})
	f.ScrimRect(0, 0, 3, 1, Token("bg:#070611"), 0.82)

	cell := f.CellAt(0, 0)
	if cell.Text != "a" {
		t.Fatalf("glyph = %q, want the app glyph a", cell.Text)
	}
	style := string(cell.Style)
	if !strings.Contains(style, "bg:#06050e") {
		t.Fatalf("background = %q, want the 82%% blend toward #070611", style)
	}
	if !strings.Contains(style, "fg:#34333c") {
		t.Fatalf("foreground = %q, want the 82%% blend toward #070611", style)
	}
	if got := f.CellAt(3, 0).Text; got != "" {
		t.Fatalf("cell outside the scrim was touched: %q", got)
	}
}

// TestScrimRectFillsDefaultBackground covers terminal-default cells: the scrim
// must supply the base background instead of leaving the terminal's black
// default visible around a panel.
func TestScrimRectFillsDefaultBackground(t *testing.T) {
	f := NewFrame(2, 1)
	f.BlitLine(Line{X: 0, Y: 0, Text: "x", Style: "fg:#ffffff"})
	f.ScrimRect(0, 0, 2, 1, Token("bg:#070611"), 0.82)

	if got := string(f.CellAt(0, 0).Style); !strings.Contains(got, "bg:#070611") {
		t.Fatalf("default-background cell = %q, want the opaque scrim background", got)
	}
}

// TestScrimRectRawSGRBlendsTerminalCells covers app cells whose style is a raw
// ANSI token: the truecolor background is parsed, blended, and the glyph stays.
func TestScrimRectRawSGRBlendsTerminalCells(t *testing.T) {
	f := NewFrame(2, 1)
	f.BlitLine(Line{X: 0, Y: 0, Text: "z", Style: Token("ansi:38;2;255;255;255;48;2;0;0;0")})
	f.ScrimRect(0, 0, 2, 1, Token("bg:#070611"), 0.82)

	cell := f.CellAt(0, 0)
	if cell.Text != "z" {
		t.Fatalf("glyph = %q, want z", cell.Text)
	}
	style := string(cell.Style)
	if !strings.Contains(style, "bg:#06050e") || !strings.Contains(style, "fg:#34333c") {
		t.Fatalf("raw SGR cell = %q, want blended explicit colours", style)
	}
}
