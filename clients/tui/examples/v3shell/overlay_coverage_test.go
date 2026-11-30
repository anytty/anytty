package main

import (
	"fmt"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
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
		cr := sl.Overlay.ContentRect
		var holes []string
		for y := cr.y; y < cr.y+cr.h; y++ {
			for x := cr.x; x < cr.x+cr.w; x++ {
				c := frame.CellAt(x, y)
				if c.Text == "\u00b7" {
					holes = append(holes, fmt.Sprintf("(%d,%d) dot", x, y))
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
			t.Fatalf("%dx%d: %d uncovered cells inside picker content %+v, first %v",
				size[0], size[1], len(holes), cr, first)
		}
	}
}
