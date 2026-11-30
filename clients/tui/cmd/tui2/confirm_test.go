package main

import (
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/runtime"
)

// TestConfirmFramePaintsOpaqueBlackWindow pins the host confirm surface: the
// core overlay must paint its own opaque black window before drawing the
// warning border/text. Otherwise every blank row inherits the app's cell
// backgrounds and the dialog reads as a patchwork of the code blocks behind
// it. A wide app glyph straddling the dialog edge is clipped without losing
// the app's outside background.
func TestConfirmFramePaintsOpaqueBlackWindow(t *testing.T) {
	const cols, rows = 120, 32
	core := confirmFrame(cols, rows, "Quit tui2?")
	dialog, ok := core.Rect("core.confirm")
	if !ok {
		t.Fatal("core.confirm rect missing")
	}
	program := kernel.Frame{Paints: []kernel.Paint{
		{Clip: kernel.Rect{Width: cols, Height: rows}, Op: kernel.OpFill, Glyph: " ", Style: "bg:#ff00ff"},
		{Clip: kernel.Rect{Width: cols, Height: rows}, Op: kernel.OpText, X: dialog.X + 2, Y: dialog.Y + 2, Text: "APPLE", Style: "fg:#ffffff"},
		{Clip: kernel.Rect{Width: cols, Height: rows}, Op: kernel.OpText, X: dialog.X - 1, Y: dialog.Y + 3, Text: "你", Style: "fg:#ffffff"},
	}}
	composed := runtime.NewCompositor(cols, rows).Compose(program, nil, nil, &core)

	if got := composed.CellAt(0, 0); !strings.Contains(string(got.Style), "bg:#ff00ff") {
		t.Fatalf("app outside dialog = %q, want its own background", got.Style)
	}
	for y := dialog.Y; y < dialog.Y+dialog.Height; y++ {
		for x := dialog.X; x < dialog.X+dialog.Width; x++ {
			c := composed.CellAt(x, y)
			style := string(c.Style)
			if strings.Contains(style, "bg:#ff00ff") {
				t.Fatalf("dialog cell (%d,%d) leaks the app background: %q", x, y, style)
			}
			if !strings.Contains(style, "bg:#000000") {
				t.Fatalf("dialog cell (%d,%d) text=%q style=%q, want the black window surface", x, y, c.Text, style)
			}
		}
	}

	left := composed.CellAt(dialog.X-1, dialog.Y+3)
	if left.Text == "你" || left.Width > 1 {
		t.Fatalf("wide app glyph head survived the dialog fill: %+v", left)
	}
	if !strings.Contains(string(left.Style), "bg:#ff00ff") {
		t.Fatalf("app cell outside the dialog lost its background when the glyph was clipped: %q", left.Style)
	}
}
