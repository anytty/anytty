package main

import (
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/render"
	"github.com/anytty/anytty/clients/tui/runtime"
)

// blackAppPlacement paints the leaf content with the kind of cells the user's
// app has: glyphs on a pure black code-block background. A panel that keeps the
// app background (chrome.fill=keep) or omits its one-cell gutter fails here.
func blackAppPlacement(sl SolvedLayout) runtime.Placement {
	leaf := sl.Leaves[0]
	lines := make([]render.Line, 0, leaf.ContentRect.h)
	for y := 0; y < leaf.ContentRect.h; y++ {
		lines = append(lines, render.Line{
			X: 0, Y: y,
			Text:  strings.Repeat("X", leaf.ContentRect.w),
			Style: "bg:#000000",
		})
	}
	return runtime.Placement{
		NodeID: leaf.Pane.id,
		Rect:   toKernelRect(leaf.ContentRect),
		Lines:  lines,
	}
}

func assertPanelSurface(t *testing.T, what string, m *model, panel rect, composed *render.Frame) {
	t.Helper()
	for y := panel.y; y < panel.y+panel.h; y++ {
		for x := panel.x; x < panel.x+panel.w; x++ {
			if x < 0 || x >= m.cols || y < 0 || y >= m.rows {
				continue
			}
			c := composed.CellAt(x, y)
			style := string(c.Style)
			if c.Text == "X" {
				t.Fatalf("%s panel cell (%d,%d) shows the app glyph %q", what, x, y, c.Text)
			}
			// The cell must be painted (fill, border or a chrome run) and must
			// not keep the app's pure black or the base body colour. Accent
			// pills and selected rows are allowed their own surface.
			if style == "" || strings.Contains(style, "#000000") || strings.Contains(style, colorBG) {
				t.Fatalf("%s panel cell (%d,%d) text=%q style=%q, want an opaque panel cell", what, x, y, c.Text, style)
			}
		}
	}
}

// TestPickerPanelCoversAppContent puts black app cells under the picker and
// requires every cell of the picker panel, including the one-cell gutter, to be
// the opaque raised surface.
func TestPickerPanelCoversAppContent(t *testing.T) {
	m := demoModel(120, 32)
	m.openPicker()
	sl := Solve(m)
	if sl.Overlay == nil {
		t.Fatal("picker overlay not solved")
	}
	root := kernelFromBox(m.View())
	frame := kernel.Layout(&root, m.cols, m.rows)
	composed := runtime.NewCompositor(m.cols, m.rows).Compose(frame, []runtime.Placement{blackAppPlacement(sl)}, nil, nil)
	panel := expandClip(sl.Overlay.FrameRect, 1, rect{0, 0, m.cols, m.rows})
	assertPanelSurface(t, "picker", m, panel, composed)
}

// TestFloatPanelCoversAppContent does the same for the floating window: the
// border, the interior and the one-cell gutter are all opaque panel cells.
func TestFloatPanelCoversAppContent(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	root := kernelFromBox(m.View())
	frame := kernel.Layout(&root, m.cols, m.rows)
	composed := runtime.NewCompositor(m.cols, m.rows).Compose(frame, []runtime.Placement{blackAppPlacement(sl)}, nil, nil)
	panel := floatingBackdrop(sl.Floats[0].FrameRect, sl.Body)
	assertPanelSurface(t, "float", m, panel, composed)
}
