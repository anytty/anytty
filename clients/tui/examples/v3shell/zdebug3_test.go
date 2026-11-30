package main

import (
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/runtime"
)

func TestZDebugCardFill(t *testing.T) {
	m := demoModel(211, 58)
	sl := Solve(m)
	if len(sl.Leaves) == 0 {
		t.Fatal("no leaves")
	}
	leaf := sl.Leaves[0]
	root := kernelFromBox(m.View())
	t.Logf("card %+v content %+v", leaf.CardRect, leaf.ContentRect)
	if box := findFill(m.View(), leaf.CardRect); box == nil {
		t.Fatal("no card fill box in view")
	}
	frame := runtime.NewCompositor(m.cols, m.rows).Compose(kernel.Layout(&root, m.cols, m.rows), nil, nil, nil)
	for _, p := range [][2]int{{leaf.CardRect.x, leaf.CardRect.y}, {leaf.CardRect.x + 1, leaf.CardRect.y + 1}, {leaf.CardRect.x + 5, leaf.CardRect.y + 3}} {
		c := frame.CellAt(p[0], p[1])
		t.Logf("cell (%d,%d) text=%q style=%q", p[0], p[1], c.Text, string(c.Style))
	}
	_ = kernel.Rect{}
}
