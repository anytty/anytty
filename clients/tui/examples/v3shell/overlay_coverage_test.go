package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/render"
	"github.com/anytty/anytty/clients/tui/runtime"
)

// TestPickerFillCoversContentRect pins the overlay surface at the cell level:
// every cell of the picker's content rect must be written by the fill (or by
// overlay content declared after it). If a cell falls through, the pane dot
// field or the terminal below it shows through and looks like a black block
// until the terminal happens to repaint that cell.
func TestPickerFillCoversContentRect(t *testing.T) {
	for _, size := range [][2]int{{120, 32}, {80, 24}, {137, 58}, {60, 20}} {
		m := demoModel(size[0], size[1])
		m.openPicker()
		sl := Solve(m)
		if sl.Overlay == nil {
			t.Fatalf("%dx%d: picker overlay not solved", size[0], size[1])
		}
		root := kernelFromBox(m.View())
		frame := runtime.NewCompositor(m.cols, m.rows).Compose(kernel.Layout(&root, m.cols, m.rows), nil, nil, nil)
		assertOpaque(t, size, "picker", sl.Overlay.ContentRect, frame)
	}
}

// TestFloatFillCoversContentRect pins the floating surface the same way, with
// the pane behind it simulated by a placement that paints a distinctive glyph
// over the whole pane content. A float cell that the compositor leaves to the
// pane shows "X" here and the pane colour on a real terminal.
func TestFloatFillCoversContentRect(t *testing.T) {
	for _, size := range [][2]int{{120, 32}, {120, 40}, {80, 24}, {137, 58}, {60, 20}} {
		m := demoModel(size[0], size[1])
		m.newFloating()
		sl := Solve(m)
		if len(sl.Floats) == 0 {
			t.Fatalf("%dx%d: float not solved", size[0], size[1])
		}
		f := sl.Floats[0]
		root := kernelFromBox(m.View())
		frame := kernel.Layout(&root, m.cols, m.rows)

		leaf := sl.Leaves[0]
		lines := make([]render.Line, 0, leaf.ContentRect.h)
		for y := 0; y < leaf.ContentRect.h; y++ {
			lines = append(lines, render.Line{
				X: 0, Y: y, Text: strings.Repeat("X", leaf.ContentRect.w), Style: "bg:#1f1f28",
			})
		}
		placement := runtime.Placement{NodeID: leaf.Pane.id, Rect: toKernelRect(leaf.ContentRect), Lines: lines}
		composed := runtime.NewCompositor(m.cols, m.rows).Compose(frame, []runtime.Placement{placement}, nil, nil)
		assertOpaque(t, size, "float", f.ContentRect, composed)
	}
}

func toKernelRect(r rect) kernel.Rect {
	return kernel.Rect{X: r.x, Y: r.y, Width: r.w, Height: r.h}
}

func assertOpaque(t *testing.T, size [2]int, what string, content rect, frame *render.Frame) {
	t.Helper()
	var holes []string
	for y := content.y; y < content.y+content.h; y++ {
		for x := content.x; x < content.x+content.w; x++ {
			c := frame.CellAt(x, y)
			if c.Text == "X" || (c.Text == "\u00b7" && c.Style == render.Token(stExtentPlaceholder)) {
				holes = append(holes, fmt.Sprintf("(%d,%d)=%q", x, y, c.Text))
				continue
			}
			if c.Text == "" && !c.Continuation && c.Style == "" {
				holes = append(holes, fmt.Sprintf("(%d,%d) blank", x, y))
			}
		}
	}
	if len(holes) > 0 {
		first := holes
		if len(first) > 8 {
			first = first[:8]
		}
		t.Fatalf("%dx%d %s: %d uncovered cells inside content %+v, first %v",
			size[0], size[1], what, len(holes), content, first)
	}
}

// TestOverlayBodyIsPaintedWithSurface pins the composited body colour: the
// modal base fill must reach the cells, not just the view tree.
func TestOverlayBodyIsPaintedWithSurface(t *testing.T) {
	m := demoModel(120, 32)
	m.openPicker()
	root := kernelFromBox(m.View())
	frame := runtime.NewCompositor(m.cols, m.rows).Compose(kernel.Layout(&root, m.cols, m.rows), nil, nil, nil)
	for _, p := range [][2]int{{5, 3}, {60, 10}, {m.cols - 1, m.rows - 5}} {
		c := frame.CellAt(p[0], p[1])
		if !strings.Contains(string(c.Style), colorBG) {
			t.Fatalf("body cell (%d,%d) style=%q, want the %s surface", p[0], p[1], c.Style, colorBG)
		}
	}
}
