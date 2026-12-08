package main

import (
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

func TestZoomHidesHeaderFooterAndIsBorderlessFullscreen(t *testing.T) {
	m := demoModel(120, 32)
	p := m.focusPane()
	m.zoomPane = p.id
	sl := Solve(m)
	if sl.HeaderRow != -1 || sl.FooterRow != -1 {
		t.Fatalf("zoom must hide header/footer, got header=%d footer=%d", sl.HeaderRow, sl.FooterRow)
	}
	wantFull := rect{0, 0, 120, 32}
	if sl.Body != wantFull || len(sl.Leaves) != 1 || sl.Leaves[0].ContentRect != wantFull {
		t.Fatalf("zoom must be borderless full-screen 120x32, got body=%+v leaves=%+v", sl.Body, sl.Leaves)
	}
	lines := screenLines(m)
	if strings.ContainsAny(lines[0], "┌┐└┘│─") || strings.ContainsAny(lines[31], "┌┐└┘│─") {
		t.Fatalf("zoom must not draw border chrome:\n  row0=%q\n  row31=%q", lines[0], lines[31])
	}
	// Copy search bar forces footer visible even while zoomed.
	m.copyPanes[p.id] = &copyState{searching: true, query: "abc", searchCol: 1}
	sl2 := Solve(m)
	if sl2.FooterRow != 31 {
		t.Fatalf("copy search while zoomed must show footer row 31, got %d", sl2.FooterRow)
	}
	if sl2.Leaves[0].ContentRect != (rect{0, 0, 120, 31}) {
		t.Fatalf("zoomed content with search bar=%+v, want 120x31", sl2.Leaves[0].ContentRect)
	}
}

func TestCopySearchCaretPreservesUnderlyingChar(t *testing.T) {
	m := demoModel(80, 24)
	p := m.focusPane()
	st := &copyState{searching: true, query: "hello", searchCol: 1}
	m.copyPanes[p.id] = st
	lines, _ := m.rasterize(m.View())
	footer := lines[m.rows-1]
	if !strings.Contains(footer, "hello") {
		t.Fatalf("caret must not erase underlying rune 'e' in footer: %q", footer)
	}
}

func TestDoubleTapPrefixPassthroughAndStickyTimeout(t *testing.T) {
	m, fake := boundModel(t)
	m.stickyTimeout = 0
	m.passthroughWindow = time.Second

	// First Ctrl-P enters modePane.
	runCmd(t, m, m.Update(app.KeyMsg{Key: &pb.KeyEvent{Id: "ev-1", Key: "ctrl-p"}}))
	if m.mode != modePane {
		t.Fatalf("first ctrl-p mode=%q, want pane", m.mode)
	}
	// Second Ctrl-P within passthrough window exits pane and forwards ev-2 to PTY.
	fake.calls = nil
	runCmd(t, m, m.Update(app.KeyMsg{Key: &pb.KeyEvent{Id: "ev-2", Key: "ctrl-p"}}))
	if m.mode != modeLive {
		t.Fatalf("second ctrl-p must exit to live, got %q", m.mode)
	}
	foundForward := false
	for _, c := range fake.calls {
		if c.method == "input.forward" && c.params.GetEventId() == "ev-2" {
			foundForward = true
		}
	}
	if !foundForward {
		t.Fatalf("double-tap ctrl-p must emit input.forward(ev-2): %+v", fake.calls)
	}

	// Sticky timeout auto-exits modePane back to modeLive after inactivity.
	m.stickyTimeout = 15 * time.Millisecond
	runCmd(t, m, m.Update(app.KeyMsg{Key: &pb.KeyEvent{Id: "ev-3", Key: "ctrl-p"}}))
	if m.mode != modeLive {
		t.Fatalf("sticky timeout must auto-exit modePane to live, got %q", m.mode)
	}

	// Direct mode switching: Ctrl-P -> Ctrl-R -> Ctrl-R exits resize.
	m.stickyTimeout = 0
	runCmd(t, m, m.onKey("ctrl-p", ""))
	if m.mode != modePane {
		t.Fatalf("mode=%q, want pane", m.mode)
	}
	runCmd(t, m, m.onKey("ctrl-r", ""))
	if m.mode != modeResize {
		t.Fatalf("ctrl-r from pane must switch directly to resize, got %q", m.mode)
	}
	runCmd(t, m, m.onKey("ctrl-r", ""))
	if m.mode != modeLive {
		t.Fatalf("ctrl-r in resize must exit to live, got %q", m.mode)
	}
}

func TestRenameDisambiguatesWorkspaceAndTab(t *testing.T) {
	m := demoModel(120, 32)
	m.ws().name = m.activeTab().id // deliberately collide workspace name with tab id
	m.openRename("workspace", m.ws().name, m.ws().name)
	m.prompt = "renamed-ws"
	runCmd(t, m, m.onKey("enter", ""))
	if m.ws().name != "renamed-ws" {
		t.Fatalf("workspace name=%q, want renamed-ws", m.ws().name)
	}
	if m.activeTab().title == "renamed-ws" {
		t.Fatalf("renaming workspace must not rename tab with colliding id")
	}
}

func TestBackdropAndWheelInOverlays(t *testing.T) {
	m := demoModel(120, 32)
	m.openPicker()
	// Wheel scrolls picker instead of leaking to pane.
	runCmd(t, m, m.onWheel(&pb.WheelEvent{Node: "overlay:frame", Delta: -1}))
	if m.picker != 1 {
		t.Fatalf("wheel down in picker must advance selection, got %d", m.picker)
	}
	// Backdrop click closes picker.
	runCmd(t, m, press(m, "overlay:backdrop"))
	if m.overlay != "" {
		t.Fatalf("backdrop click must dismiss picker, overlay=%q", m.overlay)
	}
}

func TestFloatOverviewAndPaneModeFloatInterop(t *testing.T) {
	m := demoModel(120, 32)
	runCmd(t, m, m.newFloating())
	f := m.floatings[0]
	f.collapsed = true
	m.syncActiveFloat()

	// Ctrl-O o opens Float Overview modal; Enter summons hidden float.
	m.mode = modeFloating
	runCmd(t, m, key(m, "o"))
	if m.overlay != overlayFloatOverview {
		t.Fatalf("Ctrl-O o must open float overview, got %q", m.overlay)
	}
	runCmd(t, m, key(m, "enter"))
	if m.overlay != "" || f.collapsed || m.activeFloat != f.id {
		t.Fatalf("summon failed: overlay=%q collapsed=%v activeFloat=%q", m.overlay, f.collapsed, m.activeFloat)
	}

	// PANE mode x closes active floating window.
	m.mode = modePane
	runCmd(t, m, key(m, "x"))
	if len(m.floatings) != 0 {
		t.Fatalf("PANE x with active float must close float, remaining=%d", len(m.floatings))
	}
}

func TestPickerEndpointsTerminalPoolAndCloudPair(t *testing.T) {
	m, fake := boundModel(t)
	m.sources = append(m.sources,
		&pb.Source{Id: "terminal:remote:t2", Kind: "terminal", Endpoint: "remote", EndpointLabel: "Remote", TerminalId: "t2", Title: "build"},
		&pb.Source{Id: "device:cloud-dev", Kind: "device", Endpoint: "cloud-dev", Title: "Cloud Box", Tags: map[string]string{"device.needs_account_pair": "1"}},
	)
	// Picker Ctrl-O opens Endpoints sub-popup.
	m.openPicker()
	runCmd(t, m, key(m, "ctrl-o"))
	if !m.pickerEndpointsOpen || m.scene() != "terminal-picker-endpoints" {
		t.Fatalf("ctrl-o must open picker endpoints sub-popup, scene=%q", m.scene())
	}
	runCmd(t, m, key(m, "esc"))
	if m.pickerEndpointsOpen || m.overlay != overlayPicker {
		t.Fatalf("esc in endpoints sub-popup must return to picker")
	}

	// Ctrl-G p opens Terminal Pool.
	m.overlay = ""
	m.mode = modeSystem
	runCmd(t, m, key(m, "p"))
	if m.overlay != overlayTerminalPool {
		t.Fatalf("Ctrl-G p must open terminal pool, got %q", m.overlay)
	}
	if len(m.poolTerminals()) < 2 {
		t.Fatalf("pool must list terminals across endpoints, got %d", len(m.poolTerminals()))
	}

	// Connections merges Cloud device and pairs on Enter.
	m.storeConnections([]string{`{"name":"local","label":"Local","kind":"local","health":"ok"}`})
	if len(m.connections) != 2 || !m.connections[1].needsPair {
		t.Fatalf("cloud device not merged into connections: %+v", m.connections)
	}
	m.overlay = overlayConnections
	m.connSel = 1
	fake.calls = nil
	runCmd(t, m, key(m, "enter"))
	if !hasCall(fake.calls, "endpoint.pair") {
		t.Fatalf("enter on cloud device needing pair must emit endpoint.pair: %+v", fake.calls)
	}
}

func TestClipboardCRUDAndScrollableHelp(t *testing.T) {
	m := demoModel(120, 32)
	m.overlay = overlayClipboard
	// Ctrl-N creates custom entry.
	runCmd(t, m, key(m, "ctrl-n"))
	if m.overlay != overlayPrompt || m.promptKind != "clipboard.new" {
		t.Fatalf("ctrl-n must open clipboard.new prompt, got %q/%q", m.overlay, m.promptKind)
	}
	m.prompt = "hello snippet"
	runCmd(t, m, key(m, "enter"))
	if m.overlay != overlayClipboard || len(m.clipboard) != 1 || m.clipboard[0] != "hello snippet" {
		t.Fatalf("clipboard.new did not add entry: overlay=%q items=%v", m.overlay, m.clipboard)
	}
	// Ctrl-X deletes entry.
	runCmd(t, m, key(m, "ctrl-x"))
	if len(m.clipboard) != 0 {
		t.Fatalf("ctrl-x must delete clipboard entry, got %v", m.clipboard)
	}

	// Scrollable Help overlay.
	m.overlay = overlayHelp
	m.rows = 16
	runCmd(t, m, key(m, "down"))
	if m.helpScroll != 1 {
		t.Fatalf("down in help must scroll, got %d", m.helpScroll)
	}
	runCmd(t, m, key(m, "G"))
	if m.helpScroll <= 1 {
		t.Fatalf("G in help must scroll to end, got %d", m.helpScroll)
	}
}

func TestSplitLinePresentationAndPersistence(t *testing.T) {
	m := demoModel(120, 32)
	tab := m.activeTab()
	m.closePane(tab, tab.panes[1])
	runCmd(t, m, m.splitPane("row"))
	runCmd(t, m, m.splitPane("col"))
	m.focusPane().locked = true

	// Switch to split-line via PANE p.
	m.mode = modePane
	runCmd(t, m, key(m, "p"))
	if m.presentation != "split-line" {
		t.Fatalf("presentation=%q, want split-line", m.presentation)
	}
	sl := Solve(m)
	if len(sl.Dividers) != 2 {
		t.Fatalf("expected 2 dividers, got %d", len(sl.Dividers))
	}
	// Shared vertical divider occupies 1 cell between left and right leaves.
	if sl.Leaves[0].CardRect.w+1+sl.Leaves[1].CardRect.w != 120 {
		t.Fatalf("split-line width mismatch: left=%d right=%d", sl.Leaves[0].CardRect.w, sl.Leaves[1].CardRect.w)
	}
	lines := screenLines(m)
	// T-junction ├ should appear where the right horizontal divider meets the vertical divider.
	junctionRow := sl.Dividers[1].Boundary.y
	junctionCol := sl.Dividers[0].Boundary.x
	if got := cellAt(lines[junctionRow], junctionCol); got != "\u251c" {
		t.Fatalf("expected ├ junction at (%d,%d), got %q", junctionCol, junctionRow, got)
	}

	// Persistence round-trip preserves panel_presentation and tiled pane locked state.
	doc := m.workbenchDoc()
	fresh := demoModel(120, 32)
	if !fresh.applyWorkbenchDoc(doc) {
		t.Fatal("applyWorkbenchDoc failed")
	}
	if fresh.presentation != "split-line" {
		t.Fatalf("restored presentation=%q, want split-line", fresh.presentation)
	}
	foundLocked := false
	for _, p := range fresh.activeTab().panes {
		if p.locked {
			foundLocked = true
		}
	}
	if !foundLocked {
		t.Fatal("tiled pane locked state was not persisted")
	}
}

func TestConfigThemeAndASCIIFallback(t *testing.T) {
	defer func() {
		applyThemePreset("coralline-candy")
		applyIconMode("nerdfont")
	}()
	m := newModel(nil, false)
	dimOff := false
	m.applyShellConfig(shellConfig{
		Theme:                 "light",
		IconMode:              "ascii",
		PanelPresentation:     "split-line",
		DimInactivePanels:     &dimOff,
		StickyPrefixTimeoutMs: 1500,
		Shortcuts:             map[string]string{"ctrl-k": "ctrl-f"},
	})
	if colorBG != "#f8fafc" || wsIcon != "W" || m.presentation != "split-line" || m.dimInactivePanels {
		t.Fatalf("config not applied: bg=%s wsIcon=%q pres=%q dim=%v", colorBG, wsIcon, m.presentation, m.dimInactivePanels)
	}
	if m.stickyTimeout != 1500*time.Millisecond {
		t.Fatalf("stickyTimeout=%v, want 1500ms", m.stickyTimeout)
	}
	runCmd(t, m, m.onKey("ctrl-k", ""))
	if m.overlay != overlayPicker {
		t.Fatalf("custom shortcut ctrl-k -> ctrl-f did not open picker, overlay=%q", m.overlay)
	}
}

func TestContextualSecondaryFootersAndClicks(t *testing.T) {
	// Single tab: TAB footer hides NEXT/PREV/JUMP/CLOSE and shows NEW + RENAME.
	m := newModel(nil, false)
	m.cols, m.rows = 120, 32
	m.mode = modeTab
	line := m.footerLine()
	if !strings.Contains(line, "NEW") || !strings.Contains(line, "RENAME") {
		t.Fatalf("single-tab footer must show NEW and RENAME: %q", line)
	}
	if strings.Contains(line, "NEXT") || strings.Contains(line, "CLOSE") {
		t.Fatalf("single-tab footer must hide NEXT/CLOSE: %q", line)
	}
	// Clicking fs:tab:rename opens the tab rename prompt.
	runCmd(t, m, press(m, "fs:tab:rename"))
	if m.overlay != overlayPrompt || m.promptKind != "rename" || m.promptTargetKind != "tab" {
		t.Fatalf("fs:tab:rename did not open tab rename prompt: overlay=%q kind=%q target=%q", m.overlay, m.promptKind, m.promptTargetKind)
	}
	m.overlay = ""

	// Single workspace: WORKSPACE footer shows NEW + RENAME + TREE and hides DELETE.
	m.mode = modeWorkspace
	wsLine := m.footerLine()
	if !strings.Contains(wsLine, "NEW") || !strings.Contains(wsLine, "RENAME") || !strings.Contains(wsLine, "TREE") {
		t.Fatalf("single-ws footer must show NEW/RENAME/TREE: %q", wsLine)
	}
	if strings.Contains(wsLine, "DELETE") {
		t.Fatalf("single-ws footer must hide DELETE: %q", wsLine)
	}
	runCmd(t, m, press(m, "fs:ws:rename"))
	if m.overlay != overlayPrompt || m.promptTargetKind != "workspace" {
		t.Fatalf("fs:ws:rename did not open workspace rename prompt")
	}
}
