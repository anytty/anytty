package main

import (
	"fmt"

	"github.com/anytty/anytty/clients/tui/sdk/app"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

// ---------------------------------------------------------------- actions

func (m *model) focusPaneObject(p *pane) {
	index, t := m.tabOfPane(p)
	if t == nil {
		return
	}
	m.ws().active = index
	m.activeFloat = ""
	for i, candidate := range t.panes {
		if candidate == p {
			t.focus = i
		}
	}
	m.markWorkbenchDirty()
}

func (m *model) focusPaneDelta(delta int) {
	t := m.activeTab()
	if t != nil && len(t.panes) > 0 {
		t.focus = (t.focus + delta + len(t.panes)) % len(t.panes)
	}
	m.activeFloat = ""
	m.markWorkbenchDirty()
}

func (m *model) splitPane(flow string) app.Cmd { return m.splitPaneFor(flow, nil) }

// splitLeafFor replaces the focused (or given) leaf with Split(original,
// new); sibling nodes keep their rects and ratios. It returns the new leaf's
// pane (nil when the target is not in the active tab).
func (m *model) splitLeafFor(flow string, target *pane) *pane {
	t := m.activeTab()
	if t == nil {
		return nil
	}
	source := target
	if source == nil {
		source = m.focusPane()
	}
	if source == nil {
		return nil
	}
	lf := t.leafOf(source)
	if lf == nil {
		return nil
	}
	clone := m.newPane("", nil)
	sp := &split{orient: flow, ratio: 0.5, a: lf, b: &leaf{pane: clone}, seq: t.nextSplitSeq()}
	m.replaceLeaf(t, lf, sp)
	t.rebuild()
	for i, candidate := range t.panes {
		if candidate == clone {
			t.focus = i
		}
	}
	m.mode = modePane
	m.activeFloat = ""
	m.markWorkbenchDirty()
	return clone
}

// splitPaneFor creates an empty panel. The panel itself offers attach/create/
// close actions, matching the main workbench lifecycle.
func (m *model) splitPaneFor(flow string, target *pane) app.Cmd {
	clone := m.splitLeafFor(flow, target)
	if clone == nil {
		return nil
	}
	if !m.demo {
		m.notice("empty panel created · choose a terminal or create one")
	}
	return nil
}

func (m *model) replaceLeaf(t *tab, target *leaf, replacement treeNode) bool {
	if t.root == target {
		t.root = replacement
		return true
	}
	var walk func(node treeNode) bool
	walk = func(node treeNode) bool {
		sp, ok := node.(*split)
		if !ok {
			return false
		}
		if sp.a == target {
			sp.a = replacement
			return true
		}
		if sp.b == target {
			sp.b = replacement
			return true
		}
		return walk(sp.a) || walk(sp.b)
	}
	return walk(t.root)
}

// dropPaneState clears every per-pane runtime record a closing/removed pane
// owns: the manual resize designation, the copy session and a zoom holding that
// pane. It does not touch the host; dropPaneCmd adds the scrollEnd.
func (m *model) dropPaneState(p *pane) {
	if p == nil {
		return
	}
	m.forgetOwner(p)
	delete(m.copyPanes, p.id)
	if m.zoomPane == p.id {
		m.zoomPane = ""
	}
}

// dropPane releases one pane that is leaving the workbench and tells the host
// to end a frozen scrollback view for it.
func (m *model) dropPane(p *pane) app.Cmd {
	if p == nil {
		return nil
	}
	m.dropPaneState(p)
	if src := m.paneSource(p); src != nil && src.GetTerminalId() != "" {
		return m.emit("terminal.scrollEnd", &pb.MethodParams{
			Endpoint: endpointOf(src), Id: src.GetTerminalId(), View: p.id,
		}, opMsg{op: "scrollEnd"})
	}
	return nil
}

func (m *model) closePane(t *tab, p *pane) {
	if t == nil || p == nil {
		return
	}
	target := t.leafOf(p)
	if target == nil {
		return
	}
	// Closing the source's owner drops the designation so another pane on that
	// source can take over (legacy owner release on view close).
	m.dropPaneState(p)
	index := 0
	for i, candidate := range t.panes {
		if candidate == p {
			index = i
		}
	}
	var remove func(node treeNode) treeNode
	remove = func(node treeNode) treeNode {
		if node == target {
			return nil
		}
		sp, ok := node.(*split)
		if !ok {
			return node
		}
		a := remove(sp.a)
		b := remove(sp.b)
		switch {
		case a == nil && b == nil:
			return nil
		case a == nil:
			return b
		case b == nil:
			return a
		}
		sp.a, sp.b = a, b
		return sp
	}
	t.root = remove(t.root)
	if t.root == nil {
		t.root = &leaf{pane: m.newPane("empty", nil)}
	}
	t.rebuild()
	if index > len(t.panes)-1 {
		index = len(t.panes) - 1
	}
	if index < 0 {
		index = 0
	}
	t.focus = index
	m.markWorkbenchDirty()
}

func (m *model) killClosePane(t *tab, p *pane) app.Cmd {
	cmd := m.killPane(p)
	m.closePane(t, p)
	return cmd
}

func (m *model) killPane(p *pane) app.Cmd {
	src := m.paneSource(p)
	if src == nil || src.GetTerminalId() == "" {
		m.notice("no terminal to kill")
		return nil
	}
	return m.emit("terminal.kill", &pb.MethodParams{
		Endpoint: endpointOf(src), Id: src.GetTerminalId(),
	}, opMsg{op: "kill"})
}

func (m *model) killSource(src *pb.Source) app.Cmd {
	if src == nil || src.GetTerminalId() == "" {
		return nil
	}
	return m.emit("terminal.kill", &pb.MethodParams{
		Endpoint: endpointOf(src), Id: src.GetTerminalId(),
	}, opMsg{op: "kill"})
}

func (m *model) removeSource(src *pb.Source) app.Cmd {
	if src == nil || src.GetTerminalId() == "" {
		return nil
	}
	return m.emit("terminal.remove", &pb.MethodParams{
		Endpoint: endpointOf(src), Id: src.GetTerminalId(),
	}, opMsg{op: "remove", source: src.GetId()})
}

func (m *model) restartPane(p *pane) app.Cmd {
	src := m.paneSource(p)
	if src == nil || src.GetTerminalId() == "" {
		m.notice("no terminal to restart")
		return nil
	}
	p.pending = "restart"
	return m.emit("terminal.restart", &pb.MethodParams{
		Endpoint: endpointOf(src), Id: src.GetTerminalId(),
	}, opMsg{op: "restart", ref: p.id})
}

func (m *model) takeOwner(p *pane) app.Cmd {
	if p == nil {
		return nil
	}
	if src := m.paneSource(p); src != nil && src.GetTerminalId() != "" {
		// Manual ownership (legacy panel.take_owner): ask the host first and only
		// record this pane as the source's resize owner when the response is
		// accepted (onOp "owner"). A failed or timed-out request leaves the
		// current designation untouched. On success the pane stays owner even
		// though focus may sit on a follower; focus never changes ownership.
		p.pending = "owner"
		fit := true
		expected := src.GetOwnerEpoch()
		return m.emit("terminal.attach", &pb.MethodParams{
			Endpoint: endpointOf(src), Id: src.GetTerminalId(), Fit: &fit, ExpectedOwnerEpoch: &expected,
		}, opMsg{op: "owner", ref: p.id, source: p.sourceID})
	}
	m.notice("resize owner: host arbitrates")
	return nil
}

// forgetOwner drops the manual ownership record when p was its source's owner,
// so sourceOwnerPane can fall back to another pane still bound to that source.
// It is called wherever a pane's sourceID is cleared (close, detach, source
// disappearance).
func (m *model) forgetOwner(p *pane) {
	if p == nil || p.sourceID == "" || m.ownerPaneBySource == nil {
		return
	}
	if m.ownerPaneBySource[p.sourceID] == p.id {
		delete(m.ownerPaneBySource, p.sourceID)
	}
}

func (m *model) toggleZoom(p *pane) {
	if p == nil {
		return
	}
	if m.zoomPane == p.id {
		m.zoomPane = ""
		return
	}
	m.zoomPane = p.id
}

func (m *model) toggleLayout(t *tab) {
	if t == nil {
		return
	}
	p := m.focusPane()
	if p == nil {
		return
	}
	lf := t.leafOf(p)
	if lf == nil {
		return
	}
	var best *split
	var walk func(node treeNode)
	walk = func(node treeNode) {
		sp, ok := node.(*split)
		if !ok {
			return
		}
		if m.subtreeHasLeaf(sp.a, lf) || m.subtreeHasLeaf(sp.b, lf) {
			best = sp
		}
		if m.subtreeHasLeaf(sp.a, lf) {
			walk(sp.a)
		} else {
			walk(sp.b)
		}
	}
	if t.root != nil {
		walk(t.root)
	}
	if best == nil {
		return
	}
	if best.orient == "row" {
		best.orient = "col"
	} else {
		best.orient = "row"
	}
	m.markWorkbenchDirty()
}

func (m *model) subtreeHasLeaf(node treeNode, target *leaf) bool {
	switch n := node.(type) {
	case nil:
		return false
	case *leaf:
		return n == target
	case *split:
		return m.subtreeHasLeaf(n.a, target) || m.subtreeHasLeaf(n.b, target)
	}
	return false
}

// ancestorSplit returns the deepest Split containing the leaf on the wanted
// axis, whether the leaf sits in its a child.
func (m *model) ancestorSplit(t *tab, target *leaf, orient string) (treeNode, bool) {
	var best *split
	var inA bool
	var walk func(node treeNode, depth int)
	walk = func(node treeNode, depth int) {
		sp, ok := node.(*split)
		if !ok {
			return
		}
		aHas := m.subtreeHasLeaf(sp.a, target)
		bHas := m.subtreeHasLeaf(sp.b, target)
		if sp.orient == orient && (aHas || bHas) {
			if best == nil {
				best, inA = sp, aHas
			}
		}
		if aHas {
			walk(sp.a, depth+1)
		} else if bHas {
			walk(sp.b, depth+1)
		}
	}
	if t != nil && t.root != nil {
		walk(t.root, 0)
	}
	return best, inA
}

// centerFocused evens the focused split axis (legacy resize.center for tiled
// panes without a content letterbox): clear the additive bias so the default
// half is authoritative. It is retained for the replica's split-balance path;
// the legacy content `center` (Ctrl-R m) is applyContentLayoutAction("center").
func (m *model) centerFocused() {
	t := m.activeTab()
	p := m.focusPane()
	if t == nil || p == nil {
		return
	}
	lf := t.leafOf(p)
	if lf == nil {
		return
	}
	var best *split
	var walk func(node treeNode)
	walk = func(node treeNode) {
		sp, ok := node.(*split)
		if !ok {
			return
		}
		if m.subtreeHasLeaf(sp.a, lf) || m.subtreeHasLeaf(sp.b, lf) {
			best = sp
		}
		if m.subtreeHasLeaf(sp.a, lf) {
			walk(sp.a)
		} else {
			walk(sp.b)
		}
	}
	if t.root != nil {
		walk(t.root)
	}
	if best == nil || m.subtreeLocked(best) {
		return
	}
	best.ratio = 0.5
	best.bias = 0
	m.markWorkbenchDirty()
}

func (m *model) resetTabSplits(t *tab) {
	if t == nil {
		return
	}
	var walk func(node treeNode)
	walk = func(node treeNode) {
		sp, ok := node.(*split)
		if !ok {
			return
		}
		if m.subtreeLocked(sp) {
			return
		}
		// panel.balance / resize.layout_reset clear every hint: 0.5 is an even
		// split and 0 bias reproduces the default geometry exactly.
		sp.ratio = 0.5
		sp.bias = 0
		walk(sp.a)
		walk(sp.b)
	}
	walk(t.root)
	m.markWorkbenchDirty()
}

func (m *model) resizeFocused(delta int, vertical bool) {
	t := m.activeTab()
	p := m.focusPane()
	if t == nil || p == nil {
		return
	}
	lf := t.leafOf(p)
	if lf == nil {
		return
	}
	// A locked pane keeps its size, and a split containing a locked sibling
	// cannot be moved because changing its ratio would resize that pane too.
	if p.locked {
		m.notice("panel size locked")
		return
	}
	orient := "row"
	if vertical {
		orient = "col"
	}
	node, inA := m.ancestorSplit(t, lf, orient)
	sp, ok := node.(*split)
	if !ok || sp == nil {
		return
	}
	if m.subtreeLocked(sp) {
		m.notice("panel size locked")
		return
	}
	// Legacy resizeSplitNode accumulates an additive BiasCells on the first
	// child and clears any Ratio hint, so the bias fully determines the new
	// extent. Moving the divider toward the focused side shrinks it, so the
	// sign is relative to which child holds the focused pane (resizeBiasDelta),
	// and the v3shell deltas already encode the divider direction.
	if inA {
		sp.bias += delta
	} else {
		sp.bias -= delta
	}
	sp.ratio = 0
	m.markWorkbenchDirty()
}

func (m *model) subtreeLocked(node treeNode) bool {
	switch n := node.(type) {
	case *leaf:
		return n != nil && n.pane != nil && n.pane.locked
	case *split:
		return m.subtreeLocked(n.a) || m.subtreeLocked(n.b)
	default:
		return false
	}
}

func (m *model) newTab() {
	ws := m.ws()
	m.tabSeq++
	p := m.newPane("empty", nil)
	ws.tabs = append(ws.tabs, makeTab(fmt.Sprintf("tab-%d", m.tabSeq), fmt.Sprintf("tab-%d", m.tabSeq), []*pane{p}, "row"))
	ws.active = len(ws.tabs) - 1
	m.syncActiveFloat()
	m.mode = modeLive
	m.markWorkbenchDirty()
	if !m.demo {
		m.openPicker()
	}
}

// dropTab closes one tab and releases every pane's runtime records (owner,
// copy session, zoom) and host scrollback view before removing it.
func (m *model) dropTab(index int) app.Cmd {
	ws := m.ws()
	if index < 0 || index >= len(ws.tabs) || len(ws.tabs) == 1 {
		return nil
	}
	tabID := ws.tabs[index].id
	var cmds []app.Cmd
	for _, p := range ws.tabs[index].panes {
		cmds = append(cmds, m.dropPane(p))
	}
	ws.tabs = append(ws.tabs[:index], ws.tabs[index+1:]...)
	if ws.active >= len(ws.tabs) {
		ws.active = len(ws.tabs) - 1
	}
	m.dropFloatingForTab(tabID)
	m.clampActiveFloat()
	m.markWorkbenchDirty()
	return chain(cmds...)
}

func (m *model) closeTab(index int) app.Cmd { return m.dropTab(index) }

func (m *model) killTab(index int) app.Cmd {
	ws := m.ws()
	if index < 0 || index >= len(ws.tabs) {
		return nil
	}
	var cmds []app.Cmd
	for _, p := range ws.tabs[index].panes {
		cmds = append(cmds, m.killPane(p))
	}
	cmds = append(cmds, m.dropTab(index))
	return chain(cmds...)
}

func (m *model) createWorkspace() {
	m.spaces = append(m.spaces, &workspace{name: fmt.Sprintf("ws-%d", len(m.spaces)+1)})
	m.space = len(m.spaces) - 1
	p := m.newPane("empty", nil)
	m.ws().tabs = []*tab{makeTab("tab-1", "main", []*pane{p}, "row")}
	m.ws().active = 0
	m.markWorkbenchDirty()
}

func (m *model) deleteWorkspace(index int) app.Cmd {
	if index < 0 || index >= len(m.spaces) || len(m.spaces) == 1 {
		return nil
	}
	var cmds []app.Cmd
	var tabIDs []string
	for _, t := range m.spaces[index].tabs {
		tabIDs = append(tabIDs, t.id)
		for _, p := range t.panes {
			cmds = append(cmds, m.dropPane(p))
		}
	}
	m.spaces = append(m.spaces[:index], m.spaces[index+1:]...)
	if m.space >= len(m.spaces) {
		m.space = len(m.spaces) - 1
	}
	for _, id := range tabIDs {
		m.dropFloatingForTab(id)
	}
	m.clampActiveFloat()
	m.markWorkbenchDirty()
	return chain(cmds...)
}

// clampActiveFloat clears activeFloat when the window it names no longer
// exists, so a closed tab/workspace never leaves a dangling activation target.
func (m *model) clampActiveFloat() { m.syncActiveFloat() }

func (m *model) focusContentPane() *pane {
	if f := m.activeFloating(); f != nil && !f.collapsed {
		return f.pane
	}
	return m.focusPane()
}

func (m *model) pasteSystem() app.Cmd {
	p := m.focusContentPane()
	if p == nil || p.sourceID == "" {
		m.notice("paste: no focused terminal")
		return nil
	}
	return m.emit("clipboard.paste", m.clipboardPasteParams(p), opMsg{op: "paste"})
}

// pasteLatestClipboard pastes the newest clipboard history entry (the legacy
// copy-scene `p` = clipboard.paste_latest). It lists the history first so the
// program learns the newest id, then pastes it when the list response arrives.
func (m *model) pasteLatestClipboard() app.Cmd {
	p := m.focusContentPane()
	if p == nil || p.sourceID == "" {
		m.notice("paste: no focused terminal")
		return nil
	}
	m.pasteLatestRef = p.id
	return m.emit("clipboard.history.list", nil, opMsg{op: "clipboard.latest", ref: p.id})
}

func (m *model) clipboardPasteParams(p *pane) *pb.MethodParams {
	return m.terminalParamsForSource(p.sourceID)
}

func (m *model) terminalParamsForSource(sourceID string) *pb.MethodParams {
	src := m.sourceByID(sourceID)
	return &pb.MethodParams{Endpoint: endpointOf(src), Id: terminalIDOf(src, sourceID)}
}

func (m *model) openClipboardHistory() app.Cmd {
	m.overlay = overlayClipboard
	m.clipSel = 0
	m.clipQuery = ""
	m.clipboard = nil
	m.clipboardIDs = nil
	return chain(
		m.emit("clipboard.history.list", nil, opMsg{op: "clipboard.list"}),
		m.loadCustomClipboardCmd(),
	)
}
