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

// composeWith lays out m's current view and composites the given host
// placements over it, exactly like the host render loop.
func composeWith(m *model, placements []runtime.Placement) *render.Frame {
	root := kernelFromBox(m.View())
	frame := kernel.Layout(&root, m.cols, m.rows)
	return runtime.NewCompositor(m.cols, m.rows).Compose(frame, placements, nil, nil)
}

// liveModel is a demo layout with the first pane bound to a terminal source,
// so the pane content is a host Placement (as in a real v3shell/opencode
// session) instead of the program-drawn demo lines.
func liveModel(cols, rows int) *model {
	m := demoModel(cols, rows)
	m.demo = false
	m.host = true
	m.sources = []*pb.Source{{
		Id: "src-1", Kind: "terminal", Title: "opencode", Endpoint: "local",
		Cols: int32(cols - 62), Rows: int32(rows - 4),
	}}
	if tab := m.activeTab(); tab != nil && len(tab.panes) > 0 {
		tab.panes[0].sourceID = "src-1"
	}
	return m
}

// findScrim returns the legacy full-body dim box in the view and its child
// index. There must never be one: a float/modal is a window, not a scrim.
func findScrim(root *pb.Box) (*pb.Box, int) {
	for index, box := range root.GetChildren() {
		content := box.GetContent()
		if content != nil && strings.HasPrefix(content.GetProps()["chrome.fill"], "scrim:") {
			return box, index
		}
	}
	return nil, -1
}

// TestFloatPanelStaysOpaqueAcrossLiveAppRedraw is the live-composition
// contract: a colored/black app placement under a float is fully covered
// inside the float frame, and stays covered after the app placement is
// replaced with new glyphs and a different colour band (a live PTY redraw).
func TestFloatPanelStaysOpaqueAcrossLiveAppRedraw(t *testing.T) {
	m := liveModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	panel := sl.Floats[0].FrameRect
	app := blackAppPlacement(sl)
	composed := composeWith(m, []runtime.Placement{app})
	assertPanelSurface(t, "float", m, panel, composed)

	// The app repaints underneath the window: first with black code blocks,
	// then with a different coloured band and different glyphs. NodeID and
	// rect stay the same, as in a live terminal placement.
	leaf := sl.Leaves[0]
	for i := range app.Lines {
		app.Lines[i].Text = strings.Repeat("Y", leaf.ContentRect.w)
		app.Lines[i].Style = "bg:#1b2433;fg:#e6e2ec"
	}
	composed = composeWith(m, []runtime.Placement{app})
	assertPanelSurface(t, "float after live redraw", m, panel, composed)

	// The window's own border and title runs are still visible on top.
	if got := composed.CellAt(panel.x, panel.y).Text; got != "┌" {
		t.Fatalf("float top-left = %q, want the border glyph", got)
	}
	if got := composed.CellAt(panel.x+3, panel.y).Text; got == "Y" {
		t.Fatalf("float title row shows the app glyph %q", got)
	}
}

// TestAppCellsOutsideFloatKeepTheirExactStyle proves the app around a window
// is not covered or dimmed: the same app placement composes cell-for-cell
// identically with and without a float open.
func TestAppCellsOutsideFloatKeepTheirExactStyle(t *testing.T) {
	baseModel := liveModel(120, 32)
	baseSL := Solve(baseModel)
	app := blackAppPlacement(baseSL)
	base := composeWith(baseModel, []runtime.Placement{app})

	m := liveModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	panel := sl.Floats[0].FrameRect
	withFloat := composeWith(m, []runtime.Placement{app})

	if scrim, index := findScrim(m.View()); scrim != nil {
		t.Fatalf("float view has a full-body scrim at child %d", index)
	}
	if scrim, index := findScrim(baseModel.View()); scrim != nil {
		t.Fatalf("plain view has a full-body scrim at child %d", index)
	}

	found := false
	leaf := sl.Leaves[0]
	for y := leaf.ContentRect.y; y < leaf.ContentRect.y+leaf.ContentRect.h && !found; y++ {
		for x := leaf.ContentRect.x; x < leaf.ContentRect.x+leaf.ContentRect.w; x++ {
			if rectHas(panel, x, y) {
				continue
			}
			before, after := base.CellAt(x, y), withFloat.CellAt(x, y)
			if before.Text != "X" {
				continue
			}
			found = true
			if after != before {
				t.Fatalf("app cell (%d,%d) changed under a float: %+v -> %+v", x, y, before, after)
			}
			if !strings.Contains(string(after.Style), "#000000") {
				t.Fatalf("app cell (%d,%d) lost its black code-block background: %q", x, y, after.Style)
			}
			break
		}
	}
	if !found {
		t.Fatal("no app cell outside the float to compare")
	}
}

// TestPickerOverFloatUsesDarkSurfaceAndBorder pins the layering rule: a picker
// opened on top of a float is its own window through its frame and title, not
// through a saturated full-body fill or a one-cell colour ring outside the
// border. Both surfaces stay the same dark neutral; the borders distinguish
// the layers.
func TestPickerOverFloatUsesDarkSurfaceAndBorder(t *testing.T) {
	m := liveModel(120, 32)
	m.newFloating()
	m.openPicker()
	sl := Solve(m)
	if len(sl.Floats) == 0 || sl.Overlay == nil {
		t.Fatal("float and picker must both be solved")
	}
	floatRect, picker := sl.Floats[0].FrameRect, sl.Overlay.FrameRect
	root := m.View()

	fill := findFill(root, picker)
	if fill == nil {
		t.Fatalf("no chrome.fill over picker frame %+v", picker)
	}
	fillStyle := fill.GetContent().GetProps()["chrome.fill"]
	if !strings.Contains(fillStyle, colorWindowBG) {
		t.Fatalf("picker fill = %q, want the terminal-native black window surface %s", fillStyle, colorWindowBG)
	}
	if strings.Contains(fillStyle, colorOverlayBG) || strings.Contains(fillStyle, colorStatusBG) {
		t.Fatalf("picker fill still uses a theme surface %q", fillStyle)
	}
	// No fill may be declared one cell outside the frame: that gutter was the
	// coloured ring the user saw as overflow around the modal.
	gutter := rect{picker.x - 1, picker.y - 1, picker.w + 2, picker.h + 2}
	if box := findFill(root, gutter); box != nil {
		t.Fatalf("picker paints a one-cell gutter %+v outside its frame", gutter)
	}

	composed := composeWith(m, []runtime.Placement{blackAppPlacement(sl)})
	assertPanelSurface(t, "picker", m, picker, composed)
	// The picker border sits exactly on its frame edge.
	border := composed.CellAt(picker.x, picker.y)
	if border.Text != "┌" || !strings.Contains(string(border.Style), colorWindowBG) {
		t.Fatalf("picker top-left = %q style=%q, want a border on the black panel", border.Text, border.Style)
	}
	// The float border behind the picker still reads as another layer.
	floatBorder := composed.CellAt(floatRect.x, floatRect.y+2)
	if floatBorder.Text != "│" || floatBorder.Style == border.Style {
		t.Fatalf("float border = %q style=%q, picker border style=%q: the layers must differ",
			floatBorder.Text, floatBorder.Style, border.Style)
	}
	if scrim, index := findScrim(root); scrim != nil {
		t.Fatalf("picker/float view has a full-body scrim at child %d", index)
	}
}

// TestFloatFillClipsWideAppGlyphAtFrameEdge reproduces the live edge artifact:
// the app's CJK glyph straddles the float's left frame edge. The fill covers
// its continuation half; if the head is left behind, the terminal paints that
// app glyph (and its background colour) across the panel border. The fill must
// drop the unrepresentable half and keep the app's surface on the outside.
func TestFloatFillClipsWideAppGlyphAtFrameEdge(t *testing.T) {
	m := liveModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	leaf := sl.Leaves[0]
	panel := sl.Floats[0].FrameRect
	rel := panel.x - 1 - leaf.ContentRect.x
	if rel < 0 || rel+2 > leaf.ContentRect.w {
		t.Fatalf("float left edge %d is outside the app content %+v", panel.x, leaf.ContentRect)
	}
	row := clampInt(panel.y+panel.h/2, leaf.ContentRect.y, leaf.ContentRect.y+leaf.ContentRect.h-1)
	lines := make([]render.Line, 0, leaf.ContentRect.h)
	for y := 0; y < leaf.ContentRect.h; y++ {
		text := strings.Repeat("x", rel) + "你" + strings.Repeat("x", leaf.ContentRect.w-rel-2)
		lines = append(lines, render.Line{X: 0, Y: y, Text: text, Style: "fg:#f8f4ff;bg:#1f1f28"})
	}
	app := runtime.Placement{NodeID: leaf.Pane.id, Rect: toKernelRect(leaf.ContentRect), Lines: lines}
	composed := composeWith(m, []runtime.Placement{app})

	left := composed.CellAt(panel.x-1, row)
	inside := composed.CellAt(panel.x, row)
	if left.Text == "你" || left.Width > 1 {
		t.Fatalf("app wide glyph head at (%d,%d) survived the fill: %+v", panel.x-1, row, left)
	}
	if inside.Text != "│" || inside.Continuation {
		t.Fatalf("float edge cell (%d,%d) = %+v, want the left border on the panel surface", panel.x, row, inside)
	}
	if !strings.Contains(string(inside.Style), colorWindowBG) {
		t.Fatalf("float edge cell (%d,%d) style=%q, want %s", panel.x, row, inside.Style, colorWindowBG)
	}
	// Clipping the glyph must not punch a terminal-default hole in the app
	// cell just outside the window.
	if !strings.Contains(string(left.Style), "#1f1f28") {
		t.Fatalf("app cell (%d,%d) lost its background when the glyph was clipped: %q", panel.x-1, row, left.Style)
	}
}
