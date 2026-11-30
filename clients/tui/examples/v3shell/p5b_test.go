package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/anytty/anytty/clients/tui/kernel"
	"github.com/anytty/anytty/clients/tui/sdk"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// kernelFromBox converts a program view tree into the host's layout input so
// tests exercise the real kernel hit rule (smallest area, later declaration
// wins on ties) instead of duplicating it.
func kernelFromBox(b *pb.Box) kernel.Node {
	n := kernel.Node{ID: b.GetId(), Style: b.GetStyle(), Focused: b.GetFocused()}
	if size := b.GetSize(); size != nil {
		n.Size = kernel.Size{
			Width:  int(size.GetWidth()),
			Height: int(size.GetHeight()),
			Flex:   int(size.GetFlex()),
		}
	}
	if pos := b.GetPos(); pos != nil {
		n.Pos = &kernel.Pos{X: int(pos.GetX()), Y: int(pos.GetY())}
	}
	if flow := b.GetFlow(); flow != "" {
		n.Flow = kernel.Flow(flow)
	}
	if b.Visible != nil {
		visible := b.GetVisible()
		n.Visible = &visible
	}
	if content := b.GetContent(); content != nil {
		var props map[string]string
		if len(content.GetProps()) > 0 {
			props = make(map[string]string, len(content.GetProps()))
			for key, value := range content.GetProps() {
				props[key] = value
			}
		}
		n.Content = &kernel.Content{
			Text:  content.GetText(),
			Lines: append([]string(nil), content.GetLines()...),
			Self:  content.GetSelf(),
			Props: props,
		}
	}
	n.Input = append([]string(nil), b.GetInput()...)
	for _, child := range b.GetChildren() {
		n.Children = append(n.Children, kernelFromBox(child))
	}
	return n
}

// hitNode runs the real kernel hit test against the model's current view.
func hitNode(m *model, x, y int) string {
	root := kernelFromBox(m.View())
	return kernel.Layout(&root, m.cols, m.rows).Hit(x, y)
}

// findFill returns the top-level box that declares chrome.fill over r.
func findFill(root *pb.Box, r rect) *pb.Box {
	for _, box := range root.GetChildren() {
		if box.GetPos() == nil || box.GetSize() == nil {
			continue
		}
		if int(box.GetPos().GetX()) != r.x || int(box.GetPos().GetY()) != r.y {
			continue
		}
		if int(box.GetSize().GetWidth()) != r.w || int(box.GetSize().GetHeight()) != r.h {
			continue
		}
		if box.GetContent() != nil && box.GetContent().GetProps()["chrome.fill"] != "" {
			return box
		}
	}
	return nil
}

// TestOverlayFillUsesPanelSurface pins the modal surface: one opaque
// chrome.fill box exactly over the frame, using terminal-native black (never
// keep/default, which let app code-block colours show through the modal, and
// never a theme surface).
func TestOverlayFillUsesPanelSurface(t *testing.T) {
	m := demoModel(120, 32)
	m.openPicker()
	sl := Solve(m)
	if sl.Overlay == nil {
		t.Fatal("picker overlay not solved")
	}
	want := sl.Overlay.FrameRect
	box := findFill(m.View(), want)
	if box == nil {
		t.Fatalf("no chrome.fill over overlay panel %+v", want)
	}
	props := box.GetContent().GetProps()
	if !strings.Contains(props["chrome.fill"], colorWindowBG) || props["chrome.fill.glyph"] != "space" {
		t.Fatalf("overlay fill props = %v, want %s/space", props, colorWindowBG)
	}
	if strings.Contains(props["chrome.fill"], colorOverlayBG) || strings.Contains(props["chrome.fill"], colorStatusBG) {
		t.Fatalf("overlay fill still uses a theme surface %q", props["chrome.fill"])
	}
	if strings.TrimSpace(box.GetContent().GetText()) != "" {
		t.Fatalf("overlay fill carries text %q, want none", box.GetContent().GetText())
	}
}

// TestFloatFillUsesPanelSurface pins the same rule for floating windows.
func TestFloatFillUsesPanelSurface(t *testing.T) {
	m := demoModel(120, 32)
	m.newFloating()
	sl := Solve(m)
	if len(sl.Floats) == 0 {
		t.Fatal("float not solved")
	}
	box := findFill(m.View(), sl.Floats[0].FrameRect)
	if box == nil {
		t.Fatalf("no chrome.fill over float frame %+v", sl.Floats[0].FrameRect)
	}
	if got := box.GetContent().GetProps()["chrome.fill"]; !strings.Contains(got, colorWindowBG) {
		t.Fatalf("float fill = %q, want the %s window surface", got, colorWindowBG)
	}
}

// TestFooterNotClickableUnderOverlay is the modal guard: a footer action node
// reached while a dialog is open must not mutate any state.
func TestFooterNotClickableUnderOverlay(t *testing.T) {
	m := demoModel(120, 32)
	m.openPicker()
	before := m.mode
	m.onMouse(&pb.MouseEvent{Action: "press", Node: "f:ctrl-t"})
	if m.mode != before {
		t.Fatalf("footer action ran under overlay: mode %q -> %q", before, m.mode)
	}
	if m.overlay != overlayPicker {
		t.Fatalf("footer click closed the overlay: %q", m.overlay)
	}
}

// TestOverlayClickDoesNotReachDivider is the second modal guard: pressing and
// dragging a divider node while a dialog is open leaves the split untouched.
func TestOverlayClickDoesNotReachDivider(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("row"))
	d := Solve(m).Dividers[0]
	ratio := d.Split.ratio
	node := "divider:" + d.TabID + ":" + strconv.Itoa(d.Split.seq)

	m.openPicker()
	m.onMouse(&pb.MouseEvent{Action: "press", Node: node, X: int32(d.Boundary.x + 1), Y: int32(d.Boundary.y + 1)})
	if m.dragging != "" {
		t.Fatalf("overlay press started a divider drag: %q", m.dragging)
	}
	m.onMouse(&pb.MouseEvent{Action: "drag", X: int32(d.Boundary.x + 20), Y: int32(d.Boundary.y + 1)})
	if d.Split.ratio != ratio {
		t.Fatalf("overlay drag moved the divider: ratio %v -> %v", ratio, d.Split.ratio)
	}
}

// TestDividerHitCoversBothBorderColumns pins the row split's drag region: both
// adjacent border columns (a right, b left) hit the divider.
func TestDividerHitCoversBothBorderColumns(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("row"))
	d := Solve(m).Dividers[0]
	node := "divider:" + d.TabID + ":" + strconv.Itoa(d.Split.seq)
	for _, x := range []int{d.Boundary.x - 1, d.Boundary.x} {
		for _, y := range []int{d.Rect.y, d.Rect.y + d.Rect.h - 1} {
			if got := hitNode(m, x, y); got != node {
				t.Fatalf("hit(%d,%d) = %q, want %q", x, y, got, node)
			}
		}
	}
}

// TestColumnSplitDividerDoesNotStealActionGlyphs pins the col split's drag
// region: it covers the shared row but skips b's decorated top-border columns,
// so every action button keeps its own hit node.
func TestColumnSplitDividerDoesNotStealActionGlyphs(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("col"))
	sl := Solve(m)
	d := sl.Dividers[0]
	divider := "divider:" + d.TabID + ":" + strconv.Itoa(d.Split.seq)
	var b SolvedLeaf
	for _, leaf := range sl.Leaves {
		if leaf.CardRect.y == d.Boundary.y {
			b = leaf
			break
		}
	}
	if b.Pane == nil {
		t.Fatal("no b-side leaf on the split boundary")
	}

	checked := 0
	x := b.CardRect.x
	for _, run := range m.paneRunsRect(b.Pane, b.Focused, b.CardRect.w, b.CardRect.h) {
		width := sdk.DisplayWidth(run.text)
		if width <= 0 {
			continue
		}
		if strings.HasPrefix(run.node, "pane:") {
			for col := x; col < x+width; col++ {
				if got := hitNode(m, col, d.Boundary.y); got != run.node {
					t.Fatalf("action cell (%d,%d) = %q, want %q", col, d.Boundary.y, got, run.node)
				}
				checked++
			}
		}
		x += width
	}
	if checked == 0 {
		t.Fatal("no b-side action cells checked")
	}

	// The a-side bottom border row stays a full-width drag target.
	for _, col := range []int{d.Rect.x, d.Rect.x + d.Rect.w/2, d.Rect.x + d.Rect.w - 1} {
		if got := hitNode(m, col, d.Boundary.y-1); got != divider {
			t.Fatalf("hit(%d,%d) = %q, want %q", col, d.Boundary.y-1, got, divider)
		}
	}
}

// TestPickerInnerWidthMatchesFrame pins the single InnerW source across narrow
// terminals: the row layout width is exactly the frame content width and the
// emitted rows are the solved rows.
func TestPickerInnerWidthMatchesFrame(t *testing.T) {
	for _, cols := range []int{80, 81, 60} {
		m := demoModel(cols, 32)
		m.openPicker()
		sl := Solve(m)
		if sl.Overlay == nil {
			t.Fatalf("cols=%d: picker overlay not solved", cols)
		}
		if got, want := sl.Overlay.InnerW, sl.Overlay.ContentRect.w; got != want {
			t.Fatalf("cols=%d: InnerW=%d, want frame content width %d", cols, got, want)
		}
		rows := m.overlayRows()
		if len(rows) != len(sl.Overlay.Rows) {
			t.Fatalf("cols=%d: overlayRows=%d, solved rows=%d", cols, len(rows), len(sl.Overlay.Rows))
		}
		for index, row := range rows {
			width := 0
			for _, run := range row.runs {
				width += sdk.DisplayWidth(run.text)
			}
			if width > sl.Overlay.InnerW {
				t.Fatalf("cols=%d row %d is %d cells wide, want <= %d", cols, index, width, sl.Overlay.InnerW)
			}
		}
	}
}
