package main

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	apipb "github.com/anytty/anytty/proto/access/apipb"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
	gproto "google.golang.org/protobuf/proto"
)

// p5bHostModel builds a live host model whose fake emitter answers OK.
func p5bHostModel(t *testing.T) (*model, *fakeEmitter) {
	t.Helper()
	m := newModel(nil, false)
	m.viewID = "view-a"
	m.host = true
	fake := &fakeEmitter{answer: func(method string, params *pb.MethodParams) *pb.Response {
		return &pb.Response{Ok: true}
	}}
	m.client = fake
	return m, fake
}

func p5bSource(attached bool) *pb.Source {
	return &pb.Source{
		Id: "terminal:local:term-1", Kind: "terminal", Title: "term-1",
		Endpoint: "local", TerminalId: "term-1", Attached: attached,
		ResizeOwner: "view-a",
	}
}

func p5bStorageGetPayload(t *testing.T, doc workbenchDoc) []byte {
	t.Helper()
	value, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := gproto.Marshal(&apipb.ResultEnvelope{
		Result: &apipb.ResultEnvelope_StorageGet{StorageGet: &apipb.StorageGetResult{
			Entry: &apipb.StorageEntry{Value: value},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func p5bStoragePuts(fake *fakeEmitter) int {
	puts := 0
	for _, call := range fake.calls {
		if call.method != "access.call" {
			continue
		}
		env := &apipb.CommandEnvelope{}
		if gproto.Unmarshal(call.params.GetAccessCommand(), env) == nil && env.GetStoragePut() != nil {
			puts++
		}
	}
	return puts
}

// TestTakeOwnerFailureRevertsDesignation pins the success-only write: a
// rejected take-owner leaves the previous owner in place.
func TestTakeOwnerFailureRevertsDesignation(t *testing.T) {
	m, left, right, src := twoPaneSourceModel(t, 80, 24, 40, 10, false)
	fake := &fakeEmitter{answer: func(method string, params *pb.MethodParams) *pb.Response {
		return failResponse("denied")
	}}
	m.client = fake

	runCmd(t, m, m.takeOwner(right))
	if got := m.sourceOwnerPane(src.GetId()); got != left {
		t.Fatalf("failed take-owner moved ownership: %v, want left", got)
	}
	if m.ownerPaneBySource[src.GetId()] != left.id {
		t.Fatalf("owner record = %q, want %q", m.ownerPaneBySource[src.GetId()], left.id)
	}
	if right.pending != "" {
		t.Fatalf("failed take-owner left pending %q", right.pending)
	}
}

// TestFloatingOwnerDesignationSticks pins that an accepted owner designation on
// a floating pane survives rendering: the lookup covers floatings and the
// render path never deletes the designation.
func TestFloatingOwnerDesignationSticks(t *testing.T) {
	m, _ := p5bHostModel(t)
	src := p5bSource(true)
	m.sources = []*pb.Source{src}

	tabPane := m.focusPane()
	m.bindPane(tabPane.id, src.GetId()) // first bind owns it
	m.newFloating()
	m.overlay = ""
	f := m.activeFloating()
	if f == nil {
		t.Fatal("no floating window")
	}
	m.bindPane(f.pane.id, src.GetId())
	runCmd(t, m, m.takeOwner(f.pane))
	if got := m.sourceOwnerPane(src.GetId()); got != f.pane {
		t.Fatalf("owner after accepted take-owner = %v, want floating pane", got)
	}

	// Rendering is read-only: the designation must still be the floating pane.
	_ = m.View()
	if got := m.sourceOwnerPane(src.GetId()); got != f.pane {
		t.Fatalf("render dropped the floating designation: owner = %v", got)
	}
	if text, _, _ := m.paneOwner(f.pane); text != "owner" {
		t.Fatalf("floating pane owner label = %q, want owner", text)
	}
}

// TestTransientSourceDoesNotUnbindPane pins that a sources snapshot that does
// not list the terminal only marks the pane offline; the binding, title and
// scrollback survive.
func TestTransientSourceDoesNotUnbindPane(t *testing.T) {
	m := newModel(nil, false)
	src := p5bSource(true)
	m.sourcesReady = true
	p := m.focusPane()
	p.title = "keep-me"
	p.lines = []string{"scrollback"}
	p.sourceID = src.GetId()
	m.ownerPaneBySource[src.GetId()] = p.id

	runCmd(t, m, m.onSources(nil))
	if p.sourceID != src.GetId() {
		t.Fatalf("transient disappearance unbound the pane: %q", p.sourceID)
	}
	if !p.offline {
		t.Fatal("transient disappearance must mark the pane offline")
	}
	if p.title != "keep-me" || len(p.lines) != 1 {
		t.Fatalf("transient disappearance changed pane state: title=%q lines=%v", p.title, p.lines)
	}
	if m.ownerPaneBySource[src.GetId()] != p.id {
		t.Fatal("transient disappearance dropped the owner designation")
	}
}

// TestOfflineSourceNotPersistedAsEmpty pins the persistence side: an offline
// pane keeps its source_id in the workbench document instead of writing an
// empty binding that would be lost forever after restart.
func TestOfflineSourceNotPersistedAsEmpty(t *testing.T) {
	m := newModel(nil, false)
	m.sourcesReady = true
	src := p5bSource(true)
	p := m.focusPane()
	p.sourceID = src.GetId()
	m.onSources(nil)

	doc := m.workbenchDoc()
	if len(doc.Workspaces) == 0 || len(doc.Workspaces[0].Tabs) == 0 {
		t.Fatalf("empty workbench doc: %+v", doc)
	}
	restored := doc.Workspaces[0].Tabs[0].Panes[0]
	if restored.SourceID != src.GetId() {
		t.Fatalf("offline pane persisted source_id %q, want %q", restored.SourceID, src.GetId())
	}
}

// TestWorkbenchRestoreAfterSourcesReattaches pins the missing order: sources
// arrive first, the saved workbench second, and the restored pane still asks
// for a follower attach.
func TestWorkbenchRestoreAfterSourcesReattaches(t *testing.T) {
	m, fake := p5bHostModel(t)
	src := p5bSource(false)
	runCmd(t, m, m.onSources([]*pb.Source{src}))
	if hasCall(fake.calls, "terminal.attach") {
		t.Fatalf("empty seed should not attach: %+v", fake.calls)
	}

	doc := workbenchDoc{
		Version: workbenchDocVer, ActiveWorkspace: 0, HeaderVisible: true, FooterVisible: true,
		Workspaces: []workbenchWorkspace{{
			Name: "main", ActiveTab: 0,
			Tabs: []workbenchTab{{
				ID: "tab-9", Title: "restored", Panes: []workbenchPane{{ID: "pane-7", SourceID: src.GetId()}},
				Root: &workbenchNode{PaneID: "pane-7"},
			}},
		}},
	}
	fake.calls = nil
	runCmd(t, m, m.onOp(opMsg{op: "workbench.get", ok: true, accessResult: p5bStorageGetPayload(t, doc)}))

	if !hasCall(fake.calls, "terminal.attach") {
		t.Fatalf("restored pane did not reattach after workbench.get: %+v", fake.calls)
	}
	attached := false
	for _, call := range fake.calls {
		if call.method == "terminal.attach" && call.params.GetFit() == false && call.params.Fit != nil {
			attached = true
		}
	}
	if !attached {
		t.Fatalf("reattach must be a follower attach (fit=false): %+v", fake.calls)
	}
	p := m.paneByID("pane-7")
	if p == nil || p.sourceID != src.GetId() {
		t.Fatalf("restored pane = %+v", p)
	}
}

// TestWorkbenchReattachFailureRetries pins the bounded retry state: a failed
// follower attach is retried on later reconcile passes, at most three times.
func TestWorkbenchReattachFailureRetries(t *testing.T) {
	m, fake := p5bHostModel(t)
	fake.answer = func(method string, params *pb.MethodParams) *pb.Response {
		if method == "terminal.attach" {
			return failResponse("boom")
		}
		return &pb.Response{Ok: true}
	}
	src := p5bSource(false)
	m.sources = []*pb.Source{src}
	p := m.focusPane()
	p.sourceID = src.GetId()

	for i := 0; i < 5; i++ {
		runCmd(t, m, m.reconcileSources())
	}
	attempts := 0
	for _, call := range fake.calls {
		if call.method == "terminal.attach" {
			attempts++
		}
	}
	if attempts != maxAttachAttempts {
		t.Fatalf("reattach attempts = %d, want %d", attempts, maxAttachAttempts)
	}
	state := m.attachStates[src.GetId()]
	if state == nil || state.status != sourceAttachFailed {
		t.Fatalf("attach state = %+v, want failed", state)
	}
}

// TestWorkbenchSaveDebounced pins the drag save gate: many pointer moves produce
// no storage.put, and the release writes exactly once.
func TestWorkbenchSaveDebounced(t *testing.T) {
	m, fake := p5bHostModel(t)
	m.workbenchReady = true
	tab := m.activeTab()
	if m.splitLeafFor("row", tab.panes[0]) == nil {
		t.Fatal("split failed")
	}
	d := Solve(m).Dividers[0]
	node := "divider:" + d.TabID + ":" + strconv.Itoa(d.Split.seq)
	m.workbenchDirty = false
	m.saveTickArmed = false
	fake.calls = nil

	m.onMouse(&pb.MouseEvent{Action: "press", Node: node, X: int32(d.Boundary.x + 1), Y: int32(d.Boundary.y + 1)})
	for i := 0; i < 20; i++ {
		m.onMouse(&pb.MouseEvent{Action: "drag", X: int32(d.Boundary.x + 1 + i%3), Y: int32(d.Boundary.y + 1)})
	}
	if puts := p5bStoragePuts(fake); puts != 0 {
		t.Fatalf("drag moves produced %d storage.put calls, want 0", puts)
	}
	runCmd(t, m, m.onMouse(&pb.MouseEvent{Action: "release"}))
	if puts := p5bStoragePuts(fake); puts != 1 {
		t.Fatalf("release produced %d storage.put calls, want 1", puts)
	}
}

// TestQuitFlushesWorkbench pins that a dirty workbench is written before the
// system.quit request leaves the program.
func TestQuitFlushesWorkbench(t *testing.T) {
	m, fake := p5bHostModel(t)
	m.workbenchReady = true
	m.workbenchDirty = true
	fake.calls = nil

	_ = app.RunCmd(m.quitCmd())
	if puts := p5bStoragePuts(fake); puts != 1 {
		t.Fatalf("quit produced %d storage.put calls, want 1", puts)
	}
	if method := fake.last().method; method != "system.quit" {
		t.Fatalf("last call = %q, want system.quit", method)
	}
	quitIndex := -1
	for i, call := range fake.calls {
		if call.method == "system.quit" {
			quitIndex = i
			break
		}
	}
	if quitIndex <= 0 || p5bStoragePuts(&fakeEmitter{calls: fake.calls[:quitIndex]}) != 1 {
		t.Fatalf("workbench put must precede quit: %+v", fake.calls)
	}
}

// TestClosingTabDropsCopySessions pins tab cleanup: copy session, owner record,
// zoom and the host scrollback view are all released.
func TestClosingTabDropsCopySessions(t *testing.T) {
	m, fake := p5bHostModel(t)
	src := p5bSource(true)
	m.sources = []*pb.Source{src}
	p := m.focusPane()
	m.bindPane(p.id, src.GetId())
	m.copyPanes[p.id] = &copyState{}
	m.ownerPaneBySource[src.GetId()] = p.id
	m.zoomPane = p.id
	m.newTab()
	m.overlay = ""
	fake.calls = nil

	runCmd(t, m, m.closeTab(0))
	if m.copyPanes[p.id] != nil {
		t.Fatal("closed tab kept the pane copy session")
	}
	if m.ownerPaneBySource[src.GetId()] != "" {
		t.Fatalf("closed tab kept the owner record: %q", m.ownerPaneBySource[src.GetId()])
	}
	if m.zoomPane != "" {
		t.Fatalf("closed tab kept zoom pane %q", m.zoomPane)
	}
	if !hasCall(fake.calls, "terminal.scrollEnd") {
		t.Fatalf("closed tab did not end the host scrollback view: %+v", fake.calls)
	}
}

// TestFloatingCopyPaintsCursorProps pins that a floating copy session uses the
// same host-painted copy branch as a tab pane: copy.* props and a block cursor.
func TestFloatingCopyPaintsCursorProps(t *testing.T) {
	m, _ := p5bHostModel(t)
	src := p5bSource(true)
	m.sources = []*pb.Source{src}
	m.newFloating()
	m.overlay = ""
	f := m.activeFloating()
	if f == nil {
		t.Fatal("no floating window")
	}
	m.bindPane(f.pane.id, src.GetId())
	m.copyPanes[f.pane.id] = &copyState{
		rows: []string{"aaaa", "bbbb", "cccc", "dddd"}, cursorRow: 2, cursorCol: 3,
	}

	box := terminalBoxOf(t, m, f.pane.id)
	props := box.GetContent().GetProps()
	if props["copy.cursor"] != "2,3" {
		t.Fatalf("floating copy props = %v, want copy.cursor 2,3", props)
	}
	if box.GetCursor() == nil || box.GetCursor().GetShape() != "block" {
		t.Fatalf("floating copy cursor = %+v, want block", box.GetCursor())
	}
}

// TestWheelOnFloatingTerminalActivatesFloat pins the wheel activation path: the
// float is raised/activated and its copy window is actually rendered.
func TestWheelOnFloatingTerminalActivatesFloat(t *testing.T) {
	m, fake := p5bHostModel(t)
	fake.answer = func(method string, params *pb.MethodParams) *pb.Response {
		if method == "history.window" {
			return &pb.Response{Ok: true, Data: &pb.MethodData{
				Rows: []string{"aaaa", "bbbb", "cccc"}, Offset: 0,
			}}
		}
		return &pb.Response{Ok: true}
	}
	src := p5bSource(true)
	m.sources = []*pb.Source{src}
	m.newFloating()
	m.overlay = ""
	f := m.activeFloating()
	if f == nil {
		t.Fatal("no floating window")
	}
	m.bindPane(f.pane.id, src.GetId())
	m.activeFloat = ""

	runCmd(t, m, m.onWheel(&pb.WheelEvent{Node: f.pane.id, Delta: 1}))
	if m.activeFloat != f.id {
		t.Fatalf("wheel did not activate the floating pane: activeFloat=%q want %q", m.activeFloat, f.id)
	}
	if m.copyFor(f.pane) == nil {
		t.Fatal("wheel did not open a copy session on the floating pane")
	}
	box := terminalBoxOf(t, m, f.pane.id)
	if box.GetContent().GetProps()["copy.cursor"] == "" {
		t.Fatalf("floating copy cursor is not rendered: %+v", box.GetContent().GetProps())
	}
}

// TestCommandPaletteClickRunsCommand pins the click path of a prompt candidate:
// it runs the same command Enter would.
func TestCommandPaletteClickRunsCommand(t *testing.T) {
	m := demoModel(120, 32)
	m.openPrompt()
	matches := m.promptMatches()
	if len(matches) <= 6 {
		t.Fatalf("prompt matches = %v", matches)
	}
	runCmd(t, m, press(m, "prompt:6"))
	if m.overlay != overlayHelp {
		t.Fatalf("clicking the help command opened %q, want help", m.overlay)
	}
	if m.promptSel != 6 {
		t.Fatalf("promptSel = %d, want 6", m.promptSel)
	}
}

// TestEmptyPaneSelectionIsPerPane pins that the CTA highlight belongs to the
// pane: moving it in one empty panel does not move it in another.
func TestEmptyPaneSelectionIsPerPane(t *testing.T) {
	m := newModel(nil, false)
	a := m.focusPane()
	b := m.splitLeafFor("row", a)
	c := m.splitLeafFor("row", b)
	if a == nil || b == nil || c == nil {
		t.Fatal("empty panes not created")
	}

	m.focusPaneObject(a)
	runCmd(t, m, key(m, "down"))
	if a.emptySel != 1 {
		t.Fatalf("pane A selection = %d, want 1", a.emptySel)
	}
	m.focusPaneObject(b)
	if b.emptySel != 0 {
		t.Fatalf("pane B inherited selection %d, want 0", b.emptySel)
	}
	runCmd(t, m, key(m, "down"))
	if b.emptySel != 1 {
		t.Fatalf("pane B selection = %d, want 1", b.emptySel)
	}
	if a.emptySel != 1 {
		t.Fatalf("pane A selection changed to %d", a.emptySel)
	}
	if c.emptySel != 0 {
		t.Fatalf("pane C inherited selection %d, want 0", c.emptySel)
	}
}
