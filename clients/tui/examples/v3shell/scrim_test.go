package main

import (
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/render"
	"github.com/anytty/anytty/clients/tui/runtime"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

func rectHas(r rect, x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

func composeView(m *model) *render.Frame {
	root := kernelFromBox(m.View())
	return runtime.NewCompositor(m.cols, m.rows).Compose(kernel.Layout(&root, m.cols, m.rows), nil, nil, nil)
}

// findScrim returns the scrim box in the view and its child index.
func findScrim(root *pb.Box) (*pb.Box, int) {
	for index, box := range root.GetChildren() {
		content := box.GetContent()
		if content != nil && strings.HasPrefix(content.GetProps()["chrome.fill"], "scrim:") {
			return box, index
		}
	}
	return nil, -1
}

func findFillIndex(root *pb.Box, want rect) int {
	for index, box := range root.GetChildren() {
		content := box.GetContent()
		if content == nil || content.GetProps()["chrome.fill"] == "" {
			continue
		}
		pos, size := box.GetPos(), box.GetSize()
		if pos == nil || size == nil {
			continue
		}
		if int(pos.GetX()) == want.x && int(pos.GetY()) == want.y &&
			int(size.GetWidth()) == want.w && int(size.GetHeight()) == want.h {
			return index
		}
	}
	return -1
}

// appTextCellOutside finds an app text cell outside panel. It is used to prove
// that the scrim dims the app's glyphs instead of erasing them.
type appTextCell struct {
	x, y int
	text string
	fg   string
}

func appTextCellOutside(base *render.Frame, sl SolvedLayout, panel rect) (appTextCell, bool) {
	leaf := sl.Leaves[0]
	for y := leaf.ContentRect.y; y < leaf.ContentRect.y+leaf.ContentRect.h; y++ {
		for x := leaf.ContentRect.x; x < leaf.ContentRect.x+leaf.ContentRect.w; x++ {
			if rectHas(panel, x, y) {
				continue
			}
			c := base.CellAt(x, y)
			if c.Text == "" || c.Text == " " || c.Continuation {
				continue
			}
			st, ok := render.ParseStyle(string(c.Style))
			if !ok || st.FG == "" {
				continue
			}
			return appTextCell{x: x, y: y, text: c.Text, fg: st.FG}, true
		}
	}
	return appTextCell{}, false
}

// TestFloatScrimDimsAppText pins the integrated dim layer around a float: an
// app glyph outside the float stays in place, but its foreground is blended
// toward the base, so the app's colour bands no longer sit at the border.
func TestFloatScrimDimsAppText(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	panel := floatingBackdrop(sl.Floats[0].FrameRect, sl.Body)

	baseModel := demoModel(120, 32)
	base := composeView(baseModel)
	baseCell, ok := appTextCellOutside(base, Solve(baseModel), panel)
	if !ok {
		t.Fatal("no app text cell outside the float")
	}
	withFloat := composeView(m)
	c := withFloat.CellAt(baseCell.x, baseCell.y)
	if c.Text != baseCell.text {
		t.Fatalf("scrim changed the app glyph at (%d,%d): %q -> %q", baseCell.x, baseCell.y, baseCell.text, c.Text)
	}
	st, ok := render.ParseStyle(string(c.Style))
	if !ok || st.FG == "" {
		t.Fatalf("dimmed app cell at (%d,%d) has no explicit foreground: %q", baseCell.x, baseCell.y, c.Style)
	}
	if st.FG == baseCell.fg {
		t.Fatalf("app foreground at (%d,%d) was not dimmed: %s", baseCell.x, baseCell.y, st.FG)
	}
	if !strings.Contains(string(c.Style), "bg:#070611") {
		t.Fatalf("dimmed app cell at (%d,%d) lost the surface background: %q", baseCell.x, baseCell.y, c.Style)
	}
}

// TestPickerScrimDimsAppText is the same rule while a modal is open.
func TestPickerScrimDimsAppText(t *testing.T) {
	m := demoModel(120, 32)
	m.openPicker()
	sl := Solve(m)
	if sl.Overlay == nil {
		t.Fatal("picker not solved")
	}
	panel := expandClip(sl.Overlay.FrameRect, 1, rect{0, 0, m.cols, m.rows})

	baseModel := demoModel(120, 32)
	base := composeView(baseModel)
	baseCell, ok := appTextCellOutside(base, Solve(baseModel), panel)
	if !ok {
		t.Fatal("no app text cell outside the picker")
	}
	withPicker := composeView(m)
	c := withPicker.CellAt(baseCell.x, baseCell.y)
	if c.Text != baseCell.text {
		t.Fatalf("scrim changed the app glyph at (%d,%d): %q -> %q", baseCell.x, baseCell.y, baseCell.text, c.Text)
	}
	st, ok := render.ParseStyle(string(c.Style))
	if !ok || st.FG == "" || st.FG == baseCell.fg {
		t.Fatalf("app foreground at (%d,%d) was not dimmed: %q", baseCell.x, baseCell.y, c.Style)
	}
}

// TestNoScrimWithoutPanel protects the normal working view.
func TestNoScrimWithoutPanel(t *testing.T) {
	m := demoModel(120, 32)
	root := m.View()
	if box, index := findScrim(root); box != nil {
		t.Fatalf("plain view has a scrim box at child %d", index)
	}
	m.newFloating()
	if box, _ := findScrim(m.View()); box == nil {
		t.Fatal("float view is missing the scrim box")
	}
}

// TestFloatScrimOrder pins the z order: the scrim is declared after the body
// (and therefore after the app placements inside it) and before the float, so
// it dims the app around the float without touching the float itself.
func TestFloatScrimOrder(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	root := m.View()
	scrim, scrimIndex := findScrim(root)
	if scrim == nil {
		t.Fatal("missing scrim")
	}
	if got, want := scrim.GetPos(), sl.Body; int(got.GetX()) != want.x || int(got.GetY()) != want.y ||
		int(scrim.GetSize().GetWidth()) != want.w || int(scrim.GetSize().GetHeight()) != want.h {
		t.Fatalf("scrim rect = %v/%v, want %+v", got, scrim.GetSize(), want)
	}
	floatIndex := findFillIndex(root, floatingBackdrop(sl.Floats[0].FrameRect, sl.Body))
	if floatIndex < 0 {
		t.Fatal("missing float fill")
	}
	if scrimIndex > floatIndex {
		t.Fatalf("scrim child %d is above the float fill child %d", scrimIndex, floatIndex)
	}
	if got := scrim.GetContent().GetProps()["chrome.fill"]; got != "scrim:"+colorBG+":82" {
		t.Fatalf("scrim fill = %q", got)
	}
}

// TestPickerScrimOrder is the same ordering rule for an overlay.
func TestPickerScrimOrder(t *testing.T) {
	m := demoModel(120, 32)
	m.openPicker()
	sl := Solve(m)
	if sl.Overlay == nil {
		t.Fatal("picker not solved")
	}
	root := m.View()
	scrim, scrimIndex := findScrim(root)
	if scrim == nil {
		t.Fatal("missing scrim")
	}
	overlayIndex := findFillIndex(root, expandClip(sl.Overlay.FrameRect, 1, rect{0, 0, m.cols, m.rows}))
	if overlayIndex < 0 {
		t.Fatal("missing overlay fill")
	}
	if scrimIndex > overlayIndex {
		t.Fatalf("scrim child %d is above the overlay fill child %d", scrimIndex, overlayIndex)
	}
}

// TestFloatAndPickerSurfacesDiffer pins the visual hierarchy: a float uses the
// subtle footer tone, a modal opened on top uses the lighter overlay tone.
func TestFloatAndPickerSurfacesDiffer(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	floatFill := findFill(m.View(), floatingBackdrop(sl.Floats[0].FrameRect, sl.Body))
	if floatFill == nil {
		t.Fatal("missing float fill")
	}
	floatStyle := floatFill.GetContent().GetProps()["chrome.fill"]
	if !strings.Contains(floatStyle, colorStatusBG) {
		t.Fatalf("float fill = %q, want %s", floatStyle, colorStatusBG)
	}

	m.openPicker()
	sl = Solve(m)
	if sl.Overlay == nil {
		t.Fatal("picker not solved")
	}
	overlayFill := findFill(m.View(), expandClip(sl.Overlay.FrameRect, 1, rect{0, 0, m.cols, m.rows}))
	if overlayFill == nil {
		t.Fatal("missing overlay fill")
	}
	overlayStyle := overlayFill.GetContent().GetProps()["chrome.fill"]
	if !strings.Contains(overlayStyle, colorOverlayBG) {
		t.Fatalf("overlay fill = %q, want %s", overlayStyle, colorOverlayBG)
	}
	if floatStyle == overlayStyle {
		t.Fatalf("float and overlay share the same surface %q", floatStyle)
	}
}
