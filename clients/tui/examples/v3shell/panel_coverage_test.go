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
// app background (chrome.fill=keep) or omits its opaque fill fails here.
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
			if c.Text == "X" || c.Text == "Y" {
				t.Fatalf("%s panel cell (%d,%d) shows the app glyph %q", what, x, y, c.Text)
			}
			// The window surface is black, the same colour as the app's code
			// blocks, so colour alone cannot distinguish them. The app-glyph
			// check above does that; here we only require a painted cell and
			// reject the body base colour showing through. Accent pills and
			// selected rows keep their own surfaces.
			if style == "" || strings.Contains(style, colorBG) {
				t.Fatalf("%s panel cell (%d,%d) text=%q style=%q, want an opaque panel cell", what, x, y, c.Text, style)
			}
		}
	}
}

// TestPickerPanelCoversAppContent puts black app cells under the picker and
// requires every cell of the picker panel, border included, to be opaque. The
// panel is exactly the declared frame: there is no surface ring outside it.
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
	assertPanelSurface(t, "picker", m, sl.Overlay.FrameRect, composed)
}

// TestFloatPanelCoversAppContent does the same for the floating window: the
// border and interior are all opaque panel cells.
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
	panel := sl.Floats[0].FrameRect
	assertPanelSurface(t, "float", m, panel, composed)
}
