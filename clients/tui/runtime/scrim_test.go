package runtime

import (
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
)

// TestScrimFillBlendsPaintedContent pins the host side of the dim layer: a
// scrim fill blends the cells painted beneath it, keeps their glyphs, and does
// not erase the app content it covers.
func TestScrimFillBlendsPaintedContent(t *testing.T) {
	clip := kernel.Rect{X: 0, Y: 0, Width: 3, Height: 1}
	program := kernel.Frame{Paints: []kernel.Paint{
		{Clip: clip, Op: kernel.OpFill, Glyph: " ", Style: "bg:#000000"},
		{Clip: clip, Op: kernel.OpText, X: 0, Y: 0, Text: "abc", Style: "fg:#ffffff"},
		{Clip: clip, Op: kernel.OpFill, Glyph: " ", Style: "scrim:#070611:82"},
	}}
	frame := NewCompositor(3, 1).Compose(program, nil, nil, nil)

	cell := frame.CellAt(0, 0)
	if cell.Text != "a" {
		t.Fatalf("scrim erased the app glyph: %q", cell.Text)
	}
	style := string(cell.Style)
	if !strings.Contains(style, "bg:#06050e") {
		t.Fatalf("scrim background = %q, want the 82%% blend toward #070611", style)
	}
	if !strings.Contains(style, "fg:#34333c") {
		t.Fatalf("scrim foreground = %q, want the 82%% blend toward #070611", style)
	}
}

// TestScrimFillIgnoresGlyph pins that the scrim fill's declared space glyph is
// not blitted over the app text.
func TestScrimFillIgnoresGlyph(t *testing.T) {
	clip := kernel.Rect{X: 0, Y: 0, Width: 1, Height: 1}
	program := kernel.Frame{Paints: []kernel.Paint{
		{Clip: clip, Op: kernel.OpText, X: 0, Y: 0, Text: "q", Style: "fg:#ffffff;bg:#000000"},
		{Clip: clip, Op: kernel.OpFill, Glyph: " ", Style: "scrim:#070611:50"},
	}}
	frame := NewCompositor(1, 1).Compose(program, nil, nil, nil)
	if got := frame.CellAt(0, 0).Text; got != "q" {
		t.Fatalf("scrim glyph replaced the app text: %q", got)
	}
}
