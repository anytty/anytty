package main

import (
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/render"
	"github.com/anytty/anytty/clients/tui/runtime"
)

func TestZDebug211(t *testing.T) {
	m := demoModel(211, 58)
	m.openPicker()
	sl := Solve(m)
	if sl.Overlay == nil {
		t.Fatal("no overlay")
	}
	root := kernelFromBox(m.View())
	frame := runtime.NewCompositor(m.cols, m.rows).Compose(kernel.Layout(&root, m.cols, m.rows), nil, nil, nil)
	fr := sl.Overlay.FrameRect
	missing := 0
	for y := fr.y; y < fr.y+fr.h; y++ {
		for x := fr.x; x < fr.x+fr.w; x++ {
			c := frame.CellAt(x, y)
			if !strings.Contains(string(c.Style), colorStatusBG) {
				missing++
				if missing <= 8 {
					t.Logf("missing (%d,%d) text=%q style=%q", x, y, c.Text, string(c.Style))
				}
			}
		}
	}
	t.Logf("picker %+v missing=%d", fr, missing)
	_ = render.TokenDefault
	_ = kernel.Rect{}
}
