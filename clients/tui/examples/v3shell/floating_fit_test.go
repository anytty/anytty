package main

import (
	"strings"
	"testing"

	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

func floatWithSource(t *testing.T, cols, rows int32) (*model, *floating) {
	t.Helper()
	m := demoModel(120, 32)
	runCmd(t, m, m.newFloating())
	f := m.floatings[0]
	f.pane.sourceID = "terminal:local:float-fit"
	m.sources = []*pb.Source{{
		Id: f.pane.sourceID, Kind: "terminal", Attached: true, Cols: cols, Rows: rows,
		Endpoint: "local", TerminalId: "t1",
	}}
	return m, f
}

// TestFloatingFitUsesContentSize pins v3 floating.fit: the window wraps the
// terminal content (cols/rows plus the border), it does not maximize.
func TestFloatingFitUsesContentSize(t *testing.T) {
	m, f := floatWithSource(t, 80, 24)
	if !m.fitFloating(f) {
		t.Fatal("fitFloating returned false for a bound terminal")
	}
	if f.w != 82 || f.h != 26 {
		t.Fatalf("fit = %dx%d, want 82x26", f.w, f.h)
	}
	if f.x != (m.cols-f.w)/2 || f.y != maxInt(1, (m.rows-f.h)/2) {
		t.Fatalf("fit must center the window: %d,%d", f.x, f.y)
	}
}

// TestFloatingAutoFitTracksContentSize pins v3 floating.toggle-auto-fit: after
// enabling it, a change to the source screen resizes and recenters the window.
func TestFloatingAutoFitTracksContentSize(t *testing.T) {
	m, f := floatWithSource(t, 80, 24)
	m.toggleAutoFit(f)
	if !f.autoFit {
		t.Fatal("auto-fit did not turn on")
	}
	m.sources[0].Cols, m.sources[0].Rows = 100, 28
	m.refreshAutoFitFloatings()
	if f.w != 102 {
		t.Fatalf("auto-fit width = %d, want 102", f.w)
	}
	if f.h != 30 {
		t.Fatalf("auto-fit height = %d, want 30 (clamped to rows-2)", f.h)
	}
}

// TestFloatingMouseResizeDrag pins the bottom-right drag corner.
func TestFloatingMouseResizeDrag(t *testing.T) {
	m := demoModel(120, 32)
	runCmd(t, m, m.newFloating())
	f := m.floatings[0]
	w0, h0 := f.w, f.h
	m.onMouse(&pb.MouseEvent{Action: "press", Node: "float:" + f.id + ":resize", X: int32(f.x + f.w - 2), Y: int32(f.y + f.h - 2)})
	m.onMouse(&pb.MouseEvent{Action: "drag", X: int32(f.x + f.w - 2 + 6), Y: int32(f.y + f.h - 2 + 3)})
	m.onMouse(&pb.MouseEvent{Action: "release"})
	if f.w != w0+6 || f.h != h0+3 {
		t.Fatalf("resize = %dx%d, want %dx%d", f.w, f.h, w0+6, h0+3)
	}
}

// TestFloatingCollapseHidesWithoutLiveFocus pins hide semantics: z removes
// the window from layout/hit entirely, live input goes to the tab, and the
// footer float button can restore it.
func TestFloatingCollapseHidesWithoutLiveFocus(t *testing.T) {
	m, f := floatWithSource(t, 80, 24)
	tabPane := m.focusPane()
	m.toggleFloatingCollapse(f)
	if !f.collapsed {
		t.Fatal("hide failed")
	}
	if len(Solve(m).Floats) != 0 {
		t.Fatal("hidden window must not be laid out")
	}
	if m.activeFloat != "" {
		t.Fatalf("hidden window must not stay active: %q", m.activeFloat)
	}
	if got := m.focusContentPane(); got != tabPane {
		t.Fatal("live input must not focus a hidden floating pane")
	}
	var footer *pb.Box
	for _, box := range m.View().GetChildren() {
		if box.GetId() == "fs:float:show" {
			footer = box
			break
		}
	}
	if footer == nil {
		t.Fatal("footer float button missing")
	}
	pos := footer.GetPos()
	m.onMouse(&pb.MouseEvent{Action: "press", Node: "fs:float:show", X: pos.GetX(), Y: pos.GetY()})
	if f.collapsed {
		t.Fatal("footer float button must restore the window")
	}
	if len(Solve(m).Floats) != 1 {
		t.Fatal("restored window must be laid out again")
	}
	if m.activeFloat != f.id {
		t.Fatalf("restored window must be active: %q", m.activeFloat)
	}
}

// TestFloatingPerTab pins v3 tab.Floatings: a window belongs to the tab that
// created it and disappears when another tab is active.
func TestFloatingPerTab(t *testing.T) {
	m := demoModel(120, 32)
	runCmd(t, m, m.newFloating())
	first := m.floatings[0]
	if first.tabID != m.ws().tabs[0].id {
		t.Fatalf("float tabID = %q, want %q", first.tabID, m.ws().tabs[0].id)
	}
	if len(Solve(m).Floats) != 1 {
		t.Fatal("first tab must show its floating")
	}
	m.newTab()
	if len(Solve(m).Floats) != 0 {
		t.Fatal("second tab must not show the first tab's floating")
	}
	runCmd(t, m, m.newFloating())
	if len(Solve(m).Floats) != 1 || len(m.floatings) != 2 {
		t.Fatal("second tab must show only its own floating")
	}
	m.ws().active = 0
	m.syncActiveFloat()
	if got := len(Solve(m).Floats); got != 1 {
		t.Fatalf("first tab floats = %d, want 1", got)
	}
	if m.activeFloat != "" {
		t.Fatalf("active float after tab switch = %q, want the tiled focus", m.activeFloat)
	}
}

// TestWorkbenchRestoresFloatsPerTab pins persistence: only intent is stored
// (source/title/collapse/auto-fit), and the restore recomputes geometry for the
// current viewport.
func TestWorkbenchRestoresFloatsPerTab(t *testing.T) {
	m := demoModel(120, 32)
	runCmd(t, m, m.newFloating())
	f1 := m.floatings[0]
	f1.title = "one"
	f1.pane.sourceID = "terminal:local:one"
	f1.collapsed = true
	f1.autoFit = true
	m.newTab()
	runCmd(t, m, m.newFloating())
	f2 := m.floatings[1]
	f2.title = "two"
	f2.pane.sourceID = "terminal:local:two"

	doc := m.workbenchDoc()
	fresh := demoModel(120, 32)
	if !fresh.applyWorkbenchDoc(doc) {
		t.Fatal("applyWorkbenchDoc rejected the document")
	}
	if len(fresh.floatings) != 2 {
		t.Fatalf("restored floats = %d, want 2", len(fresh.floatings))
	}
	byTitle := map[string]*floating{}
	for _, f := range fresh.floatings {
		byTitle[f.title] = f
		if f.tabID == "" {
			t.Fatalf("restored float %q lost its tab scope", f.title)
		}
		if f.x < 0 || f.y < 1 || f.x+f.w > fresh.cols || f.y+f.h > fresh.rows-1 {
			t.Fatalf("restored float %q geometry %d,%d %dx%d outside bounds", f.title, f.x, f.y, f.w, f.h)
		}
	}
	if got := byTitle["one"]; got == nil || !got.collapsed || !got.autoFit || got.pane.sourceID != "terminal:local:one" {
		t.Fatalf("float one not restored: %+v", got)
	}
	if got := byTitle["two"]; got == nil || got.pane.sourceID != "terminal:local:two" {
		t.Fatalf("float two not restored: %+v", got)
	}
}

// TestFloatingFocusStaysTiledOnTabSwitch pins the focus scope: switching tabs
// leaves the tiled pane focused instead of auto-raising the top float.
func TestFloatingFocusStaysTiledOnTabSwitch(t *testing.T) {
	m := demoModel(120, 32)
	runCmd(t, m, m.newFloating())
	m.newTab()
	if m.activeFloat != "" {
		t.Fatalf("active float after switching to an empty tab = %q, want empty", m.activeFloat)
	}
	m.ws().active = 0
	m.syncActiveFloat()
	if m.activeFloat != "" {
		t.Fatalf("active float after returning = %q, want the tiled focus", m.activeFloat)
	}
}

// TestFloatingTitleOwnerBadgeTakesOwner pins the v3 floating chrome owner
// slot: a follower window shows the same follow badge as a pane and clicking
// it requests the resize owner.
func TestFloatingTitleOwnerBadgeTakesOwner(t *testing.T) {
	m, f := floatWithSource(t, 80, 24)
	m.ownerPaneBySource[f.pane.sourceID] = "other"
	runs := m.floatingRuns(f, true, 80)
	found := false
	for _, run := range runs {
		if run.node == "float:"+f.id+":take-owner" && strings.Contains(run.text, "follow") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("floating title has no clickable follow badge: %+v", runs)
	}
	m.handleChromeClick("float:" + f.id + ":take-owner")
	if f.pane.pending != "owner" {
		t.Fatalf("take-owner pending = %q, want owner", f.pane.pending)
	}
}
